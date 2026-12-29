package mygoview

import (
	"errors"
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func newControlsFixture(t *testing.T, periodic bool, atomCount int) *viewer.Session {
	t.Helper()
	if atomCount < 2 {
		atomCount = 2
	}
	structure := &chem.Structure{
		Atoms: make([]chem.Atom, 0, atomCount),
	}
	elements := []chem.Element{chem.ElementC, chem.ElementO, chem.ElementH}
	for i := 0; i < atomCount; i++ {
		structure.Atoms = append(structure.Atoms, chem.Atom{
			ID:       chem.BaseCellAtomID(i + 1),
			Label:    fmt.Sprintf("A%d", i+1),
			Element:  elements[i%len(elements)],
			Position: chem.Vec3{float64(i) * 1.5, 0, 0},
		})
	}
	structure.Bonds = []chem.PeriodicBond{{
		ID: 1, From: structure.Atoms[0].ID, To: structure.Atoms[1].ID, Kind: chem.BondKindCovalent,
	}}
	if periodic {
		structure.Cell = &chem.Lattice{
			A: chem.Vec3{8, 0, 0}, B: chem.Vec3{0, 8, 0}, C: chem.Vec3{0, 0, 8},
			Periodic: [3]bool{true, true, true},
		}
	}
	s, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{
		Representation:  viewer.RepresentationBallAndStick,
		AtomRadiusScale: 1,
		BondRadius:      0.2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func mountControlsAndCanvas(t *testing.T, s *viewer.Session) (*Component, *fakeRenderer, *Controls, *ui.Tester, *presenter) {
	t.Helper()
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	ctls, err := NewControls(ControlsOptions{Session: s, Component: c})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Height(style.Fill))).Children(func() {
			c.View().Style(style.Width(420), style.Height(180), style.MinHeight(0))
			ctls.View()
		})
	}, 640, 720)
	t.Cleanup(tt.Close)
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	return c, f, ctls, tt, p
}

func TestNewControlsValidation(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	if got, err := NewControls(ControlsOptions{Session: nil, Component: c}); got != nil || !errors.Is(err, ErrNilSession) {
		t.Fatalf("nil session = (%v, %v), want (nil, ErrNilSession)", got, err)
	}
	if got, err := NewControls(ControlsOptions{Session: s, Component: nil}); got != nil || !errors.Is(err, ErrNilComponent) {
		t.Fatalf("nil component = (%v, %v), want (nil, ErrNilComponent)", got, err)
	}
}

func camDir(cam viewer.Camera) vec3 {
	return toF64(cam.Target).sub(toF64(cam.Eye)).norm()
}

func vecClose(a, b vec3, tol float64) bool {
	return a.sub(b).length() < tol
}

func TestControlsRepresentationAndFitCamera(t *testing.T) {
	s := newControlsFixture(t, false, 3)
	comp, f, _, tt, p := mountControlsAndCanvas(t, s)
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("initial untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
	if w, h := comp.viewportDIP(); w != 420 || h != 180 {
		t.Fatalf("mounted viewportDIP = (%v, %v), want (420, 180)", w, h)
	}

	// Orbit and zoom away from the default direction and select an atom to
	// verify orientation and selection are preserved by viewport fitting.
	initialCam := s.Snapshot().Camera
	camZoomed := orbitCamera(zoomCamera(initialCam, 120), 140, 60)
	s.SetCamera(camZoomed)
	if camZoomed == initialCam {
		t.Fatal("orbit+zoom did not change camera")
	}
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}}); err != nil {
		t.Fatal(err)
	}
	s.SetCamera(camZoomed)

	// DPR changes must not alter the DIP aspect used by Fit.
	tt.SetScale(2)
	settleLatest(t, tt, p)
	if w, h := comp.viewportDIP(); w != 420 || h != 180 {
		t.Fatalf("DPR 2 viewportDIP = (%v, %v), want DIP (420, 180)", w, h)
	}
	tt.SetScale(1)
	settleLatest(t, tt, p)

	callsBefore := f.count()
	if err := tt.Click("CPK"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	tt.Frame()

	if got := s.Snapshot().Style.Representation; got != viewer.RepresentationSpaceFilling {
		t.Fatalf("CPK click representation = %v, want SpaceFilling", got)
	}
	if !tt.HasText("Representation: CPK") {
		t.Fatalf("missing CPK summary text in %q", tt.Texts())
	}
	gotCPK := s.Snapshot().Camera
	if !vecClose(camDir(gotCPK), camDir(camZoomed), 1e-5) {
		t.Fatalf("CPK switch changed viewing direction: before=%v after=%v", camDir(camZoomed), camDir(gotCPK))
	}
	// The switch must have re-fitted to the new CPK scene in the viewport aspect.
	s.SetCamera(camZoomed)
	s.FitCameraToViewport(420, 180)
	if want := s.Snapshot().Camera; want != gotCPK {
		t.Fatalf("CPK camera = %+v, want viewport fit %+v", gotCPK, want)
	}
	if s.Snapshot().Selection.Active.BaseCellAtom != 1 {
		t.Fatal("representation switch lost selection")
	}
	if f.count() <= callsBefore {
		t.Fatal("representation switch did not render invalidated frame")
	}

	// Wireframe then Ball and Stick switch back cleanly.
	if err := tt.Click("Wireframe"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	if got := s.Snapshot().Style.Representation; got != viewer.RepresentationWireframe {
		t.Fatalf("Wireframe click representation = %v", got)
	}
	if err := tt.Click("Ball and Stick"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	if got := s.Snapshot().Style.Representation; got != viewer.RepresentationBallAndStick {
		t.Fatalf("Ball and Stick click representation = %v", got)
	}

	// Fit Camera fits the current direction to the viewport instead of
	// restoring the default hard-reset direction, while keeping selection.
	preFit := panCamera(orbitCamera(s.Snapshot().Camera, 55, -35), 40, -20, 180)
	preFit = zoomCamera(preFit, -160)
	s.SetCamera(preFit)
	s.FitCameraToViewport(420, 180)
	wantFit := s.Snapshot().Camera
	s.SetCamera(preFit)
	if err := tt.Click("Fit Camera"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	if got := s.Snapshot().Camera; got != wantFit {
		t.Fatalf("Fit Camera = %+v, want viewport fit %+v", got, wantFit)
	}
	if got := s.Snapshot().Camera; !vecClose(camDir(got), camDir(preFit), 1e-5) {
		t.Fatalf("Fit Camera changed orientation: before=%v after=%v", camDir(preFit), camDir(got))
	}
	if math.Abs(float64(camDir(wantFit)[2])) >= 0.99 {
		t.Fatalf("test setup expected non-default viewing direction, got %v", camDir(wantFit))
	}
	if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 1 {
		t.Fatalf("Fit Camera changed selection: %+v", got)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("after clicks untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestControlsFitCameraUnmountedComponentFallback(t *testing.T) {
	s := newControlsFixture(t, false, 3)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: c})
	if err != nil {
		t.Fatal(err)
	}
	custom := orbitCamera(s.Snapshot().Camera, 80, 25)
	s.SetCamera(custom)
	ctls.fitCamera()
	got := s.Snapshot().Camera
	if !vecClose(camDir(got), camDir(custom), 1e-5) || got.OrthoHeight <= 0 {
		t.Fatalf("unmounted Fit Camera = %+v, want 1:1 fallback fit keeping direction of %+v", got, custom)
	}
}

func TestControlsSupercellAndErrors(t *testing.T) {
	t.Run("uniform supercell stepper fits camera and preserves selection", func(t *testing.T) {
		s := newControlsFixture(t, true, 2)
		_, f, _, tt, p := mountControlsAndCanvas(t, s)
		if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 2}}); err != nil {
			t.Fatal(err)
		}
		// Non-default orientation: supercell refit must keep it, not hard-reset.
		camBefore := orbitCamera(s.Snapshot().Camera, 75, -30)
		s.SetCamera(camBefore)
		callsBefore := f.count()

		if err := tt.Click("+"); err != nil {
			t.Fatal(err)
		}
		settleLatest(t, tt, p)
		sum := s.Summary()
		if sum.Supercell != [3]int{2, 2, 2} {
			t.Fatalf("supercell after + = %v, want [2 2 2]", sum.Supercell)
		}
		if !tt.HasText("Supercell: 2x2x2") {
			t.Fatalf("missing 2x2x2 label in %q", tt.Texts())
		}
		camAfterStep := s.Snapshot().Camera
		if camAfterStep == camBefore {
			t.Fatal("supercell increase did not fit camera")
		}
		if !vecClose(camDir(camAfterStep), camDir(camBefore), 1e-5) {
			t.Fatalf("supercell step hard-reset direction: before=%v after=%v", camDir(camBefore), camDir(camAfterStep))
		}
		s.SetCamera(camBefore)
		s.FitCameraToViewport(420, 180)
		if want := s.Snapshot().Camera; want != camAfterStep {
			t.Fatalf("supercell step camera = %+v, want viewport fit %+v", camAfterStep, want)
		}
		if got := s.Snapshot().Selection; len(got.Atoms) != 1 || got.Atoms[0].BaseCellAtom != 2 {
			t.Fatalf("supercell change lost selection: %+v", got)
		}
		if f.count() <= callsBefore {
			t.Fatal("supercell change did not render")
		}

		if err := tt.Click("-"); err != nil {
			t.Fatal(err)
		}
		settleLatest(t, tt, p)
		if sum := s.Summary(); sum.Supercell != [3]int{1, 1, 1} {
			t.Fatalf("supercell after - = %v, want [1 1 1]", sum.Supercell)
		}
	})

	t.Run("non-periodic supercell failure keeps state and shows error", func(t *testing.T) {
		s := newControlsFixture(t, false, 2)
		_, f, _, tt, p := mountControlsAndCanvas(t, s)
		camBefore := s.Snapshot().Camera
		callsBefore := f.count()

		if err := tt.Click("+"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		if sum := s.Summary(); sum.Supercell != [3]int{1, 1, 1} {
			t.Fatalf("failed supercell mutated session: %v", sum.Supercell)
		}
		if s.Snapshot().Camera != camBefore {
			t.Fatal("failed supercell changed camera")
		}
		if f.count() != callsBefore {
			t.Fatal("failed supercell triggered a render")
		}
		if !tt.HasText("Error:") || !tt.HasText("requires a lattice") {
			t.Fatalf("missing supercell error text: %q", tt.Texts())
		}
		if !tt.HasText("Supercell: 1x1x1") {
			t.Fatalf("stepper label changed on failed supercell: %q", tt.Texts())
		}

		// A subsequent successful action clears the error banner.
		if err := tt.Click("Wireframe"); err != nil {
			t.Fatal(err)
		}
		settleLatest(t, tt, p)
		if tt.HasText("Error:") {
			t.Fatalf("error text not cleared after successful action: %q", tt.Texts())
		}
	})

	t.Run("invalid style update is atomic and shows error", func(t *testing.T) {
		s := newControlsFixture(t, false, 2)
		_, _, ctls, tt, _ := mountControlsAndCanvas(t, s)
		repBefore := s.Snapshot().Style.Representation
		camBefore := s.Snapshot().Camera

		ctls.setRepresentation(viewer.Representation(250))
		tt.Frame()
		if got := s.Snapshot().Style.Representation; got != repBefore {
			t.Fatalf("invalid style error changed representation to %v", got)
		}
		if s.Snapshot().Camera != camBefore {
			t.Fatal("invalid style error changed camera")
		}
		if !tt.HasText("Error:") || !tt.HasText("unsupported representation") {
			t.Fatalf("missing style error text: %q", tt.Texts())
		}
	})
}

func TestControlsPropertiesAndSelectionFlow(t *testing.T) {
	s := newControlsFixture(t, false, 2)
	c, f, _, tt, p := mountControlsAndCanvas(t, s)

	atoms := []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}
	if err := s.SelectAtoms(viewer.SelectionReplace, atoms); err != nil {
		t.Fatal(err)
	}
	c.Invalidate()
	settleLatest(t, tt, p)

	if !tt.HasText("Selected: 2") {
		t.Fatalf("missing Selected: 2 in %q", tt.Texts())
	}
	wantDist, err := s.MeasureDistance(atoms[0], atoms[1])
	if err != nil {
		t.Fatal(err)
	}
	wantDistText := fmt.Sprintf("Distance: %.3f Angstrom", wantDist)
	if !tt.HasExactText(wantDistText) {
		t.Fatalf("missing exact %q in %q", wantDistText, tt.Texts())
	}
	// Active is atom 2 (O), at x = 1.5 Angstrom.
	if !tt.HasText("Atom O (ID 2) at (1.500, 0.000, 0.000) Angstrom") {
		t.Fatalf("missing active atom properties in %q", tt.Texts())
	}

	camBefore := s.Snapshot().Camera
	callsBefore := f.count()
	if err := tt.Click("Clear Selection"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	if sel := s.Snapshot().Selection; len(sel.Atoms) != 0 || sel.HasActive {
		t.Fatalf("Clear Selection left %+v", sel)
	}
	if s.Snapshot().Camera != camBefore {
		t.Fatal("Clear Selection changed camera")
	}
	if f.count() <= callsBefore {
		t.Fatal("Clear Selection did not render invalidated frame")
	}
	if !tt.HasText("Selected: 0") || !tt.HasText("No atom selected") {
		t.Fatalf("cleared summary missing in %q", tt.Texts())
	}

	// Selection errors from MeasureDistance are reported inline, never panicking.
	badOffset := chem.AtomOccurrence{BaseCellAtom: 1, CellOffset: chem.CellOffset{1, 0, 0}}
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{badOffset, {BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	c.Invalidate()
	settleLatest(t, tt, p)
	if !tt.HasText("Distance error:") {
		t.Fatalf("expected distance error text, got %q", tt.Texts())
	}

	// Unknown base-cell atom ID is reported cleanly in the properties line.
	s.SetSelection(viewer.Selection{
		Atoms:     []chem.AtomOccurrence{{BaseCellAtom: 999}},
		Active:    chem.AtomOccurrence{BaseCellAtom: 999},
		HasActive: true,
	})
	c.Invalidate()
	settleLatest(t, tt, p)
	if !tt.HasText("Atom 999 not found in structure") {
		t.Fatalf("missing not-found atom property text in %q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestControlsRefreshesAfterCanvasPick(t *testing.T) {
	s := newControlsFixture(t, false, 2)
	pick := &fakePicker{found: true, result: viewer.PickResult{
		Kind: viewer.PickAtom,
		Atom: chem.AtomOccurrence{BaseCellAtom: 2},
	}}
	cPick, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true), Picker: pick})
	if err != nil {
		t.Fatal(err)
	}
	defer cPick.Close()
	ctls, err := NewControls(ControlsOptions{Session: s, Component: cPick})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			cPick.View().Style(style.Width(200), style.Height(150))
			ctls.View()
		})
	}, 300, 420)
	defer tt.Close()
	p := onlyPresenter(t, cPick)
	settleLatest(t, tt, p)
	if !tt.HasText("Selected: 0") {
		t.Fatalf("initial Controls summary = %q, want Selected: 0", tt.Texts())
	}

	tt.ClickAt(ui.Point{X: 40, Y: 40})
	awaitLastPick(t, tt, p)
	settleLatest(t, tt, p)
	if !tt.HasText("Selected: 1") || !tt.HasText("Atom O (ID 2)") {
		t.Fatalf("Controls did not refresh after canvas pick: %q", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}
