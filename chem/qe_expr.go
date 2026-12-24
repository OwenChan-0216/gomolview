package chem

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	qeMaxExprLen     = 256
	qeMaxExprDepth   = 64
	qeBohrToAngstrom = 0.529177210903
)

// parseQEExpression evaluates the restricted algebraic expressions accepted by
// Quantum ESPRESSO for ATOMIC_POSITIONS coordinates: decimal numbers (including
// d/D exponents), parentheses, unary +/-, binary + - * /, and right-associative
// power ^. Blank spaces, leading '+', functions, variables, and non-finite or
// division-by-zero results are rejected.
func parseQEExpression(s string) (float64, error) {
	if s == "" {
		return 0, errors.New("empty algebraic expression")
	}
	if len(s) > qeMaxExprLen {
		return 0, fmt.Errorf("expression exceeds %d bytes", qeMaxExprLen)
	}
	if strings.HasPrefix(s, "+") {
		return 0, errors.New("expression must not start with '+'")
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] == 0x7f {
			return 0, fmt.Errorf("whitespace or control byte at offset %d is not allowed", i+1)
		}
	}
	p := qeExprParser{s: s}
	v, err := p.parseExpr(0)
	if err != nil {
		return 0, err
	}
	if p.pos != len(s) {
		return 0, fmt.Errorf("unexpected trailing character %q at offset %d", s[p.pos], p.pos+1)
	}
	if !isFinite(v) {
		return 0, errors.New("expression result is not finite")
	}
	return v, nil
}

type qeExprParser struct {
	s   string
	pos int
}

func (p *qeExprParser) parseExpr(depth int) (float64, error) {
	if depth > qeMaxExprDepth {
		return 0, errors.New("expression nesting too deep")
	}
	left, err := p.parseTerm(depth)
	if err != nil {
		return 0, err
	}
	for p.pos < len(p.s) {
		op := p.s[p.pos]
		if op != '+' && op != '-' {
			break
		}
		p.pos++
		right, err := p.parseTerm(depth)
		if err != nil {
			return 0, err
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
		if !isFinite(left) {
			return 0, errors.New("non-finite intermediate result in expression")
		}
	}
	return left, nil
}

func (p *qeExprParser) parseTerm(depth int) (float64, error) {
	left, err := p.parseUnary(depth)
	if err != nil {
		return 0, err
	}
	for p.pos < len(p.s) {
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			break
		}
		p.pos++
		right, err := p.parseUnary(depth)
		if err != nil {
			return 0, err
		}
		if op == '*' {
			left *= right
		} else {
			if right == 0 {
				return 0, errors.New("division by zero in expression")
			}
			left /= right
		}
		if !isFinite(left) {
			return 0, errors.New("non-finite intermediate result in expression")
		}
	}
	return left, nil
}

func (p *qeExprParser) parseUnary(depth int) (float64, error) {
	if depth > qeMaxExprDepth {
		return 0, errors.New("expression nesting too deep")
	}
	if p.pos < len(p.s) {
		if p.s[p.pos] == '-' {
			p.pos++
			v, err := p.parseUnary(depth + 1)
			return -v, err
		}
		if p.s[p.pos] == '+' {
			p.pos++
			return p.parseUnary(depth + 1)
		}
	}
	return p.parsePower(depth)
}

func (p *qeExprParser) parsePower(depth int) (float64, error) {
	if depth > qeMaxExprDepth {
		return 0, errors.New("expression nesting too deep")
	}
	base, err := p.parsePrimary(depth)
	if err != nil {
		return 0, err
	}
	if p.pos < len(p.s) && p.s[p.pos] == '^' {
		p.pos++
		exp, err := p.parseUnary(depth + 1)
		if err != nil {
			return 0, err
		}
		base = math.Pow(base, exp)
		if !isFinite(base) {
			return 0, errors.New("non-finite power result in expression")
		}
	}
	return base, nil
}

func (p *qeExprParser) parsePrimary(depth int) (float64, error) {
	if p.pos >= len(p.s) {
		return 0, errors.New("missing operand at end of expression")
	}
	if p.s[p.pos] == '(' {
		p.pos++
		v, err := p.parseExpr(depth + 1)
		if err != nil {
			return 0, err
		}
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, errors.New("unbalanced parentheses in expression")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	digits := false
	for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
		p.pos++
		digits = true
	}
	if p.pos < len(p.s) && p.s[p.pos] == '.' {
		p.pos++
		for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
			digits = true
		}
	}
	if !digits {
		if p.pos >= len(p.s) {
			return 0, errors.New("incomplete number literal in expression")
		}
		return 0, fmt.Errorf("unexpected character %q at offset %d in expression", p.s[p.pos], p.pos+1)
	}
	if p.pos < len(p.s) && strings.IndexByte("eEdD", p.s[p.pos]) >= 0 {
		expPos := p.pos
		p.pos++
		if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
			p.pos++
		}
		expDigits := p.pos
		for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
		}
		if expDigits == p.pos {
			return 0, fmt.Errorf("invalid exponent at offset %d in expression", expPos+1)
		}
	}
	lit := strings.NewReplacer("d", "e", "D", "e").Replace(p.s[start:p.pos])
	v, err := parseFiniteFloat(lit)
	if err != nil {
		return 0, err
	}
	return v, nil
}
