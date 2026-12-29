package mygoview

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func finishCameraAnimation(t *testing.T, tt *ui.Tester, c *Component) {
	t.Helper()
	tt.Advance(cameraAnimDuration + 6*cameraAnimTick)
	for _, p := range livePresenters(c) {
		settleLatest(t, tt, p)
	}
}

func forwardAngleFrom(a, b viewer.Camera) float64 {
	da := normVec(toF64(a.Target).sub(toF64(a.Eye)))
	db := normVec(toF64(b.Target).sub(toF64(b.Eye)))
	return math.Acos(min(max(da.dot(db), -1), 1))
}

func normVec(v vec3) vec3 {
	n := v.norm()
	if n.dot(n) == 0 {
		return vec3{0, 0, -1}
	}
	return n
}

func TestCameraAnimationResetMiddleShortestPathAndExactEnd(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.Width(360), style.Height(240)) }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	def := s.DefaultCamera()
	start := orbitCamera(def, float32(165*math.Pi/180/radiansPerDIP), 0)
	start = panCamera(start, 35, -20, 240)
	start = zoomCamera(start, 120)
	s.SetCamera(start)
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	s.SetStyle(viewer.Style{Representation: viewer.RepresentationSpaceFilling, AtomRadiusScale: 1, BondRadius: 0.2})

	c.ResetCamera()
	if !c.Animating() {
		t.Fatal("ResetCamera did not set Animating")
	}
	want := s.DefaultCamera()
	start = s.Snapshot().Camera

	prevAngle := forwardAngleFrom(start, want)
	angle0 := prevAngle
	if angle0 < 2 || angle0 > math.Pi {
		t.Fatalf("unexpected start angle from default: %v", angle0)
	}
	samples := 0
	for range 3 {
		tt.Advance(24 * time.Millisecond)
		if !c.Animating() {
			t.Fatalf("animation finished too early at sample %d", samples)
		}
		mid := s.Snapshot().Camera
		if mid == start || mid == want {
			t.Fatalf("intermediate frame %d equals an endpoint: %+v", samples, mid)
		}
		ang := forwardAngleFrom(mid, want)
		if ang >= prevAngle+1e-4 || ang < 0 || forwardAngleFrom(mid, start) > angle0 {
			t.Fatalf("rotation not monotonic on shortest arc: prev=%v now=%v total=%v", prevAngle, ang, angle0)
		}
		// Start is rotated +165 deg about +Y, so shortest arc never exceeds start.
		if forwardAngleFrom(mid, def) > angle0+1e-3 {
			t.Fatalf("mid deviated beyond start arc: %v > %v", forwardAngleFrom(mid, def), angle0)
		}
		prevAngle = ang
		samples++
	}
	midTarget := s.Snapshot().Camera.Target
	startT, endT := toF64(start.Target), toF64(want.Target)
	midT := toF64(midTarget)
	if midT.sub(startT).cross(endT.sub(startT)).length() > 1e-3 {
		t.Fatalf("Target interpolation left straight line: start=%v mid=%v end=%v", startT, midT, endT)
	}

	tt.Advance(cameraAnimDuration + 64*time.Millisecond)
	if c.Animating() {
		t.Fatal("Animating still true after duration")
	}
	got := s.Snapshot().Camera
	if got != want {
		t.Fatalf("final Reset camera = %+v, want exact %+v", got, want)
	}
	snap := s.Snapshot()
	if snap.Style.Representation != viewer.RepresentationSpaceFilling || len(snap.Selection.Atoms) != 1 || snap.Selection.Atoms[0].BaseCellAtom != 2 {
		t.Fatalf("Reset changed style or selection: %+v", snap)
	}

	settleLatest(t, tt, p)
	last := f.lastCall(t)
	if last.opts.Scale != 1 {
		t.Fatalf("final render scale = %v, want full user scale 1", last.opts.Scale)
	}
	callsAtIdle := f.count()
	camAtIdle := got
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if f.count() != callsAtIdle {
		t.Fatalf("idle animation rendered continuously: calls %d -> %d", callsAtIdle, f.count())
	}
	if s.Snapshot().Camera != camAtIdle || c.Animating() || tt.FrameRequested() {
		t.Fatalf("idle state busy: animating=%v frameRequested=%v", c.Animating(), tt.FrameRequested())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestCameraAnimationFitDPRAndViewport(t *testing.T) {
	for _, dpr := range []float32{1, 2} {
		s, _ := newEmbedFixtureSession(t, 4)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(func() { c.View().Style(style.Width(420), style.Height(180)) }, 560, 320)
		tt.SetScale(dpr)
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		start := orbitCamera(s.Snapshot().Camera, 80, -25)
		s.SetCamera(start)
		want := s.FittedCamera(420, 180)
		c.FitCamera()
		if !c.Animating() {
			t.Fatalf("DPR %v: FitCamera did not animate", dpr)
		}
		tt.Advance(48 * time.Millisecond)
		if !c.Animating() || s.Snapshot().Camera == want || s.Snapshot().Camera == start {
			t.Fatalf("DPR %v: expected mid-fit camera", dpr)
		}
		midDir := camDir(s.Snapshot().Camera)
		if !vecClose(midDir, camDir(start), 1e-4) {
			t.Fatalf("DPR %v: Fit changed direction mid-animation: %v -> %v", dpr, camDir(start), midDir)
		}
		tt.Advance(cameraAnimDuration + 64*time.Millisecond)
		if got := s.Snapshot().Camera; got != want {
			t.Fatalf("DPR %v: final Fit = %+v, want %v", dpr, got, want)
		}
		settleLatest(t, tt, p)
		tt.Close()
		c.Close()
	}
}

func TestCameraAnimationLocksInputsControlsAndOverlaps(t *testing.T) {
	s := newControlsFixture(t, true, 3)
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}}); err != nil {
		t.Fatal(err)
	}
	pick := &fakePicker{found: true, result: viewer.PickResult{
		Kind: viewer.PickAtom, Atom: chem.AtomOccurrence{BaseCellAtom: 2},
	}}
	clicks, timelineCalls := 0, 0
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true), Picker: pick, OnClick: func(_, _ float32) { clicks++ }})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: c})
	if err != nil {
		t.Fatal(err)
	}

	var el1 ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Children(func() {
				el1 = c.View().Style(style.Width(300), style.Height(200))
				c.View().Style(style.Width(220), style.Height(240))
			})
			ctls.View()
			ui.Button("Timeline Seek").Disabled(c.Animating).OnClick(func() { timelineCalls++ })
		})
	}, 640, 760)
	defer tt.Close()
	ps := livePresenters(c)
	for _, p := range ps {
		settleLatest(t, tt, p)
	}
	s.SetCamera(orbitCamera(s.Snapshot().Camera, 95, 35))
	wantReset := s.DefaultCamera()
	origRep := s.Snapshot().Style.Representation
	origSuper := s.Summary().Supercell

	c.ResetCamera()
	tt.Frame()
	if !c.Animating() {
		t.Fatal("expected active Reset animation")
	}
	midCam := s.Snapshot().Camera

	// Direct presenter handler invocations must not move the clock or camera.
	for _, p := range ps {
		p.onPointer(ui.PointerEvent{Kind: ui.PointerPress, Button: 0, X: 40, Y: 40})
		p.onPointer(ui.PointerEvent{Kind: ui.PointerMove, Button: 0, X: 90, Y: 80})
		p.onPointer(ui.PointerEvent{Kind: ui.PointerRelease, Button: 0, X: 90, Y: 80})
		if p.onScroll(ui.ScrollEvent{DY: -40}) {
			t.Fatal("scroll consumed during animation")
		}
		if p.onKey(ui.KeyEvent{Key: ui.KeyRight}) {
			t.Fatal("arrow key handled during animation")
		}
		p.resetView()
		p.fitView()
		p.clearSelection()
		p.zoomBy(-120)
		if p.pressed || p.dragging || p.interacting {
			t.Fatal("pointer/interactive state changed during animation lock")
		}
	}

	// Direct control handlers and overlapping Fit/Reset requests are ignored.
	ctls.setRepresentation(viewer.RepresentationSpaceFilling)
	ctls.stepSupercell(1)
	ctls.stepSupercell(-1)
	ctls.clearSelection()
	ctls.fitCamera()
	c.FitCamera()
	c.FitCameraToViewport(10, 10)
	c.ResetCamera()
	if s.Snapshot().Camera != midCam {
		t.Fatalf("locked handlers or overlap requests moved camera: %+v -> %+v", midCam, s.Snapshot().Camera)
	}

	for _, name := range []string{"CPK", "Wireframe", "Ball and Stick", "+", "Timeline Seek"} {
		info, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || !info.Disabled {
			t.Fatalf("control button %q not Disabled during animation: %+v found=%v", name, info, ok)
		}
	}
	// Viewport overlay buttons keep focus during the lock (so arrow pan works
	// after a click) and ignore activation through their handlers instead.
	for _, name := range []string{"Fit Camera", "Clear Selection", "Reset view", "Zoom in", "Zoom out"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Fatalf("viewport button %q missing from accessibility tree during animation", name)
		}
	}
	for _, name := range []string{"CPK", "+", "Fit Camera", "Clear Selection", "Reset view", "Zoom in", "Zoom out", "Timeline Seek"} {
		_ = tt.Click(name)
	}

	if s.Snapshot().Style.Representation != origRep || s.Summary().Supercell != origSuper {
		t.Fatalf("representation or supercell changed while locked: %v %v", s.Snapshot().Style.Representation, s.Summary().Supercell)
	}
	if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 1 {
		t.Fatalf("selection changed while locked: %+v", got)
	}
	if countFakePicker(pick) != 0 || clicks != 0 || timelineCalls != 0 {
		t.Fatalf("pick/click/timeline fired during lock: pick=%d click=%d timeline=%d", countFakePicker(pick), clicks, timelineCalls)
	}

	tt.Advance(cameraAnimDuration + 80*time.Millisecond)
	for _, p := range livePresenters(c) {
		settleLatest(t, tt, p)
	}
	if c.Animating() {
		t.Fatal("animation still running after completion")
	}
	if got := s.Snapshot().Camera; got != wantReset {
		t.Fatalf("final camera = %+v, want original Reset endpoint %v (overlap/input leaked)", got, wantReset)
	}
	if len(s.Snapshot().Selection.Atoms) != 1 {
		t.Fatal("selection not preserved after animation")
	}

	for _, name := range []string{"CPK", "Timeline Seek"} {
		info, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || info.Disabled {
			t.Fatalf("button %q still Disabled after animation: %+v found=%v", name, info, ok)
		}
	}

	// After completion pointer orbit, scroll zoom, keys, Fit and Timeline all work.
	beforeUnlock := s.Snapshot().Camera
	origin := winPoint(el1, 60, 60)
	tt.PressButton(origin, 0, 1)
	tt.MoveTo(ui.Point{X: origin.X + 50, Y: origin.Y + 20})
	tt.ReleaseButton(ui.Point{X: origin.X + 50, Y: origin.Y + 20}, 0)
	if s.Snapshot().Camera == beforeUnlock {
		t.Fatal("orbit still locked after animation")
	}
	afterOrbit := s.Snapshot().Camera
	tt.Scroll(origin, 0, -30)
	if s.Snapshot().Camera == afterOrbit {
		t.Fatal("zoom still locked after animation")
	}
	afterZoom := s.Snapshot().Camera
	tt.Key(0, ui.KeyRight)
	if !c.Animating() {
		t.Fatal("KeyRight after animation unlock did not start pan animation")
	}
	finishCameraAnimation(t, tt, c)
	if s.Snapshot().Camera == afterZoom {
		t.Fatal("key pan still locked after animation")
	}
	if err := tt.Click("Timeline Seek"); err != nil {
		t.Fatal(err)
	}
	if timelineCalls != 1 {
		t.Fatalf("Timeline control did not unlock: calls=%d", timelineCalls)
	}
	if err := tt.Click("Clear Selection"); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot().Selection.Atoms) != 0 {
		t.Fatal("Clear Selection still locked after animation")
	}
}

func winPoint(el ui.Element, lx, ly float32) ui.Point {
	x, y := el.LocalToWindow(lx, ly)
	return ui.Point{X: x, Y: y}
}

func countFakePicker(p *fakePicker) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func TestCameraAnimationRealCanvasEventsLocked(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	pick := &fakePicker{found: true, result: viewer.PickResult{
		Kind: viewer.PickAtom, Atom: chem.AtomOccurrence{BaseCellAtom: 1},
	}}
	clicks := 0
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true), Picker: pick, OnClick: func(_, _ float32) { clicks++ }})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var el1, el2 ui.Element
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			el1 = c.View().Style(style.Width(280), style.Height(200))
			el2 = c.View().Style(style.Width(260), style.Height(220))
		})
	}, 600, 280)
	defer tt.Close()
	for _, p := range livePresenters(c) {
		settleLatest(t, tt, p)
	}
	s.SetCamera(orbitCamera(s.Snapshot().Camera, 125, 35))
	want := s.DefaultCamera()

	c.ResetCamera()
	// Each Tester event advances 16 ms; keep total well inside 160 ms.
	p1Origin := winPoint(el1, 60, 60)
	tt.PressButton(p1Origin, 0, 1)
	tt.MoveTo(ui.Point{X: p1Origin.X + 40, Y: p1Origin.Y + 25})
	tt.ReleaseButton(ui.Point{X: p1Origin.X + 40, Y: p1Origin.Y + 25}, 0)
	tt.Scroll(winPoint(el2, 70, 70), 0, -30)
	tt.ClickAt(winPoint(el2, 80, 80))
	tt.Key(0, ui.KeyRight) // 96 ms elapsed in total, still inside 160 ms

	if !c.Animating() {
		t.Fatal("animation ended before canvas lock checks ran")
	}
	for _, p := range livePresenters(c) {
		if p.pressed || p.dragging || p.interacting {
			t.Fatal("canvas pointer state active during animation lock")
		}
	}
	if countFakePicker(pick) != 0 || clicks != 0 {
		t.Fatalf("canvas click/pick fired during lock: pick=%d clicks=%d", countFakePicker(pick), clicks)
	}
	tt.Advance(cameraAnimDuration + 64*time.Millisecond)
	if got := s.Snapshot().Camera; got != want {
		t.Fatalf("canvas input leaked into Reset trajectory: got %+v want %+v", got, want)
	}
	if len(s.Snapshot().Selection.Atoms) != 0 {
		t.Fatalf("canvas pick changed selection during animation: %+v", s.Snapshot().Selection)
	}
}

func TestCameraAnimationReduceMotionImmediate(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: c})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			c.View().Style(style.Width(320), style.Height(200))
			ctls.View()
		})
	}, 480, 520)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	tt.SetReduceMotion(true)

	s.SetCamera(orbitCamera(s.Snapshot().Camera, 110, 40))
	c.ResetCamera()
	if c.Animating() || s.Snapshot().Camera != s.DefaultCamera() {
		t.Fatalf("ReduceMotion Reset did not apply immediately: animating=%v cam=%+v", c.Animating(), s.Snapshot().Camera)
	}
	s.SetCamera(orbitCamera(s.Snapshot().Camera, 50, -20))
	wantFit := s.FittedCamera(320, 200)
	c.FitCamera()
	if c.Animating() || s.Snapshot().Camera != wantFit {
		t.Fatalf("ReduceMotion Fit did not apply immediately: %+v want %+v", s.Snapshot().Camera, wantFit)
	}
	ctls.setRepresentation(viewer.RepresentationWireframe)
	wantRepFit := s.FittedCamera(320, 200)
	if s.Snapshot().Style.Representation != viewer.RepresentationWireframe || s.Snapshot().Camera != wantRepFit || c.Animating() {
		t.Fatal("ReduceMotion representation change did not immediately fit")
	}
	settleLatest(t, tt, p)
}

func TestCameraAnimationInteractiveBudgetThenFullQuality(t *testing.T) {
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
	tt.SetScale(2)
	settleLatest(t, tt, p)

	s.SetCamera(orbitCamera(s.Snapshot().Camera, 130, 50))
	startCam := s.Snapshot().Camera
	callsBefore := f.count()
	c.ResetCamera()

	// Advance into the middle of the animation without running to completion.
	tt.Advance(32 * time.Millisecond)
	select {
	case <-p.jobPosted:
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for an interactive render during animation")
	}
	tt.Frame() // deliver the rendered interactive frame (+16 ms, still mid-animation)
	f.mu.Lock()
	interactiveSeen := false
	for _, call := range f.calls[callsBefore:] {
		if call.opts.Scale <= interactiveMaxScale && call.opts.Scale < 1 {
			interactiveSeen = true
		}
	}
	f.mu.Unlock()
	if !c.Animating() || s.Snapshot().Camera == startCam {
		t.Fatal("expected mid-animation state for interactive render check")
	}
	if !interactiveSeen {
		t.Fatalf("no interactive-budget render scheduled during animation: %+v", f.lastCall(t).opts)
	}

	tt.Advance(cameraAnimDuration + 64*time.Millisecond)
	settleLatest(t, tt, p)
	last := f.lastCall(t)
	if last.opts.Scale != 1 || last.bounds.Dx() != 800 || last.bounds.Dy() != 600 {
		t.Fatalf("final full-quality render = bounds %v scale %v, want 800x600 scale 1", last.bounds, last.opts.Scale)
	}
	calls := f.count()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if f.count() != calls {
		t.Fatalf("renders kept starting while idle: %d -> %d", calls, f.count())
	}
}

func TestCameraAnimationUnmountAndCancelCleanup(t *testing.T) {
	t.Run("last mount unmount cancels timer and remount works", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 3)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		visible := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Show(visible.Get, func() { c.View().Style(style.Width(320), style.Height(200)) })
		}, 400, 300)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		s.SetCamera(orbitCamera(s.Snapshot().Camera, 120, 30))
		c.ResetCamera()
		tt.Advance(32 * time.Millisecond)
		timersDuring := tt.Timers()
		camMid := s.Snapshot().Camera

		visible.Set(false)
		tt.Frame()
		if c.Animating() || mountedCount(c) != 0 {
			t.Fatalf("after unmount animating=%v mounts=%d", c.Animating(), mountedCount(c))
		}
		if tt.Timers() >= timersDuring {
			t.Fatalf("animation timer not removed on unmount: before=%d after=%d", timersDuring, tt.Timers())
		}
		waitWorkerDone(t, p)
		tt.Advance(300 * time.Millisecond)
		if s.Snapshot().Camera != camMid {
			t.Fatal("camera kept animating after last mount unmounted")
		}

		visible.Set(true)
		tt.Frame()
		if len(livePresenters(c)) != 1 {
			t.Fatal("remount did not create presenter")
		}
		c.ResetCamera()
		finishCameraAnimation(t, tt, c)
		if c.Animating() || s.Snapshot().Camera != s.DefaultCamera() {
			t.Fatal("remounted component did not animate Reset to endpoint")
		}
	})

	t.Run("partial unmount keeps animation alive for surviving mount", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 3)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		firstOn := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			ui.Row().Children(func() {
				ui.Show(firstOn.Get, func() { c.View().Style(style.Width(300), style.Height(180)) })
				c.View().Style(style.Width(220), style.Height(260))
			})
		}, 560, 360)
		defer tt.Close()
		for _, p := range livePresenters(c) {
			settleLatest(t, tt, p)
		}
		start := orbitCamera(s.Snapshot().Camera, 70, -20)
		s.SetCamera(start)
		want := s.FittedCamera(300, 180)
		c.FitCamera()
		tt.Advance(32 * time.Millisecond)
		firstOn.Set(false)
		tt.Frame()
		if !c.Animating() || mountedCount(c) != 1 {
			t.Fatalf("partial unmount stopped animation: animating=%v mounts=%d", c.Animating(), mountedCount(c))
		}
		tt.Advance(cameraAnimDuration + 64*time.Millisecond)
		if c.Animating() || s.Snapshot().Camera != want {
			t.Fatalf("surviving mount animation did not reach endpoint: %+v want %+v", s.Snapshot().Camera, want)
		}
	})

	t.Run("explicit cancel stops timer and unlocks", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 3)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(320), style.Height(200)) }, 400, 300)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		s.SetCamera(orbitCamera(s.Snapshot().Camera, 90, 10))
		c.ResetCamera()
		tt.Advance(48 * time.Millisecond)
		mid := s.Snapshot().Camera
		c.CancelCameraAnimation()
		if c.Animating() {
			t.Fatal("CancelCameraAnimation left Animating true")
		}
		tt.Advance(300 * time.Millisecond)
		settleLatest(t, tt, p)
		if s.Snapshot().Camera != mid {
			t.Fatalf("camera changed after cancel: %+v vs %+v", s.Snapshot().Camera, mid)
		}
		if info, ok := tt.AccessByRole(ui.RoleButton, "Reset view"); !ok || info.Disabled {
			t.Fatalf("Reset button state wrong after cancel: %+v ok=%v", info, ok)
		}
	})

	t.Run("unmounted FitCamera uses 1:1 fallback immediately", func(t *testing.T) {
		s, _ := newEmbedFixtureSession(t, 3)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		start := orbitCamera(s.Snapshot().Camera, 65, 20)
		s.SetCamera(start)
		wantFit := s.FittedCamera(0, 0)
		c.FitCamera()
		if c.Animating() || s.Snapshot().Camera != wantFit {
			t.Fatalf("unmounted FitCamera fallback = %+v, want %+v", s.Snapshot().Camera, wantFit)
		}
		c.ResetCamera()
		if c.Animating() || s.Snapshot().Camera != s.DefaultCamera() {
			t.Fatal("unmounted ResetCamera fallback failed")
		}
	})
}

func TestCameraAnimationCloseFromGoroutineCleansUp(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 3)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { c.View().Style(style.Width(320), style.Height(200)) }, 400, 300)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	s.SetCamera(orbitCamera(s.Snapshot().Camera, 110, 20))
	c.ResetCamera()
	tt.Advance(48 * time.Millisecond)
	if !c.Animating() {
		t.Fatal("expected running animation before Close")
	}

	done := make(chan struct{})
	go func() {
		c.Close()
		close(done)
	}()
	<-done
	if c.Animating() {
		t.Fatal("Animating still true immediately after Close")
	}
	tt.Frame()
	tt.Frame()
	waitWorkerDone(t, p)
	camAfterClose := s.Snapshot().Camera
	callsAfterClose := f.count()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if s.Snapshot().Camera != camAfterClose || f.count() != callsAfterClose {
		t.Fatalf("animation continued after Close: camEqual=%v calls %d->%d", s.Snapshot().Camera == camAfterClose, callsAfterClose, f.count())
	}
	if c.Animating() || tt.FrameRequested() {
		t.Fatal("close left animation or frame requests active")
	}
	c.Close() // idempotent
}

func TestCameraAnimationAfterRepresentationAndSupercellChanges(t *testing.T) {
	s := newControlsFixture(t, true, 3)
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	comp, _, ctls, tt, _ := mountControlsAndCanvas(t, s)

	start := orbitCamera(s.Snapshot().Camera, 85, 30)
	s.SetCamera(start)

	// Expected Fit endpoints for the unchanged orientation and new scenes.
	s.SetStyle(viewer.Style{Representation: viewer.RepresentationSpaceFilling, AtomRadiusScale: 1, BondRadius: 0.2})
	s.SetCamera(start)
	wantRepFit := s.FittedCamera(420, 180)
	s.SetStyle(viewer.Style{Representation: viewer.RepresentationBallAndStick, AtomRadiusScale: 1, BondRadius: 0.2})
	s.SetCamera(start)

	ctls.setRepresentation(viewer.RepresentationSpaceFilling)
	if !comp.Animating() {
		t.Fatal("representation change did not start animated Fit")
	}
	if s.Snapshot().Style.Representation != viewer.RepresentationSpaceFilling {
		t.Fatal("representation change did not apply immediately")
	}
	tt.Advance(32 * time.Millisecond)
	if !comp.Animating() {
		t.Fatal("representation Fit ended too early")
	}
	midCam := s.Snapshot().Camera
	if !vecClose(camDir(midCam), camDir(start), 1e-4) || midCam == wantRepFit {
		t.Fatalf("unexpected mid representation Fit camera: %+v", midCam)
	}
	ctls.fitCamera() // ignored while running
	tt.Advance(cameraAnimDuration + 64*time.Millisecond)
	if comp.Animating() || s.Snapshot().Camera != wantRepFit {
		t.Fatalf("representation Fit endpoint = %+v, want %+v", s.Snapshot().Camera, wantRepFit)
	}

	s.SetCamera(start)
	ctls.stepSupercell(1)
	if !comp.Animating() || s.Summary().Supercell != [3]int{2, 2, 2} {
		t.Fatal("supercell change did not start animated Fit")
	}
	tt.Advance(cameraAnimDuration + 64*time.Millisecond)
	if comp.Animating() {
		t.Fatal("supercell Fit still animating after duration")
	}
	gotDir := camDir(s.Snapshot().Camera)
	if !vecClose(gotDir, camDir(start), 1e-4) {
		t.Fatalf("supercell Fit changed direction: %v -> %v", camDir(start), gotDir)
	}
	if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 2 {
		t.Fatalf("Fit after scene changes lost selection: %+v", got)
	}
	finishCameraAnimation(t, tt, comp)
	for _, p := range livePresenters(comp) {
		settleLatest(t, tt, p)
	}
}
