package scene_test

import (
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func fracPos(f chem.Fractional, c *chem.Lattice) chem.Vec3 {
	var p chem.Vec3
	vecs := [3]chem.Vec3{c.A, c.B, c.C}
	for d := 0; d < 3; d++ {
		for k := 0; k < 3; k++ {
			p[k] += f[d] * vecs[d][k]
		}
	}
	return p
}

func testCell() *chem.Lattice {
	return &chem.Lattice{
		A:        chem.Vec3{10, 0, 0},
		B:        chem.Vec3{1, 12, 0},
		C:        chem.Vec3{0.5, 1, 14},
		Periodic: [3]bool{true, true, true},
	}
}

// p1Structure builds a P1 base cell (SymmetryOperation zero everywhere) with
// non-contiguous BaseCellAtomIDs and an explicit periodic bond crossing the
// cell boundary along A.
func p1Structure() *chem.Structure {
	cell := testCell()
	atoms := []chem.Atom{
		{ID: 10, SourceSite: 1, Element: 6, Label: "C0", Position: fracPos(chem.Fractional{0.1, 0.2, 0.3}, cell), SymmetryOperation: 0},
		{ID: 20, SourceSite: 2, Element: 8, Label: "O0", Position: fracPos(chem.Fractional{0.9, 0.2, 0.3}, cell), SymmetryOperation: 0},
		{ID: 30, SourceSite: 3, Element: 1, Label: "H0", Position: fracPos(chem.Fractional{0.5, 0.5, 0.5}, cell), SymmetryOperation: 0},
	}
	bonds := []chem.PeriodicBond{
		{ID: 100, From: 10, To: 20, Shift: chem.CellOffset{0, 0, 0}, Kind: chem.BondKindCovalent, Source: chem.BondSourceFile, Order: 1, OrderKnown: true},
		{ID: 101, From: 20, To: 10, Shift: chem.CellOffset{1, 0, 0}, Kind: chem.BondKindCovalent, Source: chem.BondSourceInferred},
	}
	return &chem.Structure{Epoch: 3, Atoms: atoms, Bonds: bonds, Cell: cell}
}

func cloneStructure(s *chem.Structure) *chem.Structure {
	c := *s
	c.Atoms = append([]chem.Atom(nil), s.Atoms...)
	c.Bonds = append([]chem.PeriodicBond(nil), s.Bonds...)
	if s.Cell != nil {
		cellCopy := *s.Cell
		c.Cell = &cellCopy
	}
	return &c
}

func sceneDist(a, b scene.Vec3) float32 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return float32(math.Sqrt(float64(dx*dx + dy*dy + dz*dz)))
}

func expectedSceneCenter(a chem.Atom, off chem.CellOffset, cell *chem.Lattice, origin chem.Vec3) scene.Vec3 {
	cart := a.Position
	vecs := [3]chem.Vec3{cell.A, cell.B, cell.C}
	for d := 0; d < 3; d++ {
		for k := 0; k < 3; k++ {
			cart[k] += float64(off[d]) * vecs[d][k]
		}
	}
	return scene.Vec3{
		float32(cart[0] - origin[0]),
		float32(cart[1] - origin[1]),
		float32(cart[2] - origin[2]),
	}
}

func TestCompileRepresentations(t *testing.T) {
	st := p1Structure()
	// In 1x1x1 only bond 100 (Shift 0) has both endpoints inside the block.
	// Bond 101 (Shift 1,0,0) is a boundary-dangling bond and is omitted.
	cases := []struct {
		name          string
		rep           scene.Representation
		wantSpheres   int
		wantCylinders int
		wantBondLines int
		wantCellLines int
	}{
		{name: "ball and stick", rep: scene.RepresentationBallAndStick, wantSpheres: 3, wantCylinders: 1, wantBondLines: 0, wantCellLines: 12},
		{name: "wireframe", rep: scene.RepresentationWireframe, wantSpheres: 0, wantCylinders: 0, wantBondLines: 1, wantCellLines: 12},
		{name: "space filling CPK alias", rep: scene.RepresentationCPK, wantSpheres: 3, wantCylinders: 0, wantBondLines: 0, wantCellLines: 12},
		{name: "space filling explicit", rep: scene.RepresentationSpaceFilling, wantSpheres: 3, wantCylinders: 0, wantBondLines: 0, wantCellLines: 12},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := cloneStructure(st)
			s, err := scene.Compile(st, scene.Params{Revision: 7, Representation: tc.rep})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !reflect.DeepEqual(st, before) {
				t.Fatal("Compile mutated source structure")
			}
			if s.Revision != 7 {
				t.Errorf("Revision = %d, want 7", s.Revision)
			}
			if len(s.Spheres) != tc.wantSpheres {
				t.Fatalf("len(Spheres) = %d, want %d", len(s.Spheres), tc.wantSpheres)
			}
			if len(s.Cylinders) != tc.wantCylinders {
				t.Fatalf("len(Cylinders) = %d, want %d", len(s.Cylinders), tc.wantCylinders)
			}
			if len(s.Lines) != tc.wantBondLines+tc.wantCellLines {
				t.Fatalf("len(Lines) = %d, want %d", len(s.Lines), tc.wantBondLines+tc.wantCellLines)
			}
			bondLines, cellLinesCount := 0, 0
			for _, ln := range s.Lines {
				if ln.WidthPx <= 0 {
					t.Errorf("line WidthPx = %v, must be positive", ln.WidthPx)
				}
				if ln.PickID == 0 {
					cellLinesCount++
					if ln.Flags != 0 {
						t.Errorf("cell line Flags = %d, want 0", ln.Flags)
					}
				} else {
					bondLines++
				}
			}
			if cellLinesCount != tc.wantCellLines || bondLines != tc.wantBondLines {
				t.Errorf("cell lines = %d (want %d), bond lines = %d (want %d)", cellLinesCount, tc.wantCellLines, bondLines, tc.wantBondLines)
			}
			for _, sp := range s.Spheres {
				if sp.Radius <= 0 || sp.Color[3] != 1 {
					t.Errorf("invalid sphere radius/color: %+v", sp)
				}
			}
			if tc.rep == scene.RepresentationSpaceFilling {
				for i, sp := range s.Spheres {
					wantVDW := []float32{1.70, 1.52, 1.20}[i]
					if math.Abs(float64(sp.Radius-wantVDW)) > 1e-5 {
						t.Errorf("space-filling radius[%d] = %v, want vdw %v", i, sp.Radius, wantVDW)
					}
				}
			}
			if tc.rep == scene.RepresentationBallAndStick {
				wantBall := []float32{1.70 * 0.30, 1.52 * 0.30, 1.20 * 0.30}
				for i, sp := range s.Spheres {
					if math.Abs(float64(sp.Radius-wantBall[i])) > 1e-5 {
						t.Errorf("ball-and-stick radius[%d] = %v, want %v", i, sp.Radius, wantBall[i])
					}
				}
				cy := s.Cylinders[0]
				if math.Abs(float64(cy.Radius-scene.DefaultBondRadius)) > 1e-6 {
					t.Errorf("default BondRadius = %v, want %v", cy.Radius, scene.DefaultBondRadius)
				}
				if cy.Start != s.Spheres[0].Center || cy.End != s.Spheres[1].Center {
					t.Errorf("cylinder endpoints do not match atom sphere centers")
				}
				if cy.ColorA != s.Spheres[0].Color || cy.ColorB != s.Spheres[1].Color {
					t.Errorf("cylinder ColorA/ColorB do not match From/To atom colors")
				}
			}
		})
	}
}

func TestCompileSupercellAndPeriodicBonds(t *testing.T) {
	selfBondStructure := func() *chem.Structure {
		return &chem.Structure{
			Atoms: []chem.Atom{
				{ID: 1, Element: 6, Position: chem.Vec3{1, 0, 0}},
				{ID: 2, Element: 8, Position: chem.Vec3{3.5, 0, 0}},
			},
			Bonds: []chem.PeriodicBond{
				{ID: 5, From: 1, To: 1, Shift: chem.CellOffset{1, 0, 0}},
				{ID: 6, From: 1, To: 2, Shift: chem.CellOffset{0, 0, 0}},
				{ID: 7, From: 1, To: 2, Shift: chem.CellOffset{1, 0, 0}},
			},
			Cell: &chem.Lattice{A: chem.Vec3{4, 0, 0}, B: chem.Vec3{0, 4, 0}, C: chem.Vec3{0, 0, 4}, Periodic: [3]bool{true, true, true}},
		}
	}

	cases := []struct {
		name          string
		structure     *chem.Structure
		params        scene.Params
		wantSpheres   int
		wantBondCount int
		checkFn       func(t *testing.T, s *scene.Scene)
	}{
		{
			name:        "P1 single cell preserves base identities and positions",
			structure:   p1Structure(),
			params:      scene.Params{},
			wantSpheres: 3,
			// Only bond 100 lies fully inside cell (0,0,0); bond 101 crosses to cell (1,0,0).
			wantBondCount: 1,
			checkFn: func(t *testing.T, s *scene.Scene) {
				wantIDs := []chem.BaseCellAtomID{10, 20, 30}
				for i, id := range wantIDs {
					if s.Picks[s.Spheres[i].PickID].Atom.BaseCellAtom != id {
						t.Errorf("sphere %d BaseCellAtom = %d, want %d", i, s.Picks[s.Spheres[i].PickID].Atom.BaseCellAtom, id)
					}
					if s.Picks[s.Spheres[i].PickID].Atom.CellOffset != (chem.CellOffset{0, 0, 0}) {
						t.Errorf("sphere %d offset not zero", i)
					}
				}
			},
		},
		{
			name: "wrap-crossing periodic bond is short and not wrapped per endpoint",
			structure: &chem.Structure{
				Atoms: []chem.Atom{
					{ID: 1, Element: 6, Position: chem.Vec3{0.4, 0, 0}},
					{ID: 2, Element: 8, Position: chem.Vec3{3.6, 0, 0}},
				},
				Bonds: []chem.PeriodicBond{
					{ID: 50, From: 2, To: 1, Shift: chem.CellOffset{1, 0, 0}},
				},
				Cell: &chem.Lattice{A: chem.Vec3{4, 0, 0}, B: chem.Vec3{0, 4, 0}, C: chem.Vec3{0, 0, 4}, Periodic: [3]bool{true, true, true}},
			},
			params:        scene.Params{Supercell: [3]int{2, 1, 1}},
			wantSpheres:   4,
			wantBondCount: 1, // O=(0,0,0): To=(1,0,0) inside; O=(1,0,0): To=(2,0,0) outside (dropped).
			checkFn: func(t *testing.T, s *scene.Scene) {
				cy := s.Cylinders[0]
				// From is atom 2 at x=3.6 in O=0; To is atom 1 at x=0.4 + 4 = 4.4 in O=1 -> length 0.8.
				if got := sceneDist(cy.Start, cy.End); math.Abs(float64(got-0.8)) > 1e-4 {
					t.Fatalf("periodic bond length = %v, want 0.8 (no cross-box long line)", got)
				}
				pt := s.Picks[cy.PickID]
				if pt.From.CellOffset != (chem.CellOffset{0, 0, 0}) || pt.To.CellOffset != (chem.CellOffset{1, 0, 0}) {
					t.Fatalf("PickTarget offsets = %+v -> %+v, want (0,0,0) -> (1,0,0)", pt.From.CellOffset, pt.To.CellOffset)
				}
			},
		},
		{
			name:          "nonzero shift self-bond and same pair different shifts",
			structure:     selfBondStructure(),
			params:        scene.Params{Supercell: [3]int{3, 1, 1}},
			wantSpheres:   6,
			wantBondCount: 2 + 3 + 2,
			checkFn: func(t *testing.T, s *scene.Scene) {
				// With n=3: bond 5 (Shift 1) included at O=0,1 -> 2 bonds.
				// bond 6 (Shift 0) included at O=0,1,2 -> 3 bonds.
				// bond 7 (Shift 1) included at O=0,1 -> 2 bonds. Total 7.
				byBond := map[chem.BondID][]scene.PickTarget{}
				for _, pt := range s.Picks[1:] {
					if pt.Kind == scene.PickBond {
						byBond[pt.Bond] = append(byBond[pt.Bond], pt)
					}
				}
				if len(byBond[5]) != 2 || len(byBond[6]) != 3 || len(byBond[7]) != 2 {
					t.Fatalf("bond counts 5/6/7 = %d/%d/%d, want 2/3/2", len(byBond[5]), len(byBond[6]), len(byBond[7]))
				}
				for _, pt := range byBond[5] {
					if pt.From.BaseCellAtom != 1 || pt.To.BaseCellAtom != 1 {
						t.Errorf("self-bond 5 endpoints not atom 1: %+v", pt)
					}
					if pt.To.CellOffset[0]-pt.From.CellOffset[0] != 1 {
						t.Errorf("self-bond 5 shift not preserved: %+v", pt)
					}
				}
				// Find bond 7 starting at O=(0,0,0): From atom 1 x=1, To atom 2 in cell (1,0,0) at x=3.5+4=7.5 -> length 6.5.
				var foundSeven bool
				for _, cy := range s.Cylinders {
					pt := s.Picks[cy.PickID]
					if pt.Bond == 7 && pt.From.CellOffset == (chem.CellOffset{0, 0, 0}) {
						foundSeven = true
						if math.Abs(float64(sceneDist(cy.Start, cy.End)-6.5)) > 1e-4 {
							t.Errorf("bond 7 length = %v, want 6.5", sceneDist(cy.Start, cy.End))
						}
					}
				}
				if !foundSeven {
					t.Error("bond 7 at O=(0,0,0) missing")
				}
			},
		},
		{
			name:        "2x2x2 supercell occurrences are unique and unwrapped",
			structure:   p1Structure(),
			params:      scene.Params{Supercell: [3]int{2, 2, 2}},
			wantSpheres: 24,
			// Per cell O in {0,1}^3: bond 100 included iff O+0 in block (always: 8);
			// bond 101 (Shift 1,0,0) included iff O[0]==0 (4). Total 12 bonds.
			wantBondCount: 12,
			checkFn: func(t *testing.T, s *scene.Scene) {
				seenOff := map[chem.AtomOccurrence]bool{}
				centersByAtom := map[chem.BaseCellAtomID]map[scene.Vec3]bool{}
				for i, sp := range s.Spheres {
					occ := s.Picks[sp.PickID].Atom
					if occ.CellOffset[0] < 0 || occ.CellOffset[0] >= 2 ||
						occ.CellOffset[1] < 0 || occ.CellOffset[1] >= 2 ||
						occ.CellOffset[2] < 0 || occ.CellOffset[2] >= 2 {
						t.Fatalf("sphere %d offset %v outside [0,2)^3", i, occ.CellOffset)
					}
					if seenOff[occ] {
						t.Fatalf("duplicate AtomOccurrence %v", occ)
					}
					seenOff[occ] = true
					if centersByAtom[occ.BaseCellAtom] == nil {
						centersByAtom[occ.BaseCellAtom] = map[scene.Vec3]bool{}
					}
					centersByAtom[occ.BaseCellAtom][sp.Center] = true

					var base chem.Atom
					for _, a := range p1Structure().Atoms {
						if a.ID == occ.BaseCellAtom {
							base = a
						}
					}
					cell := testCell()
					wantCenter := expectedSceneCenter(base, occ.CellOffset, cell, s.Origin)
					if sp.Center != wantCenter {
						t.Fatalf("occurrence %+v center = %v, want unwrapped %v", occ, sp.Center, wantCenter)
					}
				}
				for id, cs := range centersByAtom {
					if len(cs) != 8 {
						t.Errorf("atom %d has %d distinct supercell positions, want 8", id, len(cs))
					}
				}
			},
		},
		{
			name: "non-periodic axis is not replicated",
			structure: func() *chem.Structure {
				s := p1Structure()
				s.Cell.Periodic = [3]bool{true, false, true}
				return s
			}(),
			params:        scene.Params{Supercell: [3]int{2, 5, 2}},
			wantSpheres:   12, // 2*1*2 cells * 3 atoms
			wantBondCount: 6,  // bond 100 at 4 cells; bond 101 where O[0]==0 -> 2 cells; total 6.
			checkFn: func(t *testing.T, s *scene.Scene) {
				for i := range s.Spheres {
					if got := s.Picks[s.Spheres[i].PickID].Atom.CellOffset[1]; got != 0 {
						t.Errorf("non-periodic axis offset = %d, want 0", got)
					}
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := cloneStructure(tc.structure)
			s, err := scene.Compile(tc.structure, tc.params)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			if !reflect.DeepEqual(tc.structure, before) {
				t.Fatal("Compile mutated source structure")
			}
			if len(s.Spheres) != tc.wantSpheres {
				t.Fatalf("len(Spheres) = %d, want %d", len(s.Spheres), tc.wantSpheres)
			}
			bondPicks := 0
			for _, pt := range s.Picks {
				if pt.Kind == scene.PickBond {
					bondPicks++
				}
			}
			if bondPicks != tc.wantBondCount {
				t.Errorf("bond pick count = %d, want %d", bondPicks, tc.wantBondCount)
			}
			if len(s.Cylinders) != tc.wantBondCount {
				t.Errorf("len(Cylinders) = %d, want %d", len(s.Cylinders), tc.wantBondCount)
			}
			if tc.checkFn != nil {
				tc.checkFn(t, s)
			}
		})
	}
}

func TestCompileStructureImmutabilityAndDeterminism(t *testing.T) {
	st := p1Structure()
	before := cloneStructure(st)
	params := scene.Params{
		Representation:  scene.RepresentationBallAndStick,
		AtomRadiusScale: 0.8,
		BondRadius:      0.2,
		Supercell:       [3]int{2, 2, 2},
		SelectedAtoms: []chem.AtomOccurrence{
			{BaseCellAtom: 10, CellOffset: chem.CellOffset{1, 0, 0}},
		},
		HiddenAtoms: []chem.AtomOccurrence{
			{BaseCellAtom: 20, CellOffset: chem.CellOffset{0, 1, 0}},
		},
	}

	s1, err := scene.Compile(st, params)
	if err != nil {
		t.Fatalf("Compile 1: %v", err)
	}
	if !reflect.DeepEqual(st, before) {
		t.Fatal("Compile mutated source structure")
	}
	s2, err := scene.Compile(st, params)
	if err != nil {
		t.Fatalf("Compile 2: %v", err)
	}
	if !reflect.DeepEqual(s1, s2) {
		t.Fatal("Compile is not deterministic")
	}

	// Mutating one result must never affect another result or subsequent calls.
	s1.Spheres[0].Center[0] += 99
	s1.Picks[0].Kind = scene.PickBond
	if len(s1.Cylinders) > 0 {
		s1.Cylinders[0].Start[1] += 50
	}
	s3, err := scene.Compile(st, params)
	if err != nil {
		t.Fatalf("Compile 3: %v", err)
	}
	if !reflect.DeepEqual(s2, s3) {
		t.Fatal("Scene results alias mutable backing storage")
	}
	if s2.Picks[0].Kind != scene.PickNone {
		t.Fatal("Picks[0] modified via shared slice")
	}

	// Concurrent compilation of the same immutable structure must be race-free.
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 10; k++ {
				got, err := scene.Compile(st, params)
				if err != nil {
					errs <- err
					return
				}
				if !reflect.DeepEqual(got, s2) {
					errs <- errors.New("concurrent Compile result differs")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCompilePickMappingAndFlags(t *testing.T) {
	st := p1Structure()
	selA := chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{0, 0, 0}}
	selB := chem.AtomOccurrence{BaseCellAtom: 20, CellOffset: chem.CellOffset{0, 0, 0}}
	hidOcc := chem.AtomOccurrence{BaseCellAtom: 20, CellOffset: chem.CellOffset{1, 0, 0}}
	params := scene.Params{
		Supercell:     [3]int{2, 1, 1},
		SelectedAtoms: []chem.AtomOccurrence{selA, selB, hidOcc, {BaseCellAtom: 99, CellOffset: chem.CellOffset{9, 9, 9}}},
		HiddenAtoms:   []chem.AtomOccurrence{hidOcc},
	}
	s, err := scene.Compile(st, params)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(s.Picks) < 1 || s.Picks[0] != (scene.PickTarget{Kind: scene.PickNone}) {
		t.Fatalf("Picks[0] not reserved PickNone: %+v", s.Picks[0])
	}

	selectedSet := map[chem.AtomOccurrence]bool{selA: true, selB: true, hidOcc: true}
	hiddenSet := map[chem.AtomOccurrence]bool{hidOcc: true}
	occByCenter := map[scene.Vec3]chem.AtomOccurrence{}
	refCount := make([]int, len(s.Picks))

	for i, sp := range s.Spheres {
		wantOcc := chem.AtomOccurrence{}
		found := false
		for _, a := range st.Atoms {
			for _, off := range []chem.CellOffset{{0, 0, 0}, {1, 0, 0}} {
				if expectedSceneCenter(a, off, st.Cell, s.Origin) == sp.Center {
					wantOcc = chem.AtomOccurrence{BaseCellAtom: a.ID, CellOffset: off}
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("sphere %d center %v does not match expected lattice positions", i, sp.Center)
		}
		occByCenter[sp.Center] = wantOcc
		if selectedSet[wantOcc] != (sp.Flags&scene.FlagSelected != 0) {
			t.Errorf("sphere %d FlagSelected inconsistent for %v", i, wantOcc)
		}
		if hiddenSet[wantOcc] != (sp.Flags&scene.FlagHidden != 0) {
			t.Errorf("sphere %d FlagHidden inconsistent for %v", i, wantOcc)
		}
		if hiddenSet[wantOcc] {
			if sp.PickID != 0 {
				t.Errorf("hidden sphere %d PickID = %d, want 0", i, sp.PickID)
			}
		} else {
			if sp.PickID == 0 || int(sp.PickID) >= len(s.Picks) {
				t.Fatalf("visible sphere %d invalid PickID %d", i, sp.PickID)
			}
			refCount[sp.PickID]++
			pt := s.Picks[sp.PickID]
			if pt.Kind != scene.PickAtom || pt.Atom != wantOcc {
				t.Errorf("sphere %d PickTarget = %+v, want PickAtom for %v", i, pt, wantOcc)
			}
		}
	}

	hiddenByOcc := hiddenSet
	for _, cy := range s.Cylinders {
		fromOcc, okF := occByCenter[cy.Start]
		toOcc, okT := occByCenter[cy.End]
		if !okF || !okT {
			t.Fatalf("cylinder endpoints do not coincide with sphere centers")
		}
		wantHidden := hiddenByOcc[fromOcc] || hiddenByOcc[toOcc]
		if (cy.Flags&scene.FlagHidden != 0) != wantHidden {
			t.Errorf("cylinder FlagHidden = %v, want %v", cy.Flags&scene.FlagHidden != 0, wantHidden)
		}
		wantSelected := selectedSet[fromOcc] && selectedSet[toOcc]
		if (cy.Flags&scene.FlagSelected != 0) != wantSelected {
			t.Errorf("cylinder FlagSelected = %v, want %v", cy.Flags&scene.FlagSelected != 0, wantSelected)
		}
		if wantHidden {
			if cy.PickID != 0 {
				t.Errorf("hidden cylinder PickID = %d, want 0", cy.PickID)
			}
			continue
		}
		if cy.PickID == 0 || int(cy.PickID) >= len(s.Picks) {
			t.Fatalf("visible cylinder invalid PickID %d", cy.PickID)
		}
		refCount[cy.PickID]++
		pt := s.Picks[cy.PickID]
		if pt.Kind != scene.PickBond || pt.From != fromOcc || pt.To != toOcc {
			t.Errorf("cylinder PickTarget = %+v, want From=%v To=%v", pt, fromOcc, toOcc)
		}
		foundBond := false
		for _, b := range st.Bonds {
			if b.ID == pt.Bond {
				foundBond = true
			}
		}
		if !foundBond {
			t.Errorf("PickTarget references unknown BondID %d", pt.Bond)
		}
	}

	for k := 1; k < len(s.Picks); k++ {
		if refCount[k] != 1 {
			t.Errorf("Picks[%d] referenced %d times, want exactly 1", k, refCount[k])
		}
	}

	// Empty structure still preserves Picks[0].
	emptyScene, err := scene.Compile(&chem.Structure{Cell: st.Cell}, scene.Params{})
	if err != nil {
		t.Fatalf("Compile empty structure: %v", err)
	}
	if len(emptyScene.Picks) != 1 || emptyScene.Picks[0].Kind != scene.PickNone || len(emptyScene.Spheres) != 0 {
		t.Errorf("empty structure Scene invariants violated: %+v", emptyScene)
	}
}

func TestCompileParameterValidation(t *testing.T) {
	base := p1Structure()
	smallMax := 12 // 3 atoms in 1x1x1 fits; 2x1x1 (6 atoms) fits; 2x2x2 (24 atoms) exceeds.

	cases := []struct {
		name      string
		structure *chem.Structure
		params    scene.Params
		wantErr   error
	}{
		{name: "nil structure", structure: nil, params: scene.Params{}, wantErr: scene.ErrNilStructure},
		{name: "zero params defaults", structure: base, params: scene.Params{}},
		{name: "negative atom radius scale", structure: base, params: scene.Params{AtomRadiusScale: -0.1}, wantErr: scene.ErrInvalidParams},
		{name: "NaN atom radius scale", structure: base, params: scene.Params{AtomRadiusScale: float32(math.NaN())}, wantErr: scene.ErrInvalidParams},
		{name: "Inf atom radius scale", structure: base, params: scene.Params{AtomRadiusScale: float32(math.Inf(1))}, wantErr: scene.ErrInvalidParams},
		{name: "underflowing atom radius scale", structure: base, params: scene.Params{AtomRadiusScale: math.SmallestNonzeroFloat32}, wantErr: scene.ErrInvalidParams},
		{name: "negative bond radius", structure: base, params: scene.Params{BondRadius: -0.2}, wantErr: scene.ErrInvalidParams},
		{name: "NaN bond radius", structure: base, params: scene.Params{BondRadius: float32(math.NaN())}, wantErr: scene.ErrInvalidParams},
		{name: "Inf bond radius in CPK still rejected", structure: base, params: scene.Params{Representation: scene.RepresentationCPK, BondRadius: float32(math.Inf(-1))}, wantErr: scene.ErrInvalidParams},
		{name: "invalid representation", structure: base, params: scene.Params{Representation: scene.Representation(99)}, wantErr: scene.ErrInvalidParams},
		{name: "zero supercell components default to one", structure: base, params: scene.Params{Supercell: [3]int{0, 1, 0}}},
		{name: "negative supercell component", structure: base, params: scene.Params{Supercell: [3]int{1, -1, 1}}, wantErr: scene.ErrInvalidParams},
		{name: "supercell volume over default limit", structure: base, params: scene.Params{Supercell: [3]int{100, 100, 100}}, wantErr: scene.ErrLimitExceeded},
		{name: "huge single supercell axis with empty atoms", structure: &chem.Structure{Cell: testCell()}, params: scene.Params{Supercell: [3]int{1 << 20, 1, 1}}, wantErr: scene.ErrLimitExceeded},
		{name: "negative MaxCellInstances", structure: base, params: scene.Params{MaxCellInstances: -1}, wantErr: scene.ErrInvalidParams},
		{name: "explicit MaxCellInstances exceeded", structure: base, params: scene.Params{Supercell: [3]int{2, 2, 2}, MaxCellInstances: smallMax}, wantErr: scene.ErrLimitExceeded},
		{name: "explicit MaxCellInstances exact fit", structure: base, params: scene.Params{Supercell: [3]int{2, 2, 2}, MaxCellInstances: 24}},
		{name: "supercell without lattice", structure: &chem.Structure{Atoms: base.Atoms}, params: scene.Params{Supercell: [3]int{2, 1, 1}}, wantErr: scene.ErrInvalidParams},
		{name: "molecular structure without lattice with zero-shift bonds", structure: &chem.Structure{Atoms: base.Atoms, Bonds: base.Bonds[:1]}, params: scene.Params{}},
		{
			name: "nonzero shift bond without lattice",
			structure: &chem.Structure{
				Atoms: base.Atoms,
				Bonds: []chem.PeriodicBond{{ID: 1, From: 10, To: 20, Shift: chem.CellOffset{1, 0, 0}}},
			},
			params:  scene.Params{},
			wantErr: scene.ErrInvalidStructure,
		},
		{
			name: "zero shift self-bond rejected",
			structure: &chem.Structure{
				Atoms: base.Atoms,
				Cell:  testCell(),
				Bonds: []chem.PeriodicBond{{ID: 1, From: 10, To: 10, Shift: chem.CellOffset{0, 0, 0}}},
			},
			params:  scene.Params{},
			wantErr: scene.ErrInvalidStructure,
		},
		{
			name: "bond with unknown From atom",
			structure: &chem.Structure{
				Atoms: base.Atoms,
				Cell:  testCell(),
				Bonds: []chem.PeriodicBond{{ID: 1, From: 999, To: 10}},
			},
			params:  scene.Params{},
			wantErr: scene.ErrInvalidStructure,
		},
		{
			name: "duplicate atom IDs",
			structure: &chem.Structure{
				Atoms: []chem.Atom{{ID: 4, Position: chem.Vec3{0, 0, 0}}, {ID: 4, Position: chem.Vec3{1, 0, 0}}},
			},
			params:  scene.Params{},
			wantErr: scene.ErrInvalidStructure,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := scene.Compile(tc.structure, tc.params)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want errors.Is %v", err, tc.wantErr)
				}
				if s != nil {
					t.Fatalf("expected nil Scene on error, got %+v", s)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if s == nil || len(s.Picks) == 0 || s.Picks[0].Kind != scene.PickNone {
				t.Fatal("nil scene or missing reserved Picks[0]")
			}
		})
	}
}

func TestCompileScaleAndRadiusOverridesAndUnknownElements(t *testing.T) {
	st := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 1, Element: chem.ElementUnknown, Position: chem.Vec3{0, 0, 0}},
			{ID: 2, Element: 99, Position: chem.Vec3{2, 0, 0}},
			{ID: 3, Element: 6, Position: chem.Vec3{4, 0, 0}},
		},
		Bonds: []chem.PeriodicBond{{ID: 1, From: 1, To: 3, Shift: chem.CellOffset{0, 0, 0}}},
	}
	s, err := scene.Compile(st, scene.Params{AtomRadiusScale: 2, BondRadius: 0.4})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	for i, sp := range s.Spheres {
		if sp.Color[3] != 1 || sp.Radius <= 0 {
			t.Errorf("sphere %d invalid color/radius: %+v", i, sp)
		}
	}
	// C vdw 1.70 * 0.30 * scale 2 = 1.02; unknown fallback uses vdw 1.70 too.
	for i := range s.Spheres {
		if math.Abs(float64(s.Spheres[i].Radius-1.02)) > 1e-5 {
			t.Errorf("scaled sphere radius[%d] = %v, want 1.02", i, s.Spheres[i].Radius)
		}
	}
	if len(s.Cylinders) != 1 || math.Abs(float64(s.Cylinders[0].Radius-0.4)) > 1e-6 {
		t.Fatalf("BondRadius override not applied")
	}
}

func TestBallAndStickRadiusProfile(t *testing.T) {
	st := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 1, Element: 1, Position: chem.Vec3{0, 0, 0}},
			{ID: 2, Element: 6, Position: chem.Vec3{1.1, 0, 0}},
			{ID: 3, Element: 8, Position: chem.Vec3{2.2, 0, 0}},
			{ID: 4, Element: 7, Position: chem.Vec3{3.3, 0, 0}},
			{ID: 5, Element: chem.ElementUnknown, Position: chem.Vec3{4.4, 0, 0}},
		},
		Bonds: []chem.PeriodicBond{{ID: 1, From: 1, To: 2}, {ID: 2, From: 2, To: 3}},
	}
	bs, err := scene.Compile(st, scene.Params{Representation: scene.RepresentationBallAndStick})
	if err != nil {
		t.Fatalf("Compile ball-and-stick: %v", err)
	}
	wantBall := []float32{0.36, 0.51, 0.456, 0.465, 0.51}
	for i, sp := range bs.Spheres {
		if math.Abs(float64(sp.Radius-wantBall[i])) > 1e-5 {
			t.Errorf("ball radius[%d] = %v, want %v", i, sp.Radius, wantBall[i])
		}
	}
	for _, cy := range bs.Cylinders {
		if math.Abs(float64(cy.Radius-scene.DefaultBondRadius)) > 1e-6 || scene.DefaultBondRadius != 0.12 {
			t.Errorf("default bond radius = %v, want 0.12", cy.Radius)
		}
		if math.Abs(float64(bs.Spheres[0].Radius-3*cy.Radius)) > 1e-5 {
			t.Errorf("H radius %v is not 3x default bond radius %v", bs.Spheres[0].Radius, cy.Radius)
		}
	}

	cpk, err := scene.Compile(st, scene.Params{Representation: scene.RepresentationCPK, AtomRadiusScale: 1.5})
	if err != nil {
		t.Fatalf("Compile CPK: %v", err)
	}
	wantCPK := []float32{1.20 * 1.5, 1.70 * 1.5, 1.52 * 1.5, 1.55 * 1.5, 1.70 * 1.5}
	for i, sp := range cpk.Spheres {
		if math.Abs(float64(sp.Radius-wantCPK[i])) > 1e-5 {
			t.Errorf("CPK radius[%d] = %v, want %v", i, sp.Radius, wantCPK[i])
		}
	}

	scaledBS, err := scene.Compile(st, scene.Params{AtomRadiusScale: 0.5})
	if err != nil {
		t.Fatalf("Compile scaled ball-and-stick: %v", err)
	}
	for i, sp := range scaledBS.Spheres {
		if math.Abs(float64(sp.Radius-wantBall[i]*0.5)) > 1e-5 {
			t.Errorf("half-scaled ball radius[%d] = %v, want %v", i, sp.Radius, wantBall[i]*0.5)
		}
	}
}
