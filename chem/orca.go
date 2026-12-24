package chem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ORCAOptions configures ParseORCA external coordinate resolution. The zero
// value is sufficient for inline * xyz inputs.
type ORCAOptions struct {
	// ResolveXYZ opens the external XYZ coordinate source requested by a
	// "* xyzfile <charge> <mult> <filename>" block and returns a reader plus an
	// optional closer. The caller owns all file-system and path-safety policy;
	// ParseORCA never opens files itself and passes name to ResolveXYZ verbatim
	// (without surrounding quotes).
	//
	// ParseORCA checks ctx before and after ResolveXYZ and closes the external
	// source exactly once after reading it: closer is closed when non-nil, and
	// otherwise reader is closed if it implements io.Closer. A non-nil closer
	// returned alongside an error is also closed. ResolveXYZ is required only
	// when a * xyzfile block is present; encountering xyzfile with a nil
	// ResolveXYZ returns a *ParseError naming the missing callback.
	ResolveXYZ func(name string) (io.Reader, io.Closer, error)
}

// ORCAParseOptions is an alias for ORCAOptions.
type ORCAParseOptions = ORCAOptions

// ParseORCA parses one bounded Cartesian ORCA input job from r into Cartesian
// Angstrom positions. It honors ctx cancellation and enforces Limits on the
// main input; zero Limits fields select DefaultLimits and negative fields
// return an error. MaxBytes bounds total main-input bytes read (and external
// XYZ bytes separately) and individual lines are bounded by 1 MiB (or MaxBytes
// when smaller). At most one ORCAOptions value may be passed; omitting it uses
// the zero options.
//
// Supported subset:
//   - Coordinate blocks are exactly "* xyz <charge> <mult> ... *" and
//     "* xyzfile <charge> <mult> <filename>". Exactly one coordinate source is
//     accepted per job: multiple blocks, mixed coordinate sources, $new_job
//     sections, internal coordinate types (int, internal, gzmt, gzmtfile), and
//     parameterized or extra header arguments are rejected. Inline rows must
//     contain exactly 4 fields (or 5 for point charges); extra trailing or
//     parameter rows inside the block are rejected. Surrounding matching
//     quotes around a single-token xyzfile filename are stripped.
//   - Length units default to Angstrom and may be set by exact keyword tokens
//     on ! keyword lines (Bohr/Bohrs or Ang/Angs/Angstrom/Angstroms, also
//     Units=<unit>) or by "Units <unit>" (or Units=<unit>) in a %coords block
//     that has no inline coords subblock (CTyp, when present, must be xyz).
//     Changing units after a coordinate block is rejected. The Bohr conversion
//     factor is 0.529177210903 Angstrom. Units apply to inline and external
//     coordinates.
//   - External xyzfile sources must be standard XYZ: an atom-count line, a
//     required comment line (ignored), exactly count non-blank atom rows, and
//     only blank lines thereafter. Atom rows accept the same labels as inline
//     rows. External *ParseError Line/Column positions are relative to the
//     external XYZ content, and the wrapping error names the xyzfile filename;
//     errors.As still finds *ParseError and *LimitError. ParseError positions
//     for main-input errors are relative to the main input.
//   - Labels are element symbols (D maps to H) or atomic numbers 1..118;
//     dummy atoms (DA, X, Xx), ghost atoms (El: with a real element symbol or
//     number before ':'), and point charges map to ElementUnknown with the
//     source label in Atom.Label. Point charges use ORCA's "Q charge x y z"
//     layout "Q <charge> <x> <y> <z>" (five whitespace-separated tokens):
//     the charge token (second token, index 1) is validated as a finite
//     decimal number (not stored, since Structure has no charge field) and
//     coordinates come from the third through fifth tokens (indices 2..4).
//     Embedding-potential '>' labels and other special modifiers are rejected.
//     Charge and multiplicity in the block header are validated (int32 charge,
//     multiplicity >= 1) and not stored.
//
// Other non-coordinate ORCA directives (%pal, %basis, %geom settings, etc.)
// outside coordinate blocks are ignored, but at least one coordinate source
// producing at least one atom is required. The returned Structure has Cell ==
// nil, no bonds, sequential ID and SourceSite values 0..N-1, OccupancyKnown ==
// false, and HasFractional == false. Call InferBonds for real-element bonds.
func ParseORCA(ctx context.Context, r io.Reader, limits Limits, options ...ORCAOptions) (*Structure, error) {
	if ctx == nil {
		return nil, errors.New("chem: nil context")
	}
	if r == nil {
		return nil, errors.New("chem: nil reader")
	}
	if len(options) > 1 {
		return nil, errors.New("chem: ParseORCA accepts at most one ORCAOptions value")
	}
	opts := ORCAOptions{}
	if len(options) == 1 {
		opts = options[0]
	}
	lim, err := resolveLimits(limits)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	lr := newQMLineReader("ORCA", r, lim)
	scale := 1.0
	seenCoord := false
	var atoms []Atom

	applyUnit := func(newScale float64, line, col int) error {
		if seenCoord && newScale != scale {
			return parseErr("ORCA", line, col, "Units change after the coordinate block; specify Units before coordinates")
		}
		scale = newScale
		return nil
	}

	lastLine := 0
	for {
		raw, line, err := lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		lastLine = line
		clean := stripORCAComment(raw)
		trim := strings.TrimSpace(clean)
		if trim == "" {
			continue
		}

		switch {
		case strings.HasPrefix(trim, "!"):
			for _, tok := range strings.Fields(strings.TrimSpace(trim[1:])) {
				unitStr := tok
				if k, v, ok := strings.Cut(tok, "="); ok {
					if !strings.EqualFold(k, "units") {
						continue
					}
					unitStr = v
				}
				if s, ok := parseORCAKeywordUnit(unitStr); ok {
					if err := applyUnit(s, line, qmTokenColumn(raw, tok)); err != nil {
						return nil, err
					}
				}
			}
		case strings.HasPrefix(trim, "%"):
			fields := strings.Fields(trim)
			blockName := strings.TrimPrefix(fields[0], "%")
			if blockName == "" && len(fields) > 1 {
				blockName = fields[1]
			}
			if !strings.EqualFold(blockName, "coords") {
				continue
			}
			if err := parseORCACoordsUnits(ctx, lr, applyUnit); err != nil {
				return nil, err
			}
		case strings.HasPrefix(trim, "$"):
			first := strings.ToLower(strings.Fields(trim)[0])
			if first == "$new_job" || first == "$newjob" {
				return nil, parseErr("ORCA", line, fieldColumn(raw, 0), "multiple ORCA jobs ($new_job) are not supported")
			}
		case strings.HasPrefix(trim, "*"):
			if seenCoord {
				return nil, parseErr("ORCA", line, fieldColumn(raw, 0), "multiple or mixed coordinate blocks are not supported; expected exactly one * xyz or * xyzfile block")
			}
			blockAtoms, err := parseORCAStarBlock(ctx, lr, raw, line, clean, scale, lim, opts)
			if err != nil {
				return nil, err
			}
			atoms = blockAtoms
			seenCoord = true
		default:
			continue
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !seenCoord {
		return nil, parseErr("ORCA", qmMaxInt(lastLine, 1), 1, "input contains no * xyz or * xyzfile coordinate block")
	}
	if len(atoms) == 0 {
		return nil, parseErr("ORCA", qmMaxInt(lastLine, 1), 1, "coordinate source contains no atoms")
	}
	return &Structure{Atoms: atoms, Bonds: nil, Cell: nil}, nil
}

func parseORCACoordsUnits(ctx context.Context, lr *qmLineReader, applyUnit func(float64, int, int) error) error {
	for {
		innerRaw, innerLine, err := lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return parseErr("ORCA", innerLine, 1, "unterminated %%coords block (missing end)")
			}
			return err
		}
		innerTrim := strings.TrimSpace(stripORCAComment(innerRaw))
		if innerTrim == "" {
			continue
		}
		innerFields := strings.Fields(innerTrim)
		if strings.EqualFold(innerFields[0], "end") {
			return nil
		}
		key, eqVal, hasEq := strings.Cut(innerFields[0], "=")
		switch strings.ToLower(key) {
		case "units":
			val := eqVal
			if !hasEq && len(innerFields) >= 2 {
				val = innerFields[1]
			}
			s, ok := parseQMUnit(val)
			if !ok {
				return parseErr("ORCA", innerLine, fieldColumn(innerRaw, 1), "invalid %%coords Units value %q", val)
			}
			if err := applyUnit(s, innerLine, fieldColumn(innerRaw, 0)); err != nil {
				return err
			}
		case "ctyp", "ctype":
			val := eqVal
			if !hasEq && len(innerFields) >= 2 {
				val = innerFields[1]
			}
			if !strings.EqualFold(val, "xyz") {
				return parseErr("ORCA", innerLine, fieldColumn(innerRaw, 0), "unsupported %%coords CTyp %q; only xyz is supported and inline %%coords coordinates are not read", val)
			}
		case "coords":
			return parseErr("ORCA", innerLine, fieldColumn(innerRaw, 0), "inline %%coords coordinate data is not supported; use a * xyz block")
		}
	}
}

func qmMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func parseORCAKeywordUnit(token string) (float64, bool) {
	switch strings.ToLower(token) {
	case "ang", "angs", "angstrom", "angstroms", "bohr", "bohrs":
		return parseQMUnit(token)
	default:
		return 0, false
	}
}

func stripORCAComment(line string) string {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '#':
			return line[:i]
		}
	}
	return line
}

func parseORCAStarBlock(ctx context.Context, lr *qmLineReader, headerRaw string, headerLine int, headerClean string, scale float64, lim Limits, opts ORCAOptions) ([]Atom, error) {
	fields := strings.Fields(headerClean)
	rest := fields[1:]
	if strings.HasPrefix(fields[0], "*") && len(fields[0]) > 1 {
		rest = append([]string{fields[0][1:]}, fields[1:]...)
	}
	if len(rest) < 3 {
		return nil, parseErr("ORCA", headerLine, fieldColumn(headerRaw, 1), "coordinate block header requires '* <xyz|xyzfile> <charge> <mult>'")
	}
	ctype := strings.ToLower(rest[0])
	ctypeCol := qmTokenColumn(headerRaw, rest[0])

	switch ctype {
	case "int", "internal", "gzmt", "gzmtfile":
		return nil, parseErr("ORCA", headerLine, ctypeCol, "unsupported coordinate type %q: only Cartesian * xyz and * xyzfile are supported (int, internal, and gzmt are rejected)", rest[0])
	case "xyz":
		if len(rest) != 3 {
			return nil, parseErr("ORCA", headerLine, ctypeCol, "expected '* xyz <charge> <mult>' without extra or parameterized arguments, got %d arguments after *", len(rest))
		}
		chargeCol := fieldColumn(headerRaw, orcaFieldIndexOf(fields, rest[1]))
		multCol := fieldColumn(headerRaw, orcaFieldIndexOf(fields, rest[2]))
		if err := parseQMChargeMult(rest[1], rest[2]); err != nil {
			col := chargeCol
			if strings.HasPrefix(strings.ToLower(err.Error()), "invalid multiplicity") {
				col = multCol
			}
			return nil, parseErr("ORCA", headerLine, col, "%v", err)
		}
		return parseORCAInlineBody(ctx, lr, scale, lim)
	case "xyzfile":
		if len(rest) != 4 {
			return nil, parseErr("ORCA", headerLine, ctypeCol, "expected '* xyzfile <charge> <mult> <filename>' with an explicit single-token filename, got %d arguments after *", len(rest))
		}
		chargeCol := fieldColumn(headerRaw, orcaFieldIndexOf(fields, rest[1]))
		multCol := fieldColumn(headerRaw, orcaFieldIndexOf(fields, rest[2]))
		if err := parseQMChargeMult(rest[1], rest[2]); err != nil {
			col := chargeCol
			if strings.HasPrefix(strings.ToLower(err.Error()), "invalid multiplicity") {
				col = multCol
			}
			return nil, parseErr("ORCA", headerLine, col, "%v", err)
		}
		name := unquoteORCAFilename(rest[3])
		nameCol := fieldColumn(headerRaw, orcaFieldIndexOf(fields, rest[3]))
		if name == "" {
			return nil, parseErr("ORCA", headerLine, nameCol, "xyzfile filename must not be empty")
		}
		if opts.ResolveXYZ == nil {
			return nil, parseErr("ORCA", headerLine, nameCol, "xyzfile %q requires a non-nil ORCAOptions.ResolveXYZ callback", name)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		reader, closer, rerr := opts.ResolveXYZ(name)
		if ctxErr := ctx.Err(); ctxErr != nil {
			closeErr := closeORCAExternal(reader, closer)
			return nil, errors.Join(ctxErr, closeErr)
		}
		if rerr != nil {
			closeErr := closeORCAExternal(reader, closer)
			return nil, errors.Join(fmt.Errorf("chem: ORCA xyzfile %q (line %d) could not be resolved: %w", name, headerLine, rerr), closeErr)
		}
		if reader == nil {
			closeErr := closeORCAExternal(reader, closer)
			return nil, errors.Join(parseErr("ORCA", headerLine, nameCol, "ResolveXYZ(%q) returned a nil reader", name), closeErr)
		}
		atoms, perr := parseORCAExternalXYZ(ctx, reader, lim, scale)
		cerr := closeORCAExternal(reader, closer)
		if cerr != nil {
			cerr = fmt.Errorf("chem: ORCA xyzfile %q: close external coordinates: %w", name, cerr)
		}
		if perr != nil || cerr != nil {
			var wrapErr error
			if perr != nil {
				wrapErr = fmt.Errorf("chem: ORCA xyzfile %q: %w", name, perr)
			}
			return nil, errors.Join(wrapErr, cerr)
		}
		return atoms, nil
	default:
		return nil, parseErr("ORCA", headerLine, ctypeCol, "unsupported ORCA coordinate block type %q (supported: xyz, xyzfile)", rest[0])
	}
}

func orcaFieldIndexOf(fields []string, token string) int {
	for i, f := range fields {
		if f == token {
			return i
		}
	}
	return 1
}

func unquoteORCAFilename(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func closeORCAExternal(reader io.Reader, closer io.Closer) error {
	if closer != nil {
		return closer.Close()
	}
	if c, ok := reader.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

func parseORCAInlineBody(ctx context.Context, lr *qmLineReader, scale float64, lim Limits) ([]Atom, error) {
	atoms := make([]Atom, 0)
	for {
		raw, line, err := lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("ORCA", line, 1, "unterminated * xyz block (missing closing *)")
			}
			return nil, err
		}
		clean := stripORCAComment(raw)
		trim := strings.TrimSpace(clean)
		if trim == "" {
			continue
		}
		fields := strings.Fields(clean)
		if fields[0] == "*" {
			if len(fields) != 1 {
				return nil, parseErr("ORCA", line, 1, "unexpected tokens after closing '*' of * xyz block")
			}
			break
		}
		a, err := parseORCAAtomRow(clean, line, scale, len(atoms))
		if err != nil {
			return nil, err
		}
		if err := checkQMAtomLimit(lim, len(atoms)); err != nil {
			return nil, err
		}
		atoms = append(atoms, a)
	}
	if len(atoms) == 0 {
		return nil, parseErr("ORCA", lr.lastLn, 1, "* xyz block contains no atoms")
	}
	return atoms, nil
}

func parseORCAAtomRow(lineText string, line int, scale float64, index int) (Atom, error) {
	fields := strings.Fields(lineText)
	if len(fields) == 0 {
		return Atom{}, parseErr("ORCA", line, 1, "empty atom row")
	}
	label := fields[0]
	if strings.EqualFold(label, "q") {
		if len(fields) != 5 {
			return Atom{}, parseErr("ORCA", line, fieldColumn(lineText, 0), "point charge Q requires 'Q <charge> <x> <y> <z>' (5 fields), got %d fields", len(fields))
		}
		if _, err := parseFiniteFloat(fields[1]); err != nil {
			return Atom{}, parseErr("ORCA", line, fieldColumn(lineText, 1), "invalid point charge value %q (finite decimal number required)", fields[1])
		}
		return makeQMAtom("ORCA", lineText, line, fields, label, ElementUnknown, 2, scale, index)
	}

	if len(fields) != 4 {
		return Atom{}, parseErr("ORCA", line, fieldColumn(lineText, 0), "expected Cartesian row 'label x y z' (4 fields), got %d fields; internal and parameterized coordinates are not supported", len(fields))
	}
	elem, ok := parseORCALabel(label)
	if !ok {
		if strings.Contains(label, ">") {
			return Atom{}, parseErr("ORCA", line, fieldColumn(lineText, 0), "embedding-potential label %q is not supported", label)
		}
		return Atom{}, parseErr("ORCA", line, fieldColumn(lineText, 0), "unknown element or unsupported label %q", label)
	}
	return makeQMAtom("ORCA", lineText, line, fields, label, elem, 1, scale, index)
}

func parseORCALabel(label string) (Element, bool) {
	switch strings.ToUpper(label) {
	case "DA", "X", "XX":
		return ElementUnknown, true
	}
	if strings.HasSuffix(label, ":") {
		base := strings.TrimSuffix(label, ":")
		if _, ok := parseXYZElement(base); ok {
			return ElementUnknown, true
		}
		return ElementUnknown, false
	}
	return parseXYZElement(label)
}

func parseORCAExternalXYZ(ctx context.Context, r io.Reader, lim Limits, scale float64) ([]Atom, error) {
	lr := newQMLineReader("ORCA", r, lim)
	countLine, lineNum, err := lr.next(ctx)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("ORCA", lineNum, 1, "missing XYZ atom count line in external xyzfile")
		}
		return nil, err
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != 1 {
		return nil, parseErr("ORCA", lineNum, 1, "external XYZ atom count line must contain one integer, got %q", strings.TrimSpace(countLine))
	}
	count64, err := strconv.ParseInt(countFields[0], 10, 64)
	if err != nil || count64 < 0 {
		return nil, parseErr("ORCA", lineNum, 1, "invalid non-negative atom count %q in external xyzfile", countFields[0])
	}
	if count64 > int64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), count64)
	}
	if count64 > int64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), count64)
	}

	_, lineNum, err = lr.next(ctx)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("ORCA", lineNum, 1, "missing XYZ comment line in external xyzfile")
		}
		return nil, err
	}

	count := int(count64)
	atoms := make([]Atom, 0, count)
	for len(atoms) < count {
		raw, ln, err := lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("ORCA", ln, 1, "expected %d atom rows in external xyzfile, found %d before EOF", count, len(atoms))
			}
			return nil, err
		}
		clean := stripORCAComment(raw)
		if strings.TrimSpace(clean) == "" {
			continue
		}
		a, err := parseORCAAtomRow(clean, ln, scale, len(atoms))
		if err != nil {
			return nil, err
		}
		atoms = append(atoms, a)
	}

	for {
		raw, ln, err := lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if strings.TrimSpace(stripORCAComment(raw)) != "" {
			return nil, parseErr("ORCA", ln, 1, "unexpected extra content after declared %d atoms in external xyzfile", count)
		}
	}
	return atoms, nil
}
