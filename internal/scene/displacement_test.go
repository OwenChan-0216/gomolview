package scene_test

import (
	"errors"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func TestCompileDisplacementArrows(t *testing.T) {
	st := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 10, Element: 6, Position: chem.Vec3{0, 0, 0}},
			{ID: 20, Element: 8, Position: chem.Vec3{3, 0, 0}},
			{ID: 30, Element: 1, Position: chem.Vec3{0, 3, 0}},
		},
		Bonds: []chem.PeriodicBond{
			{ID: 1, From: 10, To: 20, Kind: chem.BondKindCovalent, Source: chem.BondSourceFile},
		},
	}
	base, err := scene.Compile(st, scene.Params{Representation: scene.RepresentationWireframe})
	if err != nil {
		t.Fatal(err)
	}
	params := scene.Params{
		Representation: scene.RepresentationWireframe,
		Displacements: []scene.AtomDisplacement{
			{Atom: 10, Vector: chem.Vec3{2, 1, -1}},
			{Atom: 20, Vector: chem.Vec3{0, 0, 0}},
		},
	}
	got, err := scene.Compile(st, params)
	if err != nil {
		t.Fatalf("Compile with displacements: %v", err)
	}
	if len(got.Spheres) != len(base.Spheres) || len(got.Cylinders) != len(base.Cylinders) {
		t.Fatal("displacement arrows must not alter atom or bond primitives")
	}
	if len(got.Picks) != len(base.Picks) {
		t.Fatalf("Picks length = %d, want unchanged %d", len(got.Picks), len(base.Picks))
	}
	if len(got.Lines) != len(base.Lines)+3 {
		t.Fatalf("Lines = %d, want base %d + 3 arrow segments", len(got.Lines), len(base.Lines))
	}
	for i := 0; i < len(base.Lines); i++ {
		if got.Lines[i] != base.Lines[i] {
			t.Fatalf("base line %d changed: %+v vs %+v", i, got.Lines[i], base.Lines[i])
		}
	}
	arrows := got.Lines[len(base.Lines):]
	var startScene, tipScene scene.Vec3
	for i, ln := range arrows {
		if ln.PickID != 0 || ln.Flags != 0 {
			t.Errorf("arrow segment %d PickID=%d Flags=%d, want both 0", i, ln.PickID, ln.Flags)
		}
		if ln.WidthPx <= 0 || ln.Color[3] != 1 {
			t.Errorf("arrow segment %d invalid width/color: %+v", i, ln)
		}
	}
	startScene = arrows[0].Start
	tipScene = arrows[0].End
	for axis := 0; axis < 3; axis++ {
		wantStart := float32(st.Atoms[0].Position[axis] - got.Origin[axis])
		if math.Abs(float64(startScene[axis]-wantStart)) > 1e-4 {
			t.Errorf("shaft start[%d] = %v, want %v", axis, startScene[axis], wantStart)
		}
	}
	dir := [3]float64{float64(tipScene[0] - startScene[0]), float64(tipScene[1] - startScene[1]), float64(tipScene[2] - startScene[2])}
	wantDir := [3]float64{2, 1, -1}
	for axis := 0; axis < 3; axis++ {
		if math.Abs(dir[axis]-wantDir[axis]) > 1e-4 {
			t.Errorf("arrow direction component %d = %v, want %v", axis, dir[axis], wantDir[axis])
		}
	}
	for i := 1; i <= 2; i++ {
		wing := arrows[i]
		if wing.Start != tipScene {
			t.Errorf("arrowhead wing %d starts at %v, want shaft tip %v", i, wing.Start, tipScene)
		}
		// Each wing end points back from the tip along -direction.
		back := float64(wing.End[0]-tipScene[0])*wantDir[0] +
			float64(wing.End[1]-tipScene[1])*wantDir[1] +
			float64(wing.End[2]-tipScene[2])*wantDir[2]
		if back >= 0 {
			t.Errorf("wing %d does not point backward from tip (dot=%v)", i, back)
		}
	}
}

func TestCompileDisplacementSupercellHiddenAndValidation(t *testing.T) {
	cell := testCell()
	st := p1Structure()
	st.Cell = cell
	params := scene.Params{
		Supercell:     [3]int{2, 1, 1},
		HiddenAtoms:   []chem.AtomOccurrence{{BaseCellAtom: 20, CellOffset: chem.CellOffset{1, 0, 0}}},
		Displacements: []scene.AtomDisplacement{{Atom: 20, Vector: chem.Vec3{0, 2, 0}}},
	}
	s, err := scene.Compile(st, params)
	if err != nil {
		t.Fatal(err)
	}
	bareParams := scene.Params{Supercell: [3]int{2, 1, 1}, HiddenAtoms: params.HiddenAtoms}
	bare, err := scene.Compile(st, bareParams)
	if err != nil {
		t.Fatal(err)
	}
	// Atom 20 is visible in offset (0,0,0) and hidden in (1,0,0): only one arrow.
	if got := len(s.Lines) - len(bare.Lines); got != 3 {
		t.Fatalf("arrow lines = %d, want 3 (hidden occurrence skipped)", got)
	}

	cases := []struct {
		name string
		disp []scene.AtomDisplacement
	}{
		{"NaN component", []scene.AtomDisplacement{{Atom: 10, Vector: chem.Vec3{math.NaN(), 0, 0}}}},
		{"Inf component", []scene.AtomDisplacement{{Atom: 10, Vector: chem.Vec3{0, math.Inf(1), 0}}}},
		{"excessive component", []scene.AtomDisplacement{{Atom: 10, Vector: chem.Vec3{2e6, 0, 0}}}},
		{"duplicate atom", []scene.AtomDisplacement{{Atom: 10, Vector: chem.Vec3{1, 0, 0}}, {Atom: 10, Vector: chem.Vec3{0, 1, 0}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scene.Compile(st, scene.Params{Displacements: tc.disp}); !errors.Is(err, scene.ErrInvalidParams) {
				t.Fatalf("err = %v, want ErrInvalidParams", err)
			}
		})
	}

	// Unknown atom IDs are ignored and never add lines or picks.
	unknown, err := scene.Compile(st, scene.Params{Displacements: []scene.AtomDisplacement{{Atom: 9999, Vector: chem.Vec3{1, 0, 0}}}})
	if err != nil {
		t.Fatal(err)
	}
	noDisp, err := scene.Compile(st, scene.Params{})
	if err != nil {
		t.Fatal(err)
	}
	if len(unknown.Lines) != len(noDisp.Lines) {
		t.Fatalf("unknown atom displacement emitted lines: %d vs %d", len(unknown.Lines), len(noDisp.Lines))
	}
}
