package mygoview

import (
	"context"
	"errors"
	"image"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

type pickCall struct {
	width, height int
	x, y          int
}

type fakePicker struct {
	mu      sync.Mutex
	result  viewer.PickResult
	found   bool
	err     error
	calls   []pickCall
	started chan struct{}
	release chan struct{}
	ignoreC bool
}

func (f *fakePicker) Pick(ctx context.Context, _ viewer.Snapshot, w, h, x, y int, _ viewer.RenderOptions) (viewer.PickResult, bool, error) {
	f.mu.Lock()
	f.calls = append(f.calls, pickCall{width: w, height: h, x: x, y: y})
	started := f.started
	release := f.release
	ignoreC := f.ignoreC
	res, found, err := f.result, f.found, f.err
	f.mu.Unlock()

	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		if ignoreC {
			<-release
		} else {
			select {
			case <-release:
			case <-ctx.Done():
				return viewer.PickResult{}, false, ctx.Err()
			}
		}
	}
	return res, found, err
}

func (f *fakePicker) lastCall(t *testing.T) pickCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		t.Fatal("Pick was not called")
	}
	return f.calls[len(f.calls)-1]
}

func awaitPickDone(t *testing.T, tt *ui.Tester, done chan struct{}) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		tt.Frame()
		select {
		case <-done:
			return
		default:
		}
		runtime.Gosched()
	}
	t.Fatal("timed out waiting for pick completion")
}

func currentPickDone(p *presenter) chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pickDone
}

func awaitLastPick(t *testing.T, tt *ui.Tester, p *presenter) {
	t.Helper()
	done := currentPickDone(p)
	if done == nil {
		t.Fatal("expected a pick to have started")
	}
	awaitPickDone(t, tt, done)
}

func TestPickDPRConversionAndDefaultSelection(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	pick := &fakePicker{found: true, result: viewer.PickResult{
		Kind:  viewer.PickAtom,
		Atom:  chem.AtomOccurrence{BaseCellAtom: 7, CellOffset: chem.CellOffset{1, 0, 0}},
		Depth: 4,
	}}
	var clicks [][2]float32
	var picks []viewer.PickResult
	var pickFound []bool
	c, err := New(Options{
		Session:  s,
		Renderer: f,
		Picker:   pick,
		OnClick:  func(x, y float32) { clicks = append(clicks, [2]float32{x, y}) },
		OnPick:   func(r viewer.PickResult, found bool) { picks = append(picks, r); pickFound = append(pickFound, found) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var el ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(30))).Children(func() {
			el = c.View().Style(style.Width(200), style.Height(100), style.MinWidth(0), style.MinHeight(0))
		})
	}, 320, 260)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 99}})
	camBefore := s.Snapshot().Camera

	tt.SetScale(2)
	settleLatest(t, tt, p)
	win := func(lx, ly float32) ui.Point {
		wx, wy := el.LocalToWindow(lx, ly)
		return ui.Point{X: wx, Y: wy}
	}

	tt.ClickAt(win(40, 50))
	awaitLastPick(t, tt, p)
	settleLatest(t, tt, p)

	gotCall := pick.lastCall(t)
	if gotCall != (pickCall{width: 400, height: 200, x: 80, y: 100}) {
		t.Fatalf("Pick call = %+v, want physical 400x200 at (80, 100)", gotCall)
	}
	if len(clicks) != 1 || clicks[0] != [2]float32{40, 50} {
		t.Fatalf("OnClick coords = %v, want local DIP (40, 50)", clicks)
	}
	if len(picks) != 1 || !pickFound[0] || picks[0].Atom.BaseCellAtom != 7 {
		t.Fatalf("OnPick = (%v, %v), want atom 7 hit", picks, pickFound)
	}
	sel := s.Snapshot().Selection
	if len(sel.Atoms) != 1 || sel.Atoms[0].BaseCellAtom != 7 || sel.Atoms[0].CellOffset != (chem.CellOffset{1, 0, 0}) {
		t.Fatalf("atom pick selection = %+v, want single picked occurrence", sel.Atoms)
	}
	if !sel.HasActive || sel.Active != sel.Atoms[0] {
		t.Fatalf("active selection = %+v, want picked atom active", sel)
	}
	if s.Snapshot().Camera != camBefore {
		t.Fatal("atom pick changed camera")
	}

	// Bond pick selects both endpoints and replaces the previous selection.
	pick.mu.Lock()
	pick.result = viewer.PickResult{
		Kind: viewer.PickBond,
		Bond: 3,
		From: chem.AtomOccurrence{BaseCellAtom: 10},
		To:   chem.AtomOccurrence{BaseCellAtom: 11, CellOffset: chem.CellOffset{0, 1, 0}},
	}
	pick.mu.Unlock()

	tt.ClickAt(win(199.8, 99.8))
	awaitLastPick(t, tt, p)
	settleLatest(t, tt, p)
	gotCall = pick.lastCall(t)
	if gotCall.x != 399 || gotCall.y != 199 {
		t.Fatalf("clamped edge Pick pixel = (%d, %d), want (399, 199)", gotCall.x, gotCall.y)
	}
	sel = s.Snapshot().Selection
	if len(sel.Atoms) != 2 || sel.Atoms[0].BaseCellAtom != 10 || sel.Atoms[1].BaseCellAtom != 11 ||
		sel.Atoms[1].CellOffset != (chem.CellOffset{0, 1, 0}) {
		t.Fatalf("bond pick selection = %+v, want [From, To]", sel.Atoms)
	}
	if s.Snapshot().Camera != camBefore {
		t.Fatal("bond pick changed camera")
	}

	// Non-integer DPR multiplies local DIPs before floor conversion.
	tt.SetScale(1.5)
	settleLatest(t, tt, p)
	tt.ClickAt(win(40.3, 50.2))
	awaitLastPick(t, tt, p)
	gotCall = pick.lastCall(t)
	if gotCall.width != 300 || gotCall.height != 150 || gotCall.x != 60 || gotCall.y != 75 {
		t.Fatalf("DPR 1.5 Pick call = %+v, want 300x150 at (60, 75)", gotCall)
	}

	// Dragging rotates and never picks.
	pickCalls := len(pick.callsSnapshot())
	tt.Drag(win(40, 50), win(120, 90))
	settleLatest(t, tt, p)
	if got := len(pick.callsSnapshot()); got != pickCalls {
		t.Fatalf("drag started %d new picks, want 0", got-pickCalls)
	}
}

func (f *fakePicker) callsSnapshot() []pickCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pickCall(nil), f.calls...)
}

func TestPickMissErrorAndStaleResults(t *testing.T) {
	t.Run("miss keeps selection and notifies optional callback", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(false, true)
		pick := &fakePicker{found: false}
		pickCalls := 0
		clickCalls := 0
		c, err := New(Options{
			Session: s, Renderer: f, Picker: pick,
			OnClick: func(_, _ float32) { clickCalls++ },
			OnPick: func(_ viewer.PickResult, found bool) {
				if !found {
					pickCalls++
				}
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View() }, 200, 150)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 5}})
		tt.ClickAt(ui.Point{X: 50, Y: 50})
		awaitLastPick(t, tt, p)
		if clickCalls != 1 || pickCalls != 1 {
			t.Fatalf("callbacks after miss = OnClick %d, OnPick %d, want 1 each", clickCalls, pickCalls)
		}
		if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 5 {
			t.Fatalf("miss changed selection: %+v", got)
		}
	})

	t.Run("pick error leaves selection unchanged and skips OnPick", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(false, true)
		pick := &fakePicker{err: errors.New("boom pick failure")}
		pickCalls := 0
		c, err := New(Options{
			Session: s, Renderer: f, Picker: pick,
			OnPick: func(_ viewer.PickResult, _ bool) { pickCalls++ },
		})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View() }, 200, 150)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		tt.ClickAt(ui.Point{X: 40, Y: 40})
		awaitLastPick(t, tt, p)
		if pickCalls != 0 {
			t.Fatalf("OnPick called %d times on error, want 0", pickCalls)
		}
		p.mu.Lock()
		pickErr := p.pickErr
		p.mu.Unlock()
		if pickErr == nil || pickErr.Error() != "boom pick failure" {
			t.Fatalf("recorded pick error = %v, want boom pick failure", pickErr)
		}
		if s.Snapshot().Selection.HasActive || len(s.Snapshot().Selection.Atoms) != 0 {
			t.Fatal("failed pick changed selection")
		}
	})

	t.Run("stale in-flight pick is discarded and Close cancels active pick", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(false, true)
		gatedPick := &gatedFirstPicker{
			atom1:         chem.AtomOccurrence{BaseCellAtom: 1},
			atom2:         chem.AtomOccurrence{BaseCellAtom: 2},
			firstStarted:  make(chan struct{}),
			releaseFirst:  make(chan struct{}),
			cancelStarted: make(chan struct{}),
			ctxDone:       make(chan struct{}),
		}
		c, err := New(Options{Session: s, Renderer: f, Picker: gatedPick})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		tt := ui.NewTester(func() { c.View() }, 200, 150)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		tt.ClickAt(ui.Point{X: 30, Y: 30})
		done1 := currentPickDone(p)
		select {
		case <-gatedPick.firstStarted:
		case <-time.After(testTimeout):
			t.Fatal("first pick did not start")
		}

		tt.ClickAt(ui.Point{X: 60, Y: 60})
		awaitLastPick(t, tt, p)
		if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 2 {
			t.Fatalf("second pick selection = %+v, want atom 2", got)
		}

		close(gatedPick.releaseFirst)
		awaitPickDone(t, tt, done1)
		if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 2 {
			t.Fatalf("stale first pick overwrote selection: %+v", got)
		}

		// An in-flight cancellable pick observes cancellation on stop.
		tt.ClickAt(ui.Point{X: 90, Y: 90})
		select {
		case <-gatedPick.cancelStarted:
		case <-time.After(testTimeout):
			t.Fatal("third pick did not start")
		}
		p.stop()
		select {
		case <-gatedPick.ctxDone:
		case <-time.After(testTimeout):
			t.Fatal("active pick context was not canceled on stop")
		}
	})
}

type gatedFirstPicker struct {
	atom1         chem.AtomOccurrence
	atom2         chem.AtomOccurrence
	firstStarted  chan struct{}
	releaseFirst  chan struct{}
	cancelStarted chan struct{}
	ctxDone       chan struct{}

	mu     sync.Mutex
	callNo int
}

func (g *gatedFirstPicker) Pick(ctx context.Context, snap viewer.Snapshot, w, h, x, y int, opts viewer.RenderOptions) (viewer.PickResult, bool, error) {
	g.mu.Lock()
	g.callNo++
	n := g.callNo
	g.mu.Unlock()
	switch n {
	case 1:
		close(g.firstStarted)
		<-g.releaseFirst
		return viewer.PickResult{Kind: viewer.PickAtom, Atom: g.atom1}, true, nil
	case 3:
		close(g.cancelStarted)
		<-ctx.Done()
		close(g.ctxDone)
		return viewer.PickResult{}, false, ctx.Err()
	default:
		return viewer.PickResult{Kind: viewer.PickAtom, Atom: g.atom2}, true, nil
	}
}

func TestPickWithRealViewerRendererAutoDetected(t *testing.T) {
	structure, err := chem.ParseXYZ(context.Background(), strings.NewReader("3\nwater\nO 0 0 0\nH 0.75 0.58 0\nH -0.75 0.58 0\n"), chem.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	structure.Bonds, err = chem.InferBonds(context.Background(), structure, chem.DefaultLimits(), chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	r := viewer.NewRenderer()
	c, err := New(Options{
		Session:  s,
		Renderer: r,
		RenderOptions: viewer.RenderOptions{
			Scale:      1,
			Background: [4]float32{0, 0, 0, 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var el ui.Element
	tt := ui.NewTester(func() { el = c.View().Style(style.MinWidth(0), style.MinHeight(0)) }, 160, 120)
	defer tt.Close()
	tt.SetScale(2)
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	w, h := 320, 240
	camBefore := s.Snapshot().Camera
	opts := viewer.RenderOptions{Scale: 1, Background: [4]float32{0, 0, 0, 1}}
	foundX, foundY := -1, -1
	var want viewer.PickResult
	for y := 0; y < h && foundX < 0; y += 2 {
		for x := 0; x < w; x += 2 {
			res, hit, pickErr := r.Pick(context.Background(), s.Snapshot(), w, h, x, y, opts)
			if pickErr != nil {
				t.Fatal(pickErr)
			}
			if hit && res.Kind == viewer.PickAtom {
				foundX, foundY, want = x, y, res
				break
			}
		}
	}
	if foundX < 0 {
		t.Fatal("could not find atom pixel in real rendered scene")
	}

	lx := (float32(foundX) + 0.5) / 2
	ly := (float32(foundY) + 0.5) / 2
	wx, wy := el.LocalToWindow(lx, ly)
	tt.ClickAt(ui.Point{X: wx, Y: wy})
	awaitLastPick(t, tt, p)
	settleLatest(t, tt, p)

	sel := s.Snapshot().Selection
	if len(sel.Atoms) != 1 || sel.Atoms[0] != want.Atom {
		t.Fatalf("picked selection = %+v, want %+v", sel.Atoms, want.Atom)
	}
	if s.Snapshot().Camera != camBefore {
		t.Fatal("real pick changed camera")
	}
	// Canvas must still hold a valid frame after pick-driven invalidation.
	img := tt.Image()
	if img == nil || img.Bounds() == (image.Rectangle{}) {
		t.Fatal("tester produced empty image after pick")
	}
}
