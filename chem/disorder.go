package chem

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

const (
	mainConformerConflictRadiusAng = 8.0
	maxConformerPairChecks         = 4_000_000
)

// SelectMainConformer returns a new immutable Structure containing a
// deterministic main conformer chosen from s without mutating s or its slices.
// It removes sites with known zero occupancy (ghost endpoints) and selects among
// spatially connected mutually exclusive disorder alternatives:
//   - Two non-empty DisorderGroup values are mutually exclusive when they differ;
//     two non-empty AlternateLocation values are mutually exclusive when they
//     differ. An empty value is shared across conformers and is always retained.
//   - Conflict pairs within 8 Angstrom (periodic minimum image on periodic axes)
//     form connected components so independent disordered regions reusing labels
//     are chosen independently.
//   - Within each component, the label with the highest mean occupancy wins
//     (missing occupancy scores as 1). Ties within 1e-9 are broken by
//     natural ascending label order ("1" before "2", "A" before "B"). Labels
//     that never conflict with a different label are retained.
//
// The two passes (DisorderGroup, then AlternateLocation) run in that order.
// Surviving atoms keep their SourceSite, SymmetryOperation, coordinates, and
// disorder metadata, with IDs renumbered densely from 0. Bonds referencing
// removed atoms are omitted; remaining bonds are remapped to the new IDs with
// all other bond fields preserved. Cell, Epoch, and prior Diagnostics are
// preserved, and a DiagnosticMainConformer entry summarizes the selection.
func SelectMainConformer(s *Structure) (*Structure, error) {
	if s == nil {
		return nil, errors.New("chem: nil structure")
	}
	seenIDs := make(map[BaseCellAtomID]struct{}, len(s.Atoms))
	for _, a := range s.Atoms {
		if _, dup := seenIDs[a.ID]; dup {
			return nil, errors.New("chem: duplicate Atom.ID in structure")
		}
		seenIDs[a.ID] = struct{}{}
	}

	kept := make([]Atom, 0, len(s.Atoms))
	ghostsRemoved := 0
	for _, a := range s.Atoms {
		if a.OccupancyKnown && !(a.Occupancy > 0) {
			ghostsRemoved++
			continue
		}
		kept = append(kept, a)
	}

	var groupDropped, altDropped int
	var err error
	kept, groupDropped, err = filterConformerField(kept, s.Cell, mainConformerConflictRadiusAng, func(a Atom) string {
		return strings.TrimSpace(a.DisorderGroup)
	})
	if err != nil {
		return nil, err
	}
	kept, altDropped, err = filterConformerField(kept, s.Cell, mainConformerConflictRadiusAng, func(a Atom) string {
		return strings.TrimSpace(a.AlternateLocation)
	})
	if err != nil {
		return nil, err
	}

	oldToNew := make(map[BaseCellAtomID]BaseCellAtomID, len(kept))
	for i := range kept {
		oldID := kept[i].ID
		kept[i].ID = BaseCellAtomID(i)
		oldToNew[oldID] = BaseCellAtomID(i)
	}

	bonds := make([]PeriodicBond, 0, len(s.Bonds))
	for _, b := range s.Bonds {
		from, okFrom := oldToNew[b.From]
		to, okTo := oldToNew[b.To]
		if !okFrom || !okTo {
			continue
		}
		nb := b
		nb.ID = BondID(len(bonds))
		nb.From = from
		nb.To = to
		bonds = append(bonds, nb)
	}

	diagnostics := append([]Diagnostic(nil), s.Diagnostics...)
	diagnostics = append(diagnostics, Diagnostic{
		Kind: DiagnosticMainConformer,
		Message: fmt.Sprintf("deterministic main-conformer selection: removed %d zero-occupancy sites, %d conflicting disorder-group sites, and %d conflicting alternate-location sites; omitted %d bonds with removed endpoints",
			ghostsRemoved, groupDropped, altDropped, len(s.Bonds)-len(bonds)),
	})

	var cellCopy *Lattice
	if s.Cell != nil {
		lat := *s.Cell
		cellCopy = &lat
	}
	return &Structure{
		Epoch:       s.Epoch,
		Atoms:       kept,
		Bonds:       bonds,
		Cell:        cellCopy,
		Diagnostics: diagnostics,
	}, nil
}

func conformersCompatible(a, b Atom) bool {
	ga, gb := strings.TrimSpace(a.DisorderGroup), strings.TrimSpace(b.DisorderGroup)
	if ga != "" && gb != "" && ga != gb {
		return false
	}
	aa, ab := strings.TrimSpace(a.AlternateLocation), strings.TrimSpace(b.AlternateLocation)
	if aa != "" && ab != "" && aa != ab {
		return false
	}
	return true
}

func filterConformerField(work []Atom, cell *Lattice, radius float64, keyOf func(Atom) string) ([]Atom, int, error) {
	keys := make([]string, len(work))
	pts := make([][3]float64, len(work))
	var periodic [3]bool
	if cell != nil {
		periodic = cell.Periodic
	}
	for i, a := range work {
		keys[i] = keyOf(a)
		if cell != nil {
			if a.HasFractional {
				pts[i] = a.Fractional
			} else {
				f, err := cell.CartesianToFractional(a.Position)
				if err != nil {
					return nil, 0, fmt.Errorf("chem: cannot convert atom position to fractional for conformer selection: %w", err)
				}
				pts[i] = f
			}
		} else {
			pts[i] = a.Position
		}
	}

	g, err := newFracGrid(cell, periodic, radius)
	if err != nil {
		return nil, 0, err
	}
	parent := make([]int, len(work))
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}

	pairChecks := 0
	for i := 0; i < len(work); i++ {
		if keys[i] != "" {
			for _, j := range g.neighbors(pts[i]) {
				pairChecks++
				if pairChecks > maxConformerPairChecks {
					return nil, 0, limitErr("conformer conflict neighbor checks", maxConformerPairChecks, int64(pairChecks))
				}
				if keys[j] == "" || keys[j] == keys[i] {
					continue
				}
				if g.distanceSq(pts[i], pts[j]) <= radius*radius {
					union(i, j)
				}
			}
		}
		g.add(pts[i], i)
	}

	components := make(map[int][]int)
	for i := 0; i < len(work); i++ {
		if keys[i] != "" {
			r := find(i)
			components[r] = append(components[r], i)
		}
	}

	keepMask := make([]bool, len(work))
	for i := range keepMask {
		keepMask[i] = true
	}
	dropped := 0
	for _, members := range components {
		type stat struct {
			sum   float64
			count int
		}
		stats := make(map[string]stat)
		for _, m := range members {
			s := stats[keys[m]]
			occ := 1.0
			if work[m].OccupancyKnown {
				occ = work[m].Occupancy
			}
			s.sum += occ
			s.count++
			stats[keys[m]] = s
		}
		if len(stats) < 2 {
			continue
		}
		labels := make([]string, 0, len(stats))
		for k := range stats {
			labels = append(labels, k)
		}
		sort.Slice(labels, func(a, b int) bool { return naturalLess(labels[a], labels[b]) })
		bestLabel := labels[0]
		bestMean := stats[bestLabel].sum / float64(stats[bestLabel].count)
		for _, label := range labels[1:] {
			st := stats[label]
			mean := st.sum / float64(st.count)
			if mean > bestMean+1e-9 {
				bestMean = mean
				bestLabel = label
			}
		}
		for _, m := range members {
			if keys[m] != bestLabel {
				keepMask[m] = false
				dropped++
			}
		}
	}
	if dropped == 0 {
		return work, 0, nil
	}
	out := make([]Atom, 0, len(work)-dropped)
	for i, a := range work {
		if keepMask[i] {
			out = append(out, a)
		}
	}
	return out, dropped, nil
}

func naturalLess(a, b string) bool {
	i, j := 0, 0
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	for i < len(a) && j < len(b) {
		if isDigit(a[i]) && isDigit(b[j]) {
			sa, sb := i, j
			for i < len(a) && isDigit(a[i]) {
				i++
			}
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			na := strings.TrimLeft(a[sa:i], "0")
			nb := strings.TrimLeft(b[sb:j], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	if i < len(a) {
		return false
	}
	if j < len(b) {
		return true
	}
	return a < b
}
