package mygoview

import (
	"context"
	"fmt"
	"math"
	"sync"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

type formulaMeasurer struct {
	mu     sync.Mutex
	angles [][3]chem.AtomOccurrence
	dihed  [][4]chem.AtomOccurrence
}

func (m *formulaMeasurer) MeasureAngle(a, b, c chem.AtomOccurrence) (float64, error) {
	m.mu.Lock()
	m.angles = append(m.angles, [3]chem.AtomOccurrence{a, b, c})
	m.mu.Unlock()
	return float64(a.BaseCellAtom)*100 + float64(b.BaseCellAtom)*10 + float64(c.BaseCellAtom), nil
}

func (m *formulaMeasurer) MeasureDihedral(a, b, c, d chem.AtomOccurrence) (float64, error) {
	m.mu.Lock()
	m.dihed = append(m.dihed, [4]chem.AtomOccurrence{a, b, c, d})
	m.mu.Unlock()
	return float64(a.BaseCellAtom)*1000 + float64(b.BaseCellAtom)*100 + float64(c.BaseCellAtom)*10 + float64(d.BaseCellAtom), nil
}

// columnPicker maps a click's physical x pixel to one of numCols evenly sized
// atom columns, so the same local DIP position picks the same atom at any DPR.
type columnPicker struct {
	atoms []chem.AtomOccurrence

	mu    sync.Mutex
	calls []pickCall
}

func (p *columnPicker) Pick(_ context.Context, _ viewer.Snapshot, w, h, x, _ int, _ viewer.RenderOptions) (viewer.PickResult, bool, error) {
	p.mu.Lock()
	p.calls = append(p.calls, pickCall{width: w, height: h, x: x, y: 0})
	p.mu.Unlock()
	col := x / max(1, w/len(p.atoms))
	col = min(max(col, 0), len(p.atoms)-1)
	return viewer.PickResult{Kind: viewer.PickAtom, Atom: p.atoms[col]}, true, nil
}

func (p *columnPicker) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func (p *columnPicker) lastCall(t *testing.T) pickCall {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.calls) == 0 {
		t.Fatal("expected at least one pick call")
	}
	return p.calls[len(p.calls)-1]
}

func newEmbedFixtureSession(t *testing.T, atomCount int) (*viewer.Session, []chem.AtomOccurrence) {
	t.Helper()
	positions := []chem.Vec3{
		{0, 0, 0},
		{1.4, 0.2, 0},
		{0.5, 1.5, 0.3},
		{1.2, 0.4, 1.6},
		{-0.8, -0.6, 1.1},
	}
	structure := &chem.Structure{}
	for i := 0; i < atomCount; i++ {
		id := chem.BaseCellAtomID(i + 1)
		structure.Atoms = append(structure.Atoms, chem.Atom{
			ID:       id,
			Label:    fmt.Sprintf("C%d", i+1),
			Element:  chem.ElementC,
			Position: positions[i],
		})
	}
	s, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{
		Representation:  viewer.RepresentationBallAndStick,
		AtomRadiusScale: 1,
		BondRadius:      0.2,
	})
	if err != nil {
		t.Fatal(err)
	}
	occs := make([]chem.AtomOccurrence, atomCount)
	for i := range occs {
		occs[i] = chem.AtomOccurrence{BaseCellAtom: chem.BaseCellAtomID(i + 1)}
	}
	return s, occs
}

func clickOccurrence(t *testing.T, tt *ui.Tester, el ui.Element, p *presenter, lx, ly float32) {
	t.Helper()
	wx, wy := el.LocalToWindow(lx, ly)
	tt.ClickAt(ui.Point{X: wx, Y: wy})
	awaitLastPick(t, tt, p)
	tt.Frame()
}

func TestEmbedResetViewButtonAndDPR(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	fitted := s.Snapshot().Camera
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

	var el ui.Element
	tt := ui.NewTester(func() {
		el = c.View().Style(style.Width(360), style.Height(240))
	}, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	// Move away from the default view in orientation, pan, and zoom, and keep
	// a selection that hard reset must preserve.
	s.SetSelection(viewer.Selection{
		Atoms:     []chem.AtomOccurrence{{BaseCellAtom: 2}},
		Active:    chem.AtomOccurrence{BaseCellAtom: 2},
		HasActive: true,
	})
	zoomed := panCamera(zoomCamera(s.Snapshot().Camera, -200), 25, -15, 240)
	orbited := orbitCamera(zoomed, 120, 45)
	s.SetCamera(orbited)
	settleLatest(t, tt, p)
	if s.Snapshot().Camera == fitted {
		t.Fatal("expected camera mutation to move camera away from default camera")
	}

	tt.SetScale(2)
	settleLatest(t, tt, p)
	last := f.lastCall(t)
	if last.bounds.Dx() != 720 || last.bounds.Dy() != 480 {
		t.Fatalf("DPR 2 render bounds = %v, want 720x480 physical px", last.bounds)
	}

	btnRect, ok := tt.Find("Reset view")
	if !ok {
		t.Fatalf("Reset view button not found in %v", tt.Texts())
	}
	if btnRect.W > 40 || btnRect.H > 40 || math.Abs(float64(btnRect.W-btnRect.H)) > 1 {
		t.Fatalf("Reset view button bounds = %+v, want compact square icon-only button", btnRect)
	}
	elRect := el.Bounds()
	if btnRect.X < elRect.X+elRect.W-btnRect.W-24 || btnRect.X+btnRect.W > elRect.X+elRect.W {
		t.Fatalf("Reset view button x = %+v, want top-right inside viewport %+v", btnRect, elRect)
	}
	if btnRect.Y < elRect.Y || btnRect.Y > elRect.Y+24 {
		t.Fatalf("Reset view button y = %+v, want near top of viewport %+v", btnRect, elRect)
	}
	if info, ok := tt.AccessByRole(ui.RoleButton, "Reset view"); !ok || info.Bounds.W != btnRect.W {
		t.Fatalf("Reset view button missing accessible role/name: %+v found=%v", info, ok)
	}

	// Click via window coordinates converted from local button coordinates.
	btnLocalX, btnLocalY := btnRect.X-elRect.X+btnRect.W/2, btnRect.Y-elRect.Y+btnRect.H/2
	lx, ly := el.LocalToWindow(0, 0)
	tt.ClickAt(ui.Point{X: lx + btnLocalX, Y: ly + btnLocalY})
	settleLatest(t, tt, p)
	tt.Frame()

	if got := s.Snapshot().Camera; got != fitted {
		t.Fatalf("Reset view camera = %+v, want hard-reset default %+v", got, fitted)
	}
	wantSelection(t, s, chem.AtomOccurrence{BaseCellAtom: 2})
	if pick.callCount() != 0 || clicks != 0 {
		t.Fatalf("Reset view click reached canvas: pick calls=%d OnClick=%d, want 0 each", pick.callCount(), clicks)
	}
	if f.count() == 0 || f.lastCall(t).opts.Scale != 1 {
		t.Fatalf("Reset view did not render a full-quality invalidated frame: calls=%d", f.count())
	}

	// Keyboard pan still works after Reset button takes focus.
	s.SetCamera(fitted)
	tt.Key(0, ui.KeyRight)
	finishCameraAnimation(t, tt, c)
	settleLatest(t, tt, p)
	if s.Snapshot().Camera == fitted {
		t.Fatal("arrow key after Reset click did not pan camera")
	}
}

func TestEmbedCtrlMultiSelectAndMeasurementOverlay(t *testing.T) {
	s, occs := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	pick := &columnPicker{atoms: occs}
	c, err := New(Options{Session: s, Renderer: f, Picker: pick})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var el ui.Element
	tt := ui.NewTester(func() { el = c.View() }, 480, 320)
	defer tt.Close()
	tt.SetScale(2)
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	meas := &formulaMeasurer{}
	p.measurer = meas

	elRect := el.Bounds()
	// Column centers for 5 columns across 480 local DIPs, clear of the right-side
	// overlay button groups: 48, 144, 240, 336, 432.
	colX := []float32{48, 144, 240, 336, 432}

	// Plain click on atom 1 replaces any prior selection with just atom 1.
	s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[3]})
	tt.HoldModifiers(0)
	clickOccurrence(t, tt, el, p, colX[0], 60)
	wantSelection(t, s, occs[0])
	if tt.HasText("Distance:") {
		t.Fatalf("measurement shown for 1 atom: %v", tt.Texts())
	}
	gotPick := pick.lastCall(t)
	if gotPick.width != 960 || gotPick.height != 640 || gotPick.x != 96 {
		t.Fatalf("DPR 2 pick call = %+v, want 960x640 at physical x=96", gotPick)
	}

	// Ctrl+click builds selection 2, 3, 4, 5 and shows matching measurements.
	tt.HoldModifiers(ui.Ctrl)
	clickOccurrence(t, tt, el, p, colX[1], 60)
	wantSelection(t, s, occs[0], occs[1])
	d, err := s.MeasureDistance(occs[0], occs[1])
	if err != nil {
		t.Fatal(err)
	}
	wantDist := fmt.Sprintf("Distance: %.3f Å", d)
	if !tt.HasExactText(wantDist) {
		t.Fatalf("2-atom overlay missing %q; texts=%v", wantDist, tt.Texts())
	}
	assertOverlayInsideViewport(t, tt, elRect, wantDist)

	clickOccurrence(t, tt, el, p, colX[2], 60)
	wantSelection(t, s, occs[0], occs[1], occs[2])
	if !tt.HasExactText("Angle: 123.00°") {
		t.Fatalf("3-atom overlay angle mismatch: %v", tt.Texts())
	}
	assertOverlayInsideViewport(t, tt, elRect, "Angle: 123.00°")

	clickOccurrence(t, tt, el, p, colX[3], 60)
	wantSelection(t, s, occs[0], occs[1], occs[2], occs[3])
	if !tt.HasExactText("Dihedral: 1234.00°") {
		t.Fatalf("4-atom overlay dihedral mismatch: %v", tt.Texts())
	}

	// Fifth atom: summary uses the most recent 4 (atoms 2,3,4,5).
	clickOccurrence(t, tt, el, p, colX[4], 60)
	wantSelection(t, s, occs[0], occs[1], occs[2], occs[3], occs[4])
	if !tt.HasExactText("Dihedral: 2345.00°") {
		t.Fatalf("5-atom recent-4 dihedral mismatch: %v", tt.Texts())
	}
	assertOverlayInsideViewport(t, tt, elRect, "Dihedral: 2345.00°")

	// Ctrl+click an already selected atom removes it (toggle off).
	clickOccurrence(t, tt, el, p, colX[2], 60)
	wantSelection(t, s, occs[0], occs[1], occs[3], occs[4])
	if !tt.HasExactText("Dihedral: 1245.00°") {
		t.Fatalf("after toggle-off overlay mismatch: %v", tt.Texts())
	}

	// Overlay is PassThrough: clicking through it still reaches the canvas.
	// Plain click replaces selection and hides measurement when fewer than 2 remain.
	tt.HoldModifiers(0)
	clickOccurrence(t, tt, el, p, colX[1], 60)
	wantSelection(t, s, occs[1])
	if tt.HasText("Distance:") || tt.HasText("Dihedral:") || tt.HasText("Angle:") {
		t.Fatalf("measurement overlay should hide for 1 selection: %v", tt.Texts())
	}

	// Ctrl+click toggling the last atom off leaves an empty selection.
	tt.HoldModifiers(ui.Ctrl)
	clickOccurrence(t, tt, el, p, colX[1], 60)
	wantSelection(t, s)
	tt.HoldModifiers(0)

	// Verify HUD background visually composites over the canvas pixels.
	tt.HoldModifiers(ui.Ctrl)
	clickOccurrence(t, tt, el, p, colX[0], 60)
	clickOccurrence(t, tt, el, p, colX[1], 60)
	tt.HoldModifiers(0)
	tt.Frame()
	settleLatest(t, tt, p)
	text, ok := tt.Find(wantDist)
	if !ok {
		t.Fatalf("could not find overlay text %q in %v", wantDist, tt.Texts())
	}
	img := tt.Image()
	if img == nil || img.Bounds().Dx() != 960 || img.Bounds().Dy() != 640 {
		t.Fatalf("tester image bounds = %v, want 960x640", img.Bounds())
	}
	center := img.RGBAAt(480, 320)
	hudX := int(math.Round(float64(text.X-4) * 2))
	hudY := int(math.Round(float64(text.Y+text.H/2) * 2))
	if hudX < 0 || hudY < 0 || hudX >= img.Bounds().Dx() || hudY >= img.Bounds().Dy() {
		t.Fatalf("HUD sample (%d, %d) outside image %v", hudX, hudY, img.Bounds())
	}
	if got := img.RGBAAt(hudX, hudY); got == center {
		t.Fatalf("HUD background pixel %v equals unobstructed canvas pixel %v; overlay not drawn", got, center)
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestEmbedToggleModeCapturedAtRelease(t *testing.T) {
	s, occs := newEmbedFixtureSession(t, 3)
	f := newFakeRenderer(false, true)
	rel1 := make(chan struct{})
	rel2 := make(chan struct{})
	pick := &fakePicker{found: true, release: rel1, result: viewer.PickResult{
		Kind: viewer.PickAtom, Atom: occs[0],
	}}

	c, err := New(Options{Session: s, Renderer: f, Picker: pick})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 200, 150)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	tt.ClickAt(ui.Point{X: 30, Y: 40})
	close(rel1)
	awaitLastPick(t, tt, p)
	wantSelection(t, s, occs[0])

	pick.mu.Lock()
	pick.result = viewer.PickResult{Kind: viewer.PickAtom, Atom: occs[1]}
	pick.release = rel2
	pick.mu.Unlock()

	tt.HoldModifiers(ui.Ctrl)
	tt.PressButton(ui.Point{X: 50, Y: 40}, 0, 1)
	tt.ReleaseButton(ui.Point{X: 50, Y: 40}, 0)
	// Release Ctrl while the pick is still in flight.
	tt.HoldModifiers(0)
	close(rel2)
	awaitLastPick(t, tt, p)

	wantSelection(t, s, occs[0], occs[1])
}

func TestEmbedKeyboardPanShiftDragPanAndHoverZoom(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 300, 200)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	cam0 := s.Snapshot().Camera
	tt.ClickAt(ui.Point{X: 100, Y: 100}) // focus canvas without picking
	settleLatest(t, tt, p)
	tt.Key(0, ui.KeyRight)
	finishCameraAnimation(t, tt, c)
	settleLatest(t, tt, p)
	camRight := s.Snapshot().Camera
	if camRight.Target == cam0.Target || camRight.Up != cam0.Up {
		t.Fatalf("KeyRight camera = %+v, want pure translation from %+v", camRight, cam0)
	}
	tt.Key(0, ui.KeyUp)
	finishCameraAnimation(t, tt, c)
	settleLatest(t, tt, p)
	if s.Snapshot().Camera.Target == camRight.Target {
		t.Fatal("KeyUp did not pan camera")
	}

	// Ctrl+arrow is left for host shortcuts and does not pan.
	beforeCtrlKey := s.Snapshot().Camera
	tt.Key(ui.Ctrl, ui.KeyRight)
	settleLatest(t, tt, p)
	if s.Snapshot().Camera != beforeCtrlKey {
		t.Fatal("Ctrl+arrow should not pan viewport")
	}

	// Shift+drag pans without rotating the viewing direction.
	beforeDrag := s.Snapshot().Camera
	tt.HoldModifiers(ui.Shift)
	tt.Drag(ui.Point{X: 80, Y: 80}, ui.Point{X: 140, Y: 110})
	tt.HoldModifiers(0)
	settleLatest(t, tt, p)
	afterDrag := s.Snapshot().Camera
	dirBefore := toF64(beforeDrag.Target).sub(toF64(beforeDrag.Eye)).norm()
	dirAfter := toF64(afterDrag.Target).sub(toF64(afterDrag.Eye)).norm()
	if dirBefore.sub(dirAfter).length() > 1e-5 || afterDrag.Target == beforeDrag.Target {
		t.Fatalf("Shift+drag should translate without orbiting: before=%+v after=%+v", beforeDrag, afterDrag)
	}

	// Hover scroll zooms and crispifies to full scale after idle delay.
	tt.Scroll(ui.Point{X: 150, Y: 100}, 0, -60)
	settleLatest(t, tt, p)
	assertInteractiveScale(t, f.lastCall(t), 1)
	tt.Advance(interactiveIdleDelay + 16)
	settleLatest(t, tt, p)
	if f.lastCall(t).opts.Scale != 1 {
		t.Fatalf("post-scroll stationary scale = %v, want 1", f.lastCall(t).opts.Scale)
	}
}

func TestEmbedMinimalBoundary(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var el ui.Element
	tt := ui.NewTester(func() {
		el = c.View().Style(style.Width(480), style.Height(320))
	}, 600, 450)
	settleLatest(t, tt, onlyPresenter(t, c))

	wantButtons := map[string]int{
		"Reset view":       1,
		"Fit Camera":       1,
		"Clear Selection":  1,
		"Enter fullscreen": 1,
		"Zoom in":          1,
		"Zoom out":         1,
	}
	buttons := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton {
			buttons++
			if _, ok := wantButtons[info.Name]; !ok {
				t.Fatalf("unexpected button in minimal Component: %q", info.Name)
			}
			wantButtons[info.Name]--
		}
	}
	for name, rem := range wantButtons {
		if rem != 0 {
			t.Fatalf("minimal Component button %q remaining count = %d, total buttons=%d access=%+v", name, rem, buttons, tt.AccessAll())
		}
	}
	if buttons != 6 {
		t.Fatalf("minimal Component button count = %d, want 6 viewport icon buttons", buttons)
	}
	for _, text := range []string{"Ball and Stick", "Wireframe", "CPK", "Supercell:", "Structure:", "Representation:"} {
		if tt.HasText(text) {
			t.Fatalf("minimal Component leaked shell control text %q: %v", text, tt.Texts())
		}
	}
	if r := el.Bounds(); r.W != 480 || r.H != 320 {
		t.Fatalf("embedded viewport bounds = %+v, want 480x320", r)
	}
	if bw, bh := onlyPresenter(t, c).bitmap.Size(); bw != 480 || bh != 320 {
		t.Fatalf("bitmap physical size = %dx%d, want 480x320", bw, bh)
	}
	for _, name := range []string{"Reset view", "Fit Camera", "Clear Selection", "Enter fullscreen", "Zoom in", "Zoom out"} {
		btnInfo, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok || btnInfo.Bounds.W > 40 {
			t.Fatalf("%s icon button info = %+v, ok=%v", name, btnInfo, ok)
		}
		assertIconOnlyInk(t, tt, name)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}

	// Controls remains an opt-in sibling, never part of Component.View, and
	// keeps representation, supercell, and summaries without Fit/Clear buttons.
	tt.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: c})
	if err != nil {
		t.Fatal(err)
	}
	ttShell := ui.NewTester(func() { ctls.View() }, 320, 400)
	defer ttShell.Close()
	if !ttShell.HasText("Ball and Stick") || !ttShell.HasText("Supercell:") {
		t.Fatalf("explicitly mounted Controls panel did not render shell controls: %v", ttShell.Texts())
	}
	for _, info := range ttShell.AccessAll() {
		if info.Role == ui.RoleButton && (info.Name == "Fit Camera" || info.Name == "Clear Selection") {
			t.Fatalf("Controls panel still exposes duplicate %q button", info.Name)
		}
	}
}

func TestEmbedResetPreservesRepresentationAndFitsDefaultDirection(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 5)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.Width(400), style.Height(200)) }, 500, 300)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	s.SetStyle(viewer.Style{Representation: viewer.RepresentationSpaceFilling, AtomRadiusScale: 1, BondRadius: 0.2})
	s.SetSelection(viewer.Selection{
		Atoms:     []chem.AtomOccurrence{{BaseCellAtom: 1}},
		Active:    chem.AtomOccurrence{BaseCellAtom: 1},
		HasActive: true,
	})
	// Expected default hard reset for the current scene.
	s.FitCamera()
	wantReset := s.Snapshot().Camera

	custom := wantReset
	custom.Eye = viewer.Vec3{15, 9, 18}
	custom.Target = viewer.Vec3{3, -2, 1}
	custom.OrthoHeight = 60
	s.SetCamera(custom)
	settleLatest(t, tt, p)

	if err := tt.Click("Reset view"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	snap := s.Snapshot()
	if snap.Camera != wantReset {
		t.Fatalf("Reset camera = %+v, want hard-reset %+v", snap.Camera, wantReset)
	}
	if snap.Style.Representation != viewer.RepresentationSpaceFilling || len(snap.Selection.Atoms) != 1 {
		t.Fatalf("Reset changed style or selection: %+v", snap)
	}
}

func TestComponentViewportDIPMultiMountPolicy(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 3)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if w, h := c.viewportDIP(); w != 0 || h != 0 {
		t.Fatalf("unmounted viewportDIP = (%v, %v), want (0, 0)", w, h)
	}

	firstOn := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(firstOn, func() {
			c.View().Style(style.Width(420), style.Height(180), style.MinHeight(0))
		})
		c.View().Style(style.Width(200), style.Height(320), style.MinWidth(0))
	}, 700, 500)
	defer tt.Close()

	for _, p := range livePresenters(c) {
		settleLatest(t, tt, p)
	}
	for range 2 {
		tt.Frame()
	}
	if w, h := c.viewportDIP(); w != 420 || h != 180 {
		t.Fatalf("two mounts viewportDIP = (%v, %v), want first-lowest mount ID (420, 180)", w, h)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}

	// Dropping the first mount falls back to the surviving second mount.
	firstOn.Set(false)
	tt.Frame()
	if mountedCount(c) != 1 {
		t.Fatalf("mounted presenters after hiding first = %d, want 1", mountedCount(c))
	}
	if w, h := c.viewportDIP(); w != 200 || h != 320 {
		t.Fatalf("after unmounting first viewportDIP = (%v, %v), want (200, 320)", w, h)
	}
}

func livePresenters(c *Component) []*presenter {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		out = append(out, p)
	}
	return out
}

func wantSelection(t *testing.T, s *viewer.Session, want ...chem.AtomOccurrence) {
	t.Helper()
	got := s.Snapshot().Selection.Atoms
	if len(got) != len(want) {
		t.Fatalf("selection = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("selection = %v, want %v", got, want)
		}
	}
}

func assertOverlayInsideViewport(t *testing.T, tt *ui.Tester, vp ui.Rect, text string) {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("overlay text %q not found", text)
	}
	if r.X < vp.X || r.X+r.W > vp.X+vp.W || r.Y < vp.Y || r.Y+r.H > vp.Y+vp.H {
		t.Fatalf("overlay text rect %+v outside viewport %+v", r, vp)
	}
	if r.Y < vp.Y+vp.H*0.6 {
		t.Fatalf("overlay text rect %+v expected in lower part of viewport %+v", r, vp)
	}
}
