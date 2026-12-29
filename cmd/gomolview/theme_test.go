package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func assertPixelNear(t *testing.T, img image.Image, x, y int, want [3]uint8) {
	t.Helper()
	r, g, b, _ := img.At(x, y).RGBA()
	got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	for i := 0; i < 3; i++ {
		if int(math.Abs(float64(int(got[i])-int(want[i])))) > 2 {
			t.Fatalf("pixel (%d,%d) = %v, want near %v", x, y, got, want)
		}
	}
}

func TestThemeDefaultUnchanged(t *testing.T) {
	opts, err := parseFlags([]string{"-input", waterPath(), "-out", "out.png"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.theme != "default" || opts.representation != viewer.RepresentationBallAndStick {
		t.Fatalf("default flags theme=%q rep=%v", opts.theme, opts.representation)
	}

	theme, err := parseTheme("default")
	if err != nil {
		t.Fatal(err)
	}
	if theme.ScenePalette != viewer.DefaultScenePalette() {
		t.Fatalf("default ScenePalette = %+v, want DefaultScenePalette", theme.ScenePalette)
	}
	if theme.RenderOptions.Background != ([4]float32{0, 0, 0, 1}) || windowBackgroundHex(theme.RenderOptions.Background) != "#000000" {
		t.Fatalf("default background = %v, window hex = %q", theme.RenderOptions.Background, windowBackgroundHex(theme.RenderOptions.Background))
	}

	session, err := newCLISession(mustLoadWater(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	if session.ScenePalette() != viewer.DefaultScenePalette() {
		t.Fatalf("session palette = %+v, want DefaultScenePalette", session.ScenePalette())
	}
	st := session.Snapshot().Style
	if st.Representation != viewer.RepresentationBallAndStick || st.BondColors != viewer.BondColorDefault ||
		st.BallAndStickVDWScale != 0 || st.BondRadius != 0 {
		t.Fatalf("default style changed: %+v", st)
	}
	if got := session.ScenePalette().BondColors; got != viewer.BondColorElements {
		t.Fatalf("default palette bond colors = %v, want BondColorElements", got)
	}
}

func loadWaterStructure(t *testing.T) *chem.Structure {
	t.Helper()
	structure, err := loadStructure(context.Background(), waterPath())
	if err != nil {
		t.Fatal(err)
	}
	return structure
}

func mustLoadWater(t *testing.T) *chem.Structure {
	t.Helper()
	return loadWaterStructure(t)
}

func TestThemeTokyoNightHeadlessPNGBackground(t *testing.T) {
	out := filepath.Join(t.TempDir(), "tokyo.png")
	if err := runWithWriter([]string{
		"-input", waterPath(), "-out", out, "-theme", "tokyo-night",
		"-width", "160", "-height", "120",
	}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, out)
	assertPixelNear(t, img, 0, 0, [3]uint8{0x1A, 0x1B, 0x26})
	assertPixelNear(t, img, img.Bounds().Dx()-1, img.Bounds().Dy()-1, [3]uint8{0x1A, 0x1B, 0x26})
}

func TestThemeHoukmolWhiteBackgroundBlackBondsAndRepresentations(t *testing.T) {
	for _, tc := range []struct {
		repName string
		want    viewer.Representation
	}{
		{"ball-and-stick", viewer.RepresentationBallAndStick},
		{"wireframe", viewer.RepresentationWireframe},
		{"cpk", viewer.RepresentationSpaceFilling},
	} {
		t.Run(tc.repName, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "houkmol.png")
			var stdout bytes.Buffer
			if err := runWithWriter([]string{
				"-input", waterPath(), "-out", out, "-theme", "houkmol",
				"-representation", tc.repName, "-width", "320", "-height", "240",
				"-summary", "-json",
			}, &stdout); err != nil {
				t.Fatal(err)
			}
			img := decodePNG(t, out)
			assertPixelNear(t, img, 0, 0, [3]uint8{255, 255, 255})
			assertPixelNear(t, img, 319, 239, [3]uint8{255, 255, 255})

			opts, err := parseFlags([]string{
				"-input", waterPath(), "-out", out, "-theme", "houkmol", "-representation", tc.repName,
			})
			if err != nil {
				t.Fatal(err)
			}
			session, err := newCLISession(mustLoadWater(t), opts)
			if err != nil {
				t.Fatal(err)
			}
			pal := session.ScenePalette()
			wantPal := viewer.HoukmolScenePalette()
			if pal.ElementColors != viewer.ElementColorCYLview || pal.BondColors != viewer.BondColorBlack ||
				pal.ElementColors != wantPal.ElementColors {
				t.Fatalf("Houkmol palette = %+v, want %+v", pal, wantPal)
			}
			style := session.Snapshot().Style
			if style.Representation != tc.want {
				t.Fatalf("style representation = %v, want %v", style.Representation, tc.want)
			}
			wantStyle := viewer.HoukmolStyle()
			if style.BallAndStickVDWScale != wantStyle.BallAndStickVDWScale ||
				style.BondRadius != wantStyle.BondRadius || style.BondColors != wantStyle.BondColors ||
				style.AtomRadiusScale != wantStyle.AtomRadiusScale {
				t.Fatalf("Houkmol geometry changed: %+v, want %+v", style, wantStyle)
			}

			if tc.repName == "ball-and-stick" {
				blackPixels := 0
				b := img.Bounds()
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						r, g, bl, _ := img.At(x, y).RGBA()
						if r>>8 <= 15 && g>>8 <= 15 && bl>>8 <= 15 {
							blackPixels++
						}
					}
				}
				if blackPixels == 0 {
					t.Fatal("Houkmol ball-and-stick PNG has no near-black bond/atom pixels")
				}
			}
		})
	}
}

func TestThemeInvalidRejectedBeforeInputLoad(t *testing.T) {
	for _, name := range []string{"solarized", "", "Tokyo-Night"} {
		if _, err := parseFlags([]string{"-input", "/nonexistent/file.xyz", "-out", "x.png", "-theme", name}); err == nil ||
			!strings.Contains(err.Error(), "-theme") {
			t.Fatalf("parseFlags theme %q error = %v, want -theme error", name, err)
		}
		var stdout bytes.Buffer
		err := runWithWriter([]string{"-input", "/nonexistent/file.xyz", "-out", "x.png", "-theme", name}, &stdout)
		if err == nil || !strings.Contains(err.Error(), "must be default, tokyo-night, or houkmol") {
			t.Fatalf("runWithWriter theme %q error = %v", name, err)
		}
	}
}

func TestThemeHelpListsFlagAndChoices(t *testing.T) {
	var stdout bytes.Buffer
	if err := runWithWriter([]string{"-h"}, &stdout); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"-theme", "default, tokyo-night, or houkmol", "-theme tokyo-night", "-theme houkmol"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("help output missing %q", want)
		}
	}
}

func TestWindowOptionsBackgroundColorFollowsTheme(t *testing.T) {
	for _, tc := range []struct {
		theme mygoview.Theme
		hex   string
	}{
		{mygoview.DefaultTheme(), "#000000"},
		{mygoview.TokyoNightTheme(), "#1A1B26"},
		{mygoview.HoukmolTheme(), "#FFFFFF"},
	} {
		opts := windowOptions("GoMolView - water.xyz", 1024, 768, true, tc.theme.RenderOptions.Background, ui.View(func() {}))
		if opts.BackgroundColor != tc.hex {
			t.Fatalf("WindowOptions BackgroundColor = %q, want %q", opts.BackgroundColor, tc.hex)
		}
		if opts.MinWidth != sidebarWidth+int(mygoview.MinViewportWidthDIP)+controlsSidebarSize ||
			opts.MinHeight != int(mygoview.MinViewportHeightDIP) {
			t.Fatalf("window minimum changed: %dx%d", opts.MinWidth, opts.MinHeight)
		}
	}
	if got := windowBackgroundHex([4]float32{0.5, 2, -1, 0.3}); got != "#80FF00" {
		t.Fatalf("windowBackgroundHex clamp/round = %q, want #80FF00", got)
	}
}

func TestNewCLISessionPaletteRevisionOrderAndExpectedRev(t *testing.T) {
	st := loadWaterStructure(t)
	opts, err := parseFlags([]string{
		"-input", waterPath(), "-theme", "tokyo-night", "-cells", "1",
		"-representation", "wireframe", "-expected-rev", "1", "-summary",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := newCLISession(st, opts)
	if err != nil {
		t.Fatal(err)
	}
	// NewSession rev=1; scene params rev=2; palette rev=3; style rev=4; FitCamera rev=5.
	if got := session.Snapshot().Revision; got != 5 {
		t.Fatalf("session revision = %d, want 5 (params -> palette -> style -> fit order)", got)
	}
	if session.ScenePalette() != viewer.TokyoNightScenePalette() {
		t.Fatal("TokyoNight palette not applied")
	}
	if session.Snapshot().Style.Representation != viewer.RepresentationWireframe {
		t.Fatalf("style = %+v", session.Snapshot().Style)
	}

	// Stale expectedRev fails at scene params before palette/style are applied.
	opts.expectedRev = 99
	opts2 := opts
	if _, err := newCLISession(st, opts2); !errors.Is(err, viewer.ErrStaleRevision) {
		t.Fatalf("stale expectedRev error = %v, want ErrStaleRevision", err)
	}

	// Stale palette revision is rejected and leaves palette and revision untouched.
	palBefore := session.ScenePalette()
	revBefore := session.Snapshot().Revision
	err = session.SetScenePaletteIfRevision(revBefore-1, viewer.HoukmolScenePalette())
	if !errors.Is(err, viewer.ErrStaleRevision) {
		t.Fatalf("stale palette revision error = %v", err)
	}
	if session.Snapshot().Revision != revBefore || session.ScenePalette() != palBefore {
		t.Fatal("failed SetScenePaletteIfRevision mutated session state")
	}
}

type themeRecordingRenderer struct {
	optsCh chan viewer.RenderOptions
}

func (r *themeRecordingRenderer) Render(ctx context.Context, _ *image.RGBA, _ viewer.Snapshot, opts viewer.RenderOptions) error {
	select {
	case r.optsCh <- opts:
	default:
	}
	return nil
}

func TestComponentThemeOnlyOptionsUsesThemeRenderOptions(t *testing.T) {
	session, err := viewer.NewSession(loadWaterStructure(t), viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	theme := mygoview.TokyoNightTheme()
	theme.RenderOptions.Scale = 0.5
	rec := &themeRecordingRenderer{optsCh: make(chan viewer.RenderOptions, 16)}
	c, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: rec,
		Theme:    theme,
		// RenderOptions intentionally zero: a non-zero value would replace Theme.RenderOptions.
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()

	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-rec.optsCh:
			if got.Background != theme.RenderOptions.Background {
				t.Fatalf("render background = %v, want %v (not zero-valued override)", got.Background, theme.RenderOptions.Background)
			}
			if got.Scale <= 0 || got.Scale > 0.5 {
				t.Fatalf("render scale %v exceeds configured 0.5", got.Scale)
			}
			return
		case <-deadline:
			t.Fatal("timed out waiting for themed render")
		case <-time.After(20 * time.Millisecond):
			tt.Frame()
		}
	}
}
