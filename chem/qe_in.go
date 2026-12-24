package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"strings"
)

// ParseQE parses a bounded Quantum ESPRESSO pw.x input file (pw.in) from r. It
// honors ctx cancellation and enforces limits before allocating atom storage;
// zero fields in limits select DefaultLimits, negative fields return an error,
// exceeded MaxBytes or MaxAtoms budgets return a *LimitError, and malformed
// syntax or values return a *ParseError with Format "QE" and 1-based line and
// byte column.
//
// Supported pw.in subset (Quantum ESPRESSO official conventions):
//   - Fortran namelists (&CONTROL, &SYSTEM, &ELECTRONS, &IONS, &CELL, etc.) with
//     case-insensitive names and keys, comma or whitespace separators, single-
//     or double-quoted strings (doubled quote escapes), subscripted keys such as
//     celldm(1), and termination by '/' or '&END'. Namelists must precede cards
//     and each namelist name may occur only once. '!' starts a comment outside
//     quotes and blank or '#' comment lines are skipped.
//   - &SYSTEM geometry parameters: ibrav (required; all official Bravais indices
//     1, 2, 3, -3, 4, 5, -5, 6, 7, 8, 9, -9, 91, 10, 11, 12, -12, 13, -13, 14,
//     and 0), celldm(1..6) in Bohr, or A, B, C in Angstrom with cosAB, cosAC,
//     cosBC (mixing celldm and A/cos sets is rejected). nat and ntyp must be
//     positive integers; nat must not exceed MaxAtoms or uint32. Nonzero
//     space_group symmetry expansion is not supported and is rejected.
//   - Lattice generation matches Modules/latgen.f90 and cell_base_init with
//     Bohr-to-Angstrom factor 0.529177210903 (NIST 2018): for ibrav /= 0,
//     CELL_PARAMETERS is forbidden; for ibrav = 0, CELL_PARAMETERS is required.
//     CELL_PARAMETERS units are (alat), (bohr), or (angstrom), case-insensitive,
//     with or without parentheses. Explicit (alat) scales vectors by celldm(1)
//     (Bohr) or A/bohr (or an explicit alat=value). (bohr)/(angstrom) reject a
//     nonzero celldm(1)/A. Omitted unit is a deprecated QE fallback: alat when
//     celldm(1) or A is nonzero, otherwise bohr, reported with a
//     DiagnosticQEUnitDefault diagnostic. alat for ATOMIC_POSITIONS (alat) is
//     celldm(1), else A/bohr, else |v1| in Bohr for ibrav=0. Lattice vectors are
//     stored in Angstrom with all three directions periodic and must be
//     non-degenerate. Cartesian vectors are rows v1, v2, v3.
//   - ATOMIC_SPECIES is required, reads ntyp rows of label, mass, pseudofile,
//     and must precede ATOMIC_POSITIONS (matching QE card order); labels must
//     be unique. ATOMIC_POSITIONS units are alat (default when omitted), bohr,
//     angstrom, or crystal; crystal_sg is rejected. Exactly nat atom rows with
//     4 columns (label x y z) or 7 columns (plus three integer if_pos flags)
//     are required, and each label must be a declared species. Coordinates
//     support QE's restricted algebraic expressions (no spaces, no leading
//     '+', + - * / ^, parentheses, decimal/d-exponent numbers; 1/2 = 0.5).
//     Non-crystal positions are converted to Angstrom and given computed
//     fractional coordinates; crystal positions set Fractional directly.
//   - Other QE cards (K_POINTS, ATOMIC_FORCES, HUBBARD, OCCUPATIONS, etc.) are
//     ignored line-by-line as in QE's card reader. Species labels resolve to
//     elements by exact symbol, stripping trailing digits (e.g. Si1 -> Si), or
//     standard label-prefix inference; unresolvable labels are errors.
//   - Returned atoms have dense 0-based ID and SourceSite, SymmetryOperation 0,
//     OccupancyKnown=false, and Bonds is empty. Use InferBonds for bonds.
func ParseQE(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	const format = "QE"
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	sc := &qeInScanner{
		lr:       &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: format},
		ctx:      ctx,
		format:   format,
		maxBytes: lim.MaxBytes,
	}

	var sys qeSystemParams
	sysSeen := false
	seenNML := make(map[string]bool)
	seenCards := make(map[string]int)
	var cpData *qeCellCardData
	speciesSet := make(map[string]bool)
	var rawAtoms []qeRawAtom
	posUnit := ""
	cardsStarted := false
	var diags []Diagnostic

	for {
		cleaned, ln, err := sc.nextContent()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		trimmed := strings.TrimSpace(cleaned)
		if strings.HasPrefix(trimmed, "&") {
			if cardsStarted {
				return nil, parseErr(format, ln, 1, "namelist must appear before cards in pw.in")
			}
			name, ampIdx, err := parseQENamelistHeader(cleaned, ln, format)
			if err != nil {
				return nil, err
			}
			if seenNML[name] {
				return nil, parseErr(format, ln, ampIdx+1, "duplicate namelist &%s", name)
			}
			seenNML[name] = true

			nmlLines := []qeNamelistLine{{text: cleaned[:ampIdx] + " " + cleaned[ampIdx+1:], num: ln}}
			closed := hasQENamelistEnd(cleaned)
			for !closed {
				nlClean, nlNum, err := sc.nextContent()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, parseErr(format, ln, ampIdx+1, "unterminated namelist &%s before EOF", name)
					}
					return nil, err
				}
				nmlLines = append(nmlLines, qeNamelistLine{text: nlClean, num: nlNum})
				closed = hasQENamelistEnd(nlClean)
			}

			assigns, err := parseQENamelistTokens(format, name, nmlLines)
			if err != nil {
				return nil, err
			}
			if name == "system" {
				sysSeen = true
				sys.line, sys.col = ln, ampIdx+1
				if err := applyQESystemNamelist(&sys, assigns, format); err != nil {
					return nil, err
				}
				if sys.ibravLine == 0 {
					sys.ibravLine, sys.ibravCol = ln, ampIdx+1
				}
				if sys.abcLine == 0 {
					sys.abcLine, sys.abcCol = ln, ampIdx+1
				}
			}
			continue
		}

		cardsStarted = true
		kw := qeCardKeyword(cleaned)
		switch kw {
		case "ATOMIC_SPECIES":
			if prev, dup := seenCards[kw]; dup {
				return nil, parseErr(format, ln, 1, "duplicate ATOMIC_SPECIES card (first at line %d)", prev)
			}
			seenCards[kw] = ln
			if !sys.ntypSet || sys.ntyp < 1 {
				return nil, parseErr(format, ln, 1, "ATOMIC_SPECIES requires positive integer ntyp in &SYSTEM")
			}
			if sys.ntyp > lim.MaxAtoms {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(sys.ntyp))
			}
			for k := 0; k < sys.ntyp; k++ {
				row, rowNum, err := sc.nextBodyRow()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, parseErr(format, rowNum, 1, "unexpected EOF reading ATOMIC_SPECIES: got %d of %d species", k, sys.ntyp)
					}
					return nil, err
				}
				fields := strings.Fields(row)
				if len(fields) < 3 {
					return nil, parseErr(format, rowNum, 1, "ATOMIC_SPECIES row requires label, mass, and pseudopotential file, got %d fields", len(fields))
				}
				if _, dup := speciesSet[fields[0]]; dup {
					return nil, parseErr(format, rowNum, fieldColumn(row, 0), "duplicate atomic species label %q", fields[0])
				}
				if _, err := parseQEReal(fields[1]); err != nil {
					return nil, parseErr(format, rowNum, fieldColumn(row, 1), "invalid atomic mass %q", fields[1])
				}
				speciesSet[fields[0]] = true
			}

		case "ATOMIC_POSITIONS":
			if prev, dup := seenCards[kw]; dup {
				return nil, parseErr(format, ln, 1, "duplicate ATOMIC_POSITIONS card (first at line %d)", prev)
			}
			seenCards[kw] = ln
			if _, ok := seenCards["ATOMIC_SPECIES"]; !ok {
				return nil, parseErr(format, ln, 1, "ATOMIC_SPECIES must appear before ATOMIC_POSITIONS")
			}
			if !sys.natSet || sys.nat < 1 {
				return nil, parseErr(format, ln, 1, "ATOMIC_POSITIONS requires positive integer nat in &SYSTEM")
			}
			if sys.nat > lim.MaxAtoms {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(sys.nat))
			}
			if uint64(sys.nat) > math.MaxUint32 {
				return nil, limitErr("MaxAtoms", math.MaxUint32, int64(sys.nat))
			}
			opt, err := parseQECardUnit(cleaned, ln, format, "alat", "bohr", "angstrom", "crystal")
			if err != nil {
				return nil, err
			}
			if opt.hasAlatVal {
				return nil, parseErr(format, opt.line, opt.col, "ATOMIC_POSITIONS option must not use alat=value")
			}
			posUnit = opt.unit
			if posUnit == "none" {
				posUnit = "alat"
				diags = append(diags, Diagnostic{
					Kind:    DiagnosticQEUnitDefault,
					Message: "ATOMIC_POSITIONS has no unit option; using default (alat) for PW",
					Line:    ln,
					Column:  opt.col,
				})
			}

			rawAtoms = make([]qeRawAtom, 0, sys.nat)
			for k := 0; k < sys.nat; k++ {
				row, rowNum, err := sc.nextBodyRow()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, parseErr(format, rowNum, 1, "unexpected EOF reading ATOMIC_POSITIONS: got %d of %d atoms", k, sys.nat)
					}
					return nil, err
				}
				fields := strings.Fields(row)
				if len(fields) != 4 && len(fields) != 7 {
					return nil, parseErr(format, rowNum, 1, "ATOMIC_POSITIONS row must have 4 or 7 columns, got %d", len(fields))
				}
				label := fields[0]
				if !speciesSet[label] {
					return nil, parseErr(format, rowNum, fieldColumn(row, 0), "species %q in ATOMIC_POSITIONS is not declared in ATOMIC_SPECIES", label)
				}
				if _, ok := qeElementFromLabel(label); !ok {
					return nil, parseErr(format, rowNum, fieldColumn(row, 0), "cannot determine chemical element from species label %q", label)
				}
				var ra qeRawAtom
				ra.label = label
				ra.line, ra.col = rowNum, fieldColumn(row, 0)
				for c := 0; c < 3; c++ {
					col := fieldColumn(row, c+1)
					v, err := parseQEExpression(fields[c+1])
					if err != nil {
						return nil, parseErr(format, rowNum, col, "invalid coordinate expression %q: %v", fields[c+1], err)
					}
					ra.vals[c] = v
					ra.exprCol[c] = col
				}
				for c := 4; c < 7 && c < len(fields); c++ {
					if _, err := parseQEInt64(fields[c]); err != nil {
						return nil, parseErr(format, rowNum, fieldColumn(row, c), "if_pos flag %q must be an integer", fields[c])
					}
				}
				rawAtoms = append(rawAtoms, ra)
			}

		case "CELL_PARAMETERS":
			if prev, dup := seenCards[kw]; dup {
				return nil, parseErr(format, ln, 1, "duplicate CELL_PARAMETERS card (first at line %d)", prev)
			}
			seenCards[kw] = ln
			opt, err := parseQECardUnit(cleaned, ln, format, "alat", "bohr", "angstrom")
			if err != nil {
				return nil, err
			}
			cd := &qeCellCardData{opt: opt}
			for i := 0; i < 3; i++ {
				row, rowNum, err := sc.nextBodyRow()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, parseErr(format, rowNum, 1, "unexpected EOF reading CELL_PARAMETERS vector %d", i+1)
					}
					return nil, err
				}
				fields := strings.Fields(row)
				if len(fields) < 3 {
					return nil, parseErr(format, rowNum, 1, "CELL_PARAMETERS row requires 3 numbers, got %d fields", len(fields))
				}
				for j := 0; j < 3; j++ {
					v, err := parseQEReal(fields[j])
					if err != nil {
						return nil, parseErr(format, rowNum, fieldColumn(row, j), "invalid CELL_PARAMETERS value %q", fields[j])
					}
					cd.rows[i][j] = v
				}
			}
			cpData = cd

		default:
			// Non-geometry cards and their rows are ignored, matching QE's card reader.
		}
	}

	if !sysSeen {
		return nil, parseErr(format, 1, 1, "missing &SYSTEM namelist")
	}
	if !sys.ibravSet {
		return nil, parseErr(format, sys.line, sys.col, "missing ibrav in &SYSTEM")
	}
	if !sys.natSet || sys.nat < 1 {
		return nil, parseErr(format, sys.line, sys.col, "missing or non-positive nat in &SYSTEM")
	}
	if sys.nat > lim.MaxAtoms {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(sys.nat))
	}
	if !sys.ntypSet || sys.ntyp < 1 {
		return nil, parseErr(format, sys.line, sys.col, "missing or non-positive ntyp in &SYSTEM")
	}
	if _, ok := seenCards["ATOMIC_POSITIONS"]; !ok {
		return nil, parseErr(format, sys.line, sys.col, "missing ATOMIC_POSITIONS card")
	}

	lat, alatBohr, cellDiags, err := qeResolveCell(&sys, cpData, format)
	if err != nil {
		return nil, err
	}
	diags = append(cellDiags, diags...)

	atoms := make([]Atom, 0, sys.nat)
	for i, ra := range rawAtoms {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pos, frac, err := qeConvertPosition(posUnit, ra.vals, lat, alatBohr)
		if err != nil {
			return nil, parseErr(format, ra.line, ra.exprCol[0], "cannot convert atom %s position: %v", ra.label, err)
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

type qeInScanner struct {
	lr       *xyzLineReader
	ctx      context.Context
	format   string
	maxBytes int64
	line     int
}

func (s *qeInScanner) nextRaw() (string, int, error) {
	if err := s.ctx.Err(); err != nil {
		return "", s.line + 1, err
	}
	raw, ln, err := s.lr.next()
	if ln > 0 {
		s.line = ln
	}
	if err != nil {
		return "", ln, xyzLineError(err, s.maxBytes, ln)
	}
	if ln == 1 {
		raw = strings.TrimPrefix(raw, "\ufeff")
	}
	return raw, ln, nil
}

func (s *qeInScanner) nextContent() (string, int, error) {
	for {
		raw, ln, err := s.nextRaw()
		if err != nil {
			return "", ln, err
		}
		c := stripQEComment(raw)
		t := strings.TrimSpace(c)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return c, ln, nil
	}
}

func (s *qeInScanner) nextBodyRow() (string, int, error) {
	for {
		raw, ln, err := s.nextRaw()
		if err != nil {
			return "", ln, err
		}
		c := stripQEComment(raw)
		t := strings.TrimSpace(c)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return c, ln, nil
	}
}

func qeCardKeyword(line string) string {
	t := strings.TrimLeft(line, " \t")
	i := 0
	for i < len(t) && t[i] != ' ' && t[i] != '\t' && t[i] != '(' {
		i++
	}
	return strings.ToUpper(t[:i])
}
