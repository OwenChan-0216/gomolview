package chem

import (
	"strings"
)

const (
	qeTokWord = iota
	qeTokString
	qeTokEqual
	qeTokComma
	qeTokLParen
	qeTokRParen
	qeTokSlash
	qeTokEnd
)

type qeNToken struct {
	kind      int
	text      string
	line, col int
}

type qeNamelistLine struct {
	text string
	num  int
}

type qeNAssign struct {
	key    string
	sub    int
	hasSub bool
	groups [][]qeNToken
	line   int
	col    int
}

func qeIsLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func qeIsIdentChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func qeIsIdent(s string) bool {
	if s == "" || !qeIsLetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !qeIsIdentChar(s[i]) {
			return false
		}
	}
	return true
}

func parseQENamelistHeader(line string, lineNum int, format string) (name string, ampIdx int, err error) {
	p := 0
	for p < len(line) && (line[p] == ' ' || line[p] == '\t') {
		p++
	}
	if p >= len(line) || line[p] != '&' {
		return "", 0, parseErr(format, lineNum, p+1, "expected '&' to start a namelist")
	}
	ampIdx = p
	q := p + 1
	for q < len(line) && qeIsIdentChar(line[q]) {
		q++
	}
	name = strings.ToLower(line[p+1 : q])
	if !qeIsIdent(name) || name == "end" {
		return "", 0, parseErr(format, lineNum, p+1, "invalid namelist name after '&'")
	}
	return name, ampIdx, nil
}

func hasQENamelistEnd(line string) bool {
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == quote {
				if i+1 < len(line) && line[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '/':
			return true
		case '&':
			j := i + 1
			for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			if j+3 <= len(line) && strings.EqualFold(line[j:j+3], "end") &&
				(j+3 == len(line) || !qeIsIdentChar(line[j+3])) {
				return true
			}
		}
	}
	return false
}

func lexQENamelist(format string, lines []qeNamelistLine) ([]qeNToken, error) {
	var toks []qeNToken
	for _, ln := range lines {
		s := ln.text
		i := 0
		for i < len(s) {
			c := s[i]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				i++
				continue
			}
			if c == '!' {
				break
			}
			if c == '&' {
				j := i + 1
				for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
					j++
				}
				if j+3 <= len(s) && strings.EqualFold(s[j:j+3], "end") &&
					(j+3 == len(s) || !qeIsIdentChar(s[j+3])) {
					toks = append(toks, qeNToken{kind: qeTokEnd, text: s[i : j+3], line: ln.num, col: i + 1})
					i = j + 3
					continue
				}
				return nil, parseErr(format, ln.num, i+1, "unexpected '&' inside namelist")
			}
			switch c {
			case '=':
				toks = append(toks, qeNToken{kind: qeTokEqual, text: "=", line: ln.num, col: i + 1})
				i++
			case ',':
				toks = append(toks, qeNToken{kind: qeTokComma, text: ",", line: ln.num, col: i + 1})
				i++
			case '(':
				toks = append(toks, qeNToken{kind: qeTokLParen, text: "(", line: ln.num, col: i + 1})
				i++
			case ')':
				toks = append(toks, qeNToken{kind: qeTokRParen, text: ")", line: ln.num, col: i + 1})
				i++
			case '/':
				toks = append(toks, qeNToken{kind: qeTokSlash, text: "/", line: ln.num, col: i + 1})
				i++
			case '\'', '"':
				quote := c
				openPos := i
				i++
				var b strings.Builder
				closed := false
				for i < len(s) {
					if s[i] == quote {
						if i+1 < len(s) && s[i+1] == quote {
							b.WriteByte(quote)
							i += 2
							continue
						}
						i++
						closed = true
						break
					}
					b.WriteByte(s[i])
					i++
				}
				if !closed {
					return nil, parseErr(format, ln.num, openPos+1, "unterminated quoted string in namelist")
				}
				toks = append(toks, qeNToken{kind: qeTokString, text: b.String(), line: ln.num, col: openPos + 1})
			default:
				start := i
				for i < len(s) {
					ch := s[i]
					if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '=' || ch == ',' ||
						ch == '(' || ch == ')' || ch == '/' || ch == '&' || ch == '\'' || ch == '"' || ch == '!' {
						break
					}
					i++
				}
				if start == i {
					return nil, parseErr(format, ln.num, i+1, "unexpected character %q in namelist", s[i])
				}
				toks = append(toks, qeNToken{kind: qeTokWord, text: s[start:i], line: ln.num, col: start + 1})
			}
		}
	}
	return toks, nil
}

func qeAssignEnd(tokens []qeNToken, start int) int {
	j := start
	for j < len(tokens) {
		if isQEAssignStart(tokens, j) {
			break
		}
		j++
	}
	return j
}

func isQEAssignStart(tokens []qeNToken, j int) bool {
	if j >= len(tokens) || tokens[j].kind != qeTokWord || !qeIsIdent(tokens[j].text) {
		return false
	}
	k := j + 1
	if k < len(tokens) && tokens[k].kind == qeTokLParen {
		depth := 1
		k++
		for k < len(tokens) && depth > 0 {
			switch tokens[k].kind {
			case qeTokLParen:
				depth++
			case qeTokRParen:
				depth--
			}
			k++
		}
		if depth != 0 {
			return false
		}
	}
	return k < len(tokens) && tokens[k].kind == qeTokEqual
}

func parseQENamelistTokens(format string, name string, lines []qeNamelistLine) ([]qeNAssign, error) {
	toks, err := lexQENamelist(format, lines)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 || toks[0].kind != qeTokWord || strings.ToLower(toks[0].text) != name {
		ln := lines[0].num
		return nil, parseErr(format, ln, 1, "namelist header &%s is malformed", name)
	}
	body := toks[1:]
	endIdx := len(body)
	for i, t := range body {
		if t.kind == qeTokSlash || t.kind == qeTokEnd {
			endIdx = i
			break
		}
	}
	body = body[:endIdx]

	var assigns []qeNAssign
	for i := 0; i < len(body); {
		if body[i].kind == qeTokComma {
			i++
			continue
		}
		if body[i].kind != qeTokWord || !qeIsIdent(body[i].text) {
			return nil, parseErr(format, body[i].line, body[i].col, "expected variable name in &%s, got %q", name, body[i].text)
		}
		keyTok := body[i]
		a := qeNAssign{key: strings.ToLower(keyTok.text), line: keyTok.line, col: keyTok.col}
		i++
		if i < len(body) && body[i].kind == qeTokLParen {
			if i+2 >= len(body) || body[i+1].kind != qeTokWord || body[i+2].kind != qeTokRParen {
				return nil, parseErr(format, body[i].line, body[i].col, "malformed subscript for namelist variable %q", a.key)
			}
			sub64, err := parseQEInt64(body[i+1].text)
			if err != nil || sub64 < -2147483648 || sub64 > 2147483647 {
				return nil, parseErr(format, body[i+1].line, body[i+1].col, "invalid subscript %q", body[i+1].text)
			}
			a.hasSub = true
			a.sub = int(sub64)
			i += 3
		}
		if i >= len(body) || body[i].kind != qeTokEqual {
			return nil, parseErr(format, a.line, a.col, "expected '=' after namelist variable %q", a.key)
		}
		i++
		valEnd := qeAssignEnd(body, i)
		segStart := i
		for k := i; k <= valEnd; k++ {
			if k < valEnd && body[k].kind != qeTokComma {
				continue
			}
			if k > segStart {
				grp := body[segStart:k]
				for _, gt := range grp {
					if gt.kind != qeTokWord && gt.kind != qeTokString {
						return nil, parseErr(format, gt.line, gt.col, "invalid token %q in value of %q", gt.text, a.key)
					}
				}
				a.groups = append(a.groups, grp)
			}
			segStart = k + 1
		}
		if len(a.groups) == 0 {
			return nil, parseErr(format, a.line, a.col, "missing value for namelist variable %q", a.key)
		}
		assigns = append(assigns, a)
		i = valEnd
	}
	return assigns, nil
}

func applyQESystemNamelist(sys *qeSystemParams, assigns []qeNAssign, format string) error {
	for _, a := range assigns {
		switch a.key {
		case "ibrav":
			tok, err := qeSingleWordVal(format, a, "ibrav")
			if err != nil {
				return err
			}
			if a.hasSub {
				return parseErr(format, a.line, a.col, "ibrav does not take a subscript")
			}
			v, err := parseQEInt64(tok.text)
			if err != nil || v < -2147483648 || v > 2147483647 || !qeSupportedIbrav(int(v)) {
				return parseErr(format, tok.line, tok.col, "unsupported or invalid ibrav %q", tok.text)
			}
			sys.ibrav = int(v)
			sys.ibravSet = true
			sys.ibravLine = tok.line
			sys.ibravCol = tok.col
		case "celldm":
			base := 1
			if a.hasSub {
				base = a.sub
			}
			for g, grp := range a.groups {
				if len(grp) != 1 || grp[0].kind != qeTokWord {
					return parseErr(format, a.line, a.col, "celldm values must be single real numbers")
				}
				idx := base + g - 1
				if idx < 0 || idx >= 6 {
					return parseErr(format, grp[0].line, grp[0].col, "celldm index %d out of range 1..6", idx+1)
				}
				v, err := parseQEReal(grp[0].text)
				if err != nil {
					return parseErr(format, grp[0].line, grp[0].col, "invalid celldm value %q", grp[0].text)
				}
				sys.celldm[idx] = v
				sys.celldmSet[idx] = true
				sys.celldmLn[idx] = grp[0].line
				sys.celldmCl[idx] = grp[0].col
			}
		case "a", "b", "c":
			tok, err := qeSingleWordVal(format, a, a.key)
			if err != nil {
				return err
			}
			if a.hasSub {
				return parseErr(format, a.line, a.col, "variable %s does not take a subscript", strings.ToUpper(a.key))
			}
			v, err := parseQEReal(tok.text)
			if err != nil {
				return parseErr(format, tok.line, tok.col, "invalid %s value %q", strings.ToUpper(a.key), tok.text)
			}
			if sys.abcLine == 0 {
				sys.abcLine, sys.abcCol = tok.line, tok.col
			}
			switch a.key {
			case "a":
				sys.a, sys.aSet = v, true
			case "b":
				sys.b, sys.bSet = v, true
			case "c":
				sys.c, sys.cSet = v, true
			}
		case "cosab", "cosac", "cosbc":
			tok, err := qeSingleWordVal(format, a, a.key)
			if err != nil {
				return err
			}
			if a.hasSub {
				return parseErr(format, a.line, a.col, "variable %s does not take a subscript", a.key)
			}
			v, err := parseQEReal(tok.text)
			if err != nil {
				return parseErr(format, tok.line, tok.col, "invalid %s value %q", a.key, tok.text)
			}
			if sys.abcLine == 0 {
				sys.abcLine, sys.abcCol = tok.line, tok.col
			}
			switch a.key {
			case "cosab":
				sys.cosAB, sys.cosABSet = v, true
			case "cosac":
				sys.cosAC, sys.cosACSet = v, true
			case "cosbc":
				sys.cosBC, sys.cosBCSet = v, true
			}
		case "nat", "ntyp":
			tok, err := qeSingleWordVal(format, a, a.key)
			if err != nil {
				return err
			}
			if a.hasSub {
				return parseErr(format, a.line, a.col, "variable %s does not take a subscript", a.key)
			}
			v, err := parseQEInt64(tok.text)
			if err != nil || v < -2147483648 || v > 2147483647 {
				return parseErr(format, tok.line, tok.col, "invalid integer %s value %q", a.key, tok.text)
			}
			if a.key == "nat" {
				sys.nat, sys.natSet = int(v), true
			} else {
				sys.ntyp, sys.ntypSet = int(v), true
			}
		case "space_group":
			tok, err := qeSingleWordVal(format, a, a.key)
			if err != nil {
				return err
			}
			v, err := parseQEInt64(tok.text)
			if err != nil {
				return parseErr(format, tok.line, tok.col, "invalid space_group value %q", tok.text)
			}
			if v != 0 {
				return parseErr(format, tok.line, tok.col, "space_group symmetry expansion is not supported")
			}
		default:
			// Non-geometry namelist parameters are syntax-checked by parseQENamelistTokens and ignored.
		}
	}
	return nil
}

func qeSingleWordVal(format string, a qeNAssign, label string) (qeNToken, error) {
	if len(a.groups) != 1 || len(a.groups[0]) != 1 || a.groups[0][0].kind != qeTokWord {
		return qeNToken{}, parseErr(format, a.line, a.col, "namelist variable %s requires one scalar literal value", label)
	}
	return a.groups[0][0], nil
}
