package chem_test

import (
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func FuzzParseXYZ(f *testing.F) {
	if data, err := os.ReadFile("../testdata/corpus/water.xyz"); err == nil {
		f.Add(string(data))
	}
	for _, s := range []string{
		"0\n\n", "1\nhello\nC 0 0 0\n", "1\r\nc\r\nC 1e-5 -2.5 3.0\r\n",
		"3\nc\nH 0 0 0\nH 0 0 0.7\nO 0 0 0.9\n", "2\nbad\nNaN 0 0 0\n", "-1\nx\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseXYZ(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 20000})
		if err != nil {
			if s != nil {
				t.Fatal("ParseXYZ returned non-nil structure alongside error")
			}
			return
		}
		if len(s.Atoms) > 2000 {
			t.Fatalf("MaxAtoms exceeded: %d", len(s.Atoms))
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) {
				t.Fatalf("non-sequential atom ID %d at index %d", a.ID, i)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position in successful parse")
				}
			}
		}
		if len(s.Atoms) <= 64 {
			if _, err := chem.InferBonds(context.Background(), s, chem.Limits{MaxBonds: 20000}, chem.BondInferenceOptions{}); err != nil {
				t.Fatalf("InferBonds failed on valid XYZ: %v", err)
			}
		}
	})
}

func FuzzParseExtXYZ(f *testing.F) {
	for _, s := range []string{
		"3\nLattice=\"8.0 0.0 0.0 0.4 7.5 0.0 0.1 0.3 9.2\" Properties=species:S:1:pos:R:3 pbc=\"T T F\"\nO 0 0 0\nH 1 0 0\nH 0 1 0\n",
		"1\nProperties=id:I:1:pos:R:3:species:S:1 42 0.1 0.2 0.3 Si\n",
		"0\nProperties=species:S:1:pos:R:3\n",
		"1\nProperties=species:S:1:pos:R:3 Lattice='5 0 0 0 5 0 0 0 5'\nC 'x' 0 0\n",
		"1\nProperties=species:S:1:pos:R:3 unclosed=\"abc\nC 0 0 0\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(input), chem.Limits{
			MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 50000,
		})
		if err != nil {
			if s != nil {
				t.Fatal("ParseExtXYZ returned non-nil structure alongside error")
			}
			return
		}
		if len(s.Atoms) > 2000 {
			t.Fatalf("MaxAtoms exceeded: %d", len(s.Atoms))
		}
		seenID := make(map[chem.BaseCellAtomID]bool, len(s.Atoms))
		for i, a := range s.Atoms {
			if a.SourceSite != chem.SourceSiteID(i) || seenID[a.ID] {
				t.Fatalf("unstable or duplicate atom identity at row %d: %+v", i, a)
			}
			seenID[a.ID] = true
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			if a.HasFractional {
				if s.Cell == nil {
					t.Fatal("HasFractional with nil Cell")
				}
				if got := s.Cell.FractionalToCartesian(a.Fractional); dist(got, a.Position) > 1e-9*math.Max(1, dist(a.Position, chem.Vec3{})) {
					t.Fatalf("fractional/cartesian mismatch: %v vs %v", got, a.Position)
				}
			}
		}
	})
}

func FuzzParseCIF(f *testing.F) {
	for _, path := range []string{
		"../testdata/corpus/p1-simple-cubic.cif",
		"../testdata/corpus/p21c-explicit-ops.cif",
		"../testdata/corpus/triclinic-p1.cif",
		"testdata/special-position-p21c.cif",
		"testdata/cartesian-uncertainty.cif",
	} {
		if data, err := os.ReadFile(path); err == nil {
			f.Add(string(data))
		}
	}
	for _, s := range []string{
		minimalCIFHeader + baseP21Ops + atomLoopHeader + "C1 C 0 0 0 1\n",
		minimalCIFHeader + "_space_group_symop_operation_xyz '-x+1/2, y-1/3, z+1/4'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 ?\n",
		minimalCIFHeader + "_foo ;\ntext\n;\nloop_\n_a\n_b\n1 2\n",
		"data_x\nloop_\n_atom_site_label\n",
		minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\nO1 O 0.2 0.25 0.3 1\n" + geomBondHeader + "C1 O1 1_555 2_655\n",
		"data_meta\n_title 'skip'\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n",
		minimalCIFHeader + "_space_group_name_H-M_alt 'Fm-3m'\n" + atomLoopHeader + "Zn1 Zn 0 0 0 1\n",
		minimalCIFHeader + "_space_group_name_H-M_alt 'P 21/c'\n" + atomLoopHeader + "C1 C 0.2 0.3 0.4 1\n",
		minimalCIFHeader + "_space_group_name_H-M_alt 'P 21/n'\n" + atomLoopHeader + "C1 C 0.2 0.3 0.4 1\n",
		minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n_atom_site_occupancy\n_atom_site_disorder_group\n_atom_site_label_alt_id\nA C 0.1 0.2 0.3 0.6 1 A\nB C 0.12 0.2 0.3 0.4 2 B\n",
		strings.ReplaceAll(minimalCIFHeader+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n", "\n", "\r"),
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseCIF(context.Background(), strings.NewReader(input), chem.Limits{
			MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 50000, MaxSymmetryOperations: 64, MaxCellInstances: 20000,
		})
		if err != nil {
			if s != nil {
				t.Fatal("ParseCIF returned non-nil structure alongside error")
			}
			return
		}
		if len(s.Atoms) == 0 || len(s.Atoms) > 2000 || s.Cell == nil {
			t.Fatalf("unexpected successful parse atom count %d", len(s.Atoms))
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) {
				t.Fatalf("atom ID %d != index %d", a.ID, i)
			}
			if a.OccupancyKnown && (a.Occupancy < 0 || a.Occupancy > 1 || math.IsNaN(a.Occupancy)) {
				t.Fatalf("invalid known occupancy %v", a.Occupancy)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite Cartesian position")
				}
			}
			for _, v := range a.Fractional {
				if !(v >= 0 && v < 1) {
					t.Fatalf("fractional coordinate outside [0,1): %v", v)
				}
			}
		}
		atomIDs := make(map[chem.BaseCellAtomID]chem.Atom, len(s.Atoms))
		for _, a := range s.Atoms {
			atomIDs[a.ID] = a
		}
		if len(s.Bonds) > 50000 {
			t.Fatalf("MaxBonds exceeded by CIF bonds: %d", len(s.Bonds))
		}
		for i, b := range s.Bonds {
			_, okFrom := atomIDs[b.From]
			_, okTo := atomIDs[b.To]
			if b.ID != chem.BondID(i) || b.Source != chem.BondSourceFile || !okFrom || !okTo {
				t.Fatalf("invalid file bond in CIF structure: %+v", b)
			}
			if b.From == b.To && b.Shift == (chem.CellOffset{}) {
				t.Fatalf("zero-shift self bond in CIF: %+v", b)
			}
		}
		checkConformerBonds := func(structure *chem.Structure) {
			if structure == nil {
				t.Fatal("SelectMainConformer returned nil structure")
			}
			byID := make(map[chem.BaseCellAtomID]chem.Atom, len(structure.Atoms))
			for i, a := range structure.Atoms {
				if a.ID != chem.BaseCellAtomID(i) {
					t.Fatalf("main conformer non-dense ID %d at %d", a.ID, i)
				}
				if a.OccupancyKnown && a.Occupancy <= 0 {
					t.Fatalf("main conformer kept zero-occupancy site: %+v", a)
				}
				byID[a.ID] = a
			}
			if len(structure.Bonds) > 50000 {
				t.Fatalf("main conformer exceeded bond budget: %d", len(structure.Bonds))
			}
		}
		main, merr := chem.SelectMainConformer(s)
		if merr != nil {
			t.Fatalf("SelectMainConformer failed on parsed CIF: %v", merr)
		}
		checkConformerBonds(main)

		if len(s.Atoms) <= 64 {
			for _, target := range []*chem.Structure{s, main} {
				bonds, err := chem.InferBonds(context.Background(), target, chem.Limits{MaxBonds: 50000}, chem.BondInferenceOptions{})
				if err != nil {
					var le *chem.LimitError
					if !errors.As(err, &le) {
						t.Fatalf("InferBonds failed on parsed CIF with non-limit error: %v", err)
					}
					continue
				}
				byID := make(map[chem.BaseCellAtomID]chem.Atom, len(target.Atoms))
				for _, a := range target.Atoms {
					byID[a.ID] = a
				}
				for _, b := range bonds {
					if b.Source == chem.BondSourceInferred {
						if b.OrderKnown {
							t.Fatal("inferred bond claims known order")
						}
						from, to := byID[b.From], byID[b.To]
						if from.DisorderGroup != "" && to.DisorderGroup != "" && from.DisorderGroup != to.DisorderGroup {
							t.Fatal("inferred bond connects different disorder groups")
						}
						if from.AlternateLocation != "" && to.AlternateLocation != "" && from.AlternateLocation != to.AlternateLocation {
							t.Fatal("inferred bond connects different alternate locations")
						}
						if (from.OccupancyKnown && from.Occupancy <= 0) || (to.OccupancyKnown && to.Occupancy <= 0) {
							t.Fatal("inferred bond references zero-occupancy ghost site")
						}
					}
				}
			}
		}
	})
}

func FuzzStandardSpaceGroupFallback(f *testing.F) {
	for _, seed := range []struct {
		kind int
		text string
	}{
		{0, "P 21/c"}, {0, "P 1 21/c 1"}, {0, "Fm-3m"}, {0, "P 21/n"}, {0, "R-3c"},
		{0, "P ¯1"}, {0, "P 3\u0305"}, {1, "-P 2ybc"}, {1, "-P 2yn"}, {1, "R 3"}, {0, "P 1 # comment"},
	} {
		f.Add(seed.kind, seed.text)
	}

	f.Fuzz(func(t *testing.T, kind int, raw string) {
		clean := strings.Map(func(r rune) rune {
			if r == '\'' || r == '\r' || r == '\n' {
				return ' '
			}
			if r == 0 {
				return -1
			}
			return r
		}, raw)
		var tag, quoted string
		switch kind & 3 {
		case 0:
			tag, quoted = "_space_group_name_H-M_alt", "'"+clean+"'"
		case 1:
			tag, quoted = "_space_group_name_Hall", "'"+clean+"'"
		default:
			tag, quoted = "_space_group_IT_number", clean
			if strings.TrimSpace(clean) == "" {
				return
			}
		}
		in := minimalCIFHeader + tag + " " + quoted + "\n" + atomLoopHeader + "C1 C 0.2 0.3 0.4 1\n"
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 500, MaxSymmetryOperations: 64, MaxCellInstances: 5000}
		s1, err1 := chem.ParseCIF(context.Background(), strings.NewReader(in), lim)
		s2, err2 := chem.ParseCIF(context.Background(), strings.NewReader(in), lim)
		if (err1 == nil) != (err2 == nil) || (err1 == nil && len(s1.Atoms) != len(s2.Atoms)) {
			t.Fatal("ParseCIF space-group resolution is not deterministic")
		}
		if err1 != nil {
			if s1 != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if len(s1.Atoms) == 0 || len(s1.Atoms) > 500 {
			t.Fatalf("unexpected atom count %d", len(s1.Atoms))
		}
		for _, a := range s1.Atoms {
			for _, v := range a.Fractional {
				if !(v >= 0 && v < 1) || math.IsNaN(v) {
					t.Fatalf("fractional out of range: %v", a.Fractional)
				}
			}
		}
	})
}
