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

func parseCIFString(t *testing.T, s string, lim chem.Limits) (*chem.Structure, error) {
	t.Helper()
	return chem.ParseCIF(context.Background(), strings.NewReader(s), lim)
}

const minimalCIFHeader = `data_t
_cell_length_a 5
_cell_length_b 5
_cell_length_c 5
_cell_angle_alpha 90
_cell_angle_beta 90
_cell_angle_gamma 90
`

const atomLoopHeader = `loop_
_atom_site_label
_atom_site_type_symbol
_atom_site_fract_x
_atom_site_fract_y
_atom_site_fract_z
_atom_site_occupancy
`

func TestParseCIFCorpus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path     string
		wantN    int
		wantFr   []chem.Fractional
		wantElem []chem.Element
		wantSrc  []chem.SourceSiteID
	}{
		{
			path:     "../testdata/corpus/p1-simple-cubic.cif",
			wantN:    1,
			wantFr:   []chem.Fractional{{0, 0, 0}},
			wantElem: []chem.Element{chem.ElementSi},
			wantSrc:  []chem.SourceSiteID{0},
		},
		{
			path:  "../testdata/corpus/p21c-explicit-ops.cif",
			wantN: 4,
			wantFr: []chem.Fractional{
				{0.2, 0.3, 0.4}, {0.8, 0.8, 0.1}, {0.8, 0.7, 0.6}, {0.2, 0.2, 0.9},
			},
			wantElem: []chem.Element{chem.ElementC, chem.ElementC, chem.ElementC, chem.ElementC},
			wantSrc:  []chem.SourceSiteID{0, 0, 0, 0},
		},
		{
			path:     "../testdata/corpus/triclinic-p1.cif",
			wantN:    2,
			wantFr:   []chem.Fractional{{0, 0, 0}, {0.48, 0.48, 0}},
			wantElem: []chem.Element{chem.ElementSi, chem.ElementSi},
			wantSrc:  []chem.SourceSiteID{0, 1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			f, err := os.Open(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
			if err != nil {
				t.Fatalf("ParseCIF: %v", err)
			}
			if s.Cell == nil || len(s.Atoms) != tc.wantN {
				t.Fatalf("atoms = %d, cell=%v; want %d atoms", len(s.Atoms), s.Cell, tc.wantN)
			}
			if len(s.Bonds) != 0 {
				t.Fatalf("expected no implicit bonds from ParseCIF, got %d", len(s.Bonds))
			}
			for i, a := range s.Atoms {
				if a.Element != tc.wantElem[i] {
					t.Errorf("atom %d element = %v, want %v", i, a.Element, tc.wantElem[i])
				}
				if a.ID != chem.BaseCellAtomID(i) || !a.HasFractional {
					t.Errorf("atom %d ID/HasFractional wrong: %+v", i, a)
				}
				if !a.OccupancyKnown || math.Abs(a.Occupancy-1) > 1e-12 {
					t.Errorf("atom %d occupancy wrong: %+v", i, a)
				}
				for k := 0; k < 3; k++ {
					if math.Abs(a.Fractional[k]-tc.wantFr[i][k]) > 1e-12 {
						t.Errorf("atom %d fractional = %v, want %v", i, a.Fractional, tc.wantFr[i])
					}
				}
				cartFromFrac := s.Cell.FractionalToCartesian(a.Fractional)
				if dist(a.Position, cartFromFrac) > 1e-12 {
					t.Errorf("atom %d Position %v != lattice mapping %v", i, a.Position, cartFromFrac)
				}
				if a.SourceSite != tc.wantSrc[i] {
					t.Errorf("atom %d SourceSite = %d, want %d", i, a.SourceSite, tc.wantSrc[i])
				}
			}
		})
	}
}

func TestParseCIFSpecialPositionDeduplication(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/special-position-p21c.cif")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	// Site 0 on an inversion center produces 2 distinct positions (ops 1 and 2),
	// while site 1 in a general position produces all 4.
	if len(s.Atoms) != 6 {
		t.Fatalf("expected 6 expanded atoms, got %d", len(s.Atoms))
	}
	var invCount, genCount int
	for _, a := range s.Atoms {
		switch a.SourceSite {
		case 0:
			invCount++
			if a.SymmetryOperation != 1 && a.SymmetryOperation != 2 {
				t.Errorf("unexpected first generating op %d for special position", a.SymmetryOperation)
			}
			if math.Abs(a.Occupancy-0.5) > 1e-12 {
				t.Errorf("occupancy not preserved: %v", a.Occupancy)
			}
		case 1:
			genCount++
			if math.Abs(a.Occupancy-0.75) > 1e-12 {
				t.Errorf("occupancy not preserved: %v", a.Occupancy)
			}
		default:
			t.Errorf("unexpected SourceSite %d", a.SourceSite)
		}
	}
	if invCount != 2 || genCount != 4 {
		t.Fatalf("invCount=%d genCount=%d, want 2 and 4", invCount, genCount)
	}
}

func TestParseCIFCartesianUncertaintyAndTypes(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/cartesian-uncertainty.cif")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Atoms) != 3 || s.Cell == nil {
		t.Fatalf("expected 3 atoms and cell, got %+v", s)
	}
	if math.Abs(s.Cell.A[0]-6.1234) > 1e-12 {
		t.Errorf("cell a uncertainty not stripped: %v", s.Cell.A)
	}
	wantTypes := []chem.Element{chem.ElementFe, chem.ElementO, chem.ElementC}
	wantCart := []chem.Vec3{{0.5, 1, 2}, {2, 3, 4}, {1, 1, 1}}
	for i, a := range s.Atoms {
		if a.Element != wantTypes[i] {
			t.Errorf("atom %d type = %v, want %v", i, a.Element, wantTypes[i])
		}
		if dist(a.Position, wantCart[i]) > 1e-9 {
			t.Errorf("atom %d Position = %v, want near %v", i, a.Position, wantCart[i])
		}
	}
	if s.Atoms[0].OccupancyKnown || s.Atoms[1].OccupancyKnown {
		t.Error("missing . and ? occupancy must set OccupancyKnown=false")
	}
	if !s.Atoms[2].OccupancyKnown || s.Atoms[2].Occupancy != 0.5 {
		t.Error("known occupancy 0.5 lost")
	}
}

const baseP21Ops = `loop_
_space_group_symop_operation_xyz
'x,y,z'
'-x,y+1/2,-z+1/2'
'-x,-y,-z'
'x,-y+1/2,z+1/2'
`

func TestParseCIFFeaturesTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      string
		wantN   int
		checkFn func(*testing.T, *chem.Structure)
	}{
		{
			name: "quoted values with hashes quotes and comments",
			in: minimalCIFHeader +
				"_space_group_name_H-M_alt 'P 1 # not a comment'\n" +
				"_audit_creation_method \"He said \"ok\"\" # double-quoted or quote handling\n" +
				"_note unquoted#value # real comment\n" +
				atomLoopHeader + "C1 C 0 0 0 1\n",
			wantN: 1,
		},
		{
			name: "embedded single quote inside single quotes",
			in: minimalCIFHeader +
				"_chem_comp_name 'can't break'\n" +
				atomLoopHeader + "'C#1' C 0.1 0.2 0.3 .\n",
			wantN: 1,
			checkFn: func(t *testing.T, s *chem.Structure) {
				if s.Atoms[0].Label != "C#1" || s.Atoms[0].OccupancyKnown {
					t.Fatalf("label/missing occ wrong: %+v", s.Atoms[0])
				}
			},
		},
		{
			name: "semicolon multiline text field",
			in: minimalCIFHeader +
				"_pdbx_description\n;\nline one with 'quotes' and # hash\n  _cell_length_a 999 loop_\n;\n" +
				"_space_group_symop_operation_xyz 'x,y,z'\n" +
				atomLoopHeader + "C1 C 0.1 0.2 0.3 1.0\n",
			wantN: 1,
		},
		{
			name:  "case insensitive tags and keywords and arbitrary loop column order",
			in:    strings.ToUpper(minimalCIFHeader) + "LOOP_\n_atom_site_fract_z\n_atom_site_occupancy\n_ATOM_SITE_LABEL\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_type_symbol\n0.3 0.5 C1 0.1 0.2 C\n",
			wantN: 1,
			checkFn: func(t *testing.T, s *chem.Structure) {
				a := s.Atoms[0]
				if a.Label != "C1" || a.Element != chem.ElementC || math.Abs(a.Fractional[0]-0.1) > 1e-12 || math.Abs(a.Fractional[2]-0.3) > 1e-12 || math.Abs(a.Occupancy-0.5) > 1e-12 {
					t.Fatalf("column mapping wrong: %+v", a)
				}
			},
		},
		{
			name:  "label element fallback for alpha carbon and chlorine",
			in:    minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\nCA1 0 0 0\nCl2 0.1 0.1 0.1\n",
			wantN: 2,
			checkFn: func(t *testing.T, s *chem.Structure) {
				if s.Atoms[0].Element != chem.ElementC || s.Atoms[1].Element != chem.ElementCl {
					t.Fatalf("label fallback wrong: %v %v", s.Atoms[0].Element, s.Atoms[1].Element)
				}
			},
		},
		{
			name:  "no symmetry tags implies identity with zero SymmetryOperation",
			in:    minimalCIFHeader + atomLoopHeader + "C1 C 1.2 -0.1 0.5 1.0\n",
			wantN: 1,
			checkFn: func(t *testing.T, s *chem.Structure) {
				a := s.Atoms[0]
				if a.SymmetryOperation != 0 {
					t.Errorf("implicit identity should have SymmetryOperation 0, got %d", a.SymmetryOperation)
				}
				if math.Abs(a.Fractional[0]-0.2) > 1e-12 || math.Abs(a.Fractional[1]-0.9) > 1e-12 || math.Abs(a.Fractional[2]-0.5) > 1e-12 {
					t.Errorf("fractional wrap wrong: %v", a.Fractional)
				}
			},
		},
		{
			name: "rational symmetry operation on single scalar atom",
			in: minimalCIFHeader +
				"_space_group_symop_operation_xyz '2/3*x + 1/3, -y+0.5, z'\n" +
				"_atom_site_label O1\n_atom_site_fract_x 0.25\n_atom_site_fract_y 0.5\n_atom_site_fract_z 0.75\n",
			wantN: 1,
			checkFn: func(t *testing.T, s *chem.Structure) {
				want := chem.Fractional{0.5, 0, 0.75}
				for k := 0; k < 3; k++ {
					if math.Abs(s.Atoms[0].Fractional[k]-want[k]) > 1e-12 {
						t.Fatalf("rational symop result = %v, want %v", s.Atoms[0].Fractional, want)
					}
				}
			},
		},
		{
			name: "scalar single atom Cartesian",
			in: minimalCIFHeader +
				"_atom_site_type_symbol C\n_atom_site_Cartn_x 1\n_atom_site_Cartn_y 2\n_atom_site_Cartn_z 3\n",
			wantN: 1,
			checkFn: func(t *testing.T, s *chem.Structure) {
				if s.Atoms[0].Label != "C" || s.Atoms[0].Element != chem.ElementC || dist(s.Atoms[0].Position, chem.Vec3{1, 2, 3}) > 1e-10 {
					t.Fatalf("scalar cart atom wrong: %+v", s.Atoms[0])
				}
			},
		},
		{
			name: "same position from distinct source sites is not merged",
			in: minimalCIFHeader + baseP21Ops + atomLoopHeader +
				"C0 C 0 0 0 1\nD0 C 0 0 0 1\n",
			wantN: 4, // each site has 2 unique images under P21/c, and cross-site positions stay distinct
		},
		{
			name:  "unrelated loops streamed and ignored and stop_ accepted",
			in:    minimalCIFHeader + "loop_\n_diffrn_refln_index_h\n_diffrn_refln_index_k\n1 2\n3 4\nstop_\n" + atomLoopHeader + "C1 C 0 0 0 1\nstop_\n",
			wantN: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, chem.Limits{})
			if err != nil {
				t.Fatalf("ParseCIF error: %v", err)
			}
			if len(s.Atoms) != tc.wantN {
				t.Fatalf("got %d atoms, want %d", len(s.Atoms), tc.wantN)
			}
			if tc.checkFn != nil {
				tc.checkFn(t, s)
			}
		})
	}
}

func TestParseCIRErrorsTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		limits    chem.Limits
		wantLimit string // non-empty checks LimitError resource prefix
	}{
		{"empty input", "", chem.Limits{}, ""},
		{"missing data header", "_cell_length_a 5\n", chem.Limits{}, ""},
		{"bare value before data", "hello\n", chem.Limits{}, ""},
		{"multiple data blocks", minimalCIFHeader + "data_second\n", chem.Limits{}, ""},
		{"global_ rejected", "global_\n" + minimalCIFHeader, chem.Limits{}, ""},
		{"save_ rejected", minimalCIFHeader + "save_foo\n", chem.Limits{}, ""},
		{"stray stop_", minimalCIFHeader + "stop_\n", chem.Limits{}, ""},
		{"stray value", minimalCIFHeader + "loose_value\n", chem.Limits{}, ""},
		{"duplicate scalar tag", minimalCIFHeader + "_cell_length_a 6\n", chem.Limits{}, ""},
		{"duplicate tag scalar then loop", minimalCIFHeader + "loop_\n_cell_length_b\n7\n", chem.Limits{}, ""},
		{"tag followed by tag", minimalCIFHeader + "_foo _bar 1\n", chem.Limits{}, ""},
		{"tag at EOF", minimalCIFHeader + "_foo\n", chem.Limits{}, ""},
		{"loop without tags", minimalCIFHeader + "loop_\n1 2\n", chem.Limits{}, ""},
		{"loop duplicate column", minimalCIFHeader + "loop_\n_a\n_a\n1 2\n", chem.Limits{}, ""},
		{"loop incomplete row", minimalCIFHeader + "loop_\n_a\n_b\n1 2\n3\n", chem.Limits{}, ""},
		{"loop stop_ mid-row", minimalCIFHeader + "loop_\n_a\n_b\n1 stop_\n", chem.Limits{}, ""},
		{"unterminated quote", minimalCIFHeader + "_foo 'abc\n", chem.Limits{}, ""},
		{"multiline single quote", minimalCIFHeader + "_foo 'abc\ndef'\n", chem.Limits{}, ""},
		{"quote followed by non-space unclosed", minimalCIFHeader + "_foo 'abc'def\n", chem.Limits{}, ""},
		{"unterminated semicolon text", minimalCIFHeader + "_foo ;\ntext\n", chem.Limits{}, ""},
		{"characters after closing semicolon", minimalCIFHeader + "_foo ;\ntext\n;bad\n", chem.Limits{}, ""},
		{"missing cell tag", "_cell_length_a 5\n", chem.Limits{}, ""},
		{"missing cell value dot", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a .", 1), chem.Limits{}, ""},
		{"NaN cell value", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a NaN", 1), chem.Limits{}, ""},
		{"Inf cell value", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a Inf", 1), chem.Limits{}, ""},
		{"overflow exponent", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a 1e999", 1), chem.Limits{}, ""},
		{"negative cell length", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a -5", 1), chem.Limits{}, ""},
		{"angle 180", strings.Replace(minimalCIFHeader, "_cell_angle_gamma 90", "_cell_angle_gamma 180", 1), chem.Limits{}, ""},
		{"flat cell angles", "data_flat\n_cell_length_a 5\n_cell_length_b 5\n_cell_length_c 5\n_cell_angle_alpha 10\n_cell_angle_beta 10\n_cell_angle_gamma 170\n_atom_site_label C1\n_atom_site_fract_x 0\n_atom_site_fract_y 0\n_atom_site_fract_z 0\n", chem.Limits{}, ""},
		{"bad uncertainty letters", strings.Replace(minimalCIFHeader, "_cell_length_a 5", "_cell_length_a 5.1(abc)", 1), chem.Limits{}, ""},
		{"incomplete fract tags", minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_fract_x\nC1 0\n", chem.Limits{}, ""},
		{"no label or type", minimalCIFHeader + "loop_\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n0 0 0\n", chem.Limits{}, ""},
		{"both label and type missing", minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_type_symbol\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n. ? 0 0 0\n", chem.Limits{}, ""},
		{"missing coord dot", minimalCIFHeader + atomLoopHeader + "C1 C . 0 0 1\n", chem.Limits{}, ""},
		{"coord NaN", minimalCIFHeader + atomLoopHeader + "C1 C NaN 0 0 1\n", chem.Limits{}, ""},
		{"occupancy above 1", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1.5\n", chem.Limits{}, ""},
		{"occupancy negative", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 -0.1\n", chem.Limits{}, ""},
		{"quoted dot occupancy is literal", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 '.'\n", chem.Limits{}, ""},
		{"empty atom loop", minimalCIFHeader + atomLoopHeader, chem.Limits{}, ""},
		{"empty atom loop missing cols", minimalCIFHeader + "loop_\n_atom_site_label\n", chem.Limits{}, ""},
		{"atom loop mixed with scalar atom tag", minimalCIFHeader + "_atom_site_occupancy 1.0\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"symop too few components", minimalCIFHeader + "_space_group_symop_operation_xyz 'x,y'\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"symop singular matrix", minimalCIFHeader + "_space_group_symop_operation_xyz 'x,x,z'\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"symop zero denominator", minimalCIFHeader + "_space_group_symop_operation_xyz '1/0*x,y,z'\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"symop bad variable", minimalCIFHeader + "_space_group_symop_operation_xyz 'q,y,z'\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"symop missing in loop", minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n?\n" + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{}, ""},
		{"MaxSymmetryOperations exceeded", minimalCIFHeader + baseP21Ops + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{MaxSymmetryOperations: 3}, "MaxSymmetryOperations"},
		{"MaxAtoms exceeded by expansion", minimalCIFHeader + baseP21Ops + atomLoopHeader + "C1 C 0.2 0.3 0.4 1\n", chem.Limits{MaxAtoms: 3}, "MaxAtoms"},
		{"MaxAtoms limits source sites too", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\nC2 C 0.1 0 0 1\nC3 C 0.2 0 0 1\n", chem.Limits{MaxAtoms: 2}, "MaxAtoms"},
		{"MaxCellInstances exceeded", minimalCIFHeader + baseP21Ops + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{MaxCellInstances: 3}, "MaxCellInstances"},
		{"MaxBytes exceeded", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{MaxBytes: 30}, "MaxBytes"},
		{"negative limit", minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n", chem.Limits{MaxBonds: -2}, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, tc.limits)
			if err == nil {
				t.Fatalf("expected error, got structure with %d atoms", len(s.Atoms))
			}
			if s != nil {
				t.Fatal("expected nil structure on error")
			}
			if tc.wantLimit != "" {
				var le *chem.LimitError
				if !errors.As(err, &le) {
					t.Fatalf("expected LimitError, got %T %v", err, err)
				}
				if !strings.HasPrefix(le.Resource, tc.wantLimit) {
					t.Fatalf("LimitError resource = %q, want prefix %q", le.Resource, tc.wantLimit)
				}
				return
			}
			if tc.name == "negative limit" {
				return
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected ParseError, got %T %v", err, err)
			}
			if pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("expected positive line/column, got %+v", pe)
			}
		})
	}
}

func TestParseCIFSpecialPositionTightAtomLimit(t *testing.T) {
	t.Parallel()
	// A special position with 2 distinct images out of 4 raw symmetry instances
	// succeeds with MaxAtoms=2 because deduplication precedes the atom limit check.
	s, err := parseCIFString(t, minimalCIFHeader+baseP21Ops+atomLoopHeader+"C1 C 0 0 0 1\n", chem.Limits{MaxAtoms: 2, MaxCellInstances: 4})
	if err != nil || len(s.Atoms) != 2 {
		t.Fatalf("expected 2 special-position atoms under tight budget, got %v, err=%v", s, err)
	}
}

func TestParseCIFContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := chem.ParseCIF(ctx, strings.NewReader(minimalCIFHeader+atomLoopHeader+"C1 C 0 0 0 1\n"), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	var b strings.Builder
	b.WriteString(minimalCIFHeader + atomLoopHeader)
	for i := 0; i < 500; i++ {
		b.WriteString("C1 C 0.1 0.2 0.3 1\n")
	}
	cc := &cancelOnReadContext{Context: context.Background(), cancelAfter: 40}
	_, err = chem.ParseCIF(cc, strings.NewReader(b.String()), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected mid-parse context.Canceled, got %v", err)
	}
}
