package scene_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func TestCompileCursorNonInvasiveAcrossRepresentations(t *testing.T) {
	for _, tc := range []struct {
		name string
		rep  scene.Representation
	}{
		{"ball-and-stick", scene.RepresentationBallAndStick},
		{"wireframe", scene.RepresentationWireframe},
		{"space-filling", scene.RepresentationSpaceFilling},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep := tc.rep
			st := p1Structure()
			baseParams := scene.Params{
				Revision:        12,
				Representation:  rep,
				AtomRadiusScale: 1.1,
				BondRadius:      0.15,
				Supercell:       [3]int{2, 1, 1},
				SelectedAtoms:   []chem.AtomOccurrence{{BaseCellAtom: 10}},
				HiddenAtoms:     []chem.AtomOccurrence{{BaseCellAtom: 30, CellOffset: chem.CellOffset{1, 0, 0}}},
				Displacements:   []scene.AtomDisplacement{{Atom: 10, Vector: chem.Vec3{0.4, 0, 0}}},
			}
			plain, err := scene.Compile(st, baseParams)
			if err != nil {
				t.Fatal(err)
			}
			if plain.Cursor != nil {
				t.Fatal("nil CursorAtom produced a cursor")
			}

			occ := chem.AtomOccurrence{BaseCellAtom: 20, CellOffset: chem.CellOffset{1, 0, 0}}
			withParams := baseParams
			withParams.CursorAtom = &occ
			got, err := scene.Compile(st, withParams)
			if err != nil {
				t.Fatal(err)
			}
			if got.Cursor == nil {
				t.Fatal("CursorAtom did not compile a cursor")
			}
			occ.BaseCellAtom = 999
			atom := st.Atoms[1]
			wantCenter := expectedSceneCenter(atom, chem.CellOffset{1, 0, 0}, st.Cell, got.Origin)
			if dist := sceneDist(got.Cursor.Center, wantCenter); dist > 1e-5 {
				t.Fatalf("cursor center %v, want %v (dist %v)", got.Cursor.Center, wantCenter, dist)
			}
			if got.Cursor.Radius <= 0 || got.Cursor.Radius <= atomVDWForTest(atom.Element)*0.3 {
				t.Fatalf("cursor ring radius %v does not surround nominal atom radius", got.Cursor.Radius)
			}
			c := got.Cursor.Color
			if c[0] > 0.1 || c[1] < 0.7 || c[2] < 0.9 {
				t.Fatalf("cursor color %+v is not cyan", c)
			}

			if got.Revision != plain.Revision || got.Origin != plain.Origin ||
				!reflect.DeepEqual(got.Spheres, plain.Spheres) ||
				!reflect.DeepEqual(got.Cylinders, plain.Cylinders) ||
				!reflect.DeepEqual(got.Lines, plain.Lines) ||
				!reflect.DeepEqual(got.Picks, plain.Picks) {
				t.Fatal("cursor changed existing geometry, flags, or pick targets")
			}
			if rep == scene.RepresentationWireframe && len(got.Spheres) != 0 {
				t.Fatal("wireframe cursor unexpectedly added atom spheres")
			}
		})
	}
}

func atomVDWForTest(el chem.Element) float32 {
	switch el {
	case chem.ElementO:
		return 1.52
	default:
		return 1.7
	}
}

func TestCompileCursorSupercellHiddenAndValidation(t *testing.T) {
	st := p1Structure()
	t.Run("hidden exact occurrence only", func(t *testing.T) {
		hiddenOcc := chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{1, 0, 0}}
		otherOcc := chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{0, 0, 0}}
		hiddenS, err := scene.Compile(st, scene.Params{
			Supercell:   [3]int{2, 1, 1},
			HiddenAtoms: []chem.AtomOccurrence{hiddenOcc},
			CursorAtom:  &hiddenOcc,
		})
		if err != nil {
			t.Fatal(err)
		}
		if hiddenS.Cursor != nil {
			t.Fatal("hidden cursor occurrence produced a marker")
		}
		visibleS, err := scene.Compile(st, scene.Params{
			Supercell:   [3]int{2, 1, 1},
			HiddenAtoms: []chem.AtomOccurrence{hiddenOcc},
			CursorAtom:  &otherOcc,
		})
		if err != nil {
			t.Fatal(err)
		}
		if visibleS.Cursor == nil {
			t.Fatal("hiding another occurrence hid the cursor")
		}
	})

	t.Run("CPK ring clears full sphere", func(t *testing.T) {
		occ := chem.AtomOccurrence{BaseCellAtom: 20}
		got, err := scene.Compile(st, scene.Params{Representation: scene.RepresentationCPK, CursorAtom: &occ})
		if err != nil {
			t.Fatal(err)
		}
		if got.Cursor == nil || got.Cursor.Radius <= 1.52 {
			t.Fatalf("CPK cursor radius %+v must exceed CPK atom radius", got.Cursor)
		}
	})

	t.Run("invalid cursor params", func(t *testing.T) {
		nonPeriodic := *st.Cell
		nonPeriodic.Periodic[1] = false
		cases := []struct {
			name string
			st   *chem.Structure
			occ  chem.AtomOccurrence
		}{
			{"unknown ID", st, chem.AtomOccurrence{BaseCellAtom: 999}},
			{"offset without lattice", &chem.Structure{Atoms: st.Atoms}, chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{1, 0, 0}}},
			{"offset on non-periodic axis", &chem.Structure{Atoms: st.Atoms, Cell: &nonPeriodic}, chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{0, 1, 0}}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				occ := tc.occ
				_, err := scene.Compile(tc.st, scene.Params{CursorAtom: &occ})
				if !errors.Is(err, scene.ErrInvalidParams) {
					t.Fatalf("Compile error = %v, want ErrInvalidParams", err)
				}
			})
		}
	})
}
