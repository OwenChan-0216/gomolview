package main

import (
	"bytes"
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestParseFlagsHeadlessAndControls(t *testing.T) {
	defaults, err := parseFlags([]string{"-input", waterPath(), "-summary"})
	if err != nil {
		t.Fatal(err)
	}
	if defaults.headless || !defaults.controls || defaults.window {
		t.Fatalf("default flags = %+v, want headless=false controls=true window=false", defaults)
	}

	off, err := parseFlags([]string{"-input", waterPath(), "-window", "-controls=false"})
	if err != nil {
		t.Fatal(err)
	}
	if !off.window || off.controls {
		t.Fatalf("parsed flags = %+v, want window=true controls=false", off)
	}

	var stdout bytes.Buffer
	if err := runWithWriter([]string{
		"-input", waterPath(), "-headless", "-controls=false", "-summary",
	}, &stdout); err != nil {
		t.Fatalf("headless run: %v", err)
	}
	if !strings.Contains(stdout.String(), "atoms: 3\n") {
		t.Fatalf("unexpected headless summary: %q", stdout.String())
	}

	err = runWithWriter([]string{"-input", waterPath(), "-headless", "-window"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("-headless -window error = %v, want conflict error", err)
	}
}

func newShellFixture(t *testing.T) (*viewer.Session, *mygoview.Component, *mygoview.Controls) {
	t.Helper()
	structure, err := loadStructure(context.Background(), waterPath())
	if err != nil {
		t.Fatal(err)
	}
	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	session.FitCamera()
	component, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: viewer.NewRenderer(),
		RenderOptions: viewer.RenderOptions{
			Quality: viewer.QualityInteractive,
			Scale:   1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(component.Close)
	controls, err := mygoview.NewControls(mygoview.ControlsOptions{
		Session:   session,
		Component: component,
	})
	if err != nil {
		t.Fatal(err)
	}
	return session, component, controls
}

func assertRectNear(t *testing.T, label string, got ui.Rect, wantX, wantY, wantW, wantH float32) {
	t.Helper()
	const tol = 1.0
	if math.Abs(float64(got.X-wantX)) > tol || math.Abs(float64(got.Y-wantY)) > tol ||
		math.Abs(float64(got.W-wantW)) > tol || math.Abs(float64(got.H-wantH)) > tol {
		t.Errorf("%s rect = %+v, want X=%v Y=%v W=%v H=%v", label, got, wantX, wantY, wantW, wantH)
	}
}

func TestShellLayoutCompositionResizeAndToggle(t *testing.T) {
	session, component, controls := newShellFixture(t)
	var els *shellElements
	tt := ui.NewTester(func() {
		els = shellView(session, component, controls, "water.xyz", true, nil)
	}, 1200, 800)
	defer tt.Close()

	assertRectNear(t, "sidebar", els.sidebar.Bounds(), 0, 0, sidebarWidth, 800)
	assertRectNear(t, "viewport", els.viewport.Bounds(), sidebarWidth, 0, 1200-sidebarWidth-controlsSidebarSize, 800)
	assertRectNear(t, "controls", els.controlsPanel.Bounds(), 1200-controlsSidebarSize, 0, controlsSidebarSize, 800)
	if !tt.Checked("Show controls") || !tt.HasText("water.xyz") {
		t.Fatal("expected checked Show controls and visible structure title")
	}
	if !tt.HasText("Drag: orbit") {
		t.Fatal("sidebar lost operation help text")
	}
	// Reset/Fit/Clear and Zoom buttons live once in the viewport overlay; Fit
	// and Clear are not duplicated in the right-hand Controls panel.
	for _, name := range []string{"Fit Camera", "Clear Selection", "Reset view", "Zoom in", "Zoom out"} {
		if got := countButtonNamed(tt, name); got != 1 {
			t.Fatalf("%s button count = %d, want 1 in viewport", name, got)
		}
	}
	if got := countButtonNamed(tt, "Fit camera"); got != 0 {
		t.Fatalf("duplicate lowercase Fit camera button count = %d, want 0", got)
	}
	if fitInfo, ok := tt.AccessByRole(ui.RoleButton, "Fit Camera"); !ok {
		t.Fatal("Fit Camera button missing")
	} else {
		vp := els.viewport.Bounds()
		b := fitInfo.Bounds
		if b.X < vp.X || b.X+b.W > vp.X+vp.W || b.Y < vp.Y || b.Y+b.H > vp.Y+vp.H {
			t.Fatalf("Fit Camera button %+v outside viewport %+v", b, vp)
		}
	}
	if tt.HasExactText("Structure") || tt.HasText("Atoms:") || tt.HasText("Bonds:") || tt.HasText("Periodic:") {
		t.Fatalf("left sidebar still shows duplicate structure summary: %v", tt.Texts())
	}
	if got := countTextsContaining(tt, "Structure:"); got != 1 {
		t.Fatalf("structure summary occurrence count = %d, want 1 in Controls (%v)", got, tt.Texts())
	}

	tt.Resize(960, 600)
	assertRectNear(t, "resized sidebar", els.sidebar.Bounds(), 0, 0, sidebarWidth, 600)
	assertRectNear(t, "resized viewport", els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth-controlsSidebarSize, 600)
	assertRectNear(t, "resized controls", els.controlsPanel.Bounds(), 960-controlsSidebarSize, 0, controlsSidebarSize, 600)

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if els.controlsPanel.Valid() {
		t.Fatal("controls panel still valid after hiding")
	}
	assertRectNear(t, "full-center viewport", els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth, 600)
	if got := countButtonNamed(tt, "Fit Camera"); got != 1 {
		t.Fatalf("Fit Camera count after hiding right panel = %d, want 1 in viewport", got)
	}

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !els.controlsPanel.Valid() {
		t.Fatal("controls panel not recreated after showing")
	}
	assertRectNear(t, "restored viewport", els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth-controlsSidebarSize, 600)
	assertRectNear(t, "restored controls", els.controlsPanel.Bounds(), 960-controlsSidebarSize, 0, controlsSidebarSize, 600)
	if got := countButtonNamed(tt, "Fit Camera"); got != 1 {
		t.Fatalf("Fit Camera count after re-showing right panel = %d, want 1", got)
	}
}

func TestShellLayoutInitiallyHiddenAndFitCamera(t *testing.T) {
	session, component, controls := newShellFixture(t)
	var els *shellElements
	tt := ui.NewTester(func() {
		els = shellView(session, component, controls, "water.xyz", false, nil)
	}, 900, 600)
	defer tt.Close()

	if tt.Checked("Show controls") {
		t.Fatal("Show controls checkbox should be unchecked initially")
	}
	assertRectNear(t, "viewport without controls", els.viewport.Bounds(), sidebarWidth, 0, 900-sidebarWidth, 600)
	// Fit/Clear live on the viewport, so hiding the right Controls panel keeps
	// them available exactly once and never introduces duplicates.
	for _, name := range []string{"Fit Camera", "Clear Selection", "Reset view", "Zoom in", "Zoom out"} {
		if countButtonNamed(tt, name) != 1 || countButtonNamed(tt, "Fit camera") != 0 {
			t.Fatalf("viewport button %q missing or duplicated with hidden controls panel", name)
		}
	}
	if countTextsContaining(tt, "Structure:") != 0 {
		t.Fatal("hidden shell should have no structure summary")
	}

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if countButtonNamed(tt, "Fit Camera") != 1 || countButtonNamed(tt, "Clear Selection") != 1 || countButtonNamed(tt, "Fit camera") != 0 {
		t.Fatalf("shown shell Fit/Clear buttons duplicated or missing: Fit Camera=%d Clear Selection=%d",
			countButtonNamed(tt, "Fit Camera"), countButtonNamed(tt, "Clear Selection"))
	}
	if countTextsContaining(tt, "Structure:") != 1 {
		t.Fatalf("structure summary count after showing controls = %d, want 1", countTextsContaining(tt, "Structure:"))
	}

	atomID := session.Structure().Atoms[0].ID
	if err := session.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: atomID}}); err != nil {
		t.Fatal(err)
	}
	// Non-default orientation looking diagonally at an off-origin target.
	changed := viewer.Camera{
		Projection:  viewer.ProjectionOrthographic,
		Eye:         viewer.Vec3{16, 11, 19},
		Target:      viewer.Vec3{3, 2, 1},
		Up:          viewer.Vec3{0.2, 1, 0.1},
		OrthoHeight: 40,
		Near:        1,
		Far:         100,
	}
	session.SetCamera(changed)
	dirBefore := normDir(changed.Target, changed.Eye)
	if math.Abs(float64(dirBefore[2])) > 0.99 {
		t.Fatalf("test camera should start off default axis: dir=%v", dirBefore)
	}

	if err := tt.Click("Fit Camera"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	afterFit := session.Snapshot().Camera
	dirAfterFit := normDir(afterFit.Target, afterFit.Eye)
	if afterFit == changed || math.Abs(float64(dirAfterFit[2])) > 0.99 {
		t.Fatalf("Fit Camera hard-reset or failed to move camera: before=%+v after=%+v", changed, afterFit)
	}
	for i := 0; i < 3; i++ {
		if math.Abs(float64(dirAfterFit[i]-dirBefore[i])) > 1e-5 {
			t.Fatalf("Fit Camera changed viewing direction: before=%v after=%v", dirBefore, dirAfterFit)
		}
	}

	if err := tt.Click("Reset view"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	afterReset := session.Snapshot().Camera
	if afterReset == afterFit {
		t.Fatal("Reset view matched current-direction Fit camera")
	}
	if afterReset.Target != (viewer.Vec3{}) || afterReset.Up != (viewer.Vec3{0, 1, 0}) {
		t.Fatalf("Reset view did not restore origin target and default up: %+v", afterReset)
	}
	dirAfterReset := normDir(afterReset.Target, afterReset.Eye)
	if math.Abs(float64(dirAfterReset[0])) > 1e-6 || math.Abs(float64(dirAfterReset[1])) > 1e-6 || math.Abs(float64(dirAfterReset[2]+1)) > 1e-6 {
		t.Fatalf("Reset view direction = %v, want default (0,0,-1)", dirAfterReset)
	}
	if len(session.Snapshot().Selection.Atoms) != 1 {
		t.Fatal("Reset view lost selection")
	}
}

func countButtonNamed(tt *ui.Tester, name string) int {
	n := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name {
			n++
		}
	}
	return n
}

func countTextsContaining(tt *ui.Tester, sub string) int {
	n := 0
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, sub) {
			n++
		}
	}
	return n
}

func normDir(target, eye viewer.Vec3) [3]float64 {
	v := [3]float64{float64(target[0] - eye[0]), float64(target[1] - eye[1]), float64(target[2] - eye[2])}
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
