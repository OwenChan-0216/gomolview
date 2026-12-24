package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
)

// ParseExtXYZ parses one bounded extended XYZ frame from r. It honors ctx
// cancellation and enforces Limits before allocating atom storage; zero fields
// in limits select DefaultLimits, and negative fields return an error. MaxBytes
// bounds total bytes read and individual lines are bounded by 1 MiB (or MaxBytes
// when smaller).
//
// Supported extended XYZ subset:
//   - Line 1 is a single non-negative integer atom count and line 2 contains
//     whitespace-separated key=value pairs with optional spaces around '='.
//     Values may be bare (no whitespace), double- or single-quoted (backslash
//     escapes the following character, with \n encoding a newline), or [ ]
//     arrays. Duplicate keys, bare flags without '=', and unterminated or
//     malformed quoted values are rejected. Other metadata keys are ignored.
//   - Properties is required and is a colon-separated list of name:type:count
//     triplets where type is S, I, R, or L and count is a positive integer. It
//     must declare species:S:1 and pos:R:3 exactly once. An optional id:I:1
//     column supplies non-negative uint32 Atom.ID values, which must be unique;
//     without id, Atom.ID is the 0-based row index. SourceSite is always the
//     0-based atom row index. Atom.Label holds the species token.
//   - Lattice, when present, must contain exactly nine finite decimal numbers:
//     A_x A_y A_z B_x B_y B_z C_x C_y C_z (each lattice vector is a column of
//     the 3x3 matrix, listed in column-major order). The vectors must span a
//     non-degenerate cell. Coordinates are Cartesian Angstroms and Position is
//     not wrapped into the cell; Fractional is also computed when Cell is set.
//     Lattice without pbc defaults to all three axes periodic. pbc requires
//     three logical values (T/F or true/false, case-insensitive); without
//     Lattice only all-false pbc is accepted and Cell is nil.
//   - Each atom row has exactly the number of whitespace-separated simple
//     tokens declared by Properties. Declared R, I, L, and S columns are
//     syntax-checked according to their declared type; R values must be finite
//     decimal numbers (optional d/D exponent accepted; NaN, Inf, hex, and
//     underscores are rejected). Blank lines are not skipped inside atom rows,
//     and non-blank trailing content after the declared atom count is rejected.
//
// Returned atoms have OccupancyKnown=false, SymmetryOperation=0, and Bonds is
// empty. Use InferBonds to derive distance-based bonds.
func ParseExtXYZ(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: "ExtXYZ"}

	countLine, lineNum, err := lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("ExtXYZ", lineNum, 1, "missing atom count line")
		}
		return nil, xyzLineError(err, lim.MaxBytes, lineNum)
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != 1 {
		return nil, parseErr("ExtXYZ", lineNum, 1, "atom count line must contain one integer, got %q", strings.TrimSpace(countLine))
	}
	count64, err := strconv.ParseInt(countFields[0], 10, 64)
	if err != nil || count64 < 0 {
		return nil, parseErr("ExtXYZ", lineNum, 1, "invalid non-negative atom count %q", countFields[0])
	}
	if count64 > int64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), count64)
	}
	if count64 > int64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), count64)
	}

	comment, lineNum, err := lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("ExtXYZ", lineNum, 1, "missing metadata line after atom count %d", count64)
		}
		return nil, xyzLineError(err, lim.MaxBytes, lineNum)
	}
	meta, err := parseExtXYZMetadata(comment, lineNum)
	if err != nil {
		return nil, err
	}

	propsVal, ok := meta["Properties"]
	if !ok {
		return nil, parseErr("ExtXYZ", lineNum, 1, "missing required Properties metadata")
	}
	schema, err := parseExtXYZProperties(propsVal)
	if err != nil {
		return nil, err
	}

	lat, hasLattice, err := parseExtXYZLattice(meta, propsVal.line)
	if err != nil {
		return nil, err
	}
	var cell *Lattice
	if hasLattice {
		latCopy := lat
		cell = &latCopy
	}

	count := int(count64)
	atoms := make([]Atom, 0, count)
	seenIDs := make(map[BaseCellAtomID]struct{}, count)
	for len(atoms) < count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("ExtXYZ", ln, 1, "expected %d atom records, found %d before EOF", count, len(atoms))
			}
			return nil, xyzLineError(err, lim.MaxBytes, ln)
		}
		fields := strings.Fields(raw)
		if len(fields) != schema.total {
			return nil, parseErr("ExtXYZ", ln, 1, "atom row has %d fields, Properties declares %d", len(fields), schema.total)
		}
		for _, col := range schema.cols {
			if err := validateExtXYZColumns(fields[col.offset:col.offset+col.count], col.typ); err != nil {
				return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, col.offset), "invalid %c property %q: %v", col.typ, col.name, err)
			}
		}

		species := fields[schema.speciesOffset]
		elem, ok := parseXYZElement(species)
		if !ok {
			return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.speciesOffset), "unknown species %q", species)
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			v, err := parseExtXYZReal(fields[schema.posOffset+k])
			if err != nil {
				return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.posOffset+k), "invalid coordinate %q", fields[schema.posOffset+k])
			}
			pos[k] = v
		}

		idx := len(atoms)
		atomID := BaseCellAtomID(idx)
		if schema.hasID {
			id64, err := parseDecimalUint(fields[schema.idOffset], 32)
			if err != nil {
				return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.idOffset), "id must be a non-negative uint32 integer, got %q", fields[schema.idOffset])
			}
			atomID = BaseCellAtomID(id64)
			if _, dup := seenIDs[atomID]; dup {
				return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.idOffset), "duplicate atom id %d", id64)
			}
		}
		seenIDs[atomID] = struct{}{}

		a := Atom{
			ID:            atomID,
			SourceSite:    SourceSiteID(idx),
			Element:       elem,
			Label:         species,
			Position:      pos,
			HasFractional: false,
		}
		if hasLattice {
			frac, err := lat.CartesianToFractional(pos)
			if err != nil {
				return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.posOffset), "cannot convert position to fractional coordinates: %v", err)
			}
			for _, v := range frac {
				if !isFinite(v) {
					return nil, parseErr("ExtXYZ", ln, fieldColumn(raw, schema.posOffset), "non-finite fractional coordinates")
				}
			}
			a.Fractional = frac
			a.HasFractional = true
		}
		atoms = append(atoms, a)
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
		if strings.TrimSpace(raw) != "" {
			return nil, parseErr("ExtXYZ", ln, 1, "unexpected extra atom data after declared %d atoms", count)
		}
	}

	return &Structure{
		Epoch: 0,
		Atoms: atoms,
		Bonds: nil,
		Cell:  cell,
	}, nil
}

type extXYZHeaderValue struct {
	text string
	line int
	col  int
}

func parseExtXYZMetadata(line string, lineNum int) (map[string]extXYZHeaderValue, error) {
	out := make(map[string]extXYZHeaderValue)
	pos := 0
	for {
		for pos < len(line) && isExtXYZSpace(line[pos]) {
			pos++
		}
		if pos >= len(line) {
			return out, nil
		}
		keyCol := pos + 1
		var key string
		if line[pos] == '"' || line[pos] == '\'' {
			val, next, err := readExtXYZQuoted(line, pos, lineNum)
			if err != nil {
				return nil, err
			}
			key, pos = val, next
		} else {
			start := pos
			for pos < len(line) && !isExtXYZSpace(line[pos]) && line[pos] != '=' {
				if line[pos] == '"' || line[pos] == '\'' {
					return nil, parseErr("ExtXYZ", lineNum, pos+1, "unexpected quote inside bare key")
				}
				pos++
			}
			key = line[start:pos]
		}
		if key == "" || strings.IndexFunc(key, func(r rune) bool { return r == ' ' || r == '\t' || r == '=' || r == '\n' }) >= 0 {
			return nil, parseErr("ExtXYZ", lineNum, keyCol, "invalid metadata key %q", key)
		}
		for pos < len(line) && isExtXYZSpace(line[pos]) {
			pos++
		}
		if pos >= len(line) || line[pos] != '=' {
			return nil, parseErr("ExtXYZ", lineNum, pos+1, "expected '=' after metadata key %q", key)
		}
		pos++
		for pos < len(line) && isExtXYZSpace(line[pos]) {
			pos++
		}
		if pos >= len(line) {
			return nil, parseErr("ExtXYZ", lineNum, pos+1, "metadata key %q is missing its value", key)
		}

		valCol := pos + 1
		var val string
		switch line[pos] {
		case '"', '\'':
			var next int
			var err error
			val, next, err = readExtXYZQuoted(line, pos, lineNum)
			if err != nil {
				return nil, err
			}
			pos = next
			valCol = valCol + 1
			if pos < len(line) && !isExtXYZSpace(line[pos]) {
				return nil, parseErr("ExtXYZ", lineNum, pos+1, "unexpected character after quoted value of %q", key)
			}
		case '[', '{':
			start := pos
			next, err := skipExtXYZContainer(line, pos, lineNum)
			if err != nil {
				return nil, err
			}
			pos = next
			val = line[start:pos]
			if pos < len(line) && !isExtXYZSpace(line[pos]) {
				return nil, parseErr("ExtXYZ", lineNum, pos+1, "unexpected character after array value of %q", key)
			}
		default:
			start := pos
			for pos < len(line) && !isExtXYZSpace(line[pos]) {
				if line[pos] == '"' || line[pos] == '\'' {
					return nil, parseErr("ExtXYZ", lineNum, pos+1, "unexpected quote inside bare value of %q", key)
				}
				pos++
			}
			val = line[start:pos]
		}
		if _, dup := out[key]; dup {
			return nil, parseErr("ExtXYZ", lineNum, keyCol, "duplicate metadata key %q", key)
		}
		out[key] = extXYZHeaderValue{text: val, line: lineNum, col: valCol}
	}
}

func readExtXYZQuoted(line string, start int, lineNum int) (string, int, error) {
	quote := line[start]
	openCol := start + 1
	pos := start + 1
	var b strings.Builder
	for pos < len(line) {
		c := line[pos]
		if c == '\\' {
			if pos+1 >= len(line) {
				return "", 0, parseErr("ExtXYZ", lineNum, pos+1, "unterminated escape in quoted value")
			}
			next := line[pos+1]
			if next == 'n' {
				b.WriteByte('\n')
			} else {
				b.WriteByte(next)
			}
			pos += 2
			continue
		}
		pos++
		if c == quote {
			return b.String(), pos, nil
		}
		b.WriteByte(c)
	}
	return "", 0, parseErr("ExtXYZ", lineNum, openCol, "unterminated quoted value")
}

func skipExtXYZContainer(line string, start int, lineNum int) (int, error) {
	var closers []byte
	for pos := start; pos < len(line); pos++ {
		c := line[pos]
		switch c {
		case '[', '{':
			if c == '[' {
				closers = append(closers, ']')
			} else {
				closers = append(closers, '}')
			}
		case ']', '}':
			if len(closers) == 0 || closers[len(closers)-1] != c {
				return 0, parseErr("ExtXYZ", lineNum, pos+1, "mismatched array bracket")
			}
			closers = closers[:len(closers)-1]
			if len(closers) == 0 {
				return pos + 1, nil
			}
		case '"', '\'':
			_, next, err := readExtXYZQuoted(line, pos, lineNum)
			if err != nil {
				return 0, err
			}
			pos = next - 1
		}
	}
	return 0, parseErr("ExtXYZ", lineNum, start+1, "unterminated array metadata value")
}

func isExtXYZSpace(b byte) bool {
	return b == ' ' || b == '\t'
}

type extXYZPropertyColumn struct {
	name   string
	typ    byte
	offset int
	count  int
}

type extXYZSchema struct {
	cols          []extXYZPropertyColumn
	total         int
	speciesOffset int
	posOffset     int
	idOffset      int
	hasID         bool
}

func parseExtXYZProperties(v extXYZHeaderValue) (extXYZSchema, error) {
	parts := strings.Split(v.text, ":")
	if len(parts) == 0 || len(parts)%3 != 0 {
		return extXYZSchema{}, parseErr("ExtXYZ", v.line, v.col, "Properties must be name:type:count triplets, got %q", v.text)
	}
	var schema extXYZSchema
	seen := make(map[string]bool, len(parts)/3)
	offsetInValue := 0
	speciesCount := 0
	posCount := 0
	for i := 0; i < len(parts); i += 3 {
		name, typText, countText := parts[i], parts[i+1], parts[i+2]
		col := v.col + offsetInValue
		offsetInValue += len(name) + 1 + len(typText) + 1 + len(countText) + 1
		if name == "" || strings.IndexFunc(name, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }) >= 0 {
			return extXYZSchema{}, parseErr("ExtXYZ", v.line, col, "invalid property name %q", name)
		}
		if seen[name] {
			return extXYZSchema{}, parseErr("ExtXYZ", v.line, col, "duplicate property name %q", name)
		}
		seen[name] = true
		if len(typText) != 1 || !strings.ContainsRune("SIRL", rune(typText[0])) {
			return extXYZSchema{}, parseErr("ExtXYZ", v.line, col+len(name)+1, "unsupported property type %q for %q", typText, name)
		}
		count64, err := parseDecimalUint(countText, 31)
		if err != nil || count64 == 0 || count64 > maxLineBytes {
			return extXYZSchema{}, parseErr("ExtXYZ", v.line, col+len(name)+len(typText)+2, "property count %q must be a positive integer", countText)
		}
		count := int(count64)
		if schema.total > maxLineBytes-count {
			return extXYZSchema{}, limitErr("ExtXYZ columns per row", maxLineBytes, int64(schema.total+count))
		}
		pc := extXYZPropertyColumn{name: name, typ: typText[0], offset: schema.total, count: count}
		schema.cols = append(schema.cols, pc)
		schema.total += count

		switch name {
		case "species":
			speciesCount++
			if pc.typ != 'S' || pc.count != 1 {
				return extXYZSchema{}, parseErr("ExtXYZ", v.line, col, "species property must have type S and count 1")
			}
			schema.speciesOffset = pc.offset
		case "pos":
			posCount++
			if pc.typ != 'R' || pc.count != 3 {
				return extXYZSchema{}, parseErr("ExtXYZ", v.line, col, "pos property must have type R and count 3")
			}
			schema.posOffset = pc.offset
		case "id":
			if pc.typ != 'I' || pc.count != 1 {
				return extXYZSchema{}, parseErr("ExtXYZ", v.line, col, "id property must have type I and count 1")
			}
			schema.hasID = true
			schema.idOffset = pc.offset
		}
	}
	if speciesCount == 0 || posCount == 0 {
		return extXYZSchema{}, parseErr("ExtXYZ", v.line, v.col, "Properties must declare species and pos")
	}
	return schema, nil
}

func parseExtXYZLattice(meta map[string]extXYZHeaderValue, commentLine int) (Lattice, bool, error) {
	latVal, hasLattice := meta["Lattice"]
	pbcVal, hasPBC := meta["pbc"]

	var periodic [3]bool
	if hasLattice {
		periodic = [3]bool{true, true, true}
	}
	if hasPBC {
		fields := strings.Fields(pbcVal.text)
		if len(fields) != 3 {
			return Lattice{}, false, parseErr("ExtXYZ", pbcVal.line, pbcVal.col, "pbc must contain three logical values, got %q", pbcVal.text)
		}
		for i, f := range fields {
			b, ok := parseExtXYZBool(f)
			if !ok {
				return Lattice{}, false, parseErr("ExtXYZ", pbcVal.line, pbcVal.col, "invalid pbc logical value %q", f)
			}
			periodic[i] = b
		}
	}
	if !hasLattice {
		if periodic != ([3]bool{}) {
			return Lattice{}, false, parseErr("ExtXYZ", commentLine, 1, "periodic pbc requires Lattice metadata")
		}
		return Lattice{}, false, nil
	}

	fields := strings.Fields(latVal.text)
	if len(fields) != 9 {
		return Lattice{}, false, parseErr("ExtXYZ", latVal.line, latVal.col, "Lattice must contain exactly 9 values in column-vector order, got %d", len(fields))
	}
	var nums [9]float64
	for i, f := range fields {
		v, err := parseExtXYZReal(f)
		if err != nil {
			return Lattice{}, false, parseErr("ExtXYZ", latVal.line, latVal.col, "invalid Lattice value %q", f)
		}
		nums[i] = v
	}
	lat := Lattice{
		A:        Vec3{nums[0], nums[1], nums[2]},
		B:        Vec3{nums[3], nums[4], nums[5]},
		C:        Vec3{nums[6], nums[7], nums[8]},
		Periodic: periodic,
	}
	if _, err := computeReciprocalMetrics(lat); err != nil {
		return Lattice{}, false, parseErr("ExtXYZ", latVal.line, latVal.col, "degenerate Lattice: %v", err)
	}
	return lat, true, nil
}

func parseExtXYZReal(s string) (float64, error) {
	if strings.ContainsAny(s, "dD") {
		s = strings.NewReplacer("d", "e", "D", "e").Replace(s)
	}
	return parseFiniteFloat(s)
}

func parseExtXYZBool(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "t", "true":
		return true, true
	case "f", "false":
		return false, true
	default:
		return false, false
	}
}

func validateExtXYZColumns(vals []string, typ byte) error {
	for _, s := range vals {
		switch typ {
		case 'S':
			if s == "" {
				return errors.New("empty string property")
			}
		case 'I':
			if _, err := strconv.ParseInt(s, 10, 64); err != nil || strings.Contains(s, "_") {
				return errors.New("invalid decimal integer")
			}
		case 'R':
			if _, err := parseExtXYZReal(s); err != nil {
				return err
			}
		case 'L':
			if _, ok := parseExtXYZBool(s); !ok {
				return errors.New("invalid logical value")
			}
		}
	}
	return nil
}
