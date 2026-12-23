package chem

import "strings"

// Element constants identify chemical elements by atomic number. ElementUnknown (0) is
// reserved for unknown or pseudo atoms.
const (
	// ElementH is Hydrogen (atomic number 1).
	ElementH Element = 1
	// ElementHe is Helium (atomic number 2).
	ElementHe Element = 2
	// ElementLi is Lithium (atomic number 3).
	ElementLi Element = 3
	// ElementBe is Beryllium (atomic number 4).
	ElementBe Element = 4
	// ElementB is Boron (atomic number 5).
	ElementB Element = 5
	// ElementC is Carbon (atomic number 6).
	ElementC Element = 6
	// ElementN is Nitrogen (atomic number 7).
	ElementN Element = 7
	// ElementO is Oxygen (atomic number 8).
	ElementO Element = 8
	// ElementF is Fluorine (atomic number 9).
	ElementF Element = 9
	// ElementNe is Neon (atomic number 10).
	ElementNe Element = 10
	// ElementNa is Sodium (atomic number 11).
	ElementNa Element = 11
	// ElementMg is Magnesium (atomic number 12).
	ElementMg Element = 12
	// ElementAl is Aluminium (atomic number 13).
	ElementAl Element = 13
	// ElementSi is Silicon (atomic number 14).
	ElementSi Element = 14
	// ElementP is Phosphorus (atomic number 15).
	ElementP Element = 15
	// ElementS is Sulfur (atomic number 16).
	ElementS Element = 16
	// ElementCl is Chlorine (atomic number 17).
	ElementCl Element = 17
	// ElementAr is Argon (atomic number 18).
	ElementAr Element = 18
	// ElementK is Potassium (atomic number 19).
	ElementK Element = 19
	// ElementCa is Calcium (atomic number 20).
	ElementCa Element = 20
	// ElementSc is Scandium (atomic number 21).
	ElementSc Element = 21
	// ElementTi is Titanium (atomic number 22).
	ElementTi Element = 22
	// ElementV is Vanadium (atomic number 23).
	ElementV Element = 23
	// ElementCr is Chromium (atomic number 24).
	ElementCr Element = 24
	// ElementMn is Manganese (atomic number 25).
	ElementMn Element = 25
	// ElementFe is Iron (atomic number 26).
	ElementFe Element = 26
	// ElementCo is Cobalt (atomic number 27).
	ElementCo Element = 27
	// ElementNi is Nickel (atomic number 28).
	ElementNi Element = 28
	// ElementCu is Copper (atomic number 29).
	ElementCu Element = 29
	// ElementZn is Zinc (atomic number 30).
	ElementZn Element = 30
	// ElementGa is Gallium (atomic number 31).
	ElementGa Element = 31
	// ElementGe is Germanium (atomic number 32).
	ElementGe Element = 32
	// ElementAs is Arsenic (atomic number 33).
	ElementAs Element = 33
	// ElementSe is Selenium (atomic number 34).
	ElementSe Element = 34
	// ElementBr is Bromine (atomic number 35).
	ElementBr Element = 35
	// ElementKr is Krypton (atomic number 36).
	ElementKr Element = 36
	// ElementRb is Rubidium (atomic number 37).
	ElementRb Element = 37
	// ElementSr is Strontium (atomic number 38).
	ElementSr Element = 38
	// ElementY is Yttrium (atomic number 39).
	ElementY Element = 39
	// ElementZr is Zirconium (atomic number 40).
	ElementZr Element = 40
	// ElementNb is Niobium (atomic number 41).
	ElementNb Element = 41
	// ElementMo is Molybdenum (atomic number 42).
	ElementMo Element = 42
	// ElementTc is Technetium (atomic number 43).
	ElementTc Element = 43
	// ElementRu is Ruthenium (atomic number 44).
	ElementRu Element = 44
	// ElementRh is Rhodium (atomic number 45).
	ElementRh Element = 45
	// ElementPd is Palladium (atomic number 46).
	ElementPd Element = 46
	// ElementAg is Silver (atomic number 47).
	ElementAg Element = 47
	// ElementCd is Cadmium (atomic number 48).
	ElementCd Element = 48
	// ElementIn is Indium (atomic number 49).
	ElementIn Element = 49
	// ElementSn is Tin (atomic number 50).
	ElementSn Element = 50
	// ElementSb is Antimony (atomic number 51).
	ElementSb Element = 51
	// ElementTe is Tellurium (atomic number 52).
	ElementTe Element = 52
	// ElementI is Iodine (atomic number 53).
	ElementI Element = 53
	// ElementXe is Xenon (atomic number 54).
	ElementXe Element = 54
	// ElementCs is Caesium (atomic number 55).
	ElementCs Element = 55
	// ElementBa is Barium (atomic number 56).
	ElementBa Element = 56
	// ElementLa is Lanthanum (atomic number 57).
	ElementLa Element = 57
	// ElementCe is Cerium (atomic number 58).
	ElementCe Element = 58
	// ElementPr is Praseodymium (atomic number 59).
	ElementPr Element = 59
	// ElementNd is Neodymium (atomic number 60).
	ElementNd Element = 60
	// ElementPm is Promethium (atomic number 61).
	ElementPm Element = 61
	// ElementSm is Samarium (atomic number 62).
	ElementSm Element = 62
	// ElementEu is Europium (atomic number 63).
	ElementEu Element = 63
	// ElementGd is Gadolinium (atomic number 64).
	ElementGd Element = 64
	// ElementTb is Terbium (atomic number 65).
	ElementTb Element = 65
	// ElementDy is Dysprosium (atomic number 66).
	ElementDy Element = 66
	// ElementHo is Holmium (atomic number 67).
	ElementHo Element = 67
	// ElementEr is Erbium (atomic number 68).
	ElementEr Element = 68
	// ElementTm is Thulium (atomic number 69).
	ElementTm Element = 69
	// ElementYb is Ytterbium (atomic number 70).
	ElementYb Element = 70
	// ElementLu is Lutetium (atomic number 71).
	ElementLu Element = 71
	// ElementHf is Hafnium (atomic number 72).
	ElementHf Element = 72
	// ElementTa is Tantalum (atomic number 73).
	ElementTa Element = 73
	// ElementW is Tungsten (atomic number 74).
	ElementW Element = 74
	// ElementRe is Rhenium (atomic number 75).
	ElementRe Element = 75
	// ElementOs is Osmium (atomic number 76).
	ElementOs Element = 76
	// ElementIr is Iridium (atomic number 77).
	ElementIr Element = 77
	// ElementPt is Platinum (atomic number 78).
	ElementPt Element = 78
	// ElementAu is Gold (atomic number 79).
	ElementAu Element = 79
	// ElementHg is Mercury (atomic number 80).
	ElementHg Element = 80
	// ElementTl is Thallium (atomic number 81).
	ElementTl Element = 81
	// ElementPb is Lead (atomic number 82).
	ElementPb Element = 82
	// ElementBi is Bismuth (atomic number 83).
	ElementBi Element = 83
	// ElementPo is Polonium (atomic number 84).
	ElementPo Element = 84
	// ElementAt is Astatine (atomic number 85).
	ElementAt Element = 85
	// ElementRn is Radon (atomic number 86).
	ElementRn Element = 86
	// ElementFr is Francium (atomic number 87).
	ElementFr Element = 87
	// ElementRa is Radium (atomic number 88).
	ElementRa Element = 88
	// ElementAc is Actinium (atomic number 89).
	ElementAc Element = 89
	// ElementTh is Thorium (atomic number 90).
	ElementTh Element = 90
	// ElementPa is Protactinium (atomic number 91).
	ElementPa Element = 91
	// ElementU is Uranium (atomic number 92).
	ElementU Element = 92
	// ElementNp is Neptunium (atomic number 93).
	ElementNp Element = 93
	// ElementPu is Plutonium (atomic number 94).
	ElementPu Element = 94
	// ElementAm is Americium (atomic number 95).
	ElementAm Element = 95
	// ElementCm is Curium (atomic number 96).
	ElementCm Element = 96
	// ElementBk is Berkelium (atomic number 97).
	ElementBk Element = 97
	// ElementCf is Californium (atomic number 98).
	ElementCf Element = 98
	// ElementEs is Einsteinium (atomic number 99).
	ElementEs Element = 99
	// ElementFm is Fermium (atomic number 100).
	ElementFm Element = 100
	// ElementMd is Mendelevium (atomic number 101).
	ElementMd Element = 101
	// ElementNo is Nobelium (atomic number 102).
	ElementNo Element = 102
	// ElementLr is Lawrencium (atomic number 103).
	ElementLr Element = 103
	// ElementRf is Rutherfordium (atomic number 104).
	ElementRf Element = 104
	// ElementDb is Dubnium (atomic number 105).
	ElementDb Element = 105
	// ElementSg is Seaborgium (atomic number 106).
	ElementSg Element = 106
	// ElementBh is Bohrium (atomic number 107).
	ElementBh Element = 107
	// ElementHs is Hassium (atomic number 108).
	ElementHs Element = 108
	// ElementMt is Meitnerium (atomic number 109).
	ElementMt Element = 109
	// ElementDs is Darmstadtium (atomic number 110).
	ElementDs Element = 110
	// ElementRg is Roentgenium (atomic number 111).
	ElementRg Element = 111
	// ElementCn is Copernicium (atomic number 112).
	ElementCn Element = 112
	// ElementNh is Nihonium (atomic number 113).
	ElementNh Element = 113
	// ElementFl is Flerovium (atomic number 114).
	ElementFl Element = 114
	// ElementMc is Moscovium (atomic number 115).
	ElementMc Element = 115
	// ElementLv is Livermorium (atomic number 116).
	ElementLv Element = 116
	// ElementTs is Tennessine (atomic number 117).
	ElementTs Element = 117
	// ElementOg is Oganesson (atomic number 118).
	ElementOg Element = 118
)

var elementSymbols = [119]string{
	"",
	"H", "He", "Li", "Be", "B", "C",
	"N", "O", "F", "Ne", "Na", "Mg",
	"Al", "Si", "P", "S", "Cl", "Ar",
	"K", "Ca", "Sc", "Ti", "V", "Cr",
	"Mn", "Fe", "Co", "Ni", "Cu", "Zn",
	"Ga", "Ge", "As", "Se", "Br", "Kr",
	"Rb", "Sr", "Y", "Zr", "Nb", "Mo",
	"Tc", "Ru", "Rh", "Pd", "Ag", "Cd",
	"In", "Sn", "Sb", "Te", "I", "Xe",
	"Cs", "Ba", "La", "Ce", "Pr", "Nd",
	"Pm", "Sm", "Eu", "Gd", "Tb", "Dy",
	"Ho", "Er", "Tm", "Yb", "Lu", "Hf",
	"Ta", "W", "Re", "Os", "Ir", "Pt",
	"Au", "Hg", "Tl", "Pb", "Bi", "Po",
	"At", "Rn", "Fr", "Ra", "Ac", "Th",
	"Pa", "U", "Np", "Pu", "Am", "Cm",
	"Bk", "Cf", "Es", "Fm", "Md", "No",
	"Lr", "Rf", "Db", "Sg", "Bh", "Hs",
	"Mt", "Ds", "Rg", "Cn", "Nh", "Fl",
	"Mc", "Lv", "Ts", "Og",
}

// covalentRadii holds Cordero single-bond covalent radii in Angstroms for Z = 1..96.
// Entries for Z > 96 are zero because no Cordero value is tabulated; zero marks
// elements excluded from radius-based bond inference.
var covalentRadii = [119]float64{
	0.00, 0.31, 0.28, 1.28, 0.96, 0.84, 0.76, 0.71, 0.66, 0.57,
	0.58, 1.66, 1.41, 1.21, 1.11, 1.07, 1.05, 1.02, 1.06, 2.03,
	1.76, 1.70, 1.60, 1.53, 1.39, 1.39, 1.32, 1.26, 1.24, 1.32,
	1.22, 1.22, 1.20, 1.19, 1.20, 1.20, 1.16, 2.20, 1.95, 1.90,
	1.75, 1.64, 1.54, 1.47, 1.46, 1.42, 1.39, 1.45, 1.44, 1.42,
	1.39, 1.39, 1.38, 1.39, 1.40, 2.44, 2.15, 2.07, 2.04, 2.03,
	2.01, 1.99, 1.98, 1.98, 1.96, 1.94, 1.92, 1.92, 1.89, 1.90,
	1.87, 1.87, 1.75, 1.70, 1.62, 1.51, 1.44, 1.41, 1.36, 1.36,
	1.32, 1.45, 1.46, 1.48, 1.40, 1.50, 1.50, 2.60, 2.21, 2.15,
	2.06, 2.00, 1.96, 1.90, 1.87, 1.80, 1.69, 0.00, 0.00, 0.00,
	0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00,
	0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00, 0.00,
}

// ElementFromSymbol resolves a case-insensitive chemical element symbol. Deuterium "D"
// maps to hydrogen. Pseudo or unrecognized symbols return ElementUnknown and false.
func ElementFromSymbol(symbol string) (Element, bool) {
	for z := 1; z < len(elementSymbols); z++ {
		if strings.EqualFold(symbol, elementSymbols[z]) {
			return Element(z), true
		}
	}
	if strings.EqualFold(symbol, "D") {
		return ElementH, true
	}
	return ElementUnknown, false
}

// Symbol returns the chemical symbol for e, or an empty string when e is unknown or
// outside the periodic table.
func (e Element) Symbol() string {
	if int(e) >= len(elementSymbols) {
		return ""
	}
	return elementSymbols[e]
}

// CovalentRadius returns the single-bond covalent radius in Angstroms, or zero when e
// has no tabulated radius (including ElementUnknown and Z > 96).
func (e Element) CovalentRadius() float64 {
	if int(e) >= len(covalentRadii) {
		return 0
	}
	return covalentRadii[e]
}
