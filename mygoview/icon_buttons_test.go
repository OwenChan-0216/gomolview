package mygoview

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func assertIconButton(t *testing.T, tt *ui.Tester, name, tooltip string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("icon button %q not found in accessibility tree", name)
	}
	if info.Description != tooltip {
		t.Errorf("button %q tooltip/description = %q, want %q", name, info.Description, tooltip)
	}
	w, h := info.UnclippedBounds.W, info.UnclippedBounds.H
	if math.Abs(float64(w-28)) > 1.5 || math.Abs(float64(h-28)) > 1.5 {
		t.Errorf("button %q bounds = %+v, want uniform ~28x28 DIP", name, info.UnclippedBounds)
	}
	return info
}

// assertIconOnlyInk checks that the painted ink inside a button stays within a
// small centered icon footprint rather than a wider text label. MyGo's Texts()
// lists accessible labels of icon-only buttons too, so pixel extents are used.
func assertIconOnlyInk(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("button %q missing for ink check", name)
	}
	r := info.UnclippedBounds
	img := tt.Image()
	bg := img.RGBAAt(int(r.X+r.W/2), int(r.Y+4))
	minX, minY, maxX, maxY := 1<<30, 1<<30, -1, -1
	for y := int(r.Y + 4); y < int(r.Y+r.H-4); y++ {
		for x := int(r.X + 4); x < int(r.X+r.W-4); x++ {
			if img.RGBAAt(x, y) != bg {
				minX = min(minX, x)
				maxX = max(maxX, x)
				minY = min(minY, y)
				maxY = max(maxY, y)
			}
		}
	}
	if maxX < minX || maxY < minY {
		t.Fatalf("button %q painted no icon pixels", name)
	}
	if iw, ih := maxX-minX+1, maxY-minY+1; iw > 20 || ih > 20 {
		t.Errorf("button %q ink box %dx%d exceeds icon footprint; visible text label rendered?", name, iw, ih)
	}
}

func countRectPixelDiff(a, b *image.RGBA, r ui.Rect) int {
	if a == nil || b == nil {
		return 0
	}
	x0 := max(int(r.X+2), a.Bounds().Min.X)
	y0 := max(int(r.Y+2), a.Bounds().Min.Y)
	x1 := min(int(r.X+r.W-2), a.Bounds().Max.X)
	y1 := min(int(r.Y+r.H-2), a.Bounds().Max.Y)
	changed := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ca := a.RGBAAt(x, y)
			cb := b.RGBAAt(x, y)
			if ca != cb {
				changed++
			}
		}
	}
	return changed
}

func TestIconOnlyInkHelperCatchesVisibleTextButton(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Button("Clear Selection").Style(style.Padding(4))
	}, 200, 80)
	defer tt.Close()
	info, ok := tt.AccessByRole(ui.RoleButton, "Clear Selection")
	if !ok {
		t.Fatal("reference text button missing")
	}
	r := info.Bounds
	img := tt.Image()
	bg := img.RGBAAt(int(r.X+2), int(r.Y+2))
	minX, maxX := 1<<30, -1
	for y := int(r.Y + 4); y < int(r.Y+r.H-4); y++ {
		for x := int(r.X + 4); x < int(r.X+r.W-4); x++ {
			if img.RGBAAt(x, y) != bg {
				minX = min(minX, x)
				maxX = max(maxX, x)
			}
		}
	}
	if maxX-minX+1 <= 20 {
		t.Fatalf("reference text button ink width = %d, want > 20", maxX-minX+1)
	}
}

func TestControlsIconButtonsAccessibilityAndLabels(t *testing.T) {
	s := newControlsFixture(t, true, 2)
	_, _, ctls, tt, _ := mountControlsAndCanvas(t, s)

	for _, tc := range [][2]string{
		{"-", "Decrease supercell"},
		{"+", "Increase supercell"},
	} {
		assertIconButton(t, tt, tc[0], tc[1])
		assertIconOnlyInk(t, tt, tc[0])
	}
	// Fit Camera and Clear Selection live once in the viewport overlay and are
	// not duplicated inside Controls.
	for _, name := range []string{"Fit Camera", "Clear Selection"} {
		assertIconButton(t, tt, name, name)
		assertIconOnlyInk(t, tt, name)
		n := 0
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == name {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("combined viewport+Controls %q button count = %d, want 1", name, n)
		}
	}
	ttOnly := ui.NewTester(func() { ctls.View() }, 320, 400)
	defer ttOnly.Close()
	for _, info := range ttOnly.AccessAll() {
		if info.Role == ui.RoleButton && (info.Name == "Fit Camera" || info.Name == "Clear Selection") {
			t.Fatalf("Controls-only tree still has %q button", info.Name)
		}
	}
	for _, label := range []string{"Ball and Stick", "Wireframe", "CPK"} {
		if !tt.HasExactText(label) {
			t.Fatalf("representation button %q should keep its visible text label", label)
		}
	}

	if err := tt.Click("+"); err != nil {
		t.Fatalf("click + icon button: %v", err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if got := s.Summary().Supercell; got != [3]int{2, 2, 2} {
		t.Fatalf("supercell after + click = %v, want 2x2x2", got)
	}
	if err := tt.Click("-"); err != nil {
		t.Fatalf("click - icon button: %v", err)
	}
	if got := s.Summary().Supercell; got != [3]int{1, 1, 1} {
		t.Fatalf("supercell after - click = %v, want 1x1x1", got)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestTimelineIconButtonsAndDynamicPlayPauseIcon(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester

	for _, tc := range [][2]string{
		{"Prev", "Previous frame"},
		{"Next", "Next frame"},
		{"Play", "Play frames"},
		{"Vibrate", "Start vibration preview"},
		{"Stop", "Stop vibration preview"},
	} {
		assertIconButton(t, tt, tc[0], tc[1])
		assertIconOnlyInk(t, tt, tc[0])
	}

	playRect, ok := tt.Find("Play")
	if !ok {
		t.Fatal("Play icon button rect not found")
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Frame()
	imgPlay := tt.Image()

	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	assertIconButton(t, tt, "Pause", "Pause playback")
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Frame()
	imgPause := tt.Image()
	if diff := countRectPixelDiff(imgPlay, imgPause, playRect); diff < 8 {
		t.Fatalf("Play -> Pause icon drawing changed only %d pixels in button interior; icon did not switch?", diff)
	}

	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Frame()
	imgPlayAgain := tt.Image()
	if diff := countRectPixelDiff(imgPlay, imgPlayAgain, playRect); diff > 4 {
		t.Fatalf("Pause -> Play did not restore Play icon appearance: %d differing pixels", diff)
	}

	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode 7 — 1539.6 cm^-1"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Vibrate"); err != nil {
		t.Fatalf("Vibrate icon button click: %v", err)
	}
	if !f.timeline.vibrating.Peek() {
		t.Fatal("Vibrate icon button did not start vibration")
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatalf("Stop icon button click: %v", err)
	}
	if f.timeline.vibrating.Peek() {
		t.Fatal("Stop icon button did not stop vibration")
	}
	assertTimelineCleanSignals(t, tt)
}
