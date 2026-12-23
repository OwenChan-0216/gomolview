package chem_test

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestInferBondsSelfAndParallelTranslations(t *testing.T) {
	t.Parallel()

	// Single C atom in a cubic cell: Scale=2.2 gives cutoff 3.344 A, so the six
	// axial images at +-3 A form 3 distinct nonzero-shift self-bonds.
	lat, err := chem.NewLattice(3, 3, 3, 90, 90, 90)
	if err != nil {
		t.Fatal(err)
	}
	s := &chem.Structure{
		Atoms: []chem.Atom{{ID: 0, Element: chem.ElementC, Position: chem.Vec3{0, 0, 0}, Fractional: chem.Fractional{0, 0, 0}, HasFractional: true}},
		Cell:  &lat,
	}
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{Scale: 2.2})
	if err != nil {
		t.Fatal(err)
	}
	if len(bonds) != 3 {
		t.Fatalf("expected 3 self-bonds, got %d: %+v", len(bonds), bonds)
	}
	wantShifts := map[chem.CellOffset]bool{{1, 0, 0}: false, {0, 1, 0}: false, {0, 0, 1}: false}
	for _, b := range bonds {
		if b.From != 0 || b.To != 0 || b.Shift == (chem.CellOffset{}) {
			t.Errorf("invalid self-bond: %+v", b)
		}
		if _, ok := wantShifts[b.Shift]; !ok {
			t.Errorf("unexpected self-bond shift %v", b.Shift)
		}
		wantShifts[b.Shift] = true
		if b.Source != chem.BondSourceInferred || b.OrderKnown || b.Order != 0 {
			t.Errorf("inferred metadata wrong: %+v", b)
		}
	}
	for sh, seen := range wantShifts {
		if !seen {
			t.Errorf("missing shift %v", sh)
		}
	}

	// Non-periodic z axis must suppress z translations.
	latNoZ := lat
	latNoZ.Periodic[2] = false
	sNoZ := *s
	sNoZ.Cell = &latNoZ
	bondsNoZ, err := chem.InferBonds(context.Background(), &sNoZ, chem.Limits{}, chem.BondInferenceOptions{Scale: 2.2})
	if err != nil {
		t.Fatal(err)
	}
	if len(bondsNoZ) != 2 {
		t.Fatalf("expected 2 in-plane self-bonds on non-periodic-z cell, got %d", len(bondsNoZ))
	}
	for _, b := range bondsNoZ {
		if b.Shift[2] != 0 {
			t.Errorf("nonzero z shift on non-periodic axis: %+v", b)
		}
	}

	// Parallel bonds between the same two base atoms at different translations:
	// atoms at 0 and 1 in a 2 A cubic box are connected via t=(0,0,0) and t=(-1,0,0).
	lat2, err := chem.NewLattice(2, 2, 2, 90, 90, 90)
	if err != nil {
		t.Fatal(err)
	}
	s2 := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 10, Element: chem.ElementSi, Position: chem.Vec3{0, 0, 0}, Fractional: chem.Fractional{0, 0, 0}, HasFractional: true},
			{ID: 20, Element: chem.ElementSi, Position: chem.Vec3{1, 0, 0}, Fractional: chem.Fractional{0.5, 0, 0}, HasFractional: true},
		},
		Cell: &lat2,
	}
	bonds2, err := chem.InferBonds(context.Background(), s2, chem.Limits{}, chem.BondInferenceOptions{Scale: 1.0, MinDistanceAngstrom: 0.2})
	if err != nil {
		t.Fatal(err)
	}
	seenPairShift := map[chem.CellOffset]bool{}
	for _, b := range bonds2 {
		if b.From == 10 && b.To == 20 {
			seenPairShift[b.Shift] = true
		}
	}
	if !seenPairShift[(chem.CellOffset{0, 0, 0})] || !seenPairShift[(chem.CellOffset{-1, 0, 0})] {
		t.Fatalf("expected two parallel bonds at distinct translations for pair (10,20), got %v", seenPairShift)
	}
}

func TestInferBondsExplicitPreservedAndDeduplicated(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../testdata/corpus/water.xyz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s, err := chem.ParseXYZ(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	explicit := chem.PeriodicBond{
		ID: 99, From: 1, To: 0, Shift: chem.CellOffset{0, 0, 0},
		Kind: chem.BondKindCovalent, Source: chem.BondSourceFile, Order: 1.0, OrderKnown: true,
	}
	s.Bonds = []chem.PeriodicBond{explicit}

	got, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected explicit + 1 inferred = 2 bonds, got %d", len(got))
	}
	if got[0].From != 1 || got[0].To != 0 || got[0].OrderKnown != true || got[0].Order != 1 || got[0].Source != chem.BondSourceFile || got[0].Kind != chem.BondKindCovalent {
		t.Errorf("explicit bond not preserved: %+v", got[0])
	}
	if got[0].ID != 0 || got[1].ID != 1 {
		t.Errorf("returned IDs not dense: %+v", got)
	}
	if s.Bonds[0].ID != 99 || s.Bonds[0].From != 1 {
		t.Error("input Structure.Bonds mutated")
	}
	if got[1].From != 0 || got[1].To != 2 || got[1].Source != chem.BondSourceInferred || got[1].OrderKnown {
		t.Errorf("unexpected inferred bond: %+v", got[1])
	}

	// Non-periodic explicit Shift is rejected; invalid self-bonds and unknown IDs too.
	badCases := [][]chem.PeriodicBond{
		{{From: 0, To: 0, Shift: chem.CellOffset{}}},
		{{From: 0, To: 7, Shift: chem.CellOffset{}}},
		{{From: 0, To: 1, Shift: chem.CellOffset{1, 0, 0}}}, // water has nil cell
	}
	for i, bb := range badCases {
		sBad := *s
		sBad.Bonds = bb
		if _, err := chem.InferBonds(context.Background(), &sBad, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
			t.Errorf("bad explicit case %d expected error", i)
		}
	}

	// Explicit nonzero-shift self-bond on periodic cell is valid and preserved.
	lat, _ := chem.NewLattice(5, 5, 5, 90, 90, 90)
	sSelf := &chem.Structure{
		Atoms: []chem.Atom{{ID: 3, Element: chem.ElementC}},
		Cell:  &lat,
		Bonds: []chem.PeriodicBond{{From: 3, To: 3, Shift: chem.CellOffset{0, 0, -1}, Source: chem.BondSourceManual}},
	}
	gotSelf, err := chem.InferBonds(context.Background(), sSelf, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotSelf) != 1 || gotSelf[0].Shift != (chem.CellOffset{0, 0, -1}) || gotSelf[0].Source != chem.BondSourceManual {
		t.Fatalf("nonzero self explicit bond lost: %+v", gotSelf)
	}

	// MaxBonds limits are enforced.
	if _, err := chem.InferBonds(context.Background(), s, chem.Limits{MaxBonds: 1}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("expected MaxBonds LimitError")
	}
	var le *chem.LimitError
	_, err = chem.InferBonds(context.Background(), s, chem.Limits{MaxBonds: 1}, chem.BondInferenceOptions{})
	if !errors.As(err, &le) {
		t.Fatalf("expected LimitError, got %v", err)
	}

	// Per-pair shift search box limit prevents unbounded skewed-cell work.
	latWide, _ := chem.NewLattice(10, 10, 10, 90, 90, 90)
	sWide := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 0, Element: chem.ElementC, Fractional: chem.Fractional{0, 0, 0}, HasFractional: true},
			{ID: 1, Element: chem.ElementC, Fractional: chem.Fractional{0.5, 0.5, 0.5}, HasFractional: true},
		},
		Cell: &latWide,
	}
	_, err = chem.InferBonds(context.Background(), sWide, chem.Limits{}, chem.BondInferenceOptions{Scale: 5, MaxShiftCandidatesPerPair: 2})
	if !errors.As(err, &le) {
		t.Fatalf("expected MaxShiftCandidatesPerPair LimitError, got %v", err)
	}
}

func TestInferBondsTriclinicBeatsNaiveRound(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../testdata/corpus/triclinic-p1.cif")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}

	// Component-wise fractional rounding for Si1-Si2 leaves shift (0,0,0):
	// compute its naive distance and contrast with true periodic minimum.
	f0, f1 := s.Atoms[0].Fractional, s.Atoms[1].Fractional
	dfNaive := chem.Fractional{math.Round(f0[0]-f1[0]) + f1[0] - f0[0], math.Round(f0[1]-f1[1]) + f1[1] - f0[1], 0}
	naiveDist := normVec(s.Cell.FractionalToCartesian(dfNaive))
	if naiveDist < 4.5 {
		t.Fatalf("expected naive rounding distance > 4.5 A, got %v", naiveDist)
	}

	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	foundShort := false
	for _, b := range bonds {
		if (b.From == 0 && b.To == 1) || (b.From == 1 && b.To == 0) {
			i, j := int(b.From), int(b.To)
			fracDelta := chem.Fractional{
				s.Atoms[j].Fractional[0] - s.Atoms[i].Fractional[0] + float64(b.Shift[0]),
				s.Atoms[j].Fractional[1] - s.Atoms[i].Fractional[1] + float64(b.Shift[1]),
				s.Atoms[j].Fractional[2] - s.Atoms[i].Fractional[2] + float64(b.Shift[2]),
			}
			d := normVec(s.Cell.FractionalToCartesian(fracDelta))
			if math.Abs(d-1.3084) < 1e-3 {
				foundShort = true
			}
		}
	}
	if !foundShort {
		t.Fatalf("expected bond with periodic minimum length ~1.3084 A; naive distance was %v, bonds=%+v", naiveDist, bonds)
	}
}

func TestInferBondsAgainstBruteForce(t *testing.T) {
	t.Parallel()
	cells := [][6]float64{
		{8, 8, 8, 90, 90, 90},
		{8, 7, 9, 90, 110, 90},
		{5, 5, 10, 90, 90, 30},
		{6, 7, 8, 35, 45, 28},
		{5, 6, 7, 155, 150, 20},
	}
	scales := []float64{0.9, 1.25, 1.7}
	rng := rand.New(rand.NewSource(20261223))

	for ci, cp := range cells {
		lat, err := chem.NewLattice(cp[0], cp[1], cp[2], cp[3], cp[4], cp[5])
		if err != nil {
			t.Fatalf("NewLattice(%v): %v", cp, err)
		}
		const nAtoms = 7
		atoms := make([]chem.Atom, nAtoms)
		for i := range atoms {
			f := chem.Fractional{rng.Float64(), rng.Float64(), rng.Float64()}
			p := lat.FractionalToCartesian(f)
			atoms[i] = chem.Atom{
				ID: chem.BaseCellAtomID(i), Element: chem.ElementSi, Position: p,
				Fractional: f, HasFractional: i%2 == 0, // exercise Position->fractional fallback on odd indices
			}
		}
		s := &chem.Structure{Atoms: atoms, Cell: &lat}
		for _, scale := range scales {
			bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{Scale: scale})
			if err != nil {
				t.Fatalf("cell %d scale %v InferBonds: %v", ci, scale, err)
			}
			got := make(map[refBondKey]bool)
			for _, b := range bonds {
				key := refCanonical(b.From, b.To, b.Shift)
				got[key] = true
				if b.Source != chem.BondSourceInferred || b.OrderKnown || b.Order != 0 {
					t.Fatalf("bad inferred bond flags: %+v", b)
				}
				if key != (refBondKey{b.From, b.To, b.Shift}) {
					t.Errorf("inferred bond not in canonical orientation: %+v", b)
				}
			}

			want := make(map[refBondKey]bool)
			const radius = 1.11
			cutoff := scale * 2 * radius
			minD := 0.4
			for i := 0; i < nAtoms; i++ {
				for j := i; j < nAtoms; j++ {
					for tx := -10; tx <= 10; tx++ {
						for ty := -10; ty <= 10; ty++ {
							for tz := -10; tz <= 10; tz++ {
								tv := chem.Vec3{float64(tx), float64(ty), float64(tz)}
								latVec := lat.FractionalToCartesian(chem.Fractional{tv[0], tv[1], tv[2]})
								d := normVec(chem.Vec3{
									atoms[j].Position[0] - atoms[i].Position[0] + latVec[0],
									atoms[j].Position[1] - atoms[i].Position[1] + latVec[1],
									atoms[j].Position[2] - atoms[i].Position[2] + latVec[2],
								})
								if d >= minD && d <= cutoff {
									want[refCanonical(atoms[i].ID, atoms[j].ID, chem.CellOffset{int32(tx), int32(ty), int32(tz)})] = true
								}
							}
						}
					}
				}
			}

			if len(got) != len(want) {
				t.Fatalf("cell %d scale %v: got %d bonds, brute-force %d", ci, scale, len(got), len(want))
			}
			for k := range want {
				if !got[k] {
					t.Errorf("cell %d scale %v missing bond %+v", ci, scale, k)
				}
			}
		}
	}
}

func TestInferBondsNilStructureAndCancellation(t *testing.T) {
	t.Parallel()
	if _, err := chem.InferBonds(context.Background(), nil, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("expected nil structure error")
	}
	lat, _ := chem.NewLattice(5, 5, 5, 90, 90, 90)
	s := &chem.Structure{Atoms: []chem.Atom{{ID: 0, Element: chem.ElementC}}, Cell: &lat}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.InferBonds(ctx, s, chem.Limits{}, chem.BondInferenceOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	cc := &cancelOnReadContext{Context: context.Background(), cancelAfter: 5}
	many := make([]chem.Atom, 200)
	for i := range many {
		many[i] = chem.Atom{ID: chem.BaseCellAtomID(i), Element: chem.ElementSi, Fractional: chem.Fractional{float64(i) / 200, 0.3, 0.4}, HasFractional: true}
	}
	sMany := &chem.Structure{Atoms: many, Cell: &lat}
	if _, err := chem.InferBonds(cc, sMany, chem.Limits{}, chem.BondInferenceOptions{Scale: 4}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected mid-inference context.Canceled, got %v", err)
	}
}

func TestInferBondsUnknownElementSkipsInferenceOnly(t *testing.T) {
	t.Parallel()
	s := &chem.Structure{
		Atoms: []chem.Atom{{ID: 0, Element: chem.ElementUnknown}, {ID: 1, Element: chem.ElementC}},
		Bonds: []chem.PeriodicBond{{From: 0, To: 1, Shift: chem.CellOffset{}, Source: chem.BondSourceFile}},
	}
	got, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil || len(got) != 1 || got[0].Source != chem.BondSourceFile {
		t.Fatalf("explicit bond involving unknown element not preserved: %+v, %v", got, err)
	}
}

func build2000AtomStructure(b testing.TB) *chem.Structure {
	b.Helper()
	lat, err := chem.NewLattice(24, 24, 48, 90, 90, 95)
	if err != nil {
		b.Fatal(err)
	}
	atoms := make([]chem.Atom, 0, 2000)
	for i := 0; i < 10; i++ {
		for j := 0; j < 10; j++ {
			for k := 0; k < 20; k++ {
				f := chem.Fractional{float64(i) / 10, float64(j) / 10, float64(k) / 20}
				atoms = append(atoms, chem.Atom{
					ID: chem.BaseCellAtomID(len(atoms)), Element: chem.ElementSi,
					Position: lat.FractionalToCartesian(f), Fractional: f, HasFractional: true,
				})
			}
		}
	}
	return &chem.Structure{Atoms: atoms, Cell: &lat}
}

func TestInferBonds2000AtomScale(t *testing.T) {
	t.Parallel()
	s := build2000AtomStructure(t)
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatalf("InferBonds on 2000 atoms: %v", err)
	}
	if len(bonds) < 4000 || len(bonds) > 9000 {
		t.Fatalf("unexpected bond count %d for 2000-atom lattice", len(bonds))
	}
	for i, b := range bonds {
		if b.ID != chem.BondID(i) || b.Source != chem.BondSourceInferred || b.OrderKnown {
			t.Fatalf("bad bond at %d: %+v", i, b)
		}
	}
}

func BenchmarkInferBonds2000(b *testing.B) {
	s := build2000AtomStructure(b)
	b.ReportAllocs()
	b.ResetTimer()
	var nBonds int
	for i := 0; i < b.N; i++ {
		bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
		if err != nil {
			b.Fatal(err)
		}
		nBonds = len(bonds)
	}
	b.StopTimer()
	b.Logf("atoms=%d bonds=%d", len(s.Atoms), nBonds)
}

type refBondKey struct {
	from  chem.BaseCellAtomID
	to    chem.BaseCellAtomID
	shift chem.CellOffset
}

func refCanonical(from, to chem.BaseCellAtomID, shift chem.CellOffset) refBondKey {
	if from < to {
		return refBondKey{from, to, shift}
	}
	if from > to {
		return refBondKey{to, from, chem.CellOffset{-shift[0], -shift[1], -shift[2]}}
	}
	neg := chem.CellOffset{-shift[0], -shift[1], -shift[2]}
	lessZero := shift[0] < 0 || (shift[0] == 0 && (shift[1] < 0 || (shift[1] == 0 && shift[2] < 0)))
	if lessZero {
		return refBondKey{from, from, neg}
	}
	return refBondKey{from, from, shift}
}

func normVec(v chem.Vec3) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}
