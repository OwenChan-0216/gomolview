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
	cp2kFormat           = "CP2K"
	cp2kBohrInAngstrom   = 0.529177210903
	cp2kMaxSectionDepth  = 64
	cp2kMaxVarPasses     = 32
	cp2kMaxExprFactors   = 128
	cp2kMaxVarNameLength = 256
	cp2kDefaultUnitName  = "angstrom"
	cp2kDefaultAngleUnit = "deg"
)

// ParseCP2K parses a bounded CP2K input subset from r and returns the inline
// geometry of a single FORCE_EVAL/SUBSYS system. It honors ctx cancellation and
// applies limits before allocating atom storage; zero fields in limits select
// DefaultLimits, while negative fields return an error. MaxBytes bounds total
// bytes read and the total byte size of expanded non-directive lines; individual
// physical and expanded lines are bounded by 1 MiB (or MaxBytes when smaller).
//
// Supported subset:
//   - Exactly one top-level &FORCE_EVAL containing exactly one direct-child
//     &SUBSYS anywhere in the file. &FORCE_EVAL/SUBSYS must contain one &CELL
//     section and one &COORD section with at least one atom record. At most one
//     &TOPOLOGY section is accepted. Other sections such as &GLOBAL, &MOTION,
//     &DFT, &POISSON, &PRINT, and non-geometric keywords in SUBSYS and &KIND
//     (for example BASIS_SET, POTENTIAL, and MASS) are ignored.
//   - &CELL specifies either ABC (lengths) with optional ALPHA_BETA_GAMMA
//     (alias ANGLES, default 90 90 90 degrees), or all three Cartesian vectors
//     A, B, C together. Per CP2K precedence, ABC takes precedence over A/B/C
//     when both are given. Vector lengths default to angstrom and angles to deg.
//     Length units bohr, angstrom, length (CP2K internal unit, i.e. bohr), m,
//     pm, and nm, and angle units deg, rad, and angle (radian) may be given as
//     inline [unit] tokens, which apply to subsequent values on the same line.
//     A/B/C vectors are kept in their supplied orientation. PERIODIC accepts
//     XYZ (default), NONE, X, Y, Z, XY, XZ, and YZ, case-insensitively.
//   - &COORD supports keyword UNIT (length unit name with or without brackets,
//     default angstrom) and SCALED (CP2K logical value or lone keyword meaning
//     true, default false). Atom rows have the form KIND X Y Z [MOLNAME ...];
//     fields after Z are ignored. When SCALED is true, coordinates are
//     fractional multiples of the lattice vectors. Atom.Label is the COORD
//     kind name. Element comes from the kind's &KIND ELEMENT (alias
//     ELEMENT_SYMBOL) value, falling back to inferring the element from the
//     kind name when ELEMENT is omitted or no &KIND section exists for a kind.
//     KIND section names are matched case-sensitively.
//   - Real values may use CP2K restricted numeric expressions: products and
//     fractions (* and /, evaluated left to right) of finite decimal numbers
//     (optional sign, e/E or d/D exponents, no hex or underscores) and unary
//     functions written with uppercase names COS, SIN, TAN (arguments in
//     degrees), EXP, LOG, LOG10, and SQRT, such as 2/3, 0.3*COS(60), or
//     -SQRT(3)/2. Function arguments are single signed numbers and expressions
//     are single whitespace-free tokens. Non-finite results and division by
//     zero are rejected.
//   - Preprocessor @SET VAR value (case-insensitive) with variable names
//     matching [A-Za-z_][A-Za-z0-9_]*, ${VAR}, $VAR, and ${VAR-default} expansion
//     (up to 32 passes), # and ! comments outside quotes, and trailing backslash
//     line continuation. Columns of expanded lines refer to byte positions in
//     the expanded logical line.
//   - Returned atoms have sequential 0-based ID and SourceSite, OccupancyKnown
//     false, and SymmetryOperation 0. Fractional coordinates are populated
//     (HasFractional=true) whenever Cell is present. Bonds is empty; call
//     InferBonds to derive distance-based bonds.
//
// Configurations rejected with a *ParseError (Format "CP2K") because they alter
// or supply geometry beyond this subset:
//   - External cell files via CELL_FILE_NAME or CELL_FILE_FORMAT other than CP2K,
//     and external coordinate files via TOPOLOGY COORD_FILE_NAME (or COORD_FILE)
//     or TOPOLOGY COORD_FILE_FORMAT (or COORDINATE) other than OFF. Use &COORD
//     instead. TOPOLOGY USE_ELEMENT_AS_KIND is also rejected.
//   - Multiple FORCE_EVAL sections (including nested FORCE_EVAL under MIXED) or
//     multiple SUBSYS sections; SUBSYS not directly under FORCE_EVAL; QMMM
//     subsection or METHOD QMMM/MIXED inside FORCE_EVAL.
//   - Preprocessor directives @IF, @ENDIF, @INCLUDE, and any directive other
//     than @SET, plus undefined variables and unterminated expansion.
//   - MULTIPLE_UNIT_CELL values other than 1 1 1 in CELL or TOPOLOGY, any
//     CANONICALIZE keyword in CELL, and CELL SYMMETRY values other than NONE.
//   - Duplicate non-repeatable keywords in CELL and COORD (ABC, A, B, C,
//     ALPHA_BETA_GAMMA/ANGLES, PERIODIC, SYMMETRY, MULTIPLE_UNIT_CELL, UNIT,
//     SCALED), unknown CELL keywords, duplicate ELEMENT in a KIND section, and
//     duplicate &KIND sections with the same kind name.
func ParseCP2K(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	root, err := readCP2KSections(ctx, r, lim)
	if err != nil {
		return nil, err
	}
	fe, sub, err := selectCP2KSubsystem(root)
	if err != nil {
		return nil, err
	}
	if err := validateCP2KForceEval(fe); err != nil {
		return nil, err
	}

	cellSecs := cp2kChildSections(sub, "CELL")
	if len(cellSecs) == 0 {
		return nil, parseErr(cp2kFormat, sub.line, 1, "missing required &CELL section")
	}
	if len(cellSecs) > 1 {
		return nil, parseErr(cp2kFormat, cellSecs[1].line, 1, "multiple &CELL sections are not supported")
	}
	coordSecs := cp2kChildSections(sub, "COORD")
	if len(coordSecs) == 0 {
		return nil, parseErr(cp2kFormat, sub.line, 1, "missing required inline &COORD section")
	}
	if len(coordSecs) > 1 {
		return nil, parseErr(cp2kFormat, coordSecs[1].line, 1, "multiple &COORD sections are not supported")
	}
	topoSecs := cp2kChildSections(sub, "TOPOLOGY")
	if len(topoSecs) > 1 {
		return nil, parseErr(cp2kFormat, topoSecs[1].line, 1, "multiple &TOPOLOGY sections are not supported")
	}
	if len(topoSecs) == 1 {
		if err := validateCP2KTopology(topoSecs[0]); err != nil {
			return nil, err
		}
	}

	lat, err := parseCP2KCell(cellSecs[0])
	if err != nil {
		return nil, err
	}
	kinds, err := parseCP2KKinds(sub)
	if err != nil {
		return nil, err
	}
	atoms, err := parseCP2KCoords(coordSecs[0], lat, kinds, lim.MaxAtoms)
	if err != nil {
		return nil, err
	}

	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       nil,
		Cell:        &lat,
		Diagnostics: nil,
	}, nil
}

type cp2kToken struct {
	text string
	col  int
}

type cp2kLine struct {
	tokens []cp2kToken
	line   int
}

type cp2kSection struct {
	name     string
	line     int
	tokens   []cp2kToken
	lines    []cp2kLine
	children []*cp2kSection
	parent   *cp2kSection
}

func cp2kChildSections(sec *cp2kSection, name string) []*cp2kSection {
	var out []*cp2kSection
	for _, ch := range sec.children {
		if ch.name == name {
			out = append(out, ch)
		}
	}
	return out
}

func cp2kFindSections(root *cp2kSection, name string) []*cp2kSection {
	out := cp2kChildSections(root, name)
	for _, ch := range root.children {
		out = append(out, cp2kFindSections(ch, name)...)
	}
	return out
}

func readCP2KSections(ctx context.Context, r io.Reader, lim Limits) (*cp2kSection, error) {
	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: cp2kFormat}

	root := &cp2kSection{name: "ROOT"}
	stack := []*cp2kSection{root}
	vars := make(map[string]string)
	var logical strings.Builder
	var logicalLine int
	continuing := false
	var expandedTotal int64

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, xyzLineError(err, lim.MaxBytes, ln)
		}

		clean := cp2kStripComment(raw)
		right := strings.TrimRight(clean, " \t")
		if strings.HasSuffix(right, "\\") {
			chunk := right[:len(right)-1]
			if !continuing {
				continuing = true
				logicalLine = ln
				logical.Reset()
			}
			if int64(logical.Len())+int64(len(chunk))+1 > maxLine {
				return nil, parseErr(cp2kFormat, ln, 1, "continued line exceeds maximum length of %d bytes", maxLine)
			}
			logical.WriteString(chunk)
			logical.WriteByte(' ')
			continue
		}

		var line string
		if continuing {
			if int64(logical.Len())+int64(len(clean)) > maxLine {
				return nil, parseErr(cp2kFormat, ln, 1, "continued line exceeds maximum length of %d bytes", maxLine)
			}
			logical.WriteString(clean)
			line = logical.String()
			logical.Reset()
			continuing = false
		} else {
			line = clean
			logicalLine = ln
		}
		if strings.TrimSpace(line) == "" {
			continue
		}

		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "@") {
			if err := cp2kApplyDirective(trimmed, vars, logicalLine); err != nil {
				return nil, err
			}
			continue
		}

		expanded, err := cp2kExpandVars(ctx, line, vars, maxLine, logicalLine)
		if err != nil {
			return nil, err
		}
		expandedTotal += int64(len(expanded))
		if expandedTotal > lim.MaxBytes {
			return nil, limitErr("MaxBytes", lim.MaxBytes, expandedTotal)
		}
		tokens, err := cp2kTokenize(expanded, logicalLine)
		if err != nil {
			return nil, err
		}
		if len(tokens) == 0 {
			continue
		}

		t0 := tokens[0]
		if strings.HasPrefix(t0.text, "&") {
			if len(t0.text) == 1 {
				return nil, parseErr(cp2kFormat, logicalLine, t0.col, "bare '&' is not a valid section opener")
			}
			name := strings.ToUpper(t0.text[1:])
			if name == "END" {
				if len(stack) == 1 {
					return nil, parseErr(cp2kFormat, logicalLine, t0.col, "unexpected &END without an open section")
				}
				if len(tokens) > 2 {
					return nil, parseErr(cp2kFormat, logicalLine, tokens[2].col, "unexpected tokens after &END")
				}
				top := stack[len(stack)-1]
				if len(tokens) == 2 && strings.ToUpper(tokens[1].text) != top.name {
					return nil, parseErr(cp2kFormat, logicalLine, tokens[1].col, "&END name %q does not match open section &%s", tokens[1].text, top.name)
				}
				stack = stack[:len(stack)-1]
				continue
			}
			if len(stack) >= cp2kMaxSectionDepth {
				return nil, parseErr(cp2kFormat, logicalLine, t0.col, "section nesting depth exceeds maximum of %d", cp2kMaxSectionDepth)
			}
			parent := stack[len(stack)-1]
			sec := &cp2kSection{name: name, line: logicalLine, tokens: tokens[1:], parent: parent}
			parent.children = append(parent.children, sec)
			stack = append(stack, sec)
			continue
		}

		if len(stack) == 1 {
			return nil, parseErr(cp2kFormat, logicalLine, t0.col, "input line outside any section")
		}
		top := stack[len(stack)-1]
		top.lines = append(top.lines, cp2kLine{tokens: tokens, line: logicalLine})
	}

	if continuing {
		return nil, parseErr(cp2kFormat, logicalLine, 1, "unterminated backslash line continuation at EOF")
	}
	if len(stack) != 1 {
		top := stack[len(stack)-1]
		return nil, parseErr(cp2kFormat, top.line, 1, "unclosed section &%s (missing &END)", top.name)
	}
	return root, nil
}

func cp2kStripComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == '#' || c == '!' {
			return s[:i]
		}
	}
	return s
}

func cp2kTokenize(line string, lineNum int) ([]cp2kToken, error) {
	var tokens []cp2kToken
	for i := 0; i < len(line); {
		if line[i] == ' ' || line[i] == '\t' {
			i++
			continue
		}
		start := i
		if line[i] == '\'' || line[i] == '"' {
			q := line[i]
			i++
			valStart := i
			for i < len(line) && line[i] != q {
				i++
			}
			if i >= len(line) {
				return nil, parseErr(cp2kFormat, lineNum, start+1, "unterminated quoted string")
			}
			val := line[valStart:i]
			i++
			if i < len(line) && line[i] != ' ' && line[i] != '\t' {
				return nil, parseErr(cp2kFormat, lineNum, i+1, "unexpected character after closing quote")
			}
			tokens = append(tokens, cp2kToken{text: val, col: start + 1})
			continue
		}
		for i < len(line) && line[i] != ' ' && line[i] != '\t' {
			if line[i] == '\'' || line[i] == '"' {
				return nil, parseErr(cp2kFormat, lineNum, i+1, "unexpected quote inside bare token")
			}
			i++
		}
		tokens = append(tokens, cp2kToken{text: line[start:i], col: start + 1})
	}
	return tokens, nil
}

func cp2kValidVarName(name string) bool {
	if name == "" || len(name) > cp2kMaxVarNameLength {
		return false
	}
	if !cp2kIsVarStart(name[0]) {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !cp2kIsVarPart(name[i]) {
			return false
		}
	}
	return true
}

func cp2kIsVarStart(b byte) bool {
	return b == '_' || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func cp2kIsVarPart(b byte) bool {
	return cp2kIsVarStart(b) || (b >= '0' && b <= '9')
}

func cp2kApplyDirective(trimmed string, vars map[string]string, lineNum int) error {
	col := 1
	for col <= len(trimmed) && trimmed[col-1] != '@' {
		col++
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return parseErr(cp2kFormat, lineNum, col, "empty preprocessor directive")
	}
	directive := strings.ToUpper(fields[0])
	if directive != "@SET" {
		return parseErr(cp2kFormat, lineNum, col, "preprocessor directive %q is not supported (only @SET is allowed)", fields[0])
	}
	rest := strings.TrimSpace(trimmed[len(fields[0]):])
	if rest == "" {
		return parseErr(cp2kFormat, lineNum, col, "@SET requires a variable name and a value")
	}
	nameEnd := 0
	for nameEnd < len(rest) && rest[nameEnd] != ' ' && rest[nameEnd] != '\t' {
		nameEnd++
	}
	name := rest[:nameEnd]
	if !cp2kValidVarName(name) {
		return parseErr(cp2kFormat, lineNum, col+len(fields[0])+1, "invalid preprocessor variable name %q", name)
	}
	value := strings.TrimSpace(rest[nameEnd:])
	if value == "" {
		return parseErr(cp2kFormat, lineNum, col, "@SET variable %q requires a non-empty value", name)
	}
	vars[name] = value
	return nil
}

func cp2kExpandVars(ctx context.Context, line string, vars map[string]string, maxLine int64, lineNum int) (string, error) {
	s := line
	for pass := 0; pass < cp2kMaxVarPasses; pass++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if !strings.Contains(s, "$") {
			return s, nil
		}
		next, err := cp2kExpandOnce(s, vars, lineNum)
		if err != nil {
			return "", err
		}
		if int64(len(next)) > maxLine {
			return "", parseErr(cp2kFormat, lineNum, 1, "expanded line exceeds maximum length of %d bytes", maxLine)
		}
		s = next
	}
	if strings.Contains(s, "$") {
		return "", parseErr(cp2kFormat, lineNum, 1, "preprocessor variable expansion exceeds %d passes or is recursive", cp2kMaxVarPasses)
	}
	return s, nil
}

func cp2kExpandOnce(s string, vars map[string]string, lineNum int) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '$' {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+1 >= len(s) {
			return "", parseErr(cp2kFormat, lineNum, i+1, "dangling '$' at end of line")
		}
		if s[i+1] == '{' {
			relEnd := strings.IndexByte(s[i+2:], '}')
			if relEnd < 0 {
				return "", parseErr(cp2kFormat, lineNum, i+1, "unterminated '${...' variable reference")
			}
			end := i + 2 + relEnd
			inner := s[i+2 : end]
			name, defVal, hasDef := inner, "", false
			if dash := strings.IndexByte(inner, '-'); dash >= 0 {
				name, defVal, hasDef = inner[:dash], inner[dash+1:], true
			}
			if !cp2kValidVarName(name) {
				return "", parseErr(cp2kFormat, lineNum, i+1, "invalid variable name %q in ${...} reference", name)
			}
			if val, ok := vars[name]; ok {
				b.WriteString(val)
			} else if hasDef {
				b.WriteString(defVal)
			} else {
				return "", parseErr(cp2kFormat, lineNum, i+1, "undefined preprocessor variable %q", name)
			}
			i = end + 1
			continue
		}
		if cp2kIsVarStart(s[i+1]) {
			j := i + 1
			for j < len(s) && cp2kIsVarPart(s[j]) {
				j++
			}
			name := s[i+1 : j]
			val, ok := vars[name]
			if !ok {
				return "", parseErr(cp2kFormat, lineNum, i+1, "undefined preprocessor variable %q", name)
			}
			b.WriteString(val)
			i = j
			continue
		}
		return "", parseErr(cp2kFormat, lineNum, i+1, "invalid character %q after '$'", s[i+1])
	}
	return b.String(), nil
}

func selectCP2KSubsystem(root *cp2kSection) (*cp2kSection, *cp2kSection, error) {
	fes := cp2kFindSections(root, "FORCE_EVAL")
	if len(fes) == 0 {
		return nil, nil, parseErr(cp2kFormat, 0, 0, "missing &FORCE_EVAL section")
	}
	if len(fes) > 1 {
		return nil, nil, parseErr(cp2kFormat, fes[1].line, 1, "multiple &FORCE_EVAL sections are not supported")
	}
	fe := fes[0]
	if fe.parent != root {
		return nil, nil, parseErr(cp2kFormat, fe.line, 1, "&FORCE_EVAL must be a top-level section")
	}

	subs := cp2kFindSections(root, "SUBSYS")
	if len(subs) == 0 {
		return nil, nil, parseErr(cp2kFormat, fe.line, 1, "missing &SUBSYS section in &FORCE_EVAL")
	}
	if len(subs) > 1 {
		return nil, nil, parseErr(cp2kFormat, subs[1].line, 1, "multiple &SUBSYS sections are not supported")
	}
	sub := subs[0]
	if sub.parent != fe {
		return nil, nil, parseErr(cp2kFormat, sub.line, 1, "&SUBSYS must be a direct child of &FORCE_EVAL")
	}
	return fe, sub, nil
}

func validateCP2KForceEval(fe *cp2kSection) error {
	if len(fe.tokens) != 0 {
		return parseErr(cp2kFormat, fe.line, fe.tokens[0].col, "&FORCE_EVAL takes no section parameters")
	}
	for _, ch := range fe.children {
		if ch.name == "QMMM" {
			return parseErr(cp2kFormat, ch.line, 1, "&FORCE_EVAL/&QMMM is not supported")
		}
	}
	for _, ln := range fe.lines {
		if strings.EqualFold(ln.tokens[0].text, "METHOD") {
			if len(ln.tokens) != 2 {
				return parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "METHOD requires one value")
			}
			switch strings.ToUpper(ln.tokens[1].text) {
			case "QMMM", "MIXED":
				return parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "FORCE_EVAL METHOD %s is not supported", ln.tokens[1].text)
			}
		}
	}
	return nil
}

func validateCP2KTopology(topo *cp2kSection) error {
	for _, ln := range topo.lines {
		kw := strings.ToUpper(ln.tokens[0].text)
		switch kw {
		case "COORD_FILE_NAME", "COORD_FILE":
			return parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "external coordinate file %s is not supported; use inline &COORD", ln.tokens[0].text)
		case "COORD_FILE_FORMAT", "COORDINATE":
			if len(ln.tokens) != 2 {
				return parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "%s requires one value", ln.tokens[0].text)
			}
			if !strings.EqualFold(ln.tokens[1].text, "OFF") {
				return parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "COORD_FILE_FORMAT %q is not supported; expected OFF for inline &COORD", ln.tokens[1].text)
			}
		case "MULTIPLE_UNIT_CELL":
			if err := validateCP2KMultipleUnitCell(ln); err != nil {
				return err
			}
		case "USE_ELEMENT_AS_KIND":
			return parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "TOPOLOGY USE_ELEMENT_AS_KIND is not supported")
		}
	}
	return nil
}

func validateCP2KMultipleUnitCell(ln cp2kLine) error {
	if len(ln.tokens) != 4 {
		return parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "MULTIPLE_UNIT_CELL requires exactly three integer values")
	}
	for i := 1; i <= 3; i++ {
		v, err := parseDecimalUint(ln.tokens[i].text, 32)
		if err != nil || v != 1 {
			return parseErr(cp2kFormat, ln.line, ln.tokens[i].col, "MULTIPLE_UNIT_CELL other than 1 1 1 is not supported")
		}
	}
	return nil
}

type cp2kCellSpec struct {
	a, b, c          Vec3
	hasA, hasB, hasC bool
	abc              [3]float64
	hasABC           bool
	angles           [3]float64
	hasAngles        bool
	periodic         [3]bool
	abcLine          int
	anglesLine       int
	sectionLine      int
}

func parseCP2KCell(sec *cp2kSection) (Lattice, error) {
	spec := cp2kCellSpec{
		angles:      [3]float64{90, 90, 90},
		periodic:    [3]bool{true, true, true},
		sectionLine: sec.line,
	}
	seen := make(map[string]bool)
	for _, ln := range sec.lines {
		t0 := ln.tokens[0]
		kw := strings.ToUpper(t0.text)
		switch kw {
		case "A", "B", "C":
			if seen[kw] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL keyword %s", kw)
			}
			seen[kw] = true
			triple, err := parseCP2KTriple(ln, cp2kDefaultUnitName, false)
			if err != nil {
				return Lattice{}, err
			}
			switch kw {
			case "A":
				spec.a, spec.hasA = Vec3(triple), true
			case "B":
				spec.b, spec.hasB = Vec3(triple), true
			default:
				spec.c, spec.hasC = Vec3(triple), true
			}
		case "ABC":
			if seen["ABC"] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL keyword ABC")
			}
			seen["ABC"] = true
			triple, err := parseCP2KTriple(ln, cp2kDefaultUnitName, false)
			if err != nil {
				return Lattice{}, err
			}
			spec.abc, spec.hasABC, spec.abcLine = triple, true, ln.line
		case "ALPHA_BETA_GAMMA", "ANGLES":
			if seen["ALPHA_BETA_GAMMA"] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL angles keyword (ALPHA_BETA_GAMMA/ANGLES)")
			}
			seen["ALPHA_BETA_GAMMA"] = true
			triple, err := parseCP2KTriple(ln, cp2kDefaultAngleUnit, true)
			if err != nil {
				return Lattice{}, err
			}
			spec.angles, spec.hasAngles, spec.anglesLine = triple, true, ln.line
		case "PERIODIC":
			if seen["PERIODIC"] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL keyword PERIODIC")
			}
			seen["PERIODIC"] = true
			if len(ln.tokens) != 2 {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "PERIODIC requires exactly one value")
			}
			p, ok := parseCP2KPeriodic(ln.tokens[1].text)
			if !ok {
				return Lattice{}, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "invalid PERIODIC value %q", ln.tokens[1].text)
			}
			spec.periodic = p
		case "SYMMETRY":
			if seen["SYMMETRY"] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL keyword SYMMETRY")
			}
			seen["SYMMETRY"] = true
			if len(ln.tokens) != 2 {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "SYMMETRY requires exactly one value")
			}
			if !strings.EqualFold(ln.tokens[1].text, "NONE") {
				return Lattice{}, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "CELL SYMMETRY other than NONE is not supported (got %q)", ln.tokens[1].text)
			}
		case "MULTIPLE_UNIT_CELL":
			if seen["MULTIPLE_UNIT_CELL"] {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "duplicate CELL keyword MULTIPLE_UNIT_CELL")
			}
			seen["MULTIPLE_UNIT_CELL"] = true
			if err := validateCP2KMultipleUnitCell(ln); err != nil {
				return Lattice{}, err
			}
		case "CANONICALIZE":
			return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "CELL CANONICALIZE is not supported")
		case "CELL_FILE_NAME":
			return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "external cell file CELL_FILE_NAME is not supported")
		case "CELL_FILE_FORMAT":
			if len(ln.tokens) != 2 || !strings.EqualFold(ln.tokens[1].text, "CP2K") {
				return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "CELL_FILE_FORMAT other than CP2K is not supported")
			}
		default:
			return Lattice{}, parseErr(cp2kFormat, ln.line, t0.col, "unsupported CELL keyword %q", ln.tokens[0].text)
		}
	}

	if spec.hasABC {
		lat, err := NewLattice(spec.abc[0], spec.abc[1], spec.abc[2], spec.angles[0], spec.angles[1], spec.angles[2])
		if err != nil {
			return Lattice{}, parseErr(cp2kFormat, spec.abcLine, 1, "invalid CELL lengths/angles: %v", err)
		}
		lat.Periodic = spec.periodic
		return lat, nil
	}
	if spec.hasA || spec.hasB || spec.hasC {
		if !spec.hasA || !spec.hasB || !spec.hasC {
			missing := make([]string, 0, 3)
			if !spec.hasA {
				missing = append(missing, "A")
			}
			if !spec.hasB {
				missing = append(missing, "B")
			}
			if !spec.hasC {
				missing = append(missing, "C")
			}
			return Lattice{}, parseErr(cp2kFormat, spec.sectionLine, 1, "CELL requires A, B, and C together when ABC is absent (missing %s)", strings.Join(missing, ", "))
		}
		lat := Lattice{A: spec.a, B: spec.b, C: spec.c, Periodic: spec.periodic}
		if _, err := computeReciprocalMetrics(lat); err != nil {
			return Lattice{}, parseErr(cp2kFormat, spec.sectionLine, 1, "degenerate CELL vectors A/B/C: %v", err)
		}
		return lat, nil
	}
	return Lattice{}, parseErr(cp2kFormat, spec.sectionLine, 1, "CELL must specify ABC or A, B, and C (external/default cell fallback is not supported)")
}

func parseCP2KPeriodic(s string) ([3]bool, bool) {
	switch strings.ToUpper(s) {
	case "XYZ":
		return [3]bool{true, true, true}, true
	case "NONE":
		return [3]bool{false, false, false}, true
	case "X":
		return [3]bool{true, false, false}, true
	case "Y":
		return [3]bool{false, true, false}, true
	case "Z":
		return [3]bool{false, false, true}, true
	case "XY":
		return [3]bool{true, true, false}, true
	case "XZ":
		return [3]bool{true, false, true}, true
	case "YZ":
		return [3]bool{false, true, true}, true
	default:
		return [3]bool{}, false
	}
}

func parseCP2KTriple(ln cp2kLine, defaultUnit string, isAngle bool) ([3]float64, error) {
	unitMap := cp2kLengthFactor
	if isAngle {
		unitMap = cp2kAngleFactor
	}
	factor, _ := unitMap(defaultUnit)
	var out [3]float64
	count := 0
	for i := 1; i < len(ln.tokens); i++ {
		tok := ln.tokens[i]
		if strings.HasPrefix(tok.text, "[") {
			name, ok := cp2kBracketUnit(tok.text)
			if !ok {
				return [3]float64{}, parseErr(cp2kFormat, ln.line, tok.col, "malformed unit specification %q", tok.text)
			}
			f, ok := unitMap(name)
			if !ok {
				return [3]float64{}, parseErr(cp2kFormat, ln.line, tok.col, "unsupported unit %q for CELL keyword %s", name, ln.tokens[0].text)
			}
			factor = f
			continue
		}
		if count >= 3 {
			return [3]float64{}, parseErr(cp2kFormat, ln.line, tok.col, "too many numeric values for %s: expected 3", ln.tokens[0].text)
		}
		v, err := cp2kEvalReal(tok.text)
		if err != nil {
			return [3]float64{}, parseErr(cp2kFormat, ln.line, tok.col, "invalid value %q for %s: %v", tok.text, ln.tokens[0].text, err)
		}
		v *= factor
		if !isFinite(v) {
			return [3]float64{}, parseErr(cp2kFormat, ln.line, tok.col, "non-finite value after unit conversion for %s", ln.tokens[0].text)
		}
		out[count] = v
		count++
	}
	if count != 3 {
		return [3]float64{}, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "%s requires 3 numeric values, got %d", ln.tokens[0].text, count)
	}
	return out, nil
}

func cp2kBracketUnit(text string) (string, bool) {
	if len(text) < 3 || text[0] != '[' || text[len(text)-1] != ']' {
		return "", false
	}
	inner := strings.TrimSpace(text[1 : len(text)-1])
	if inner == "" || strings.ContainsAny(inner, "[]") {
		return "", false
	}
	return inner, true
}

func cp2kLengthFactor(unit string) (float64, bool) {
	switch strings.ToLower(unit) {
	case "angstrom":
		return 1.0, true
	case "bohr", "length":
		return cp2kBohrInAngstrom, true
	case "m":
		return 1e10, true
	case "pm":
		return 1e-2, true
	case "nm":
		return 10.0, true
	default:
		return 0, false
	}
}

func cp2kAngleFactor(unit string) (float64, bool) {
	switch strings.ToLower(unit) {
	case "deg":
		return 1.0, true
	case "rad", "angle":
		return 180.0 / math.Pi, true
	default:
		return 0, false
	}
}

func cp2kParseLogical(s string) (bool, bool) {
	switch strings.ToUpper(s) {
	case "1", "T", ".T.", "TRUE", ".TRUE.", "Y", "YES", "ON":
		return true, true
	case "0", "F", ".F.", "FALSE", ".FALSE.", "N", "NO", "OFF":
		return false, true
	default:
		return false, false
	}
}

type cp2kKindInfo struct {
	elem    Element
	hasElem bool
}

func parseCP2KKinds(sub *cp2kSection) (map[string]cp2kKindInfo, error) {
	kinds := make(map[string]cp2kKindInfo)
	for _, sec := range cp2kChildSections(sub, "KIND") {
		if len(sec.tokens) != 1 || sec.tokens[0].text == "" {
			return nil, parseErr(cp2kFormat, sec.line, 1, "&KIND requires a single non-empty kind name parameter")
		}
		name := sec.tokens[0].text
		if _, dup := kinds[name]; dup {
			return nil, parseErr(cp2kFormat, sec.line, sec.tokens[0].col, "duplicate &KIND section for kind %q", name)
		}
		var info cp2kKindInfo
		for _, ln := range sec.lines {
			kw := strings.ToUpper(ln.tokens[0].text)
			if kw != "ELEMENT" && kw != "ELEMENT_SYMBOL" {
				continue
			}
			if info.hasElem {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "duplicate ELEMENT keyword in &KIND %s", name)
			}
			if len(ln.tokens) != 2 {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "%s requires exactly one element symbol", ln.tokens[0].text)
			}
			elem, ok := ElementFromSymbol(ln.tokens[1].text)
			if !ok {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "unknown ELEMENT symbol %q in &KIND %s", ln.tokens[1].text, name)
			}
			info.elem, info.hasElem = elem, true
		}
		kinds[name] = info
	}
	return kinds, nil
}

func parseCP2KCoords(sec *cp2kSection, lat Lattice, kinds map[string]cp2kKindInfo, maxAtoms int) ([]Atom, error) {
	unitFactor := 1.0
	scaled := false
	seenUnit, seenScaled := false, false
	var rows []cp2kLine

	for _, ln := range sec.lines {
		kw := strings.ToUpper(ln.tokens[0].text)
		switch kw {
		case "UNIT":
			if seenUnit {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "duplicate COORD keyword UNIT")
			}
			seenUnit = true
			if len(ln.tokens) != 2 {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "COORD UNIT requires exactly one unit value")
			}
			unitName := ln.tokens[1].text
			if strings.HasPrefix(unitName, "[") {
				inner, ok := cp2kBracketUnit(unitName)
				if !ok {
					return nil, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "malformed unit %q in COORD UNIT", unitName)
				}
				unitName = inner
			}
			f, ok := cp2kLengthFactor(unitName)
			if !ok {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "unsupported length unit %q in COORD UNIT", ln.tokens[1].text)
			}
			unitFactor = f
		case "SCALED":
			if seenScaled {
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "duplicate COORD keyword SCALED")
			}
			seenScaled = true
			switch len(ln.tokens) {
			case 1:
				scaled = true
			case 2:
				b, ok := cp2kParseLogical(ln.tokens[1].text)
				if !ok {
					return nil, parseErr(cp2kFormat, ln.line, ln.tokens[1].col, "invalid SCALED logical value %q", ln.tokens[1].text)
				}
				scaled = b
			default:
				return nil, parseErr(cp2kFormat, ln.line, ln.tokens[0].col, "SCALED takes at most one logical value")
			}
		default:
			rows = append(rows, ln)
		}
	}

	if len(rows) == 0 {
		return nil, parseErr(cp2kFormat, sec.line, 1, "&COORD contains no atom records")
	}
	if int64(len(rows)) > int64(maxAtoms) {
		return nil, limitErr("MaxAtoms", int64(maxAtoms), int64(len(rows)))
	}
	if uint64(len(rows)) > math.MaxUint32 {
		return nil, limitErr("MaxAtoms", int64(math.MaxUint32), int64(len(rows)))
	}

	atoms := make([]Atom, 0, len(rows))
	for _, row := range rows {
		toks := row.tokens
		if len(toks) < 4 {
			return nil, parseErr(cp2kFormat, row.line, toks[0].col, "atom record %q requires kind and three coordinates, got %d fields", toks[0].text, len(toks))
		}
		kindName := toks[0].text
		elem, hasElem := ElementUnknown, false
		if info, ok := kinds[kindName]; ok && info.hasElem {
			elem, hasElem = info.elem, true
		} else if e, ok := ElementFromSymbol(kindName); ok {
			elem, hasElem = e, true
		}
		if !hasElem {
			return nil, parseErr(cp2kFormat, row.line, toks[0].col, "cannot determine element for kind %q: add ELEMENT in a matching &KIND section", kindName)
		}

		var vals [3]float64
		for k := 0; k < 3; k++ {
			tok := toks[k+1]
			v, err := cp2kEvalReal(tok.text)
			if err != nil {
				return nil, parseErr(cp2kFormat, row.line, tok.col, "invalid coordinate %q: %v", tok.text, err)
			}
			vals[k] = v
		}

		a := Atom{
			ID:                BaseCellAtomID(len(atoms)),
			SourceSite:        SourceSiteID(len(atoms)),
			SymmetryOperation: 0,
			Element:           elem,
			Label:             kindName,
		}
		if scaled {
			frac := Fractional{vals[0], vals[1], vals[2]}
			pos := lat.FractionalToCartesian(frac)
			for _, v := range pos {
				if !isFinite(v) {
					return nil, parseErr(cp2kFormat, row.line, toks[1].col, "non-finite Cartesian position from scaled coordinates")
				}
			}
			a.Position = pos
			a.Fractional = frac
			a.HasFractional = true
		} else {
			pos := Vec3{vals[0] * unitFactor, vals[1] * unitFactor, vals[2] * unitFactor}
			for _, v := range pos {
				if !isFinite(v) {
					return nil, parseErr(cp2kFormat, row.line, toks[1].col, "non-finite coordinate after unit conversion")
				}
			}
			frac, err := lat.CartesianToFractional(pos)
			if err != nil {
				return nil, parseErr(cp2kFormat, row.line, toks[1].col, "cannot convert position to fractional coordinates: %v", err)
			}
			for _, v := range frac {
				if !isFinite(v) {
					return nil, parseErr(cp2kFormat, row.line, toks[1].col, "non-finite fractional coordinates")
				}
			}
			a.Position = pos
			a.Fractional = frac
			a.HasFractional = true
		}
		atoms = append(atoms, a)
	}
	return atoms, nil
}

const cp2kDegToRad = math.Pi / 180.0

type cp2kExprParser struct {
	s   string
	pos int
}

func cp2kEvalReal(s string) (float64, error) {
	if s == "" {
		return 0, errors.New("empty numeric expression")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return 0, errors.New("numeric expression must not contain whitespace")
	}
	p := &cp2kExprParser{s: s}
	val, err := p.parseFactor()
	if err != nil {
		return 0, err
	}
	factors := 1
	for p.pos < len(p.s) {
		op := p.s[p.pos]
		if op != '*' && op != '/' {
			return 0, errors.New("only products and fractions (*) and (/) are supported")
		}
		p.pos++
		factors++
		if factors > cp2kMaxExprFactors {
			return 0, errors.New("too many factors in numeric expression")
		}
		rhs, err := p.parseFactor()
		if err != nil {
			return 0, err
		}
		if op == '*' {
			val *= rhs
		} else {
			if rhs == 0 {
				return 0, errors.New("division by zero in numeric expression")
			}
			val /= rhs
		}
		if !isFinite(val) {
			return 0, errors.New("non-finite intermediate result in numeric expression")
		}
	}
	if !isFinite(val) {
		return 0, errors.New("non-finite result")
	}
	return val, nil
}

func (p *cp2kExprParser) parseFactor() (float64, error) {
	start := p.pos
	sign := 1.0
	if p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		if p.s[p.pos] == '-' {
			sign = -1.0
		}
		p.pos++
	}
	nameStart := p.pos
	for p.pos < len(p.s) && ((p.s[p.pos] >= 'A' && p.s[p.pos] <= 'Z') || (p.s[p.pos] >= '0' && p.s[p.pos] <= '9')) {
		p.pos++
	}
	if p.pos > nameStart && p.pos < len(p.s) && p.s[p.pos] == '(' {
		fn := p.s[nameStart:p.pos]
		switch fn {
		case "COS", "SIN", "TAN", "EXP", "LOG", "LOG10", "SQRT":
		default:
			return 0, errors.New("unsupported function in numeric expression (allowed uppercase functions: COS, SIN, TAN, EXP, LOG, LOG10, SQRT)")
		}
		p.pos++
		arg, err := p.parseFunctionArg()
		if err != nil {
			return 0, err
		}
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, errors.New("expected ')' closing function argument")
		}
		p.pos++
		res, err := applyCP2KFunc(fn, arg)
		if err != nil {
			return 0, err
		}
		res *= sign
		if !isFinite(res) {
			return 0, errors.New("non-finite function result")
		}
		return res, nil
	}

	end := start
	for end < len(p.s) && p.s[end] != '*' && p.s[end] != '/' && p.s[end] != '(' && p.s[end] != ')' {
		end++
	}
	p.pos = end
	v, err := parseCP2KNumber(p.s[start:end])
	if err != nil {
		return 0, err
	}
	return v, nil
}

func (p *cp2kExprParser) parseFunctionArg() (float64, error) {
	start := p.pos
	for p.pos < len(p.s) && p.s[p.pos] != ')' {
		p.pos++
	}
	return parseCP2KNumber(p.s[start:p.pos])
}

func parseCP2KNumber(lit string) (float64, error) {
	if strings.ContainsAny(lit, "dD") {
		if strings.Count(lit, "d")+strings.Count(lit, "D") != 1 || strings.IndexAny(lit, "dD") == 0 {
			return 0, fmt.Errorf("invalid decimal number %q", lit)
		}
		norm := strings.ReplaceAll(strings.ReplaceAll(lit, "d", "e"), "D", "E")
		if v, err := parseFiniteFloat(norm); err == nil {
			return v, nil
		}
		return 0, fmt.Errorf("invalid finite decimal number %q", lit)
	}
	return parseFiniteFloat(lit)
}

func applyCP2KFunc(fn string, x float64) (float64, error) {
	var v float64
	switch fn {
	case "COS":
		v = math.Cos(x * cp2kDegToRad)
	case "SIN":
		v = math.Sin(x * cp2kDegToRad)
	case "TAN":
		v = math.Tan(x * cp2kDegToRad)
	case "EXP":
		v = math.Exp(x)
	case "LOG":
		if x <= 0 {
			return 0, errors.New("LOG argument must be positive")
		}
		v = math.Log(x)
	case "LOG10":
		if x <= 0 {
			return 0, errors.New("LOG10 argument must be positive")
		}
		v = math.Log10(x)
	case "SQRT":
		if x < 0 {
			return 0, errors.New("SQRT argument must be non-negative")
		}
		v = math.Sqrt(x)
	default:
		return 0, errors.New("unsupported function")
	}
	if !isFinite(v) {
		return 0, errors.New("function produced a non-finite result")
	}
	return v, nil
}
