package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// ParseQEOutput extracts the structure from the last complete Begin/End final
// coordinates block of a bounded Quantum ESPRESSO pw.x standard output stream
// (pw.out). It honors ctx cancellation and enforces limits: MaxBytes bounds
// total bytes read, MaxAtoms bounds atom rows (checked before growing atom
// storage), exceeded budgets return a *LimitError, and malformed geometry or
// missing/incomplete final coordinates return a *ParseError with Format
// "QEOUT" and 1-based line and byte column.
//
// Behavior and unit conventions:
//   - Only complete "Begin final coordinates" ... "End final coordinates"
//     blocks are candidates; an unterminated trailing Begin block is ignored
//     when an earlier complete block exists. If no complete block exists
//     (including empty input or truncated final output), an error is returned.
//     The selected block's rows and numbers must parse cleanly and, when
//     "number of atoms/cell" is present in the run header, match that count.
//   - CELL_PARAMETERS inside the block may use (alat=val) (values scaled by the
//     Bohr value val), (alat) (scaled by the preceding lattice parameter
//     (alat)), (bohr), or (angstrom); non-degeneracy is required. CELL_PARAMETERS
//     must precede ATOMIC_POSITIONS and each appears at most once.
//   - When CELL_PARAMETERS is absent from the final block (typical for fixed-
//     cell relax/scf output), the lattice is inherited from the most recent
//     complete "crystal axes: (cart. coord. in units of alat)" block scaled by
//     the most recent "lattice parameter (alat)" in Bohr, and a Diagnostic with
//     Kind=DiagnosticQELatticeInherited is recorded. If neither source exists,
//     the parse fails rather than guessing a cell.
//   - ATOMIC_POSITIONS units (alat), (bohr), (angstrom), (crystal) follow
//     output_tau semantics: ATOMIC_POSITIONS (alat) values are Cartesian
//     multiples of alat in Bohr (using the CELL_PARAMETERS alat= value when
//     present, otherwise the preceding lattice parameter (alat)), and (bohr)
//     and (angstrom) scale by 0.529177210903 and 1 to Angstrom. Crystal
//     positions map through the resolved lattice. Both Position and Fractional
//     are populated with HasFractional=true.
//   - Atom labels resolve to elements like ParseQE; IDs and SourceSite are dense
//     0-based indices, Bonds is empty, and SymmetryOperation is 0.
func ParseQEOutput(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
	if ctx == nil {
		return nil, errors.New("chem: nil context")
	}
	if r == nil {
		return nil, errors.New("chem: nil reader")
	}
	lim, err := resolveLimits(limits)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	const format = "QEOUT"
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	sc := &qeInScanner{
		lr:       &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: format},
		ctx:      ctx,
		format:   format,
		maxBytes: lim.MaxBytes,
	}

	var curAlatBohr float64
	var hasAlat bool
	var lastAxes Lattice
	var hasAxes bool
	var axesLine int
	axesPending := false
	axesCount := 0
	axesStartLine := 0
	var axesVals [3]Vec3
	lastNat := 0

	inBlock := false
	maxBlockLines := lim.MaxAtoms + 32
	var curLines []qeOutLine
	curNonBlank := 0
	curBeginLine := 0
	var curAlatAtBegin float64
	var curHasAlatAtBegin bool
	var curAxesAtBegin Lattice
	var curHasAxesAtBegin bool
	var curAxesLineAtBegin int
	var curNatAtBegin int

	var bestLines []qeOutLine
	bestBeginLine := 0
	bestAlatBohr := 0.0
	bestHasAlat := false
	bestAxes := Lattice{}
	bestHasAxes := false
	bestAxesLine := 0
	bestNat := 0
	haveBest := false

	for {
		raw, ln, err := sc.nextRaw()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if ln == 1 {
			raw = strings.TrimPrefix(raw, "\ufeff")
		}
		trim := strings.TrimSpace(raw)

		if trim == "Begin final coordinates" {
			inBlock = true
			curLines = nil
			curNonBlank = 0
			curBeginLine = ln
			curAlatAtBegin, curHasAlatAtBegin = curAlatBohr, hasAlat
			curAxesAtBegin, curHasAxesAtBegin = lastAxes, hasAxes
			curAxesLineAtBegin = axesLine
			curNatAtBegin = lastNat
			axesPending = false
			continue
		}
		if trim == "End final coordinates" {
			if inBlock {
				bestLines = curLines
				bestBeginLine = curBeginLine
				bestAlatBohr, bestHasAlat = curAlatAtBegin, curHasAlatAtBegin
				bestAxes, bestHasAxes = curAxesAtBegin, curHasAxesAtBegin
				bestAxesLine = curAxesLineAtBegin
				bestNat = curNatAtBegin
				haveBest = true
				inBlock = false
				curLines = nil
			}
			continue
		}
		if inBlock {
			if trim == "" {
				continue
			}
			curNonBlank++
			if curNonBlank > maxBlockLines {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(curNonBlank))
			}
			curLines = append(curLines, qeOutLine{text: raw, num: ln})
			continue
		}

		lower := strings.ToLower(trim)
		if axesPending {
			idx, v, ok := parseQEOutputAxisLine(raw)
			if !ok || idx != axesCount+1 {
				axesPending = false
			} else {
				axesVals[axesCount] = v
				axesCount++
				if axesCount == 3 {
					axesPending = false
					if hasAlat {
						s := curAlatBohr * qeBohrToAngstrom
						lat := Lattice{
							A:        scaleVec3(axesVals[0], s),
							B:        scaleVec3(axesVals[1], s),
							C:        scaleVec3(axesVals[2], s),
							Periodic: [3]bool{true, true, true},
						}
						if vec3Finite(lat.A) && vec3Finite(lat.B) && vec3Finite(lat.C) {
							if _, err := computeReciprocalMetrics(lat); err == nil {
								lastAxes = lat
								hasAxes = true
								axesLine = axesStartLine
							}
						}
					}
				}
				continue
			}
		}

		switch {
		case strings.HasPrefix(lower, "lattice parameter (alat)"):
			if v, ok := parseQEFloatAfterEquals(raw); ok && v > 0 {
				curAlatBohr = v
				hasAlat = true
			}
		case strings.HasPrefix(lower, "crystal axes:"):
			axesPending = true
			axesCount = 0
			axesStartLine = ln
		case strings.HasPrefix(lower, "number of atoms/cell"):
			if n, ok := parseQEIntAfterEquals(raw); ok && n > 0 && n < int64(1<<31) {
				lastNat = int(n)
			}
		}
	}

	if !haveBest {
		return nil, parseErr(format, 0, 0, "no complete Begin final coordinates ... End final coordinates block found")
	}

	return buildQEFinalStructure(ctx, bestLines, bestBeginLine, bestAlatBohr, bestHasAlat, bestAxes, bestHasAxes, bestAxesLine, bestNat, lim)
}

type qeOutLine struct {
	text string
	num  int
}

func parseQEFloatAfterEquals(line string) (float64, bool) {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return 0, false
	}
	fields := strings.Fields(line[eq+1:])
	if len(fields) == 0 {
		return 0, false
	}
	v, err := parseQEReal(fields[0])
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseQEIntAfterEquals(line string) (int64, bool) {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return 0, false
	}
	fields := strings.Fields(line[eq+1:])
	if len(fields) == 0 {
		return 0, false
	}
	v, err := parseQEInt64(fields[0])
	if err != nil {
		return 0, false
	}
	return v, true
}

func parseQEOutputAxisLine(line string) (int, Vec3, bool) {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return 0, Vec3{}, false
	}
	before := strings.ToLower(strings.ReplaceAll(line[:eq], " ", ""))
	before = strings.ReplaceAll(before, "\t", "")
	if len(before) != 4 || before[0] != 'a' || before[1] != '(' || before[3] != ')' || before[2] < '1' || before[2] > '3' {
		return 0, Vec3{}, false
	}
	rest := strings.TrimSpace(line[eq+1:])
	if len(rest) < 2 || rest[0] != '(' {
		return 0, Vec3{}, false
	}
	closeIdx := strings.IndexByte(rest, ')')
	if closeIdx < 0 {
		return 0, Vec3{}, false
	}
	parts := strings.Split(rest[1:closeIdx], ",")
	if len(parts) != 3 {
		return 0, Vec3{}, false
	}
	var v Vec3
	for i := 0; i < 3; i++ {
		f, err := parseQEReal(strings.TrimSpace(parts[i]))
		if err != nil {
			return 0, Vec3{}, false
		}
		v[i] = f
	}
	return int(before[2] - '0'), v, true
}

func buildQEFinalStructure(
	ctx context.Context,
	lines []qeOutLine,
	beginLine int,
	ctxAlatBohr float64,
	hasCtxAlat bool,
	inheritedLat Lattice,
	hasInheritedLat bool,
	inheritedLine int,
	natHint int,
	lim Limits,
) (*Structure, error) {
	const format = "QEOUT"
	var cp *qeCellCardData
	posSeen := false
	var posOpt qeUnitOption
	var rawAtoms []qeRawAtom
	var diags []Diagnostic

	for i := 0; i < len(lines); i++ {
		l := lines[i]
		kw := qeCardKeyword(l.text)
		if posSeen {
			fields := strings.Fields(l.text)
			if len(fields) < 4 {
				return nil, parseErr(format, l.num, 1, "atom row in final coordinates requires label and 3 coordinates, got %d fields", len(fields))
			}
			label := fields[0]
			if _, ok := qeElementFromLabel(label); !ok {
				return nil, parseErr(format, l.num, fieldColumn(l.text, 0), "cannot determine chemical element from atom label %q", label)
			}
			if len(rawAtoms)+1 > lim.MaxAtoms {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(len(rawAtoms)+1))
			}
			if uint64(len(rawAtoms))+1 > math.MaxUint32 {
				return nil, limitErr("MaxAtoms", math.MaxUint32, int64(len(rawAtoms))+1)
			}
			ra := qeRawAtom{label: label, line: l.num, col: fieldColumn(l.text, 0), exprCol: [3]int{fieldColumn(l.text, 1), fieldColumn(l.text, 2), fieldColumn(l.text, 3)}}
			for c := 0; c < 3; c++ {
				v, err := parseQEReal(fields[c+1])
				if err != nil {
					return nil, parseErr(format, l.num, ra.exprCol[c], "invalid coordinate %q in final ATOMIC_POSITIONS", fields[c+1])
				}
				ra.vals[c] = v
			}
			rawAtoms = append(rawAtoms, ra)
			continue
		}

		switch kw {
		case "CELL_PARAMETERS":
			if cp != nil {
				return nil, parseErr(format, l.num, 1, "duplicate CELL_PARAMETERS in final coordinates block")
			}
			opt, err := parseQECardUnit(l.text, l.num, format, "alat", "bohr", "angstrom")
			if err != nil {
				return nil, err
			}
			cd := &qeCellCardData{opt: opt}
			for r := 0; r < 3; r++ {
				i++
				if i >= len(lines) {
					return nil, parseErr(format, l.num, 1, "incomplete CELL_PARAMETERS in final coordinates block")
				}
				rl := lines[i]
				fields := strings.Fields(rl.text)
				if len(fields) < 3 {
					return nil, parseErr(format, rl.num, 1, "CELL_PARAMETERS vector row requires 3 numbers, got %d fields", len(fields))
				}
				for c := 0; c < 3; c++ {
					v, err := parseQEReal(fields[c])
					if err != nil {
						return nil, parseErr(format, rl.num, fieldColumn(rl.text, c), "invalid CELL_PARAMETERS value %q", fields[c])
					}
					cd.rows[r][c] = v
				}
			}
			cp = cd
		case "ATOMIC_POSITIONS":
			opt, err := parseQECardUnit(l.text, l.num, format, "alat", "bohr", "angstrom", "crystal")
			if err != nil {
				return nil, err
			}
			if opt.hasAlatVal {
				return nil, parseErr(format, l.num, opt.col, "ATOMIC_POSITIONS in output must not use alat=value")
			}
			posSeen = true
			posOpt = opt
		default:
			// Volume, density, and similar informational lines precede the coordinates.
		}
	}

	if !posSeen {
		return nil, parseErr(format, beginLine, 1, "complete final coordinates block does not contain ATOMIC_POSITIONS")
	}
	if len(rawAtoms) == 0 {
		return nil, parseErr(format, beginLine, 1, "final coordinates block contains no atoms")
	}
	if natHint > 0 && len(rawAtoms) != natHint {
		return nil, parseErr(format, beginLine, 1, "final coordinates block has %d atoms, expected number of atoms/cell = %d", len(rawAtoms), natHint)
	}

	if posOpt.unit == "none" {
		posOpt.unit = "alat"
		diags = append(diags, Diagnostic{
			Kind:    DiagnosticQEUnitDefault,
			Message: "ATOMIC_POSITIONS in final coordinates has no unit option; interpreted as (alat)",
			Line:    posOpt.line,
			Column:  posOpt.col,
		})
	}

	var lat Lattice
	alatForPos := 0.0
	if hasCtxAlat {
		alatForPos = ctxAlatBohr
	}
	if cp != nil {
		switch cp.opt.unit {
		case "bohr", "angstrom":
			factor := 1.0
			if cp.opt.unit == "bohr" {
				factor = qeBohrToAngstrom
			}
			lat = Lattice{
				A:        Vec3{cp.rows[0][0] * factor, cp.rows[0][1] * factor, cp.rows[0][2] * factor},
				B:        Vec3{cp.rows[1][0] * factor, cp.rows[1][1] * factor, cp.rows[1][2] * factor},
				C:        Vec3{cp.rows[2][0] * factor, cp.rows[2][1] * factor, cp.rows[2][2] * factor},
				Periodic: [3]bool{true, true, true},
			}
		case "alat":
			if cp.opt.hasAlatVal {
				alatForPos = cp.opt.alatVal
			} else if hasCtxAlat {
				alatForPos = ctxAlatBohr
			} else {
				return nil, parseErr(format, cp.opt.line, cp.opt.col, "CELL_PARAMETERS (alat) in final coordinates lacks an alat value and preceding lattice parameter")
			}
			lat = Lattice{
				A:        Vec3{cp.rows[0][0] * alatForPos * qeBohrToAngstrom, cp.rows[0][1] * alatForPos * qeBohrToAngstrom, cp.rows[0][2] * alatForPos * qeBohrToAngstrom},
				B:        Vec3{cp.rows[1][0] * alatForPos * qeBohrToAngstrom, cp.rows[1][1] * alatForPos * qeBohrToAngstrom, cp.rows[1][2] * alatForPos * qeBohrToAngstrom},
				C:        Vec3{cp.rows[2][0] * alatForPos * qeBohrToAngstrom, cp.rows[2][1] * alatForPos * qeBohrToAngstrom, cp.rows[2][2] * alatForPos * qeBohrToAngstrom},
				Periodic: [3]bool{true, true, true},
			}
		default:
			if hasCtxAlat {
				alatForPos = ctxAlatBohr
				lat = Lattice{
					A:        Vec3{cp.rows[0][0] * alatForPos * qeBohrToAngstrom, cp.rows[0][1] * alatForPos * qeBohrToAngstrom, cp.rows[0][2] * alatForPos * qeBohrToAngstrom},
					B:        Vec3{cp.rows[1][0] * alatForPos * qeBohrToAngstrom, cp.rows[1][1] * alatForPos * qeBohrToAngstrom, cp.rows[1][2] * alatForPos * qeBohrToAngstrom},
					C:        Vec3{cp.rows[2][0] * alatForPos * qeBohrToAngstrom, cp.rows[2][1] * alatForPos * qeBohrToAngstrom, cp.rows[2][2] * alatForPos * qeBohrToAngstrom},
					Periodic: [3]bool{true, true, true},
				}
			} else {
				lat = Lattice{
					A:        Vec3{cp.rows[0][0] * qeBohrToAngstrom, cp.rows[0][1] * qeBohrToAngstrom, cp.rows[0][2] * qeBohrToAngstrom},
					B:        Vec3{cp.rows[1][0] * qeBohrToAngstrom, cp.rows[1][1] * qeBohrToAngstrom, cp.rows[1][2] * qeBohrToAngstrom},
					C:        Vec3{cp.rows[2][0] * qeBohrToAngstrom, cp.rows[2][1] * qeBohrToAngstrom, cp.rows[2][2] * qeBohrToAngstrom},
					Periodic: [3]bool{true, true, true},
				}
			}
			diags = append(diags, Diagnostic{
				Kind:    DiagnosticQEUnitDefault,
				Message: "CELL_PARAMETERS in final coordinates has no unit option; applied default scaling",
				Line:    cp.opt.line,
				Column:  cp.opt.col,
			})
		}
		if _, err := computeReciprocalMetrics(lat); err != nil {
			return nil, parseErr(format, cp.opt.line, cp.opt.col, "degenerate CELL_PARAMETERS lattice in final coordinates: %v", err)
		}
	} else {
		if !hasInheritedLat {
			return nil, parseErr(format, beginLine, 1, "final coordinates block omits CELL_PARAMETERS and no earlier crystal axes lattice is available to inherit")
		}
		lat = inheritedLat
		if hasCtxAlat {
			alatForPos = ctxAlatBohr
		}
		diags = append(diags, Diagnostic{
			Kind: DiagnosticQELatticeInherited,
			Message: fmt.Sprintf("inherited lattice from crystal axes at line %d because final coordinates block (line %d) omits CELL_PARAMETERS",
				inheritedLine, beginLine),
			Line:   inheritedLine,
			Column: 1,
		})
	}

	atoms := make([]Atom, 0, len(rawAtoms))
	for i, ra := range rawAtoms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pos, frac, err := qeConvertPosition(posOpt.unit, ra.vals, lat, alatForPos)
		if err != nil {
			return nil, parseErr(format, ra.line, ra.exprCol[0], "cannot convert final position of %s: %v", ra.label, err)
		}
		atoms = append(atoms, makeQEAtom(i, ra.label, pos, frac))
	}

	latCopy := lat
	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       nil,
		Cell:        &latCopy,
		Diagnostics: diags,
	}, nil
}
