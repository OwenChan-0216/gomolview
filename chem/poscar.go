package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// DiagnosticSelectiveDynamics records that POSCAR Selective Dynamics flags were
// validated but omitted because Structure does not store relaxation constraints.
const DiagnosticSelectiveDynamics DiagnosticKind = "selective_dynamics"

// ParsePOSCAR parses a bounded VASP 5 POSCAR structure from r. It honors ctx
// cancellation and enforces limits before allocating atom storage; zero fields in
// limits select DefaultLimits, while negative fields return an error. MaxBytes
// bounds the bytes read while parsing the structure, and individual lines are
// bounded by 1 MiB (or MaxBytes when smaller). Input that is never reached after
// the last atom position is not read.
//
// Supported subset and conventions:
//   - Line 1 is a comment. Line 2 holds one scaling factor or three positive
//     component factors. A positive single factor scales all lattice vectors and
//     Cartesian-mode positions. A negative single factor specifies the desired
//     cell volume in cubic Angstroms, from which a positive linear scale factor
//     is derived. Three factors scale the Cartesian x, y, and z components of the
//     lattice vectors and of Cartesian-mode positions.
//   - The next three lines are lattice vectors with three finite decimal
//     components each. VASP 5 element symbols on line 6 must be valid element
//     symbols and line 7 holds one non-negative integer count per species. VASP 4
//     count-only species lines are rejected.
//   - An optional Selective dynamics line (leading S or s after whitespace) is
//     followed by a coordinate mode line. Direct lines start with D/d and
//     Cartesian lines (including Kartesian) start with C/c or K/k. Other mode
//     prefixes are rejected.
//   - Exactly sum(counts) atom rows are read. Direct rows store the unwrapped
//     input Fractional and compute Position from the scaled lattice. Cartesian
//     positions are multiplied by the scale and converted to Fractional. In
//     Selective Dynamics mode three T/t/F/f flags per row are required and
//     validated; because Atom has no constraint field they are ignored and
//     reported once with DiagnosticSelectiveDynamics. Extra row tokens are
//     ignored. Optional trailing velocity or CONTCAR restart sections are not
//     read or validated.
//
// The returned Cell is non-nil and periodic along all three axes, Bonds is empty,
// OccupancyKnown is false, and atoms have dense ID and SourceSite values 0..n-1.
func ParsePOSCAR(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	const format = "POSCAR"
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

	if _, _, err := nextLine("comment line"); err != nil {
		return nil, err
	}

	scaleLine, scaleLn, err := nextLine("scaling factor line")
	if err != nil {
		return nil, err
	}
	scaleFields := strings.Fields(scaleLine)
	var scale [3]float64
	switch len(scaleFields) {
	case 1:
		s, err := parsePOSCARReal(scaleFields[0])
		if err != nil || s == 0 {
			return nil, parseErr(format, scaleLn, fieldColumn(scaleLine, 0), "invalid non-zero scaling factor %q", scaleFields[0])
		}
		scale = [3]float64{s, s, s}
	case 3:
		for k, f := range scaleFields {
			v, err := parsePOSCARReal(f)
			if err != nil || v <= 0 {
				return nil, parseErr(format, scaleLn, fieldColumn(scaleLine, k), "three-component scaling factors must be positive finite numbers, got %q", f)
			}
			scale[k] = v
		}
	default:
		return nil, parseErr(format, scaleLn, 1, "scaling line must contain one or three numbers, got %d", len(scaleFields))
	}

	var rawLattice [3]Vec3
	for i := 0; i < 3; i++ {
		raw, ln, err := nextLine("lattice vector")
		if err != nil {
			return nil, err
		}
		fields := strings.Fields(raw)
		if len(fields) != 3 {
			return nil, parseErr(format, ln, 1, "lattice vector line must contain three numbers, got %d", len(fields))
		}
		for k, f := range fields {
			v, err := parsePOSCARReal(f)
			if err != nil {
				return nil, parseErr(format, ln, fieldColumn(raw, k), "invalid lattice component %q", f)
			}
			rawLattice[i][k] = v
		}
	}

	if len(scaleFields) == 1 && scale[0] < 0 {
		vol := dot3(rawLattice[0], cross3(rawLattice[1], rawLattice[2]))
		if !isFinite(vol) || vol == 0 {
			return nil, parseErr(format, scaleLn, fieldColumn(scaleLine, 0), "negative volume scaling requires a non-degenerate unscaled lattice")
		}
		factor := math.Cbrt(-scale[0] / math.Abs(vol))
		if !isFinite(factor) || factor <= 0 {
			return nil, parseErr(format, scaleLn, fieldColumn(scaleLine, 0), "volume scaling factor cannot be computed from target volume %g", -scale[0])
		}
		scale = [3]float64{factor, factor, factor}
	}

	lat := Lattice{
		A:        Vec3{rawLattice[0][0] * scale[0], rawLattice[0][1] * scale[1], rawLattice[0][2] * scale[2]},
		B:        Vec3{rawLattice[1][0] * scale[0], rawLattice[1][1] * scale[1], rawLattice[1][2] * scale[2]},
		C:        Vec3{rawLattice[2][0] * scale[0], rawLattice[2][1] * scale[1], rawLattice[2][2] * scale[2]},
		Periodic: [3]bool{true, true, true},
	}
	for _, v := range []Vec3{lat.A, lat.B, lat.C} {
		for _, x := range v {
			if !isFinite(x) {
				return nil, parseErr(format, scaleLn, 1, "scaled lattice component overflowed to a non-finite value")
			}
		}
	}
	if _, err := computeReciprocalMetrics(lat); err != nil {
		return nil, parseErr(format, scaleLn, 1, "degenerate scaled lattice: %v", err)
	}

	speciesLine, speciesLn, err := nextLine("VASP 5 element symbol line")
	if err != nil {
		return nil, err
	}
	speciesFields := strings.Fields(speciesLine)
	if len(speciesFields) == 0 {
		return nil, parseErr(format, speciesLn, 1, "element symbol line is empty")
	}
	elems := make([]Element, len(speciesFields))
	for i, s := range speciesFields {
		elem, ok := ElementFromSymbol(s)
		if !ok {
			if _, err := strconv.ParseInt(s, 10, 64); err == nil && !strings.Contains(s, "_") {
				return nil, parseErr(format, speciesLn, fieldColumn(speciesLine, i), "numeric species token %q indicates VASP 4 or invalid element line; VASP 5 element symbols required", s)
			}
			return nil, parseErr(format, speciesLn, fieldColumn(speciesLine, i), "unknown element symbol %q", s)
		}
		elems[i] = elem
	}

	countLine, countLn, err := nextLine("species atom count line")
	if err != nil {
		return nil, err
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != len(speciesFields) {
		return nil, parseErr(format, countLn, 1, "species count line has %d counts for %d species", len(countFields), len(speciesFields))
	}
	counts := make([]int, len(countFields))
	var total int64
	for i, f := range countFields {
		n, err := parseDecimalUint(f, 63)
		if err != nil {
			return nil, parseErr(format, countLn, fieldColumn(countLine, i), "atom count must be a non-negative integer, got %q", f)
		}
		if n > uint64(lim.MaxAtoms)-uint64(total) {
			observed := n + uint64(total)
			if observed > math.MaxInt64 {
				observed = math.MaxInt64
			}
			return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(observed))
		}
		total += int64(n)
		counts[i] = int(n)
	}
	if total > int64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), total)
	}

	modeLine, modeLn, err := nextLine("coordinate mode line")
	if err != nil {
		return nil, err
	}
	trimmedMode := strings.TrimSpace(modeLine)
	var diagnostics []Diagnostic
	selective := trimmedMode != "" && (trimmedMode[0] == 's' || trimmedMode[0] == 'S')
	if selective {
		diagnostics = append(diagnostics, Diagnostic{
			Kind:    DiagnosticSelectiveDynamics,
			Message: "Selective Dynamics flags are validated but not stored as atom constraints",
			Line:    modeLn,
			Column:  1,
		})
		modeLine, modeLn, err = nextLine("coordinate mode line after Selective dynamics")
		if err != nil {
			return nil, err
		}
		trimmedMode = strings.TrimSpace(modeLine)
	}
	if trimmedMode == "" {
		return nil, parseErr(format, modeLn, 1, "coordinate mode line is empty")
	}
	var direct bool
	switch trimmedMode[0] {
	case 'd', 'D':
		direct = true
	case 'c', 'C', 'k', 'K':
		direct = false
	default:
		return nil, parseErr(format, modeLn, 1, "unsupported coordinate mode %q (expected Direct or Cartesian)", trimmedMode)
	}

	totalInt := int(total)
	atoms := make([]Atom, 0, totalInt)
	idx := 0
	for s, count := range counts {
		for j := 0; j < count; j++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			raw, ln, err := lr.next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil, parseErr(format, ln, 1, "expected %d atom positions, found %d before EOF", totalInt, idx)
				}
				return nil, xyzLineError(err, lim.MaxBytes, ln)
			}
			fields := strings.Fields(raw)
			minFields := 3
			if selective {
				minFields = 6
			}
			if len(fields) < minFields {
				return nil, parseErr(format, ln, 1, "atom position row has %d fields, requires at least %d", len(fields), minFields)
			}
			var vals [3]float64
			for k := 0; k < 3; k++ {
				v, err := parsePOSCARReal(fields[k])
				if err != nil {
					return nil, parseErr(format, ln, fieldColumn(raw, k), "invalid coordinate %q", fields[k])
				}
				vals[k] = v
			}
			if selective {
				for k := 0; k < 3; k++ {
					flag := fields[3+k]
					if flag != "T" && flag != "t" && flag != "F" && flag != "f" {
						return nil, parseErr(format, ln, fieldColumn(raw, 3+k), "invalid Selective Dynamics flag %q (expected T or F)", flag)
					}
				}
			}
			a := Atom{
				ID:             BaseCellAtomID(idx),
				SourceSite:     SourceSiteID(idx),
				Element:        elems[s],
				Label:          speciesFields[s],
				OccupancyKnown: false,
			}
			if direct {
				frac := Fractional{vals[0], vals[1], vals[2]}
				a.Fractional = frac
				a.HasFractional = true
				a.Position = lat.FractionalToCartesian(frac)
			} else {
				a.Position = Vec3{vals[0] * scale[0], vals[1] * scale[1], vals[2] * scale[2]}
				frac, err := lat.CartesianToFractional(a.Position)
				if err != nil {
					return nil, parseErr(format, ln, 1, "cannot convert Cartesian position to fractional coordinates: %v", err)
				}
				a.Fractional = frac
				a.HasFractional = true
			}
			for _, v := range a.Fractional {
				if !isFinite(v) {
					return nil, parseErr(format, ln, fieldColumn(raw, 0), "fractional coordinate overflowed to a non-finite value")
				}
			}
			for _, v := range a.Position {
				if !isFinite(v) {
					return nil, parseErr(format, ln, fieldColumn(raw, 0), "position coordinate overflowed to a non-finite value")
				}
			}
			atoms = append(atoms, a)
			idx++
		}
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

func parsePOSCARReal(s string) (float64, error) {
	if strings.ContainsAny(s, "dD") {
		s = strings.NewReplacer("d", "e", "D", "e").Replace(s)
	}
	return parseFiniteFloat(s)
}
