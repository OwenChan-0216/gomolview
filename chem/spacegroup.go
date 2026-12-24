package chem

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var errUnrecognizedHMSymbol = errors.New("unrecognized Hermann-Mauguin symbol")

const standardSpaceGroupProvenance = "spglib v2.6.0 operation tables (BSD-3-Clause), standard conventional settings cross-checked with Seto's ITA Sub No. 1 table"

type standardSpaceGroupIndex struct {
	byIT              map[int]*standardSpaceGroupRecord
	byHM              map[string]*standardSpaceGroupRecord
	byHall            map[string]*standardSpaceGroupRecord
	nonStandardHM     map[string]bool
	nonStandardByHall map[string]bool
}

var spaceGroupIndex = buildStandardSpaceGroupIndex()

func buildStandardSpaceGroupIndex() standardSpaceGroupIndex {
	idx := standardSpaceGroupIndex{
		byIT:              make(map[int]*standardSpaceGroupRecord, len(standardSpaceGroups)),
		byHM:              make(map[string]*standardSpaceGroupRecord, 2*len(standardSpaceGroups)),
		byHall:            make(map[string]*standardSpaceGroupRecord, len(standardSpaceGroups)),
		nonStandardHM:     make(map[string]bool, len(nonStandardHMSymbols)),
		nonStandardByHall: make(map[string]bool, len(nonStandardHallSymbols)),
	}
	for i := range standardSpaceGroups {
		rec := &standardSpaceGroups[i]
		idx.byIT[rec.itNumber] = rec
		idx.byHM[normalizeSpaceGroupHMSymbol(rec.shortHM)] = rec
		idx.byHM[normalizeSpaceGroupHMSymbol(rec.fullHM)] = rec
		idx.byHall[strings.Join(strings.Fields(rec.hallSymbol), " ")] = rec
	}
	for _, k := range nonStandardHMSymbols {
		if _, isStd := idx.byHM[k]; !isStd {
			idx.nonStandardHM[k] = true
		}
	}
	for _, h := range nonStandardHallSymbols {
		key := strings.Join(strings.Fields(h), " ")
		if _, isStd := idx.byHall[key]; !isStd {
			idx.nonStandardByHall[key] = true
		}
	}
	return idx
}

func normalizeSpaceGroupHMSymbol(s string) string {
	runes := []rune(strings.ToLower(strings.TrimSpace(s)))
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case ' ', '\t', '_':
			continue
		case '−', '–':
			r = '-'
		case '¯', '‾':
			if i+1 < len(runes) {
				out = append(out, '-', runes[i+1])
				i++
			}
			continue
		case '\u0305':
			if len(out) > 0 {
				prev := out[len(out)-1]
				out[len(out)-1] = '-'
				out = append(out, prev)
			}
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func (idx standardSpaceGroupIndex) lookupHM(raw string) (*standardSpaceGroupRecord, error) {
	key := normalizeSpaceGroupHMSymbol(raw)
	if key == "" {
		return nil, fmt.Errorf("empty Hermann-Mauguin symbol %q", raw)
	}
	if strings.ContainsAny(key, ":()[]") {
		return nil, fmt.Errorf("space-group setting %q carries an explicit setting/origin qualifier; only the 230 standard conventional settings are supported without explicit operations", raw)
	}
	if rec, ok := idx.byHM[key]; ok {
		return rec, nil
	}
	if idx.nonStandardHM[key] {
		return nil, fmt.Errorf("non-standard Hermann-Mauguin setting %q: only the 230 standard conventional settings are supported without explicit operations (supply explicit symmetry operations for non-standard settings)", raw)
	}
	return nil, fmt.Errorf("%w %q", errUnrecognizedHMSymbol, raw)
}

func (idx standardSpaceGroupIndex) lookupHall(raw string) (*standardSpaceGroupRecord, error) {
	key := strings.Join(strings.Fields(raw), " ")
	if key == "" {
		return nil, fmt.Errorf("empty Hall symbol %q", raw)
	}
	if rec, ok := idx.byHall[key]; ok {
		return rec, nil
	}
	if idx.nonStandardByHall[key] {
		return nil, fmt.Errorf("non-standard Hall setting %q: only the 230 standard Hall settings are supported without explicit operations", raw)
	}
	return nil, fmt.Errorf("unrecognized Hall space-group symbol %q (not one of the 530 IT settings); supply explicit symmetry operations to use it", raw)
}

type cifSymmetryResolution struct {
	ops              []symOp
	implicitIdentity bool
	diagnostics      []Diagnostic
}

func resolveCIFSymmetry(block *cifBlock, lat Lattice) (cifSymmetryResolution, error) {
	ops, explicitFound, tag, line, col, err := explicitCIFSymmetryOps(block)
	if err != nil {
		return cifSymmetryResolution{}, err
	}
	if explicitFound {
		return cifSymmetryResolution{
			ops: ops,
			diagnostics: []Diagnostic{{
				Kind:    DiagnosticSymmetrySource,
				Message: fmt.Sprintf("using %d explicit symmetry operations from %s (space-group setting fallback not used)", len(ops), tag),
				Line:    line,
				Column:  col,
			}},
		}, nil
	}

	type identifier struct {
		rec  *standardSpaceGroupRecord
		tag  string
		line int
		col  int
	}
	var found []identifier
	var unknownHM []cifValue

	for _, hmTag := range []string{"_space_group_name_h-m_alt", "_symmetry_space_group_name_h-m"} {
		v, ok := block.scalars[hmTag]
		if !ok || v.missing {
			continue
		}
		rec, lerr := spaceGroupIndex.lookupHM(v.text)
		if lerr != nil {
			if errors.Is(lerr, errUnrecognizedHMSymbol) {
				unknownHM = append(unknownHM, v)
				continue
			}
			return cifSymmetryResolution{}, parseErr("CIF", v.line, v.col, "%v", lerr)
		}
		found = append(found, identifier{rec: rec, tag: hmTag, line: v.line, col: v.col})
	}
	if v, ok := block.scalars["_space_group_name_hall"]; ok && !v.missing {
		rec, lerr := spaceGroupIndex.lookupHall(v.text)
		if lerr != nil {
			return cifSymmetryResolution{}, parseErr("CIF", v.line, v.col, "%v", lerr)
		}
		found = append(found, identifier{rec: rec, tag: "_space_group_name_hall", line: v.line, col: v.col})
	}
	for _, itTag := range []string{"_space_group_it_number", "_symmetry_int_tables_number"} {
		v, ok := block.scalars[itTag]
		if !ok || v.missing {
			continue
		}
		f, nerr := parseCIFNumber(v.text)
		if nerr != nil || f < 1 || f > 230 || math.Trunc(f) != f {
			return cifSymmetryResolution{}, parseErr("CIF", v.line, v.col, "invalid %s value %q: expected integer in 1..230", itTag, v.text)
		}
		it := int(f)
		rec := spaceGroupIndex.byIT[it]
		found = append(found, identifier{rec: rec, tag: itTag, line: v.line, col: v.col})
	}

	if len(unknownHM) > 0 {
		if len(found) > 0 {
			v := unknownHM[0]
			return cifSymmetryResolution{}, parseErr("CIF", v.line, v.col,
				"unrecognized space-group symbol %q conflicts with standard space-group identifier %s", v.text, found[0].tag)
		}
		v := unknownHM[0]
		return cifSymmetryResolution{
			ops:              []symOp{identitySymOp()},
			implicitIdentity: true,
			diagnostics: []Diagnostic{{
				Kind: DiagnosticSymmetrySource,
				Message: fmt.Sprintf("space-group symbol %q was not recognized as a standard or catalogued non-standard H-M setting; assumed P1 identity without symmetry expansion (no symmetry guessed)",
					v.text),
				Line:   v.line,
				Column: v.col,
			}},
		}, nil
	}

	if len(found) == 0 {
		return cifSymmetryResolution{
			ops:              []symOp{identitySymOp()},
			implicitIdentity: true,
			diagnostics: []Diagnostic{{
				Kind:    DiagnosticSymmetrySource,
				Message: "no explicit symmetry operations or space-group symbol supplied; assumed P1 identity (SymmetryOperation=0)",
				Line:    block.line,
				Column:  block.col,
			}},
		}, nil
	}

	chosen := found[0]
	for _, other := range found[1:] {
		if other.rec.hallNumber != chosen.rec.hallNumber {
			return cifSymmetryResolution{}, parseErr("CIF", other.line, other.col,
				"conflicting space-group identifiers: %s resolves to %s (IT %d, Hall %d) but earlier %s resolves to %s (IT %d, Hall %d)",
				other.tag, other.rec.shortHM, other.rec.itNumber, other.rec.hallNumber,
				chosen.tag, chosen.rec.shortHM, chosen.rec.itNumber, chosen.rec.hallNumber)
		}
	}

	if err := checkStandardSettingLattice(chosen.rec, lat); err != nil {
		return cifSymmetryResolution{}, parseErr("CIF", chosen.line, chosen.col, "%v", err)
	}

	exprs := strings.Split(chosen.rec.ops, ";")
	ops = make([]symOp, 0, len(exprs))
	for _, expr := range exprs {
		op, perr := parseSymmetryOperation(expr, chosen.line, chosen.col)
		if perr != nil {
			return cifSymmetryResolution{}, parseErr("CIF", chosen.line, chosen.col,
				"internal standard space-group table error for %s: %v", chosen.rec.shortHM, perr)
		}
		ops = append(ops, op)
	}

	return cifSymmetryResolution{
		ops: ops,
		diagnostics: []Diagnostic{{
			Kind: DiagnosticSymmetrySource,
			Message: fmt.Sprintf("no explicit symmetry operations supplied; assumed standard conventional setting %s (IT %d, Hall %d %q) from %s via explicit operation-table fallback (%s)",
				chosen.rec.shortHM, chosen.rec.itNumber, chosen.rec.hallNumber, chosen.rec.hallSymbol, chosen.tag, standardSpaceGroupProvenance),
			Line:   chosen.line,
			Column: chosen.col,
		}},
	}, nil
}

func explicitCIFSymmetryOps(block *cifBlock) ([]symOp, bool, string, int, int, error) {
	candidates := []string{"_space_group_symop_operation_xyz", "_symmetry_equiv_pos_as_xyz"}
	for _, tag := range candidates {
		if v, ok := block.scalars[tag]; ok && !v.missing {
			op, err := parseSymmetryOperation(v.text, v.line, v.col)
			if err != nil {
				return nil, false, "", 0, 0, err
			}
			return []symOp{op}, true, tag, v.line, v.col, nil
		}
		for i := range block.loops {
			lp := &block.loops[i]
			ci := lp.colIndex(tag)
			if ci < 0 {
				continue
			}
			rows := lp.rows()
			if rows == 0 {
				return nil, false, "", 0, 0, parseErr("CIF", lp.line, lp.col, "symmetry operation loop for %s is empty", tag)
			}
			ops := make([]symOp, 0, rows)
			firstVal := lp.values[ci]
			for r := 0; r < rows; r++ {
				val := lp.values[r*len(lp.tags)+ci]
				if val.missing {
					return nil, false, "", 0, 0, parseErr("CIF", val.line, val.col, "missing symmetry operation in column %s", tag)
				}
				op, err := parseSymmetryOperation(val.text, val.line, val.col)
				if err != nil {
					return nil, false, "", 0, 0, err
				}
				ops = append(ops, op)
			}
			return ops, true, tag, firstVal.line, firstVal.col, nil
		}
	}
	return nil, false, "", 0, 0, nil
}

func checkStandardSettingLattice(rec *standardSpaceGroupRecord, lat Lattice) error {
	alpha, beta, gamma := latticeAnglesDegrees(lat)
	const tolDeg = 0.5
	if rec.itNumber >= 3 && rec.itNumber <= 15 {
		if math.Abs(alpha-90) > tolDeg || math.Abs(gamma-90) > tolDeg {
			return fmt.Errorf("space group %s is a standard setting with unique axis b (alpha and gamma near 90 deg), but cell angles are (%.4f, %.4f, %.4f); non-standard axis settings require explicit symmetry operations",
				rec.shortHM, alpha, beta, gamma)
		}
	}
	switch rec.itNumber {
	case 146, 148, 155, 160, 161, 166, 167:
		if math.Abs(alpha-90) > tolDeg || math.Abs(beta-90) > tolDeg || math.Abs(gamma-120) > tolDeg {
			return fmt.Errorf("space group %s is the standard hexagonal-axis setting (alpha=beta near 90, gamma near 120 deg), but cell angles are (%.4f, %.4f, %.4f); rhombohedral-axis or other non-standard settings require explicit symmetry operations",
				rec.shortHM, alpha, beta, gamma)
		}
	}
	return nil
}

func latticeAnglesDegrees(lat Lattice) (alpha, beta, gamma float64) {
	cosAngle := func(u, v Vec3) float64 {
		den := norm3(u) * norm3(v)
		if den == 0 {
			return 1
		}
		c := dot3(u, v) / den
		return math.Acos(math.Max(-1, math.Min(1, c))) * 180 / math.Pi
	}
	return cosAngle(lat.B, lat.C), cosAngle(lat.A, lat.C), cosAngle(lat.A, lat.B)
}
