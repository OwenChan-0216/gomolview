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

// twoSiteCIF builds a complete CIF from explicit blocks of tags/loops.
func twoSiteCIF(symops, sitesExtra, bonds string) string {
	base := minimalCIFHeader + symops + atomLoopHeader
	return base + "C1 C 0.1 0.2 0.3 1\nO1 O 0.2 0.25 0.3 0.5\n" + sitesExtra + bonds
}

const geomBondHeader = `loop_
_geom_bond_atom_site_label_1
_geom_bond_atom_site_label_2
_geom_bond_site_symmetry_1
_geom_bond_site_symmetry_2
`

func TestParseCIFGeomBondFixture(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/geom-bond-p21c.cif")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseCIF: %v", err)
	}
	if len(s.Atoms) != 8 || len(s.Bonds) != 2 || s.Cell == nil {
		t.Fatalf("got atoms=%d bonds=%d cell=%v, want 8 atoms and 2 bonds", len(s.Atoms), len(s.Bonds), s.Cell)
	}
	if math.Abs(s.Atoms[0].Occupancy-0.75) > 1e-12 || math.Abs(s.Atoms[4].Occupancy-0.8) > 1e-12 {
		t.Fatalf("occupancy changed by geom bond support: %+v %+v", s.Atoms[0], s.Atoms[4])
	}

	b0, b1 := s.Bonds[0], s.Bonds[1]
	if b0.ID != 0 || b1.ID != 1 {
		t.Fatalf("bond IDs not dense: %d %d", b0.ID, b1.ID)
	}
	for _, b := range s.Bonds {
		if b.Source != chem.BondSourceFile || b.Kind != chem.BondKindUnspecified || b.OrderKnown || b.Order != 0 {
			t.Errorf("explicit bond metadata wrong: %+v", b)
		}
	}

	if b0.From != s.Atoms[0].ID || b0.To != s.Atoms[4].ID || b0.Shift != (chem.CellOffset{}) {
		t.Errorf("base bond mapping wrong: %+v (atom IDs C=%d O=%d)", b0, s.Atoms[0].ID, s.Atoms[4].ID)
	}
	var c1, o2 *chem.Atom
	for i := range s.Atoms {
		a := &s.Atoms[i]
		if a.SourceSite == 0 && a.SymmetryOperation == 1 {
			c1 = a
		}
		if a.SourceSite == 1 && a.SymmetryOperation == 2 {
			o2 = a
		}
	}
	if c1 == nil || o2 == nil {
		t.Fatal("expected C1 op1 and O1 op2 expanded atoms")
	}
	if b1.From != c1.ID || b1.To != o2.ID || b1.Shift != (chem.CellOffset{-1, 0, 0}) {
		t.Fatalf("symmetry bond mapping = %+v, want From=%d To=%d Shift=(-1,0,0)", b1, c1.ID, o2.ID)
	}

	gotVec := s.Cell.FractionalToCartesian(chem.Fractional{
		o2.Fractional[0] + float64(b1.Shift[0]) - c1.Fractional[0],
		o2.Fractional[1] + float64(b1.Shift[1]) - c1.Fractional[1],
		o2.Fractional[2] + float64(b1.Shift[2]) - c1.Fractional[2],
	})
	// Direct positions: op2(O1) = (-0.2, 0.65, 0.25), source C1 = (0.1, 0.2, 0.3).
	wantVec := s.Cell.FractionalToCartesian(chem.Fractional{-0.3, 0.45, -0.05})
	if dist(gotVec, wantVec) > 1e-10 {
		t.Errorf("bond Cartesian displacement = %v, want %v", gotVec, wantVec)
	}

	inferredOnly, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{Scale: 0.1})
	if err != nil || len(inferredOnly) != 2 || inferredOnly[0].Source != chem.BondSourceFile {
		t.Fatalf("InferBonds did not preserve explicit CIF bonds: %+v err=%v", inferredOnly, err)
	}
}

func TestParseCIFMultipleDataBlocks(t *testing.T) {
	t.Parallel()
	structure := minimalCIFHeader + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"
	other := "data_other\n_cell_length_a 99\n_cell_length_b 99\n_cell_length_c 99\n_cell_angle_alpha 90\n_cell_angle_beta 90\n_cell_angle_gamma 90\n_title 'no atom sites here'\n"
	t.Run("metadata block first then structure", func(t *testing.T) {
		t.Parallel()
		s, err := parseCIFString(t, other+structure, chem.Limits{})
		if err != nil || len(s.Atoms) != 1 || s.Cell.A[0] != 5 {
			t.Fatalf("selection failed: atoms=%v cell=%v err=%v", s, s, err)
		}
	})
	t.Run("structure first then metadata block with duplicate tags", func(t *testing.T) {
		t.Parallel()
		s, err := parseCIFString(t, structure+other, chem.Limits{})
		if err != nil || len(s.Atoms) != 1 || s.Cell.A[0] != 5 {
			t.Fatalf("selection failed: %+v err=%v", s, err)
		}
	})

	cases := []struct{ name, in string }{
		{"two atom site blocks", structure + strings.Replace(structure, "data_t", "data_u", 1)},
		{"two blocks neither has atom site", minimalCIFHeader + "\ndata_second\n" + minimalCIFHeader},
		{"metadata block has atom_site scalar and structure block has loop", "data_meta\n_atom_site_label C1\n" + structure},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected ambiguity/no-atom-block error, got %+v %v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("expected positioned ParseError, got %T %v", err, err)
			}
		})
	}
}

func TestParseCIFGeomBondMappingTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		wantN     int
		wantShift chem.CellOffset
		checkFrom func(*chem.Structure) chem.Atom
		checkTo   func(*chem.Structure) chem.Atom
	}{
		{
			name: "explicit symop IDs 10 and 20 resolve operation order",
			in: twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\n10 'x,y,z'\n20 '-x,-y,-z'\n", "",
				geomBondHeader+"C1 O1 10_555 20_555\n"),
			wantN:     1,
			wantShift: chem.CellOffset{-1, -1, -1},
			checkFrom: func(s *chem.Structure) chem.Atom { return s.Atoms[0] },
			checkTo: func(s *chem.Structure) chem.Atom {
				for _, a := range s.Atoms {
					if a.SourceSite == 1 && a.SymmetryOperation == 2 {
						return a
					}
				}
				return chem.Atom{}
			},
		},
		{
			name: "legacy symop site id and space separated n klm",
			in: twoSiteCIF("loop_\n_symmetry_equiv_pos_site_id\n_symmetry_equiv_pos_as_xyz\n5 'x,y,z'\n6 '-x,-y,-z'\n", "",
				geomBondHeader+"C1 O1 '6 555' 5\n"),
			wantN: 1,
			checkFrom: func(s *chem.Structure) chem.Atom {
				for _, a := range s.Atoms {
					if a.SourceSite == 0 && a.SymmetryOperation == 2 {
						return a
					}
				}
				return chem.Atom{}
			},
			checkTo:   func(s *chem.Structure) chem.Atom { return s.Atoms[2] },
			wantShift: chem.CellOffset{1, 1, 1},
		},
		{
			name: "atom_site_id keys and dot symmetry codes without sym columns",
			in: "data_ids\n_cell_length_a 10\n_cell_length_b 10\n_cell_length_c 10\n_cell_angle_alpha 90\n_cell_angle_beta 90\n_cell_angle_gamma 90\n" +
				"loop_\n_atom_site_id\n_atom_site_type_symbol\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n1 C 0.1 0.2 0.3\n2 O 0.2 0.2 0.3\n" +
				"loop_\n_geom_bond_atom_site_id_1\n_geom_bond_atom_site_id_2\n1 2\n",
			wantN:     1,
			wantShift: chem.CellOffset{},
		},
		{
			name: "special position deduplicated image matched by position",
			in: minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n" +
				atomLoopHeader + "C1 C 0 0 0 1\nO1 O 0.1 0 0 1\n" +
				geomBondHeader + "C1 O1 2_555 1_555\n",
			wantN:     1,
			wantShift: chem.CellOffset{},
		},
		{
			name: "nonzero-shift self bond survives special position dedup",
			in: minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n" +
				atomLoopHeader + "C1 C 0 0 0 1\n" +
				geomBondHeader + "C1 C1 1_555 1_655\n",
			wantN:     1,
			wantShift: chem.CellOffset{1, 0, 0},
		},
		{
			name: "dot code ignores malformed unused explicit ID",
			in: twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\nabc 'x,y,z'\n", "",
				geomBondHeader+"C1 O1 . .\n"),
			wantN:     1,
			wantShift: chem.CellOffset{},
		},
		{
			name: "scalar geom bond tags",
			in: twoSiteCIF("", "",
				"_geom_bond_atom_site_label_1 C1\n_geom_bond_atom_site_label_2 O1\n_geom_bond_site_symmetry_1 '.'\n_geom_bond_site_symmetry_2 1_555\n"),
			wantN:     1,
			wantShift: chem.CellOffset{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, chem.Limits{})
			if err != nil {
				t.Fatalf("ParseCIF: %v", err)
			}
			if len(s.Bonds) != tc.wantN || s.Bonds[0].Shift != tc.wantShift {
				t.Fatalf("bonds = %+v, want count %d shift %v", s.Bonds, tc.wantN, tc.wantShift)
			}
			if s.Bonds[0].Source != chem.BondSourceFile || s.Bonds[0].OrderKnown {
				t.Fatalf("explicit bond source/order flags wrong: %+v", s.Bonds[0])
			}
			if tc.checkFrom != nil {
				wantFrom := tc.checkFrom(s)
				wantTo := tc.checkTo(s)
				if wantFrom.ID == 0 && wantFrom.Element == 0 {
					t.Fatal("test predicate failed to find from atom")
				}
				if s.Bonds[0].From != wantFrom.ID || s.Bonds[0].To != wantTo.ID {
					t.Fatalf("bond endpoints = (%d,%d), want (%d,%d)", s.Bonds[0].From, s.Bonds[0].To, wantFrom.ID, wantTo.ID)
				}
			}
		})
	}
}

func TestParseCIFGeomBondErrorsTable(t *testing.T) {
	t.Parallel()
	twoOps := "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n"
	cases := []struct {
		name   string
		in     string
		limits chem.Limits
		limit  string
	}{
		{name: "unknown label", in: twoSiteCIF("", "", geomBondHeader+"C9 O1 1_555 1_555\n")},
		{name: "missing endpoint label value", in: twoSiteCIF("", "", geomBondHeader+". O1 1_555 1_555\n")},
		{name: "only label 1 column", in: twoSiteCIF("", "", "loop_\n_geom_bond_atom_site_label_1\nC1\n")},
		{name: "only symmetry 1 column", in: twoSiteCIF("", "", "loop_\n_geom_bond_atom_site_label_1\n_geom_bond_atom_site_label_2\n_geom_bond_site_symmetry_1\nC1 O1 1_555\n")},
		{name: "unknown question mark symmetry", in: twoSiteCIF("", "", geomBondHeader+"C1 O1 ? 1_555\n")},
		{name: "trailing underscore empty klm", in: twoSiteCIF("", "", geomBondHeader+"C1 O1 1_ 1_555\n")},
		{name: "zero translation digit", in: twoSiteCIF("", "", geomBondHeader+"C1 O1 1_055 1_555\n")},
		{name: "long translation digits", in: twoSiteCIF("", "", geomBondHeader+"C1 O1 1_5555 1_555\n")},
		{name: "zero operation number", in: twoSiteCIF("", "", geomBondHeader+"C1 O1 0_555 1_555\n")},
		{name: "PLATON five digit code rejected", in: twoSiteCIF(twoOps, "", geomBondHeader+"C1 O1 1555 1_555\n")},
		{name: "operation number out of range", in: twoSiteCIF(twoOps, "", geomBondHeader+"C1 O1 3_555 1_555\n")},
		{name: "bare operation number out of range", in: twoSiteCIF(twoOps, "", geomBondHeader+"C1 O1 1 99\n")},
		{
			name: "explicit IDs do not fall back to positional 1",
			in:   twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\n10 'x,y,z'\n20 '-x,-y,-z'\n", "", geomBondHeader+"C1 O1 1_555 10_555\n"),
		},
		{
			name: "numeric code references unknown explicit ID",
			in:   twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\n10 'x,y,z'\n20 '-x,-y,-z'\n", "", geomBondHeader+"C1 O1 30_555 10_555\n"),
		},
		{
			name: "malformed explicit ID cannot map numeric code",
			in:   twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\nabc 'x,y,z'\n20 '-x,-y,-z'\n", "", geomBondHeader+"C1 O1 10_555 20_555\n"),
		},
		{
			name: "duplicate explicit IDs rejected when numeric code used",
			in:   twoSiteCIF("loop_\n_space_group_symop_id\n_space_group_symop_operation_xyz\n10 'x,y,z'\n10 '-x,-y,-z'\n", "", geomBondHeader+"C1 O1 10_555 10_555\n"),
		},
		{
			name: "endpoint position absent from explicit symmetry orbit",
			in: minimalCIFHeader + "_space_group_symop_operation_xyz '-x,-y,-z'\n" + atomLoopHeader +
				"C1 C 0.1 0.2 0.3 1\nO1 O 0.2 0.25 0.3 1\n" + geomBondHeader + "C1 O1 . .\n",
		},
		{name: "zero-shift self bond rejected", in: twoSiteCIF(twoOps, "", geomBondHeader+"C1 C1 1_555 1_555\n")},
		{name: "id mapping endpoint unknown atom_site_id", in: "data_i\n" + minimalCIFHeader[len("data_t\n"):] +
			"_atom_site_type_symbol C\n_atom_site_fract_x 0\n_atom_site_fract_y 0\n_atom_site_fract_z 0\n_atom_site_id a\n" +
			"_geom_bond_atom_site_id_1 a\n_geom_bond_atom_site_id_2 missing\n"},
		{
			name: "ambiguous duplicate atom labels rejected",
			in: minimalCIFHeader + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\nC1 C 0.4 0.5 0.6 1\n" +
				geomBondHeader + "C1 C1 1_555 1_555\n",
		},
		{
			name:   "MaxBonds exceeded by geom rows",
			in:     twoSiteCIF("", "", geomBondHeader+"C1 O1 1_555 1_555\nC1 O1 1_555 1_555\n"),
			limits: chem.Limits{MaxBonds: 1},
			limit:  "MaxBonds",
		},
		{
			name: "two geom bond loops",
			in: twoSiteCIF("", "", geomBondHeader+"C1 O1 1_555 1_555\n"+
				"loop_\n_geom_bond_atom_site_label_1\n_geom_bond_atom_site_label_2\nC1 O1\n"),
		},
		{
			name: "mixed scalar and loop geom bond tags",
			in:   twoSiteCIF("_geom_bond_distance 1.5\n", "", geomBondHeader+"C1 O1 1_555 1_555\n"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, tc.limits)
			if err == nil || s != nil {
				t.Fatalf("expected error, got %+v err=%v", s, err)
			}
			if tc.limit != "" {
				var le *chem.LimitError
				if !errors.As(err, &le) || !strings.HasPrefix(le.Resource, tc.limit) {
					t.Fatalf("expected LimitError %q, got %T %v", tc.limit, err, err)
				}
				return
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Format != "CIF" || pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("expected positioned CIF ParseError, got %T %v", err, err)
			}
		})
	}
}

func TestParseCIFGeomBondCancellationDuringMapping(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString(twoSiteCIF("", "", "loop_\n_geom_bond_atom_site_label_1\n_geom_bond_atom_site_label_2\n"))
	for i := 0; i < 200; i++ {
		b.WriteString("C1 O1\n")
	}
	cc := &cancelOnReadContext{Context: context.Background(), cancelAfter: 45}
	_, err := chem.ParseCIF(cc, strings.NewReader(b.String()), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled during geom_bond mapping, got %v", err)
	}
}
