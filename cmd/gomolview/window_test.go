package main

import (
	"bytes"
	"context"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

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
	var els shellElements
	tt := ui.NewTester(func() {
		els = shellView(session, component, controls, "water.xyz", true)
	}, 1200, 800)
	defer tt.Close()

	assertRectNear(t, "sidebar", els.sidebar.Bounds(), 0, 0, sidebarWidth, 800)
	assertRectNear(t, "viewport", els.viewport.Bounds(), sidebarWidth, 0, 1200-sidebarWidth-controlsSidebarSize, 800)
	assertRectNear(t, "controls", els.controlsPanel.Bounds(), 1200-controlsSidebarSize, 0, controlsSidebarSize, 800)
	if !tt.Checked("Show controls") || !tt.HasText("water.xyz") {
		t.Fatal("expected checked Show controls and visible structure title")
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

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !els.controlsPanel.Valid() {
		t.Fatal("controls panel not recreated after showing")
	}
	assertRectNear(t, "restored viewport", els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth-controlsSidebarSize, 600)
	assertRectNear(t, "restored controls", els.controlsPanel.Bounds(), 960-controlsSidebarSize, 0, controlsSidebarSize, 600)
}

func TestShellLayoutInitiallyHiddenAndFitCamera(t *testing.T) {
	session, component, controls := newShellFixture(t)
	var els shellElements
	tt := ui.NewTester(func() {
		els = shellView(session, component, controls, "water.xyz", false)
	}, 900, 600)
	defer tt.Close()

	if tt.Checked("Show controls") {
		t.Fatal("Show controls checkbox should be unchecked initially")
	}
	assertRectNear(t, "viewport without controls", els.viewport.Bounds(), sidebarWidth, 0, 900-sidebarWidth, 600)

	before := session.Snapshot().Camera
	changed := before
	changed.Target[0] += 3
	changed.Eye[0] += 3
	session.SetCamera(changed)

	if err := tt.Click("Fit camera"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after := session.Snapshot().Camera
	if after == changed || after.Target != before.Target {
		t.Errorf("Fit camera button did not fit session camera: before=%+v changed=%+v after=%+v", before, changed, after)
	}
}
