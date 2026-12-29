package mygoview

import (
	"errors"
	"fmt"
	"math"

	"github.com/egoist/mygo/style"

	"github.com/OwenChan-0216/gomolview/viewer"
)

var (
	// ErrInvalidRenderOptions reports RenderOptions whose Background components
	// are outside [0, 1] or non-finite.
	ErrInvalidRenderOptions = errors.New("mygoview: invalid render options")

	// ErrComponentClosed reports an operation on a Component after Close.
	ErrComponentClosed = errors.New("mygoview: component is closed")
)

// OverlayTheme holds the colors of the Component viewport overlays: the icon
// buttons in the corners and the measurement and roaming HUD panels. Zero or
// unset Color fields take DefaultOverlayTheme values during normalization;
// style.Transparent is a set value and is preserved.
type OverlayTheme struct {
	// Background fills overlay buttons and HUD panels.
	Background style.Color
	// HoverBackground fills an overlay button while the pointer is over it.
	HoverBackground style.Color
	// Border draws overlay button borders.
	Border style.Color
	// Foreground colors button icons and HUD text.
	Foreground style.Color
}

// Theme aggregates the scene palette, per-frame render options, and viewport
// overlay colors of a molecular viewport. A Theme's background is the canvas
// background in RenderOptions.Background; Overlay.Background is the
// translucent panel color of overlay controls.
//
// A Theme describes Component state only. Charts or other graphics drawn by a
// host or Agent outside Component keep their own colors when the Theme changes:
// after SetTheme the host or Agent is responsible for updating and repainting
// them, and Component.Invalidate does not redraw them.
type Theme struct {
	// ScenePalette is applied atomically to the viewer Session through
	// Session.SetScenePalette. Its zero value selects DefaultScenePalette.
	ScenePalette viewer.ScenePalette
	// RenderOptions controls canvas rendering and picking. Scale outside (0, 1]
	// (or non-finite) defaults to 1; a zero RenderOptions struct selects the
	// DefaultTheme RenderOptions.
	RenderOptions viewer.RenderOptions
	// Overlay styles viewport buttons and HUD panels. Unset colors take
	// DefaultOverlayTheme values.
	Overlay OverlayTheme
}

// DefaultTheme returns the default viewport theme: the default scene palette,
// Scale 1 with an opaque black canvas background, and the dark translucent
// black overlays used by default viewport buttons and HUDs.
func DefaultTheme() Theme {
	return Theme{
		ScenePalette: viewer.DefaultScenePalette(),
		RenderOptions: viewer.RenderOptions{
			Scale:      1,
			Background: [4]float32{0, 0, 0, 1},
		},
		Overlay: DefaultOverlayTheme(),
	}
}

// TokyoNightTheme returns a Tokyo Night dark theme. The canvas background is
// #1A1B26, overlay foreground is #C0CAF5, and scene atom, bond, accent, and
// selection colors come from viewer.TokyoNightScenePalette.
func TokyoNightTheme() Theme {
	return Theme{
		ScenePalette: viewer.TokyoNightScenePalette(),
		RenderOptions: viewer.RenderOptions{
			Scale:      1,
			Background: rgbaUnit(0x1A, 0x1B, 0x26),
		},
		Overlay: OverlayTheme{
			Background:      style.RGBA(0x1A, 0x1B, 0x26, 0.78),
			HoverBackground: style.RGBA(0x24, 0x28, 0x3B, 0.92),
			Border:          style.RGBA(0x3B, 0x42, 0x61, 0.85),
			Foreground:      style.Hex("#C0CAF5"),
		},
	}
}

// HoukmolTheme returns a light theme with an opaque white canvas background and
// dark text over light translucent overlays. Scene colors come from
// viewer.HoukmolScenePalette, while the overlay colors are separate from that
// core palette and from the MyGo window theme. HoukmolTheme does not change the
// Session's geometry viewer.Style; callers wanting Houkmol sphere/bond geometry
// apply viewer.HoukmolStyle() with Session.SetStyle separately.
func HoukmolTheme() Theme {
	return Theme{
		ScenePalette: viewer.HoukmolScenePalette(),
		RenderOptions: viewer.RenderOptions{
			Scale:      1,
			Background: [4]float32{1, 1, 1, 1},
		},
		Overlay: OverlayTheme{
			Background:      style.RGBA(255, 255, 255, 0.88),
			HoverBackground: style.RGBA(235, 238, 245, 0.96),
			Border:          style.RGBA(24, 28, 38, 0.2),
			Foreground:      style.Hex("#1F2430"),
		},
	}
}

// DefaultOverlayTheme returns the overlay colors used by default Component
// viewport buttons and HUD panels.
func DefaultOverlayTheme() OverlayTheme {
	return OverlayTheme{
		Background:      style.RGBA(0, 0, 0, 0.62),
		HoverBackground: style.RGBA(0, 0, 0, 0.82),
		Border:          style.RGBA(255, 255, 255, 0.24),
		Foreground:      style.RGB(235, 238, 245),
	}
}

func rgbaUnit(r, g, b uint8) [4]float32 {
	const scale = 1 / float32(255)
	return [4]float32{float32(r) * scale, float32(g) * scale, float32(b) * scale, 1}
}

func normalizeRenderOptions(o viewer.RenderOptions) viewer.RenderOptions {
	if o.Scale <= 0 || o.Scale > 1 || math.IsNaN(float64(o.Scale)) || math.IsInf(float64(o.Scale), 0) {
		o.Scale = 1
	}
	return o
}

func validateRenderOptions(o viewer.RenderOptions) error {
	for i, v := range o.Background {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 || v > 1 {
			return fmt.Errorf("%w: Background[%d]=%v outside [0, 1]", ErrInvalidRenderOptions, i, v)
		}
	}
	return nil
}

func normalizeOverlayTheme(o OverlayTheme) OverlayTheme {
	d := DefaultOverlayTheme()
	if !o.Background.IsSet() {
		o.Background = d.Background
	}
	if !o.HoverBackground.IsSet() {
		o.HoverBackground = d.HoverBackground
	}
	if !o.Border.IsSet() {
		o.Border = d.Border
	}
	if !o.Foreground.IsSet() {
		o.Foreground = d.Foreground
	}
	return o
}

func normalizeTheme(t Theme) Theme {
	if t.ScenePalette == (viewer.ScenePalette{}) {
		t.ScenePalette = viewer.DefaultScenePalette()
	}
	if t.RenderOptions == (viewer.RenderOptions{}) {
		t.RenderOptions = DefaultTheme().RenderOptions
	} else {
		t.RenderOptions = normalizeRenderOptions(t.RenderOptions)
	}
	t.Overlay = normalizeOverlayTheme(t.Overlay)
	return t
}

// SetRenderOptions replaces the canvas render options of the Component without
// changing the scene palette or overlay colors. Scale outside (0, 1] (or
// non-finite) defaults to 1. Invalid Background components (NaN, Inf, or outside
// [0, 1]) return ErrInvalidRenderOptions and leave all state unchanged.
//
// Each mount stores an immutable RenderOptions snapshot through an atomic
// pointer shared by its render scheduler and picker goroutines, then schedules
// a full-quality frame. Session scene compilation and Session.Revision are not
// affected by background or Scale changes. Calling SetRenderOptions on a closed
// Component returns ErrComponentClosed. Call on the main thread.
func (c *Component) SetRenderOptions(opts viewer.RenderOptions) error {
	next := normalizeRenderOptions(opts)
	if err := validateRenderOptions(next); err != nil {
		return err
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrComponentClosed
	}
	c.opts.RenderOptions = next
	c.opts.Theme.RenderOptions = next
	c.theme.RenderOptions = next
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	c.mu.Unlock()

	for _, p := range mounts {
		p.setRenderOptions(next)
	}
	for _, p := range mounts {
		p.requestFrame()
	}
	return nil
}

// SetTheme atomically applies a Theme to the Component on the main thread.
// Zero fields are normalized to DefaultTheme / DefaultOverlayTheme values. It
// validates RenderOptions first and applies ScenePalette through
// Session.SetScenePalette before publishing RenderOptions and the reactive
// OverlayTheme signal, so a validation or scene-compilation error leaves the
// Component's theme, render options, overlays, and session palette unchanged.
// An unchanged ScenePalette is not sent to the Session again, so changing only
// the background or overlay never rebuilds the scene or increments the Session
// revision. Unmounted mounts adopt the new settings when next mounted, and
// mounted overlays repaint from the OverlayTheme signal. After Close, SetTheme
// returns ErrComponentClosed without side effects.
//
// SetTheme restyles only this Component's scene, render background, and viewport
// overlays. Agent- or host-owned charts drawn outside Component keep their own
// colors: updating and redrawing those charts after SetTheme is the host's
// responsibility, and Component.Invalidate does not refresh them.
func (c *Component) SetTheme(t Theme) error {
	next := normalizeTheme(t)
	if err := validateRenderOptions(next.RenderOptions); err != nil {
		return err
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrComponentClosed
	}
	paletteChanged := !c.paletteApplied || c.theme.ScenePalette != next.ScenePalette
	session := c.opts.Session
	c.mu.Unlock()

	if paletteChanged {
		if err := session.SetScenePalette(next.ScenePalette); err != nil {
			return fmt.Errorf("mygoview: set scene palette: %w", err)
		}
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrComponentClosed
	}
	c.theme = next
	c.paletteApplied = true
	c.opts.Theme = next
	c.opts.RenderOptions = next.RenderOptions
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	c.mu.Unlock()

	for _, p := range mounts {
		p.setRenderOptions(next.RenderOptions)
	}
	c.overlayTheme.Set(next.Overlay)
	for _, p := range mounts {
		p.requestFrame()
	}
	return nil
}

func overlayButtonBaseStyle() style.Attr {
	return style.Of(
		style.Width(viewportButtonSizeDIP),
		style.Height(viewportButtonSizeDIP),
		style.Shrink(0),
		style.Padding(4),
		style.Radius(6),
	)
}

func overlayButtonColorStyle(o OverlayTheme) style.Attr {
	return style.Of(
		style.Background(o.Background),
		style.BorderColor(o.Border),
		style.TextColor(o.Foreground),
		style.Hover(style.Background(o.HoverBackground)),
	)
}
