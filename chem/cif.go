package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
)

// ParseCIF parses a bounded CIF 1.1 single-crystal structure from r using only
// explicit symmetry operations supplied in the file. It honors ctx cancellation
// and enforces limits before the corresponding allocation or expansion; zero
// fields in limits select DefaultLimits and negative fields return an error.
// Malformed syntax or values return a *ParseError with 1-based line and byte
// column, and exceeded budgets return a *LimitError.
//
// Supported CIF 1.1 subset:
//   - One or more data_ blocks. The unique block containing _atom_site_ tags or
//     loops is selected; multiple candidate blocks, or multiple blocks with no
//     atom_site block, are rejected with a *ParseError. Tags are unique within
//     each block (duplicate tags in different blocks are allowed). global_ and
//     save_ frames are rejected. Tags and loop_/data_ keywords are
//     case-insensitive.
//   - Unquoted values, single- or double-quoted strings (closing quote followed
//     by whitespace or EOF, no multi-line quoted strings), and semicolon text
//     fields delimited at column 1. Comments start with # between tokens.
//   - Loops with unique tags across a block. Values must form complete rows; an
//     optional stop_ terminator is accepted only at a row boundary. At most
//     4096 loop columns are accepted. Unrelated loops are syntax-checked and
//     streamed without retaining their rows.
//   - Missing values . and ? (unquoted) are recognized as missing; for required
//     coordinates or cell parameters they are errors, and for occupancy they set
//     OccupancyKnown=false. Quoted "." or "?" are literal strings.
//   - Decimal numbers optionally carrying standard uncertainty suffixes such as
//     5.431(2) or 1.23(4)e-5. NaN, Inf, hex floats, and underscore literals are
//     rejected. Standard crystallographic cell parameters _cell_length_a/b/c
//     and _cell_angle_alpha/beta/gamma are required.
//   - Atom sites come from one _atom_site_ loop (or one set of scalar _atom_site_
//     tags for a single site). Coordinates must be _atom_site_fract_x/y/z or
//     _atom_site_Cartn_x/y/z. Element is taken from _atom_site_type_symbol when
//     present, else inferred from _atom_site_label; label comes from
//     _atom_site_label, else type_symbol. Occupancy is optional.
//   - Symmetry comes only from explicit _space_group_symop_operation_xyz (or
//     legacy _symmetry_equiv_pos_as_xyz) strings, scalar or in a loop, such as
//     'x,y,z' or '-x,y+1/2,-z+1/2'. Space-group names and H-M symbols are never
//     looked up. If no explicit operation is given, identity is assumed and
//     SymmetryOperation is 0; otherwise Atom.SymmetryOperation is the 1-based
//     index of the generating operation in file order.
//   - Symmetry expansion wraps fractional coordinates into [0,1)^3 and
//     deduplicates coincident positions arising from the same source site
//     (special positions) within 0.001 Angstrom; distinct source sites are never
//     merged. SourceSite is the 0-based atom-site row index. Derived structures
//     are immutable snapshots; input source sites are never modified.
//   - Explicit _geom_bond_ loops (or scalar tags for one bond) produce Bonds
//     with Source=BondSourceFile, Kind=BondKindUnspecified, OrderKnown=false,
//     and dense BondID values. Endpoints use _geom_bond_atom_site_label_1/2
//     (matched against explicit _atom_site_label), or _geom_bond_atom_site_id_1/2
//     when label columns are absent (matched against _atom_site_id). Optional
//     _geom_bond_site_symmetry_1/2 codes accept '.', n, n_klm (or 'n klm'), with
//     k,l,m in 1..9 encoding translations k-5, l-5, m-5. Numeric n resolves via
//     _space_group_symop_id (or _symmetry_equiv_pos_site_id) when supplied in the
//     same symop item/loop, else via 1-based operation order. Unknown labels,
//     ambiguous labels, missing '?' or malformed codes, unknown symmetry IDs,
//     endpoints not matching a unique expanded base-cell atom (within 0.0001
//     Angstrom), zero-shift self-bonds, and shifts outside int32 are errors;
//     unreliable mappings are never guessed. Bond distances and bond-order/type
//     tags are not used, and no bonds are inferred when _geom_bond_ is absent.
//
// Use InferBonds for explicit-preserving distance inference.
func ParseCIF(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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
	blocks, err := parseCIFBlocks(ctx, lex, lim)
	if err != nil {
		if errors.Is(err, errByteLimit) {
			return nil, limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
		}
		return nil, err
	}
	block, err := selectCIFBlock(blocks)
	if err != nil {
		return nil, err
	}

	lat, err := parseCIFLattice(block)
	if err != nil {
		return nil, err
	}

	ops, implicitIdentity, err := parseCIFSymmetryOps(block)
	if err != nil {
		return nil, err
	}
	if len(ops) == 0 {
		ops = []symOp{identitySymOp()}
		implicitIdentity = true
	}
	if len(ops) > lim.MaxSymmetryOperations {
		return nil, limitErr("MaxSymmetryOperations", int64(lim.MaxSymmetryOperations), int64(len(ops)))
	}

	sites, err := extractCIFAtomSites(block, lat)
	if err != nil {
		return nil, err
	}
	if len(sites) == 0 {
		return nil, parseErr("CIF", block.endLine, block.endCol, "no atom sites found")
	}
	if len(sites) > lim.MaxAtoms {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(len(sites)))
	}

	numOps := len(ops)
	if int64(len(sites)) > int64(lim.MaxCellInstances)/int64(numOps) {
		return nil, limitErr("MaxCellInstances (symmetry expansion instances)", int64(lim.MaxCellInstances), int64(lim.MaxCellInstances)+1)
	}

	// Per-source-site deduplication guarantees at least one output atom per
	// source site, so source site count never exceeds expanded atom count.
	// Also guard MaxAtoms when expansion of a single source site exceeds it.
	atoms := make([]Atom, 0, len(sites))
	mergeTolSq := symmetryMergeTolAng * symmetryMergeTolAng
	for i, site := range sites {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		seenPos := make([]Fractional, 0, min(numOps, 32))
		for j, op := range ops {
			if j%64 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			rawFrac := op.apply(site.frac)
			for _, v := range rawFrac {
				if !isFinite(v) {
					return nil, parseErr("CIF", site.line, site.col, "symmetry operation produced non-finite coordinates")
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
				if dot3(cart, cart) <= mergeTolSq {
					duplicate = true
					break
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
				AlternateLocation: "",
				DisorderGroup:     "",
			})
		}
	}

	bonds, err := extractCIFGeomBonds(ctx, block, lat, ops, implicitIdentity, sites, atoms, lim.MaxBonds)
	if err != nil {
		return nil, err
	}

	cellCopy := lat
	return &Structure{
		Epoch: 0,
		Atoms: atoms,
		Bonds: bonds,
		Cell:  &cellCopy,
	}, nil
}

func parseCIFLattice(block *cifBlock) (Lattice, error) {
	var vals [6]float64
	tags := [6]string{
		"_cell_length_a", "_cell_length_b", "_cell_length_c",
		"_cell_angle_alpha", "_cell_angle_beta", "_cell_angle_gamma",
	}
	for i, tag := range tags {
		v, ok := block.scalars[tag]
		if !ok {
			return Lattice{}, parseErr("CIF", block.endLine, block.endCol, "missing required cell tag %s", tag)
		}
		if v.missing {
			return Lattice{}, parseErr("CIF", v.line, v.col, "cell tag %s has missing value", tag)
		}
		f, err := parseCIFNumber(v.text)
		if err != nil {
			return Lattice{}, parseErr("CIF", v.line, v.col, "invalid numeric value %q for %s", v.text, tag)
		}
		vals[i] = f
	}
	lat, err := NewLattice(vals[0], vals[1], vals[2], vals[3], vals[4], vals[5])
	if err != nil {
		return Lattice{}, parseErr("CIF", block.endLine, block.endCol, "invalid unit cell: %v", err)
	}
	return lat, nil
}

func parseCIFSymmetryOps(block *cifBlock) ([]symOp, bool, error) {
	candidates := []string{"_space_group_symop_operation_xyz", "_symmetry_equiv_pos_as_xyz"}
	for _, tag := range candidates {
		if v, ok := block.scalars[tag]; ok {
			if v.missing {
				continue
			}
			op, err := parseSymmetryOperation(v.text, v.line, v.col)
			if err != nil {
				return nil, false, err
			}
			return []symOp{op}, false, nil
		}
		for _, lp := range block.loops {
			ci := lp.colIndex(tag)
			if ci < 0 {
				continue
			}
			rows := lp.rows()
			ops := make([]symOp, 0, rows)
			for r := 0; r < rows; r++ {
				val := lp.values[r*len(lp.tags)+ci]
				if val.missing {
					return nil, false, parseErr("CIF", val.line, val.col, "missing symmetry operation in column %s", tag)
				}
				op, err := parseSymmetryOperation(val.text, val.line, val.col)
				if err != nil {
					return nil, false, err
				}
				ops = append(ops, op)
			}
			return ops, false, nil
		}
	}
	return nil, true, nil
}

type cifAtomSite struct {
	frac           Fractional
	elem           Element
	label          string
	atomLabel      string
	siteID         string
	occupancy      float64
	occupancyKnown bool
	line           int
	col            int
}

func extractCIFAtomSites(block *cifBlock, lat Lattice) ([]cifAtomSite, error) {
	var atomLoop *cifLoop
	for i := range block.loops {
		lp := &block.loops[i]
		hasAtom := false
		for _, tag := range lp.tags {
			if isAtomSiteTag(tag) {
				hasAtom = true
				break
			}
		}
		if hasAtom {
			if atomLoop != nil {
				return nil, parseErr("CIF", block.endLine, block.endCol, "atom_site columns must belong to a single loop")
			}
			atomLoop = lp
		}
	}

	var synthetic *cifLoop
	for tag, val := range block.scalars {
		if isAtomSiteTag(tag) {
			if atomLoop != nil {
				return nil, parseErr("CIF", val.line, val.col, "cannot mix scalar and loop atom_site tags (%s)", tag)
			}
			if synthetic == nil {
				synthetic = &cifLoop{line: val.line, col: val.col}
			}
			synthetic.tags = append(synthetic.tags, tag)
			synthetic.values = append(synthetic.values, val)
		}
	}
	if atomLoop == nil {
		if synthetic == nil || len(synthetic.tags) == 0 {
			return nil, parseErr("CIF", block.endLine, block.endCol, "no _atom_site_ tags found")
		}
		// Sort tags together with their values so single-row extraction is deterministic.
		order := make([]int, len(synthetic.tags))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool { return synthetic.tags[order[a]] < synthetic.tags[order[b]] })
		sorted := &cifLoop{tags: make([]string, len(order)), values: make([]cifValue, len(order)), line: synthetic.line, col: synthetic.col}
		for i, idx := range order {
			sorted.tags[i] = synthetic.tags[idx]
			sorted.values[i] = synthetic.values[idx]
		}
		atomLoop = sorted
	}

	return extractAtomRows(atomLoop, lat)
}

func extractAtomRows(lp *cifLoop, lat Lattice) ([]cifAtomSite, error) {
	labelIdx := lp.colIndex("_atom_site_label")
	idIdx := lp.colIndex("_atom_site_id")
	typeIdx := lp.colIndex("_atom_site_type_symbol")
	occIdx := lp.colIndex("_atom_site_occupancy")
	fx := lp.colIndex("_atom_site_fract_x")
	fy := lp.colIndex("_atom_site_fract_y")
	fz := lp.colIndex("_atom_site_fract_z")
	cx := lp.colIndex("_atom_site_cartn_x")
	cy := lp.colIndex("_atom_site_cartn_y")
	cz := lp.colIndex("_atom_site_cartn_z")

	if labelIdx < 0 && typeIdx < 0 {
		return nil, parseErr("CIF", lp.line, lp.col, "atom sites require _atom_site_label or _atom_site_type_symbol")
	}
	useFract := fx >= 0 || fy >= 0 || fz >= 0
	useCart := cx >= 0 || cy >= 0 || cz >= 0
	coordIdx := [3]int{fx, fy, fz}
	if useFract {
		if fx < 0 || fy < 0 || fz < 0 {
			return nil, parseErr("CIF", lp.line, lp.col, "incomplete _atom_site_fract_x/y/z columns")
		}
	} else if useCart {
		coordIdx = [3]int{cx, cy, cz}
		if cx < 0 || cy < 0 || cz < 0 {
			return nil, parseErr("CIF", lp.line, lp.col, "incomplete _atom_site_Cartn_x/y/z columns")
		}
	} else {
		return nil, parseErr("CIF", lp.line, lp.col, "missing _atom_site_fract_x/y/z or _atom_site_Cartn_x/y/z columns")
	}

	rows := lp.rows()
	ncols := len(lp.tags)
	sites := make([]cifAtomSite, 0, rows)
	for r := 0; r < rows; r++ {
		row := lp.values[r*ncols : (r+1)*ncols]
		for _, idx := range coordIdx {
			v := row[idx]
			if v.missing {
				return nil, parseErr("CIF", v.line, v.col, "missing required coordinate in %s", lp.tags[idx])
			}
		}

		typeText := ""
		if typeIdx >= 0 {
			v := row[typeIdx]
			if !v.missing {
				typeText = v.text
			}
		}
		labelText := ""
		if labelIdx >= 0 {
			v := row[labelIdx]
			if !v.missing {
				labelText = v.text
			}
		}
		if labelText == "" && typeText == "" {
			v := row[0]
			if labelIdx >= 0 {
				v = row[labelIdx]
			}
			return nil, parseErr("CIF", v.line, v.col, "both atom label and type symbol are missing")
		}

		label := labelText
		if label == "" {
			label = typeText
		}

		elem := ElementUnknown
		if typeText != "" {
			elem = elementFromTypeSymbol(typeText)
		}
		if elem == ElementUnknown && labelText != "" {
			elem = elementFromLabel(labelText)
		}
		if label == "" {
			label = elem.Symbol()
		}

		var frac Fractional
		for k, idx := range coordIdx {
			v := row[idx]
			f, err := parseCIFNumber(v.text)
			if err != nil {
				return nil, parseErr("CIF", v.line, v.col, "invalid coordinate %q", v.text)
			}
			frac[k] = f
		}
		if !useFract {
			var cart Vec3
			cart[0], cart[1], cart[2] = frac[0], frac[1], frac[2]
			var err error
			frac, err = lat.CartesianToFractional(cart)
			if err != nil {
				return nil, parseErr("CIF", row[0].line, row[0].col, "cannot convert Cartesian site to fractional: %v", err)
			}
		}

		occ := 0.0
		occKnown := false
		if occIdx >= 0 {
			v := row[occIdx]
			if !v.missing {
				f, err := parseCIFNumber(v.text)
				if err != nil || f < 0 || f > 1 {
					return nil, parseErr("CIF", v.line, v.col, "occupancy %q must be a finite number in [0,1]", v.text)
				}
				occ = f
				occKnown = true
			}
		}

		siteID := ""
		if idIdx >= 0 && !row[idIdx].missing {
			siteID = row[idIdx].text
		}
		sites = append(sites, cifAtomSite{
			frac:           frac,
			elem:           elem,
			label:          label,
			atomLabel:      labelText,
			siteID:         siteID,
			occupancy:      occ,
			occupancyKnown: occKnown,
			line:           row[0].line,
			col:            row[0].col,
		})
	}
	return sites, nil
}

func parseCIFNumber(raw string) (float64, error) {
	s := raw
	if open := strings.IndexByte(s, '('); open >= 0 {
		closeRel := strings.IndexByte(s[open:], ')')
		if closeRel < 0 {
			return 0, fmt.Errorf("unclosed uncertainty in %q", raw)
		}
		closeIdx := open + closeRel
		inner := s[open+1 : closeIdx]
		if inner == "" {
			return 0, fmt.Errorf("empty uncertainty in %q", raw)
		}
		for i := 0; i < len(inner); i++ {
			if inner[i] < '0' || inner[i] > '9' {
				return 0, fmt.Errorf("non-digit uncertainty in %q", raw)
			}
		}
		s = s[:open] + s[closeIdx+1:]
	}
	if strings.ContainsAny(s, "()") {
		return 0, fmt.Errorf("misplaced uncertainty parentheses in %q", raw)
	}
	return parseFiniteFloat(s)
}

func elementFromTypeSymbol(s string) Element {
	end := 0
	for end < len(s) {
		c := s[end]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			end++
		} else {
			break
		}
	}
	if end == 0 {
		return ElementUnknown
	}
	letters := s[:end]
	for z := 1; z < len(elementSymbols); z++ {
		if elementSymbols[z] == letters {
			return Element(z)
		}
	}
	if e, ok := ElementFromSymbol(letters); ok {
		return e
	}
	return ElementUnknown
}

func elementFromLabel(s string) Element {
	if s == "" {
		return ElementUnknown
	}
	first := s[0]
	if first >= 'a' && first <= 'z' {
		first = first - 'a' + 'A'
	}
	if len(s) >= 2 && s[1] >= 'a' && s[1] <= 'z' {
		cand := string([]byte{first, s[1]})
		for z := 1; z < len(elementSymbols); z++ {
			if elementSymbols[z] == cand {
				return Element(z)
			}
		}
	}
	if e, ok := ElementFromSymbol(string(first)); ok {
		return e
	}
	return ElementUnknown
}
