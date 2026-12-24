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

// ParseLAMMPSDump parses the first ASCII snapshot of a LAMMPS atom- or
// custom-style dump file from r. It honors ctx cancellation and enforces
// limits before allocating atom storage; zero fields in limits select
// DefaultLimits and negative fields return an error. MaxBytes bounds the
// entire input stream (trailing snapshots are skipped without parsing but
// still counted against MaxBytes), and individual lines are bounded by
// 1 MiB (or MaxBytes when smaller).
//
// Supported LAMMPS dump subset:
//   - The snapshot header consists of ITEM: TIMESTEP (followed by an integer
//     timestep), ITEM: NUMBER OF ATOMS (a non-negative count at most MaxAtoms),
//     ITEM: BOX BOUNDS, three box bound lines, and ITEM: ATOMS with column
//     names, in that order. General triclinic boxes ("abc origin") are rejected.
//   - Per-axis Lattice.Periodic is true only when both faces of that axis carry
//     the boundary flag p (flags p, f, s, m are accepted).
//   - Orthogonal bounds give xlo xhi, ylo yhi, zlo zhi directly. Restricted
//     triclinic bounds ("xy xz yz" in the ITEM header) carry xlo_bound,
//     xhi_bound, xy and the corresponding y and z lines; true xlo/ylo and xhi/yhi
//     are recovered by subtracting the LAMMPS tilt offsets min/max(0, xy, xz,
//     xy+xz) and min/max(0, yz). Cell vectors are A=(xhi-xlo,0,0),
//     B=(xy,yhi-ylo,0), and C=(xz,yz,zhi-zlo), and Cell is always non-nil.
//   - Atom coordinates must declare either xs ys zs or x y z (when both are
//     complete, xs ys zs is used; partial coordinate triplets are rejected).
//     For xs ys zs, Position = origin + xs*A + ys*B + zs*C. For x y z, Position
//     is the Cartesian coordinate relative to the file coordinate origin.
//     Fractional and HasFractional are set from the lattice and box origin;
//     positions are not wrapped into the cell.
//   - Element is populated only from an element column (recognized element
//     symbols or atomic numbers 1..118; unrecognized labels give ElementUnknown).
//     When element is absent, Element is always ElementUnknown and type is never
//     interpreted as an element. Label is taken from element, else typelabel,
//     else type, else id.
//   - Optional id values must be unique non-negative uint32 integers and set
//     Atom.ID; otherwise Atom.ID is the 0-based row index. SourceSite is always
//     the 0-based row index. Every atom row must have exactly the declared
//     number of fields. Atom.SymmetryOperation is 0 and OccupancyKnown is false.
//     Bonds is nil; use InferBonds to derive distance-based bonds.
func ParseLAMMPSDump(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	br := bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096)
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{r: br, maxLine: maxLine, format: "LAMMPSDump"}

	line, ln, err := nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, ln, "expected ITEM: TIMESTEP header")
	}
	if strings.Join(strings.Fields(line), " ") != "ITEM: TIMESTEP" {
		return nil, parseErr("LAMMPSDump", ln, 1, "expected ITEM: TIMESTEP, got %q", strings.TrimSpace(line))
	}
	tsLine, ln, err := nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, ln, "expected timestep value")
	}
	tsFields := strings.Fields(tsLine)
	if len(tsFields) != 1 {
		return nil, parseErr("LAMMPSDump", ln, 1, "timestep line must contain one integer, got %q", strings.TrimSpace(tsLine))
	}
	if _, err := strconv.ParseInt(tsFields[0], 10, 64); err != nil {
		return nil, parseErr("LAMMPSDump", ln, fieldColumn(tsLine, 0), "invalid integer timestep %q", tsFields[0])
	}

	line, ln, err = nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, ln, "expected ITEM: NUMBER OF ATOMS header")
	}
	if strings.Join(strings.Fields(line), " ") != "ITEM: NUMBER OF ATOMS" {
		return nil, parseErr("LAMMPSDump", ln, 1, "expected ITEM: NUMBER OF ATOMS, got %q", strings.TrimSpace(line))
	}
	countLine, countLn, err := nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, countLn, "expected atom count")
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != 1 {
		return nil, parseErr("LAMMPSDump", countLn, 1, "atom count line must contain one integer, got %q", strings.TrimSpace(countLine))
	}
	count64, err := strconv.ParseInt(countFields[0], 10, 64)
	if err != nil || count64 < 0 {
		return nil, parseErr("LAMMPSDump", countLn, fieldColumn(countLine, 0), "invalid non-negative atom count %q", countFields[0])
	}
	if count64 > int64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), count64)
	}
	if count64 > math.MaxUint32 {
		return nil, limitErr("MaxAtoms", math.MaxUint32, count64)
	}

	boxLine, boxLn, err := nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, boxLn, "expected ITEM: BOX BOUNDS header")
	}
	boxFields := strings.Fields(boxLine)
	if len(boxFields) < 3 || boxFields[0] != "ITEM:" || boxFields[1] != "BOX" || boxFields[2] != "BOUNDS" {
		return nil, parseErr("LAMMPSDump", boxLn, 1, "expected ITEM: BOX BOUNDS header, got %q", strings.TrimSpace(boxLine))
	}
	rest := boxFields[3:]
	triclinic := false
	if len(rest) >= 3 && rest[0] == "xy" && rest[1] == "xz" && rest[2] == "yz" {
		triclinic = true
		rest = rest[3:]
	}
	var boundary [6]byte
	for i := range boundary {
		boundary[i] = 'p'
	}
	if len(rest) > 0 {
		joined := strings.Join(rest, "")
		if len(joined) != 6 {
			return nil, parseErr("LAMMPSDump", boxLn, 1, "box boundary flags must contain six p/f/s/m characters, got %q", joined)
		}
		for i := 0; i < 6; i++ {
			if !strings.ContainsRune("pfsm", rune(joined[i])) {
				return nil, parseErr("LAMMPSDump", boxLn, 1, "invalid box boundary flag %q", joined[i])
			}
			boundary[i] = joined[i]
		}
	}
	periodic := [3]bool{
		boundary[0] == 'p' && boundary[1] == 'p',
		boundary[2] == 'p' && boundary[3] == 'p',
		boundary[4] == 'p' && boundary[5] == 'p',
	}

	boundsFields := 2
	if triclinic {
		boundsFields = 3
	}
	var bounds [3][3]float64
	for i := 0; i < 3; i++ {
		bLine, bLn, err := nextLAMMPSLine(lr)
		if err != nil {
			return nil, lammpsNextErr(err, lim, bLn, "expected box bounds line")
		}
		f := strings.Fields(bLine)
		if len(f) != boundsFields {
			return nil, parseErr("LAMMPSDump", bLn, 1, "box bounds row requires %d fields, got %d", boundsFields, len(f))
		}
		for j := 0; j < boundsFields; j++ {
			v, err := parseFiniteFloat(f[j])
			if err != nil {
				return nil, parseErr("LAMMPSDump", bLn, fieldColumn(bLine, j), "invalid box bound %q", f[j])
			}
			bounds[i][j] = v
		}
	}

	var origin Vec3
	lat := Lattice{Periodic: periodic}
	if !triclinic {
		lx, ly, lz := bounds[0][1]-bounds[0][0], bounds[1][1]-bounds[1][0], bounds[2][1]-bounds[2][0]
		origin = Vec3{bounds[0][0], bounds[1][0], bounds[2][0]}
		lat.A = Vec3{lx, 0, 0}
		lat.B = Vec3{0, ly, 0}
		lat.C = Vec3{0, 0, lz}
	} else {
		xy, xz, yz := bounds[0][2], bounds[1][2], bounds[2][2]
		minXOff := min(0.0, xy, xz, xy+xz)
		maxXOff := max(0.0, xy, xz, xy+xz)
		xlo := bounds[0][0] - minXOff
		xhi := bounds[0][1] - maxXOff
		ylo := bounds[1][0] - min(0.0, yz)
		yhi := bounds[1][1] - max(0.0, yz)
		origin = Vec3{xlo, ylo, bounds[2][0]}
		lat.A = Vec3{xhi - xlo, 0, 0}
		lat.B = Vec3{xy, yhi - ylo, 0}
		lat.C = Vec3{xz, yz, bounds[2][1] - bounds[2][0]}
	}
	for _, v := range []float64{origin[0], origin[1], origin[2], lat.A[0], lat.B[0], lat.B[1], lat.C[0], lat.C[1], lat.C[2]} {
		if !isFinite(v) {
			return nil, parseErr("LAMMPSDump", boxLn, 1, "non-finite box origin or lattice extent")
		}
	}
	if lat.A[0] <= 0 || lat.B[1] <= 0 || lat.C[2] <= 0 {
		return nil, parseErr("LAMMPSDump", boxLn, 1, "box upper bounds must exceed lower bounds after triclinic recovery")
	}
	if _, err := computeReciprocalMetrics(lat); err != nil {
		return nil, parseErr("LAMMPSDump", boxLn, 1, "degenerate simulation box: %v", err)
	}

	atomsHeader, atomsLn, err := nextLAMMPSLine(lr)
	if err != nil {
		return nil, lammpsNextErr(err, lim, atomsLn, "expected ITEM: ATOMS header")
	}
	atomFields := strings.Fields(atomsHeader)
	if len(atomFields) < 3 || atomFields[0] != "ITEM:" || atomFields[1] != "ATOMS" {
		return nil, parseErr("LAMMPSDump", atomsLn, 1, "expected ITEM: ATOMS with column names, got %q", strings.TrimSpace(atomsHeader))
	}
	cols := atomFields[2:]
	if len(cols) > maxLoopColumns {
		return nil, limitErr("LAMMPS dump columns", maxLoopColumns, int64(len(cols)))
	}
	colIdx := make(map[string]int, len(cols))
	for i, name := range cols {
		if _, dup := colIdx[name]; dup {
			return nil, parseErr("LAMMPSDump", atomsLn, fieldColumn(atomsHeader, 2+i), "duplicate ATOMS column %q", name)
		}
		colIdx[name] = i
	}

	scaledIdx, cartIdx := [3]int{-1, -1, -1}, [3]int{-1, -1, -1}
	scaledPresent, cartPresent := 0, 0
	for k, name := range [3]string{"xs", "ys", "zs"} {
		if i, ok := colIdx[name]; ok {
			scaledIdx[k] = i
			scaledPresent++
		}
	}
	for k, name := range [3]string{"x", "y", "z"} {
		if i, ok := colIdx[name]; ok {
			cartIdx[k] = i
			cartPresent++
		}
	}
	if scaledPresent != 0 && scaledPresent != 3 {
		return nil, parseErr("LAMMPSDump", atomsLn, 1, "incomplete scaled coordinate columns xs/ys/zs")
	}
	if cartPresent != 0 && cartPresent != 3 {
		return nil, parseErr("LAMMPSDump", atomsLn, 1, "incomplete Cartesian coordinate columns x/y/z")
	}
	useScaled := scaledPresent == 3
	if !useScaled && cartPresent != 3 {
		return nil, parseErr("LAMMPSDump", atomsLn, 1, "ITEM: ATOMS must declare xs/ys/zs or x/y/z")
	}
	coordIdx := cartIdx
	if useScaled {
		coordIdx = scaledIdx
	}

	idIdx := -1
	if i, ok := colIdx["id"]; ok {
		idIdx = i
	}
	elementIdx := -1
	if i, ok := colIdx["element"]; ok {
		elementIdx = i
	}
	labelIdx := elementIdx
	if labelIdx < 0 {
		if i, ok := colIdx["typelabel"]; ok {
			labelIdx = i
		} else if i, ok := colIdx["type"]; ok {
			labelIdx = i
		} else {
			labelIdx = idIdx
		}
	}

	count := int(count64)
	atoms := make([]Atom, 0, count)
	var seenIDs map[BaseCellAtomID]struct{}
	if idIdx >= 0 {
		seenIDs = make(map[BaseCellAtomID]struct{}, count)
	}
	for idx := 0; idx < count; idx++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, rowLn, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("LAMMPSDump", rowLn, 1, "expected %d atom records, found %d before EOF", count, idx)
			}
			return nil, lammpsStreamErr(err, lim, rowLn)
		}
		f := strings.Fields(raw)
		if len(f) != len(cols) {
			return nil, parseErr("LAMMPSDump", rowLn, 1, "atom row has %d fields, ITEM: ATOMS declares %d", len(f), len(cols))
		}

		var raw3 [3]float64
		for k, ci := range coordIdx {
			v, err := parseFiniteFloat(f[ci])
			if err != nil {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, ci), "invalid coordinate %q", f[ci])
			}
			raw3[k] = v
		}
		var pos Vec3
		var frac Fractional
		if useScaled {
			frac = Fractional{raw3[0], raw3[1], raw3[2]}
			p := lat.FractionalToCartesian(frac)
			pos = Vec3{p[0] + origin[0], p[1] + origin[1], p[2] + origin[2]}
		} else {
			pos = Vec3{raw3[0], raw3[1], raw3[2]}
			rel := Vec3{pos[0] - origin[0], pos[1] - origin[1], pos[2] - origin[2]}
			var err error
			frac, err = lat.CartesianToFractional(rel)
			if err != nil {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, coordIdx[0]), "cannot convert position to fractional coordinates: %v", err)
			}
		}
		for _, v := range pos {
			if !isFinite(v) {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, coordIdx[0]), "non-finite Cartesian position")
			}
		}
		for _, v := range frac {
			if !isFinite(v) {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, coordIdx[0]), "non-finite fractional coordinate")
			}
		}

		id := BaseCellAtomID(idx)
		if idIdx >= 0 {
			id64, err := parseDecimalUint(f[idIdx], 32)
			if err != nil {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, idIdx), "id must be a non-negative uint32 integer, got %q", f[idIdx])
			}
			id = BaseCellAtomID(id64)
			if _, dup := seenIDs[id]; dup {
				return nil, parseErr("LAMMPSDump", rowLn, fieldColumn(raw, idIdx), "duplicate atom id %d", id64)
			}
			seenIDs[id] = struct{}{}
		}

		label := ""
		if labelIdx >= 0 {
			label = f[labelIdx]
		}
		elem := ElementUnknown
		if elementIdx >= 0 {
			if e, ok := parseXYZElement(f[elementIdx]); ok {
				elem = e
			}
		}

		atoms = append(atoms, Atom{
			ID:            id,
			SourceSite:    SourceSiteID(idx),
			Element:       elem,
			Label:         label,
			Position:      pos,
			Fractional:    frac,
			HasFractional: true,
		})
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, err = io.Copy(io.Discard, br)
	if err != nil {
		if errors.Is(err, errByteLimit) {
			return nil, limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
		}
		return nil, parseErr("LAMMPSDump", lr.line+1, 1, "read error: %v", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	cell := lat
	return &Structure{
		Epoch: 0,
		Atoms: atoms,
		Bonds: nil,
		Cell:  &cell,
	}, nil
}

func nextLAMMPSLine(lr *xyzLineReader) (string, int, error) {
	for {
		s, ln, err := lr.next()
		if err != nil {
			return "", ln, err
		}
		if strings.TrimSpace(s) != "" {
			return s, ln, nil
		}
	}
}

func lammpsStreamErr(err error, lim Limits, line int) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
	}
	var pe *ParseError
	if errors.As(err, &pe) {
		return err
	}
	return parseErr("LAMMPSDump", line, 1, "read error: %v", err)
}

func lammpsNextErr(err error, lim Limits, line int, what string) error {
	if errors.Is(err, io.EOF) {
		return parseErr("LAMMPSDump", line, 1, "%s before EOF", what)
	}
	return lammpsStreamErr(err, lim, line)
}
