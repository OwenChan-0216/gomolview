package chem

import (
	"context"
	"errors"
	"io"
	"strings"
)

// ParseGJF parses one bounded Gaussian Cartesian input (GJF) job from r into
// Cartesian Angstrom positions. It honors ctx cancellation and enforces Limits
// before atom slice growth; zero Limits fields select DefaultLimits and negative
// fields return an error. MaxBytes bounds total bytes read from r and individual
// lines are bounded by 1 MiB (or MaxBytes when smaller).
//
// Supported subset:
//   - Optional Link 0 directives before the route section, except checkpoint
//     directives (%chk, %oldchk), which are rejected. Input-include directives
//     (@file at the start of a non-blank line) are rejected everywhere.
//   - A route section starting with # and terminated by a blank line. Units
//     defaults to Angstrom and may be set with Units=Bohr, Units=AU, or
//     Units=Angstrom (case-insensitive; units=value and units(value) forms are
//     accepted). Z-matrix route keywords (z-matrix, zmat), checkpoint-dependent
//     routes (geom=check, geom=allcheck, guess=read), and unknown Units values
//     are rejected explicitly.
//   - A non-empty title section terminated by a blank line, then exactly two
//     integer fields "charge multiplicity" (int32 charge, multiplicity >= 1).
//     Charge and multiplicity are validated but not stored because Structure
//     has no fields for them.
//   - Cartesian atom rows "label x y z" until a blank line or EOF. Labels may be
//     element symbols (D maps to H), atomic numbers 1..118, or pseudo-atom labels
//     X (dummy), Bq (ghost), and 0 (dummy); pseudo labels get ElementUnknown and
//     retain the source label token in Atom.Label. Z-matrix or parameterized rows,
//     extra columns, and non-finite coordinates are rejected. PBC TV lines are
//     rejected both inside and after the geometry section, and any non-blank
//     content after a geometry-terminating blank line is rejected (no additional
//     sections, connectivity tables, multi-job inputs, or counterpoise blocks).
//
// The returned Structure has Cell == nil, no bonds, sequential ID and SourceSite
// values 0..N-1, OccupancyKnown == false, and HasFractional == false. Call
// InferBonds to derive bonds for real elements.
func ParseGJF(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	lr := newQMLineReader("GJF", r, lim)
	scale := 1.0

	var raw string
	var line int
	for {
		raw, line, err = lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("GJF", line, 1, "missing # route section")
			}
			return nil, err
		}
		trim := strings.TrimSpace(raw)
		if trim == "" {
			continue
		}
		if err := checkGJFSpecialDirectives(raw, trim, line); err != nil {
			return nil, err
		}
		if strings.HasPrefix(trim, "%") {
			continue
		}
		if strings.HasPrefix(trim, "#") {
			if err := checkGJFRouteLine(raw, line, &scale); err != nil {
				return nil, err
			}
			break
		}
		return nil, parseErr("GJF", line, 1, "expected Link 0 directive or # route line, got %q", trim)
	}

	for {
		raw, line, err = lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("GJF", line, 1, "route section is not terminated by a blank line")
			}
			return nil, err
		}
		trim := strings.TrimSpace(raw)
		if trim == "" {
			break
		}
		if err := checkGJFSpecialDirectives(raw, trim, line); err != nil {
			return nil, err
		}
		if err := checkGJFRouteLine(raw, line, &scale); err != nil {
			return nil, err
		}
	}

	titleCount := 0
	for {
		raw, line, err = lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("GJF", line, 1, "title section is not terminated by a blank line")
			}
			return nil, err
		}
		trim := strings.TrimSpace(raw)
		if trim == "" {
			break
		}
		if err := checkGJFSpecialDirectives(raw, trim, line); err != nil {
			return nil, err
		}
		titleCount++
	}
	if titleCount == 0 {
		return nil, parseErr("GJF", line, 1, "missing non-blank title line between route and charge/multiplicity")
	}

	chargeRaw, chargeLine, err := lr.next(ctx)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("GJF", chargeLine, 1, "missing charge/multiplicity line")
		}
		return nil, err
	}
	chargeTrim := strings.TrimSpace(chargeRaw)
	if err := checkGJFSpecialDirectives(chargeRaw, chargeTrim, chargeLine); err != nil {
		return nil, err
	}
	chargeFields := strings.Fields(chargeRaw)
	if len(chargeFields) != 2 {
		return nil, parseErr("GJF", chargeLine, 1, "charge/multiplicity line must contain exactly two integers, got %d fields", len(chargeFields))
	}
	if err := parseQMChargeMult(chargeFields[0], chargeFields[1]); err != nil {
		col := fieldColumn(chargeRaw, 0)
		if strings.HasPrefix(strings.ToLower(err.Error()), "invalid multiplicity") {
			col = fieldColumn(chargeRaw, 1)
		}
		return nil, parseErr("GJF", chargeLine, col, "%v", err)
	}

	atoms := make([]Atom, 0)
	geomStartLine := chargeLine + 1
	closedByBlank := false
	for {
		raw, line, err = lr.next(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		trim := strings.TrimSpace(raw)
		if trim == "" {
			closedByBlank = true
			break
		}
		if err := checkGJFSpecialDirectives(raw, trim, line); err != nil {
			return nil, err
		}
		fields := strings.Fields(raw)
		if strings.EqualFold(fields[0], "tv") {
			return nil, parseErr("GJF", line, fieldColumn(raw, 0), "PBC TV translation vectors are not supported (Cartesian molecular geometry only)")
		}
		if len(fields) != 4 {
			return nil, parseErr("GJF", line, 1, "expected Cartesian row 'label x y z' (4 fields), got %d fields; Z-matrix and parameterized coordinates are not supported", len(fields))
		}
		elem, ok := parseGJFElement(fields[0])
		if !ok {
			return nil, parseErr("GJF", line, fieldColumn(raw, 0), "unknown element or unsupported pseudo-atom label %q", fields[0])
		}
		if err := checkQMAtomLimit(lim, len(atoms)); err != nil {
			return nil, err
		}
		a, err := makeQMAtom("GJF", raw, line, fields, fields[0], elem, 1, scale, len(atoms))
		if err != nil {
			return nil, err
		}
		atoms = append(atoms, a)
	}

	if len(atoms) == 0 {
		return nil, parseErr("GJF", geomStartLine, 1, "Cartesian geometry section contains no atoms")
	}

	if closedByBlank {
		for {
			raw, line, err = lr.next(ctx)
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, err
			}
			trim := strings.TrimSpace(raw)
			if trim == "" {
				continue
			}
			fields := strings.Fields(trim)
			if len(fields) > 0 && strings.EqualFold(fields[0], "tv") {
				return nil, parseErr("GJF", line, fieldColumn(raw, 0), "PBC TV translation vectors are not supported")
			}
			if err := checkGJFSpecialDirectives(raw, trim, line); err != nil {
				return nil, err
			}
			return nil, parseErr("GJF", line, 1, "unexpected content after Cartesian geometry (additional sections, connectivity tables, and multiple jobs are not supported)")
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Structure{Atoms: atoms, Bonds: nil, Cell: nil}, nil
}

func parseGJFElement(label string) (Element, bool) {
	switch strings.ToLower(label) {
	case "x", "bq", "0":
		return ElementUnknown, true
	default:
		return parseXYZElement(label)
	}
}

func checkGJFSpecialDirectives(raw, trim string, line int) error {
	if strings.HasPrefix(trim, "@") {
		return parseErr("GJF", line, fieldColumn(raw, 0), "external input inclusion (@file) is not supported")
	}
	if strings.HasPrefix(trim, "%") {
		rest := strings.TrimSpace(strings.TrimPrefix(trim, "%"))
		end := len(rest)
		for i := 0; i < len(rest); i++ {
			if rest[i] == '=' || rest[i] == ' ' || rest[i] == '\t' {
				end = i
				break
			}
		}
		key := strings.ToLower(rest[:end])
		if key == "chk" || key == "oldchk" || key == "include" {
			return parseErr("GJF", line, fieldColumn(raw, 0), "checkpoint or external-file Link 0 directive %q is not supported", strings.TrimSpace(rest[:end]))
		}
	}
	return nil
}

func checkGJFRouteLine(raw string, line int, scale *float64) error {
	for _, tok := range splitGJFRouteTokens(raw) {
		lower := strings.ToLower(tok)
		col := qmTokenColumn(raw, tok)
		if strings.Contains(lower, "z-matrix") || strings.Contains(lower, "zmat") {
			return parseErr("GJF", line, col, "Z-matrix input is not supported (route token %q); use Cartesian coordinates", tok)
		}
		key, val, hasVal := parseGJFRouteKV(lower)
		if key == "geom" && hasVal {
			first := strings.TrimSpace(strings.Split(val, ",")[0])
			if first == "check" || first == "allcheck" {
				return parseErr("GJF", line, col, "reading geometry from a checkpoint (%s) is not supported", tok)
			}
		}
		if key == "guess" && hasVal {
			first := strings.TrimSpace(strings.Split(val, ",")[0])
			if first == "read" {
				return parseErr("GJF", line, col, "guess=read requires a checkpoint and is not supported")
			}
		}
		if key == "units" && hasVal {
			s, ok := parseQMUnit(val)
			if !ok {
				return parseErr("GJF", line, col, "unsupported route Units value %q (expected Angstrom or Bohr)", val)
			}
			*scale = s
		}
	}
	return nil
}

func parseGJFRouteKV(lowerToken string) (string, string, bool) {
	t := strings.Trim(lowerToken, "(),")
	if i := strings.IndexByte(t, '='); i > 0 {
		val := strings.Trim(t[i+1:], "()\"'")
		return t[:i], val, val != ""
	}
	if i := strings.IndexByte(t, '('); i > 0 {
		val := strings.Trim(t[i+1:], "()\"'")
		return t[:i], val, val != ""
	}
	return t, "", false
}

func splitGJFRouteTokens(line string) []string {
	var tokens []string
	start := -1
	depth := 0
	var quote byte
	flush := func(end int) {
		if start >= 0 {
			if tok := strings.TrimSpace(line[start:end]); tok != "" {
				tokens = append(tokens, tok)
			}
			start = -1
		}
	}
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
			if start < 0 {
				start = i
			}
			quote = c
		case '(':
			if start < 0 {
				start = i
			}
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ' ', '\t', '\r', '\n':
			flush(i)
		case '/':
			if depth == 0 {
				flush(i)
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	flush(len(line))
	return tokens
}
