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
	maxCIFDataBlocks      = 4096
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
	name    string
	line    int
	col     int
	endLine int
	endCol  int
}

type cifStreamParser struct {
	lex            *cifLexer
	peeked         cifToken
	hasPeek        bool
	retainedValues int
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

func parseCIFBlocks(ctx context.Context, lex *cifLexer, lim Limits) ([]*cifBlock, error) {
	p := &cifStreamParser{lex: lex}
	first, err := p.next()
	if err != nil {
		return nil, mapCIFStreamErr(err, lex, lim)
	}
	if first.kind != cifTokenData {
		return nil, parseErr("CIF", first.line, first.col, "expected a data_ block header before CIF content")
	}

	var blocks []*cifBlock
	block := &cifBlock{scalars: make(map[string]cifValue), name: first.text, line: first.line, col: first.col}
	seenTags := make(map[string]int)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		peeked, err := p.peek()
		if err != nil {
			return nil, mapCIFStreamErr(err, lex, lim)
		}
		if peeked.kind == cifTokenEOF || peeked.kind == cifTokenData {
			block.endLine = peeked.line
			block.endCol = peeked.col
			if len(blocks) >= maxCIFDataBlocks {
				return nil, limitErr("CIF data_ blocks", maxCIFDataBlocks, int64(len(blocks)+1))
			}
			blocks = append(blocks, block)
			_, _ = p.next()
			if peeked.kind == cifTokenEOF {
				return blocks, nil
			}
			block = &cifBlock{scalars: make(map[string]cifValue), name: peeked.text, line: peeked.line, col: peeked.col}
			seenTags = make(map[string]int)
			continue
		}

		tok, err := p.next()
		if err != nil {
			return nil, mapCIFStreamErr(err, lex, lim)
		}
		switch tok.kind {
		case cifTokenEOF:
			return nil, mapCIFStreamErr(io.EOF, lex, lim)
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

func selectCIFBlock(blocks []*cifBlock) (*cifBlock, error) {
	if len(blocks) == 0 {
		return nil, parseErr("CIF", 1, 1, "no data_ blocks found")
	}
	var candidates []*cifBlock
	for _, b := range blocks {
		if cifBlockHasAtomSite(b) {
			candidates = append(candidates, b)
		}
	}
	if len(candidates) > 1 {
		return nil, parseErr("CIF", candidates[1].line, candidates[1].col, "ambiguous CIF: multiple data_ blocks contain _atom_site_ tags")
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if len(blocks) == 1 {
		return blocks[0], nil
	}
	return nil, parseErr("CIF", blocks[1].line, blocks[1].col, "no data_ block uniquely contains _atom_site_ tags")
}

func cifBlockHasAtomSite(block *cifBlock) bool {
	for tag := range block.scalars {
		if isAtomSiteTag(tag) {
			return true
		}
	}
	for i := range block.loops {
		for _, tag := range block.loops[i].tags {
			if isAtomSiteTag(tag) {
				return true
			}
		}
	}
	return false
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
	isGeomBondLoop := false
	for _, tag := range tags {
		switch {
		case isAtomSiteTag(tag):
			retain = true
			isAtomLoop = true
		case tag == "_space_group_symop_operation_xyz" || tag == "_symmetry_equiv_pos_as_xyz":
			retain = true
			isSymOpLoop = true
		case isGeomBondTag(tag):
			retain = true
			isGeomBondLoop = true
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
		if isGeomBondLoop && rows > lim.MaxBonds {
			return cifLoop{}, limitErr("MaxBonds (geom-bond rows)", int64(lim.MaxBonds), int64(rows))
		}
		if retain {
			nextLoop := len(values) + ncols
			nextTotal := p.retainedValues + ncols
			if nextLoop > maxRetainedLoopValues || nextTotal > maxRetainedLoopValues {
				return cifLoop{}, limitErr("CIF loop values (bounded parser capacity)", maxRetainedLoopValues, int64(nextTotal))
			}
			values = append(values, rowBuf...)
			p.retainedValues = nextTotal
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

func isGeomBondTag(tag string) bool {
	return strings.HasPrefix(tag, "_geom_bond_")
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
