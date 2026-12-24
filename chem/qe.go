package chem

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	// DiagnosticQELatticeInherited records that ParseQEOutput inherited the cell
	// from crystal axes earlier in the output because the final coordinates block
	// did not contain CELL_PARAMETERS.
	DiagnosticQELatticeInherited DiagnosticKind = "qe_lattice_inherited"

	// DiagnosticQEUnitDefault records a non-fatal fallback used for a QE card
	// whose unit option was omitted.
	DiagnosticQEUnitDefault DiagnosticKind = "qe_unit_default"
)

type qeUnitOption struct {
	unit       string
	hasAlatVal bool
	alatVal    float64
	line       int
	col        int
}

type qeRawAtom struct {
	label   string
	vals    [3]float64
	line    int
	col     int
	exprCol [3]int
}

type qeCellCardData struct {
	rows [3][3]float64
	opt  qeUnitOption
}

func parseQEReal(s string) (float64, error) {
	if strings.ContainsAny(s, "dD") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "d", "e"), "D", "e")
	}
	return parseFiniteFloat(s)
}

func parseQEInt64(s string) (int64, error) {
	if s == "" {
		return 0, errors.New("empty integer")
	}
	digits := s
	if digits[0] == '+' || digits[0] == '-' {
		digits = digits[1:]
	}
	if digits == "" {
		return 0, fmt.Errorf("invalid integer %q", s)
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, fmt.Errorf("invalid integer %q", s)
		}
	}
	return strconv.ParseInt(s, 10, 64)
}

func stripQEComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '!':
			return s[:i]
		}
	}
	return s
}

func parseQECardUnit(rawLine string, lineNum int, format string, allowed ...string) (qeUnitOption, error) {
	lead := len(rawLine) - len(strings.TrimLeft(rawLine, " \t"))
	rest := strings.TrimLeft(rawLine[lead:], " \t")
	i := 0
	for i < len(rest) && rest[i] != ' ' && rest[i] != '\t' && rest[i] != '(' {
		i++
	}
	optionText := strings.TrimSpace(rest[i:])
	optStart := i
	for optStart < len(rest) && (rest[optStart] == ' ' || rest[optStart] == '\t') {
		optStart++
	}
	optCol := lead + optStart + 1
	opt := qeUnitOption{unit: "none", line: lineNum, col: optCol}
	if optionText == "" {
		return opt, nil
	}
	inner := optionText
	if optionText[0] == '(' {
		closeIdx := strings.IndexByte(optionText, ')')
		if closeIdx < 0 {
			return opt, parseErr(format, lineNum, optCol, "unterminated card option parentheses")
		}
		if strings.TrimSpace(optionText[closeIdx+1:]) != "" {
			return opt, parseErr(format, lineNum, optCol, "unexpected trailing text after card option %q", optionText[closeIdx+1:])
		}
		inner = strings.TrimSpace(optionText[1:closeIdx])
	} else if strings.ContainsAny(inner, " \t") {
		return opt, parseErr(format, lineNum, optCol, "malformed card option %q", optionText)
	}
	if inner == "" {
		return opt, parseErr(format, lineNum, optCol, "empty card option parentheses")
	}
	if eq := strings.IndexByte(inner, '='); eq >= 0 {
		key := strings.ToLower(strings.TrimSpace(inner[:eq]))
		valText := strings.TrimSpace(inner[eq+1:])
		if key != "alat" {
			return opt, parseErr(format, lineNum, optCol, "unsupported card option assignment %q", key)
		}
		if valText == "" {
			return opt, parseErr(format, lineNum, optCol, "missing value after alat=")
		}
		v, err := parseQEReal(valText)
		if err != nil || v <= 0 {
			return opt, parseErr(format, lineNum, optCol, "alat value must be a positive finite number, got %q", valText)
		}
		opt.unit = "alat"
		opt.hasAlatVal = true
		opt.alatVal = v
		return opt, nil
	}
	lower := strings.ToLower(inner)
	if lower == "crystal_sg" {
		return opt, parseErr(format, lineNum, optCol, "ATOMIC_POSITIONS crystal_sg is not supported")
	}
	for _, a := range allowed {
		if lower == a {
			opt.unit = lower
			return opt, nil
		}
	}
	return opt, parseErr(format, lineNum, optCol, "unknown card option %q", inner)
}

func qeSupportedIbrav(ibrav int) bool {
	switch ibrav {
	case 0, 1, 2, 3, -3, 4, 5, -5, 6, 7, 8, 9, -9, 91, 10, 11, 12, -12, 13, -13, 14:
		return true
	default:
		return false
	}
}

func qeBravaisLattice(ibrav int, cd [6]float64) (Lattice, error) {
	if !isFinite(cd[0]) || cd[0] <= 0 {
		return Lattice{}, errors.New("celldm(1) must be positive and finite")
	}
	a := cd[0]
	b := cd[0] * cd[1]
	c := cd[0] * cd[2]
	var a1, a2, a3 Vec3

	switch ibrav {
	case 1:
		a1, a2, a3 = Vec3{a, 0, 0}, Vec3{0, a, 0}, Vec3{0, 0, a}
	case 2:
		t := a / 2
		a1, a2, a3 = Vec3{-t, 0, t}, Vec3{0, t, t}, Vec3{-t, t, 0}
	case 3:
		t := a / 2
		a1, a2, a3 = Vec3{t, t, t}, Vec3{-t, t, t}, Vec3{-t, -t, t}
	case -3:
		t := a / 2
		a1, a2, a3 = Vec3{-t, t, t}, Vec3{t, -t, t}, Vec3{t, t, -t}
	case 4:
		if !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=4 requires positive celldm(3)=c/a")
		}
		sr3 := math.Sqrt(3)
		a1 = Vec3{a, 0, 0}
		a2 = Vec3{-a / 2, a * sr3 / 2, 0}
		a3 = Vec3{0, 0, a * cd[2]}
	case 5, -5:
		cg := cd[3]
		if !isFinite(cg) || cg <= -0.5 || cg >= 1 {
			return Lattice{}, errors.New("ibrav=5/-5 requires -0.5 < celldm(4)=cos(gamma) < 1")
		}
		term1 := math.Sqrt(1 + 2*cg)
		term2 := math.Sqrt(1 - cg)
		if ibrav == 5 {
			x := a * term2 / math.Sqrt(2)
			z := a * term1 / math.Sqrt(3)
			a1 = Vec3{x, -x / math.Sqrt(3), z}
			a2 = Vec3{0, math.Sqrt(2) * a * term2 / math.Sqrt(3), z}
			a3 = Vec3{-x, -x / math.Sqrt(3), z}
		} else {
			x := a * (term1 - 2*term2) / 3
			y := a * (term1 + term2) / 3
			a1 = Vec3{x, y, y}
			a2 = Vec3{y, x, y}
			a3 = Vec3{y, y, x}
		}
	case 6:
		if !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=6 requires positive celldm(3)=c/a")
		}
		a1, a2, a3 = Vec3{a, 0, 0}, Vec3{0, a, 0}, Vec3{0, 0, c}
	case 7:
		if !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=7 requires positive celldm(3)=c/a")
		}
		t := a / 2
		h := c / 2
		a1, a2, a3 = Vec3{t, -t, h}, Vec3{t, t, h}, Vec3{-t, -t, h}
	case 8:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=8 requires positive celldm(2)=b/a and celldm(3)=c/a")
		}
		a1, a2, a3 = Vec3{a, 0, 0}, Vec3{0, b, 0}, Vec3{0, 0, c}
	case 9:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=9 requires positive celldm(2) and celldm(3)")
		}
		a1, a2, a3 = Vec3{a / 2, b / 2, 0}, Vec3{-a / 2, b / 2, 0}, Vec3{0, 0, c}
	case -9:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=-9 requires positive celldm(2) and celldm(3)")
		}
		a1, a2, a3 = Vec3{a / 2, -b / 2, 0}, Vec3{a / 2, b / 2, 0}, Vec3{0, 0, c}
	case 91:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=91 requires positive celldm(2) and celldm(3)")
		}
		a1, a2, a3 = Vec3{a, 0, 0}, Vec3{0, b / 2, -c / 2}, Vec3{0, b / 2, c / 2}
	case 10:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=10 requires positive celldm(2) and celldm(3)")
		}
		a1, a2, a3 = Vec3{a / 2, 0, c / 2}, Vec3{a / 2, b / 2, 0}, Vec3{0, b / 2, c / 2}
	case 11:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=11 requires positive celldm(2) and celldm(3)")
		}
		a1, a2, a3 = Vec3{a / 2, b / 2, c / 2}, Vec3{-a / 2, b / 2, c / 2}, Vec3{-a / 2, -b / 2, c / 2}
	case 12:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 || !isFinite(cd[3]) || math.Abs(cd[3]) >= 1 {
			return Lattice{}, errors.New("ibrav=12 requires positive celldm(2), celldm(3) and |celldm(4)| < 1")
		}
		sen := math.Sqrt(1 - cd[3]*cd[3])
		a1 = Vec3{a, 0, 0}
		a2 = Vec3{b * cd[3], b * sen, 0}
		a3 = Vec3{0, 0, c}
	case -12:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 || !isFinite(cd[4]) || math.Abs(cd[4]) >= 1 {
			return Lattice{}, errors.New("ibrav=-12 requires positive celldm(2), celldm(3) and |celldm(5)| < 1")
		}
		sen := math.Sqrt(1 - cd[4]*cd[4])
		a1 = Vec3{a, 0, 0}
		a2 = Vec3{0, b, 0}
		a3 = Vec3{c * cd[4], 0, c * sen}
	case 13:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 || !isFinite(cd[3]) || math.Abs(cd[3]) >= 1 {
			return Lattice{}, errors.New("ibrav=13 requires positive celldm(2), celldm(3) and |celldm(4)| < 1")
		}
		sen := math.Sqrt(1 - cd[3]*cd[3])
		a1 = Vec3{a / 2, 0, -c / 2}
		a2 = Vec3{b * cd[3], b * sen, 0}
		a3 = Vec3{a / 2, 0, c / 2}
	case -13:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 || !isFinite(cd[4]) || math.Abs(cd[4]) >= 1 {
			return Lattice{}, errors.New("ibrav=-13 requires positive celldm(2), celldm(3) and |celldm(5)| < 1")
		}
		sen := math.Sqrt(1 - cd[4]*cd[4])
		a1 = Vec3{a / 2, b / 2, 0}
		a2 = Vec3{-a / 2, b / 2, 0}
		a3 = Vec3{c * cd[4], 0, c * sen}
	case 14:
		if !isFinite(cd[1]) || cd[1] <= 0 || !isFinite(cd[2]) || cd[2] <= 0 {
			return Lattice{}, errors.New("ibrav=14 requires positive celldm(2) and celldm(3)")
		}
		cbc, cac, cab := cd[3], cd[4], cd[5]
		if math.Abs(cbc) >= 1 || math.Abs(cac) >= 1 || math.Abs(cab) >= 1 {
			return Lattice{}, errors.New("ibrav=14 requires |celldm(4..6)| < 1")
		}
		sinGam := math.Sqrt(1 - cab*cab)
		term := 1 + 2*cbc*cac*cab - cbc*cbc - cac*cac - cab*cab
		if sinGam <= 0 || term <= 0 || !isFinite(term) {
			return Lattice{}, errors.New("ibrav=14 cosines do not form a non-degenerate cell")
		}
		a1 = Vec3{a, 0, 0}
		a2 = Vec3{b * cab, b * sinGam, 0}
		a3 = Vec3{c * cac, c * (cbc - cac*cab) / sinGam, c * math.Sqrt(term) / sinGam}
	default:
		return Lattice{}, fmt.Errorf("nonexistent Bravais lattice ibrav=%d", ibrav)
	}

	lat := Lattice{
		A:        scaleVec3(a1, qeBohrToAngstrom),
		B:        scaleVec3(a2, qeBohrToAngstrom),
		C:        scaleVec3(a3, qeBohrToAngstrom),
		Periodic: [3]bool{true, true, true},
	}
	if _, err := computeReciprocalMetrics(lat); err != nil {
		return Lattice{}, err
	}
	return lat, nil
}

func scaleVec3(v Vec3, s float64) Vec3 {
	return Vec3{v[0] * s, v[1] * s, v[2] * s}
}

func vec3Finite(v Vec3) bool {
	return isFinite(v[0]) && isFinite(v[1]) && isFinite(v[2])
}

func qeElementFromLabel(label string) (Element, bool) {
	if e, ok := ElementFromSymbol(label); ok {
		return e, true
	}
	trimmed := strings.TrimRight(label, "0123456789")
	if trimmed != "" && trimmed != label {
		if e, ok := ElementFromSymbol(trimmed); ok {
			return e, true
		}
	}
	if e := elementFromLabel(label); e != ElementUnknown {
		return e, true
	}
	return ElementUnknown, false
}

func makeQEAtom(id int, label string, pos Vec3, frac Fractional) Atom {
	elem, _ := qeElementFromLabel(label)
	return Atom{
		ID:                BaseCellAtomID(id),
		SourceSite:        SourceSiteID(id),
		SymmetryOperation: 0,
		Element:           elem,
		Label:             label,
		Position:          pos,
		Fractional:        frac,
		HasFractional:     true,
		Occupancy:         0,
		OccupancyKnown:    false,
	}
}

func qeConvertPosition(unit string, vals [3]float64, lat Lattice, alatBohr float64) (Vec3, Fractional, error) {
	if unit == "crystal" {
		frac := Fractional{vals[0], vals[1], vals[2]}
		pos := lat.FractionalToCartesian(frac)
		if !vec3Finite(pos) {
			return Vec3{}, Fractional{}, errors.New("non-finite Cartesian position from crystal coordinates")
		}
		return pos, frac, nil
	}
	var scale float64
	switch unit {
	case "alat":
		if !isFinite(alatBohr) || alatBohr <= 0 {
			return Vec3{}, Fractional{}, errors.New("alat is not available or not positive")
		}
		scale = alatBohr * qeBohrToAngstrom
	case "bohr":
		scale = qeBohrToAngstrom
	case "angstrom":
		scale = 1
	default:
		return Vec3{}, Fractional{}, fmt.Errorf("unsupported position unit %q", unit)
	}
	pos := Vec3{vals[0] * scale, vals[1] * scale, vals[2] * scale}
	if !vec3Finite(pos) {
		return Vec3{}, Fractional{}, errors.New("non-finite Cartesian position")
	}
	frac, err := lat.CartesianToFractional(pos)
	if err != nil {
		return Vec3{}, Fractional{}, err
	}
	if !isFinite(frac[0]) || !isFinite(frac[1]) || !isFinite(frac[2]) {
		return Vec3{}, Fractional{}, errors.New("non-finite fractional coordinates")
	}
	return pos, frac, nil
}

type qeSystemParams struct {
	ibrav     int
	ibravSet  bool
	ibravLine int
	ibravCol  int

	celldm    [6]float64
	celldmSet [6]bool
	celldmLn  [6]int
	celldmCl  [6]int

	a, b, c                      float64
	aSet, bSet, cSet             bool
	abcLine, abcCol              int
	cosAB, cosAC, cosBC          float64
	cosABSet, cosACSet, cosBCSet bool

	nat     int
	natSet  bool
	ntyp    int
	ntypSet bool

	line int
	col  int
}

func (s *qeSystemParams) anyCelldm() bool {
	for _, set := range s.celldmSet {
		if set {
			return true
		}
	}
	return false
}

func (s *qeSystemParams) anyABC() bool {
	return s.aSet || s.bSet || s.cSet || s.cosABSet || s.cosACSet || s.cosBCSet
}

func (s *qeSystemParams) effectiveCelldm() ([6]float64, error) {
	cd := s.celldm
	if !s.aSet {
		return cd, nil
	}
	if s.a <= 0 {
		return cd, errors.New("parameter A must be positive")
	}
	if (s.bSet && s.b <= 0) || (s.cSet && s.c <= 0) {
		return cd, errors.New("parameters B and C must be positive when specified")
	}
	for _, cv := range []float64{s.cosAB, s.cosAC, s.cosBC} {
		if math.Abs(cv) > 1 {
			return cd, errors.New("cosAB, cosAC, cosBC must satisfy |cos| <= 1")
		}
	}
	cd[0] = s.a / qeBohrToAngstrom
	cd[1], cd[2] = 0, 0
	if s.bSet {
		cd[1] = s.b / s.a
	}
	if s.cSet {
		cd[2] = s.c / s.a
	}
	cd[3], cd[4], cd[5] = 0, 0, 0
	switch s.ibrav {
	case 14, 0:
		cd[3], cd[4], cd[5] = s.cosBC, s.cosAC, s.cosAB
	case -12, -13:
		cd[4] = s.cosAC
	case 5, -5, 12, 13:
		cd[3] = s.cosAB
	}
	return cd, nil
}

func qeResolveCell(sys *qeSystemParams, cp *qeCellCardData, format string) (Lattice, float64, []Diagnostic, error) {
	if !sys.ibravSet || !qeSupportedIbrav(sys.ibrav) {
		return Lattice{}, 0, nil, parseErr(format, sys.line, sys.col, "missing or unsupported ibrav in &SYSTEM")
	}
	if sys.anyCelldm() && sys.anyABC() {
		return Lattice{}, 0, nil, parseErr(format, sys.abcLine, sys.abcCol, "do not specify both celldm and A,B,C,cosAB,cosAC,cosBC")
	}
	if (sys.bSet || sys.cSet || sys.cosABSet || sys.cosACSet || sys.cosBCSet) && !sys.aSet {
		return Lattice{}, 0, nil, parseErr(format, sys.abcLine, sys.abcCol, "A must be specified when B, C, or cosine parameters are given")
	}
	cd, err := sys.effectiveCelldm()
	if err != nil {
		return Lattice{}, 0, nil, parseErr(format, sys.abcLine, sys.abcCol, "invalid A,B,C,cos parameters: %v", err)
	}

	if sys.ibrav != 0 {
		if cp != nil {
			return Lattice{}, 0, nil, parseErr(format, cp.opt.line, cp.opt.col, "CELL_PARAMETERS must be absent when ibrav /= 0")
		}
		lat, err := qeBravaisLattice(sys.ibrav, cd)
		if err != nil {
			return Lattice{}, 0, nil, parseErr(format, sys.ibravLine, sys.ibravCol, "%v", err)
		}
		return lat, cd[0], nil, nil
	}

	if cp == nil {
		return Lattice{}, 0, nil, parseErr(format, sys.line, sys.col, "ibrav=0 requires a CELL_PARAMETERS card")
	}

	var vectorsAng [3]Vec3
	var alatBohr float64
	var diags []Diagnostic

	switch cp.opt.unit {
	case "bohr", "angstrom":
		if cd[0] != 0 || (sys.aSet && sys.a != 0) {
			return Lattice{}, 0, nil, parseErr(format, cp.opt.line, cp.opt.col, "lattice parameter specified twice: celldm(1) or A is not allowed with CELL_PARAMETERS (%s)", cp.opt.unit)
		}
		factor := 1.0
		if cp.opt.unit == "bohr" {
			factor = qeBohrToAngstrom
		}
		for i := 0; i < 3; i++ {
			vectorsAng[i] = Vec3{cp.rows[i][0] * factor, cp.rows[i][1] * factor, cp.rows[i][2] * factor}
		}
		v1Bohr := scaleVec3(vectorsAng[0], 1/qeBohrToAngstrom)
		alatBohr = norm3(v1Bohr)
	case "alat":
		switch {
		case cp.opt.hasAlatVal:
			alatBohr = cp.opt.alatVal
		case cd[0] != 0:
			alatBohr = cd[0]
		default:
			return Lattice{}, 0, nil, parseErr(format, cp.opt.line, cp.opt.col, "CELL_PARAMETERS (alat) requires celldm(1) or A in &SYSTEM")
		}
		for i := 0; i < 3; i++ {
			vectorsAng[i] = Vec3{
				cp.rows[i][0] * alatBohr * qeBohrToAngstrom,
				cp.rows[i][1] * alatBohr * qeBohrToAngstrom,
				cp.rows[i][2] * alatBohr * qeBohrToAngstrom,
			}
		}
	default:
		if cd[0] != 0 || (sys.aSet && sys.a != 0) {
			alatBohr = cd[0]
			if alatBohr == 0 {
				alatBohr = sys.a / qeBohrToAngstrom
			}
			for i := 0; i < 3; i++ {
				vectorsAng[i] = Vec3{
					cp.rows[i][0] * alatBohr * qeBohrToAngstrom,
					cp.rows[i][1] * alatBohr * qeBohrToAngstrom,
					cp.rows[i][2] * alatBohr * qeBohrToAngstrom,
				}
			}
			diags = append(diags, Diagnostic{
				Kind:    DiagnosticQEUnitDefault,
				Message: "CELL_PARAMETERS has no unit option; interpreted as (alat) per Quantum ESPRESSO rules",
				Line:    cp.opt.line,
				Column:  cp.opt.col,
			})
		} else {
			for i := 0; i < 3; i++ {
				vectorsAng[i] = Vec3{
					cp.rows[i][0] * qeBohrToAngstrom,
					cp.rows[i][1] * qeBohrToAngstrom,
					cp.rows[i][2] * qeBohrToAngstrom,
				}
			}
			alatBohr = norm3(scaleVec3(vectorsAng[0], 1/qeBohrToAngstrom))
			diags = append(diags, Diagnostic{
				Kind:    DiagnosticQEUnitDefault,
				Message: "CELL_PARAMETERS has no unit option and no alat; interpreted as (bohr) per Quantum ESPRESSO rules",
				Line:    cp.opt.line,
				Column:  cp.opt.col,
			})
		}
	}

	lat := Lattice{
		A:        vectorsAng[0],
		B:        vectorsAng[1],
		C:        vectorsAng[2],
		Periodic: [3]bool{true, true, true},
	}
	if _, err := computeReciprocalMetrics(lat); err != nil || !isFinite(alatBohr) || alatBohr <= 0 {
		return Lattice{}, 0, nil, parseErr(format, cp.opt.line, cp.opt.col, "degenerate or non-finite CELL_PARAMETERS lattice")
	}
	return lat, alatBohr, diags, nil
}
