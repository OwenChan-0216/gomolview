package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

type cif2TokenKind uint8

const (
	cif2TokenEOF cif2TokenKind = iota
	cif2TokenValue
	cif2TokenQuoted
	cif2TokenText
	cif2TokenTag
	cif2TokenLoop
	cif2TokenData
	cif2TokenSave
	cif2TokenStop
	cif2TokenGlobal
	cif2TokenListOpen
	cif2TokenListClose
	cif2TokenTableOpen
	cif2TokenTableClose
)

type cif2Token struct {
	kind         cif2TokenKind
	text         string
	line         int
	col          int
	leadingSpace bool
}

func (t cif2Token) isValue() bool {
	return t.kind == cif2TokenValue || t.kind == cif2TokenQuoted || t.kind == cif2TokenText
}

var (
	errCIF2UTF8    = errors.New("invalid UTF-8 sequence")
	errCIF2Control = errors.New("disallowed control character")
)

type cif2Lexer struct {
	ctx     context.Context
	r       *bufio.Reader
	maxLine int64
	line    int
	col     int
	ops     int
	prevCR  bool
}

func newCIF2Lexer(ctx context.Context, br *bufio.Reader, maxLine int64) *cif2Lexer {
	return &cif2Lexer{ctx: ctx, r: br, maxLine: maxLine, line: 1, col: 1}
}

func (l *cif2Lexer) peekRune() (rune, int, error) {
	buf, err := l.r.Peek(4)
	if len(buf) == 0 {
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, 0, io.EOF
			}
			return 0, 0, err
		}
		return 0, 0, io.EOF
	}
	if buf[0] < utf8.RuneSelf {
		r := rune(buf[0])
		if isCIF2DisallowedRune(r) {
			return 0, 0, errCIF2Control
		}
		return r, 1, nil
	}
	r, size := utf8.DecodeRune(buf)
	if r == utf8.RuneError && size == 1 {
		if errors.Is(err, errByteLimit) {
			return 0, 0, errByteLimit
		}
		return 0, 0, errCIF2UTF8
	}
	if isCIF2DisallowedRune(r) {
		return 0, 0, errCIF2Control
	}
	return r, size, nil
}

func (l *cif2Lexer) consumeRune() (rune, error) {
	r, size, err := l.peekRune()
	if err != nil {
		return 0, err
	}
	if isCIF2DisallowedRune(r) {
		return 0, errCIF2Control
	}
	if _, err := l.r.Discard(size); err != nil {
		return 0, err
	}
	l.ops += size
	switch r {
	case '\r':
		l.line++
		l.col = 1
		l.prevCR = true
	case '\n':
		if !l.prevCR {
			l.line++
		}
		l.col = 1
		l.prevCR = false
	default:
		l.col += size
		l.prevCR = false
	}
	return r, nil
}

func isCIF2DisallowedRune(r rune) bool {
	return (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7f
}

func (l *cif2Lexer) wrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, errByteLimit) {
		return err
	}
	if errors.Is(err, errCIF2UTF8) {
		return parseErr("CIF2", l.line, l.col, "input is not valid UTF-8")
	}
	if errors.Is(err, errCIF2Control) {
		return parseErr("CIF2", l.line, l.col, "disallowed C0 control or DEL character")
	}
	return parseErr("CIF2", l.line, l.col, "read error: %v", err)
}

func isCIF2SpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

func isCIF2ContainerRune(r rune) bool {
	return r == '[' || r == ']' || r == '{' || r == '}'
}

func (l *cif2Lexer) consumeMagicLine() error {
	var raw []byte
	for {
		b, err := l.r.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return l.validateMagicBytes(raw, false)
			}
			return l.wrapErr(err)
		}
		if b == '\n' {
			return l.validateMagicBytes(raw, true)
		}
		if b == '\r' {
			nb, perr := l.r.Peek(1)
			if perr == nil && len(nb) == 1 && nb[0] == '\n' {
				_, _ = l.r.Discard(1)
			} else if errors.Is(perr, errByteLimit) {
				return errByteLimit
			}
			return l.validateMagicBytes(raw, true)
		}
		if int64(len(raw)) >= l.maxLine {
			return parseErr("CIF2", 1, 1, "magic line exceeds maximum length of %d bytes", l.maxLine)
		}
		raw = append(raw, b)
	}
}

func (l *cif2Lexer) validateMagicBytes(raw []byte, hadNewline bool) error {
	if !utf8.Valid(raw) {
		return parseErr("CIF2", 1, 1, "magic line is not valid UTF-8")
	}
	for _, r := range string(raw) {
		if isCIF2DisallowedRune(r) {
			return parseErr("CIF2", 1, 1, "disallowed control character in magic line")
		}
	}
	s := string(raw)
	s = strings.TrimPrefix(s, "\uFEFF")
	magic := ""
	switch {
	case strings.HasPrefix(s, "##CIF_2.0"):
		magic = "##CIF_2.0"
	case strings.HasPrefix(s, `#\#CIF_2.0`):
		magic = `#\#CIF_2.0`
	default:
		return parseErr("CIF2", 1, 1, "missing required CIF 2.0 magic code ##CIF_2.0 (or #\\#CIF_2.0) at start of file")
	}
	rem := s[len(magic):]
	if rem != "" && rem[0] != ' ' && rem[0] != '\t' {
		return parseErr("CIF2", 1, len(magic)+1, "CIF 2.0 magic code must be followed by whitespace")
	}
	if hadNewline {
		l.line = 2
		l.col = 1
		l.prevCR = false
	} else {
		l.line = 1
		l.col = len(s) + 1
	}
	return nil
}

func (l *cif2Lexer) skipWhitespaceAndComments() (bool, error) {
	skipped := false
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return false, err
			}
		}
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return skipped, nil
			}
			return false, l.wrapErr(err)
		}
		if isCIF2SpaceRune(r) {
			if _, err := l.consumeRune(); err != nil {
				return false, l.wrapErr(err)
			}
			skipped = true
			continue
		}
		if r == '#' {
			skipped = true
			for {
				c, err := l.consumeRune()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return skipped, nil
					}
					return false, l.wrapErr(err)
				}
				if c == '\n' || c == '\r' {
					break
				}
			}
			continue
		}
		return skipped, nil
	}
}

func (l *cif2Lexer) nextToken() (cif2Token, error) {
	skipped, err := l.skipWhitespaceAndComments()
	if err != nil {
		return cif2Token{}, err
	}
	if err := l.ctx.Err(); err != nil {
		return cif2Token{}, err
	}
	line, col := l.line, l.col
	r, _, err := l.peekRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return cif2Token{kind: cif2TokenEOF, line: line, col: col, leadingSpace: skipped}, nil
		}
		return cif2Token{}, l.wrapErr(err)
	}

	tok := cif2Token{line: line, col: col, leadingSpace: skipped}
	switch {
	case r == '[':
		_, _ = l.consumeRune()
		tok.kind = cif2TokenListOpen
		return tok, nil
	case r == ']':
		_, _ = l.consumeRune()
		tok.kind = cif2TokenListClose
		return tok, nil
	case r == '{':
		_, _ = l.consumeRune()
		tok.kind = cif2TokenTableOpen
		return tok, nil
	case r == '}':
		_, _ = l.consumeRune()
		tok.kind = cif2TokenTableClose
		return tok, nil
	case r == '\'' || r == '"':
		triple, err := l.isTripleQuote(byte(r))
		if err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		if triple {
			return l.readTripleQuoted(r, line, col, skipped)
		}
		return l.readQuoted(r, line, col, skipped)
	case r == ';' && col == 1:
		return l.readSemicolonText(line, col, skipped)
	default:
		return l.readBareWord(line, col, skipped)
	}
}

func (l *cif2Lexer) isTripleQuote(q byte) (bool, error) {
	buf, err := l.r.Peek(3)
	if len(buf) == 3 && buf[0] == q && buf[1] == q && buf[2] == q {
		return true, nil
	}
	if err != nil && errors.Is(err, errByteLimit) {
		return false, errByteLimit
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return false, err
	}
	return false, nil
}

func (l *cif2Lexer) checkAfterScalarValue(kind string, line, col int) error {
	r, _, err := l.peekRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return l.wrapErr(err)
	}
	if isCIF2SpaceRune(r) || r == ']' || r == '}' || r == ':' {
		return nil
	}
	return parseErr("CIF2", l.line, l.col, "expected whitespace or closing delimiter after %s starting at line %d, column %d", kind, line, col)
}

func (l *cif2Lexer) readQuoted(q rune, line, col int, leadingSpace bool) (cif2Token, error) {
	if _, err := l.consumeRune(); err != nil {
		return cif2Token{}, l.wrapErr(err)
	}
	var buf []byte
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cif2Token{}, err
			}
		}
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cif2Token{}, parseErr("CIF2", line, col, "unterminated quoted string")
			}
			return cif2Token{}, l.wrapErr(err)
		}
		if r == '\n' || r == '\r' {
			return cif2Token{}, parseErr("CIF2", l.line, l.col, "single- and double-quoted strings cannot span multiple lines")
		}
		if r == q {
			if _, err := l.consumeRune(); err != nil {
				return cif2Token{}, l.wrapErr(err)
			}
			if err := l.checkAfterScalarValue("quoted string", line, col); err != nil {
				return cif2Token{}, err
			}
			return cif2Token{kind: cif2TokenQuoted, text: string(buf), line: line, col: col, leadingSpace: leadingSpace}, nil
		}
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		buf = utf8.AppendRune(buf, r)
	}
}

func (l *cif2Lexer) readTripleQuoted(q rune, line, col int, leadingSpace bool) (cif2Token, error) {
	for range 3 {
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
	}
	var buf []byte
	qb := byte(q)
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cif2Token{}, err
			}
		}
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cif2Token{}, parseErr("CIF2", line, col, "unterminated triple-quoted string")
			}
			return cif2Token{}, l.wrapErr(err)
		}
		if byte(r) == qb {
			peeked, _ := l.r.Peek(3)
			if len(peeked) == 3 && peeked[0] == qb && peeked[1] == qb && peeked[2] == qb {
				for range 3 {
					if _, err := l.consumeRune(); err != nil {
						return cif2Token{}, l.wrapErr(err)
					}
				}
				if err := l.checkAfterScalarValue("triple-quoted string", line, col); err != nil {
					return cif2Token{}, err
				}
				return cif2Token{kind: cif2TokenQuoted, text: string(buf), line: line, col: col, leadingSpace: leadingSpace}, nil
			}
		}
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		buf = utf8.AppendRune(buf, r)
	}
}

func (l *cif2Lexer) readSemicolonText(line, col int, leadingSpace bool) (cif2Token, error) {
	if _, err := l.consumeRune(); err != nil {
		return cif2Token{}, l.wrapErr(err)
	}
	if r, _, err := l.peekRune(); err == nil {
		switch r {
		case '\r':
			if _, err := l.consumeRune(); err != nil {
				return cif2Token{}, l.wrapErr(err)
			}
			if r2, _, err2 := l.peekRune(); err2 == nil && r2 == '\n' {
				if _, err := l.consumeRune(); err != nil {
					return cif2Token{}, l.wrapErr(err)
				}
			}
		case '\n':
			if _, err := l.consumeRune(); err != nil {
				return cif2Token{}, l.wrapErr(err)
			}
		}
	}
	var buf []byte
	lineStart := true
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cif2Token{}, err
			}
		}
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cif2Token{}, parseErr("CIF2", line, col, "unterminated semicolon text field")
			}
			return cif2Token{}, l.wrapErr(err)
		}
		if lineStart && r == ';' {
			if _, err := l.consumeRune(); err != nil {
				return cif2Token{}, l.wrapErr(err)
			}
			after, _, aerr := l.peekRune()
			if aerr == nil {
				if !isCIF2SpaceRune(after) && after != ']' && after != '}' {
					return cif2Token{}, parseErr("CIF2", l.line, l.col, "unexpected character after semicolon text field terminator")
				}
			} else if !errors.Is(aerr, io.EOF) {
				return cif2Token{}, l.wrapErr(aerr)
			}
			text := strings.TrimSuffix(string(buf), "\n")
			text = strings.TrimSuffix(text, "\r")
			return cif2Token{kind: cif2TokenText, text: text, line: line, col: col, leadingSpace: leadingSpace}, nil
		}
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		buf = utf8.AppendRune(buf, r)
		lineStart = r == '\n' || r == '\r'
	}
}

func (l *cif2Lexer) readBareWord(line, col int, leadingSpace bool) (cif2Token, error) {
	var buf []byte
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cif2Token{}, err
			}
		}
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return cif2Token{}, l.wrapErr(err)
		}
		if isCIF2SpaceRune(r) || isCIF2ContainerRune(r) {
			break
		}
		if isCIF2DisallowedRune(r) {
			return cif2Token{}, l.wrapErr(errCIF2Control)
		}
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		buf = utf8.AppendRune(buf, r)
	}
	if len(buf) == 0 {
		r, _, err := l.peekRune()
		if err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		return cif2Token{}, parseErr("CIF2", line, col, "unexpected character %q", r)
	}
	text := string(buf)
	lower := strings.ToLower(text)
	tok := cif2Token{kind: cif2TokenValue, text: text, line: line, col: col, leadingSpace: leadingSpace}
	switch {
	case strings.HasPrefix(text, "_"):
		if len(text) < 2 {
			return cif2Token{}, parseErr("CIF2", line, col, "data name %q requires characters after '_'", text)
		}
		tok.kind = cif2TokenTag
		tok.text = lower
	case strings.HasPrefix(text, "$"):
		return cif2Token{}, parseErr("CIF2", line, col, "save-frame references ($...) are not supported")
	case lower == "loop_":
		tok.kind = cif2TokenLoop
	case lower == "stop_":
		tok.kind = cif2TokenStop
	case lower == "global_":
		tok.kind = cif2TokenGlobal
	case strings.HasPrefix(lower, "data_"):
		if len(text) == len("data_") {
			return cif2Token{}, parseErr("CIF2", line, col, "data_ header requires a non-empty block code")
		}
		tok.kind = cif2TokenData
	case strings.HasPrefix(lower, "save_"):
		tok.kind = cif2TokenSave
	}
	return tok, nil
}

func (l *cif2Lexer) readTableKey() (cif2Token, error) {
	leadingSpace, err := l.skipWhitespaceAndComments()
	if err != nil {
		return cif2Token{}, err
	}
	if err := l.ctx.Err(); err != nil {
		return cif2Token{}, err
	}
	line, col := l.line, l.col
	r, _, err := l.peekRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return cif2Token{}, parseErr("CIF2", line, col, "unterminated table value (expected '}')")
		}
		return cif2Token{}, l.wrapErr(err)
	}
	if r == '}' {
		_, _ = l.consumeRune()
		return cif2Token{kind: cif2TokenTableClose, line: line, col: col, leadingSpace: leadingSpace}, nil
	}
	if r == '[' || r == ']' || r == '{' || (r == ';' && col == 1) {
		return cif2Token{}, parseErr("CIF2", line, col, "table key must be a bare or inline-quoted scalar")
	}
	if r == '\'' || r == '"' {
		triple, err := l.isTripleQuote(byte(r))
		if err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		if triple {
			return l.readTripleQuoted(r, line, col, leadingSpace)
		}
		return l.readQuoted(r, line, col, leadingSpace)
	}
	var buf []byte
	for {
		r, _, err := l.peekRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return cif2Token{}, l.wrapErr(err)
		}
		if isCIF2SpaceRune(r) || isCIF2ContainerRune(r) || r == ':' {
			break
		}
		if _, err := l.consumeRune(); err != nil {
			return cif2Token{}, l.wrapErr(err)
		}
		buf = utf8.AppendRune(buf, r)
	}
	if len(buf) == 0 || buf[0] == '_' || buf[0] == '$' {
		return cif2Token{}, parseErr("CIF2", line, col, "invalid bare table key")
	}
	return cif2Token{kind: cif2TokenValue, text: string(buf), line: line, col: col, leadingSpace: leadingSpace}, nil
}

func (l *cif2Lexer) consumeColonImmediately() error {
	b, err := l.r.Peek(1)
	if err != nil || len(b) == 0 || b[0] != ':' {
		if errors.Is(err, errByteLimit) {
			return errByteLimit
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return l.wrapErr(err)
		}
		return parseErr("CIF2", l.line, l.col, "expected ':' immediately after table key")
	}
	if _, err := l.consumeRune(); err != nil {
		return l.wrapErr(err)
	}
	return nil
}
