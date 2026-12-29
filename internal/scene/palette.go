package scene

import "github.com/OwenChan-0216/gomolview/chem"

// ElementColorScheme selects the element color table used by Compile.
type ElementColorScheme uint8

const (
	// ElementColorJmol selects the existing Jmol CPK table and its pink fallback.
	ElementColorJmol ElementColorScheme = iota
	// ElementColorRasMol selects classic RasMol CPK colors.
	ElementColorRasMol
	// ElementColorPyMOL selects PyMOL atomic named colors.
	ElementColorPyMOL
	// ElementColorCYLview selects CYLview's element colors.
	ElementColorCYLview
)

// RadiusScheme selects the base radius table used for atom spheres.
type RadiusScheme uint8

const (
	// RadiusBondi selects Bondi van der Waals radii with the 1.70 Angstrom fallback.
	RadiusBondi RadiusScheme = iota
	// RadiusAlvarez selects Alvarez 2013 van der Waals radii.
	RadiusAlvarez
	// RadiusCordero selects Cordero single-bond covalent radii (not van der Waals).
	RadiusCordero
)

// BondColorScheme selects bond endpoint colors.
type BondColorScheme uint8

const (
	// BondColorElements gives each bond half the element color of its endpoint.
	BondColorElements BondColorScheme = iota
	// BondColorBlack draws bonds in solid black.
	BondColorBlack
	// BondColorWhite draws bonds in solid white.
	BondColorWhite
)

// Palette contains normalized scene overlay and element appearance settings.
type Palette struct {
	Cursor        Color
	Vibration     Color
	CellLine      Color
	ElementColors ElementColorScheme
	Radii         RadiusScheme
	BondColors    BondColorScheme
}

var (
	defaultScenePalette = Palette{
		Cursor:     Color{0, 0.88, 1, 1},
		Vibration:  Color{0.95, 0.05, 0.75, 1},
		CellLine:   Color{0.5, 0.5, 0.5, 1},
		BondColors: BondColorElements,
	}
	// defaultAlvarezVDWRadius is the documented fallback for elements absent from
	// Alvarez Table 1 (61 Pm, 84-88 Po/Rn/Fr/Ra within Z = 1..96, and Z > 96). It is
	// chosen above the Cordero covalent radii of those elements (largest 2.60 for Fr).
	defaultAlvarezVDWRadius float32 = 2.80

	cylviewDefaultElementColor = Color{1, 1, 0.5, 1}
	pyMOLDefaultElementColor   = hexColor(0xFFFFFF)
	solidBlackBondColor        = Color{0, 0, 0, 1}
	solidWhiteBondColor        = Color{1, 1, 1, 1}
)

func rgbFloatColor(r, g, b float32) Color {
	return Color{r, g, b, 1}
}

func normalizePalette(in Palette) (Palette, error) {
	out := in
	if out.Cursor == (Color{}) {
		out.Cursor = defaultScenePalette.Cursor
	}
	if out.Vibration == (Color{}) {
		out.Vibration = defaultScenePalette.Vibration
	}
	if out.CellLine == (Color{}) {
		out.CellLine = defaultScenePalette.CellLine
	}
	for _, c := range []Color{out.Cursor, out.Vibration, out.CellLine} {
		for _, v := range c {
			if !finiteUnit(v) {
				return Palette{}, ErrInvalidParams
			}
		}
	}
	if out.ElementColors > ElementColorCYLview {
		return Palette{}, ErrInvalidParams
	}
	if out.Radii > RadiusCordero {
		return Palette{}, ErrInvalidParams
	}
	if out.BondColors > BondColorWhite {
		return Palette{}, ErrInvalidParams
	}
	return out, nil
}

func finiteUnit(v float32) bool {
	return finiteNonNegative(v) && v <= 1
}

func elementColorFor(scheme ElementColorScheme, el chem.Element) Color {
	switch scheme {
	case ElementColorRasMol:
		if c, ok := rasMolColorTable[el]; ok {
			return c
		}
		return hexColor(defaultElementColor)
	case ElementColorPyMOL:
		if c, ok := pyMOLColorTable[el]; ok {
			return c
		}
		return pyMOLDefaultElementColor
	case ElementColorCYLview:
		if c, ok := cylviewColorTable[el]; ok {
			return c
		}
		return cylviewDefaultElementColor
	default:
		c, _, _ := styleForElement(el)
		return c
	}
}

// radiusBaseFor returns the radius before AtomRadiusScale for non-wireframe modes.
// Cordero radii are covalent radii, so they are used directly rather than being
// scaled by the van der Waals ball-and-stick fraction.
func radiusBaseFor(scheme RadiusScheme, el chem.Element, sphereVDWScale float32, spaceFilling bool) float32 {
	if scheme == RadiusCordero {
		if r := el.CovalentRadius(); r > 0 {
			return float32(r)
		}
		return defaultCovalentRadius
	}
	var r float32
	switch scheme {
	case RadiusAlvarez:
		if int(el) > 0 && int(el) < len(alvarezVDWTable) {
			r = alvarezVDWTable[el]
		}
		if r <= 0 {
			r = defaultAlvarezVDWRadius
		}
	default:
		_, _, bondi := styleForElement(el)
		r = bondi
	}
	if spaceFilling {
		return r
	}
	return r * sphereVDWScale
}

func bondColorsFor(scheme BondColorScheme, colorA, colorB Color) (Color, Color) {
	switch scheme {
	case BondColorBlack:
		return solidBlackBondColor, solidBlackBondColor
	case BondColorWhite:
		return solidWhiteBondColor, solidWhiteBondColor
	default:
		return colorA, colorB
	}
}
