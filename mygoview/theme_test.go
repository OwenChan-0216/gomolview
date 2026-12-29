package mygoview

import (
	"context"
	"errors"
	"image/color"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestThemePresetsAndNormalization(t *testing.T) {
	def := DefaultTheme()
	if !reflect.DeepEqual(def.ScenePalette, viewer.DefaultScenePalette()) {
		t.Fatal("DefaultTheme ScenePalette != DefaultScenePalette")
	}
	if def.RenderOptions.Scale != 1 || def.RenderOptions.Background != ([4]float32{0, 0, 0, 1}) {
		t.Fatalf("DefaultTheme RenderOptions = %+v", def.RenderOptions)
	}
	wantOverlay := OverlayTheme{
		Background:      style.RGBA(0, 0, 0, 0.62),
		HoverBackground: style.RGBA(0, 0, 0, 0.82),
		Border:          style.RGBA(255, 255, 255, 0.24),
		Foreground:      style.RGB(235, 238, 245),
	}
	if def.Overlay != wantOverlay || DefaultOverlayTheme() != wantOverlay {
		t.Fatalf("default overlay = %+v, want %+v", def.Overlay, wantOverlay)
	}
	if got := normalizeTheme(Theme{}); !reflect.DeepEqual(got, def) {
		t.Fatalf("normalizeTheme(zero) = %+v, want %+v", got, def)
	}

	partial := normalizeOverlayTheme(OverlayTheme{Foreground: style.Transparent})
	if partial.Foreground != style.Transparent || partial.Background != def.Overlay.Background ||
		partial.HoverBackground != def.Overlay.HoverBackground || partial.Border != def.Overlay.Border {
		t.Fatalf("partial overlay normalization = %+v", partial)
	}

	tokyo := TokyoNightTheme()
	if !reflect.DeepEqual(tokyo.ScenePalette, viewer.TokyoNightScenePalette()) {
		t.Fatal("TokyoNight ScenePalette mismatch")
	}
	if tokyo.RenderOptions.Background != rgbaUnit(0x1A, 0x1B, 0x26) {
		t.Fatalf("TokyoNight background = %v, want #1A1B26", tokyo.RenderOptions.Background)
	}
	if tokyo.Overlay.Foreground != style.Hex("#C0CAF5") {
		t.Fatalf("TokyoNight overlay foreground = %+v, want #C0CAF5", tokyo.Overlay.Foreground)
	}

	houk := HoukmolTheme()
	if !reflect.DeepEqual(houk.ScenePalette, viewer.HoukmolScenePalette()) {
		t.Fatal("Houkmol ScenePalette mismatch")
	}
	if houk.RenderOptions.Background != ([4]float32{1, 1, 1, 1}) {
		t.Fatalf("Houkmol background = %v, want white", houk.RenderOptions.Background)
	}
	if tokyo.RenderOptions.Background != ([4]float32)(tokyo.ScenePalette.Background) {
		t.Fatalf("TokyoNight background %v should match core palette suggestion %v", tokyo.RenderOptions.Background, tokyo.ScenePalette.Background)
	}
	if houk.RenderOptions.Background != ([4]float32)(houk.ScenePalette.Background) {
		t.Fatalf("Houkmol background %v should match core palette suggestion %v", houk.RenderOptions.Background, houk.ScenePalette.Background)
	}
	if houk.Overlay.Foreground == def.Overlay.Foreground || houk.Overlay.Foreground.R > 100 {
		t.Fatalf("Houkmol overlay foreground should be dark, got %+v", houk.Overlay.Foreground)
	}
	if reflect.DeepEqual(tokyo.ScenePalette, houk.ScenePalette) {
		t.Fatal("expected distinct Tokyo Night and Houkmol presets in test fixture")
	}

	for _, scale := range []float32{0, -1, 2, float32(math.NaN()), float32(math.Inf(1))} {
		if got := normalizeRenderOptions(viewer.RenderOptions{Scale: scale}).Scale; got != 1 {
			t.Fatalf("Scale %v normalized to %v, want 1", scale, got)
		}
	}
	customBG := [4]float32{0.1, 0.2, 0.3, 0.5}
	if got := normalizeRenderOptions(viewer.RenderOptions{Scale: 0.5, Background: customBG}); got.Scale != 0.5 || got.Background != customBG {
		t.Fatalf("valid RenderOptions changed: %+v", got)
	}
}

func TestDefaultAppearanceAndLegacyRenderOptions(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	legacyBG := [4]float32{0.12, 0.16, 0.2, 1}
	externalPalette := viewer.TokyoNightScenePalette()
	if err := s.SetScenePalette(externalPalette); err != nil {
		t.Fatal(err)
	}
	revBefore := s.Snapshot().Revision
	c, err := New(Options{
		Session:       s,
		Renderer:      f,
		RenderOptions: viewer.RenderOptions{Scale: 3, Background: legacyBG},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.paletteApplied || s.ScenePalette() != externalPalette {
		t.Fatal("legacy Options without Theme should preserve the session's existing palette")
	}
	if s.Snapshot().Revision != revBefore {
		t.Fatalf("legacy New changed session revision: %d -> %d", revBefore, s.Snapshot().Revision)
	}
	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	last := f.lastCall(t)
	if last.opts.Scale != 1 || last.opts.Background != legacyBG {
		t.Fatalf("legacy RenderOptions = %+v, want Scale 1 Background %v", last.opts, legacyBG)
	}
	if c.overlayTheme.Peek() != DefaultOverlayTheme() {
		t.Fatalf("default overlay signal = %+v", c.overlayTheme.Peek())
	}
	res := style.Resolve(overlayButtonColorStyle(DefaultOverlayTheme()))
	if res.Background() != DefaultOverlayTheme().Background ||
		res.BorderColor() != DefaultOverlayTheme().Border ||
		res.TextColor() != DefaultOverlayTheme().Foreground {
		t.Fatalf("resolved default overlay button colors mismatch: %+v", res)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestTokyoNightAndHoukmolRenderedBackgroundAndOverlay(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	c, err := New(Options{Session: s, Renderer: viewer.NewRenderer(), Theme: TokyoNightTheme()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	tt.Frame()

	img := tt.Image()
	if got := img.RGBAAt(2, 2); !nearRGBA(got, [4]uint8{0x1A, 0x1B, 0x26, 255}, 1) {
		t.Fatalf("Tokyo Night canvas corner = %v, want #1A1B26", got)
	}

	tokyoReset := viewportButtonRect(t, tt, "Reset view")
	if got := img.RGBAAt(int(tokyoReset.X+tokyoReset.W/2), int(tokyoReset.Y+3)); got.A != 255 {
		t.Fatalf("expected opaque composited Tokyo button pixel, got %v", got)
	}

	if err := c.SetTheme(HoukmolTheme()); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	tt.Frame()
	img = tt.Image()
	if got := img.RGBAAt(2, 2); !nearRGBA(got, [4]uint8{255, 255, 255, 255}, 1) {
		t.Fatalf("Houkmol canvas corner = %v, want white", got)
	}
	houkButton := style.Resolve(overlayButtonColorStyle(c.overlayTheme.Peek()))
	if houkButton.TextColor() != HoukmolTheme().Overlay.Foreground ||
		houkButton.Background() != HoukmolTheme().Overlay.Background {
		t.Fatalf("Houkmol resolved button style = bg %+v fg %+v", houkButton.Background(), houkButton.TextColor())
	}

	// Sample dark text pixels inside a Houkmol overlay button icon (dark on light).
	tt.MoveTo(ui.Point{X: 400, Y: 200})
	tt.Frame()
	img = tt.Image()
	foundDark, foundLight := false, false
	r := viewportButtonRect(t, tt, "Reset view")
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			px := img.RGBAAt(x, y)
			if px.R < 90 && px.G < 90 && px.B < 90 {
				foundDark = true
			}
			if px.R > 240 && px.G > 240 && px.B > 240 {
				foundLight = true
			}
		}
	}
	if !foundDark || !foundLight {
		t.Fatalf("Houkmol button should contain dark icon and light panel: dark=%v light=%v", foundDark, foundLight)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func nearRGBA(a color.RGBA, b [4]uint8, tol uint8) bool {
	return absDiff(a.R, b[0]) <= tol && absDiff(a.G, b[1]) <= tol &&
		absDiff(a.B, b[2]) <= tol && absDiff(a.A, b[3]) <= tol
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestOverlayHoverBackgroundReactiveUpdate(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f, Theme: DefaultTheme()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	tt.Frame()

	if err := tt.Hover("Reset view"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	hoverBefore := tt.Image().RGBAAt(int(viewportButtonRect(t, tt, "Reset view").X+14), int(viewportButtonRect(t, tt, "Reset view").Y+3))

	custom := DefaultTheme()
	custom.Overlay.HoverBackground = style.RGBA(210, 30, 50, 0.95)
	if err := c.SetTheme(custom); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 10, Y: 300})
	tt.MoveTo(ui.Point{X: 460, Y: 20})
	if err := tt.Hover("Reset view"); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	tt.Frame()
	rr := viewportButtonRect(t, tt, "Reset view")
	hoverAfter := tt.Image().RGBAAt(int(rr.X+rr.W/2), int(rr.Y+3))
	if hoverAfter == hoverBefore || hoverAfter.R < 170 || hoverBefore.R > 120 {
		t.Fatalf("hover background pixel did not update: before=%v after=%v", hoverBefore, hoverAfter)
	}
}

func TestSetThemeRuntimeSwitchBackgroundRevisionAndReturn(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	initial := DefaultTheme()
	c, err := New(Options{Session: s, Renderer: f, Theme: initial})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var el1, el2 ui.Element
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			el1 = c.View().Style(style.Width(360), style.Height(240))
			el2 = c.View().Style(style.Width(360), style.Height(240))
		})
	}, 800, 320)
	defer tt.Close()
	mounts := livePresenters(c)
	if len(mounts) != 2 {
		t.Fatalf("mounts = %d, want 2", len(mounts))
	}
	for _, p := range mounts {
		settleLatest(t, tt, p)
	}

	switchTheme := func(th Theme) {
		t.Helper()
		if err := c.SetTheme(th); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, p := range livePresenters(c) {
			settleLatest(t, tt, p)
		}
		if c.overlayTheme.Peek() != th.Overlay {
			t.Fatalf("overlay signal = %+v, want %+v", c.overlayTheme.Peek(), th.Overlay)
		}
	}

	tokyo := TokyoNightTheme()
	switchTheme(tokyo)
	if s.ScenePalette() != tokyo.ScenePalette {
		t.Fatal("SetTheme did not apply TokyoNight ScenePalette to Session")
	}
	revAfterTokyo := s.Snapshot().Revision

	// Background-only change with identical palette: revision must not advance.
	bgOnly := tokyo
	bgOnly.RenderOptions.Background = [4]float32{0.25, 0.35, 0.45, 1}
	switchTheme(bgOnly)
	if rev := s.Snapshot().Revision; rev != revAfterTokyo {
		t.Fatalf("background-only SetTheme changed revision %d -> %d", revAfterTokyo, rev)
	}
	for _, m := range livePresenters(c) {
		if got := m.renderOptions(); got != bgOnly.RenderOptions {
			t.Fatalf("mount %p render options = %+v, want %+v", m, got, bgOnly.RenderOptions)
		}
	}
	if f.lastCall(t).opts.Background != bgOnly.RenderOptions.Background {
		t.Fatalf("renderer last background = %v, want %v", f.lastCall(t).opts.Background, bgOnly.RenderOptions.Background)
	}

	// Repeated identical theme must not bump revision or recompile palette.
	revBeforeRepeat := s.Snapshot().Revision
	switchTheme(bgOnly)
	if s.Snapshot().Revision != revBeforeRepeat {
		t.Fatal("repeating identical theme changed session revision")
	}

	customStyle := viewer.Style{Representation: viewer.RepresentationWireframe, AtomRadiusScale: 1, BondRadius: 0.1}
	s.SetStyle(customStyle)
	houk := HoukmolTheme()
	switchTheme(houk)
	if s.ScenePalette() != houk.ScenePalette {
		t.Fatal("Houkmol ScenePalette not applied to Session")
	}
	if s.Snapshot().Style != customStyle {
		t.Fatal("HoukmolTheme must stay separate from core geometry Style and preserve Session.Style")
	}
	switchTheme(tokyo)
	switchTheme(DefaultTheme())
	if s.ScenePalette() != viewer.DefaultScenePalette() {
		t.Fatal("returning to DefaultTheme did not restore default Session palette")
	}

	if !el1.Valid() || !el2.Valid() {
		t.Fatal("theme switches should not unmount viewport elements")
	}
	if len(livePresenters(c)) != 2 {
		t.Fatal("theme switches replaced presenters")
	}
	// Overlay-only change also leaves scene revision untouched.
	ovOnly := DefaultTheme()
	ovOnly.Overlay.HoverBackground = style.RGB(90, 20, 40)
	revBeforeOverlay := s.Snapshot().Revision
	switchTheme(ovOnly)
	if s.Snapshot().Revision != revBeforeOverlay {
		t.Fatal("overlay-only SetTheme changed session revision")
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

type concurrentThemePicker struct {
	started  chan viewer.RenderOptions
	release  chan struct{}
	finished chan struct{}
}

func (p *concurrentThemePicker) Pick(_ context.Context, _ viewer.Snapshot, _, _, _, _ int, opts viewer.RenderOptions) (viewer.PickResult, bool, error) {
	p.started <- opts
	<-p.release
	p.finished <- struct{}{}
	return viewer.PickResult{}, false, nil
}

func TestThemeConcurrentPickerAndRenderRace(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	const nPicks = 12
	pick := &concurrentThemePicker{
		started:  make(chan viewer.RenderOptions, nPicks),
		release:  make(chan struct{}),
		finished: make(chan struct{}, nPicks),
	}
	c, err := New(Options{
		Session:       s,
		Renderer:      f,
		Picker:        pick,
		Theme:         DefaultTheme(),
		RenderOptions: viewer.RenderOptions{Scale: 0.5, Background: [4]float32{0.1, 0.1, 0.1, 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View().Style(style.Width(360), style.Height(240)) }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	stopReaders := make(chan struct{})
	readerErr := make(chan string, 8)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stopReaders:
					return
				default:
					o := p.renderOptions()
					if o.Background[0] == 0.1 && o.Scale != 0.5 {
						readerErr <- "torn scale for background A"
					}
				}
			}
		}()
	}

	for range nPicks {
		p.startPick(20, 20, viewer.SelectionReplace)
	}
	for range nPicks {
		select {
		case got := <-pick.started:
			if got.Background != ([4]float32{0.1, 0.1, 0.1, 1}) {
				readerErr <- "pick saw wrong initial background"
			}
		case <-time.After(testTimeout):
			t.Fatal("timed out waiting for concurrent pick start")
		}
	}

	// Theme switches on the main thread while pick and reader goroutines run.
	for i := range 10 {
		th := TokyoNightTheme()
		if i%2 == 1 {
			th = HoukmolTheme()
		}
		if err := c.SetTheme(th); err != nil {
			t.Fatal(err)
		}
		if err := c.SetRenderOptions(viewer.RenderOptions{
			Scale:      0.5,
			Background: [4]float32{0.1, float32(i%3) * 0.1, 0.1, 1},
		}); err != nil {
			t.Fatal(err)
		}
		p.requestFrame()
	}
	close(pick.release)
	for range nPicks {
		select {
		case <-pick.finished:
		case <-time.After(testTimeout):
			t.Fatal("timed out waiting for concurrent picks to finish")
		}
	}
	close(stopReaders)
	wg.Wait()
	close(readerErr)
	for msg := range readerErr {
		t.Fatal(msg)
	}
	for range 3 {
		tt.Frame()
	}
	settleLatest(t, tt, p)
	last := p.renderOptions()
	if last.Scale != 0.5 || last.Background[1] != 0 {
		t.Fatalf("final render options not latest: %+v", last)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v staticEffects=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestSetThemeDPRFullscreenAndCameraPreservation(t *testing.T) {
	s, occs := newEmbedFixtureSession(t, 4)
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[0], occs[1]}); err != nil {
		t.Fatal(err)
	}
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f, Theme: DefaultTheme()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View().Style(style.Width(360), style.Height(240)) }, 500, 400)
	defer tt.Close()
	tt.SetScale(2)
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	camBefore := s.Snapshot().Camera
	if err := tt.Click("Enter fullscreen"); err != nil {
		t.Fatal(err)
	}
	if !c.FullScreen() {
		t.Fatal("expected fullscreen after button click")
	}
	tokyo := TokyoNightTheme()
	if err := c.SetTheme(tokyo); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	last := f.lastCall(t)
	if last.bounds.Dx() != 720 || last.bounds.Dy() != 480 || last.opts.Background != tokyo.RenderOptions.Background {
		t.Fatalf("fullscreen DPR2 themed render bounds=%v opts=%+v", last.bounds, last.opts)
	}
	if !c.FullScreen() {
		t.Fatal("SetTheme exited fullscreen")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Exit fullscreen"); !ok {
		t.Fatal("fullscreen button label lost after SetTheme")
	}
	if s.Snapshot().Camera != camBefore || len(s.Snapshot().Selection.Atoms) != 2 {
		t.Fatal("SetTheme moved camera or changed selection")
	}
	if mountedCount(c) != 1 {
		t.Fatal("SetTheme changed mount count in fullscreen")
	}
	c.SetFullScreen(false)
	if err := c.SetTheme(HoukmolTheme()); err != nil {
		t.Fatal(err)
	}
	settleLatest(t, tt, p)
	if f.lastCall(t).opts.Background != ([4]float32{1, 1, 1, 1}) {
		t.Fatal("windowed theme switch did not apply Houkmol background")
	}
}

func TestMinViewportConstantsAndHUDAvoidRightButtons(t *testing.T) {
	if MinViewportWidthDIP != 360 || MinViewportHeightDIP != 214 {
		t.Fatalf("min viewport constants = %v, %v", MinViewportWidthDIP, MinViewportHeightDIP)
	}
	s, occs := newEmbedFixtureSession(t, 5)
	c, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var root ui.Element
	tt := ui.NewTester(func() { root = c.View().Style(style.Width(360), style.Height(214)) }, 600, 500)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	if r := root.LayoutBounds(); math.Abs(float64(r.W-360)) > 0.01 || math.Abs(float64(r.H-214)) > 0.01 {
		t.Fatalf("default minimum root bounds = %+v, want 360x214", r)
	}
	if got := p.hudMaxWidth.Peek(); got <= 0 || got > root.LayoutBounds().W-2*viewportOverlayMarginDIP-viewportButtonSizeDIP {
		t.Fatalf("hud max width %v does not reserve right button space", got)
	}

	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{occs[0], occs[1]}); err != nil {
		t.Fatal(err)
	}
	c.Invalidate()
	p.el.Focus()
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Frame()

	measurement := p.measurementText()
	roam := p.roamText()
	if measurement == "" || roam == "" {
		t.Fatalf("expected both HUDs visible at 360x214: measurement=%q roam=%q", measurement, roam)
	}

	resetRect := viewportButtonRect(t, tt, "Reset view")
	fitRect := viewportButtonRect(t, tt, "Fit Camera")
	clearRect := viewportButtonRect(t, tt, "Clear Selection")
	zoomOutRect := viewportButtonRect(t, tt, "Zoom out")
	buttons := []ui.Rect{resetRect, fitRect, clearRect, zoomOutRect}

	// The HUD box right edge (left margin + MaxWidth) must stay left of buttons.
	if panelRight := viewportOverlayMarginDIP + p.hudMaxWidth.Peek(); panelRight > resetRect.X {
		t.Fatalf("HUD panel right bound %v exceeds right button left %v", panelRight, resetRect.X)
	}

	for _, text := range []string{measurement, roam, roamHintText} {
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("HUD text %q not found: %v", text, tt.Texts())
		}
		if r.H > 20 {
			t.Fatalf("HUD text %q wrapped to height %v, want single line", text, r.H)
		}
		for _, br := range buttons {
			if rectsIntersect(r, br) {
				t.Fatalf("HUD text %q rect %+v intersects button %+v", text, r, br)
			}
		}
	}

	// Default minimum clamps a smaller requested size; explicit MinWidth(0)
	// and MinHeight(0) override it.
	s2 := newSession(t)
	c2, err := New(Options{Session: s2, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	var defaultMin ui.Element
	tt2 := ui.NewTester(func() {
		defaultMin = c2.View().Style(style.Width(200), style.Height(100))
	}, 500, 400)
	defer tt2.Close()
	if r := defaultMin.LayoutBounds(); math.Abs(float64(r.W-MinViewportWidthDIP)) > 0.01 ||
		math.Abs(float64(r.H-MinViewportHeightDIP)) > 0.01 {
		t.Fatalf("default min-clamped bounds = %+v, want %dx%d", r, MinViewportWidthDIP, MinViewportHeightDIP)
	}

	c3, err := New(Options{Session: newSession(t), Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer c3.Close()
	var explicit ui.Element
	tt3 := ui.NewTester(func() {
		explicit = c3.View().Style(style.Width(200), style.Height(100), style.MinWidth(0), style.MinHeight(0))
	}, 500, 400)
	defer tt3.Close()
	if r := explicit.LayoutBounds(); math.Abs(float64(r.W-200)) > 0.01 || math.Abs(float64(r.H-100)) > 0.01 {
		t.Fatalf("explicit override bounds = %+v, want 200x100", r)
	}
}

func TestThemeUnmountRemountAndClose(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(show, func() { c.View() })
	}, 500, 400)
	defer tt.Close()
	p1 := onlyPresenter(t, c)
	settleLatest(t, tt, p1)

	show.Set(false)
	tt.Frame()
	if mountedCount(c) != 0 {
		t.Fatal("expected unmounted component")
	}
	tokyo := TokyoNightTheme()
	if err := c.SetTheme(tokyo); err != nil {
		t.Fatalf("SetTheme while unmounted failed: %v", err)
	}
	if err := c.SetRenderOptions(viewer.RenderOptions{Scale: 0.75, Background: tokyo.RenderOptions.Background}); err != nil {
		t.Fatalf("SetRenderOptions while unmounted failed: %v", err)
	}

	show.Set(true)
	tt.Frame()
	p2 := onlyPresenter(t, c)
	if p2 == p1 {
		t.Fatal("expected a fresh presenter after remount")
	}
	settleLatest(t, tt, p2)
	if got := p2.renderOptions(); got.Scale != 0.75 || got.Background != tokyo.RenderOptions.Background {
		t.Fatalf("remount render options = %+v", got)
	}
	if c.overlayTheme.Peek() != tokyo.Overlay {
		t.Fatal("remount did not keep themed overlay signal")
	}

	c.SetFullScreen(true)
	c.Close()
	revBefore := s.Snapshot().Revision
	themeBefore, overlayBefore, optsBefore := c.theme, c.overlayTheme.Peek(), p2.renderOptions()
	callsBefore := f.count()
	if err := c.SetTheme(HoukmolTheme()); !errors.Is(err, ErrComponentClosed) {
		t.Fatalf("SetTheme after Close error = %v, want ErrComponentClosed", err)
	}
	if err := c.SetRenderOptions(viewer.RenderOptions{Scale: 1}); !errors.Is(err, ErrComponentClosed) {
		t.Fatalf("SetRenderOptions after Close error = %v, want ErrComponentClosed", err)
	}
	if s.Snapshot().Revision != revBefore || !reflect.DeepEqual(c.theme, themeBefore) ||
		c.overlayTheme.Peek() != overlayBefore || p2.renderOptions() != optsBefore {
		t.Fatal("SetTheme/SetRenderOptions after Close mutated state")
	}
	for range 3 {
		tt.Frame()
	}
	if f.count() != callsBefore || c.FullScreen() {
		t.Fatal("post-Close SetTheme scheduled renders or left fullscreen state active")
	}
}

func TestThemeErrorAtomicity(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	baseTheme := TokyoNightTheme()
	c, err := New(Options{Session: s, Renderer: f, Theme: baseTheme})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	revBefore := s.Snapshot().Revision
	themeBefore := c.theme
	overlayBefore := c.overlayTheme.Peek()
	optsBefore := p.renderOptions()
	callsBefore := f.count()

	badBackgrounds := [][4]float32{
		{-0.01, 0, 0, 1},
		{0, 1.01, 0, 1},
		{0, 0, float32(math.NaN()), 1},
		{0, 0, 0, float32(math.Inf(1))},
	}
	for _, bg := range badBackgrounds {
		bad := HoukmolTheme()
		bad.RenderOptions.Background = bg
		if err := c.SetTheme(bad); !errors.Is(err, ErrInvalidRenderOptions) {
			t.Fatalf("SetTheme with bad Background %v error = %v", bg, err)
		}
		if err := c.SetRenderOptions(viewer.RenderOptions{Scale: 1, Background: bg}); !errors.Is(err, ErrInvalidRenderOptions) {
			t.Fatalf("SetRenderOptions with bad Background %v error = %v", bg, err)
		}
	}
	for range 3 {
		tt.Frame()
	}
	if s.Snapshot().Revision != revBefore || !reflect.DeepEqual(c.theme, themeBefore) ||
		c.overlayTheme.Peek() != overlayBefore ||
		p.renderOptions() != optsBefore || f.count() != callsBefore {
		t.Fatal("invalid theme/render options left partial state changes")
	}

	// New must validate RenderOptions before applying the Theme palette.
	revBeforeNew := s.Snapshot().Revision
	badOpts := Theme{ScenePalette: viewer.HoukmolScenePalette(), RenderOptions: viewer.RenderOptions{Background: [4]float32{0, 0, 2, 1}}}
	if _, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true), Theme: badOpts}); !errors.Is(err, ErrInvalidRenderOptions) {
		t.Fatalf("New with invalid Theme RenderOptions error = %v", err)
	}
	if s.Snapshot().Revision != revBeforeNew {
		t.Fatal("failed New changed session revision")
	}
}

// Invalid ScenePalette values rejected by viewer.Session.SetScenePalette leave
// Component theme, render options, overlays, and session palette unchanged.
func TestSetThemePaletteErrorAtomicity(t *testing.T) {
	s, _ := newEmbedFixtureSession(t, 4)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f, Theme: DefaultTheme()})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 480, 320)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	revBefore := s.Snapshot().Revision
	paletteBefore := s.ScenePalette()
	themeBefore := c.theme
	overlayBefore := c.overlayTheme.Peek()
	optsBefore := p.renderOptions()

	bad := TokyoNightTheme()
	bad.ScenePalette.Cursor = viewer.Color{2, 0, 0, 1}
	if err := c.SetTheme(bad); err == nil {
		t.Fatal("expected SetScenePalette validation error, got nil")
	}

	bad = TokyoNightTheme()
	bad.ScenePalette.ElementColors = viewer.ElementColorScheme(255)
	bad.Overlay.Foreground = style.RGB(1, 2, 3)
	if err := c.SetTheme(bad); err == nil {
		t.Fatal("expected SetScenePalette scheme validation error, got nil")
	}

	if s.Snapshot().Revision != revBefore || s.ScenePalette() != paletteBefore ||
		!reflect.DeepEqual(c.theme, themeBefore) || c.overlayTheme.Peek() != overlayBefore ||
		p.renderOptions() != optsBefore {
		t.Fatal("failed SetTheme mutated partial state")
	}
}
