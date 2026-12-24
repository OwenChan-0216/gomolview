package chem

import (
	"context"
	"errors"
	"fmt"
	"math"
)

const (
	defaultBondScale          = 1.25
	defaultBondMinDistance    = 0.4
	defaultMaxShiftCandidates = 4096
)

// BondInferenceOptions configures distance-based covalent bond inference.
// Zero values select documented defaults; negative or non-finite values are
// rejected. Distance cutoffs apply to bond lengths in Angstroms.
type BondInferenceOptions struct {
	// Scale multiplies the sum of the two atoms' Cordero single-bond covalent
	// radii to give the maximum bond distance. Zero selects 1.25.
	Scale float64

	// MinDistanceAngstrom is the minimum accepted separation. Pairs closer
	// than this are treated as overlapping images and skipped. Zero selects 0.4.
	MinDistanceAngstrom float64

	// MaxBondDistanceAngstrom optionally caps the per-pair cutoff from above.
	// Zero means no additional cap beyond Scale * (radius_i + radius_j).
	MaxBondDistanceAngstrom float64

	// MaxShiftCandidatesPerPair bounds the volume of the integer lattice
	// translation search box for one atom pair. If a skewed cell or large cutoff
	// exceeds it, InferBonds returns a *LimitError instead of silently dropping
	// translations. Zero selects 4096.
	MaxShiftCandidatesPerPair int
}

type bondKey struct {
	from  BaseCellAtomID
	to    BaseCellAtomID
	shift CellOffset
}

// InferBonds returns a new bond list combining the explicit bonds already in s
// with distance-inferred bonds. It never mutates s, s.Atoms, or s.Bonds, and it
// honors ctx cancellation and limits (zero fields select DefaultLimits, negative
// fields are errors).
//
// Explicit bonds in s.Bonds are preserved verbatim in content (From, To, Shift,
// Kind, Source, Order, OrderKnown); their returned IDs are renumbered densely
// from 0. Parallel explicit bonds with the same From/To pair and different
// non-equivalent Shift values are all preserved. Zero-Shift self-bonds and bonds
// referencing unknown Atom.ID values (or non-periodic Shift components) are
// rejected with an error. A LimitError is returned if len(s.Bonds) exceeds
// limits.MaxBonds or if explicit plus inferred bonds would exceed it.
//
// Distance inference:
//   - Cutoff for atoms i, j is Scale * (r_i + r_j) (optionally capped by
//     MaxBondDistanceAngstrom). Atoms with no tabulated covalent radius
//     (ElementUnknown or Z > 96) are skipped for inference only.
//   - When s.Cell is nil or no lattice axis has Periodic=true, only Shift=(0,0,0)
//     pairs are tested. Otherwise every integer lattice translation t whose
//     Cartesian displacement |P_j + L*t - P_i| could fall within the cutoff is
//     enumerated using reciprocal-plane spacing bounds derived from the lattice
//     geometry. This does not assume orthogonal cells or naive df-round(df)
//     minimum images, and finds short contacts that component-wise rounding
//     misses in skewed cells. Shift components along non-periodic axes are 0.
//   - Sites with known occupancy <= 0 (or NaN) are treated as ghost endpoints
//     and skipped for inference only. Pairs whose non-empty DisorderGroup values
//     differ, or whose non-empty AlternateLocation values differ, are mutually
//     exclusive conformers and are never bonded together by distance. An empty
//     disorder field means shared across conformers. Explicit file bonds in
//     s.Bonds are always preserved as described above.
//   - All atom Cartesian positions (and Fractional values when HasFractional is
//     true) must be finite; otherwise InferBonds returns an error. Periodic
//     fractional differences above 1e9 are rejected with an error instead of
//     risking integer overflow in lattice translation bounds.
//   - Inferred bonds carry Source=BondSourceInferred, Kind=BondKindUnspecified
//     (distance alone does not establish bond type), Order=0, and OrderKnown=false
//     (inferred bond orders are never asserted).
//   - Inferred bonds are deduplicated against each other and against explicit
//     bonds modulo undirected periodic equivalence: (u, v, t) is equivalent to
//     (v, u, -t), and for u == v to (u, u, -t). New inferred bonds are oriented
//     so From <= To by BaseCellAtomID and, for From == To, Shift is
//     lexicographically positive. Nonzero-Shift self-bonds and parallel bonds
//     with distinct non-equivalent Shifts are emitted as separate bonds.
//
// Returned IDs are dense BondID values 0..N-1 in the returned slice order.
func InferBonds(ctx context.Context, s *Structure, limits Limits, opts BondInferenceOptions) ([]PeriodicBond, error) {
	if ctx == nil {
		return nil, errors.New("chem: nil context")
	}
	if s == nil {
		return nil, errors.New("chem: nil structure")
	}
	lim, err := resolveLimits(limits)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts, err = resolveBondOptions(opts)
	if err != nil {
		return nil, err
	}

	maxBonds := int64(lim.MaxBonds)
	if int64(len(s.Bonds)) > maxBonds {
		return nil, limitErr("MaxBonds", maxBonds, int64(len(s.Bonds)))
	}

	n := len(s.Atoms)
	idToIdx := make(map[BaseCellAtomID]int, n)
	groups := make([]string, n)
	alts := make([]string, n)
	inferActive := make([]bool, n)
	for i, a := range s.Atoms {
		if _, exists := idToIdx[a.ID]; exists {
			return nil, errors.New("chem: duplicate Atom.ID in structure")
		}
		idToIdx[a.ID] = i
		for _, v := range a.Position {
			if !isFinite(v) {
				return nil, errors.New("chem: atom has non-finite Cartesian position")
			}
		}
		if a.HasFractional {
			for _, v := range a.Fractional {
				if !isFinite(v) {
					return nil, errors.New("chem: atom has non-finite fractional coordinate")
				}
			}
		}
		groups[i] = a.DisorderGroup
		alts[i] = a.AlternateLocation
		inferActive[i] = !a.OccupancyKnown || a.Occupancy > 0
	}

	out := make([]PeriodicBond, 0, len(s.Bonds))
	seen := make(map[bondKey]struct{}, len(s.Bonds))
	var periodic [3]bool
	for k := 0; k < 3; k++ {
		periodic[k] = s.Cell != nil && s.Cell.Periodic[k]
	}
	hasPeriodic := s.Cell != nil && (periodic[0] || periodic[1] || periodic[2])

	for i, b := range s.Bonds {
		_, okFrom := idToIdx[b.From]
		_, okTo := idToIdx[b.To]
		if !okFrom || !okTo {
			return nil, errors.New("chem: bond references an unknown Atom.ID")
		}
		if b.From == b.To && b.Shift == (CellOffset{}) {
			return nil, errors.New("chem: zero-shift self-bond is invalid in PeriodicBond")
		}
		for k := 0; k < 3; k++ {
			if !periodic[k] && b.Shift[k] != 0 {
				return nil, errors.New("chem: explicit bond has nonzero Shift on a non-periodic axis")
			}
		}
		nb := b
		nb.ID = BondID(i)
		out = append(out, nb)
		seen[canonicalBondKey(nb.From, nb.To, nb.Shift)] = struct{}{}
	}

	if len(s.Atoms) < 1 {
		return out, nil
	}

	radii := make([]float64, n)
	maxRadius := 0.0
	for i, a := range s.Atoms {
		r := a.Element.CovalentRadius()
		radii[i] = r
		if r > maxRadius {
			maxRadius = r
		}
	}
	globalR := opts.Scale * 2 * maxRadius
	if opts.MaxBondDistanceAngstrom > 0 && globalR > opts.MaxBondDistanceAngstrom {
		globalR = opts.MaxBondDistanceAngstrom
	}
	if maxRadius == 0 || globalR < opts.MinDistanceAngstrom {
		return out, nil
	}

	var positions []Vec3
	var fracs []Fractional
	var rec reciprocalMetrics
	if hasPeriodic {
		fracs = make([]Fractional, n)
		allHaveFrac := true
		for _, a := range s.Atoms {
			if !a.HasFractional {
				allHaveFrac = false
				break
			}
		}
		for i, a := range s.Atoms {
			if allHaveFrac {
				fracs[i] = a.Fractional
			} else {
				f, err := s.Cell.CartesianToFractional(a.Position)
				if err != nil {
					return nil, errors.New("chem: cannot convert atom Cartesian position to fractional for periodic bonding")
				}
				fracs[i] = f
			}
		}
		rec, err = computeReciprocalMetrics(*s.Cell)
		if err != nil {
			return nil, err
		}
	} else {
		positions = make([]Vec3, n)
		for i, a := range s.Atoms {
			positions[i] = a.Position
		}
	}

	minD2 := opts.MinDistanceAngstrom * opts.MinDistanceAngstrom
	maxShiftPerPair := int64(opts.MaxShiftCandidatesPerPair)
	bounds := [3]float64{}
	for k := 0; k < 3; k++ {
		if periodic[k] {
			bounds[k] = globalR*rec.invPlaneHeight[k] + 1e-9
		}
	}

	for ia := 0; ia < n; ia++ {
		if ia&31 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if !inferActive[ia] {
			continue
		}
		var lo, hi [3]int64

		for ib := ia; ib < n; ib++ {
			if !inferActive[ib] {
				continue
			}
			if groups[ia] != "" && groups[ib] != "" && groups[ia] != groups[ib] {
				continue
			}
			if alts[ia] != "" && alts[ib] != "" && alts[ia] != alts[ib] {
				continue
			}
			if ia == ib && !hasPeriodic {
				continue
			}
			ra := radii[ia]
			rb := radii[ib]
			if ra <= 0 || rb <= 0 {
				continue
			}
			cutoff := opts.Scale * (ra + rb)
			if opts.MaxBondDistanceAngstrom > 0 && cutoff > opts.MaxBondDistanceAngstrom {
				cutoff = opts.MaxBondDistanceAngstrom
			}
			if cutoff < opts.MinDistanceAngstrom {
				continue
			}
			cutoff2 := cutoff * cutoff

			if !hasPeriodic {
				dx := positions[ib][0] - positions[ia][0]
				dy := positions[ib][1] - positions[ia][1]
				dz := positions[ib][2] - positions[ia][2]
				d2 := dx*dx + dy*dy + dz*dz
				if d2 < minD2 || d2 > cutoff2 {
					continue
				}
				var err error
				out, err = appendInferredBond(s.Atoms[ia].ID, s.Atoms[ib].ID, CellOffset{}, out, seen, maxBonds)
				if err != nil {
					return nil, err
				}
				continue
			}

			var df Fractional
			for k := 0; k < 3; k++ {
				df[k] = fracs[ib][k] - fracs[ia][k]
				if math.Abs(df[k]) > 1e9 {
					return nil, fmt.Errorf("chem: fractional displacement %.6g exceeds periodic neighbor-search bound 1e9", df[k])
				}
			}
			boxCount := int64(1)
			empty := false
			for k := 0; k < 3; k++ {
				if !periodic[k] {
					lo[k], hi[k] = 0, 0
					continue
				}
				lo[k] = int64(math.Ceil(-df[k] - bounds[k]))
				hi[k] = int64(math.Floor(-df[k] + bounds[k]))
				if hi[k] < lo[k] {
					empty = true
					break
				}
				span := hi[k] - lo[k] + 1
				if boxCount > maxShiftPerPair/span {
					return nil, limitErr("lattice shift candidates per pair (MaxShiftCandidatesPerPair)", maxShiftPerPair, boxCount*span)
				}
				boxCount *= span
			}
			if empty {
				continue
			}
			outOfRange := false
			for k := 0; k < 3; k++ {
				if lo[k] < math.MinInt32 || hi[k] > math.MaxInt32 {
					outOfRange = true
					break
				}
			}
			if outOfRange {
				return nil, limitErr("CellOffset int32 lattice shift range", math.MaxInt32, int64(math.MaxInt32)+1)
			}

			for tx := lo[0]; tx <= hi[0]; tx++ {
				for ty := lo[1]; ty <= hi[1]; ty++ {
					for tz := lo[2]; tz <= hi[2]; tz++ {
						t := [3]int32{int32(tx), int32(ty), int32(tz)}
						if ia == ib {
							if tx == 0 && ty == 0 && tz == 0 {
								continue
							}
							if !lexPositiveCellOffset(CellOffset{t[0], t[1], t[2]}) {
								continue
							}
						}
						shiftF := Fractional{df[0] + float64(tx), df[1] + float64(ty), df[2] + float64(tz)}
						v := s.Cell.FractionalToCartesian(shiftF)
						d2 := dot3(v, v)
						if d2 < minD2 || d2 > cutoff2 {
							continue
						}
						shift := CellOffset{t[0], t[1], t[2]}
						var err error
						out, err = appendInferredBond(s.Atoms[ia].ID, s.Atoms[ib].ID, shift, out, seen, maxBonds)
						if err != nil {
							return nil, err
						}
					}
				}
			}
		}
	}

	return out, nil
}

func resolveBondOptions(opts BondInferenceOptions) (BondInferenceOptions, error) {
	if !isFinite(opts.Scale) || opts.Scale < 0 ||
		!isFinite(opts.MinDistanceAngstrom) || opts.MinDistanceAngstrom < 0 ||
		!isFinite(opts.MaxBondDistanceAngstrom) || opts.MaxBondDistanceAngstrom < 0 ||
		opts.MaxShiftCandidatesPerPair < 0 {
		return BondInferenceOptions{}, errors.New("chem: invalid negative or non-finite BondInferenceOptions")
	}
	if opts.Scale == 0 {
		opts.Scale = defaultBondScale
	}
	if opts.MinDistanceAngstrom == 0 {
		opts.MinDistanceAngstrom = defaultBondMinDistance
	}
	if opts.MaxShiftCandidatesPerPair == 0 {
		opts.MaxShiftCandidatesPerPair = defaultMaxShiftCandidates
	}
	return opts, nil
}

func canonicalBondKey(from, to BaseCellAtomID, shift CellOffset) bondKey {
	if from < to {
		return bondKey{from: from, to: to, shift: shift}
	}
	if from > to {
		return bondKey{from: to, to: from, shift: CellOffset{-shift[0], -shift[1], -shift[2]}}
	}
	if !lexPositiveCellOffset(shift) {
		shift = CellOffset{-shift[0], -shift[1], -shift[2]}
	}
	return bondKey{from: from, to: to, shift: shift}
}

func lexPositiveCellOffset(s CellOffset) bool {
	if s[0] != 0 {
		return s[0] > 0
	}
	if s[1] != 0 {
		return s[1] > 0
	}
	return s[2] > 0
}

func appendInferredBond(from, to BaseCellAtomID, shift CellOffset, out []PeriodicBond, seen map[bondKey]struct{}, maxBonds int64) ([]PeriodicBond, error) {
	key := canonicalBondKey(from, to, shift)
	if _, exists := seen[key]; exists {
		return out, nil
	}
	if int64(len(out)) >= maxBonds {
		return nil, limitErr("MaxBonds", maxBonds, int64(len(out)+1))
	}
	seen[key] = struct{}{}
	return append(out, PeriodicBond{
		ID:         BondID(len(out)),
		From:       key.from,
		To:         key.to,
		Shift:      key.shift,
		Kind:       BondKindUnspecified,
		Source:     BondSourceInferred,
		Order:      0,
		OrderKnown: false,
	}), nil
}
