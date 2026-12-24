package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// ParseMMCIF parses a bounded PDBx/mmCIF Cartesian atom_site subset from r. It
// honors ctx cancellation and enforces limits before retaining rows; zero fields
// in limits select DefaultLimits and negative fields return an error. MaxBytes
// bounds total bytes read, MaxAtoms bounds retained first-model atom rows, and
// loop width and retained value counts use the same bounded CIF infrastructure as
// ParseCIF. Malformed syntax or values return a *ParseError (Format "mmCIF") with
// 1-based Line and byte Column; exceeded budgets return a *LimitError.
//
// Supported PDBx subset and invariants:
//   - Input uses CIF 1.1 tokenization (LF/CRLF/CR, quotes, semicolon text fields,
//     comments, loop_, stop_, data_, dot-separated tags) and dot-separated
//     _atom_site.* tags (tags are case-insensitive). Underscore-separated
//     crystallographic _atom_site_* tags are not read by this branch. save_
//     frames and global_ blocks are skipped or rejected safely, and all block
//     and loop syntax is validated. One data_ block containing _atom_site.* tags
//     is selected using the same uniqueness rule as ParseCIF; multi-block
//     selection is recorded with DiagnosticDataBlock.
//   - Only the first model is retained: rows whose _atom_site.pdbx_PDB_model_num
//     matches the first row's positive integer model number are kept, while rows
//     from later models are validated syntactically and discarded during loop
//     streaming (so a large ensemble does not require retaining later models).
//     When the model-number column is absent, all atom_site rows form one model.
//     Scalar _atom_site.* tags are accepted for a single site and cannot be mixed
//     with an _atom_site loop.
//   - Cartesian coordinates must come from _atom_site.Cartn_x, .Cartn_y, and
//     .Cartn_z (standard uncertainty suffixes are accepted). Fractional-only
//     atom sites are rejected. Atom.Position is the unwrapped file position in
//     Angstroms; Cell is nil, HasFractional is false, and Fractional is zero.
//   - Atom.Label comes from _atom_site.label_atom_id, falling back to
//     _atom_site.type_symbol. Element comes from _atom_site.type_symbol when
//     recognized, otherwise conservatively from the label. Occupancy comes from
//     _atom_site.occupancy when present and not . or ?, and must be in [0, 1].
//     Atom.AlternateLocation comes from _atom_site.label_alt_id (unquoted missing
//     values become empty). Both ATOM and HETATM group_PDB rows are retained.
//     Atom.ID and SourceSite are dense zero-based row indices and
//     SymmetryOperation is 0.
//   - The returned structure is the PDBx asymmetric unit (ASU) exactly as listed:
//     no crystallographic cell, crystal symmetry expansion, wrapping, or
//     biological assembly is ever applied, even when _cell or symmetry tags exist.
//     Bonds is empty and no connectivity is inferred automatically; call
//     InferBonds to derive distance-based bonds. _struct_conn records are not
//     converted into bonds.
func ParseMMCIF(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	lex := newCIFLexer(ctx, bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096))
	p := &mmcifStreamParser{inner: &cifStreamParser{lex: lex}, lim: lim}
	blocks, err := parseMMCIFBlocks(ctx, p)
	if err != nil {
		return nil, err
	}
	block, err := selectMMCIFBlock(blocks)
	if err != nil {
		return nil, err
	}

	atoms, err := extractMMCIFAtomSites(ctx, block, lim.MaxAtoms)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var diags []Diagnostic
	if len(blocks) > 1 {
		diags = append(diags, Diagnostic{
			Kind: DiagnosticDataBlock,
			Message: fmt.Sprintf("selected data block %s with PDBx atom sites among %d data_ blocks; skipped %d non-selected block(s), all syntax-validated",
				block.name, len(blocks), len(blocks)-1),
			Line:   block.line,
			Column: block.col,
		})
	}

	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       nil,
		Cell:        nil,
		Diagnostics: diags,
	}, nil
}

type mmcifStreamParser struct {
	inner          *cifStreamParser
	lim            Limits
	retainedValues int
}

func (p *mmcifStreamParser) peek() (cifToken, error) {
	tok, err := p.inner.peek()
	if err != nil {
		return cifToken{}, mmcifStreamErr(err, p.inner.lex, p.lim)
	}
	return tok, nil
}

func (p *mmcifStreamParser) next() (cifToken, error) {
	tok, err := p.inner.next()
	if err != nil {
		return cifToken{}, mmcifStreamErr(err, p.inner.lex, p.lim)
	}
	return tok, nil
}

func mmcifStreamErr(err error, lex *cifLexer, lim Limits) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
	}
	if errors.Is(err, io.EOF) {
		return parseErr("mmCIF", lex.line, lex.col, "unexpected end of input")
	}
	var pe *ParseError
	if errors.As(err, &pe) {
		return &ParseError{Format: "mmCIF", Line: pe.Line, Column: pe.Column, Msg: pe.Msg}
	}
	return err
}

func isPDBxAtomSiteTag(tag string) bool {
	return strings.HasPrefix(tag, "_atom_site.")
}

func parseMMCIFBlocks(ctx context.Context, p *mmcifStreamParser) ([]*cifBlock, error) {
	first, err := p.next()
	if err != nil {
		return nil, err
	}
	if first.kind != cifTokenData {
		return nil, parseErr("mmCIF", first.line, first.col, "expected a data_ block header before PDBx mmCIF content")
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
		if peeked.kind == cifTokenEOF || peeked.kind == cifTokenData {
			block.endLine = peeked.line
			block.endCol = peeked.col
			if len(blocks) >= maxCIFDataBlocks {
				return nil, limitErr("mmCIF data_ blocks", maxCIFDataBlocks, int64(len(blocks)+1))
			}
			blocks = append(blocks, block)
			if _, err := p.next(); err != nil {
				return nil, err
			}
			if peeked.kind == cifTokenEOF {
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
		case cifTokenEOF:
			return nil, parseErr("mmCIF", tok.line, tok.col, "unexpected end of input")
		case cifTokenSave:
			if err := skipMMCIFSaveFrame(ctx, p, tok); err != nil {
				return nil, err
			}
		case cifTokenGlobal:
			return nil, parseErr("mmCIF", tok.line, tok.col, "global_ blocks are not supported")
		case cifTokenStop:
			return nil, parseErr("mmCIF", tok.line, tok.col, "unexpected stop_ outside a loop")
		case cifTokenTag:
			if prevLine, dup := seenTags[tok.text]; dup {
				return nil, parseErr("mmCIF", tok.line, tok.col, "duplicate tag %s (first defined on line %d)", tok.text, prevLine)
			}
			seenTags[tok.text] = tok.line
			valTok, err := p.next()
			if err != nil {
				return nil, err
			}
			if !valTok.isValue() {
				return nil, parseErr("mmCIF", tok.line, tok.col, "tag %s is missing its value", tok.text)
			}
			if isPDBxAtomSiteTag(tok.text) {
				block.scalars[tok.text] = cifValue{
					text:    valTok.text,
					missing: valTok.kind == cifTokenValue && (valTok.text == "." || valTok.text == "?"),
					line:    valTok.line,
					col:     valTok.col,
				}
			}
		case cifTokenLoop:
			loop, err := parseMMCIFLoop(ctx, p, tok, seenTags, true)
			if err != nil {
				return nil, err
			}
			if len(loop.tags) > 0 {
				block.loops = append(block.loops, loop)
			}
		default:
			return nil, parseErr("mmCIF", tok.line, tok.col, "unexpected value %q outside a tag assignment or loop", tok.text)
		}
	}
}

func skipMMCIFSaveFrame(ctx context.Context, p *mmcifStreamParser, open cifToken) error {
	if strings.EqualFold(open.text, "save_") {
		return parseErr("mmCIF", open.line, open.col, "unexpected closing save_ outside a save_ frame")
	}
	seenTags := make(map[string]int)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		peeked, err := p.peek()
		if err != nil {
			return err
		}
		if peeked.kind == cifTokenEOF || peeked.kind == cifTokenData {
			return parseErr("mmCIF", open.line, open.col, "unterminated save_ frame %s", open.text)
		}
		tok, err := p.next()
		if err != nil {
			return err
		}
		switch tok.kind {
		case cifTokenSave:
			if strings.EqualFold(tok.text, "save_") {
				return nil
			}
			return parseErr("mmCIF", tok.line, tok.col, "nested save_ frames are not supported")
		case cifTokenGlobal:
			return parseErr("mmCIF", tok.line, tok.col, "global_ inside a save_ frame is not supported")
		case cifTokenStop:
			return parseErr("mmCIF", tok.line, tok.col, "unexpected stop_ inside a save_ frame")
		case cifTokenTag:
			if prevLine, dup := seenTags[tok.text]; dup {
				return parseErr("mmCIF", tok.line, tok.col, "duplicate tag %s in save_ frame (first defined on line %d)", tok.text, prevLine)
			}
			seenTags[tok.text] = tok.line
			valTok, err := p.next()
			if err != nil {
				return err
			}
			if !valTok.isValue() {
				return parseErr("mmCIF", tok.line, tok.col, "tag %s in save_ frame is missing its value", tok.text)
			}
		case cifTokenLoop:
			if _, err := parseMMCIFLoop(ctx, p, tok, seenTags, false); err != nil {
				return err
			}
		default:
			return parseErr("mmCIF", tok.line, tok.col, "unexpected value %q inside save_ frame", tok.text)
		}
	}
}

func parseMMCIFLoop(ctx context.Context, p *mmcifStreamParser, loopTok cifToken, seenTags map[string]int, allowRetain bool) (cifLoop, error) {
	var tags []string
	for {
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, err
		}
		if tok.kind != cifTokenTag {
			break
		}
		if prevLine, dup := seenTags[tok.text]; dup {
			return cifLoop{}, parseErr("mmCIF", tok.line, tok.col, "duplicate loop tag %s (already defined on line %d)", tok.text, prevLine)
		}
		if len(tags) >= maxLoopColumns {
			return cifLoop{}, limitErr("loop columns", maxLoopColumns, int64(len(tags)+1))
		}
		seenTags[tok.text] = tok.line
		tags = append(tags, tok.text)
		if _, err := p.next(); err != nil {
			return cifLoop{}, err
		}
	}
	if len(tags) == 0 {
		return cifLoop{}, parseErr("mmCIF", loopTok.line, loopTok.col, "loop_ must be followed by at least one tag")
	}

	retain, isAtomLoop := false, false
	for _, tag := range tags {
		if isPDBxAtomSiteTag(tag) {
			retain = true
			isAtomLoop = true
		}
	}
	if !allowRetain {
		retain = false
		isAtomLoop = false
	}

	modelCol := -1
	if retain {
		modelCol = mmcifModelColumn(tags)
	}

	var values []cifValue
	ncols := len(tags)
	rowBuf := make([]cifValue, 0, ncols)
	retainedRows := 0
	var firstModel uint64
	hasFirstModel := false

	for {
		if err := ctx.Err(); err != nil {
			return cifLoop{}, err
		}
		tok, err := p.peek()
		if err != nil {
			return cifLoop{}, err
		}
		if tok.kind == cifTokenStop {
			if _, err := p.next(); err != nil {
				return cifLoop{}, err
			}
			if len(rowBuf) != 0 {
				return cifLoop{}, parseErr("mmCIF", tok.line, tok.col, "stop_ encountered in the middle of a loop row")
			}
			break
		}
		if !tok.isValue() {
			if len(rowBuf) != 0 {
				return cifLoop{}, parseErr("mmCIF", rowBuf[0].line, rowBuf[0].col, "incomplete loop row: got %d values for %d columns", len(rowBuf), ncols)
			}
			break
		}
		val, err := p.next()
		if err != nil {
			return cifLoop{}, err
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

		keep := true
		if modelCol >= 0 {
			v := rowBuf[modelCol]
			if v.missing {
				return cifLoop{}, parseErr("mmCIF", v.line, v.col, "missing _atom_site.pdbx_PDB_model_num value")
			}
			m, err := parseDecimalUint(strings.TrimSpace(v.text), 31)
			if err != nil || m == 0 {
				return cifLoop{}, parseErr("mmCIF", v.line, v.col, "invalid _atom_site.pdbx_PDB_model_num %q: expected positive integer", v.text)
			}
			if !hasFirstModel {
				firstModel = m
				hasFirstModel = true
			} else {
				keep = m == firstModel
			}
		}

		if keep {
			retainedRows++
			if isAtomLoop && retainedRows > p.lim.MaxAtoms {
				return cifLoop{}, limitErr("MaxAtoms", int64(p.lim.MaxAtoms), int64(retainedRows))
			}
			if retain {
				nextLoop := len(values) + ncols
				nextTotal := p.retainedValues + ncols
				if nextLoop > maxRetainedLoopValues || nextTotal > maxRetainedLoopValues {
					return cifLoop{}, limitErr("mmCIF loop values (bounded parser capacity)", maxRetainedLoopValues, int64(nextTotal))
				}
				values = append(values, rowBuf...)
				p.retainedValues = nextTotal
			}
		}
		rowBuf = rowBuf[:0]
	}

	if !retain {
		return cifLoop{}, nil
	}
	return cifLoop{tags: tags, values: values, line: loopTok.line, col: loopTok.col}, nil
}

func mmcifModelColumn(tags []string) int {
	for _, name := range []string{"_atom_site.pdbx_pdb_model_num", "_atom_site.pdbx_model_num"} {
		for i, tag := range tags {
			if tag == name {
				return i
			}
		}
	}
	return -1
}

func selectMMCIFBlock(blocks []*cifBlock) (*cifBlock, error) {
	if len(blocks) == 0 {
		return nil, parseErr("mmCIF", 1, 1, "no data_ blocks found")
	}
	var candidates []*cifBlock
	for _, b := range blocks {
		if mmcifBlockHasAtomSites(b) {
			candidates = append(candidates, b)
		}
	}
	if len(candidates) > 1 {
		return nil, parseErr("mmCIF", candidates[1].line, candidates[1].col, "ambiguous mmCIF: multiple data_ blocks contain _atom_site. tags")
	}
	if len(candidates) == 1 {
		return candidates[0], nil
	}
	if len(blocks) == 1 {
		return blocks[0], nil
	}
	return nil, parseErr("mmCIF", blocks[1].line, blocks[1].col, "no data_ block uniquely contains _atom_site. tags")
}

func mmcifBlockHasAtomSites(block *cifBlock) bool {
	for tag := range block.scalars {
		if isPDBxAtomSiteTag(tag) {
			return true
		}
	}
	for i := range block.loops {
		for _, tag := range block.loops[i].tags {
			if isPDBxAtomSiteTag(tag) {
				return true
			}
		}
	}
	return false
}

func extractMMCIFAtomSites(ctx context.Context, block *cifBlock, maxAtoms int) ([]Atom, error) {
	var atomLoop *cifLoop
	for i := range block.loops {
		lp := &block.loops[i]
		if !loopHasTagMatching(lp, isPDBxAtomSiteTag) {
			continue
		}
		if atomLoop != nil {
			return nil, parseErr("mmCIF", lp.line, lp.col, "_atom_site. columns must belong to a single loop")
		}
		atomLoop = lp
	}

	for tag, val := range block.scalars {
		if !isPDBxAtomSiteTag(tag) {
			continue
		}
		if atomLoop != nil {
			return nil, parseErr("mmCIF", val.line, val.col, "cannot mix scalar and loop atom_site tags (%s)", tag)
		}
	}
	if atomLoop == nil {
		if len(block.scalars) == 0 {
			return nil, parseErr("mmCIF", block.endLine, block.endCol, "no _atom_site. tags found")
		}
		sorted := sortedMMCIFScalarLoop(block.scalars)
		atomLoop = &sorted
	}

	return extractMMCIFAtomRows(ctx, atomLoop, maxAtoms, block.endLine, block.endCol)
}

func sortedMMCIFScalarLoop(scalars map[string]cifValue) cifLoop {
	tags := make([]string, 0, len(scalars))
	for tag := range scalars {
		if isPDBxAtomSiteTag(tag) {
			tags = append(tags, tag)
		}
	}
	sort.Strings(tags)
	values := make([]cifValue, len(tags))
	line, col := 0, 0
	for i, tag := range tags {
		values[i] = scalars[tag]
		if line == 0 || values[i].line < line {
			line, col = values[i].line, values[i].col
		}
	}
	return cifLoop{tags: tags, values: values, line: line, col: col}
}

func extractMMCIFAtomRows(ctx context.Context, lp *cifLoop, maxAtoms, endLine, endCol int) ([]Atom, error) {
	labelIdx := lp.colIndex("_atom_site.label_atom_id")
	typeIdx := lp.colIndex("_atom_site.type_symbol")
	occIdx := lp.colIndex("_atom_site.occupancy")
	altIdx := lp.colIndex("_atom_site.label_alt_id")
	disorderIdx := lp.colIndex("_atom_site.disorder_group")
	cx := lp.colIndex("_atom_site.cartn_x")
	cy := lp.colIndex("_atom_site.cartn_y")
	cz := lp.colIndex("_atom_site.cartn_z")

	if labelIdx < 0 && typeIdx < 0 {
		return nil, parseErr("mmCIF", lp.line, lp.col, "atom sites require _atom_site.label_atom_id or _atom_site.type_symbol")
	}
	if cx < 0 || cy < 0 || cz < 0 {
		return nil, parseErr("mmCIF", lp.line, lp.col, "PDBx atom sites require Cartesian _atom_site.Cartn_x, .Cartn_y, and .Cartn_z columns")
	}

	rows := lp.rows()
	if rows == 0 {
		return nil, parseErr("mmCIF", endLine, endCol, "no atom sites found")
	}
	if rows > maxAtoms {
		return nil, limitErr("MaxAtoms", int64(maxAtoms), int64(rows))
	}

	atoms := make([]Atom, 0, rows)
	ncols := len(lp.tags)
	coordIdx := [3]int{cx, cy, cz}
	for r := 0; r < rows; r++ {
		if r&63 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		row := lp.values[r*ncols : (r+1)*ncols]
		var pos Vec3
		for k, idx := range coordIdx {
			v := row[idx]
			if v.missing {
				return nil, parseErr("mmCIF", v.line, v.col, "missing required coordinate in %s", lp.tags[idx])
			}
			f, err := parseCIFNumber(v.text)
			if err != nil {
				return nil, parseErr("mmCIF", v.line, v.col, "invalid Cartesian coordinate %q", v.text)
			}
			pos[k] = f
		}

		typeText := ""
		if typeIdx >= 0 && !row[typeIdx].missing {
			typeText = strings.TrimSpace(row[typeIdx].text)
		}
		labelText := ""
		if labelIdx >= 0 && !row[labelIdx].missing {
			labelText = strings.TrimSpace(row[labelIdx].text)
		}
		label := labelText
		if label == "" {
			label = typeText
		}
		if label == "" {
			v := row[0]
			if labelIdx >= 0 {
				v = row[labelIdx]
			}
			return nil, parseErr("mmCIF", v.line, v.col, "both atom label and type symbol are missing")
		}

		elem := ElementUnknown
		if typeText != "" {
			elem = elementFromTypeSymbol(typeText)
		}
		if elem == ElementUnknown && labelText != "" {
			elem = elementFromLabel(labelText)
		}

		occ := 0.0
		occKnown := false
		if occIdx >= 0 && !row[occIdx].missing {
			v := row[occIdx]
			f, err := parseCIFNumber(v.text)
			if err != nil || f < 0 || f > 1 {
				return nil, parseErr("mmCIF", v.line, v.col, "occupancy %q must be a finite number in [0,1]", v.text)
			}
			occ, occKnown = f, true
		}

		altLocation := ""
		if altIdx >= 0 && !row[altIdx].missing {
			altLocation = strings.TrimSpace(row[altIdx].text)
		}
		disorderGroup := ""
		if disorderIdx >= 0 && !row[disorderIdx].missing {
			disorderGroup = strings.TrimSpace(row[disorderIdx].text)
			if disorderGroup == "0" {
				disorderGroup = ""
			}
		}

		atoms = append(atoms, Atom{
			ID:                BaseCellAtomID(len(atoms)),
			SourceSite:        SourceSiteID(len(atoms)),
			SymmetryOperation: 0,
			Element:           elem,
			Label:             label,
			Position:          pos,
			Fractional:        Fractional{},
			HasFractional:     false,
			Occupancy:         occ,
			OccupancyKnown:    occKnown,
			AlternateLocation: altLocation,
			DisorderGroup:     disorderGroup,
		})
	}
	return atoms, nil
}
