package viewer

import (
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// ElementColorScheme selects the element color table used when compiling a scene.
type ElementColorScheme uint8

const (
	// ElementColorJmol selects the existing Jmol CPK table (unlisted elements use
	// the existing Jmol pink 0xFF1493 fallback).
	ElementColorJmol ElementColorScheme = iota
	// ElementColorRasMol selects classic RasMol CPK colors from the Jmol official
	// reference table (unlisted elements fall back to RasMol pink 0xFF1493).
	ElementColorRasMol
	// ElementColorPyMOL selects PyMOL atomic named colors from Color.cpp and
	// AtomInfo.cpp (unlisted elements fall back to white, PyMOL's default color).
	ElementColorPyMOL
	// ElementColorCYLview selects CYLview's official element colors (unlisted
	// elements fall back to CYLview's dummy element color (1, 1, 0.5)).
	ElementColorCYLview
)

// RadiusScheme selects the base radius table used for atom spheres.
type RadiusScheme uint8

const (
	// RadiusBondi selects Bondi 1964 van der Waals radii with the existing 1.70 Å
	// fallback for unlisted elements.
	RadiusBondi RadiusScheme = iota
	// RadiusAlvarez selects Alvarez 2013 van der Waals radii (Table 1 rvdW, covering
	// 90 of Z=1..96). Elements Alvarez did not tabulate (61 Pm, 84 Po, 85 At, 86 Rn,
	// 87 Fr, 88 Ra), Z>96, and unknown elements fall back to 2.80 Å.
	RadiusAlvarez
	// RadiusCordero selects Cordero 2008 single-bond covalent radii (Z=1..96,
	// fallback 0.77 Å). These are covalent radii, not van der Waals radii, so they
	// are used directly as sphere base radii without a vdW fraction.
	RadiusCordero
)

// BondColorScheme selects bond endpoint coloring. In Style, BondColorDefault
// inherits the Session palette; in ScenePalette zero values it selects elements.
type BondColorScheme uint8

const (
	// BondColorDefault inherits the ScenePalette bond coloring when used in Style,
	// and falls back to element two-color bonds in ScenePalette.
	BondColorDefault BondColorScheme = iota
	// BondColorElements colors each bond half by its endpoint element (two-color).
	BondColorElements
	// BondColorBlack colors bonds solid black.
	BondColorBlack
	// BondColorWhite colors bonds solid white.
	BondColorWhite
)

// ScenePalette is a comparable value describing element colors, base radii, bond
// coloring, and scene overlay colors. Zero fields select the existing appearance.
// Background and Selection are optional suggested RenderOptions colors for callers
// (for example TokyoNightScenePalette); Session never applies them implicitly and
// changing RenderOptions never recompiles the scene.
type ScenePalette struct {
	Cursor        Color
	Vibration     Color
	CellLine      Color
	ElementColors ElementColorScheme
	Radii         RadiusScheme
	BondColors    BondColorScheme
	Background    Color
	Selection     Color
}

// DefaultScenePalette returns a palette matching the existing default Jmol colors,
// Bondi radii with 1.70 Å fallback, element two-color bonds, and default overlays.
func DefaultScenePalette() ScenePalette {
	return ScenePalette{
		Cursor:        Color{0, 0.88, 1, 1},
		Vibration:     Color{0.95, 0.05, 0.75, 1},
		CellLine:      Color{0.5, 0.5, 0.5, 1},
		ElementColors: ElementColorJmol,
		Radii:         RadiusBondi,
		BondColors:    BondColorElements,
	}
}

// TokyoNightScenePalette returns a scene palette using Tokyo Night semantic colors:
// background #1A1B26 and selection #E0AF68 (as RenderOptions suggestions), cursor
// #7DCFFF, vibration #BB9AF7, and cell lines #414868. Element colors and radii stay
// at the existing Jmol/Bondi defaults.
func TokyoNightScenePalette() ScenePalette {
	p := DefaultScenePalette()
	p.Cursor = hexColorViewer(0x7DCFFF)
	p.Vibration = hexColorViewer(0xBB9AF7)
	p.CellLine = hexColorViewer(0x414868)
	p.Background = hexColorViewer(0x1A1B26)
	p.Selection = hexColorViewer(0xE0AF68)
	return p
}

// HoukmolScenePalette returns a Houkmol-inspired, approximate CYLview palette:
// CYLview element colors and black bonds on a suggested white background. It is
// inspired by the CYLview Houkmol preset and does not reproduce quadrant markings,
// fog, flat black bond materials, or custom atom materials. Background and
// Selection are caller suggestions only.
func HoukmolScenePalette() ScenePalette {
	return ScenePalette{
		Cursor:        hexColorViewer(0x0072B2),
		Vibration:     hexColorViewer(0x333333),
		CellLine:      hexColorViewer(0xB0B0B0),
		ElementColors: ElementColorCYLview,
		Radii:         RadiusBondi,
		BondColors:    BondColorBlack,
		Background:    hexColorViewer(0xFFFFFF),
		Selection:     hexColorViewer(0xE69F00),
	}
}

// PyMOLBallAndStickStyle returns the official PyMOL preset.ball_and_stick geometry
// (modules/pymol/preset.py): 0.25 of van der Waals sphere scale, 0.14 Å white sticks.
// It is palette-independent and overrides bond color to white.
func PyMOLBallAndStickStyle() Style {
	return Style{
		Representation:       RepresentationBallAndStick,
		AtomRadiusScale:      1,
		BallAndStickVDWScale: 0.25,
		BondRadius:           0.14,
		BondColors:           BondColorWhite,
	}
}

// VESTABallAndStickStyle returns the VESTA-style ball-and-stick geometry: spheres
// at 0.40 of the selected base radius (https://jp-minerals.org/vesta/en/doc/VESTAch5.html),
// default 0.12 Å element-colored two-tone bonds.
func VESTABallAndStickStyle() Style {
	return Style{
		Representation:       RepresentationBallAndStick,
		AtomRadiusScale:      1,
		BallAndStickVDWScale: 0.40,
		BondRadius:           0.12,
		BondColors:           BondColorElements,
	}
}

// HoukmolStyle returns a Houkmol-inspired ball-and-stick approximation with small
// spheres (0.20 base radius) and thin 0.08 Å black bonds. CYLview's official Houkmol
// multipliers (atom_scale 0.75, bond_scale 0.18) are internal render units without a
// simple Å conversion; these ratios are chosen for visual resemblance. Quadrant
// markings, fog, and special materials are not implemented.
func HoukmolStyle() Style {
	return Style{
		Representation:       RepresentationBallAndStick,
		AtomRadiusScale:      1,
		BallAndStickVDWScale: 0.20,
		BondRadius:           0.08,
		BondColors:           BondColorBlack,
	}
}

// ScenePalette returns the currently configured scene palette.
func (s *Session) ScenePalette() ScenePalette {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.palette
}

// SetScenePalette atomically replaces the scene palette, recompiling the scene
// while preserving camera, style, selection, structure, scene parameters, model
// epoch, vibration displacements, and cursor. Zero fields fall back to defaults.
// Invalid palettes or compilation failures leave all session state unchanged.
func (s *Session) SetScenePalette(p ScenePalette) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.applyScenePaletteLocked(p)
}

// SetScenePaletteIfRevision replaces the scene palette only when the current
// revision equals expected. A stale revision returns an error matching
// ErrStaleRevision; on error all state remains unchanged.
func (s *Session) SetScenePaletteIfRevision(expected uint64, p ScenePalette) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revision != expected {
		return &StaleRevisionError{Expected: expected, Current: s.revision}
	}
	return s.applyScenePaletteLocked(p)
}

func (s *Session) applyScenePaletteLocked(p ScenePalette) error {
	if s.palette == p && s.scene != nil && s.sceneErr == nil {
		return nil
	}
	compiled, err := compileScene(s.structure, s.style, s.selection, s.sceneParams, s.displacements, s.cursor, p, s.revision+1)
	if err != nil {
		return err
	}
	s.palette = p
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

func toScenePalette(p ScenePalette, styleBondColors BondColorScheme) (scene.Palette, error) {
	if p.ElementColors > ElementColorCYLview {
		return scene.Palette{}, fmt.Errorf("%w: unsupported element color scheme %d", scene.ErrInvalidParams, p.ElementColors)
	}
	if p.Radii > RadiusCordero {
		return scene.Palette{}, fmt.Errorf("%w: unsupported radius scheme %d", scene.ErrInvalidParams, p.Radii)
	}
	if p.BondColors > BondColorWhite || styleBondColors > BondColorWhite {
		return scene.Palette{}, fmt.Errorf("%w: unsupported bond color scheme %d", scene.ErrInvalidParams, p.BondColors)
	}
	for _, c := range []Color{p.Cursor, p.Vibration, p.CellLine, p.Background, p.Selection} {
		if c == (Color{}) {
			continue
		}
		for _, v := range c {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 || v > 1 {
				return scene.Palette{}, fmt.Errorf("%w: palette color component %v outside [0, 1]", scene.ErrInvalidParams, v)
			}
		}
	}
	bondColors := p.BondColors
	if styleBondColors != BondColorDefault {
		bondColors = styleBondColors
	}
	if bondColors == BondColorDefault {
		bondColors = BondColorElements
	}
	var sceneBondColors scene.BondColorScheme
	switch bondColors {
	case BondColorBlack:
		sceneBondColors = scene.BondColorBlack
	case BondColorWhite:
		sceneBondColors = scene.BondColorWhite
	default:
		sceneBondColors = scene.BondColorElements
	}
	return scene.Palette{
		Cursor:        scene.Color(p.Cursor),
		Vibration:     scene.Color(p.Vibration),
		CellLine:      scene.Color(p.CellLine),
		ElementColors: scene.ElementColorScheme(p.ElementColors),
		Radii:         scene.RadiusScheme(p.Radii),
		BondColors:    sceneBondColors,
	}, nil
}

func hexColorViewer(hex uint32) Color {
	const scale = 1.0 / 255.0
	return Color{
		float32((hex>>16)&0xFF) * scale,
		float32((hex>>8)&0xFF) * scale,
		float32(hex&0xFF) * scale,
		1,
	}
}
