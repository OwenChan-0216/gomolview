package scene

import "github.com/OwenChan-0216/gomolview/chem"

type elementStyle struct {
	color    Color
	covalent float32
	vdw      float32
}

// Color values follow the classic CPK (Corey-Pauling-Koltun) scheme as
// tabulated by Jmol (https://jmol.sourceforge.net/jscolors/), stored here as
// 0xRRGGBB and converted to straight non-premultiplied RGBA with alpha 1.
//
// Covalent radii (Angstroms) are from Cordero et al., "Covalent radii
// revisited", Dalton Trans. 2008, 2832-2838, doi:10.1039/B801115J.
//
// van der Waals radii (Angstroms) are from Bondi, "van der Waals Volumes and
// Radii", J. Phys. Chem. 1964, 68, 441-451, doi:10.1021/j100785a001. A zero vdw
// entry means Bondi did not tabulate that element and selects
// defaultVDWRadius.
var elementTable = map[chem.Element]elementStyle{
	1:  {color: hexColor(0xFFFFFF), covalent: 0.31, vdw: 1.20}, // H
	2:  {color: hexColor(0xD9FFFF), covalent: 0.28, vdw: 1.40}, // He
	3:  {color: hexColor(0xCC80FF), covalent: 1.28},            // Li
	4:  {color: hexColor(0xC2FF00), covalent: 0.96},            // Be
	5:  {color: hexColor(0xFFB5B5), covalent: 0.84},            // B
	6:  {color: hexColor(0x909090), covalent: 0.76, vdw: 1.70}, // C
	7:  {color: hexColor(0x3050F8), covalent: 0.71, vdw: 1.55}, // N
	8:  {color: hexColor(0xFF0D0D), covalent: 0.66, vdw: 1.52}, // O
	9:  {color: hexColor(0x90E050), covalent: 0.57, vdw: 1.47}, // F
	10: {color: hexColor(0xB3E3F5), covalent: 0.58, vdw: 1.54}, // Ne
	11: {color: hexColor(0xAB5CF2), covalent: 1.66},            // Na
	12: {color: hexColor(0x8AFF00), covalent: 1.41},            // Mg
	13: {color: hexColor(0xBFA6A6), covalent: 1.21},            // Al
	14: {color: hexColor(0xF0C8A0), covalent: 1.11},            // Si
	15: {color: hexColor(0xFF8000), covalent: 1.07, vdw: 1.80}, // P
	16: {color: hexColor(0xFFFF30), covalent: 1.05, vdw: 1.80}, // S
	17: {color: hexColor(0x1FF01F), covalent: 1.02, vdw: 1.75}, // Cl
	18: {color: hexColor(0x80D1E3), covalent: 1.06, vdw: 1.88}, // Ar
	19: {color: hexColor(0x8F40D4), covalent: 2.03},            // K
	20: {color: hexColor(0x3DFF00), covalent: 1.76},            // Ca
	21: {color: hexColor(0xE6E6E6), covalent: 1.70},            // Sc
	22: {color: hexColor(0xBFC2C7), covalent: 1.60},            // Ti
	23: {color: hexColor(0xA6A6AB), covalent: 1.53},            // V
	24: {color: hexColor(0x8A99C7), covalent: 1.39},            // Cr
	25: {color: hexColor(0x9C7AC8), covalent: 1.39},            // Mn
	26: {color: hexColor(0xE06633), covalent: 1.32},            // Fe
	27: {color: hexColor(0xF090A0), covalent: 1.26},            // Co
	28: {color: hexColor(0x50D050), covalent: 1.24},            // Ni
	29: {color: hexColor(0xC88033), covalent: 1.32},            // Cu
	30: {color: hexColor(0x7D80B0), covalent: 1.22},            // Zn
	31: {color: hexColor(0xC28F8F), covalent: 1.22},            // Ga
	32: {color: hexColor(0x668F8F), covalent: 1.20},            // Ge
	33: {color: hexColor(0xBD80E3), covalent: 1.19},            // As
	34: {color: hexColor(0xFFA100), covalent: 1.20},            // Se
	35: {color: hexColor(0xA62929), covalent: 1.20, vdw: 1.85}, // Br
	36: {color: hexColor(0x5CB8D1), covalent: 1.16, vdw: 2.02}, // Kr
	37: {color: hexColor(0x702EB0), covalent: 2.20},            // Rb
	38: {color: hexColor(0x00FF00), covalent: 1.95},            // Sr
	39: {color: hexColor(0x94FFFF), covalent: 1.90},            // Y
	40: {color: hexColor(0x94E0E0), covalent: 1.75},            // Zr
	41: {color: hexColor(0x73C2C9), covalent: 1.64},            // Nb
	42: {color: hexColor(0x54B5B5), covalent: 1.54},            // Mo
	46: {color: hexColor(0x006985), covalent: 1.39},            // Pd
	47: {color: hexColor(0xC0C0C0), covalent: 1.45},            // Ag
	48: {color: hexColor(0xFFD98F), covalent: 1.44},            // Cd
	50: {color: hexColor(0x668080), covalent: 1.39},            // Sn
	52: {color: hexColor(0xD47A00), covalent: 1.38},            // Te
	53: {color: hexColor(0x940094), covalent: 1.39, vdw: 1.98}, // I
	54: {color: hexColor(0x429EB0), covalent: 1.40, vdw: 2.16}, // Xe
	78: {color: hexColor(0xD0D0E0), covalent: 1.36},            // Pt
	79: {color: hexColor(0xFFD123), covalent: 1.36},            // Au
	80: {color: hexColor(0xB8B8D0), covalent: 1.32},            // Hg
	82: {color: hexColor(0x575961), covalent: 1.46},            // Pb
}

const (
	// Cordero covalent and Bondi van der Waals fallbacks for ElementUnknown or
	// unlisted atomic numbers.
	defaultCovalentRadius float32 = 0.77
	defaultVDWRadius      float32 = 1.70

	// Jmol pink fallback for unknown or unlisted elements.
	defaultElementColor = 0xFF1493
)

func hexColor(hex uint32) Color {
	const scale = 1.0 / 255.0
	return Color{
		float32((hex>>16)&0xFF) * scale,
		float32((hex>>8)&0xFF) * scale,
		float32(hex&0xFF) * scale,
		1,
	}
}

func styleForElement(el chem.Element) (color Color, covalent, vdw float32) {
	es, ok := elementTable[el]
	if !ok {
		return hexColor(defaultElementColor), defaultCovalentRadius, defaultVDWRadius
	}
	if es.vdw == 0 {
		es.vdw = defaultVDWRadius
	}
	return es.color, es.covalent, es.vdw
}
