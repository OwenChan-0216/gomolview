package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

const (
	maxCIF2ContainerDepth = 64
	maxCIF2ContainerItems = 1_000_000
)

// ParseCIF2 parses a bounded crystal-structure CIF 2.0 lexical subset from r.
// It honors ctx cancellation and enforces limits before the corresponding
// allocation or expansion; zero fields in limits select DefaultLimits and
// negative fields return an error. Syntax and value errors return a
// *ParseError with Format "CIF2" and 1-based line and byte column; exceeded
// budgets return a *LimitError.
//
// Supported CIF 2.0 lexical subset:
//   - Required magic code at the start of line 1: "##CIF_2.0" or the escaped
//     "#\#CIF_2.0" spelling, optionally preceded by a UTF-8 BOM, and followed
//     by whitespace (or end of line). Remaining text on the magic line is
//     treated as a version-comment tail. Input must be valid UTF-8; C0 control
//     characters other than tab/LF/CR and DEL are rejected.
//   - One or more data_ blocks with non-empty codes and unique case-insensitive
//     tags per block; at most 4096 data_ blocks and 4096 loop columns. Tag and
//     loop_/stop_ keywords are case-insensitive. Block selection, P1 fallback
//     diagnostics, and non-selected block syntax validation match ParseCIF.
//   - Values: unquoted bare values (stopping at CIF whitespace or []{} delimiters),
//     single- or double-quoted strings on one line (closed at the first matching
//     quote, which must be followed by whitespace, ']', '}', or EOF), raw
//     triple-quoted strings (”'...”' or """...""") that may span lines and end
//     at the first matching triple quote, and semicolon text fields with the
//     opening and closing ';' at byte column 1. Unquoted '.' and '?' are
//     inapplicable/unknown missing values. Numbers support standard uncertainty
//     suffixes such as 5.431(2); NaN, Inf, hex, and underscores are rejected.
//     Loop rows must be complete and values whitespace-separated; optional
//     stop_ is accepted at row boundaries.
//   - CIF2 lists [ ... ] and tables { key:value ... } are syntax-checked with a
//     nesting depth limit of 64 and a cumulative limit of 1,000,000 container
//     items/elements. Table keys must be inline quoted or bare scalars with an
//     immediately adjacent ':' and each key has one value. Container values on
//     non-crystal scalar tags or unrelated loops are discarded without being
//     retained. List/table values for crystal tags (_cell_length_/angle_,
//     _atom_site_, _geom_bond_, _space_group_, _symmetry_) or inside retained
//     crystal loops are rejected with *ParseError.
//   - Full STAR2 nesting is not supported: save_ frames (including nested save
//     frames), global_ blocks, and $frame references are rejected.
//
// Crystal semantics are shared with ParseCIF: required _cell_length_a/b/c and
// _cell_angle_alpha/beta/gamma, _atom_site_ fractional or Cartesian coordinates
// (Cartesian sites keep Cartesian Position and derive Fractional, while
// symmetry-expanded atoms use wrapped [0,1) fractional positions), element
// inference from type_symbol or label, occupancy, disorder group, alternate
// location, explicit xyz or catalogued standard space-group symmetry, special
// position/overlap diagnostics, and explicit _geom_bond_ loops. Use InferBonds
// for explicit-preserving distance-based bond inference.
func ParseCIF2(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	br := bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096)
	lex := newCIF2Lexer(ctx, br, minInt64(maxLineBytes, lim.MaxBytes))
	if err := lex.consumeMagicLine(); err != nil {
		return nil, wrapCIF2Err(mapCIF2StreamErr(err, lex, lim))
	}
	blocks, err := parseCIF2Blocks(ctx, lex, lim)
	if err != nil {
		return nil, wrapCIF2Err(mapCIF2StreamErr(err, lex, lim))
	}
	st, err := buildCIF2Structure(ctx, blocks, lim)
	if err != nil {
		return nil, wrapCIF2Err(err)
	}
	return st, nil
}

func wrapCIF2Err(err error) error {
	if err == nil {
		return nil
	}
	var pe *ParseError
	if errors.As(err, &pe) {
		cp := *pe
		cp.Format = "CIF2"
		return &cp
	}
	return err
}

func mapCIF2StreamErr(err error, lex *cif2Lexer, lim Limits) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
	}
	if errors.Is(err, io.EOF) {
		return parseErr("CIF2", lex.line, lex.col, "unexpected end of input")
	}
	return wrapCIF2Err(err)
}

type cif2StreamParser struct {
	ctx            context.Context
	lex            *cif2Lexer
	lim            Limits
	peeked         cif2Token
	hasPeek        bool
	retainedValues int
	containerItems int
}

func (p *cif2StreamParser) peek() (cif2Token, error) {
	if p.hasPeek {
		return p.peeked, nil
	}
	tok, err := p.lex.nextToken()
	if err != nil {
		return cif2Token{}, mapCIF2StreamErr(err, p.lex, p.lim)
	}
	p.peeked = tok
	p.hasPeek = true
	return tok, nil
}

func (p *cif2StreamParser) next() (cif2Token, error) {
	tok, err := p.peek()
	p.hasPeek = false
	return tok, err
}

func parseCIF2Blocks(ctx context.Context, lex *cif2Lexer, lim Limits) ([]*cifBlock, error) {
	p := &cif2StreamParser{ctx: ctx, lex: lex, lim: lim}
	first, err := p.next()
	if err != nil {
		return nil, err
	}
	if first.kind != cif2TokenData {
		return nil, parseErr("CIF2", first.line, first.col, "expected a data_ block header after the CIF 2.0 magic line")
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
			return nil, err
		}
		if peeked.kind == cif2TokenEOF || peeked.kind == cif2TokenData {
			block.endLine = peeked.line
			block.endCol = peeked.col
			if len(blocks) >= maxCIFDataBlocks {
				return nil, limitErr("CIF data_ blocks", maxCIFDataBlocks, int64(len(blocks)+1))
			}
			blocks = append(blocks, block)
			_, _ = p.next()
			if peeked.kind == cif2TokenEOF {
				return blocks, nil
			}
			block = &cifBlock{scalars: make(map[string]cifValue), name: peeked.text, line: peeked.line, col: peeked.col}
			seenTags = make(map[string]int)
			continue
		}

		tok, err := p.next()
		if err != nil {
			return nil, err
		}
		switch tok.kind {
		case cif2TokenSave:
			return nil, parseErr("CIF2", tok.line, tok.col, "save_ frames and nested STAR2 frames are not supported")
		case cif2TokenGlobal:
			return nil, parseErr("CIF2", tok.line, tok.col, "global_ blocks are not supported")
		case cif2TokenStop:
			return nil, parseErr("CIF2", tok.line, tok.col, "unexpected stop_ outside a loop")
		case cif2TokenTag:
			if prevLine, ok := seenTags[tok.text]; ok {
				return nil, parseErr("CIF2", tok.line, tok.col, "duplicate tag %s (first defined on line %d)", tok.text, prevLine)
			}
			seenTags[tok.text] = tok.line
			valTok, err := p.peek()
			if err != nil {
				return nil, err
			}
			if valTok.kind == cif2TokenListOpen || valTok.kind == cif2TokenTableOpen {
				if isCIF2CrystalSemanticTag(tok.text) {
					return nil, parseErr("CIF2", valTok.line, valTok.col, "list/table value is not supported for crystal tag %s", tok.text)
				}
				_, _ = p.next()
				if err := p.skipComposite(valTok, 0); err != nil {
					return nil, err
				}
				continue
			}
			if !valTok.isValue() || !valTok.leadingSpace {
				return nil, parseErr("CIF2", tok.line, tok.col, "tag %s is missing a whitespace-separated value", tok.text)
			}
			valTok, _ = p.next()
			block.scalars[tok.text] = cifValue{
				text:    valTok.text,
				missing: valTok.kind == cif2TokenValue && (valTok.text == "." || valTok.text == "?"),
				line:    valTok.line,
				col:     valTok.col,
			}
		case cif2TokenLoop:
			loop, err := p.parseLoop(tok, seenTags)
			if err != nil {
				return nil, err
			}
			if len(loop.tags) > 0 {
				block.loops = append(block.loops, loop)
			}
		default:
			return nil, parseErr("CIF2", tok.line, tok.col, "unexpected token or value %q outside a tag assignment or loop", tok.text)
		}
	}
}

func (p *cif2StreamParser) parseLoop(loopTok cif2Token, seenTags map[string]int) (cifLoop, error) {
	var tags []string
	for {
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, err
		}
		if tok.kind != cif2TokenTag {
			break
		}
		if !tok.leadingSpace {
			return cifLoop{}, parseErr("CIF2", tok.line, tok.col, "loop tags must be separated by whitespace")
		}
		if _, dup := seenTags[tok.text]; dup {
			return cifLoop{}, parseErr("CIF2", tok.line, tok.col, "duplicate loop tag %s", tok.text)
		}
		if len(tags) >= maxLoopColumns {
			return cifLoop{}, limitErr("loop columns", maxLoopColumns, int64(len(tags)+1))
		}
		seenTags[tok.text] = tok.line
		tags = append(tags, tok.text)
		_, _ = p.next()
	}
	if len(tags) == 0 {
		return cifLoop{}, parseErr("CIF2", loopTok.line, loopTok.col, "loop_ must be followed by at least one tag")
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
	rowCols := 0
	rows := 0
	rowStartLine, rowStartCol := loopTok.line, loopTok.col

	for {
		if err := p.ctx.Err(); err != nil {
			return cifLoop{}, err
		}
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, err
		}
		if tok.kind == cif2TokenStop {
			_, _ = p.next()
			if rowCols != 0 {
				return cifLoop{}, parseErr("CIF2", tok.line, tok.col, "stop_ encountered in the middle of a loop row")
			}
			break
		}
		isComposite := tok.kind == cif2TokenListOpen || tok.kind == cif2TokenTableOpen
		if !tok.isValue() && !isComposite {
			if rowCols != 0 {
				return cifLoop{}, parseErr("CIF2", rowStartLine, rowStartCol, "incomplete loop row: got %d values for %d columns", rowCols, ncols)
			}
			break
		}
		if !tok.leadingSpace {
			return cifLoop{}, parseErr("CIF2", tok.line, tok.col, "loop values must be separated by whitespace")
		}
		if rowCols == 0 {
			rowStartLine, rowStartCol = tok.line, tok.col
		}
		val, _ := p.next()
		if isComposite {
			if retain {
				return cifLoop{}, parseErr("CIF2", val.line, val.col, "list/table values are not supported in retained crystal loops")
			}
			if err := p.skipComposite(val, 0); err != nil {
				return cifLoop{}, err
			}
		} else if retain {
			rowBuf = append(rowBuf, cifValue{
				text:    val.text,
				missing: val.kind == cif2TokenValue && (val.text == "." || val.text == "?"),
				line:    val.line,
				col:     val.col,
			})
		}
		rowCols++
		if rowCols < ncols {
			continue
		}
		rows++
		if isAtomLoop && rows > p.lim.MaxAtoms {
			return cifLoop{}, limitErr("MaxAtoms (atom-site rows)", int64(p.lim.MaxAtoms), int64(rows))
		}
		if isSymOpLoop && rows > p.lim.MaxSymmetryOperations {
			return cifLoop{}, limitErr("MaxSymmetryOperations", int64(p.lim.MaxSymmetryOperations), int64(rows))
		}
		if isGeomBondLoop && rows > p.lim.MaxBonds {
			return cifLoop{}, limitErr("MaxBonds (geom-bond rows)", int64(p.lim.MaxBonds), int64(rows))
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
		rowCols = 0
		rowBuf = rowBuf[:0]
	}

	if !retain {
		return cifLoop{}, nil
	}
	return cifLoop{tags: tags, values: values, line: loopTok.line, col: loopTok.col}, nil
}

func (p *cif2StreamParser) bumpContainerItem() error {
	p.containerItems++
	if p.containerItems > maxCIF2ContainerItems {
		return limitErr("CIF2 container items", maxCIF2ContainerItems, int64(p.containerItems))
	}
	return p.ctx.Err()
}

func (p *cif2StreamParser) skipComposite(open cif2Token, depth int) error {
	if depth >= maxCIF2ContainerDepth {
		return limitErr("CIF2 container nesting depth", maxCIF2ContainerDepth, int64(depth+1))
	}
	if open.kind == cif2TokenListOpen {
		count := 0
		for {
			if err := p.ctx.Err(); err != nil {
				return err
			}
			tok, err := p.peek()
			if err != nil {
				return err
			}
			if tok.kind == cif2TokenListClose {
				_, _ = p.next()
				return nil
			}
			if tok.kind == cif2TokenTableClose {
				return parseErr("CIF2", tok.line, tok.col, "mismatched '}' closing delimiter inside list value")
			}
			isComposite := tok.kind == cif2TokenListOpen || tok.kind == cif2TokenTableOpen
			if !tok.isValue() && !isComposite {
				return parseErr("CIF2", tok.line, tok.col, "unexpected token in list value (expected value or ']')")
			}
			if count > 0 && !tok.leadingSpace {
				return parseErr("CIF2", tok.line, tok.col, "list elements must be separated by whitespace")
			}
			val, _ := p.next()
			if err := p.bumpContainerItem(); err != nil {
				return err
			}
			if isComposite {
				if err := p.skipComposite(val, depth+1); err != nil {
					return err
				}
			}
			count++
		}
	}

	if open.kind == cif2TokenTableOpen {
		count := 0
		for {
			if err := p.ctx.Err(); err != nil {
				return err
			}
			if p.hasPeek {
				return parseErr("CIF2", open.line, open.col, "internal error: unexpected peeked token in table parser")
			}
			key, err := p.lex.readTableKey()
			if err != nil {
				return mapCIF2StreamErr(err, p.lex, p.lim)
			}
			if key.kind == cif2TokenTableClose {
				return nil
			}
			if count > 0 && !key.leadingSpace {
				return parseErr("CIF2", key.line, key.col, "table entries must be separated by whitespace")
			}
			if err := p.lex.consumeColonImmediately(); err != nil {
				return mapCIF2StreamErr(err, p.lex, p.lim)
			}
			val, err := p.next()
			if err != nil {
				return err
			}
			isComposite := val.kind == cif2TokenListOpen || val.kind == cif2TokenTableOpen
			if !val.isValue() && !isComposite {
				return parseErr("CIF2", val.line, val.col, "table key %q is missing its value", key.text)
			}
			if err := p.bumpContainerItem(); err != nil {
				return err
			}
			if isComposite {
				if err := p.skipComposite(val, depth+1); err != nil {
					return err
				}
			}
			count++
		}
	}

	return parseErr("CIF2", open.line, open.col, "internal error: non-container token passed to skipComposite")
}

func isCIF2CrystalSemanticTag(tag string) bool {
	return strings.HasPrefix(tag, "_cell_length_") || strings.HasPrefix(tag, "_cell_angle_") ||
		strings.HasPrefix(tag, "_atom_site_") || strings.HasPrefix(tag, "_geom_bond_") ||
		strings.HasPrefix(tag, "_space_group_") || strings.HasPrefix(tag, "_symmetry_")
}

func buildCIF2Structure(ctx context.Context, blocks []*cifBlock, lim Limits) (*Structure, error) {
	block, err := selectCIFBlock(blocks)
	if err != nil {
		return nil, err
	}
	lat, err := parseCIFLattice(block)
	if err != nil {
		return nil, err
	}
	sym, err := resolveCIFSymmetry(block, lat)
	if err != nil {
		return nil, err
	}
	ops := sym.ops
	implicitIdentity := sym.implicitIdentity
	diagnostics := append([]Diagnostic(nil), sym.diagnostics...)
	if len(blocks) > 1 {
		diagnostics = append(diagnostics, Diagnostic{
			Kind: DiagnosticDataBlock,
			Message: fmt.Sprintf("selected data block %s with atom sites among %d data_ blocks; skipped %d non-selected block(s), all syntax-validated",
				block.name, len(blocks), len(blocks)-1),
			Line:   block.line,
			Column: block.col,
		})
	}
	if len(ops) > lim.MaxSymmetryOperations {
		return nil, limitErr("MaxSymmetryOperations", int64(lim.MaxSymmetryOperations), int64(len(ops)))
	}

	sites, err := extractCIFAtomSites(block, lat)
	if err != nil {
		return nil, err
	}
	if len(sites) == 0 {
		return nil, parseErr("CIF2", block.endLine, block.endCol, "no atom sites found")
	}
	if len(sites) > lim.MaxAtoms {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(len(sites)))
	}

	numOps := len(ops)
	if int64(len(sites)) > int64(lim.MaxCellInstances)/int64(numOps) {
		return nil, limitErr("MaxCellInstances (symmetry expansion instances)", int64(lim.MaxCellInstances), int64(lim.MaxCellInstances)+1)
	}

	atoms := make([]Atom, 0, len(sites))
	mergeTolSq := symmetryMergeTolAng * symmetryMergeTolAng
	observations := make([]specialSiteObservation, 0)
	for i, site := range sites {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		seenPos := make([]Fractional, 0, min(numOps, 32))
		minOtherDistSq := math.Inf(1)
		for j, op := range ops {
			if j%64 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			rawFrac := op.apply(site.frac)
			for _, v := range rawFrac {
				if !isFinite(v) {
					return nil, parseErr("CIF2", site.line, site.col, "symmetry operation produced non-finite coordinates")
				}
			}
			frac := Fractional{wrapUnit(rawFrac[0]), wrapUnit(rawFrac[1]), wrapUnit(rawFrac[2])}
			duplicate := false
			for _, prev := range seenPos {
				d := Fractional{
					frac[0] - prev[0] - math.Round(frac[0]-prev[0]),
					frac[1] - prev[1] - math.Round(frac[1]-prev[1]),
					frac[2] - prev[2] - math.Round(frac[2]-prev[2]),
				}
				cart := lat.FractionalToCartesian(d)
				d2 := dot3(cart, cart)
				if d2 <= mergeTolSq {
					duplicate = true
					break
				}
				if d2 < minOtherDistSq {
					minOtherDistSq = d2
				}
			}
			if duplicate {
				continue
			}
			seenPos = append(seenPos, frac)
			if len(atoms) >= lim.MaxAtoms {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(len(atoms)+1))
			}
			symID := SymmetryOperationID(j + 1)
			if implicitIdentity {
				symID = 0
			}
			atoms = append(atoms, Atom{
				ID:                BaseCellAtomID(len(atoms)),
				SourceSite:        SourceSiteID(i),
				SymmetryOperation: symID,
				Element:           site.elem,
				Label:             site.label,
				Position:          lat.FractionalToCartesian(frac),
				Fractional:        frac,
				HasFractional:     true,
				Occupancy:         site.occupancy,
				OccupancyKnown:    site.occupancyKnown,
				AlternateLocation: site.altLocation,
				DisorderGroup:     site.disorderGroup,
			})
		}
		deduped := numOps - len(seenPos)
		nearDist := math.Sqrt(minOtherDistSq)
		if deduped > 0 || nearDist < specialPositionNearTolAng {
			observations = append(observations, specialSiteObservation{
				label: site.label, line: site.line, col: site.col,
				siteIndex: i, mult: len(seenPos), opsCount: numOps, deduped: deduped, nearDist: nearDist,
			})
		}
	}

	diagnostics = appendSpecialPositionDiagnostics(diagnostics, observations)
	diagnostics, err = appendSiteOverlapDiagnostics(ctx, diagnostics, atoms, lat)
	if err != nil {
		return nil, err
	}
	bonds, err := extractCIFGeomBonds(ctx, block, lat, ops, implicitIdentity, sites, atoms, lim.MaxBonds)
	if err != nil {
		return nil, err
	}
	cellCopy := lat
	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       bonds,
		Cell:        &cellCopy,
		Diagnostics: diagnostics,
	}, nil
}
