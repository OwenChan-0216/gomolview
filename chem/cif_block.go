package chem

import (
	"context"
	"errors"
	"io"
	"strings"
)

const (
	maxLoopColumns        = 4096
	maxRetainedLoopValues = 4_000_000
)

type cifValue struct {
	text    string
	missing bool
	line    int
	col     int
}

type cifLoop struct {
	tags   []string
	values []cifValue
	line   int
	col    int
}

func (l *cifLoop) colIndex(tag string) int {
	for i, t := range l.tags {
		if t == tag {
			return i
		}
	}
	return -1
}

func (l *cifLoop) rows() int {
	if len(l.tags) == 0 {
		return 0
	}
	return len(l.values) / len(l.tags)
}

type cifBlock struct {
	scalars map[string]cifValue
	loops   []cifLoop
	endLine int
	endCol  int
}

type cifStreamParser struct {
	lex     *cifLexer
	peeked  cifToken
	hasPeek bool
}

func (p *cifStreamParser) peek() (cifToken, error) {
	if p.hasPeek {
		return p.peeked, nil
	}
	tok, err := p.lex.next()
	if err != nil {
		return cifToken{}, err
	}
	p.peeked = tok
	p.hasPeek = true
	return tok, nil
}

func (p *cifStreamParser) next() (cifToken, error) {
	tok, err := p.peek()
	p.hasPeek = false
	return tok, err
}

func parseCIFBlock(ctx context.Context, lex *cifLexer, lim Limits) (*cifBlock, error) {
	p := &cifStreamParser{lex: lex}
	first, err := p.next()
	if err != nil {
		return nil, mapCIFStreamErr(err, lex, lim)
	}
	if first.kind != cifTokenData {
		return nil, parseErr("CIF", first.line, first.col, "expected a data_ block header before CIF content")
	}

	block := &cifBlock{scalars: make(map[string]cifValue)}
	seenTags := make(map[string]int)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tok, err := p.next()
		if err != nil {
			return nil, mapCIFStreamErr(err, lex, lim)
		}
		switch tok.kind {
		case cifTokenEOF:
			block.endLine = tok.line
			block.endCol = tok.col
			return block, nil
		case cifTokenData:
			return nil, parseErr("CIF", tok.line, tok.col, "multiple data_ blocks are not supported")
		case cifTokenSave:
			return nil, parseErr("CIF", tok.line, tok.col, "save_ frames are not supported")
		case cifTokenGlobal:
			return nil, parseErr("CIF", tok.line, tok.col, "global_ blocks are not supported")
		case cifTokenStop:
			return nil, parseErr("CIF", tok.line, tok.col, "unexpected stop_ outside a loop")
		case cifTokenTag:
			if prevLine, ok := seenTags[tok.text]; ok {
				return nil, parseErr("CIF", tok.line, tok.col, "duplicate tag %s (first defined on line %d)", tok.text, prevLine)
			}
			seenTags[tok.text] = tok.line
			valTok, err := p.next()
			if err != nil {
				return nil, mapCIFStreamErr(err, lex, lim)
			}
			if !valTok.isValue() {
				return nil, parseErr("CIF", tok.line, tok.col, "tag %s is missing its value", tok.text)
			}
			block.scalars[tok.text] = cifValue{
				text:    valTok.text,
				missing: valTok.kind == cifTokenValue && (valTok.text == "." || valTok.text == "?"),
				line:    valTok.line,
				col:     valTok.col,
			}
		case cifTokenLoop:
			loop, err := parseCIFLoop(ctx, p, tok, seenTags, lim)
			if err != nil {
				return nil, err
			}
			if len(loop.tags) > 0 {
				block.loops = append(block.loops, loop)
			}
		default:
			return nil, parseErr("CIF", tok.line, tok.col, "unexpected value %q outside a tag assignment or loop", tok.text)
		}
	}
}

func parseCIFLoop(ctx context.Context, p *cifStreamParser, loopTok cifToken, seenTags map[string]int, lim Limits) (cifLoop, error) {
	var tags []string
	for {
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, mapCIFStreamErr(err, p.lex, lim)
		}
		if tok.kind != cifTokenTag {
			break
		}
		if _, dup := seenTags[tok.text]; dup {
			return cifLoop{}, parseErr("CIF", tok.line, tok.col, "duplicate loop tag %s", tok.text)
		}
		if len(tags) >= maxLoopColumns {
			return cifLoop{}, limitErr("loop columns", maxLoopColumns, int64(len(tags)+1))
		}
		seenTags[tok.text] = tok.line
		tags = append(tags, tok.text)
		_, _ = p.next()
	}
	if len(tags) == 0 {
		return cifLoop{}, parseErr("CIF", loopTok.line, loopTok.col, "loop_ must be followed by at least one tag")
	}

	retain := false
	isAtomLoop := false
	isSymOpLoop := false
	for _, tag := range tags {
		switch {
		case isAtomSiteTag(tag):
			retain = true
			isAtomLoop = true
		case tag == "_space_group_symop_operation_xyz" || tag == "_symmetry_equiv_pos_as_xyz":
			retain = true
			isSymOpLoop = true
		}
	}

	var values []cifValue
	ncols := len(tags)
	rowBuf := make([]cifValue, 0, ncols)
	rows := 0

	for {
		if err := ctx.Err(); err != nil {
			return cifLoop{}, err
		}
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, mapCIFStreamErr(err, p.lex, lim)
		}
		if tok.kind == cifTokenStop {
			_, _ = p.next()
			if len(rowBuf) != 0 {
				return cifLoop{}, parseErr("CIF", tok.line, tok.col, "stop_ encountered in the middle of a loop row")
			}
			break
		}
		if !tok.isValue() {
			if len(rowBuf) != 0 {
				rem := rowBuf[0]
				return cifLoop{}, parseErr("CIF", rem.line, rem.col, "incomplete loop row: got %d values for %d columns", len(rowBuf), ncols)
			}
			break
		}
		val, err := p.next()
		if err != nil {
			return cifLoop{}, mapCIFStreamErr(err, p.lex, lim)
		}
		rowBuf = append(rowBuf, cifValue{
			text:    val.text,
			missing: val.kind == cifTokenValue && (val.text == "." || val.text == "?"),
			line:    val.line,
			col:     val.col,
		})
		if len(rowBuf) < ncols {
			continue
		}
		rows++
		if isAtomLoop && rows > lim.MaxAtoms {
			return cifLoop{}, limitErr("MaxAtoms (atom-site rows)", int64(lim.MaxAtoms), int64(rows))
		}
		if isSymOpLoop && rows > lim.MaxSymmetryOperations {
			return cifLoop{}, limitErr("MaxSymmetryOperations", int64(lim.MaxSymmetryOperations), int64(rows))
		}
		if retain {
			if len(values) > maxRetainedLoopValues-ncols {
				return cifLoop{}, limitErr("CIF loop values (bounded parser capacity)", maxRetainedLoopValues, int64(len(values)+ncols))
			}
			values = append(values, rowBuf...)
		}
		rowBuf = rowBuf[:0]
	}

	if !retain {
		return cifLoop{}, nil
	}
	return cifLoop{tags: tags, values: values, line: loopTok.line, col: loopTok.col}, nil
}

func isAtomSiteTag(tag string) bool {
	return strings.HasPrefix(tag, "_atom_site_")
}

func mapCIFStreamErr(err error, lex *cifLexer, lim Limits) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
	}
	if errors.Is(err, io.EOF) {
		return parseErr("CIF", lex.line, lex.col, "unexpected end of input")
	}
	return err
}
