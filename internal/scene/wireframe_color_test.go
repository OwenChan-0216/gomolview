package scene_test

import (
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func TestCompileWireframeTwoColorBonds(t *testing.T) {
	t.Parallel()
	st := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 1, SourceSite: 1, Element: 8, Position: chem.Vec3{0, 0, 0}},
			{ID: 2, SourceSite: 2, Element: 1, Position: chem.Vec3{-0.76, 0.59, 0}},
			{ID: 3, SourceSite: 3, Element: 1, Position: chem.Vec3{0.76, 0.59, 0}},
		},
		Bonds: []chem.PeriodicBond{
			{ID: 10, From: 1, To: 2, Source: chem.BondSourceFile},
			{ID: 11, From: 3, To: 1, Source: chem.BondSourceFile},
			{ID: 12, From: 2, To: 3, Source: chem.BondSourceFile},
		},
		Cell: &chem.Lattice{
			A: chem.Vec3{6, 0, 0}, B: chem.Vec3{0, 6, 0}, C: chem.Vec3{0, 0, 6},
			Periodic: [3]bool{true, true, true},
		},
	}
	sel := []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}
	bs, err := scene.Compile(st, scene.Params{
		Representation: scene.RepresentationBallAndStick,
		SelectedAtoms:  sel,
	})
	if err != nil {
		t.Fatalf("Compile ball-and-stick: %v", err)
	}
	if len(bs.Cylinders) != 3 {
		t.Fatalf("ball-and-stick cylinders = %d, want 3", len(bs.Cylinders))
	}
	white := scene.Color{1, 1, 1, 1}
	if bs.Spheres[0].Color[0] < 0.9 || bs.Spheres[0].Color[1] > 0.1 || bs.Spheres[1].Color != white {
		t.Fatalf("unexpected O/H element colors: O=%+v H=%+v", bs.Spheres[0].Color, bs.Spheres[1].Color)
	}

	s, err := scene.Compile(st, scene.Params{
		Representation: scene.RepresentationWireframe,
		SelectedAtoms:  sel,
		Displacements: []scene.AtomDisplacement{
			{Atom: 1, Vector: chem.Vec3{0, 0, 0.5}},
		},
	})
	if err != nil {
		t.Fatalf("Compile wireframe: %v", err)
	}
	if len(s.Spheres) != 0 || len(s.Cylinders) != 0 {
		t.Fatalf("wireframe emitted spheres=%d cylinders=%d", len(s.Spheres), len(s.Cylinders))
	}

	bondLines := 0
	otherLines := 0
	bondsByID := make(map[chem.BondID]scene.LineSegment)
	for _, ln := range s.Lines {
		if ln.PickID == 0 {
			otherLines++
			if ln.TwoColor || ln.ColorB != (scene.Color{}) {
				t.Errorf("non-bond line must stay monochrome with zero ColorB: %+v", ln)
			}
			continue
		}
		bondLines++
		if !ln.TwoColor {
			t.Errorf("bond line PickID=%d has TwoColor=false", ln.PickID)
		}
		if uint64(ln.PickID) >= uint64(len(s.Picks)) {
			t.Fatalf("invalid PickID %d", ln.PickID)
		}
		target := s.Picks[ln.PickID]
		if target.Kind != scene.PickBond {
			t.Errorf("PickID %d target kind = %v, want PickBond", ln.PickID, target.Kind)
		}
		bondsByID[target.Bond] = ln
	}

	if bondLines != 3 || otherLines != 12+3 {
		t.Fatalf("bond lines=%d (want 3), cell+displacement lines=%d (want 15)", bondLines, otherLines)
	}

	// Bond 10: O -> H (From red, To white).
	l10 := bondsByID[10]
	if l10.Color != bs.Cylinders[0].ColorA || l10.ColorB != bs.Cylinders[0].ColorB {
		t.Errorf("O-H colors = (%+v, %+v), want From O %+v and To H %+v", l10.Color, l10.ColorB, bs.Cylinders[0].ColorA, bs.Cylinders[0].ColorB)
	}
	if l10.Color == l10.ColorB || l10.ColorB != white {
		t.Errorf("O-H terminal H color lost: Color=%+v ColorB=%+v", l10.Color, l10.ColorB)
	}
	if l10.Flags&scene.FlagSelected == 0 {
		t.Errorf("selected endpoints should mark bond 10 FlagSelected")
	}
	if l10.Start != bs.Cylinders[0].Start {
		t.Errorf("bond 10 Start = %v, want O center %v", l10.Start, bs.Cylinders[0].Start)
	}
	if l10.End != bs.Cylinders[0].End {
		t.Errorf("bond 10 End = %v, want %v", l10.End, bs.Cylinders[0].End)
	}

	// Bond 11 is reversed: H -> O, so Color is H white and ColorB is O red.
	l11 := bondsByID[11]
	if l11.Color != white || l11.ColorB != l10.Color {
		t.Errorf("reversed H-O colors = (%+v, %+v), want white then O red", l11.Color, l11.ColorB)
	}

	// Bond 12 is H-H: both halves white.
	l12 := bondsByID[12]
	if l12.Color != white || l12.ColorB != white || !l12.TwoColor {
		t.Errorf("H-H colors = (%+v, %+v), TwoColor=%v, want white/white enabled", l12.Color, l12.ColorB, l12.TwoColor)
	}
}
