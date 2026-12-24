package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DiagnosticElementInference reports atoms whose GRO atom names are unknown or
// chemically ambiguous and were conservatively assigned ElementUnknown.
const DiagnosticElementInference DiagnosticKind = "element_inference"

// ParseGRO parses the first frame of a bounded GROMACS GRO file from r. It honors
// ctx cancellation and enforces limits before allocating atom storage; zero fields
// in limits select DefaultLimits, while negative fields return an error. MaxBytes
// bounds the bytes read while parsing the first frame, and individual lines are
// bounded by 1 MiB (or MaxBytes when smaller). Lines after the first box record
// are ignored and are not read.
//
// Supported subset and conventions:
//   - Line 1 is a free-format title (possibly empty) and line 2 is a non-negative
//     integer atom count with no other tokens.
//   - Atom records use fixed byte columns: residue number [0:5], residue name
//     [5:10], atom name [10:15], atom serial [15:20], and positions starting at
//     byte 20. Residue and serial fields must be non-negative decimal integers;
//     residue and serial numbers are validated but not stored in Atom.
//   - Standard precision (three position columns of width 8 with 3 decimals and
//     optional 4-decimal velocities) and arbitrary fixed precision are supported.
//     Like GROMACS, precision is inferred from the first atom record as the
//     distance between the first three decimal points of x, y, and z; all three
//     spacings must agree and equal the coordinate field width (at least 5).
//     Position fields must contain decimal numbers and convert from nm to
//     Angstroms. If non-blank text follows the three position fields, all three
//     velocity fields of the same inferred width must be present and finite;
//     velocities are validated and ignored.
//   - The box line is mandatory and has either 3 or 9 space-separated finite
//     numbers in nm. Three numbers define a diagonal box. Nine numbers follow
//     v1(x) v2(y) v3(z) v1(y) v1(z) v2(x) v2(z) v3(x) v3(y), giving rows
//     A=(v0,v3,v4), B=(v5,v1,v6), C=(v7,v8,v2) after multiplication by 10.
//     The resulting cell must be non-degenerate and is periodic in 3D. Returned
//     atoms have HasFractional=true with Fractional computed from Position.
//
// Element assignment is deliberately conservative and never fails a record.
// After stripping leading digits and trailing digits or ionic + / - signs, a
// one-letter prefix maps to that element (including D to H); a canonical mixed-case
// two-letter symbol such as Ca or Fe maps to that element. An all-uppercase or
// all-lowercase two-letter prefix is used only as a one-letter prefix when it is
// not itself a chemical symbol (so OW maps to O, while ambiguous CA or CD remains
// ElementUnknown). Longer prefixes or unrecognized names also become
// ElementUnknown. Atom.Label is always the trimmed atom name. If any atom is left
// ElementUnknown, one summary DiagnosticElementInference entry records the total
// count and first occurrence.
func ParseGRO(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	const format = "GRO"
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{
		r:       bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096),
		maxLine: maxLine,
		format:  format,
	}
	nextLine := func(what string) (string, int, error) {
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
		return raw, ln, nil
	}

	if _, _, err := nextLine("title line"); err != nil {
		return nil, err
	}
	countLine, countLn, err := nextLine("atom count line")
	if err != nil {
		return nil, err
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != 1 {
		return nil, parseErr(format, countLn, 1, "atom count line must contain one integer, got %q", strings.TrimSpace(countLine))
	}
	count64, err := parseDecimalUint(countFields[0], 63)
	if err != nil {
		return nil, parseErr(format, countLn, fieldColumn(countLine, 0), "atom count must be a non-negative integer, got %q", countFields[0])
	}
	if count64 > uint64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(count64))
	}
	if count64 > uint64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), int64(count64))
	}
	count := int(count64)
	atoms := make([]Atom, 0, count)

	fieldWidth := 0
	unknownCount := 0
	firstUnknownLine := 0
	firstUnknownName := ""
	for i := 0; i < count; i++ {
		raw, ln, err := nextLine("atom record")
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(raw) < 20 {
			return nil, parseErr(format, ln, 1, "atom record has %d bytes, shorter than 20-byte header", len(raw))
		}
		if _, err := parseDecimalUint(strings.TrimSpace(raw[0:5]), 31); err != nil {
			return nil, parseErr(format, ln, 1, "invalid residue number %q", strings.TrimSpace(raw[0:5]))
		}
		if _, err := parseDecimalUint(strings.TrimSpace(raw[15:20]), 31); err != nil {
			return nil, parseErr(format, ln, 16, "invalid atom serial number %q", strings.TrimSpace(raw[15:20]))
		}
		atomName := strings.TrimSpace(raw[10:15])
		if atomName == "" {
			return nil, parseErr(format, ln, 11, "atom name column is empty")
		}

		if i == 0 {
			p1 := strings.IndexByte(raw[20:], '.')
			if p1 < 0 {
				return nil, parseErr(format, ln, 21, "coordinate fields must contain decimal points")
			}
			p1 += 20
			p2rel := strings.IndexByte(raw[p1+1:], '.')
			if p2rel < 0 {
				return nil, parseErr(format, ln, p1+1, "missing second coordinate decimal point")
			}
			p2 := p1 + 1 + p2rel
			p3rel := strings.IndexByte(raw[p2+1:], '.')
			if p3rel < 0 {
				return nil, parseErr(format, ln, p2+1, "missing third coordinate decimal point")
			}
			p3 := p2 + 1 + p3rel
			fieldWidth = p2 - p1
			if fieldWidth < 5 || p3-p2 != fieldWidth || p1-20 >= fieldWidth {
				return nil, parseErr(format, ln, 21, "inconsistent fixed-format decimal point spacing (%d, %d)", p2-p1, p3-p2)
			}
		}

		needPos := 20 + 3*fieldWidth
		if len(raw) < needPos {
			return nil, parseErr(format, ln, len(raw)+1, "atom record has %d bytes, requires at least %d for fixed-width positions", len(raw), needPos)
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			start := 20 + k*fieldWidth
			field := strings.TrimSpace(raw[start : start+fieldWidth])
			if !strings.Contains(field, ".") {
				return nil, parseErr(format, ln, start+1, "position field %q must contain a decimal point", field)
			}
			v, err := parseFiniteFloat(field)
			if err != nil {
				return nil, parseErr(format, ln, start+1, "invalid position field %q", strings.TrimSpace(raw[start:start+fieldWidth]))
			}
			pos[k] = v * 10.0
			if !isFinite(pos[k]) {
				return nil, parseErr(format, ln, start+1, "position overflows Angstrom range")
			}
		}
		if strings.TrimSpace(raw[needPos:]) != "" {
			needVel := 20 + 6*fieldWidth
			if len(raw) < needVel {
				return nil, parseErr(format, ln, needPos+1, "velocity section has %d trailing bytes, requires %d", len(raw)-needPos, needVel-needPos)
			}
			for k := 0; k < 3; k++ {
				start := needPos + k*fieldWidth
				field := strings.TrimSpace(raw[start : start+fieldWidth])
				if _, err := parseFiniteFloat(field); err != nil {
					return nil, parseErr(format, ln, start+1, "invalid velocity field %q", field)
				}
			}
		}

		elem, ok := groConservativeElement(atomName)
		if !ok {
			if unknownCount == 0 {
				firstUnknownLine = ln
				firstUnknownName = atomName
			}
			unknownCount++
			elem = ElementUnknown
		}
		atoms = append(atoms, Atom{
			ID:             BaseCellAtomID(i),
			SourceSite:     SourceSiteID(i),
			Element:        elem,
			Label:          atomName,
			Position:       pos,
			OccupancyKnown: false,
		})
	}

	boxLine, boxLn, err := nextLine("box line")
	if err != nil {
		return nil, err
	}
	boxFields := strings.Fields(boxLine)
	if len(boxFields) != 3 && len(boxFields) != 9 {
		return nil, parseErr(format, boxLn, 1, "box line must contain 3 or 9 numbers, got %d", len(boxFields))
	}
	var box [9]float64
	for i, f := range boxFields {
		v, err := parseFiniteFloat(f)
		if err != nil {
			return nil, parseErr(format, boxLn, fieldColumn(boxLine, i), "invalid box value %q", f)
		}
		box[i] = v * 10.0
		if !isFinite(box[i]) {
			return nil, parseErr(format, boxLn, fieldColumn(boxLine, i), "box value overflows Angstrom range")
		}
	}
	var lat Lattice
	if len(boxFields) == 3 {
		lat = Lattice{
			A:        Vec3{box[0], 0, 0},
			B:        Vec3{0, box[1], 0},
			C:        Vec3{0, 0, box[2]},
			Periodic: [3]bool{true, true, true},
		}
	} else {
		lat = Lattice{
			A:        Vec3{box[0], box[3], box[4]},
			B:        Vec3{box[5], box[1], box[6]},
			C:        Vec3{box[7], box[8], box[2]},
			Periodic: [3]bool{true, true, true},
		}
	}
	if _, err := computeReciprocalMetrics(lat); err != nil {
		return nil, parseErr(format, boxLn, 1, "degenerate box: %v", err)
	}

	for i := range atoms {
		frac, err := lat.CartesianToFractional(atoms[i].Position)
		if err != nil {
			return nil, parseErr(format, boxLn, 1, "cannot compute fractional coordinates: %v", err)
		}
		for _, v := range frac {
			if !isFinite(v) {
				return nil, parseErr(format, boxLn, 1, "fractional coordinate overflowed to a non-finite value")
			}
		}
		atoms[i].Fractional = frac
		atoms[i].HasFractional = true
	}

	var diagnostics []Diagnostic
	if unknownCount > 0 {
		diagnostics = append(diagnostics, Diagnostic{
			Kind:    DiagnosticElementInference,
			Message: fmt.Sprintf("%d atom(s) have unknown or ambiguous GRO atom names (first atom name %q); assigned ElementUnknown", unknownCount, firstUnknownName),
			Line:    firstUnknownLine,
			Column:  11,
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       nil,
		Cell:        &lat,
		Diagnostics: diagnostics,
	}, nil
}

func groConservativeElement(atomName string) (Element, bool) {
	s := strings.TrimLeft(atomName, "0123456789")
	letters := 0
	for letters < len(s) {
		c := s[letters]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
			letters++
		} else {
			break
		}
	}
	if letters == 0 || letters > 2 {
		return ElementUnknown, false
	}
	rest := s[letters:]
	for len(rest) > 0 && (rest[len(rest)-1] == '+' || rest[len(rest)-1] == '-') {
		rest = rest[:len(rest)-1]
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return ElementUnknown, false
		}
	}

	prefix := s[:letters]
	if letters == 1 {
		elem, ok := ElementFromSymbol(prefix)
		return elem, ok
	}
	if prefix[0] >= 'A' && prefix[0] <= 'Z' && prefix[1] >= 'a' && prefix[1] <= 'z' {
		if elem, ok := ElementFromSymbol(prefix); ok {
			return elem, true
		}
	}
	if _, isTwoLetter := ElementFromSymbol(prefix); isTwoLetter {
		return ElementUnknown, false
	}
	elem, ok := ElementFromSymbol(prefix[:1])
	return elem, ok
}
