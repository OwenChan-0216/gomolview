package scene

import "github.com/OwenChan-0216/gomolview/chem"

// RasMol classic CPK element colors from the official Jmol color reference
// (https://jmol.sourceforge.net/jscolors/ and jmol_constants.js, Rasmol column).
var rasMolColorTable = map[chem.Element]Color{
	1:   hexColor(0xFFFFFF), // H
	2:   hexColor(0xFFC0CB), // He
	3:   hexColor(0xB22222), // Li
	4:   hexColor(0xFF1493), // Be
	5:   hexColor(0x00FF00), // B
	6:   hexColor(0xC8C8C8), // C
	7:   hexColor(0x8F8FFF), // N
	8:   hexColor(0xF00000), // O
	9:   hexColor(0xDAA520), // F
	10:  hexColor(0xFF1493), // Ne
	11:  hexColor(0x0000FF), // Na
	12:  hexColor(0x228B22), // Mg
	13:  hexColor(0x808090), // Al
	14:  hexColor(0xDAA520), // Si
	15:  hexColor(0xFFA500), // P
	16:  hexColor(0xFFC832), // S
	17:  hexColor(0x00FF00), // Cl
	18:  hexColor(0xFF1493), // Ar
	19:  hexColor(0xFF1493), // K
	20:  hexColor(0x808090), // Ca
	21:  hexColor(0xFF1493), // Sc
	22:  hexColor(0x808090), // Ti
	23:  hexColor(0xFF1493), // V
	24:  hexColor(0x808090), // Cr
	25:  hexColor(0x808090), // Mn
	26:  hexColor(0xFFA500), // Fe
	27:  hexColor(0xFF1493), // Co
	28:  hexColor(0xA52A2A), // Ni
	29:  hexColor(0xA52A2A), // Cu
	30:  hexColor(0xA52A2A), // Zn
	31:  hexColor(0xFF1493), // Ga
	32:  hexColor(0xFF1493), // Ge
	33:  hexColor(0xFF1493), // As
	34:  hexColor(0xFF1493), // Se
	35:  hexColor(0xA52A2A), // Br
	36:  hexColor(0xFF1493), // Kr
	37:  hexColor(0xFF1493), // Rb
	38:  hexColor(0xFF1493), // Sr
	39:  hexColor(0xFF1493), // Y
	40:  hexColor(0xFF1493), // Zr
	41:  hexColor(0xFF1493), // Nb
	42:  hexColor(0xFF1493), // Mo
	43:  hexColor(0xFF1493), // Tc
	44:  hexColor(0xFF1493), // Ru
	45:  hexColor(0xFF1493), // Rh
	46:  hexColor(0xFF1493), // Pd
	47:  hexColor(0x808090), // Ag
	48:  hexColor(0xFF1493), // Cd
	49:  hexColor(0xFF1493), // In
	50:  hexColor(0xFF1493), // Sn
	51:  hexColor(0xFF1493), // Sb
	52:  hexColor(0xFF1493), // Te
	53:  hexColor(0xA020F0), // I
	54:  hexColor(0xFF1493), // Xe
	55:  hexColor(0xFF1493), // Cs
	56:  hexColor(0xFFA500), // Ba
	57:  hexColor(0xFF1493), // La
	58:  hexColor(0xFF1493), // Ce
	59:  hexColor(0xFF1493), // Pr
	60:  hexColor(0xFF1493), // Nd
	61:  hexColor(0xFF1493), // Pm
	62:  hexColor(0xFF1493), // Sm
	63:  hexColor(0xFF1493), // Eu
	64:  hexColor(0xFF1493), // Gd
	65:  hexColor(0xFF1493), // Tb
	66:  hexColor(0xFF1493), // Dy
	67:  hexColor(0xFF1493), // Ho
	68:  hexColor(0xFF1493), // Er
	69:  hexColor(0xFF1493), // Tm
	70:  hexColor(0xFF1493), // Yb
	71:  hexColor(0xFF1493), // Lu
	72:  hexColor(0xFF1493), // Hf
	73:  hexColor(0xFF1493), // Ta
	74:  hexColor(0xFF1493), // W
	75:  hexColor(0xFF1493), // Re
	76:  hexColor(0xFF1493), // Os
	77:  hexColor(0xFF1493), // Ir
	78:  hexColor(0xFF1493), // Pt
	79:  hexColor(0xDAA520), // Au
	80:  hexColor(0xFF1493), // Hg
	81:  hexColor(0xFF1493), // Tl
	82:  hexColor(0xFF1493), // Pb
	83:  hexColor(0xFF1493), // Bi
	84:  hexColor(0xFF1493), // Po
	85:  hexColor(0xFF1493), // At
	86:  hexColor(0xFF1493), // Rn
	87:  hexColor(0xFF1493), // Fr
	88:  hexColor(0xFF1493), // Ra
	89:  hexColor(0xFF1493), // Ac
	90:  hexColor(0xFF1493), // Th
	91:  hexColor(0xFF1493), // Pa
	92:  hexColor(0xFF1493), // U
	93:  hexColor(0xFF1493), // Np
	94:  hexColor(0xFF1493), // Pu
	95:  hexColor(0xFF1493), // Am
	96:  hexColor(0xFF1493), // Cm
	97:  hexColor(0xFF1493), // Bk
	98:  hexColor(0xFF1493), // Cf
	99:  hexColor(0xFF1493), // Es
	100: hexColor(0xFF1493), // Fm
	101: hexColor(0xFF1493), // Md
	102: hexColor(0xFF1493), // No
	103: hexColor(0xFF1493), // Lr
	104: hexColor(0xFF1493), // Rf
	105: hexColor(0xFF1493), // Db
	106: hexColor(0xFF1493), // Sg
	107: hexColor(0xFF1493), // Bh
	108: hexColor(0xFF1493), // Hs
	109: hexColor(0xFF1493), // Mt
}

// PyMOL atomic named colors from Color.cpp reg_named_color values mapped through
// ElementTable in AtomInfo.cpp (https://github.com/schrodinger/pymol-open-source).
// C uses the "carbon" named color; PyMOL auto_color object coloring is excluded.
var pyMOLColorTable = map[chem.Element]Color{
	1:   rgbFloatColor(0.9, 0.9, 0.9),                         // H
	2:   rgbFloatColor(0.850980392, 1, 1),                     // He
	3:   rgbFloatColor(0.8, 0.501960784, 1),                   // Li
	4:   rgbFloatColor(0.760784314, 1, 0),                     // Be
	5:   rgbFloatColor(1, 0.709803922, 0.709803922),           // B
	6:   rgbFloatColor(0.2, 1, 0.2),                           // C
	7:   rgbFloatColor(0.2, 0.2, 1),                           // N
	8:   rgbFloatColor(1, 0.3, 0.3),                           // O
	9:   rgbFloatColor(0.701960784, 1, 1),                     // F
	10:  rgbFloatColor(0.701960784, 0.890196078, 0.960784314), // Ne
	11:  rgbFloatColor(0.670588235, 0.360784314, 0.949019608), // Na
	12:  rgbFloatColor(0.541176471, 1, 0),                     // Mg
	13:  rgbFloatColor(0.749019608, 0.650980392, 0.650980392), // Al
	14:  rgbFloatColor(0.941176471, 0.784313725, 0.62745098),  // Si
	15:  rgbFloatColor(1, 0.501960784, 0),                     // P
	16:  rgbFloatColor(0.9, 0.775, 0.25),                      // S
	17:  rgbFloatColor(0.121568627, 0.941176471, 0.121568627), // Cl
	18:  rgbFloatColor(0.501960784, 0.819607843, 0.890196078), // Ar
	19:  rgbFloatColor(0.560784314, 0.250980392, 0.831372549), // K
	20:  rgbFloatColor(0.239215686, 1, 0),                     // Ca
	21:  rgbFloatColor(0.901960784, 0.901960784, 0.901960784), // Sc
	22:  rgbFloatColor(0.749019608, 0.760784314, 0.780392157), // Ti
	23:  rgbFloatColor(0.650980392, 0.650980392, 0.670588235), // V
	24:  rgbFloatColor(0.541176471, 0.6, 0.780392157),         // Cr
	25:  rgbFloatColor(0.611764706, 0.478431373, 0.780392157), // Mn
	26:  rgbFloatColor(0.878431373, 0.4, 0.2),                 // Fe
	27:  rgbFloatColor(0.941176471, 0.564705882, 0.62745098),  // Co
	28:  rgbFloatColor(0.31372549, 0.815686275, 0.31372549),   // Ni
	29:  rgbFloatColor(0.784313725, 0.501960784, 0.2),         // Cu
	30:  rgbFloatColor(0.490196078, 0.501960784, 0.690196078), // Zn
	31:  rgbFloatColor(0.760784314, 0.560784314, 0.560784314), // Ga
	32:  rgbFloatColor(0.4, 0.560784314, 0.560784314),         // Ge
	33:  rgbFloatColor(0.741176471, 0.501960784, 0.890196078), // As
	34:  rgbFloatColor(1, 0.631372549, 0),                     // Se
	35:  rgbFloatColor(0.650980392, 0.160784314, 0.160784314), // Br
	36:  rgbFloatColor(0.360784314, 0.721568627, 0.819607843), // Kr
	37:  rgbFloatColor(0.439215686, 0.180392157, 0.690196078), // Rb
	38:  rgbFloatColor(0, 1, 0),                               // Sr
	39:  rgbFloatColor(0.580392157, 1, 1),                     // Y
	40:  rgbFloatColor(0.580392157, 0.878431373, 0.878431373), // Zr
	41:  rgbFloatColor(0.450980392, 0.760784314, 0.788235294), // Nb
	42:  rgbFloatColor(0.329411765, 0.709803922, 0.709803922), // Mo
	43:  rgbFloatColor(0.231372549, 0.619607843, 0.619607843), // Tc
	44:  rgbFloatColor(0.141176471, 0.560784314, 0.560784314), // Ru
	45:  rgbFloatColor(0.039215686, 0.490196078, 0.549019608), // Rh
	46:  rgbFloatColor(0, 0.411764706, 0.521568627),           // Pd
	47:  rgbFloatColor(0.752941176, 0.752941176, 0.752941176), // Ag
	48:  rgbFloatColor(1, 0.850980392, 0.560784314),           // Cd
	49:  rgbFloatColor(0.650980392, 0.458823529, 0.450980392), // In
	50:  rgbFloatColor(0.4, 0.501960784, 0.501960784),         // Sn
	51:  rgbFloatColor(0.619607843, 0.388235294, 0.709803922), // Sb
	52:  rgbFloatColor(0.831372549, 0.478431373, 0),           // Te
	53:  rgbFloatColor(0.580392157, 0, 0.580392157),           // I
	54:  rgbFloatColor(0.258823529, 0.619607843, 0.690196078), // Xe
	55:  rgbFloatColor(0.341176471, 0.090196078, 0.560784314), // Cs
	56:  rgbFloatColor(0, 0.788235294, 0),                     // Ba
	57:  rgbFloatColor(0.439215686, 0.831372549, 1),           // La
	58:  rgbFloatColor(1, 1, 0.780392157),                     // Ce
	59:  rgbFloatColor(0.850980392, 1, 0.780392157),           // Pr
	60:  rgbFloatColor(0.780392157, 1, 0.780392157),           // Nd
	61:  rgbFloatColor(0.639215686, 1, 0.780392157),           // Pm
	62:  rgbFloatColor(0.560784314, 1, 0.780392157),           // Sm
	63:  rgbFloatColor(0.380392157, 1, 0.780392157),           // Eu
	64:  rgbFloatColor(0.270588235, 1, 0.780392157),           // Gd
	65:  rgbFloatColor(0.188235294, 1, 0.780392157),           // Tb
	66:  rgbFloatColor(0.121568627, 1, 0.780392157),           // Dy
	67:  rgbFloatColor(0, 1, 0.611764706),                     // Ho
	68:  rgbFloatColor(0, 0.901960784, 0.458823529),           // Er
	69:  rgbFloatColor(0, 0.831372549, 0.321568627),           // Tm
	70:  rgbFloatColor(0, 0.749019608, 0.219607843),           // Yb
	71:  rgbFloatColor(0, 0.670588235, 0.141176471),           // Lu
	72:  rgbFloatColor(0.301960784, 0.760784314, 1),           // Hf
	73:  rgbFloatColor(0.301960784, 0.650980392, 1),           // Ta
	74:  rgbFloatColor(0.129411765, 0.580392157, 0.839215686), // W
	75:  rgbFloatColor(0.149019608, 0.490196078, 0.670588235), // Re
	76:  rgbFloatColor(0.149019608, 0.4, 0.588235294),         // Os
	77:  rgbFloatColor(0.090196078, 0.329411765, 0.529411765), // Ir
	78:  rgbFloatColor(0.815686275, 0.815686275, 0.878431373), // Pt
	79:  rgbFloatColor(1, 0.819607843, 0.137254902),           // Au
	80:  rgbFloatColor(0.721568627, 0.721568627, 0.815686275), // Hg
	81:  rgbFloatColor(0.650980392, 0.329411765, 0.301960784), // Tl
	82:  rgbFloatColor(0.341176471, 0.349019608, 0.380392157), // Pb
	83:  rgbFloatColor(0.619607843, 0.309803922, 0.709803922), // Bi
	84:  rgbFloatColor(0.670588235, 0.360784314, 0),           // Po
	85:  rgbFloatColor(0.458823529, 0.309803922, 0.270588235), // At
	86:  rgbFloatColor(0.258823529, 0.509803922, 0.588235294), // Rn
	87:  rgbFloatColor(0.258823529, 0, 0.4),                   // Fr
	88:  rgbFloatColor(0, 0.490196078, 0),                     // Ra
	89:  rgbFloatColor(0.439215686, 0.670588235, 0.980392157), // Ac
	90:  rgbFloatColor(0, 0.729411765, 1),                     // Th
	91:  rgbFloatColor(0, 0.631372549, 1),                     // Pa
	92:  rgbFloatColor(0, 0.560784314, 1),                     // U
	93:  rgbFloatColor(0, 0.501960784, 1),                     // Np
	94:  rgbFloatColor(0, 0.419607843, 1),                     // Pu
	95:  rgbFloatColor(0.329411765, 0.360784314, 0.949019608), // Am
	96:  rgbFloatColor(0.470588235, 0.360784314, 0.890196078), // Cm
	97:  rgbFloatColor(0.541176471, 0.309803922, 0.890196078), // Bk
	98:  rgbFloatColor(0.631372549, 0.211764706, 0.831372549), // Cf
	99:  rgbFloatColor(0.701960784, 0.121568627, 0.831372549), // Es
	100: rgbFloatColor(0.701960784, 0.121568627, 0.729411765), // Fm
	101: rgbFloatColor(0.701960784, 0.050980392, 0.650980392), // Md
	102: rgbFloatColor(0.741176471, 0.050980392, 0.529411765), // No
	103: rgbFloatColor(0.780392157, 0, 0.4),                   // Lr
	104: rgbFloatColor(0.8, 0, 0.349019608),                   // Rf
	105: rgbFloatColor(0.819607843, 0, 0.309803922),           // Db
	106: rgbFloatColor(0.850980392, 0, 0.270588235),           // Sg
	107: rgbFloatColor(0.878431373, 0, 0.219607843),           // Bh
	108: rgbFloatColor(0.901960784, 0, 0.180392157),           // Hs
	109: rgbFloatColor(0.921568627, 0, 0.149019608),           // Mt
}

// CYLview element colors from the official CYLview20 PeriodicTable data
// (https://www.cylview.org/, Core.Data.PeriodicTable elements_table rows).
var cylviewColorTable = map[chem.Element]Color{
	1:  rgbFloatColor(1, 1, 1),          // H
	2:  rgbFloatColor(0.85, 1, 1),       // He
	3:  rgbFloatColor(0.8, 0.5, 1),      // Li
	4:  rgbFloatColor(0.76, 1, 0),       // Be
	5:  rgbFloatColor(1, 0.71, 0.71),    // B
	6:  rgbFloatColor(0.75, 0.75, 0.75), // C
	7:  rgbFloatColor(0.4, 0.4, 1),      // N
	8:  rgbFloatColor(1, 0, 0),          // O
	9:  rgbFloatColor(0, 1, 0),          // F
	10: rgbFloatColor(0.7, 0.89, 0.96),  // Ne
	11: rgbFloatColor(0.67, 0.36, 0.95), // Na
	12: rgbFloatColor(0.54, 1, 0),       // Mg
	13: rgbFloatColor(0.75, 0.65, 0.65), // Al
	14: rgbFloatColor(0.94, 0.78, 0.63), // Si
	15: rgbFloatColor(1, 0.54, 0),       // P
	16: rgbFloatColor(1, 1, 0),          // S
	17: rgbFloatColor(0, 1, 0),          // Cl
	18: rgbFloatColor(0.5, 0.82, 0.89),  // Ar
	19: rgbFloatColor(0.56, 0.25, 0.83), // K
	20: rgbFloatColor(0.24, 1, 0),       // Ca
	21: rgbFloatColor(0.9, 0.9, 0.9),    // Sc
	22: rgbFloatColor(0.75, 0.76, 0.78), // Ti
	23: rgbFloatColor(0.65, 0.65, 0.67), // V
	24: rgbFloatColor(0.54, 0.6, 0.78),  // Cr
	25: rgbFloatColor(0.61, 0.48, 0.78), // Mn
	26: rgbFloatColor(0, 0.8, 0.8),      // Fe
	27: rgbFloatColor(0.94, 0.56, 0.63), // Co
	28: rgbFloatColor(0.31, 0.82, 0.31), // Ni
	29: rgbFloatColor(0.78, 0.5, 0.2),   // Cu
	30: rgbFloatColor(0.49, 0.5, 0.69),  // Zn
	31: rgbFloatColor(0.76, 0.56, 0.56), // Ga
	32: rgbFloatColor(0.4, 0.56, 0.56),  // Ge
	33: rgbFloatColor(0.74, 0.5, 0.89),  // As
	34: rgbFloatColor(1, 0.63, 0),       // Se
	35: rgbFloatColor(0.75, 0.25, 0.25), // Br
	36: rgbFloatColor(0.36, 0.72, 0.82), // Kr
	37: rgbFloatColor(0.44, 0.18, 0.69), // Rb
	38: rgbFloatColor(0, 1, 0),          // Sr
	39: rgbFloatColor(0.58, 1, 1),       // Y
	40: rgbFloatColor(0.58, 0.88, 0.88), // Zr
	41: rgbFloatColor(0.45, 0.76, 0.79), // Nb
	42: rgbFloatColor(0.33, 0.71, 0.71), // Mo
	43: rgbFloatColor(0.23, 0.62, 0.62), // Tc
	44: rgbFloatColor(0.14, 0.56, 0.56), // Ru
	45: rgbFloatColor(0.51, 0.44, 1),    // Rh
	46: rgbFloatColor(0, 0.8, 0.8),      // Pd
	47: rgbFloatColor(0.75, 0.75, 0.75), // Ag
	48: rgbFloatColor(1, 0.85, 0.56),    // Cd
	49: rgbFloatColor(0.65, 0.46, 0.45), // In
	50: rgbFloatColor(0.4, 0.5, 0.5),    // Sn
	51: rgbFloatColor(0.62, 0.39, 0.71), // Sb
	52: rgbFloatColor(0.83, 0.48, 0),    // Te
	53: rgbFloatColor(0.58, 0, 0.58),    // I
	54: rgbFloatColor(0.26, 0.62, 0.69), // Xe
	55: rgbFloatColor(0.34, 0.09, 0.56), // Cs
	56: rgbFloatColor(0, 0.79, 0),       // Ba
	57: rgbFloatColor(0.44, 0.83, 1),    // La
	58: rgbFloatColor(1, 1, 0.78),       // Ce
	59: rgbFloatColor(0.85, 1, 0.78),    // Pr
	60: rgbFloatColor(0.78, 1, 0.78),    // Nd
	61: rgbFloatColor(0.64, 1, 0.78),    // Pm
	62: rgbFloatColor(0.56, 1, 0.78),    // Sm
	63: rgbFloatColor(0.38, 1, 0.78),    // Eu
	64: rgbFloatColor(0.27, 1, 0.78),    // Gd
	65: rgbFloatColor(0.19, 1, 0.78),    // Tb
	66: rgbFloatColor(0.12, 1, 0.78),    // Dy
	67: rgbFloatColor(0, 1, 0.61),       // Ho
	68: rgbFloatColor(0, 0.9, 0.46),     // Er
	69: rgbFloatColor(0, 0.83, 0.32),    // Tm
	70: rgbFloatColor(0, 0.75, 0.22),    // Yb
	71: rgbFloatColor(0, 0.67, 0.14),    // Lu
	72: rgbFloatColor(0.3, 0.76, 1),     // Hf
	73: rgbFloatColor(0.3, 0.65, 1),     // Ta
	74: rgbFloatColor(0.13, 0.58, 0.84), // W
	75: rgbFloatColor(0.15, 0.49, 0.67), // Re
	76: rgbFloatColor(0.15, 0.4, 0.59),  // Os
	77: rgbFloatColor(0.51, 0.44, 0),    // Ir
	78: rgbFloatColor(0.82, 0.82, 0.88), // Pt
	79: rgbFloatColor(1, 0.84, 0),       // Au
	80: rgbFloatColor(0.72, 0.72, 0.82), // Hg
	81: rgbFloatColor(0.65, 0.33, 0.3),  // Tl
	82: rgbFloatColor(0.34, 0.35, 0.38), // Pb
	83: rgbFloatColor(0.62, 0.31, 0.71), // Bi
	84: rgbFloatColor(0.67, 0.36, 0),    // Po
	85: rgbFloatColor(0.46, 0.31, 0.27), // At
	86: rgbFloatColor(0.26, 0.51, 0.59), // Rn
	87: rgbFloatColor(0.26, 0, 0.4),     // Fr
	88: rgbFloatColor(0, 0.49, 0),       // Ra
	89: rgbFloatColor(0.44, 0.67, 0.98), // Ac
	90: rgbFloatColor(0, 0.73, 1),       // Th
	91: rgbFloatColor(0, 0.63, 1),       // Pa
	92: rgbFloatColor(0, 0.56, 1),       // U
	93: rgbFloatColor(0, 0.5, 1),        // Np
	94: rgbFloatColor(0, 0.42, 1),       // Pu
	95: rgbFloatColor(0.33, 0.36, 0.95), // Am
	96: rgbFloatColor(0.47, 0.36, 0.89), // Cm
}

// Alvarez 2013 van der Waals radii (Angstroms) from Table 1 rvdW of
// S. Alvarez, Dalton Trans. 2013, 42, 8617-8636, doi:10.1039/C3DT50599E.
// Checked element by element against the original Table 1 PDF (UB repository,
// https://hdl.handle.net/2445/48823) and ASE ase/data/vdw_alvarez.py.
// Zero entries are elements Alvarez did not tabulate (61 Pm, 84 Po, 85 At, 86 Rn,
// 87 Fr, 88 Ra within Z = 1..96) or Z > 96; they select defaultAlvarezVDWRadius.
var alvarezVDWTable = [119]float32{
	0, 1.20, 1.43, 2.12, 1.98, 1.91, 1.77, 1.66, 1.50, 1.46,
	1.58, 2.50, 2.51, 2.25, 2.19, 1.90, 1.89, 1.82, 1.83, 2.73,
	2.62, 2.58, 2.46, 2.42, 2.45, 2.45, 2.44, 2.40, 2.40, 2.38,
	2.39, 2.32, 2.29, 1.88, 1.82, 1.86, 2.25, 3.21, 2.84, 2.75,
	2.52, 2.56, 2.45, 2.44, 2.46, 2.44, 2.15, 2.53, 2.49, 2.43,
	2.42, 2.47, 1.99, 2.04, 2.06, 3.48, 3.03, 2.98, 2.88, 2.92,
	2.95, 0, 2.90, 2.87, 2.83, 2.79, 2.87, 2.81, 2.83, 2.79,
	2.80, 2.74, 2.63, 2.53, 2.57, 2.49, 2.48, 2.41, 2.29, 2.32,
	2.45, 2.47, 2.60, 2.54, 0, 0, 0, 0, 0, 2.80,
	2.93, 2.88, 2.71, 2.82, 2.81, 2.83, 3.05, 3.40, 3.05, 2.70,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0,
}
