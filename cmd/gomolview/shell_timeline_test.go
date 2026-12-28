package main

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestShellTrajectoryRightPanelLayoutResizeAndToggle(t *testing.T) {
	structure, doc, err := loadInputWithFormat(context.Background(), waterJSONLPath(), "auto")
	if err != nil {
		t.Fatal(err)
	}
	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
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
	defer component.Close()
	controls, err := mygoview.NewControls(mygoview.ControlsOptions{Session: session, Component: component})
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := mygoview.NewTimelineControls(mygoview.TimelineOptions{
		Document:  doc,
		Session:   session,
		Component: component,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer timeline.Close()

	var els *shellElements
	tt := ui.NewTester(func() {
		els = shellView(session, component, controls, "water_optimization.jsonl", false, timeline)
	}, 1200, 900)
	defer tt.Close()

	if els.timeline != nil {
		t.Fatal("timeline should not be mounted while right panel is hidden")
	}
	assertRectNear(t, "initial hidden-panel viewport", els.viewport.Bounds(), sidebarWidth, 0, 1200-sidebarWidth, 900)

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	checkRightTimeline := func(stage string, winW, winH float32) {
		t.Helper()
		if els.timeline == nil || !els.timeline.Valid() {
			t.Fatalf("%s: timeline not mounted in right panel", stage)
		}
		vp := els.viewport.Bounds()
		panel := els.controlsPanel.Bounds()
		assertRectNear(t, stage+" viewport", vp, sidebarWidth, 0, winW-sidebarWidth-controlsSidebarSize, winH)
		assertRectNear(t, stage+" controls panel", panel, winW-controlsSidebarSize, 0, controlsSidebarSize, winH)
		tl := els.timeline.Bounds()
		if tl.X < panel.X || tl.X+tl.W > panel.X+panel.W+1 {
			t.Fatalf("%s: timeline horizontally outside right panel: timeline=%+v panel=%+v", stage, tl, panel)
		}
		if tl.Y <= panel.Y {
			t.Fatalf("%s: timeline should sit below Controls inside right panel: timeline=%+v panel=%+v", stage, tl, panel)
		}
		if got := countButtonNamed(tt, "Play"); got != 1 {
			t.Fatalf("%s: Play button count = %d, want exactly one timeline", stage, got)
		}
		for _, name := range []string{"Prev", "Next", "Play"} {
			info, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("%s: button %q missing from access tree", stage, name)
			}
			r := info.UnclippedBounds
			if r.X < panel.X || r.X+r.W > panel.X+panel.W+1 {
				t.Fatalf("%s: button %q overflows right panel: %+v", stage, name, r)
			}
			if r.W < 20 || r.W > 32 || r.H < 20 || r.H > 32 {
				t.Fatalf("%s: button %q icon size = %+v, want compact ~28x28", stage, name, r)
			}
		}
	}

	checkRightTimeline("1200x900", 1200, 900)
	chartCount := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleImage && (strings.HasPrefix(info.Name, "Energy chart") || strings.HasPrefix(info.Name, "Max gradient chart")) {
			chartCount++
			if info.UnclippedBounds.H < 80 || info.UnclippedBounds.H > 120 {
				t.Fatalf("right-panel chart height = %v, want 80..120 DIP (%s)", info.UnclippedBounds.H, info.Name)
			}
			if info.UnclippedBounds.W < 240 || info.UnclippedBounds.W > 280 {
				t.Fatalf("right-panel chart width = %v, want 240..280 DIP (%s)", info.UnclippedBounds.W, info.Name)
			}
		}
	}
	if chartCount != 2 {
		t.Fatalf("right panel chart count = %d, want 2 for water optimization data", chartCount)
	}

	tt.Resize(960, 560)
	tt.Frame()
	checkRightTimeline("960x560 resized", 960, 560)

	if err := tt.Click("Next"); err != nil {
		t.Fatalf("timeline Next should be clickable in narrow right panel: %v", err)
	}
	if !tt.HasExactText("Frame 2 / 6") {
		t.Fatalf("Next click in right panel did not advance frame: %v", tt.Texts())
	}

	beforeScrollY := els.timeline.Bounds().Y
	panelRect := els.controlsPanel.Bounds()
	tt.Scroll(ui.Point{X: panelRect.X + panelRect.W/2, Y: panelRect.Y + 200}, 0, 400)
	tt.Frame()
	if afterY := els.timeline.Bounds().Y; afterY >= beforeScrollY {
		t.Fatalf("right ScrollView did not scroll timeline content: before Y=%v after Y=%v", beforeScrollY, afterY)
	}
	tt.Scroll(ui.Point{X: panelRect.X + panelRect.W/2, Y: panelRect.Y + 200}, 0, -400)
	tt.Frame()

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if els.timeline != nil && els.timeline.Valid() {
		t.Fatal("timeline still mounted after hiding right panel")
	}
	assertRectNear(t, "full center without bottom timeline", els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth, 560)

	if err := tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	checkRightTimeline("re-shown", 960, 560)
	if len(tt.Untracked()) != 0 {
		t.Fatalf("shell untracked signal reads: %v", tt.Untracked())
	}
}
