package mygoview

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

var viewportButtonSpecs = []struct {
	name    string
	tooltip string
}{
	{"Reset view", "Reset view"},
	{"Fit Camera", "Fit Camera"},
	{"Clear Selection", "Clear Selection"},
	{"Enter fullscreen", "Enter fullscreen"},
	{"Zoom in", "Zoom in"},
	{"Zoom out", "Zoom out"},
}

func countViewportButton(tt *ui.Tester, name string) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name {
			n++
		}
	}
	return n
}

func viewportButtonRect(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("viewport button %q missing from accessibility tree", name)
	}
	return info.Bounds
}

func rectsIntersect(a, b ui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

func assertCloseRatio(t *testing.T, label string, got, want float64) {
	t.Helper()
	if want == 0 || math.Abs(got/want-1) > 1e-6 {
		t.Fatalf("%s = %.9f, want %.9f (ratio %.9f)", label, got, want, got/want)
	}
}

func TestViewportOverlayButtonsLayoutAccessibilityAndUniqueness(t *testing.T) {
	s := newControlsFixture(t, false, 4)
	comp, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer comp.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: comp})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Height(style.Fill))).Children(func() {
			comp.View().Style(style.Width(420), style.Height(300))
			ctls.View()
		})
	}, 640, 860)
	defer tt.Close()
	p := onlyPresenter(t, comp)
	settleLatest(t, tt, p)
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	comp.Invalidate()
	settleLatest(t, tt, p)
	tt.Frame()

	assertOverlay := func(step string) {
		t.Helper()
		vr := p.el.Bounds()
		rects := make(map[string]ui.Rect, len(viewportButtonSpecs))
		for _, spec := range viewportButtonSpecs {
			if got := countViewportButton(tt, spec.name); got != 1 {
				t.Fatalf("%s: %q button count = %d, want unique 1", step, spec.name, got)
			}
			assertIconButton(t, tt, spec.name, spec.tooltip)
			rects[spec.name] = viewportButtonRect(t, tt, spec.name)
		}

		reset, fit, clear := rects["Reset view"], rects["Fit Camera"], rects["Clear Selection"]
		fs := rects["Enter fullscreen"]
		zin, zout := rects["Zoom in"], rects["Zoom out"]

		right := vr.X + vr.W - viewportOverlayMarginDIP - viewportButtonSizeDIP
		if math.Abs(float64(reset.X-right)) > 1 {
			t.Fatalf("%s: Reset x = %v, want right margin near %v (vp=%+v)", step, reset.X, right, vr)
		}
		if math.Abs(float64(reset.Y-(vr.Y+viewportOverlayMarginDIP))) > 1 {
			t.Fatalf("%s: Reset y = %v, want top margin near %v", step, reset.Y, vr.Y+viewportOverlayMarginDIP)
		}
		if math.Abs(float64(reset.X-fit.X)) > 0.5 || math.Abs(float64(reset.X-clear.X)) > 0.5 || math.Abs(float64(reset.X-fs.X)) > 0.5 {
			t.Fatalf("%s: top-right group not vertically aligned: %+v %+v %+v %+v", step, reset, fit, clear, fs)
		}
		if !(reset.Y < fit.Y && fit.Y < clear.Y && clear.Y < fs.Y) {
			t.Fatalf("%s: top-right order = Reset(%v) Fit(%v) Clear(%v) FS(%v), want Reset<Fit<Clear<FS", step, reset.Y, fit.Y, clear.Y, fs.Y)
		}
		gap1 := fit.Y - (reset.Y + reset.H)
		gap2 := clear.Y - (fit.Y + fit.H)
		gapFS := fs.Y - (clear.Y + clear.H)
		if gapFS <= 0 || math.Abs(float64(gapFS-gap1)) > 0.5 {
			t.Fatalf("%s: fullscreen gap %v differs from top-right gap %v", step, gapFS, gap1)
		}
		if gap1 <= 0 || math.Abs(float64(gap1-gap2)) > 0.5 {
			t.Fatalf("%s: top-right gaps not uniform: %v, %v", step, gap1, gap2)
		}

		if math.Abs(float64(zin.X-reset.X)) > 1 || math.Abs(float64(zout.X-reset.X)) > 0.5 {
			t.Fatalf("%s: zoom group not right-aligned with top-right group: zin=%+v zout=%+v reset=%+v", step, zin, zout, reset)
		}
		if !(zin.Y < zout.Y) {
			t.Fatalf("%s: zoom order = Zoom in(%v) Zoom out(%v), want Zoom in above Zoom out", step, zin.Y, zout.Y)
		}
		zgap := zout.Y - (zin.Y + zin.H)
		if math.Abs(float64(zgap-gap1)) > 0.5 {
			t.Fatalf("%s: zoom gap %v differs from top-right gap %v", step, zgap, gap1)
		}
		if math.Abs(float64(zout.Y+zout.H-(vr.Y+vr.H-viewportOverlayMarginDIP))) > 1 {
			t.Fatalf("%s: Zoom out bottom = %v, want bottom margin near %v", step, zout.Y+zout.H, vr.Y+vr.H-viewportOverlayMarginDIP)
		}
		for _, r := range rects {
			if r.X < vr.X || r.X+r.W > vr.X+vr.W || r.Y < vr.Y || r.Y+r.H > vr.Y+vr.H {
				t.Fatalf("%s: button rect %+v outside viewport %+v", step, r, vr)
			}
		}
		all := []ui.Rect{reset, fit, clear, fs, zin, zout}
		for i := range all {
			for j := i + 1; j < len(all); j++ {
				if rectsIntersect(all[i], all[j]) {
					t.Fatalf("%s: overlay buttons overlap: %+v and %+v", step, all[i], all[j])
				}
			}
		}

		d, err := s.MeasureDistance([]chem.AtomOccurrence{{BaseCellAtom: 1}}[0], chem.AtomOccurrence{BaseCellAtom: 2})
		if err != nil {
			t.Fatal(err)
		}
		hudText := fmt.Sprintf("Distance: %.3f Å", d)
		hudRect, ok := tt.Find(hudText)
		if !ok {
			t.Fatalf("%s: measurement HUD %q not found in %v", step, hudText, tt.Texts())
		}
		for name, r := range rects {
			if rectsIntersect(r, hudRect) {
				t.Fatalf("%s: button %q %+v overlaps measurement HUD %+v", step, name, r, hudRect)
			}
		}
		if hudRect.X+hudRect.W > zin.X {
			t.Fatalf("%s: left HUD %+v crosses into right zoom column x=%v", step, hudRect, zin.X)
		}
	}

	assertOverlay("DPR 1")
	for _, spec := range viewportButtonSpecs {
		assertIconOnlyInk(t, tt, spec.name)
	}

	tt.SetScale(2)
	settleLatest(t, tt, p)
	assertOverlay("DPR 2")

	// Controls keeps representation, supercell, and summaries, and never hosts
	// Fit or Clear buttons of its own.
	ttOnly := ui.NewTester(func() { ctls.View() }, 320, 400)
	defer ttOnly.Close()
	if countViewportButton(ttOnly, "Fit Camera") != 0 || countViewportButton(ttOnly, "Clear Selection") != 0 {
		t.Fatal("Controls-only panel still contains Fit Camera or Clear Selection buttons")
	}
	for _, label := range []string{"Ball and Stick", "Wireframe", "CPK"} {
		if !ttOnly.HasExactText(label) {
			t.Fatalf("Controls-only panel lost %q text", label)
		}
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestViewportFitAndClearButtonsBehavior(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	pick := &columnPicker{atoms: []chem.AtomOccurrence{{BaseCellAtom: 1}}}
	clicks := 0
	c, err := New(Options{
		Session:  s,
		Renderer: f,
		Picker:   pick,
		OnClick:  func(_, _ float32) { clicks++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(260)) }, 500, 360)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 2}, {BaseCellAtom: 3}}); err != nil {
		t.Fatal(err)
	}
	s.SetStyle(viewer.Style{Representation: viewer.RepresentationWireframe, AtomRadiusScale: 1, BondRadius: 0.2})
	preFit := orbitCamera(zoomCamera(s.Snapshot().Camera, 90), 75, 30)
	s.SetCamera(preFit)
	settleLatest(t, tt, p)

	// Fit Camera animates to the viewport-aware fit while preserving viewing
	// direction, selection, and representation.
	s.FitCameraToViewport(400, 260)
	wantFit := s.Snapshot().Camera
	s.SetCamera(preFit)

	if err := tt.Click("Fit Camera"); err != nil {
		t.Fatal(err)
	}
	if !c.Animating() {
		t.Fatal("viewport Fit Camera did not start an animation")
	}
	tt.Advance(cameraAnimDuration + 80*time.Millisecond)
	settleLatest(t, tt, p)
	snap := s.Snapshot()
	if snap.Camera != wantFit {
		t.Fatalf("viewport Fit Camera = %+v, want %+v", snap.Camera, wantFit)
	}
	if !vecClose(camDir(snap.Camera), camDir(preFit), 1e-5) {
		t.Fatalf("viewport Fit changed viewing direction: %v -> %v", camDir(preFit), camDir(snap.Camera))
	}
	if snap.Style.Representation != viewer.RepresentationWireframe || len(snap.Selection.Atoms) != 2 {
		t.Fatalf("Fit changed style or selection: %+v", snap)
	}

	// Clear Selection empties selection and hides measurement HUD without
	// touching the camera or starting a camera animation.
	camBeforeClear := s.Snapshot().Camera
	if !tt.HasText("Distance:") {
		t.Fatalf("expected measurement HUD before clear, texts=%v", tt.Texts())
	}
	callsBeforeClear := f.count()
	if err := tt.Click("Clear Selection"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	snap = s.Snapshot()
	if len(snap.Selection.Atoms) != 0 || snap.Selection.HasActive {
		t.Fatalf("viewport Clear Selection left %+v", snap.Selection)
	}
	if snap.Camera != camBeforeClear {
		t.Fatalf("viewport Clear Selection moved camera: %+v -> %+v", camBeforeClear, snap.Camera)
	}
	if c.Animating() {
		t.Fatal("Clear Selection started a camera animation")
	}
	if f.count() <= callsBeforeClear || f.lastCall(t).opts.Scale != 1 {
		t.Fatalf("Clear Selection did not render full-quality frame: calls %d -> %d scale=%v", callsBeforeClear, f.count(), f.lastCall(t).opts.Scale)
	}
	if tt.HasText("Distance:") {
		t.Fatalf("measurement HUD still visible after Clear Selection: %v", tt.Texts())
	}
	if pick.callCount() != 0 || clicks != 0 {
		t.Fatalf("Fit/Clear clicks reached canvas: pick=%d onClick=%d", pick.callCount(), clicks)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestViewportZoomButtonsRatioRoundTripAndRenderBudget(t *testing.T) {
	for _, dpr := range []float32{1, 2} {
		t.Run(fmt.Sprintf("DPR-%v", dpr), func(t *testing.T) {
			s, _ := newEmbedFixtureSession(t, 4)
			f := newFakeRenderer(false, true)
			pick := &columnPicker{atoms: []chem.AtomOccurrence{{BaseCellAtom: 1}}}
			c, err := New(Options{Session: s, Renderer: f, Picker: pick})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()

			tt := ui.NewTester(func() {
				c.View().Style(style.Width(1000), style.Height(800))
			}, 1100, 900)
			defer tt.Close()
			p := onlyPresenter(t, c)
			tt.SetScale(dpr)
			settleLatest(t, tt, p)

			cam0 := zoomCamera(orbitCamera(s.Snapshot().Camera, 35, -20), 40)
			cam0.OrthoHeight = 23
			s.SetCamera(cam0)
			s.SetStyle(viewer.Style{Representation: viewer.RepresentationSpaceFilling, AtomRadiusScale: 1, BondRadius: 0.2})
			if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 2}}); err != nil {
				t.Fatal(err)
			}
			settleLatest(t, tt, p)

			h0 := float64(cam0.OrthoHeight)
			wantZoomIn := zoomCamera(cam0, -zoomButtonScrollStep)

			callsBefore := f.count()
			if err := tt.Click("Zoom in"); err != nil {
				t.Fatal(err)
			}
			if !c.Animating() {
				t.Fatalf("DPR %v Zoom in button did not start a camera animation", dpr)
			}
			// Overlapping zoom button requests are ignored while animating.
			if err := tt.Click("Zoom out"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Zoom in"); err != nil {
				t.Fatal(err)
			}

			tt.Advance(32 * time.Millisecond)
			select {
			case <-p.jobPosted:
			case <-time.After(testTimeout):
				t.Fatalf("DPR %v timed out waiting for interactive zoom render", dpr)
			}
			tt.Frame() // deliver interactive frame; clock stays mid-animation
			midCam := s.Snapshot().Camera
			if !c.Animating() {
				t.Fatalf("DPR %v Zoom in finished during midpoint check", dpr)
			}
			if midCam.OrthoHeight <= wantZoomIn.OrthoHeight || midCam.OrthoHeight >= cam0.OrthoHeight {
				t.Fatalf("DPR %v Zoom in midpoint OrthoHeight = %v, want between %v and %v", dpr, midCam.OrthoHeight, wantZoomIn.OrthoHeight, cam0.OrthoHeight)
			}
			if midCam.Target != cam0.Target || midCam.Up != cam0.Up {
				t.Fatalf("DPR %v orthographic Zoom in midpoint moved Target/Up: before=%+v after=%+v", dpr, cam0, midCam)
			}
			f.mu.Lock()
			sawInteractive := false
			for _, call := range f.calls[callsBefore:] {
				if float64(call.opts.Scale) < 1 {
					sawInteractive = true
					assertInteractiveScale(t, call, 1)
				}
			}
			f.mu.Unlock()
			if !sawInteractive {
				t.Fatalf("DPR %v animated Zoom in did not render interactive pixel-budget frames", dpr)
			}

			tt.Advance(cameraAnimDuration)
			if c.Animating() {
				t.Fatalf("DPR %v animation still running after duration", dpr)
			}
			settleLatest(t, tt, p)
			camIn := s.Snapshot().Camera
			if camIn != wantZoomIn {
				t.Fatalf("DPR %v Zoom in camera = %+v, want exact zoomCamera(...,-120) = %+v", dpr, camIn, wantZoomIn)
			}
			assertCloseRatio(t, "Zoom in OrthoHeight", float64(camIn.OrthoHeight), h0*math.Exp(-0.24))
			if camIn.Target != cam0.Target || camIn.Eye != cam0.Eye || camIn.Up != cam0.Up {
				t.Fatalf("orthographic Zoom in moved Eye/Target/Up: before=%+v after=%+v", cam0, camIn)
			}
			if snap := s.Snapshot(); snap.Style.Representation != viewer.RepresentationSpaceFilling || len(snap.Selection.Atoms) != 1 {
				t.Fatalf("Zoom changed style or selection: %+v", snap)
			}
			tt.Advance(interactiveIdleDelay + 32*time.Millisecond)
			settleLatest(t, tt, p)
			if got := f.lastCall(t).opts.Scale; got != 1 {
				t.Fatalf("post-zoom full-quality scale = %v, want 1", got)
			}
			if p.interacting {
				t.Fatal("presenter still marked interacting after zoom animation completed")
			}

			// Zoom out animates back to the starting OrthoHeight.
			if err := tt.Click("Zoom out"); err != nil {
				t.Fatal(err)
			}
			finishCameraAnimation(t, tt, c)
			camOut := s.Snapshot().Camera
			assertCloseRatio(t, "Zoom in -> Zoom out round trip OrthoHeight", float64(camOut.OrthoHeight), h0)
			if camOut.Target != cam0.Target || camOut.Eye != cam0.Eye || camOut.Up != cam0.Up {
				t.Fatalf("Zoom round trip moved Eye/Target/Up: %+v vs %+v", cam0, camOut)
			}

			// Sequential steps compound by exp(∓0.24); overlapping steps within
			// one animation window are ignored.
			for range 2 {
				if err := tt.Click("Zoom out"); err != nil {
					t.Fatal(err)
				}
				_ = tt.Click("Zoom out") // overlapping: ignored
				finishCameraAnimation(t, tt, c)
			}
			assertCloseRatio(t, "two sequential Zoom out steps OrthoHeight", float64(s.Snapshot().Camera.OrthoHeight), h0*math.Exp(0.48))
			for range 2 {
				if err := tt.Click("Zoom in"); err != nil {
					t.Fatal(err)
				}
				finishCameraAnimation(t, tt, c)
			}
			assertCloseRatio(t, "two-step round trip OrthoHeight", float64(s.Snapshot().Camera.OrthoHeight), h0)

			if info, ok := tt.AccessByRole(ui.RoleButton, "Zoom in"); !ok || math.Abs(float64(info.Bounds.W-28)) > 1 {
				t.Fatalf("DPR %v Zoom in DIP bounds = %+v, want 28x28", dpr, info.Bounds)
			}
			if pick.callCount() != 0 {
				t.Fatalf("Zoom clicks triggered picks: %d", pick.callCount())
			}
			if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
				t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
			}
		})
	}
}

func TestViewportButtonsAnimationLockCloseAndUnmount(t *testing.T) {
	t.Run("animation lock ignores all five buttons and unlocks cleanly", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(360), style.Height(240)) }, 440, 320)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}); err != nil {
			t.Fatal(err)
		}
		start := orbitCamera(zoomCamera(s.Snapshot().Camera, -150), 80, 40)
		s.SetCamera(start)
		s.FitCameraToViewport(360, 240)
		wantEndpoint := s.Snapshot().Camera
		s.SetCamera(start)

		if err := tt.Click("Fit Camera"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(48 * time.Millisecond)
		if !c.Animating() {
			t.Fatal("expected active Fit animation")
		}

		// Direct presenter handlers must be exact no-ops without clock movement.
		camLocked := s.Snapshot().Camera
		p.zoomBy(-zoomButtonScrollStep)
		p.zoomBy(zoomButtonScrollStep)
		p.clearSelection()
		p.fitView()
		p.resetView()
		p.toggleFullScreen()
		if c.FullScreen() {
			t.Fatal("locked toggleFullScreen handler changed fullscreen state")
		}
		if s.Snapshot().Camera != camLocked {
			t.Fatalf("locked presenter handlers moved camera: %+v -> %+v", camLocked, s.Snapshot().Camera)
		}
		if len(s.Snapshot().Selection.Atoms) != 2 {
			t.Fatal("locked clearSelection handler changed selection")
		}

		// Real button clicks during the animation are also ignored: Clear leaves
		// selection intact and overlapping Fit/Reset/Zoom preserve the endpoint.
		for _, name := range []string{"Clear Selection", "Zoom in", "Zoom out", "Reset view", "Fit Camera", "Enter fullscreen"} {
			_ = tt.Click(name)
			if len(s.Snapshot().Selection.Atoms) != 2 {
				t.Fatalf("clicking %q during animation cleared selection", name)
			}
		}
		tt.Advance(cameraAnimDuration + 100*time.Millisecond)
		settleLatest(t, tt, p)
		if c.Animating() {
			t.Fatal("animation still running after duration")
		}
		if got := s.Snapshot().Camera; got != wantEndpoint {
			t.Fatalf("endpoint after locked clicks = %+v, want %+v", got, wantEndpoint)
		}

		// Unlocked Zoom in works again after the animation.
		hBefore := float64(s.Snapshot().Camera.OrthoHeight)
		if err := tt.Click("Zoom in"); err != nil {
			t.Fatal(err)
		}
		finishCameraAnimation(t, tt, c)
		assertCloseRatio(t, "post-unlock Zoom in OrthoHeight", float64(s.Snapshot().Camera.OrthoHeight), hBefore*math.Exp(-0.24))
	})

	t.Run("Close and unmount stop zoom and selection handlers", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		f := newFakeRenderer(false, true)
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		show := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Show(show, func() {
				c.View().Style(style.Width(300), style.Height(200))
			})
		}, 400, 300)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		show.Set(false)
		tt.Frame()
		if mountedCount(c) != 0 || !p.stopped() {
			t.Fatalf("after unmount mounts=%d stopped=%v, want 0 and true", mountedCount(c), p.stopped())
		}
		camAfterUnmount := s.Snapshot().Camera
		p.zoomBy(-zoomButtonScrollStep)
		p.clearSelection()
		if s.Snapshot().Camera != camAfterUnmount {
			t.Fatal("unmounted presenter zoom changed session camera")
		}
		tt.Advance(time.Second)
		tt.Frame()

		// Remount and then Close the Component.
		show.Set(true)
		tt.Frame()
		p2 := onlyPresenter(t, c)
		settleLatest(t, tt, p2)
		camBeforeClose := s.Snapshot().Camera
		if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}}); err != nil {
			t.Fatal(err)
		}
		c.Close()
		callsAtClose := f.count()
		p2.zoomBy(-zoomButtonScrollStep)
		p2.clearSelection()
		p2.fitView()
		p2.resetView()
		if s.Snapshot().Camera != camBeforeClose || len(s.Snapshot().Selection.Atoms) != 1 {
			t.Fatal("handlers after Close mutated session camera or selection")
		}
		tt.Advance(time.Second)
		for range 3 {
			tt.Frame()
		}
		if f.count() != callsAtClose {
			t.Fatalf("handlers after Close scheduled renders: %d -> %d", callsAtClose, f.count())
		}
	})
}

func TestViewportButtonsClickThroughAndMultiMount(t *testing.T) {
	t.Run("button clicks never reach canvas pick or OnClick", func(t *testing.T) {
		for _, dpr := range []float32{1, 2} {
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
			tt := ui.NewTester(func() { c.View().Style(style.Width(360), style.Height(280)) }, 440, 360)
			p := onlyPresenter(t, c)
			tt.SetScale(dpr)
			settleLatest(t, tt, p)

			for _, name := range []string{"Reset view", "Fit Camera", "Clear Selection", "Enter fullscreen", "Zoom in", "Zoom out"} {
				r := viewportButtonRect(t, tt, name)
				// Click center and inset corner points inside each button.
				for _, pt := range []ui.Point{
					{X: r.X + r.W/2, Y: r.Y + r.H/2},
					{X: r.X + 4, Y: r.Y + 4},
					{X: r.X + r.W - 4, Y: r.Y + r.H - 4},
				} {
					tt.ClickAt(pt)
				}
				tt.Advance(cameraAnimDuration + 80*time.Millisecond)
				settleLatest(t, tt, p)
			}
			if countFakePicker(pick) != 0 || clicks != 0 {
				t.Fatalf("DPR %v overlay button clicks reached canvas: picks=%d onClick=%d", dpr, countFakePicker(pick), clicks)
			}

			// The gap between buttons belongs to a PassThrough column, so canvas
			// input in the gap still reaches the viewport (OnClick fires).
			reset, fit := viewportButtonRect(t, tt, "Reset view"), viewportButtonRect(t, tt, "Fit Camera")
			gapY := (reset.Y + reset.H + fit.Y) / 2
			tt.ClickAt(ui.Point{X: reset.X + reset.W/2, Y: gapY})
			if clicks != 1 {
				t.Fatalf("click in button-group gap OnClick count = %d, want 1 (gap should pass through to canvas)", clicks)
			}
			tt.Close()
			c.Close()
		}
	})

	t.Run("multi-mount buttons act once on shared session and survive sibling unmount", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 4)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		showFirst := ui.NewSignal(true)
		var el1, el2 ui.Element
		tt := ui.NewTester(func() {
			ui.Row().Children(func() {
				ui.Show(showFirst, func() {
					el1 = c.View().Style(style.Width(260), style.Height(240))
				})
				el2 = c.View().Style(style.Width(320), style.Height(260))
			})
		}, 700, 360)
		defer tt.Close()
		for _, p := range livePresenters(c) {
			settleLatest(t, tt, p)
		}
		tt.Frame()

		for _, name := range []string{"Reset view", "Fit Camera", "Clear Selection", "Enter fullscreen", "Zoom in", "Zoom out"} {
			if got := countViewportButton(tt, name); got != 2 {
				t.Fatalf("two mounts: %q button count = %d, want 2", name, got)
			}
		}
		var zinRects []ui.Rect
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == "Zoom in" {
				zinRects = append(zinRects, info.Bounds)
			}
		}
		r1 := el1.Bounds()
		r2 := el2.Bounds()
		var btn1, btn2 ui.Rect
		for _, r := range zinRects {
			if r.X >= r1.X && r.X+r.W <= r1.X+r1.W {
				btn1 = r
			} else if r.X >= r2.X && r.X+r.W <= r2.X+r2.W {
				btn2 = r
			}
		}
		if btn1.W == 0 || btn2.W == 0 {
			t.Fatalf("could not attribute Zoom in rects %+v to mounts %+v and %+v", zinRects, r1, r2)
		}

		h0 := float64(s.Snapshot().Camera.OrthoHeight)
		tt.ClickAt(btn2.Center())
		finishCameraAnimation(t, tt, c)
		assertCloseRatio(t, "second mount Zoom in single step", float64(s.Snapshot().Camera.OrthoHeight), h0*math.Exp(-0.24))
		tt.ClickAt(btn1.Center())
		finishCameraAnimation(t, tt, c)
		assertCloseRatio(t, "first mount Zoom in single step", float64(s.Snapshot().Camera.OrthoHeight), h0*math.Exp(-0.48))

		showFirst.Set(false)
		tt.Frame()
		if mountedCount(c) != 1 || countViewportButton(tt, "Zoom in") != 1 {
			t.Fatalf("after first unmount mounts=%d Zoom in count=%d, want 1 and 1", mountedCount(c), countViewportButton(tt, "Zoom in"))
		}
		hBefore := float64(s.Snapshot().Camera.OrthoHeight)
		if err := tt.Click("Zoom in"); err != nil {
			t.Fatal(err)
		}
		finishCameraAnimation(t, tt, c)
		assertCloseRatio(t, "surviving mount Zoom in after sibling unmount", float64(s.Snapshot().Camera.OrthoHeight), hBefore*math.Exp(-0.24))

		for _, p := range livePresenters(c) {
			settleLatest(t, tt, p)
		}
		tt.Advance(interactiveIdleDelay + 32*time.Millisecond)
		settleLatest(t, tt, onlyPresenter(t, c))
		if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
			t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
		}
	})
}
