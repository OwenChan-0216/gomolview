package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
)

type cifTokenKind uint8

const (
	cifTokenEOF cifTokenKind = iota
	cifTokenValue
	cifTokenQuoted
	cifTokenText
	cifTokenTag
	cifTokenLoop
	cifTokenData
	cifTokenSave
	cifTokenStop
	cifTokenGlobal
)

type cifToken struct {
	kind cifTokenKind
	text string
	line int
	col  int
}

func (t cifToken) isValue() bool {
	return t.kind == cifTokenValue || t.kind == cifTokenQuoted || t.kind == cifTokenText
}

type cifLexer struct {
	ctx    context.Context
	r      *bufio.Reader
	line   int
	col    int
	ops    int
	prevCR bool
}

func newCIFLexer(ctx context.Context, br *bufio.Reader) *cifLexer {
	return &cifLexer{ctx: ctx, r: br, line: 1, col: 1}
}

func (l *cifLexer) consume() (byte, error) {
	b, err := l.r.ReadByte()
	if err != nil {
		return 0, err
	}
	l.ops++
	switch b {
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
		l.col++
		l.prevCR = false
	}
	return b, nil
}

func (l *cifLexer) peek() (byte, error) {
	b, err := l.r.Peek(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (l *cifLexer) next() (cifToken, error) {
	for {
		if err := l.ctx.Err(); err != nil {
			return cifToken{}, err
		}
		b, err := l.peek()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cifToken{kind: cifTokenEOF, line: l.line, col: l.col}, nil
			}
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		if isCIFSpace(b) {
			if _, err := l.consume(); err != nil {
				return cifToken{}, l.wrapReadErr(err, l.line, l.col)
			}
			continue
		}
		if b == '#' {
			for {
				c, err := l.consume()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return cifToken{kind: cifTokenEOF, line: l.line, col: l.col}, nil
					}
					return cifToken{}, l.wrapReadErr(err, l.line, l.col)
				}
				if c == '\n' {
					break
				}
			}
			continue
		}
		break
	}

	line, col := l.line, l.col
	b, err := l.peek()
	if err != nil {
		return cifToken{}, l.wrapReadErr(err, line, col)
	}

	if b == ';' && col == 1 {
		return l.readTextField(line, col)
	}
	if b == '\'' || b == '"' {
		return l.readQuoted(line, col, b)
	}
	return l.readWord(line, col)
}

func (l *cifLexer) readTextField(line, col int) (cifToken, error) {
	if _, err := l.consume(); err != nil {
		return cifToken{}, l.wrapReadErr(err, line, col)
	}
	next, err := l.peek()
	if err == nil && next == '\r' {
		if _, err := l.consume(); err != nil {
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		next, err = l.peek()
	}
	if err == nil && next == '\n' {
		if _, err := l.consume(); err != nil {
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
	}

	var buf []byte
	lineStart := true
	for {
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cifToken{}, err
			}
		}
		b, err := l.peek()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cifToken{}, parseErr("CIF", line, col, "unterminated semicolon text field")
			}
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		if lineStart && b == ';' {
			if _, err := l.consume(); err != nil {
				return cifToken{}, l.wrapReadErr(err, l.line, l.col)
			}
			after, aerr := l.peek()
			if aerr == nil && !isCIFSpace(after) {
				return cifToken{}, parseErr("CIF", l.line, l.col, "unexpected character after semicolon text field terminator")
			}
			text := string(buf)
			text = strings.TrimSuffix(text, "\n")
			text = strings.TrimSuffix(text, "\r")
			return cifToken{kind: cifTokenText, text: text, line: line, col: col}, nil
		}
		c, err := l.consume()
		if err != nil {
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		buf = append(buf, c)
		lineStart = c == '\n' || c == '\r'
	}
}

func (l *cifLexer) readQuoted(line, col int, quote byte) (cifToken, error) {
	if _, err := l.consume(); err != nil {
		return cifToken{}, l.wrapReadErr(err, line, col)
	}
	var buf []byte
	for {
		b, err := l.peek()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return cifToken{}, parseErr("CIF", line, col, "unterminated quoted string")
			}
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		if b == '\n' || b == '\r' {
			return cifToken{}, parseErr("CIF", l.line, l.col, "quoted string cannot span multiple lines")
		}
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cifToken{}, err
			}
		}
		c, err := l.consume()
		if err != nil {
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		buf = append(buf, c)
		if c == quote {
			after, err := l.peek()
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return cifToken{}, l.wrapReadErr(err, l.line, l.col)
			}
			if isCIFSpace(after) {
				buf = buf[:len(buf)-1]
				break
			}
		}
	}
	return cifToken{kind: cifTokenQuoted, text: string(buf), line: line, col: col}, nil
}

func (l *cifLexer) readWord(line, col int) (cifToken, error) {
	var buf []byte
	for {
		b, err := l.peek()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		if isCIFSpace(b) {
			break
		}
		if l.ops&1023 == 0 {
			if err := l.ctx.Err(); err != nil {
				return cifToken{}, err
			}
		}
		c, err := l.consume()
		if err != nil {
			return cifToken{}, l.wrapReadErr(err, l.line, l.col)
		}
		buf = append(buf, c)
	}

	text := string(buf)
	lower := strings.ToLower(text)
	switch {
	case strings.HasPrefix(text, "_"):
		return cifToken{kind: cifTokenTag, text: lower, line: line, col: col}, nil
	case lower == "loop_":
		return cifToken{kind: cifTokenLoop, text: text, line: line, col: col}, nil
	case lower == "stop_":
		return cifToken{kind: cifTokenStop, text: text, line: line, col: col}, nil
	case lower == "global_":
		return cifToken{kind: cifTokenGlobal, text: text, line: line, col: col}, nil
	case strings.HasPrefix(lower, "data_"):
		if len(text) == len("data_") {
			return cifToken{}, parseErr("CIF", line, col, "data_ header requires a non-empty block code")
		}
		return cifToken{kind: cifTokenData, text: text, line: line, col: col}, nil
	case strings.HasPrefix(lower, "save_"):
		return cifToken{kind: cifTokenSave, text: text, line: line, col: col}, nil
	default:
		return cifToken{kind: cifTokenValue, text: text, line: line, col: col}, nil
	}
}

func (l *cifLexer) wrapReadErr(err error, line, col int) error {
	if errors.Is(err, errByteLimit) {
		return errByteLimit
	}
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	return parseErr("CIF", line, col, "read error: %v", err)
}

func isCIFSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
