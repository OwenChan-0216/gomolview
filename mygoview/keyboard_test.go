package mygoview

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func pressRawCode(t *testing.T, tt *ui.Tester, mods ui.Modifiers, code ui.KeyCode) bool {
	t.Helper()
	took := tt.CodeDown(mods, code)
	tt.CodeUp(0, code)
	tt.Frame()
	return took
}

func TestViewportShortcutKeysResetFitZoomAndModifiers(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(280)) }, 500, 380)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	p.el.Focus()
	tt.Frame()

	// F5 animates to DefaultCamera.
	startCam := orbitCamera(zoomCamera(s.DefaultCamera(), -220), 70, -35)
	s.SetCamera(startCam)
	tt.Key(0, ui.KeyF5)
	if !c.Animating() {
		t.Fatal("F5 did not start Reset camera animation")
	}
	wantDef := s.DefaultCamera()
	tt.Advance(40 * time.Millisecond)
	if got := s.Snapshot().Camera; got == wantDef {
		t.Fatal("F5 Reset applied endpoint instantly instead of animating")
	}
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; got != wantDef {
		t.Fatalf("F5 Reset endpoint = %+v, want %+v", got, wantDef)
	}
	if !p.el.Focused() {
		t.Fatal("F5 lost viewport focus")
	}

	// Ctrl+F animates to the viewport-aware FitCamera.
	custom := orbitCamera(zoomCamera(s.DefaultCamera(), 140), -55, 30)
	s.SetCamera(custom)
	s.FitCameraToViewport(400, 280)
	wantFit := s.Snapshot().Camera
	s.SetCamera(custom)

	tt.Key(ui.Ctrl, ui.KeyF)
	if !c.Animating() {
		t.Fatal("Ctrl+F did not start Fit camera animation")
	}
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; got != wantFit {
		t.Fatalf("Ctrl+F Fit endpoint = %+v, want %+v", got, wantFit)
	}

	// Ctrl + main Equal / Shift+Equal (Plus) / Minus and numpad Add/Subtract.
	zoomCases := []struct {
		name string
		ev   ui.KeyEvent
		want float32
	}{
		{"Ctrl+Equal", ui.KeyEvent{Key: ui.KeyEqual, Mods: ui.Ctrl}, -zoomButtonScrollStep},
		{"Ctrl+Shift+Equal(Plus)", ui.KeyEvent{Key: ui.KeyEqual, Mods: ui.Ctrl | ui.Shift}, -zoomButtonScrollStep},
		{"Ctrl+Minus", ui.KeyEvent{Key: ui.KeyMinus, Mods: ui.Ctrl}, zoomButtonScrollStep},
		{"Ctrl+NumpadAdd code", ui.KeyEvent{Key: ui.KeyUnknown, Code: ui.CodeNumpadAdd, Mods: ui.Ctrl}, -zoomButtonScrollStep},
		{"Ctrl+NumpadAdd with KeyEqual", ui.KeyEvent{Key: ui.KeyEqual, Code: ui.CodeNumpadAdd, Mods: ui.Ctrl}, -zoomButtonScrollStep},
		{"Ctrl+NumpadSubtract code", ui.KeyEvent{Key: ui.KeyUnknown, Code: ui.CodeNumpadSubtract, Mods: ui.Ctrl}, zoomButtonScrollStep},
		{"Ctrl+NumpadSubtract with KeyMinus", ui.KeyEvent{Key: ui.KeyMinus, Code: ui.CodeNumpadSubtract, Mods: ui.Ctrl}, zoomButtonScrollStep},
	}
	for _, tc := range zoomCases {
		t.Run(tc.name, func(t *testing.T) {
			before := orbitCamera(zoomCamera(s.DefaultCamera(), 30), 12, -8)
			s.SetCamera(before)
			if !p.onKey(tc.ev) {
				t.Fatalf("%s not handled by onKey", tc.name)
			}
			if !c.Animating() {
				t.Fatalf("%s zoom was instant, expected 160ms animation", tc.name)
			}
			want := zoomCamera(before, tc.want)
			finishCameraAnimation(t, tt, c)
			if got := s.Snapshot().Camera; got != want {
				t.Fatalf("%s endpoint = %+v, want %+v", tc.name, got, want)
			}
			if !p.el.Focused() {
				t.Fatalf("%s lost viewport focus", tc.name)
			}
		})
	}

	// End-to-end key delivery through MyGo Tester for Ctrl+Equal, Ctrl+Minus,
	// and raw numpad Add/Subtract codes.
	for _, k := range []ui.Key{ui.KeyEqual, ui.KeyMinus} {
		before := s.Snapshot().Camera
		tt.Key(ui.Ctrl, k)
		if !c.Animating() {
			t.Fatalf("tt.Key Ctrl+%v did not start zoom animation", k)
		}
		finishCameraAnimation(t, tt, c)
		_ = before
	}
	s.SetCamera(s.DefaultCamera())
	wantNumpadIn := zoomCamera(s.DefaultCamera(), -zoomButtonScrollStep)
	wantNumpadBack := zoomCamera(wantNumpadIn, zoomButtonScrollStep)
	if !pressRawCode(t, tt, ui.Ctrl, ui.CodeNumpadAdd) {
		t.Fatal("raw Ctrl+NumpadAdd not consumed by viewport")
	}
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; got != wantNumpadIn {
		t.Fatalf("raw Ctrl+NumpadAdd camera = %+v, want %+v", got, wantNumpadIn)
	}
	if !pressRawCode(t, tt, ui.Ctrl, ui.CodeNumpadSubtract) {
		t.Fatal("raw Ctrl+NumpadSubtract not consumed by viewport")
	}
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; got != wantNumpadBack {
		t.Fatalf("raw Ctrl+NumpadSubtract round trip = %+v, want %+v", got, wantNumpadBack)
	}

	// Wrong modifier combinations are left alone (return false, no camera move).
	camBefore := s.Snapshot().Camera
	rejected := []ui.KeyEvent{
		{Key: ui.KeyEqual, Code: ui.CodeNumpadAdd, Mods: 0}, // numpad without Ctrl
		{Key: ui.KeyMinus, Mods: 0},
		{Key: ui.KeyEqual, Mods: ui.Ctrl | ui.Alt},
		{Key: ui.KeyMinus, Mods: ui.Ctrl | ui.Super},
		{Key: ui.KeyEqual, Mods: ui.Alt},
		{Key: ui.KeyF, Mods: 0},
		{Key: ui.KeyF, Mods: ui.Ctrl | ui.Alt},
		{Key: ui.KeyRight, Mods: ui.Ctrl},
		{Key: ui.KeyA, Mods: ui.Ctrl},
		{Key: ui.KeyW, Mods: ui.Alt},
	}
	for _, ev := range rejected {
		if p.onKey(ev) {
			t.Fatalf("unexpected handled key event %+v", ev)
		}
	}
	if s.Snapshot().Camera != camBefore {
		t.Fatal("rejected modifier chords moved camera")
	}
}

func TestViewportZoomPerspectiveReduceMotionWheelAndOverlap(t *testing.T) {
	t.Run("perspective zoom animates distance and preserves Target/Up/direction", func(t *testing.T) {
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

		cam0 := s.DefaultCamera()
		cam0.Projection = viewer.ProjectionPerspective
		cam0.FovY = 0.7
		s.SetCamera(cam0)

		p.zoomBy(-zoomButtonScrollStep)
		if !c.Animating() {
			t.Fatal("perspective zoomBy did not animate")
		}
		tt.Advance(64 * time.Millisecond)
		mid := s.Snapshot().Camera
		d0 := toF64(cam0.Eye).sub(toF64(cam0.Target)).length()
		dMid := toF64(mid.Eye).sub(toF64(mid.Target)).length()
		dTarget := toF64(zoomCamera(cam0, -zoomButtonScrollStep).Eye).sub(toF64(cam0.Target)).length()
		if !(dMid < d0 && dMid > dTarget) {
			t.Fatalf("perspective mid distance %v not between %v and %v", dMid, d0, dTarget)
		}
		if mid.Target != cam0.Target || toF64(mid.Up).sub(toF64(cam0.Up)).length() > 1e-5 {
			t.Fatalf("perspective zoom moved Target/Up: %+v -> %+v", cam0, mid)
		}
		finishCameraAnimation(t, tt, c)
		want := zoomCamera(cam0, -zoomButtonScrollStep)
		if got := s.Snapshot().Camera; got != want {
			t.Fatalf("perspective zoom endpoint = %+v, want %+v", got, want)
		}
	})

	t.Run("ReduceMotion applies zoom instantly at full quality", func(t *testing.T) {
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
		tt.SetReduceMotion(true)
		settleLatest(t, tt, p)

		before := s.Snapshot().Camera
		want := zoomCamera(before, -zoomButtonScrollStep)
		if err := tt.Click("Zoom in"); err != nil {
			t.Fatal(err)
		}
		if c.Animating() || s.Snapshot().Camera != want {
			t.Fatalf("ReduceMotion Zoom in not immediate: animating=%v got=%+v want=%+v", c.Animating(), s.Snapshot().Camera, want)
		}
		settleLatest(t, tt, p)
		if got := f.lastCall(t).opts.Scale; got != 1 {
			t.Fatalf("ReduceMotion zoom scale = %v, want 1", got)
		}
		p.el.Focus()
		tt.Key(ui.Ctrl, ui.KeyMinus)
		wantBack := zoomCamera(want, zoomButtonScrollStep)
		if c.Animating() || s.Snapshot().Camera != wantBack {
			t.Fatalf("ReduceMotion Ctrl+Minus not immediate: %+v want %+v", s.Snapshot().Camera, wantBack)
		}
	})

	t.Run("wheel zoom stays immediate and unanimated", func(t *testing.T) {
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

		before := s.Snapshot().Camera
		if !p.onScroll(ui.ScrollEvent{DY: -60}) {
			t.Fatal("wheel scroll not handled")
		}
		if c.Animating() || s.Snapshot().Camera != zoomCamera(before, -60) {
			t.Fatal("wheel zoom did not apply immediately")
		}
		p.endInteraction()
	})
}

func TestViewportWASDAndIJKLKeys(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View().Style(style.Width(500), style.Height(360)) }, 600, 460)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	cam0 := viewer.Camera{
		Projection: viewer.ProjectionOrthographic, Eye: viewer.Vec3{0, 0, 10}, Target: viewer.Vec3{0, 0, 0},
		Up: viewer.Vec3{0, 1, 0}, OrthoHeight: 12, Near: 0.1, Far: 100,
	}
	s.SetCamera(cam0)

	// WASD matches arrow pan exactly at animated endpoints.
	panPairs := [][2]ui.Key{
		{ui.KeyW, ui.KeyUp},
		{ui.KeyA, ui.KeyLeft},
		{ui.KeyS, ui.KeyDown},
		{ui.KeyD, ui.KeyRight},
	}
	for _, pair := range panPairs {
		p.el.Focus()
		s.SetCamera(cam0)
		tt.Key(0, pair[0])
		if !c.Animating() {
			t.Fatalf("pan key %v did not animate", pair[0])
		}
		finishCameraAnimation(t, tt, c)
		gotWASD := s.Snapshot().Camera
		s.SetCamera(cam0)
		tt.Key(0, pair[1])
		if !c.Animating() {
			t.Fatalf("arrow key %v did not animate", pair[1])
		}
		finishCameraAnimation(t, tt, c)
		gotArrow := s.Snapshot().Camera
		if gotWASD != gotArrow || gotWASD == cam0 {
			t.Fatalf("pan key %v camera %+v differs from arrow %v result %+v", pair[0], gotWASD, pair[1], gotArrow)
		}
	}

	// IJKL orbit: J yaw left (Eye -X), L yaw right (Eye +X), I pitch up (Eye +Y),
	// K pitch down (Eye -Y); J+L and I+K round-trip back; Target never moves.
	s.SetCamera(cam0)
	p.onKey(ui.KeyEvent{Key: ui.KeyJ})
	finishCameraAnimation(t, tt, c)
	camJ := s.Snapshot().Camera
	if camJ.Eye[0] >= cam0.Eye[0] {
		t.Fatalf("J did not yaw camera left (Eye x): %+v -> %+v", cam0.Eye, camJ.Eye)
	}
	p.onKey(ui.KeyEvent{Key: ui.KeyL})
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; toF64(got.Eye).sub(toF64(cam0.Eye)).length() > 1e-4 {
		t.Fatalf("L did not undo J yaw: %+v vs %+v", got.Eye, cam0.Eye)
	}
	p.onKey(ui.KeyEvent{Key: ui.KeyL})
	finishCameraAnimation(t, tt, c)
	camL := s.Snapshot().Camera
	if camL.Eye[0] <= cam0.Eye[0] {
		t.Fatalf("L did not yaw camera right (Eye x): %+v -> %+v", cam0.Eye, camL.Eye)
	}

	s.SetCamera(cam0)
	p.onKey(ui.KeyEvent{Key: ui.KeyI})
	finishCameraAnimation(t, tt, c)
	camI := s.Snapshot().Camera
	if camI.Eye[1] <= cam0.Eye[1] {
		t.Fatalf("I did not pitch camera up (Eye y): %+v -> %+v", cam0.Eye, camI.Eye)
	}
	p.onKey(ui.KeyEvent{Key: ui.KeyK})
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; toF64(got.Eye).sub(toF64(cam0.Eye)).length() > 1e-4 {
		t.Fatalf("K did not undo I pitch: %+v vs %+v", got.Eye, cam0.Eye)
	}
	p.onKey(ui.KeyEvent{Key: ui.KeyK})
	finishCameraAnimation(t, tt, c)
	camK := s.Snapshot().Camera
	if camK.Eye[1] >= cam0.Eye[1] {
		t.Fatalf("K did not pitch camera down (Eye y): %+v -> %+v", cam0.Eye, camK.Eye)
	}
	for _, c := range []viewer.Camera{camJ, camL, camI, camK} {
		if c.Target != cam0.Target {
			t.Fatalf("orbit moved Target: %+v", c.Target)
		}
		if math := toF64(c.Eye).sub(toF64(c.Target)).norm().dot(toF64(c.Up).norm()); math > 1e-4 || math < -1e-4 {
			t.Fatalf("orbit Up not orthogonal to view direction: dot=%v", math)
		}
	}

	// Arrow keys still pan and non-handled keys return false.
	if !p.onKey(ui.KeyEvent{Key: ui.KeyLeft}) {
		t.Fatal("KeyLeft no longer handled")
	}
	finishCameraAnimation(t, tt, c)
	if p.onKey(ui.KeyEvent{Key: ui.KeyQ}) || p.onKey(ui.KeyEvent{Key: ui.KeySpace}) {
		t.Fatal("unrelated key Q/Space handled by viewport")
	}
	settleLatest(t, tt, p)
}

func newRoamFixtureSession(t *testing.T) (*viewer.Session, []chem.AtomOccurrence) {
	t.Helper()
	// Deliberately non-sequential, unsorted IDs including 0 to prove stable
	// structure slice order and that ID 0 is a valid atom identity.
	ids := []chem.BaseCellAtomID{40, 5, 0, 12}
	elems := []chem.Element{chem.ElementSi, chem.ElementO, chem.ElementC, chem.ElementN}
	st := &chem.Structure{Atoms: make([]chem.Atom, len(ids))}
	occs := make([]chem.AtomOccurrence, len(ids))
	for i := range ids {
		st.Atoms[i] = chem.Atom{
			ID: ids[i], Label: fmt.Sprintf("L%d", i), Element: elems[i],
			Position: chem.Vec3{float64(i) * 1.4, float64(i%2) * 0.3, 0},
		}
		occs[i] = chem.AtomOccurrence{BaseCellAtom: ids[i]}
	}
	s, err := viewer.NewSession(st, viewer.Camera{}, viewer.Style{
		Representation: viewer.RepresentationBallAndStick, AtomRadiusScale: 1, BondRadius: 0.2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, occs
}

func TestKeyboardRoamCycleSelectionActiveHUDAndEsc(t *testing.T) {
	s, occs := newRoamFixtureSession(t)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			c.View().Style(style.Width(720), style.Height(420))
			ui.Button("External after viewport")
		})
	}, 800, 540)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	if tt.HasExactText(roamHintText) || p.roamText() != "" {
		t.Fatal("roam HUD visible before roaming starts")
	}

	// Pre-existing multi-selection [atom5, atom12] must survive cursor roaming.
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[1], occs[3]}); err != nil {
		t.Fatal(err)
	}
	p.el.Focus()
	tt.Frame()

	// Forward Tab cycle in structure order [40, 5, 0, 12], wrapping around.
	wantLines := []string{
		"Atom 1/4 · ID 40 · Si · not selected",
		"Atom 2/4 · ID 5 · O · selected",
		"Atom 3/4 · ID 0 · C · not selected",
		"Atom 4/4 · ID 12 · N · selected",
		"Atom 1/4 · ID 40 · Si · not selected",
	}
	for i, want := range wantLines {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !p.roam.Peek().active {
			t.Fatalf("Tab %d did not activate roam cursor", i)
		}
		if !tt.HasExactText(want) || !tt.HasExactText(roamHintText) {
			t.Fatalf("Tab %d HUD missing %q (texts=%v)", i, want, tt.Texts())
		}
		wantSelection(t, s, occs[1], occs[3])
	}

	// HUD sits top-left inside viewport and away from top-right buttons.
	lineRect, ok := tt.Find(wantLines[0])
	if !ok {
		t.Fatalf("HUD line %q not found", wantLines[0])
	}
	vr := p.el.Bounds()
	if lineRect.X < vr.X || lineRect.Y < vr.Y || lineRect.X > vr.X+120 || lineRect.Y > vr.Y+60 {
		t.Fatalf("roam HUD line rect %+v not at top-left of viewport %+v", lineRect, vr)
	}
	for _, name := range []string{"Reset view", "Fit Camera", "Clear Selection", "Enter fullscreen"} {
		br := viewportButtonRect(t, tt, name)
		if rectsIntersect(lineRect, br) {
			t.Fatalf("roam HUD overlaps %q button: %+v vs %+v", name, lineRect, br)
		}
	}

	// Enter toggles only cursor atom and updates Active; other selected atoms stay.
	tt.Key(0, ui.KeyTab) // move to index 1 (atom 5, already selected)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	snap := s.Snapshot()
	// Initial selection was [occs[1], occs[3]]; Enter on occs[1] removes it.
	wantSelection(t, s, occs[3])
	if !snap.Selection.HasActive || snap.Selection.Active != occs[3] {
		t.Fatalf("after toggling selected atom off, Active=%+v HasActive=%v want occs[3]", snap.Selection.Active, snap.Selection.HasActive)
	}
	tt.Key(0, ui.KeyTab) // index 2 -> ID 0 atom
	tt.Frame()
	if !tt.HasExactText("Atom 3/4 · ID 0 · C · not selected") {
		t.Fatalf("ID 0 atom HUD wrong: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	snap = s.Snapshot()
	wantSelection(t, s, occs[3], occs[2])
	if !snap.Selection.HasActive || snap.Selection.Active != occs[2] {
		t.Fatalf("after toggling ID 0 atom on, Active=%+v want %+v", snap.Selection.Active, occs[2])
	}
	if !tt.HasExactText("Atom 3/4 · ID 0 · C · selected") {
		t.Fatalf("HUD did not update selected state after Enter: %v", tt.Texts())
	}
	if snap.Selection.MeasurementKind() != viewer.SelectionMeasurementDistance {
		t.Fatalf("MeasurementKind with 2 selected atoms = %v", snap.Selection.MeasurementKind())
	}
	if _, err := s.MeasureDistance(snap.Selection.Atoms[0], snap.Selection.Atoms[1]); err != nil {
		t.Fatalf("MeasureDistance on keyboard multi-selection failed: %v", err)
	}
	tt.Frame()
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}

	// Shift+Tab moves backward and wraps; cursor moves alone without Enter keep selection.
	tt.Key(ui.Shift, ui.KeyTab) // index 1 (atom 5)
	tt.Frame()
	if !tt.HasExactText("Atom 2/4 · ID 5 · O · not selected") {
		t.Fatalf("Shift+Tab did not step back to atom 5: %v", tt.Texts())
	}
	tt.Key(ui.Shift, ui.KeyTab) // index 0 (atom 40)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyTab) // wrap to index 3 (atom 12)
	tt.Frame()
	if !tt.HasExactText("Atom 4/4 · ID 12 · N · selected") {
		t.Fatalf("Shift+Tab did not wrap to last atom: %v", tt.Texts())
	}
	wantSelection(t, s, occs[3], occs[2])

	// Esc clears all selection and exits roaming while keeping focus; next Tab
	// performs normal focus traversal instead of re-entering roam.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	sel := s.Snapshot().Selection
	if len(sel.Atoms) != 0 || sel.HasActive {
		t.Fatalf("Esc left selection behind: %+v", sel)
	}
	if p.roam.Peek().active || tt.HasExactText(roamHintText) {
		t.Fatal("Esc did not exit roam HUD/mode")
	}
	if !p.el.Focused() {
		t.Fatal("Esc lost viewport focus")
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if p.roam.Peek().active {
		t.Fatal("Tab right after Esc re-entered roam instead of moving focus")
	}
	if p.el.Focused() {
		t.Fatal("Tab right after Esc did not move focus off the viewport box")
	}
	// Tabbing across the 6 overlay buttons never enters atom roaming, and the
	// 7th Tab (6 after the first one above) lands on the button outside the
	// viewport: focus can always leave the viewport after Esc.
	for i := 1; i <= 5; i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if p.roam.Peek().active || !p.el.FocusWithin() || p.el.Focused() {
			t.Fatalf("step %d expected focus on an overlay button, roam=%v", i, p.roam.Peek().active)
		}
	}
	if !tt.Focused("Zoom out") {
		t.Fatal("focus did not traverse all six overlay buttons in order")
	}
	tt.Key(0, ui.KeyTab) // external button outside viewport
	tt.Frame()
	if !tt.Focused("External after viewport") {
		t.Fatal("Tab after last overlay button did not reach external control")
	}
	if p.roam.Peek().active {
		t.Fatal("Tab traversal to external button entered atom roaming")
	}

	// Fresh Shift+Tab on viewport starts at the last atom; Enter on a focused
	// overlay button activates the button rather than toggling a roam atom.
	p.el.Focus()
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if !tt.HasExactText("Atom 4/4 · ID 12 · N · not selected") {
		t.Fatalf("fresh Shift+Tab did not start at last atom: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Focus("Reset view"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	if !c.Animating() {
		t.Fatal("Enter on focused Reset view button did not activate button")
	}
	finishCameraAnimation(t, tt, c)
	wantSelection(t, s)
}

func TestKeyboardRoamMouseClearStructureAndEmptyConsistency(t *testing.T) {
	t.Run("mouse pick and Clear button exit roam without stale IDs", func(t *testing.T) {
		s, occs := newRoamFixtureSession(t)
		pick := &fakePicker{found: true, result: viewer.PickResult{Kind: viewer.PickAtom, Atom: occs[3]}}
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true), Picker: pick})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(360)) }, 700, 460)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		wantSelection(t, s, occs[0])

		// Click canvas center (away from overlay buttons).
		vr := p.el.Bounds()
		tt.ClickAt(ui.Point{X: vr.X + vr.W/2, Y: vr.Y + vr.H/2})
		if p.roam.Peek().active {
			t.Fatal("mouse press on canvas did not reset roam cursor")
		}
		awaitLastPick(t, tt, p)
		settleLatest(t, tt, p)
		wantSelection(t, s, occs[3])

		// Re-enter roam, then use Clear Selection button.
		p.el.Focus()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !p.roam.Peek().active {
			t.Fatal("Tab after mouse pick did not re-enter roam")
		}
		if err := tt.Click("Clear Selection"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if p.roam.Peek().active || tt.HasExactText(roamHintText) {
			t.Fatal("Clear Selection left roam HUD active")
		}
		wantSelection(t, s)
	})

	t.Run("structure change and trajectory frame keep IDs valid", func(t *testing.T) {
		s, occs := newRoamFixtureSession(t)
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() { c.View().Style(style.Width(600), style.Height(360)) }, 700, 460)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Key(0, ui.KeyTab) // index 0 -> ID 40
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		wantSelection(t, s, occs[0])

		// Compatible trajectory frame (same epoch & IDs, moved positions): cursor survives.
		src := s.Structure()
		frameCopy := *src
		frameCopy.Atoms = append([]chem.Atom(nil), src.Atoms...)
		frameSt := &frameCopy
		for i := range frameSt.Atoms {
			frameSt.Atoms[i].Position[1] += 0.25
		}
		if err := s.SetTrajectoryFrame(frameSt); err != nil {
			t.Fatal(err)
		}
		c.Invalidate()
		tt.Frame()
		tt.Frame()
		if !tt.HasExactText("Atom 1/4 · ID 40 · Si · selected") {
			t.Fatalf("HUD lost valid cursor after compatible frame update: %v", tt.Texts())
		}

		// SetStructure with a different epoch/atom set hides stale HUD and resets cursor.
		newSt := &chem.Structure{Atoms: []chem.Atom{{ID: 99, Element: chem.ElementFe, Position: chem.Vec3{0, 0, 0}}}}
		if err := s.SetStructure(newSt); err != nil {
			t.Fatal(err)
		}
		c.Invalidate()
		tt.Frame()
		tt.Frame()
		if tt.HasExactText(roamHintText) {
			t.Fatalf("stale roam HUD remained after SetStructure with new epoch: %v", tt.Texts())
		}
		// Enter on stale cursor does nothing and does not create invalid selection.
		p.onKey(ui.KeyEvent{Key: ui.KeyEnter})
		wantSelection(t, s)
		// Next Tab starts cleanly in the new structure at its sole atom ID 99.
		p.el.Focus()
		p.onKey(ui.KeyEvent{Key: ui.KeyTab})
		tt.Frame()
		if !tt.HasExactText("Atom 1/1 · ID 99 · Fe · not selected") {
			t.Fatalf("Tab after SetStructure did not roam new atom 99: %v", tt.Texts())
		}
	})

	t.Run("empty structure never produces roam IDs or invalid Active", func(t *testing.T) {
		s := newSession(t) // empty chem.Structure{}
		c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		tt := ui.NewTester(func() {
			ui.Row().Children(func() {
				c.View().Style(style.Width(360), style.Height(240))
				ui.Button("After").Style(style.Width(80))
			})
		}, 500, 320)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)
		p.el.Focus()
		tt.Frame()

		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if p.roam.Peek().active || p.roamText() != "" || tt.HasExactText(roamHintText) {
			t.Fatal("empty structure Tab activated roam")
		}
		p.el.Focus()
		if p.onKey(ui.KeyEvent{Key: ui.KeyTab}) {
			t.Fatal("onKey Tab on empty structure reported handled")
		}
		if p.onKey(ui.KeyEvent{Key: ui.KeyEnter}) {
			t.Fatal("onKey Enter on empty structure reported handled")
		}
		if p.onKey(ui.KeyEvent{Key: ui.KeyEscape}) {
			t.Fatal("idle Esc on empty structure reported handled")
		}
		if sel := s.Snapshot().Selection; len(sel.Atoms) != 0 || sel.HasActive {
			t.Fatalf("empty structure keyboard produced selection: %+v", sel)
		}
		// Other shortcuts still work safely on empty structure.
		if !p.onKey(ui.KeyEvent{Key: ui.KeyD}) {
			t.Fatal("WASD pan failed on empty structure")
		}
		finishCameraAnimation(t, tt, c)
	})
}

func TestKeyboardAnimationLockDPRAndCleanup(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { c.View().Style(style.Width(400), style.Height(280)) })
	}, 520, 380)
	defer tt.Close()
	p := onlyPresenter(t, c)
	tt.SetScale(2)
	settleLatest(t, tt, p)

	p.el.Focus()
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !p.roam.Peek().active {
		t.Fatal("DPR 2 Tab did not activate roam")
	}
	tt.Frame()
	if !tt.HasExactText("Atom 1/5 · ID 1 · C · selected") || !tt.HasExactText(roamHintText) {
		t.Fatalf("DPR 2 roam HUD text missing: %v", tt.Texts())
	}

	// Camera shortcuts work in DIP space regardless of DPR.
	camBeforeD := s.Snapshot().Camera
	p.onKey(ui.KeyEvent{Key: ui.KeyD})
	finishCameraAnimation(t, tt, c)
	if s.Snapshot().Camera.Target == camBeforeD.Target {
		t.Fatal("D key at DPR 2 did not pan camera")
	}
	camBeforeZ := s.Snapshot().Camera
	wantZ := zoomCamera(camBeforeZ, -zoomButtonScrollStep)
	if !p.onKey(ui.KeyEvent{Key: ui.KeyEqual, Mods: ui.Ctrl}) {
		t.Fatal("Ctrl+Equal at DPR 2 not handled")
	}
	finishCameraAnimation(t, tt, c)
	if got := s.Snapshot().Camera; got != wantZ {
		t.Fatalf("Ctrl+Equal at DPR 2 zoom = %+v, want %+v", got, wantZ)
	}
	vr := p.el.Bounds()
	rLine, _ := tt.Find("Atom 1/5 · ID 1 · C · selected")
	if rLine.X < vr.X || rLine.Y < vr.Y {
		t.Fatalf("DPR 2 roam HUD outside viewport: %+v vs %+v", rLine, vr)
	}

	// Start Fit animation: keys follow lock and focus stays within viewport.
	p.owner.FitCamera()
	tt.Advance(32 * time.Millisecond)
	if !c.Animating() {
		t.Fatal("expected active Fit animation")
	}
	camLocked := s.Snapshot().Camera
	selLocked := s.Snapshot().Selection
	for _, ev := range []ui.KeyEvent{
		{Key: ui.KeyW}, {Key: ui.KeyJ}, {Key: ui.KeyL}, {Key: ui.KeyEqual, Mods: ui.Ctrl},
		{Key: ui.KeyMinus, Mods: ui.Ctrl, Code: ui.CodeNumpadSubtract}, {Key: ui.KeyF5}, {Key: ui.KeyF, Mods: ui.Ctrl},
		{Key: ui.KeyEscape}, {Key: ui.KeyEnter}, {Key: ui.KeyF11},
	} {
		if p.onKey(ev) {
			t.Fatalf("key %+v handled during animation lock", ev)
		}
	}
	if s.Snapshot().Camera != camLocked || len(s.Snapshot().Selection.Atoms) != len(selLocked.Atoms) {
		t.Fatal("locked keys mutated camera or selection")
	}
	if !p.el.FocusWithin() {
		t.Fatal("keyboard input during animation moved focus outside viewport")
	}
	finishCameraAnimation(t, tt, c)

	// Unmount resets roam and disables direct presenter key calls; timers quiesce.
	show.Set(false)
	tt.Frame()
	if !p.stopped() || p.roam.Peek().active {
		t.Fatalf("unmounted presenter state: stopped=%v roam=%+v", p.stopped(), p.roam.Peek())
	}
	camAfter := s.Snapshot().Camera
	if p.onKey(ui.KeyEvent{Key: ui.KeyD}) || p.onKey(ui.KeyEvent{Key: ui.KeyF5}) {
		t.Fatal("unmounted presenter handled camera keys")
	}
	if s.Snapshot().Camera != camAfter {
		t.Fatal("unmounted presenter changed camera")
	}
	callsAtUnmount := f.count()
	tt.Advance(time.Second)
	tt.Frame()
	if f.count() != callsAtUnmount {
		t.Fatalf("renders scheduled after unmount: %d -> %d", callsAtUnmount, f.count())
	}

	// Remount and close Component mid-roam: safe cleanup and post-Close safety.
	show.Set(true)
	tt.Frame()
	p2 := onlyPresenter(t, c)
	settleLatest(t, tt, p2)
	p2.el.Focus()
	tt.Key(0, ui.KeyTab)   // ID 1 (already selected from before unmount)
	tt.Key(0, ui.KeyTab)   // ID 2
	tt.Key(0, ui.KeyEnter) // toggles ID 2 on -> [ID 1, ID 2]
	tt.Frame()
	settleLatest(t, tt, p2)
	callsBeforeClose := f.count()
	c.Close()
	tt.Advance(time.Second)
	tt.Frame()
	if p2.roam.Peek().active {
		t.Fatal("Close left presenter roam active")
	}
	if f.count() != callsBeforeClose {
		t.Fatalf("renders scheduled after Close: %d -> %d", callsBeforeClose, f.count())
	}
	wantSelection(t, s, chem.AtomOccurrence{BaseCellAtom: 1}, chem.AtomOccurrence{BaseCellAtom: 2})
}
