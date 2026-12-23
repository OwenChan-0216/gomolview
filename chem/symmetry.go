package chem

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type symOp struct {
	m [3][3]float64
	t [3]float64
}

func identitySymOp() symOp {
	return symOp{m: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
}

func (op symOp) apply(f Fractional) Fractional {
	var out Fractional
	for i := 0; i < 3; i++ {
		out[i] = op.m[i][0]*f[0] + op.m[i][1]*f[1] + op.m[i][2]*f[2] + op.t[i]
	}
	return out
}

func (op symOp) det() float64 {
	m := op.m
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) -
		m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) +
		m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}

// parseSymmetryOperation parses an explicit CIF symmetry operation such as
// "x,y,z" or "-x,y+1/2,-z+1/2". baseCol is the 1-based column of the first
// character of expr in the source line.
func parseSymmetryOperation(expr string, line, baseCol int) (symOp, error) {
	parts := splitCommaPreservingOffsets(expr)
	if len(parts) != 3 {
		return symOp{}, parseErr("CIF", line, baseCol, "symmetry operation %q must have three comma-separated components", expr)
	}
	var op symOp
	for i, part := range parts {
		m, t, errOffset, err := parseSymComponent(part.text)
		if err != nil {
			return symOp{}, parseErr("CIF", line, baseCol+part.offset+errOffset, "invalid symmetry component %q: %v", strings.TrimSpace(part.text), err)
		}
		op.m[i] = m
		op.t[i] = t
	}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if !isFinite(op.m[i][j]) {
				return symOp{}, parseErr("CIF", line, baseCol, "non-finite coefficient in symmetry operation %q", expr)
			}
		}
		if !isFinite(op.t[i]) {
			return symOp{}, parseErr("CIF", line, baseCol, "non-finite translation in symmetry operation %q", expr)
		}
	}
	det := op.det()
	if !isFinite(det) || math.Abs(det) < 1e-12 {
		return symOp{}, parseErr("CIF", line, baseCol, "singular symmetry operation %q", expr)
	}
	return op, nil
}

type offsetString struct {
	text   string
	offset int
}

func splitCommaPreservingOffsets(s string) []offsetString {
	var out []offsetString
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ',' {
			out = append(out, offsetString{text: s[start:i], offset: start})
			start = i + 1
		}
	}
	return out
}

func parseSymComponent(raw string) (row [3]float64, constant float64, errOffset int, err error) {
	// Remove spaces while remembering their offsets only approximately; offsets
	// within a component are best-effort and point inside that component.
	compact := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToLower(raw))
	if compact == "" {
		return row, 0, 0, errors.New("empty component")
	}

	pos := 0
	for pos < len(compact) {
		sign := 1.0
		if compact[pos] == '+' || compact[pos] == '-' {
			if compact[pos] == '-' {
				sign = -1.0
			}
			pos++
			if pos >= len(compact) {
				return row, 0, pos, errors.New("dangling sign")
			}
		}
		start := pos
		for pos < len(compact) {
			c := compact[pos]
			if c == '+' || c == '-' {
				// Allow a signed decimal exponent such as 1e-2*x.
				if pos > start && (compact[pos-1] == 'e') {
					pos++
					continue
				}
				break
			}
			pos++
		}
		term := compact[start:pos]
		if term == "" {
			return row, 0, start, errors.New("empty term")
		}
		offsetInOrig := findCompactOffset(raw, compact[:start])
		coeff, axis, err := parseSymTerm(term)
		if err != nil {
			return row, 0, offsetInOrig, err
		}
		if axis >= 0 {
			row[axis] += sign * coeff
		} else {
			constant += sign * coeff
		}
	}
	return row, constant, 0, nil
}

func parseSymTerm(term string) (coeff float64, axis int, err error) {
	idx := strings.IndexAny(term, "xyz")
	if idx < 0 {
		v, err := parseRationalNumber(term)
		return v, -1, err
	}
	axis = strings.IndexByte("xyz", term[idx])
	coeffPart := term[:idx]
	if strings.ContainsAny(term[idx+1:], "xyz") {
		return 0, 0, errors.New("multiple variables in one term")
	}
	if term[idx+1:] != "" {
		return 0, 0, fmt.Errorf("unexpected characters %q after variable", term[idx+1:])
	}
	coeffPart = strings.TrimSuffix(coeffPart, "*")
	if coeffPart == "" {
		return 1, axis, nil
	}
	v, err := parseRationalNumber(coeffPart)
	return v, axis, err
}

func parseRationalNumber(s string) (float64, error) {
	if strings.Contains(s, "/") {
		parts := strings.Split(s, "/")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return 0, fmt.Errorf("invalid fraction %q", s)
		}
		num, err := parseFiniteFloat(parts[0])
		if err != nil {
			return 0, err
		}
		den, err := parseFiniteFloat(parts[1])
		if err != nil || den == 0 {
			return 0, fmt.Errorf("invalid fraction denominator in %q", s)
		}
		v := num / den
		if !isFinite(v) {
			return 0, fmt.Errorf("non-finite fraction %q", s)
		}
		return v, nil
	}
	return parseFiniteFloat(s)
}

func findCompactOffset(raw, prefixCompact string) int {
	need := 0
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != ' ' && c != '\t' {
			need++
			if need > len(prefixCompact) {
				return i
			}
		}
	}
	return 0
}
