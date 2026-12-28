package mygoview

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/icons"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestComponentFullScreenSignalAPIAndHostWatch(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 3)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	if c.FullScreen() {
		t.Fatal("new Component starts in fullscreen")
	}

	calls := 0
	tt := ui.NewTester(func() {
		ui.Watch(c.FullScreen, func(_, _ bool) {
			calls++
		})
		ui.Show(c.FullScreen, func() {
			ui.Text("host fullscreen overlay")
		}, func() {
			ui.Text("host windowed overlay")
		})
	}, 300, 200)
	defer tt.Close()

	if calls != 1 {
		t.Fatalf("initial Watch calls = %d, want 1", calls)
	}
	if !tt.HasExactText("host windowed overlay") || tt.HasExactText("host fullscreen overlay") {
		t.Fatalf("initial host Show state wrong: %v", tt.Texts())
	}

	c.SetFullScreen(true)
	tt.Frame()
	if !c.FullScreen() || calls != 2 || !tt.HasExactText("host fullscreen overlay") {
		t.Fatalf("SetFullScreen(true): FullScreen=%v calls=%d texts=%v", c.FullScreen(), calls, tt.Texts())
	}
	// Equal writes are deduplicated.
	c.SetFullScreen(true)
	tt.Frame()
	if calls != 2 {
		t.Fatalf("redundant SetFullScreen(true) fired Watch: calls=%d want 2", calls)
	}

	c.ToggleFullScreen()
	tt.Frame()
	if c.FullScreen() || calls != 3 || !tt.HasExactText("host windowed overlay") {
		t.Fatalf("ToggleFullScreen off: FullScreen=%v calls=%d", c.FullScreen(), calls)
	}
	c.ToggleFullScreen()
	tt.Frame()
	if !c.FullScreen() || calls != 4 {
		t.Fatalf("ToggleFullScreen on: FullScreen=%v calls=%d", c.FullScreen(), calls)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}

	c.Close()
	if c.FullScreen() {
		t.Fatal("FullScreen() still true after Close")
	}
	c.SetFullScreen(true)
	c.ToggleFullScreen()
	c.ToggleFullScreen()
	tt.Frame()
	if c.FullScreen() || calls != 4 {
		t.Fatalf("fullscreen mutators after Close changed signal: FullScreen=%v calls=%d", c.FullScreen(), calls)
	}
}

func TestFullscreenButtonF11LabelIconAndPreservesState(t *testing.T) {
	for _, dpr := range []float32{1, 2} {
		t.Run(fmt.Sprintf("DPR-%v", dpr), func(t *testing.T) {
			s, occs := newEmbedFixtureSession(t, 4)
			f := newFakeRenderer(false, true)
			pick := &fakePicker{found: true, result: viewer.PickResult{Kind: viewer.PickAtom, Atom: occs[0]}}
			clicks := 0
			c, err := New(Options{
				Session: s, Renderer: f, Picker: pick,
				OnClick: func(_, _ float32) { clicks++ },
			})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()

			tt := ui.NewTester(func() { c.View().Style(style.Width(480), style.Height(340)) }, 600, 440)
			defer tt.Close()
			p := onlyPresenter(t, c)
			tt.SetScale(dpr)
			settleLatest(t, tt, p)
			tt.MoveTo(ui.Point{X: 2, Y: 2})
			tt.Frame()

			cam0 := orbitCamera(zoomCamera(s.Snapshot().Camera, -60), 40, -25)
			s.SetCamera(cam0)
			if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[1], occs[2]}); err != nil {
				t.Fatal(err)
			}
			settleLatest(t, tt, p)

			assertIconButton(t, tt, "Enter fullscreen", "Enter fullscreen")
			assertScaledIconInk(t, tt, "Enter fullscreen", 600)
			if p.fullScreenIcon() != icons.Maximize {
				t.Fatal("windowed fullscreen button icon is not Maximize")
			}
			r := viewportButtonRect(t, tt, "Enter fullscreen")
			imgEnter := tt.Image()

			if err := tt.Click("Enter fullscreen"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !c.FullScreen() {
				t.Fatal("fullscreen button did not set FullScreen")
			}
			assertIconButton(t, tt, "Exit fullscreen", "Exit fullscreen")
			assertScaledIconInk(t, tt, "Exit fullscreen", 600)
			if countViewportButton(tt, "Enter fullscreen") != 0 {
				t.Fatal("old Enter fullscreen label still present after entering")
			}
			if p.fullScreenIcon() != icons.Minimize {
				t.Fatal("fullscreen button icon did not switch to Minimize")
			}
			tt.MoveTo(ui.Point{X: 2, Y: 2})
			tt.Frame()
			imgExit := tt.Image()
			rScaled := scaleRect(r, float32(imgEnter.Bounds().Dx())/600)
			if diff := countRectPixelDiff(imgEnter, imgExit, rScaled); diff < 8 {
				t.Fatalf("Maximize -> Minimize icon ink diff only %d pixels", diff)
			}
			if got := s.Snapshot().Camera; got != cam0 {
				t.Fatalf("entering fullscreen moved camera: %+v -> %+v", cam0, got)
			}
			wantSelection(t, s, occs[1], occs[2])

			p.el.Focus()
			tt.Frame()
			tt.Key(0, ui.KeyF11)
			tt.Frame()
			if c.FullScreen() {
				t.Fatal("F11 did not exit fullscreen")
			}
			if !p.el.Focused() {
				t.Fatal("F11 lost viewport focus")
			}
			assertIconButton(t, tt, "Enter fullscreen", "Enter fullscreen")
			tt.MoveTo(ui.Point{X: 2, Y: 2})
			tt.Frame()
			imgBack := tt.Image()
			if diff := countRectPixelDiff(imgEnter, imgBack, rScaled); diff > 4 {
				t.Fatalf("Exit -> Enter icon did not restore Maximize ink: diff=%d", diff)
			}
			if s.Snapshot().Camera != cam0 || len(s.Snapshot().Selection.Atoms) != 2 {
				t.Fatal("F11 toggle changed camera or selection")
			}
			tt.Key(0, ui.KeyF11)
			tt.Frame()
			if !c.FullScreen() {
				t.Fatal("second F11 did not re-enter fullscreen")
			}
			if countFakePicker(pick) != 0 || clicks != 0 {
				t.Fatalf("fullscreen controls triggered canvas pick/OnClick: pick=%d onClick=%d", countFakePicker(pick), clicks)
			}
			if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
				t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
			}
		})
	}
}

func TestFullscreenAnimationLockUnmountRemountAndClose(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { c.View().Style(style.Width(420), style.Height(300)) })
	}, 520, 400)
	defer tt.Close()
	p1 := onlyPresenter(t, c)
	settleLatest(t, tt, p1)

	if !p1.onKey(ui.KeyEvent{Key: ui.KeyF11}) || !c.FullScreen() {
		t.Fatal("direct F11 onKey did not enter fullscreen")
	}
	p1.el.Focus()
	c.FitCamera()
	tt.Advance(32 * time.Millisecond)
	if !c.Animating() {
		t.Fatal("expected running camera animation")
	}
	// Viewport fullscreen button and F11 follow the animation lock.
	if err := tt.Click("Exit fullscreen"); err != nil {
		t.Fatal(err)
	}
	if p1.onKey(ui.KeyEvent{Key: ui.KeyF11}) {
		t.Fatal("F11 reported handled during animation lock")
	}
	_ = tt.Click("Exit fullscreen")
	if !c.FullScreen() {
		t.Fatal("locked fullscreen button/F11 exited fullscreen")
	}
	// Public host API still works directly and does not touch camera.
	c.SetFullScreen(false)
	if c.FullScreen() {
		t.Fatal("host SetFullScreen(false) blocked by animation")
	}
	if !c.Animating() {
		t.Fatal("SetFullScreen canceled running camera animation")
	}
	finishCameraAnimation(t, tt, c)

	// Fullscreen request state belongs to Component and survives remount.
	c.SetFullScreen(true)
	show.Set(false)
	tt.Frame()
	if mountedCount(c) != 0 || !p1.stopped() {
		t.Fatalf("unmount failed: mounts=%d stopped=%v", mountedCount(c), p1.stopped())
	}
	cam := s.Snapshot().Camera
	if p1.onKey(ui.KeyEvent{Key: ui.KeyF11}) {
		t.Fatal("unmounted presenter handled F11")
	}
	if c.FullScreen() != true || s.Snapshot().Camera != cam {
		t.Fatal("unmounted F11 mutated fullscreen or camera")
	}

	show.Set(true)
	tt.Frame()
	p2 := onlyPresenter(t, c)
	settleLatest(t, tt, p2)
	assertIconButton(t, tt, "Exit fullscreen", "Exit fullscreen")
	if p2.roam.Peek().active {
		t.Fatal("fresh mount inherited roam state")
	}

	c.SetFullScreen(false)
	tt.Frame()
	c.Close()
	if p2.onKey(ui.KeyEvent{Key: ui.KeyF11}) || p2.onKey(ui.KeyEvent{Key: ui.KeyEscape}) {
		t.Fatal("presenter handled keys after Close")
	}
	if c.FullScreen() {
		t.Fatal("FullScreen true after Close")
	}
	tt.Advance(time.Second)
	tt.Frame()
}

func scaleRect(r ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: r.X * k, Y: r.Y * k, W: r.W * k, H: r.H * k}
}

func assertScaledIconInk(t *testing.T, tt *ui.Tester, name string, windowWDIP float32) {
	t.Helper()
	img := tt.Image()
	k := float32(img.Bounds().Dx()) / windowWDIP
	r := scaleRect(viewportButtonRect(t, tt, name), k)
	bg := img.RGBAAt(int(r.X+r.W/2), int(r.Y+4*k))
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for y := int(r.Y + 4*k); y < int(r.Y+r.H-4*k); y++ {
		for x := int(r.X + 4*k); x < int(r.X+r.W-4*k); x++ {
			if img.RGBAAt(x, y) != bg {
				minX = min(minX, x)
				maxX = max(maxX, x)
				minY = min(minY, y)
				maxY = max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		t.Fatalf("button %q painted no icon pixels (DPR scale %v)", name, k)
	}
	if iw, ih := maxX-minX+1, maxY-minY+1; float32(iw) > 20*k || float32(ih) > 20*k {
		t.Errorf("button %q ink box %dx%d exceeds icon footprint", name, iw, ih)
	}
}
