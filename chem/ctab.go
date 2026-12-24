package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"strings"
)

const (
	ctabGeometry2DDiagnostic DiagnosticKind = "geometry_2d"
	sdfFirstRecordDiagnostic DiagnosticKind = "sdf_first_record"
	ctabMaxLogicalTokens                    = 65536
	ctabMaxBlockNesting                     = 1024
)

// ParseMOL parses one bounded MDL molfile (V2000 or V3000 CTAB) from r. It honors
// ctx cancellation and enforces Limits before allocating atom or bond storage;
// zero fields in limits select DefaultLimits and negative fields are rejected.
// MaxBytes bounds total bytes read, and individual physical lines are bounded by
// 1 MiB (or MaxBytes when smaller). Malformed syntax or values return a
// *ParseError with a 1-based line and byte column; exceeded budgets return a
// *LimitError.
//
// V2000 uses fixed-width columns: natoms and nbonds occupy bytes [0:3] and [3:6]
// of the counts line, x/y/z occupy [0:10], [10:20], and [20:30] of atom lines,
// the atom symbol occupies [31:34], and bond endpoints/type occupy [0:3], [3:6],
// and [6:9]. V3000 accepts logical lines continued by a trailing '-' outside
// quotes, single- or double-quoted tokens (including quotes inside key=value
// tokens), and non-sequential, non-contiguous positive atom and bond indices.
// Bond endpoints in V3000 refer to V30 atom indices and are mapped to dense
// Atom.ID values 0..N-1; SourceSite is the 0-based atom row index.
//
// Explicit bonds have Source=BondSourceFile and Shift=0. Bond types 1, 2, and 3
// map to covalent orders 1, 2, and 3 with OrderKnown=true. Type 4 (aromatic) maps
// to order 1.5 with OrderKnown=true. Types 5-8 are BondKindQuery, type 9 is
// BondKindCoordination, and type 10 is BondKindHydrogen; these have Order=0 and
// OrderKnown=false. Property records such as M  CHG, M  ISO, M  SGROUP, and V30
// atom/bond key=value properties are read within bounded lines and ignored
// without applying charges or expanding Sgroups, Rgroups, or reaction containers.
// RXN/RDF/RGF reaction containers are rejected. Pseudo or unrecognized atom
// symbols are retained with Element=ElementUnknown and Label set to the symbol.
// Cell is nil, HasFractional is false, and OccupancyKnown is false. An explicit
// 2D marker in header line 2 records a Diagnostic with Kind "geometry_2d".
// Content after the terminating M  END line is ignored (subject to MaxBytes).
func ParseMOL(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
	return parseCTAB(ctx, r, limits, "MOL", false)
}

// ParseSDF parses the first molecule record of a bounded MDL SDfile (V2000 or
// V3000 CTAB) from r, using the same CTAB subset and bond conventions as ParseMOL.
// It honors ctx cancellation and Limits (zero fields select DefaultLimits,
// negative fields are errors), bounds lines to 1 MiB (or MaxBytes when smaller),
// and returns a *ParseError with 1-based line and byte column for malformed
// input or a *LimitError for exceeded budgets.
//
// Data fields between the first M  END line and the $$$$ delimiter are ignored.
// The $$$$ terminator at EOF may be omitted on a single-record file. Input is
// still consumed to EOF under MaxBytes and ctx; if non-whitespace content follows
// a $$$$ delimiter, only the first record is returned and Structure.Diagnostics
// contains an entry with Kind "sdf_first_record" and the delimiter location.
func ParseSDF(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
	return parseCTAB(ctx, r, limits, "SDF", true)
}

type ctabParser struct {
	ctx      context.Context
	lr       *xyzLineReader
	maxLine  int64
	maxBytes int64
	lim      Limits
	format   string
}

func parseCTAB(ctx context.Context, r io.Reader, limits Limits, format string, sdf bool) (*Structure, error) {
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
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	p := &ctabParser{
		ctx:      ctx,
		lr:       &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: format},
		maxLine:  maxLine,
		maxBytes: lim.MaxBytes,
		lim:      lim,
		format:   format,
	}
	s, err := p.parseMolfile()
	if err != nil {
		return nil, err
	}
	if sdf {
		if err := p.finishSDF(s); err != nil {
			return nil, err
		}
	} else if err := p.drainRaw(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s, nil
}

func (p *ctabParser) nextLine() (string, int, error) {
	if err := p.ctx.Err(); err != nil {
		return "", 0, err
	}
	raw, ln, err := p.lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", ln, io.EOF
		}
		if errors.Is(err, errByteLimit) {
			return "", ln, limitErr("MaxBytes", p.maxBytes, p.maxBytes+1)
		}
		return "", ln, err
	}
	if err := p.ctx.Err(); err != nil {
		return "", ln, err
	}
	return raw, ln, nil
}

func (p *ctabParser) drainRaw() error {
	buf := make([]byte, 32*1024)
	for {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		_, err := p.lr.r.Read(buf)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if errors.Is(err, errByteLimit) {
				return limitErr("MaxBytes", p.maxBytes, p.maxBytes+1)
			}
			return err
		}
	}
}

func (p *ctabParser) finishSDF(s *Structure) error {
	delimLine := 0
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(raw) == "$$$$" {
			delimLine = ln
			break
		}
	}

	hasMore := false
	for {
		raw, _, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(raw) != "" {
			hasMore = true
		}
	}
	if hasMore {
		s.Diagnostics = append(s.Diagnostics, Diagnostic{
			Kind:    sdfFirstRecordDiagnostic,
			Message: "SDF input contains additional records after the first $$$$ delimiter; parsed first record only",
			Line:    delimLine,
			Column:  1,
		})
	}
	return nil
}

func (p *ctabParser) parseMolfile() (*Structure, error) {
	line1, ln1, err := p.nextLine()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, ln1, 1, "missing title line")
	}
	if err != nil {
		return nil, err
	}
	if ct, ok := ctReactionContainerPrefix(line1); ok {
		return nil, parseErr(p.format, ln1, 1, "reaction or container format %q is not a single molfile CTAB", ct)
	}
	line2, ln2, err := p.nextLine()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, ln2, 1, "missing program/dimension header line")
	}
	if err != nil {
		return nil, err
	}
	_, ln3, err := p.nextLine()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, ln3, 1, "missing comment header line")
	}
	if err != nil {
		return nil, err
	}
	counts, lnCounts, err := p.nextLine()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, lnCounts, 1, "missing counts line")
	}
	if err != nil {
		return nil, err
	}

	version := "V2000"
	fields := strings.Fields(counts)
	if len(fields) > 0 {
		last := fields[len(fields)-1]
		if strings.HasPrefix(last, "V") && len(last) == 5 {
			version = last
		}
	}
	if len(counts) >= 39 {
		vField := strings.TrimSpace(counts[33:39])
		if strings.HasPrefix(vField, "V") && vField != "" {
			version = vField
		}
	}
	if version != "V2000" && version != "V3000" {
		return nil, parseErr(p.format, lnCounts, 34, "unsupported CTAB version %q", version)
	}

	var s *Structure
	if version == "V3000" {
		s, err = p.parseV3000()
	} else {
		s, err = p.parseV2000(counts, lnCounts)
	}
	if err != nil {
		return nil, err
	}
	if ctHeader2D(line2) {
		s.Diagnostics = append(s.Diagnostics, Diagnostic{
			Kind:    ctabGeometry2DDiagnostic,
			Message: "input header declares 2D coordinates; positions are preserved as Cartesian Angstroms",
			Line:    ln2,
			Column:  ctHeader2DColumn(line2),
		})
	}
	return s, nil
}

func ctReactionContainerPrefix(line string) (string, bool) {
	t := strings.TrimSpace(line)
	for _, prefix := range []string{"$RXN", "$RDF", "$RGF"} {
		if strings.HasPrefix(t, prefix) {
			return prefix, true
		}
	}
	return "", false
}

func ctHeader2D(line string) bool {
	if len(line) >= 22 && strings.EqualFold(strings.TrimSpace(line[20:22]), "2D") {
		return true
	}
	for _, f := range strings.Fields(line) {
		if strings.EqualFold(f, "2D") {
			return true
		}
	}
	return false
}

func ctHeader2DColumn(line string) int {
	if len(line) >= 22 && strings.EqualFold(strings.TrimSpace(line[20:22]), "2D") {
		return 21
	}
	for i := 0; i < len(line); {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		if strings.EqualFold(fieldTokenAt(line, i), "2D") {
			return i + 1
		}
		for i < len(line) && line[i] != ' ' && line[i] != '\t' {
			i++
		}
	}
	return 1
}

func fieldTokenAt(line string, start int) string {
	end := start
	for end < len(line) && line[end] != ' ' && line[end] != '\t' {
		end++
	}
	return line[start:end]
}

func ctFixedField(line string, start, end int, format string, ln int, name string) (string, int, error) {
	if len(line) < end {
		return "", len(line) + 1, parseErr(format, ln, len(line)+1, "%s requires fixed columns %d..%d (line has %d bytes)", name, start+1, end, len(line))
	}
	raw := line[start:end]
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", start + 1, parseErr(format, ln, start+1, "missing %s in fixed columns %d..%d", name, start+1, end)
	}
	leading := len(raw) - len(strings.TrimLeft(raw, " \t"))
	return trimmed, start + leading + 1, nil
}

func ctParseCount(text string) (int, error) {
	v, err := parseDecimalUint(text, 31)
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

func ctCheckCountLimit(n int, max int, resource string) error {
	if n > max {
		return limitErr(resource, int64(max), int64(n))
	}
	if int64(n) > int64(math.MaxUint32) {
		return limitErr(resource+" uint32 range", int64(math.MaxUint32), int64(n))
	}
	return nil
}

func ctElementFromSymbol(symbol string) Element {
	if e, ok := parseXYZElement(symbol); ok {
		return e
	}
	return ElementUnknown
}

func (p *ctabParser) parseV2000(counts string, lnCounts int) (*Structure, error) {
	naText, _, err := ctFixedField(counts, 0, 3, p.format, lnCounts, "atom count")
	if err != nil {
		return nil, err
	}
	nbText, _, err := ctFixedField(counts, 3, 6, p.format, lnCounts, "bond count")
	if err != nil {
		return nil, err
	}
	na, err := ctParseCount(naText)
	if err != nil {
		return nil, parseErr(p.format, lnCounts, 1, "invalid atom count %q", naText)
	}
	nb, err := ctParseCount(nbText)
	if err != nil {
		return nil, parseErr(p.format, lnCounts, 4, "invalid bond count %q", nbText)
	}
	if err := ctCheckCountLimit(na, p.lim.MaxAtoms, "MaxAtoms"); err != nil {
		return nil, err
	}
	if err := ctCheckCountLimit(nb, p.lim.MaxBonds, "MaxBonds"); err != nil {
		return nil, err
	}

	atoms := make([]Atom, 0, na)
	for i := 0; i < na; i++ {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, ln, 1, "expected %d V2000 atom lines, found %d before EOF", na, i)
		}
		if err != nil {
			return nil, err
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			text, col, err := ctFixedField(raw, 10*k, 10*(k+1), p.format, ln, "atom coordinate")
			if err != nil {
				return nil, err
			}
			v, err := parseFiniteFloat(text)
			if err != nil {
				return nil, parseErr(p.format, ln, col, "invalid atom coordinate %q (must be finite decimal)", text)
			}
			pos[k] = v
		}
		symbol, _, err := ctFixedField(raw, 31, 34, p.format, ln, "atom symbol")
		if err != nil {
			return nil, err
		}
		atoms = append(atoms, Atom{
			ID:         BaseCellAtomID(i),
			SourceSite: SourceSiteID(i),
			Element:    ctElementFromSymbol(symbol),
			Label:      symbol,
			Position:   pos,
		})
	}

	bonds := make([]PeriodicBond, 0, nb)
	for i := 0; i < nb; i++ {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, ln, 1, "expected %d V2000 bond lines, found %d before EOF", nb, i)
		}
		if err != nil {
			return nil, err
		}
		var ep [2]int
		for side := 0; side < 2; side++ {
			text, col, err := ctFixedField(raw, 3*side, 3*(side+1), p.format, ln, "bond atom number")
			if err != nil {
				return nil, err
			}
			n, err := ctParseCount(text)
			if err != nil || n < 1 || n > na {
				return nil, parseErr(p.format, ln, col, "bond atom number %q out of range 1..%d", text, na)
			}
			ep[side] = n - 1
		}
		typeText, typeCol, err := ctFixedField(raw, 6, 9, p.format, ln, "bond type")
		if err != nil {
			return nil, err
		}
		bt, err := ctParseCount(typeText)
		if err != nil {
			return nil, parseErr(p.format, ln, typeCol, "invalid bond type %q", typeText)
		}
		if ep[0] == ep[1] {
			return nil, parseErr(p.format, ln, 4, "zero-shift self-bond between atom %d and itself is invalid", ep[0]+1)
		}
		kind, order, known, err := ctBondTypeSpec(bt, p.format, ln, typeCol)
		if err != nil {
			return nil, err
		}
		bonds = append(bonds, PeriodicBond{
			ID:         BondID(i),
			From:       BaseCellAtomID(ep[0]),
			To:         BaseCellAtomID(ep[1]),
			Kind:       kind,
			Source:     BondSourceFile,
			Order:      order,
			OrderKnown: known,
		})
	}

	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, ln, 1, "missing M  END line after V2000 bond block")
		}
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		f := strings.Fields(trimmed)
		if len(f) == 2 && strings.EqualFold(f[0], "M") && strings.EqualFold(f[1], "END") {
			break
		}
		if strings.HasPrefix(trimmed, "M") {
			continue
		}
		return nil, parseErr(p.format, ln, fieldColumn(raw, 0), "expected M property line or M  END terminator, got %q", trimmed)
	}
	return &Structure{Atoms: atoms, Bonds: bonds}, nil
}

func ctBondTypeSpec(bondType int, format string, line, col int) (BondKind, float32, bool, error) {
	switch bondType {
	case 1:
		return BondKindCovalent, 1, true, nil
	case 2:
		return BondKindCovalent, 2, true, nil
	case 3:
		return BondKindCovalent, 3, true, nil
	case 4:
		return BondKindCovalent, 1.5, true, nil
	case 5, 6, 7, 8:
		return BondKindQuery, 0, false, nil
	case 9:
		return BondKindCoordination, 0, false, nil
	case 10:
		return BondKindHydrogen, 0, false, nil
	default:
		return BondKindUnspecified, 0, false, parseErr(format, line, col, "unsupported CTAB bond type %d (supported 1..10)", bondType)
	}
}

type ctV30Token struct {
	text string
	line int
	col  int
}

func (p *ctabParser) nextV30Logical() ([]ctV30Token, error) {
	for {
		raw, ln, err := p.nextLine()
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		start, ok := ctV30BodyStart(raw)
		if !ok {
			return nil, parseErr(p.format, ln, fieldColumn(raw, 0), "expected V3000 'M  V30' line, got %q", strings.TrimSpace(raw))
		}
		var tokens []ctV30Token
		totalBytes := 0
		for {
			end, cont, err := ctV30ContinuationEnd(raw, start, ln, p.format)
			if err != nil {
				return nil, err
			}
			totalBytes += end - start
			if int64(totalBytes) > p.maxLine {
				return nil, limitErr("V3000 logical line bytes", p.maxLine, int64(totalBytes))
			}
			part, err := ctTokenizeV30Segment(raw, start, end, ln, p.format)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, part...)
			if len(tokens) > ctabMaxLogicalTokens {
				return nil, limitErr("V3000 tokens per logical line", ctabMaxLogicalTokens, int64(len(tokens)))
			}
			if !cont {
				return tokens, nil
			}
			raw, ln, err = p.nextLine()
			if errors.Is(err, io.EOF) {
				return nil, parseErr(p.format, ln, 1, "unterminated V3000 continuation at EOF")
			}
			if err != nil {
				return nil, err
			}
			start, ok = ctV30BodyStart(raw)
			if !ok {
				return nil, parseErr(p.format, ln, fieldColumn(raw, 0), "V3000 continuation line must start with 'M  V30'")
			}
		}
	}
}

func ctV30BodyStart(line string) (int, bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != 'M' {
		return 0, false
	}
	i++
	mSp := i
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i == mSp || i+3 > len(line) || line[i:i+3] != "V30" {
		return 0, false
	}
	end := i + 3
	if end < len(line) && line[end] != ' ' && line[end] != '\t' {
		return 0, false
	}
	return end, true
}

func ctV30ContinuationEnd(line string, start, ln int, format string) (int, bool, error) {
	end := len(line)
	for end > start && (line[end-1] == ' ' || line[end-1] == '\t') {
		end--
	}
	var quote byte
	escaped := false
	for i := start; i < end; i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			switch c {
			case '\\':
				escaped = true
			default:
				if c == quote {
					quote = 0
				}
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
		}
	}
	if quote != 0 {
		return 0, false, parseErr(format, ln, end, "unterminated quoted string in V3000 line")
	}
	if end > start && line[end-1] == '-' && !escaped {
		return end - 1, true, nil
	}
	return end, false, nil
}

func ctTokenizeV30Segment(line string, start, end, ln int, format string) ([]ctV30Token, error) {
	var out []ctV30Token
	pos := start
	for pos < end {
		for pos < end && (line[pos] == ' ' || line[pos] == '\t') {
			pos++
		}
		if pos >= end {
			break
		}
		col := pos + 1
		var b strings.Builder
		for pos < end && line[pos] != ' ' && line[pos] != '\t' {
			c := line[pos]
			switch c {
			case '\'', '"':
				quote := c
				pos++
				closed := false
			quotedLoop:
				for pos < end {
					ch := line[pos]
					switch ch {
					case '\\':
						if pos+1 >= end {
							return nil, parseErr(format, ln, pos+1, "trailing escape in V3000 quoted value")
						}
						b.WriteByte(line[pos+1])
						pos += 2
						continue
					default:
						pos++
						if ch == quote {
							closed = true
							break quotedLoop
						}
						b.WriteByte(ch)
					}
				}
				if !closed {
					return nil, parseErr(format, ln, col, "unterminated quoted value in V3000 line")
				}
			default:
				b.WriteByte(c)
				pos++
			}
		}
		out = append(out, ctV30Token{text: b.String(), line: ln, col: col})
	}
	return out, nil
}

func (p *ctabParser) nextNonEmptyV30() ([]ctV30Token, error) {
	for {
		toks, err := p.nextV30Logical()
		if err != nil {
			return nil, err
		}
		if len(toks) > 0 {
			return toks, nil
		}
	}
}

func ctV30Keyword(tokens []ctV30Token, idx int, want string) bool {
	return idx < len(tokens) && strings.EqualFold(tokens[idx].text, want)
}

func (p *ctabParser) parseV3000() (*Structure, error) {
	toks, err := p.nextNonEmptyV30()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, p.lr.line+1, 1, "missing V3000 BEGIN CTAB block")
	}
	if err != nil {
		return nil, err
	}
	if len(toks) != 2 || !ctV30Keyword(toks, 0, "BEGIN") || !ctV30Keyword(toks, 1, "CTAB") {
		return nil, parseErr(p.format, toks[0].line, toks[0].col, "expected M  V30 BEGIN CTAB")
	}

	toks, err = p.nextNonEmptyV30()
	if errors.Is(err, io.EOF) {
		return nil, parseErr(p.format, p.lr.line+1, 1, "missing V3000 COUNTS record")
	}
	if err != nil {
		return nil, err
	}
	if len(toks) < 3 || !ctV30Keyword(toks, 0, "COUNTS") {
		return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 COUNTS record with atom and bond counts is required first inside CTAB")
	}
	na, err := ctParseCount(toks[1].text)
	if err != nil {
		return nil, parseErr(p.format, toks[1].line, toks[1].col, "invalid V3000 atom count %q", toks[1].text)
	}
	nb, err := ctParseCount(toks[2].text)
	if err != nil {
		return nil, parseErr(p.format, toks[2].line, toks[2].col, "invalid V3000 bond count %q", toks[2].text)
	}
	if err := ctCheckCountLimit(na, p.lim.MaxAtoms, "MaxAtoms"); err != nil {
		return nil, err
	}
	if err := ctCheckCountLimit(nb, p.lim.MaxBonds, "MaxBonds"); err != nil {
		return nil, err
	}

	atoms := make([]Atom, 0, min(na, 4096))
	atomByIndex := make(map[int64]BaseCellAtomID)
	bonds := make([]PeriodicBond, 0, min(nb, 4096))
	seenAtomBlock := false
	seenBondBlock := false

	for {
		toks, err = p.nextNonEmptyV30()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, p.lr.line+1, 1, "missing M  V30 END CTAB")
		}
		if err != nil {
			return nil, err
		}
		switch {
		case ctV30Keyword(toks, 0, "END") && ctV30Keyword(toks, 1, "CTAB"):
			if len(toks) != 2 {
				return nil, parseErr(p.format, toks[2].line, toks[2].col, "unexpected tokens after END CTAB")
			}
			goto ctabDone
		case ctV30Keyword(toks, 0, "BEGIN") && ctV30Keyword(toks, 1, "ATOM"):
			if seenAtomBlock {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "duplicate V3000 ATOM block")
			}
			if seenBondBlock {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 ATOM block must precede BOND block")
			}
			seenAtomBlock = true
			atoms, atomByIndex, err = p.parseV3000AtomBlock(na, atoms, atomByIndex)
			if err != nil {
				return nil, err
			}
		case ctV30Keyword(toks, 0, "BEGIN") && ctV30Keyword(toks, 1, "BOND"):
			if seenBondBlock {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "duplicate V3000 BOND block")
			}
			if na > 0 && !seenAtomBlock {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 BOND block encountered before ATOM block")
			}
			seenBondBlock = true
			bonds, err = p.parseV3000BondBlock(nb, atomByIndex, bonds)
			if err != nil {
				return nil, err
			}
		case ctV30Keyword(toks, 0, "BEGIN"):
			if len(toks) < 2 {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "BEGIN record requires a block name")
			}
			if err := p.skipV3000Block(toks[1]); err != nil {
				return nil, err
			}
		case ctV30Keyword(toks, 0, "END"):
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "unexpected V3000 END record %q outside its block", strings.Join(ctV30TokenTexts(toks), " "))
		default:
			continue
		}
	}

ctabDone:
	if len(atoms) != na {
		return nil, parseErr(p.format, p.lr.line, 1, "V3000 COUNTS declares %d atoms, found %d", na, len(atoms))
	}
	if len(bonds) != nb {
		return nil, parseErr(p.format, p.lr.line, 1, "V3000 COUNTS declares %d bonds, found %d", nb, len(bonds))
	}
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, ln, 1, "missing M  END line after V3000 END CTAB")
		}
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		f := strings.Fields(trimmed)
		if len(f) == 2 && strings.EqualFold(f[0], "M") && strings.EqualFold(f[1], "END") {
			break
		}
		if strings.EqualFold(trimmed, "M") || strings.HasPrefix(trimmed, "M ") || strings.HasPrefix(trimmed, "M\t") {
			continue
		}
		return nil, parseErr(p.format, ln, fieldColumn(raw, 0), "expected M  END after V3000 CTAB, got %q", trimmed)
	}
	return &Structure{Atoms: atoms, Bonds: bonds}, nil
}

func ctV30TokenTexts(toks []ctV30Token) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.text
	}
	return out
}

func (p *ctabParser) skipV3000Block(name ctV30Token) error {
	stack := []string{name.text}
	for len(stack) > 0 {
		toks, err := p.nextNonEmptyV30()
		if errors.Is(err, io.EOF) {
			return parseErr(p.format, p.lr.line+1, 1, "unterminated V3000 block %q before EOF", stack[0])
		}
		if err != nil {
			return err
		}
		if ctV30Keyword(toks, 0, "BEGIN") {
			if len(toks) < 2 {
				return parseErr(p.format, toks[0].line, toks[0].col, "BEGIN record requires a block name")
			}
			if len(stack) >= ctabMaxBlockNesting {
				return limitErr("V3000 block nesting", ctabMaxBlockNesting, int64(len(stack)+1))
			}
			stack = append(stack, toks[1].text)
		} else if ctV30Keyword(toks, 0, "END") {
			if len(toks) < 2 || !strings.EqualFold(toks[1].text, stack[len(stack)-1]) {
				return parseErr(p.format, toks[0].line, toks[0].col, "mismatched V3000 END for block %q", stack[len(stack)-1])
			}
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}

func (p *ctabParser) parseV3000AtomBlock(na int, atoms []Atom, atomByIndex map[int64]BaseCellAtomID) ([]Atom, map[int64]BaseCellAtomID, error) {
	if atomByIndex == nil {
		atomByIndex = make(map[int64]BaseCellAtomID)
	}
	for {
		toks, err := p.nextNonEmptyV30()
		if errors.Is(err, io.EOF) {
			return nil, nil, parseErr(p.format, p.lr.line+1, 1, "unterminated V3000 ATOM block")
		}
		if err != nil {
			return nil, nil, err
		}
		if ctV30Keyword(toks, 0, "END") && ctV30Keyword(toks, 1, "ATOM") {
			if len(toks) != 2 {
				return nil, nil, parseErr(p.format, toks[2].line, toks[2].col, "unexpected tokens after END ATOM")
			}
			if len(atoms) != na {
				return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 ATOM block has %d atoms, COUNTS declares %d", len(atoms), na)
			}
			return atoms, atomByIndex, nil
		}
		if ctV30Keyword(toks, 0, "BEGIN") || ctV30Keyword(toks, 0, "END") {
			return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "unexpected V3000 block marker inside ATOM block")
		}
		if len(atoms) >= na {
			return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 ATOM block has more than declared %d atoms", na)
		}
		if len(toks) < 6 {
			return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 atom record requires index symbol x y z aamap, got %d fields", len(toks))
		}
		idxU, err := parseDecimalUint(toks[0].text, 63)
		if err != nil || idxU == 0 {
			return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 atom index must be a positive integer, got %q", toks[0].text)
		}
		extIdx := int64(idxU)
		if _, dup := atomByIndex[extIdx]; dup {
			return nil, nil, parseErr(p.format, toks[0].line, toks[0].col, "duplicate V3000 atom index %d", extIdx)
		}
		symbol := toks[1].text
		if symbol == "" {
			return nil, nil, parseErr(p.format, toks[1].line, toks[1].col, "empty V3000 atom symbol")
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			v, err := parseFiniteFloat(toks[2+k].text)
			if err != nil {
				return nil, nil, parseErr(p.format, toks[2+k].line, toks[2+k].col, "invalid V3000 atom coordinate %q", toks[2+k].text)
			}
			pos[k] = v
		}
		if _, err := parseDecimalUint(toks[5].text, 31); err != nil {
			return nil, nil, parseErr(p.format, toks[5].line, toks[5].col, "invalid V3000 atom-atom mapping number %q", toks[5].text)
		}
		row := len(atoms)
		atomByIndex[extIdx] = BaseCellAtomID(row)
		atoms = append(atoms, Atom{
			ID:         BaseCellAtomID(row),
			SourceSite: SourceSiteID(row),
			Element:    ctElementFromSymbol(symbol),
			Label:      symbol,
			Position:   pos,
		})
	}
}

func (p *ctabParser) parseV3000BondBlock(nb int, atomByIndex map[int64]BaseCellAtomID, bonds []PeriodicBond) ([]PeriodicBond, error) {
	seenBondID := make(map[int64]struct{})
	for {
		toks, err := p.nextNonEmptyV30()
		if errors.Is(err, io.EOF) {
			return nil, parseErr(p.format, p.lr.line+1, 1, "unterminated V3000 BOND block")
		}
		if err != nil {
			return nil, err
		}
		if ctV30Keyword(toks, 0, "END") && ctV30Keyword(toks, 1, "BOND") {
			if len(toks) != 2 {
				return nil, parseErr(p.format, toks[2].line, toks[2].col, "unexpected tokens after END BOND")
			}
			if len(bonds) != nb {
				return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 BOND block has %d bonds, COUNTS declares %d", len(bonds), nb)
			}
			return bonds, nil
		}
		if ctV30Keyword(toks, 0, "BEGIN") || ctV30Keyword(toks, 0, "END") {
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "unexpected V3000 block marker inside BOND block")
		}
		if len(bonds) >= nb {
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 BOND block has more than declared %d bonds", nb)
		}
		if len(toks) < 4 {
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 bond record requires index type beginatom endatom, got %d fields", len(toks))
		}
		bid, err := parseDecimalUint(toks[0].text, 63)
		if err != nil || bid == 0 {
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "V3000 bond index must be a positive integer, got %q", toks[0].text)
		}
		if _, dup := seenBondID[int64(bid)]; dup {
			return nil, parseErr(p.format, toks[0].line, toks[0].col, "duplicate V3000 bond index %d", bid)
		}
		seenBondID[int64(bid)] = struct{}{}
		bt, err := ctParseCount(toks[1].text)
		if err != nil {
			return nil, parseErr(p.format, toks[1].line, toks[1].col, "invalid V3000 bond type %q", toks[1].text)
		}
		endIDs := [2]BaseCellAtomID{}
		for side := 0; side < 2; side++ {
			t := toks[2+side]
			ext, err := parseDecimalUint(t.text, 63)
			if err != nil || ext == 0 {
				return nil, parseErr(p.format, t.line, t.col, "invalid V3000 bond endpoint index %q", t.text)
			}
			id, ok := atomByIndex[int64(ext)]
			if !ok {
				return nil, parseErr(p.format, t.line, t.col, "V3000 bond endpoint index %d does not match any atom index", ext)
			}
			endIDs[side] = id
		}
		if endIDs[0] == endIDs[1] {
			return nil, parseErr(p.format, toks[3].line, toks[3].col, "zero-shift self-bond is invalid")
		}
		kind, order, known, err := ctBondTypeSpec(bt, p.format, toks[1].line, toks[1].col)
		if err != nil {
			return nil, err
		}
		bonds = append(bonds, PeriodicBond{
			ID:         BondID(len(bonds)),
			From:       endIDs[0],
			To:         endIDs[1],
			Kind:       kind,
			Source:     BondSourceFile,
			Order:      order,
			OrderKnown: known,
		})
	}
}
