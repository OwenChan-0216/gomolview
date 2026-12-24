package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
)

// DiagnosticCoordinateOrigin records that a non-zero GEN coordinate origin line
// was validated but omitted because Lattice has no origin translation field.
const DiagnosticCoordinateOrigin DiagnosticKind = "coordinate_origin"

// ParseGEN parses a bounded DFTB+ GEN file from r. It honors ctx cancellation and
// enforces limits before allocating atom storage; zero fields in limits select
// DefaultLimits, while negative fields return an error. MaxBytes bounds the bytes
// read, and individual lines are bounded by 1 MiB (or MaxBytes when smaller).
//
// Supported subset and conventions:
//   - Blank lines and lines whose first non-space character is '#' are skipped
//     wherever a record is expected, and after the final expected record.
//   - The first data line has exactly two fields: a non-negative integer atom
//     count and a case-insensitive geometry mode C (cluster, Cartesian Angstroms),
//     S (periodic supercell, Cartesian Angstroms), or F (periodic supercell,
//     fractional coordinates). Helical H/h and other modes are rejected.
//   - The second data line is a non-empty, duplicate-free table of element
//     symbols. Each of the n following atom rows has five fields: an integer
//     sequential atom number (validated, not required to be contiguous, and not
//     used as the returned ID), a 1-based index into the type table, and three
//     finite decimal coordinates (optional d/D exponents are accepted). Trailing
//     tokens on atom rows are rejected.
//   - For S and F, the atom rows are followed by an origin line of three finite
//     numbers and three lattice vector rows of three finite numbers each. The
//     cell is non-degenerate and periodic in all three directions. In F mode the
//     unwrapped input Fractional is preserved and Position is computed as
//     f[0]*A + f[1]*B + f[2]*C. In S mode Position is the input Cartesian value
//     and Fractional is computed from the lattice. As in ASE's GEN reader, the
//     origin line is validated but does not shift positions because Lattice has
//     no origin field; a non-zero origin produces one
//     DiagnosticCoordinateOrigin entry. C mode has Cell=nil and HasFractional=false.
//   - Non-comment, non-blank trailing data after the expected records is rejected.
//
// Returned atoms have dense ID and SourceSite values 0..n-1, Label set to the
// matched type-table token, OccupancyKnown=false, and Bonds is empty.
func ParseGEN(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	const format = "GEN"
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{
		r:       bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096),
		maxLine: maxLine,
		format:  format,
	}
	nextDataLine := func(what string) (string, int, error) {
		for {
			if err := ctx.Err(); err != nil {
				return "", lr.line, err
			}
			raw, ln, err := lr.next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return "", ln, parseErr(format, ln, 1, "missing %s before EOF", what)
				}
				return "", ln, xyzLineError(err, lim.MaxBytes, ln)
			}
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			return raw, ln, nil
		}
	}

	headerLine, headerLn, err := nextDataLine("atom count and geometry mode line")
	if err != nil {
		return nil, err
	}
	headerFields := strings.Fields(headerLine)
	if len(headerFields) != 2 {
		return nil, parseErr(format, headerLn, 1, "first line must contain atom count and mode, got %d fields", len(headerFields))
	}
	count64, err := parseDecimalUint(headerFields[0], 63)
	if err != nil {
		return nil, parseErr(format, headerLn, fieldColumn(headerLine, 0), "atom count must be a non-negative integer, got %q", headerFields[0])
	}
	if count64 > uint64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(count64))
	}
	if count64 > uint64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), int64(count64))
	}
	var mode byte
	switch strings.ToUpper(headerFields[1]) {
	case "C":
		mode = 'C'
	case "S":
		mode = 'S'
	case "F":
		mode = 'F'
	case "H":
		return nil, parseErr(format, headerLn, fieldColumn(headerLine, 1), "helical mode H is not supported (supported modes: C, S, F)")
	default:
		return nil, parseErr(format, headerLn, fieldColumn(headerLine, 1), "unsupported geometry mode %q (supported modes: C, S, F)", headerFields[1])
	}

	speciesLine, speciesLn, err := nextDataLine("element type table")
	if err != nil {
		return nil, err
	}
	speciesFields := strings.Fields(speciesLine)
	if len(speciesFields) == 0 {
		return nil, parseErr(format, speciesLn, 1, "element type table is empty")
	}
	types := make([]Element, len(speciesFields))
	seenTypes := make(map[string]bool, len(speciesFields))
	for i, s := range speciesFields {
		key := strings.ToLower(s)
		if seenTypes[key] {
			return nil, parseErr(format, speciesLn, fieldColumn(speciesLine, i), "duplicate species name %q in type table", s)
		}
		seenTypes[key] = true
		elem, ok := ElementFromSymbol(s)
		if !ok {
			return nil, parseErr(format, speciesLn, fieldColumn(speciesLine, i), "unknown element symbol %q in type table", s)
		}
		types[i] = elem
	}

	count := int(count64)
	atoms := make([]Atom, 0, count)
	for i := 0; i < count; i++ {
		raw, ln, err := nextDataLine("atom coordinate row")
		if err != nil {
			return nil, err
		}
		fields := strings.Fields(raw)
		if len(fields) != 5 {
			return nil, parseErr(format, ln, 1, "atom row must contain five fields, got %d", len(fields))
		}
		if _, err := strconv.ParseInt(fields[0], 10, 64); err != nil || strings.Contains(fields[0], "_") {
			return nil, parseErr(format, ln, fieldColumn(raw, 0), "atom sequential number must be an integer, got %q", fields[0])
		}
		typeID, err := parseDecimalUint(fields[1], 31)
		if err != nil || typeID < 1 || typeID > uint64(len(types)) {
			return nil, parseErr(format, ln, fieldColumn(raw, 1), "species type index %q is outside 1..%d", fields[1], len(types))
		}
		var vals [3]float64
		for k := 0; k < 3; k++ {
			v, err := parseGENReal(fields[2+k])
			if err != nil {
				return nil, parseErr(format, ln, fieldColumn(raw, 2+k), "invalid coordinate %q", fields[2+k])
			}
			vals[k] = v
		}
		ti := int(typeID) - 1
		atoms = append(atoms, Atom{
			ID:             BaseCellAtomID(i),
			SourceSite:     SourceSiteID(i),
			Element:        types[ti],
			Label:          speciesFields[ti],
			Position:       Vec3{vals[0], vals[1], vals[2]},
			OccupancyKnown: false,
		})
	}

	var cell *Lattice
	var diagnostics []Diagnostic
	if mode != 'C' {
		originLine, originLn, err := nextDataLine("coordinate origin line")
		if err != nil {
			return nil, err
		}
		originFields := strings.Fields(originLine)
		if len(originFields) != 3 {
			return nil, parseErr(format, originLn, 1, "coordinate origin line must contain three numbers, got %d", len(originFields))
		}
		nonZeroOrigin := false
		for k, f := range originFields {
			v, err := parseGENReal(f)
			if err != nil {
				return nil, parseErr(format, originLn, fieldColumn(originLine, k), "invalid origin component %q", f)
			}
			if v != 0 {
				nonZeroOrigin = true
			}
		}
		if nonZeroOrigin {
			diagnostics = append(diagnostics, Diagnostic{
				Kind:    DiagnosticCoordinateOrigin,
				Message: "non-zero GEN coordinate origin is validated but not applied; positions are relative to the lattice origin",
				Line:    originLn,
				Column:  1,
			})
		}

		lat := Lattice{Periodic: [3]bool{true, true, true}}
		vecs := []*Vec3{&lat.A, &lat.B, &lat.C}
		for row := 0; row < 3; row++ {
			raw, ln, err := nextDataLine("lattice vector")
			if err != nil {
				return nil, err
			}
			fields := strings.Fields(raw)
			if len(fields) != 3 {
				return nil, parseErr(format, ln, 1, "lattice vector line must contain three numbers, got %d", len(fields))
			}
			for k, f := range fields {
				v, err := parseGENReal(f)
				if err != nil {
					return nil, parseErr(format, ln, fieldColumn(raw, k), "invalid lattice component %q", f)
				}
				(*vecs[row])[k] = v
			}
		}
		if _, err := computeReciprocalMetrics(lat); err != nil {
			return nil, parseErr(format, originLn, 1, "degenerate lattice vectors: %v", err)
		}
		cell = &lat

		for i := range atoms {
			if mode == 'F' {
				frac := Fractional{atoms[i].Position[0], atoms[i].Position[1], atoms[i].Position[2]}
				atoms[i].Fractional = frac
				atoms[i].HasFractional = true
				atoms[i].Position = lat.FractionalToCartesian(frac)
			} else {
				frac, err := lat.CartesianToFractional(atoms[i].Position)
				if err != nil {
					return nil, parseErr(format, originLn, 1, "cannot convert Cartesian position to fractional coordinates: %v", err)
				}
				atoms[i].Fractional = frac
				atoms[i].HasFractional = true
			}
			for _, v := range atoms[i].Position {
				if !isFinite(v) {
					return nil, parseErr(format, originLn, 1, "computed position is non-finite")
				}
			}
			for _, v := range atoms[i].Fractional {
				if !isFinite(v) {
					return nil, parseErr(format, originLn, 1, "computed fractional coordinate is non-finite")
				}
			}
		}
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, xyzLineError(err, lim.MaxBytes, ln)
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			return nil, parseErr(format, ln, 1, "unexpected trailing data after GEN structure: %q", trimmed)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       nil,
		Cell:        cell,
		Diagnostics: diagnostics,
	}, nil
}

func parseGENReal(s string) (float64, error) {
	if strings.ContainsAny(s, "dD") {
		s = strings.NewReplacer("d", "e", "D", "e").Replace(s)
	}
	return parseFiniteFloat(s)
}
