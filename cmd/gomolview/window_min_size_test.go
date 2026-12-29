package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
)

func TestWindowOptionsUseContentSizeAndMinimums(t *testing.T) {
	for _, tc := range []struct {
		showControls bool
		wantMinW     int
		wantFormulaW int
	}{
		{showControls: true, wantMinW: 876, wantFormulaW: sidebarWidth + 360 + controlsSidebarSize},
		{showControls: false, wantMinW: 576, wantFormulaW: sidebarWidth + 360},
	} {
		content := ui.View(func() {})
		opts := windowOptions("GoMolView - water.xyz", 1024, 768, tc.showControls, [4]float32{0, 0, 0, 1}, content)
		if !opts.UseContentSize {
			t.Fatalf("showControls=%v: UseContentSize = false, want true", tc.showControls)
		}
		if opts.Width != 1024 || opts.Height != 768 {
			t.Fatalf("showControls=%v: initial Width/Height = %dx%d, want 1024x768", tc.showControls, opts.Width, opts.Height)
		}
		if opts.MinWidth != tc.wantMinW || opts.MinHeight != int(mygoview.MinViewportHeightDIP) {
			t.Fatalf("showControls=%v: MinWidth/MinHeight = %dx%d, want %dx%d", tc.showControls, opts.MinWidth, opts.MinHeight, tc.wantMinW, mygoview.MinViewportHeightDIP)
		}
		if opts.MinWidth != tc.wantFormulaW {
			t.Fatalf("MinWidth = %d, want formula result %d", opts.MinWidth, tc.wantFormulaW)
		}
		if opts.Title != "GoMolView - water.xyz" || opts.Content != content {
			t.Fatalf("options title/content not preserved: %+v", opts)
		}
	}
}

func assertMinSize(t *testing.T, win *fakeFullscreenWindow, wantW, wantH int) {
	t.Helper()
	if win.minWidth != wantW || win.minHeight != wantH {
		t.Fatalf("window minimum size = %dx%d (calls=%v), want %dx%d", win.minWidth, win.minHeight, win.minCalls, wantW, wantH)
	}
}

func TestWindowMinimumSizeTracksPanelFullScreenAndNativeEvents(t *testing.T) {
	f := newFullscreenFixture(t, false, false, true, 1000, 700)
	assertMinSize(t, f.win, 576, 214)

	if err := f.tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	assertMinSize(t, f.win, 876, 214)
	canvasID := f.els.canvas.ID()

	f.component.SetFullScreen(true)
	f.tt.Frame()
	assertMinSize(t, f.win, 360, 214)

	// Even if panel state changes while fullscreen, the minimum stays viewport-only
	// and exit restores the current panel state rather than the initial one.
	f.els.showPanel.Set(false)
	f.tt.Frame()
	assertMinSize(t, f.win, 360, 214)
	f.component.SetFullScreen(false)
	f.tt.Frame()
	assertMinSize(t, f.win, 576, 214)

	f.win.systemSet(true)
	f.tt.Frame()
	assertMinSize(t, f.win, 360, 214)
	f.els.showPanel.Set(true)
	f.tt.Frame()
	assertMinSize(t, f.win, 360, 214)
	f.win.systemSet(false)
	f.tt.Frame()
	assertMinSize(t, f.win, 876, 214)

	if f.els.canvas.ID() != canvasID || !f.els.canvas.Valid() {
		t.Fatal("canvas component was recreated while changing minimum size states")
	}
	if len(f.tt.Untracked()) != 0 || len(f.tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", f.tt.Untracked(), f.tt.StaticEffects())
	}
}

func TestWindowMinimumSizeScalesWithContentZoomAndCeils(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1200, 800)
	assertMinSize(t, f.win, 876, 214)

	f.tt.SetZoom(1.25)
	assertMinSize(t, f.win, 876*5/4, int(math.Ceil(214*1.25)))

	f.tt.SetZoom(1.3)
	assertMinSize(t, f.win, 1139, 279)

	f.tt.SetZoom(1.25)
	assertMinSize(t, f.win, 1095, 268)

	if err := f.tt.Click("Show controls"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	assertMinSize(t, f.win, 576*5/4, 268)

	f.component.SetFullScreen(true)
	f.tt.Frame()
	assertMinSize(t, f.win, 360*5/4, 268)

	f.tt.SetZoom(0.5)
	assertMinSize(t, f.win, 180, 107)

	f.tt.SetZoom(1)
	f.component.SetFullScreen(false)
	f.tt.Frame()
	assertMinSize(t, f.win, 576, 214)
}

func TestWindowMinimumSizeWatchCleanedUpOnClose(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1000, 700)
	before := len(f.win.minCalls)
	f.closeTester()

	f.component.SetFullScreen(true)
	if len(f.win.minCalls) != before {
		t.Fatalf("minimum-size Watch ran after view close: %v", f.win.minCalls[before:])
	}
}

func TestCanvasKeepsComponentMinimumHeight(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 900, 600)
	f.component.SetFullScreen(true)
	f.tt.Frame()
	f.tt.Resize(500, 150)
	f.tt.Frame()
	if got := f.els.canvas.Bounds().H; got < float32(mygoview.MinViewportHeightDIP)-1 {
		t.Fatalf("canvas height = %v, want >= %v when window is short", got, mygoview.MinViewportHeightDIP)
	}
}
