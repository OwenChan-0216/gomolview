package chem

import (
	"context"
	"math"
	"sort"
	"strings"
)

const cifGeomBondMatchTolAng = 1e-4

type cifSymOpIDResolver struct {
	block            *cifBlock
	ops              []symOp
	implicitIdentity bool
	loaded           bool
	explicit         map[int]int
	loadErr          error
}

func (r *cifSymOpIDResolver) opForNumber(n uint64, line, col int) (symOp, error) {
	if n == 0 || n > uint64(math.MaxInt32) {
		return symOp{}, parseErr("CIF", line, col, "symmetry operation number %d must be a positive 31-bit integer", n)
	}
	if !r.loaded {
		r.loadErr = r.loadExplicitIDs()
		r.loaded = true
	}
	if r.loadErr != nil {
		return symOp{}, r.loadErr
	}
	if r.explicit != nil {
		idx, ok := r.explicit[int(n)]
		if !ok {
			return symOp{}, parseErr("CIF", line, col, "symmetry code references unknown _space_group_symop_id %d", n)
		}
		return r.ops[idx], nil
	}
	if r.implicitIdentity {
		if n != 1 {
			return symOp{}, parseErr("CIF", line, col, "implicit identity only supports symmetry operation 1, got %d", n)
		}
		return r.ops[0], nil
	}
	if n > uint64(len(r.ops)) {
		return symOp{}, parseErr("CIF", line, col, "symmetry operation number %d out of range (1..%d)", n, len(r.ops))
	}
	return r.ops[int(n)-1], nil
}

func (r *cifSymOpIDResolver) loadExplicitIDs() error {
	candidates := []string{"_space_group_symop_operation_xyz", "_symmetry_equiv_pos_as_xyz"}
	idTags := []string{"_space_group_symop_id", "_symmetry_equiv_pos_site_id"}
	for _, tag := range candidates {
		if v, ok := r.block.scalars[tag]; ok {
			if v.missing {
				continue
			}
			for _, idTag := range idTags {
				if iv, ok := r.block.scalars[idTag]; ok {
					id, err := parseCIFPositiveSymOpID(iv)
					if err != nil {
						return err
					}
					r.explicit = map[int]int{int(id): 0}
					return nil
				}
			}
			return nil
		}
		for i := range r.block.loops {
			lp := &r.block.loops[i]
			if lp.colIndex(tag) < 0 {
				continue
			}
			idCol := -1
			for _, idTag := range idTags {
				if c := lp.colIndex(idTag); c >= 0 {
					idCol = c
					break
				}
			}
			if idCol < 0 {
				return nil
			}
			rows := lp.rows()
			if rows == 0 {
				return nil
			}
			m := make(map[int]int, rows)
			ncols := len(lp.tags)
			for row := 0; row < rows; row++ {
				val := lp.values[row*ncols+idCol]
				id, err := parseCIFPositiveSymOpID(val)
				if err != nil {
					return err
				}
				if prev, dup := m[int(id)]; dup {
					return parseErr("CIF", val.line, val.col, "duplicate symmetry operation id %d (already mapped to operation %d)", id, prev+1)
				}
				m[int(id)] = row
			}
			r.explicit = m
			return nil
		}
	}
	return nil
}

func parseCIFPositiveSymOpID(v cifValue) (uint64, error) {
	if v.missing {
		return 0, parseErr("CIF", v.line, v.col, "missing symmetry operation id cannot be mapped reliably")
	}
	id, err := parseDecimalUint(strings.TrimSpace(v.text), 31)
	if err != nil || id == 0 {
		return 0, parseErr("CIF", v.line, v.col, "invalid symmetry operation id %q: expected positive integer", v.text)
	}
	return id, nil
}

func extractCIFGeomBonds(ctx context.Context, block *cifBlock, lat Lattice, ops []symOp, implicitIdentity bool, sites []cifAtomSite, atoms []Atom, maxBonds int) ([]PeriodicBond, error) {
	var geomLoop *cifLoop
	for i := range block.loops {
		lp := &block.loops[i]
		if !loopHasTagMatching(lp, isGeomBondTag) {
			continue
		}
		if geomLoop != nil {
			return nil, parseErr("CIF", lp.line, lp.col, "geom_bond columns must belong to a single loop")
		}
		geomLoop = lp
	}

	if geomLoop == nil {
		hasScalar := false
		for tag := range block.scalars {
			if isGeomBondTag(tag) {
				hasScalar = true
				break
			}
		}
		if !hasScalar {
			return nil, nil
		}
		geomLoop = sortedScalarCIFLoop(block.scalars, isGeomBondTag)
	} else {
		for tag, val := range block.scalars {
			if isGeomBondTag(tag) {
				return nil, parseErr("CIF", val.line, val.col, "cannot mix scalar and loop geom_bond tags (%s)", tag)
			}
		}
	}

	label1 := geomLoop.colIndex("_geom_bond_atom_site_label_1")
	label2 := geomLoop.colIndex("_geom_bond_atom_site_label_2")
	id1 := geomLoop.colIndex("_geom_bond_atom_site_id_1")
	id2 := geomLoop.colIndex("_geom_bond_atom_site_id_2")

	var end1, end2 int
	useLabels := label1 >= 0 || label2 >= 0
	if useLabels {
		if label1 < 0 || label2 < 0 {
			return nil, parseErr("CIF", geomLoop.line, geomLoop.col, "incomplete _geom_bond_atom_site_label_1/2 columns")
		}
		end1, end2 = label1, label2
	} else {
		if id1 < 0 || id2 < 0 {
			return nil, parseErr("CIF", geomLoop.line, geomLoop.col, "geom_bond requires _geom_bond_atom_site_label_1/2 or _geom_bond_atom_site_id_1/2 columns")
		}
		end1, end2 = id1, id2
	}

	sym1 := geomLoop.colIndex("_geom_bond_site_symmetry_1")
	sym2 := geomLoop.colIndex("_geom_bond_site_symmetry_2")
	if (sym1 >= 0) != (sym2 >= 0) {
		return nil, parseErr("CIF", geomLoop.line, geomLoop.col, "incomplete _geom_bond_site_symmetry_1/2 columns")
	}

	rows := geomLoop.rows()
	if rows > maxBonds {
		return nil, limitErr("MaxBonds", int64(maxBonds), int64(rows))
	}

	siteByKey := make(map[string][]int, len(sites))
	for i, site := range sites {
		key := site.atomLabel
		if !useLabels {
			key = site.siteID
		}
		if key != "" {
			siteByKey[key] = append(siteByKey[key], i)
		}
	}

	atomIndicesBySite := make(map[int][]int, len(sites))
	for i, a := range atoms {
		s := int(a.SourceSite)
		atomIndicesBySite[s] = append(atomIndicesBySite[s], i)
	}

	resolver := &cifSymOpIDResolver{block: block, ops: ops, implicitIdentity: implicitIdentity}
	bonds := make([]PeriodicBond, 0, rows)
	ncols := len(geomLoop.tags)
	for r := 0; r < rows; r++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row := geomLoop.values[r*ncols : (r+1)*ncols]
		var fromID, toID BaseCellAtomID
		var fromOff, toOff [3]float64
		for side := 0; side < 2; side++ {
			endIdx, symIdx := end1, sym1
			if side == 1 {
				endIdx, symIdx = end2, sym2
			}
			idVal := row[endIdx]
			if idVal.missing || strings.TrimSpace(idVal.text) == "" {
				return nil, parseErr("CIF", idVal.line, idVal.col, "missing geom_bond endpoint identifier")
			}
			matches := siteByKey[idVal.text]
			if len(matches) == 0 {
				return nil, parseErr("CIF", idVal.line, idVal.col, "geom_bond endpoint %q does not match any atom site identifier", idVal.text)
			}
			if len(matches) > 1 {
				return nil, parseErr("CIF", idVal.line, idVal.col, "geom_bond endpoint %q matches multiple atom sites and cannot be mapped unambiguously", idVal.text)
			}
			siteIdx := matches[0]
			site := sites[siteIdx]

			op := identitySymOp()
			var trans CellOffset
			var err error
			symPos := idVal
			if symIdx >= 0 {
				symPos = row[symIdx]
				op, trans, err = parseCIFGeomSymmetryCode(symPos, resolver)
				if err != nil {
					return nil, err
				}
			}
			raw := op.apply(site.frac)
			for k := 0; k < 3; k++ {
				raw[k] += float64(trans[k])
				if !isFinite(raw[k]) {
					return nil, parseErr("CIF", symPos.line, symPos.col, "non-finite symmetry-mapped endpoint coordinate")
				}
			}

			mappedID, off, err := mapCIFBondEndpoint(raw, siteIdx, lat, atoms, atomIndicesBySite[siteIdx], symPos.line, symPos.col)
			if err != nil {
				return nil, err
			}
			if side == 0 {
				fromID, fromOff = mappedID, off
			} else {
				toID, toOff = mappedID, off
			}
		}

		var shift CellOffset
		for k := 0; k < 3; k++ {
			d := toOff[k] - fromOff[k]
			if d < math.MinInt32 || d > math.MaxInt32 {
				return nil, parseErr("CIF", row[end1].line, row[end1].col, "geom_bond cell shift exceeds int32 range: %v", d)
			}
			shift[k] = int32(d)
		}
		if fromID == toID && shift == (CellOffset{}) {
			return nil, parseErr("CIF", row[end1].line, row[end1].col, "geom_bond maps to a zero-shift self-bond")
		}
		bonds = append(bonds, PeriodicBond{
			ID:         BondID(len(bonds)),
			From:       fromID,
			To:         toID,
			Shift:      shift,
			Kind:       BondKindUnspecified,
			Source:     BondSourceFile,
			Order:      0,
			OrderKnown: false,
		})
	}
	return bonds, nil
}

func mapCIFBondEndpoint(raw Fractional, siteIdx int, lat Lattice, atoms []Atom, candidates []int, line, col int) (BaseCellAtomID, [3]float64, error) {
	tolSq := cifGeomBondMatchTolAng * cifGeomBondMatchTolAng
	found := 0
	var foundID BaseCellAtomID
	var foundOff [3]float64
	for k := 0; k < 3; k++ {
		if math.Abs(raw[k]) > 1e9 {
			return 0, [3]float64{}, parseErr("CIF", line, col, "geom_bond endpoint coordinate magnitude %.6g is too large for reliable integer cell-offset mapping", raw[k])
		}
	}
	for _, ai := range candidates {
		a := atoms[ai]
		var df Fractional
		for k := 0; k < 3; k++ {
			df[k] = raw[k] - a.Fractional[k]
			df[k] -= math.Round(df[k])
		}
		cart := lat.FractionalToCartesian(df)
		if dot3(cart, cart) <= tolSq {
			found++
			foundID = a.ID
			for k := 0; k < 3; k++ {
				foundOff[k] = math.Round(raw[k] - a.Fractional[k])
			}
		}
	}
	if found != 1 {
		return 0, [3]float64{}, parseErr("CIF", line, col, "geom_bond endpoint cannot be mapped uniquely to an expanded atom of source site %d (matched %d)", siteIdx, found)
	}
	return foundID, foundOff, nil
}

func parseCIFGeomSymmetryCode(v cifValue, resolver *cifSymOpIDResolver) (symOp, CellOffset, error) {
	code := strings.TrimSpace(v.text)
	if code == "." {
		return identitySymOp(), CellOffset{}, nil
	}
	if v.missing {
		return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "missing geom_bond symmetry code %q cannot be mapped reliably", v.text)
	}

	fields := strings.Fields(code)
	var nText, klmText string
	hasKLM := false
	switch len(fields) {
	case 1:
		var cut bool
		nText, klmText, cut = strings.Cut(fields[0], "_")
		hasKLM = cut
	case 2:
		nText, klmText = fields[0], fields[1]
		hasKLM = true
	default:
		return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "malformed geom_bond symmetry code %q: expected '.', n, n_klm, or 'n klm'", v.text)
	}
	if nText == "" || nText[0] < '1' || nText[0] > '9' {
		return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "invalid symmetry operation number in code %q", code)
	}
	n, err := parseDecimalUint(nText, 31)
	if err != nil || n == 0 {
		return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "invalid symmetry operation number in code %q", code)
	}

	var trans CellOffset
	if hasKLM {
		if len(klmText) != 3 {
			return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "translation part of symmetry code %q must be three digits in 1..9", code)
		}
		for i := 0; i < 3; i++ {
			c := klmText[i]
			if c < '1' || c > '9' {
				return symOp{}, CellOffset{}, parseErr("CIF", v.line, v.col, "translation digit %q in code %q must be in 1..9", string(c), code)
			}
			trans[i] = int32(c - '5')
		}
	}

	op, err := resolver.opForNumber(n, v.line, v.col)
	if err != nil {
		return symOp{}, CellOffset{}, err
	}
	return op, trans, nil
}

func loopHasTagMatching(lp *cifLoop, match func(string) bool) bool {
	for _, tag := range lp.tags {
		if match(tag) {
			return true
		}
	}
	return false
}

func sortedScalarCIFLoop(scalars map[string]cifValue, match func(string) bool) *cifLoop {
	var tags []string
	var line, col int
	for tag, v := range scalars {
		if match(tag) {
			tags = append(tags, tag)
			if line == 0 || v.line < line {
				line, col = v.line, v.col
			}
		}
	}
	sort.Strings(tags)
	values := make([]cifValue, len(tags))
	for i, tag := range tags {
		values[i] = scalars[tag]
	}
	return &cifLoop{tags: tags, values: values, line: line, col: col}
}
