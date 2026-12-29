package mygoview

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

// newCursorPixelSession builds a 4-atom orthographic fixture whose atoms are
// well separated on screen so cyan cursor rings never merge across atoms.
// Atoms sit at X = -9, -3, 3, 9 (IDs 40, 5, 0, 12) so scene Origin is zero; at
// 600x400 with OrthoHeight 30, projected centers are x = 180, 260, 340, 420 px.
func newCursorPixelSession(t *testing.T) (*viewer.Session, []chem.AtomOccurrence) {
	t.Helper()
	ids := []chem.BaseCellAtomID{40, 5, 0, 12}
	elems := []chem.Element{chem.ElementSi, chem.ElementO, chem.ElementC, chem.ElementN}
	st := &chem.Structure{Atoms: make([]chem.Atom, len(ids))}
	occs := make([]chem.AtomOccurrence, len(ids))
	for i := range ids {
		st.Atoms[i] = chem.Atom{
			ID: ids[i], Label: "C", Element: elems[i],
			Position: chem.Vec3{float64(i)*6 - 9, 0, 0},
		}
		occs[i] = chem.AtomOccurrence{BaseCellAtom: ids[i]}
	}
	cam := viewer.Camera{
		Projection: viewer.ProjectionOrthographic,
		Eye:        viewer.Vec3{0, 0, 30}, Target: viewer.Vec3{0, 0, 0}, Up: viewer.Vec3{0, 1, 0},
		OrthoHeight: 30, Near: 0.1, Far: 100,
	}
	s, err := viewer.NewSession(st, cam, viewer.Style{
		Representation: viewer.RepresentationBallAndStick, AtomRadiusScale: 1, BondRadius: 0.2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, occs
}

// cyanRingStats renders the session snapshot synchronously with the real CPU
// renderer and counts cyan cursor ring pixels plus their centroid.
func cyanRingStats(t *testing.T, s *viewer.Session, w, h int) (int, float64, float64) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := viewer.NewRenderer()
	if err := r.Render(context.Background(), img, s.Snapshot(), viewer.RenderOptions{
		Scale: 1, Background: [4]float32{0.05, 0.05, 0.08, 1},
	}); err != nil {
		t.Fatalf("render cursor frame: %v", err)
	}
	n := 0
	var sumX, sumY float64
	for y := 0; y < h; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w; x++ {
			rr, gg, bb := row[4*x], row[4*x+1], row[4*x+2]
			if bb > 180 && gg > 130 && rr < 60 {
				n++
				sumX += float64(x)
				sumY += float64(y)
			}
		}
	}
	if n == 0 {
		return 0, 0, 0
	}
	return n, sumX / float64(n), sumY / float64(n)
}

func wantCyanCount(t *testing.T, s *viewer.Session, active bool) (int, float64, float64) {
	t.Helper()
	n, mx, my := cyanRingStats(t, s, 600, 400)
	if active && n < 20 {
		t.Fatalf("expected visible cyan cursor ring, got %d cyan pixels", n)
	}
	if !active && n != 0 {
		t.Fatalf("expected no cyan cursor ring, got %d cyan pixels", n)
	}
	return n, mx, my
}

func TestRoamCursorSessionPixelSyncTabShiftTabAndEnter(t *testing.T) {
	s, occs := newCursorPixelSession(t)
	c, err := New(Options{Session: s, Renderer: viewer.NewRenderer()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(400)) }, 700, 500)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	p.el.Focus()
	tt.Frame()

	// Pre-select atom 5 so Enter toggles prove multi-selection is preserved.
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[1]}); err != nil {
		t.Fatal(err)
	}
	wantCyanCount(t, s, false)

	// Forward Tab moves session cyan ring in lockstep with HUD.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	wantCyanCount(t, s, true)
	_, mx0, my0 := cyanRingStats(t, s, 600, 400)
	if mx0 < 160 || mx0 > 200 || my0 < 185 || my0 > 215 {
		t.Fatalf("cursor ring centroid (%v, %v) not on atom 0 near (180, 200)", mx0, my0)
	}
	if !tt.HasExactText("Atom 1/4 · ID 40 · Si · not selected") {
		t.Fatalf("HUD out of sync with ring on atom 0: %v", tt.Texts())
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	_, mx1, _ := cyanRingStats(t, s, 600, 400)
	if mx1-mx0 < 70 || mx1-mx0 > 90 {
		t.Fatalf("ring did not move to atom 1 on forward Tab: mx0=%v mx1=%v", mx0, mx1)
	}
	if !tt.HasExactText("Atom 2/4 · ID 5 · O · selected") {
		t.Fatalf("HUD wrong after forward Tab to atom 1: %v", tt.Texts())
	}

	// Enter toggles only selection and never clears the cyan cursor.
	beforeEnterRev := s.Snapshot().Revision
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if s.Snapshot().Revision == beforeEnterRev {
		t.Fatal("Enter did not update session selection")
	}
	if !p.roam.Peek().active {
		t.Fatal("Enter deactivated roam state")
	}
	wantCyanCount(t, s, true)
	_, mxAfterEnter, myAfterEnter := cyanRingStats(t, s, 600, 400)
	if absFloat(mxAfterEnter-mx1) > 1.5 || absFloat(myAfterEnter-my0) > 1.5 {
		t.Fatalf("Enter moved or cleared cyan cursor: (%v,%v) -> (%v,%v)", mx1, my0, mxAfterEnter, myAfterEnter)
	}
	// Toggling pre-selected atom 5 off leaves empty selection and live cursor.
	wantSelection(t, s)
	if !tt.HasExactText("Atom 2/4 · ID 5 · O · not selected") {
		t.Fatalf("HUD did not reflect Enter toggle with cursor kept: %v", tt.Texts())
	}

	// Shift+Tab moves ring back to atom 0 and keeps it separate from selection.
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	_, mxBack, myBack := wantCyanCount(t, s, true)
	if absFloat(mxBack-mx0) > 1.5 || absFloat(myBack-my0) > 1.5 {
		t.Fatalf("Shift+Tab did not return cyan ring to atom 0: got (%v,%v) want (%v,%v)", mxBack, myBack, mx0, my0)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	wantSelection(t, s, occs[0])
	wantCyanCount(t, s, true)
	if !tt.HasExactText("Atom 1/4 · ID 40 · Si · selected") {
		t.Fatalf("HUD wrong after Enter on atom 0: %v", tt.Texts())
	}

	// Esc clears both session cyan ring and local roam/selection.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	wantCyanCount(t, s, false)
	if p.roam.Peek().active || tt.HasExactText(roamHintText) {
		t.Fatal("Esc left roam state or HUD after cursor sync")
	}
	wantSelection(t, s)
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestRoamCursorClearPathsAndMultiMountConsistency(t *testing.T) {
	t.Run("Clear button and canvas PointerPress clear session cursor and request frames", func(t *testing.T) {
		s, _ := newCursorPixelSession(t)
		f := newFakeRenderer(false, true)
		c, err := New(Options{Session: s, Renderer: f, Picker: &fakePicker{found: false}})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(400)) }, 700, 500)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()

		callsBeforeTab := f.count()
		tt.Key(0, ui.KeyTab)
		settleLatest(t, tt, p)
		if f.count() <= callsBeforeTab {
			t.Fatal("Tab moving roam cursor did not schedule a canvas render")
		}
		wantCyanCount(t, s, true)

		if err := tt.Click("Clear Selection"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		wantCyanCount(t, s, false)
		if p.roam.Peek().active {
			t.Fatal("Clear Selection left local roam active")
		}

		// Re-enter roam then press canvas pointer (press alone must clear cursor).
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		wantCyanCount(t, s, true)
		vr := p.el.Bounds()
		tt.ClickAt(ui.Point{X: vr.X + vr.W/2, Y: vr.Y + vr.H - 30})
		if p.roam.Peek().active {
			t.Fatal("PointerPress left local roam active")
		}
		awaitLastPick(t, tt, p)
		wantCyanCount(t, s, false)
	})

	t.Run("unmount and Component.Close clear session cursor", func(t *testing.T) {
		s, _ := newCursorPixelSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		show := ui.NewSignal(true)
		tt := ui.NewTester(func() { ui.Show(show, func() { c.View().Style(style.Width(600), style.Height(400)) }) }, 700, 500)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		wantCyanCount(t, s, true)

		show.Set(false)
		tt.Frame()
		if p.roam.Peek().active {
			t.Fatal("unmount left roam signal active")
		}
		wantCyanCount(t, s, false)

		show.Set(true)
		tt.Frame()
		p2 := onlyPresenter(t, c)
		settleLatest(t, tt, p2)
		p2.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		wantCyanCount(t, s, true)
		c.Close()
		tt.Frame()
		if p2.roam.Peek().active {
			t.Fatal("Component.Close left roam signal active")
		}
		wantCyanCount(t, s, false)
	})

	t.Run("multi-mount roam states stay consistent on shared session cursor clears", func(t *testing.T) {
		s, _ := newCursorPixelSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() {
			ui.Row().Children(func() {
				c.View().Style(style.Width(400), style.Height(300))
				c.View().Style(style.Width(400), style.Height(300))
			})
		}, 900, 400)
		defer tt.Close()
		ps := livePresenters(c)
		if len(ps) != 2 {
			t.Fatalf("mounts = %d, want 2", len(ps))
		}
		for _, p := range ps {
			settleLatest(t, tt, p)
		}
		p1, p2 := ps[0], ps[1]
		if p1.mountID > p2.mountID {
			p1, p2 = p2, p1
		}

		p1.el.Focus()
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		p2.el.Focus()
		tt.Frame()
		tt.Key(0, ui.KeyTab) // second mount enters roam independently
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !p1.roam.Peek().active || !p2.roam.Peek().active {
			t.Fatal("expected both mounts to have active roam before clear")
		}
		wantCyanCount(t, s, true)

		// Esc on focused p2 clears session cursor and every mount's roam HUD.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if p1.roam.Peek().active || p2.roam.Peek().active {
			t.Fatalf("Esc left another mount roam active: p1=%v p2=%v", p1.roam.Peek().active, p2.roam.Peek().active)
		}
		wantCyanCount(t, s, false)

		// Re-roam on both mounts, then unmount via Component.Close path (all mounts).
		p1.el.Focus()
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !p1.roam.Peek().active {
			t.Fatal("p1 did not re-enter roam")
		}
		p1.clearSelection()
		if p1.roam.Peek().active || p2.roam.Peek().active {
			t.Fatal("clearSelection left another mount roam active")
		}
		wantCyanCount(t, s, false)
	})
}

func TestRoamCursorFrameSwitchEpochChangeAndInvalidState(t *testing.T) {
	t.Run("same-epoch frame switch preserves and follows session cyan cursor", func(t *testing.T) {
		s, occs := newCursorPixelSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(400)) }, 700, 500)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		_, mxBefore, myBefore := wantCyanCount(t, s, true)

		src := s.Structure()
		frameCopy := *src
		frameCopy.Atoms = append([]chem.Atom(nil), src.Atoms...)
		// Move only the cursor atom so its offset relative to scene Origin grows.
		frameCopy.Atoms[0].Position[0] += 3
		frameCopy.Atoms[0].Position[1] += 1.5
		if err := s.SetTrajectoryFrame(&frameCopy); err != nil {
			t.Fatal(err)
		}
		c.Invalidate()
		tt.Frame()
		tt.Frame()
		_, mxAfter, myAfter := wantCyanCount(t, s, true)
		// Cursor atom moved +2.25 A right (relative to Origin) and +1.125 A up.
		if (mxAfter-mxBefore) < 20 || (mxAfter-mxBefore) > 40 || (myBefore-myAfter) < 8 || (myBefore-myAfter) > 22 {
			t.Fatalf("cursor ring did not follow moved atom across frame switch: (%v,%v)->(%v,%v)", mxBefore, myBefore, mxAfter, myAfter)
		}
		if !p.roam.Peek().active || !tt.HasExactText("Atom 1/4 · ID 40 · Si · selected") {
			t.Fatalf("HUD/roam lost after compatible frame switch: active=%v texts=%v", p.roam.Peek().active, tt.Texts())
		}
		wantSelection(t, s, occs[0])

		// Tab after frame switch still syncs forward from preserved cursor to atom 1.
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		_, mxNext, _ := cyanRingStats(t, s, 600, 400)
		// Atom 1 sits at world X = -3, bbox Origin X = 1.5 -> screen x ~ 240 px.
		if mxNext < 225 || mxNext > 255 {
			t.Fatalf("Tab after frame switch did not move ring to atom 1: mxAfter=%v mxNext=%v", mxAfter, mxNext)
		}
	})

	t.Run("ModelEpoch change clears session cursor and local stale roam", func(t *testing.T) {
		s, _ := newCursorPixelSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(400)) }, 700, 500)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		wantCyanCount(t, s, true)

		newSt := &chem.Structure{Atoms: []chem.Atom{{ID: 99, Element: chem.ElementFe, Position: chem.Vec3{0, 0, 0}}}}
		if err := s.SetStructure(newSt); err != nil {
			t.Fatal(err)
		}
		// Core SetStructure clears the session cursor immediately.
		wantCyanCount(t, s, false)
		c.Invalidate()
		tt.Frame()
		if p.roamText() != "" || tt.HasExactText(roamHintText) {
			t.Fatalf("stale HUD visible after ModelEpoch change: %v", tt.Texts())
		}
		// Enter or any key reconciles local roam state instead of toggling stale ID.
		p.onKey(ui.KeyEvent{Key: ui.KeyEnter})
		if p.roam.Peek().active {
			t.Fatal("stale roam state not cleared after ModelEpoch change")
		}
		wantSelection(t, s)
		wantCyanCount(t, s, false)
	})

	t.Run("invalid atom identity or empty structure leaves neither HUD nor cursor", func(t *testing.T) {
		s, _ := newCursorPixelSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(400)) }, 700, 500)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		wantCyanCount(t, s, true)

		// Corrupt local roam identity for current epoch: reconcile clears both.
		p.roam.Set(roamCursorState{active: true, index: 0, id: 999999, epoch: s.Snapshot().ModelEpoch})
		p.reconcileRoamMain()
		if p.roam.Peek().active {
			t.Fatal("invalid atom identity kept roam active")
		}
		wantCyanCount(t, s, false)

		// Empty structure: Tab never sets session cursor.
		empty, err := viewer.NewSession(&chem.Structure{}, viewer.Camera{}, viewer.Style{Representation: viewer.RepresentationWireframe, AtomRadiusScale: 1, BondRadius: 0.2})
		if err != nil {
			t.Fatal(err)
		}
		c2, err := New(Options{Session: empty, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c2.Close()
		tt2 := ui.NewTester(func() { c2.View().Style(style.Width(300), style.Height(200)) }, 400, 300)
		defer tt2.Close()
		p2 := onlyPresenter(t, c2)
		settleLatest(t, tt2, p2)
		p2.el.Focus()
		if p2.onKey(ui.KeyEvent{Key: ui.KeyTab}) {
			t.Fatal("Tab on empty structure reported handled")
		}
		if p2.roam.Peek().active || p2.roamText() != "" {
			t.Fatal("empty structure produced roam state or HUD")
		}
	})
}

func TestKeyboardPanOrbitKeysAnimatedEndpointsAndOverlap(t *testing.T) {
	cam0 := viewer.Camera{
		Projection: viewer.ProjectionOrthographic, Eye: viewer.Vec3{0, 0, 20}, Target: viewer.Vec3{0, 0, 0},
		Up: viewer.Vec3{0, 1, 0}, OrthoHeight: 14, Near: 0.1, Far: 100,
	}
	cases := []struct {
		name string
		key  ui.Key
		want func(viewer.Camera, float32) viewer.Camera
	}{
		{"Left", ui.KeyLeft, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, keyPanStepDIP, 0, h) }},
		{"Right", ui.KeyRight, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, -keyPanStepDIP, 0, h) }},
		{"Up", ui.KeyUp, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, 0, keyPanStepDIP, h) }},
		{"Down", ui.KeyDown, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, 0, -keyPanStepDIP, h) }},
		{"W", ui.KeyW, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, 0, keyPanStepDIP, h) }},
		{"A", ui.KeyA, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, keyPanStepDIP, 0, h) }},
		{"S", ui.KeyS, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, 0, -keyPanStepDIP, h) }},
		{"D", ui.KeyD, func(c viewer.Camera, h float32) viewer.Camera { return panCamera(c, -keyPanStepDIP, 0, h) }},
		{"J", ui.KeyJ, func(c viewer.Camera, h float32) viewer.Camera { return orbitCamera(c, -keyOrbitStepDIP, 0) }},
		{"L", ui.KeyL, func(c viewer.Camera, h float32) viewer.Camera { return orbitCamera(c, keyOrbitStepDIP, 0) }},
		{"I", ui.KeyI, func(c viewer.Camera, h float32) viewer.Camera { return orbitCamera(c, 0, -keyOrbitStepDIP) }},
		{"K", ui.KeyK, func(c viewer.Camera, h float32) viewer.Camera { return orbitCamera(c, 0, keyOrbitStepDIP) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := newEmbedFixtureSession(t, 4)
			f := newFakeRenderer(false, true)
			c, err := New(Options{Session: s, Renderer: f})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(300)) }, 500, 400)
			defer tt.Close()
			p := onlyPresenter(t, c)
			settleLatest(t, tt, p)
			p.el.Focus()
			tt.Frame()

			s.SetCamera(cam0)
			tt.Frame()
			h := p.vp.h
			want := tc.want(cam0, h)
			callsBefore := f.count()

			if !p.onKey(ui.KeyEvent{Key: tc.key}) {
				t.Fatalf("key %v not handled", tc.key)
			}
			if !c.Animating() || s.Snapshot().Camera == want {
				t.Fatalf("key %v did not start animated transition: animating=%v cam=%+v", tc.key, c.Animating(), s.Snapshot().Camera)
			}
			tt.Advance(32 * time.Millisecond)
			select {
			case <-p.jobPosted:
			case <-time.After(testTimeout):
				t.Fatal("timed out waiting for an interactive render during keyboard animation")
			}
			tt.Frame()
			mid := s.Snapshot().Camera
			if mid == cam0 || mid == want || !c.Animating() {
				t.Fatalf("mid-animation camera is not between start and endpoint: %+v", mid)
			}

			// Overlapping keys and auto-repeats during the animation are dropped.
			p.owner.mu.Lock()
			lockedTo := p.owner.anim.to
			p.owner.mu.Unlock()
			for _, ev := range []ui.KeyEvent{
				{Key: tc.key, Repeat: true}, {Key: ui.KeyD, Repeat: true}, {Key: ui.KeyL},
				{Key: ui.KeyEqual, Mods: ui.Ctrl}, {Key: ui.KeyF5},
			} {
				if p.onKey(ev) {
					t.Fatalf("overlapping event %+v handled during keyboard pan/orbit animation", ev)
				}
			}
			tt.KeyRepeat(0, tc.key)
			p.owner.mu.Lock()
			stillTo := p.owner.anim.to
			p.owner.mu.Unlock()
			if stillTo != lockedTo || stillTo != want {
				t.Fatalf("overlap changed animation target: got %+v want %+v", stillTo, want)
			}

			finishCameraAnimation(t, tt, c)
			if got := s.Snapshot().Camera; got != want {
				t.Fatalf("endpoint = %+v, want %+v", got, want)
			}
			if c.Animating() {
				t.Fatal("Animating still true after endpoint")
			}
			// Interactive frames used reduced scale; endpoint restores full quality.
			interactiveSeen := false
			f.mu.Lock()
			for _, call := range f.calls[callsBefore:] {
				if call.opts.Scale <= interactiveMaxScale && call.opts.Scale < 1 {
					interactiveSeen = true
				}
			}
			f.mu.Unlock()
			if !interactiveSeen {
				t.Fatal("no interactive-scale render during keyboard camera animation")
			}
			settleLatest(t, tt, p)
			if got := f.lastCall(t).opts.Scale; got != 1 {
				t.Fatalf("final render scale = %v, want 1", got)
			}

			// Idle: animation timer is gone and no renders keep firing.
			callsAtIdle := f.count()
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			if f.count() != callsAtIdle || s.Snapshot().Camera != want {
				t.Fatalf("not idle after keyboard animation: calls %d->%d", callsAtIdle, f.count())
			}
		})
	}
}

func TestKeyboardPanOrbitRepeatReduceMotionAndImmediateInputs(t *testing.T) {
	cam0 := viewer.Camera{
		Projection: viewer.ProjectionOrthographic, Eye: viewer.Vec3{0, 0, 20}, Target: viewer.Vec3{0, 0, 0},
		Up: viewer.Vec3{0, 1, 0}, OrthoHeight: 12, Near: 0.1, Far: 100,
	}

	t.Run("sequential presses chain and repeats never queue extra steps", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(300)) }, 500, 400)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Frame()
		s.SetCamera(cam0)
		h := p.vp.h

		tt.Key(0, ui.KeyD)
		tt.KeyRepeat(0, ui.KeyD)
		tt.KeyRepeat(0, ui.KeyD)
		finishCameraAnimation(t, tt, c)
		oneStep := panCamera(cam0, -keyPanStepDIP, 0, h)
		if got := s.Snapshot().Camera; got != oneStep {
			t.Fatalf("held repeat queued extra steps: got %+v want %+v", got, oneStep)
		}
		tt.KeyRepeat(0, ui.KeyD)
		finishCameraAnimation(t, tt, c)
		want2 := panCamera(oneStep, -keyPanStepDIP, 0, h)
		if got := s.Snapshot().Camera; got != want2 {
			t.Fatalf("repeat after idle did not advance one step from settled camera: got %+v want %+v", got, want2)
		}
		if !p.el.Focused() {
			t.Fatal("animated pan lost viewport focus")
		}
	})

	t.Run("ReduceMotion applies pan and orbit immediately at full quality", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		f := newFakeRenderer(false, true)
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(300)) }, 500, 400)
		defer tt.Close()
		tt.SetScale(2)
		tt.SetReduceMotion(true)
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Frame()
		s.SetCamera(cam0)
		h := p.vp.h

		tt.Key(0, ui.KeyW)
		wantPan := panCamera(cam0, 0, keyPanStepDIP, h)
		if c.Animating() || s.Snapshot().Camera != wantPan {
			t.Fatalf("ReduceMotion W not immediate: anim=%v got=%+v want=%+v", c.Animating(), s.Snapshot().Camera, wantPan)
		}
		tt.Key(0, ui.KeyJ)
		wantOrbit := orbitCamera(wantPan, -keyOrbitStepDIP, 0)
		if c.Animating() || s.Snapshot().Camera != wantOrbit {
			t.Fatalf("ReduceMotion J not immediate: anim=%v got=%+v want=%+v", c.Animating(), s.Snapshot().Camera, wantOrbit)
		}
		settleLatest(t, tt, p)
		if got := f.lastCall(t).opts.Scale; got != 1 {
			t.Fatalf("ReduceMotion render scale = %v, want full-quality user scale 1", got)
		}
	})

	t.Run("wheel zoom and pointer drag remain immediate and unanimated", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(300)) }, 500, 400)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		s.SetCamera(cam0)

		if !p.onScroll(ui.ScrollEvent{DY: -100}) || c.Animating() {
			t.Fatal("wheel zoom animated or ignored")
		}
		wantZoom := zoomCamera(cam0, -100)
		if s.Snapshot().Camera != wantZoom {
			t.Fatalf("wheel camera = %+v, want %+v", s.Snapshot().Camera, wantZoom)
		}
		p.endInteraction()

		p.onPointer(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: 100, Y: 100})
		p.onPointer(ui.PointerEvent{Kind: ui.PointerMove, Button: 0, X: 140, Y: 115})
		if c.Animating() || s.Snapshot().Camera == wantZoom {
			t.Fatal("pointer orbit drag did not apply immediately")
		}
		p.onPointer(ui.PointerEvent{Kind: ui.PointerRelease, Button: 0, X: 140, Y: 115})
	})
}
