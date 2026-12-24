package chem_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

const crystalXSF = `# ZnS primitive cell in Angstroms
CRYSTAL
PRIMVEC
0 2.71 2.71
2.71 0 2.71
2.71 2.71 0
CONVVEC
5.42 0 0
0 5.42 0
0 0 5.42
PRIMCOORD
2 1
16 0.0 0.0 0.0 0.01 0.02 0.03
Zn 1.355 1.355 1.355
`

func TestParseXSFAtomsMolecular(t *testing.T) {
	in := "# molecular water\n\nATOMS\n8 0 0 0 -0.05 0 0.03\n1 0 0 0.95\nH 0 0 -0.95\n"
	s, err := chem.ParseXSF(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseXSF ATOMS failed: %v", err)
	}
	if s.Cell != nil || len(s.Atoms) != 3 || s.Bonds != nil {
		t.Fatalf("unexpected molecular structure: %+v", s)
	}
	wantElems := []chem.Element{chem.ElementO, chem.ElementH, chem.ElementH}
	for i, a := range s.Atoms {
		if a.Element != wantElems[i] || a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
			t.Fatalf("atom %d mismatch: %+v", i, a)
		}
		if a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected atom flags: %+v", a)
		}
	}
	if s.Atoms[0].Label != "8" || s.Atoms[2].Label != "H" {
		t.Fatalf("labels not preserved from source tokens: %q %q", s.Atoms[0].Label, s.Atoms[2].Label)
	}
}

func TestParseXSFAtomsStopsAtNextSection(t *testing.T) {
	in := "ATOMS\n6 0 0 0\n1 0 0 1\n\n# trailing atoms section\nATOMS\n1 0 0 0\n"
	s, err := chem.ParseXSF(context.Background(), strings.NewReader("ATOMS\n6 0 0 0\n1 0 0 1\n"), chem.Limits{})
	if err != nil {
		t.Fatalf("ATOMS at EOF failed: %v", err)
	}
	if len(s.Atoms) != 2 {
		t.Fatalf("expected 2 atoms, got %d", len(s.Atoms))
	}
	_, err = chem.ParseXSF(context.Background(), strings.NewReader(in), chem.Limits{})
	if err == nil {
		t.Fatal("duplicate ATOMS section accepted")
	}
}

func TestParseXSFCrystalPrimCoord(t *testing.T) {
	s, err := chem.ParseXSF(context.Background(), strings.NewReader(crystalXSF), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseXSF CRYSTAL failed: %v", err)
	}
	if s.Cell == nil || s.Cell.Periodic != [3]bool{true, true, true} {
		t.Fatalf("expected fully periodic cell: %+v", s.Cell)
	}
	wantA, wantB, wantC := chem.Vec3{0, 2.71, 2.71}, chem.Vec3{2.71, 0, 2.71}, chem.Vec3{2.71, 2.71, 0}
	if dist3(s.Cell.A, wantA) > 1e-12 || dist3(s.Cell.B, wantB) > 1e-12 || dist3(s.Cell.C, wantC) > 1e-12 {
		t.Fatalf("PRIMVEC rows not used as lattice vectors: %+v", *s.Cell)
	}
	if len(s.Atoms) != 2 {
		t.Fatalf("expected 2 atoms, got %d", len(s.Atoms))
	}
	a1 := s.Atoms[1]
	if a1.Element != chem.ElementZn || a1.Position != (chem.Vec3{1.355, 1.355, 1.355}) {
		t.Fatalf("Angstrom coordinate altered: %+v", a1)
	}
	if !a1.HasFractional {
		t.Fatal("HasFractional false for CRYSTAL")
	}
	wantFrac, err := s.Cell.CartesianToFractional(a1.Position)
	if err != nil {
		t.Fatal(err)
	}
	for k := range 3 {
		if math.Abs(a1.Fractional[k]-wantFrac[k]) > 1e-12 {
			t.Fatalf("fractional mismatch: %v vs %v", a1.Fractional, wantFrac)
		}
	}
}

func TestParseXSFPRIMCOORDOrderAndFortranExponent(t *testing.T) {
	in := "CRYSTAL\nPRIMCOORD\n1 1\nSi 1.0D+00 0.5d-1 -2e-3\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\n"
	s, err := chem.ParseXSF(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("PRIMCOORD before PRIMVEC or D exponent failed: %v", err)
	}
	if s.Atoms[0].Position != (chem.Vec3{1, 0.05, -0.002}) || s.Atoms[0].Element != chem.ElementSi {
		t.Fatalf("unexpected parsed atom: %+v", s.Atoms[0])
	}
}

func TestParseXSFDatagridsSkipped(t *testing.T) {
	dg2 := `BEGIN_BLOCK_DATAGRID_2D
my_grid_block
BEGIN_DATAGRID_2D_grid_one
2 2
0 0 0
1 0 0
0 1 0
0.0 1.0
2.0 3.0
END_DATAGRID_2D
END_BLOCK_DATAGRID_2D
`
	dg3 := `BEGIN_BLOCK_DATAGRID_3D
chg
BEGIN_DATAGRID_3D_chg
2 2 2
0 0 0
5 0 0
0 5 0
0 0 5
1 2 3 4
5 6 7 8
END_DATAGRID_3D
END_BLOCK_DATAGRID_3D
`
	standalone := "BEGIN_DATAGRID_3D_raw\n999 888\nwhatever is inside\nEND_DATAGRID_3D\n"
	in := dg2 + crystalXSF + dg3 + standalone
	s, err := chem.ParseXSF(context.Background(), strings.NewReader(in), chem.Limits{MaxBytes: 64 << 10})
	if err != nil {
		t.Fatalf("XSF with datagrids failed: %v", err)
	}
	if len(s.Atoms) != 2 {
		t.Fatalf("expected 2 crystal atoms, got %d", len(s.Atoms))
	}

	// ATOMS section followed by datagrid and END.
	in2 := "ATOMS\n6 0 0 0\n" + dg3 + "END\n" + strings.Repeat("ignored after END\n", 20)
	s2, err := chem.ParseXSF(context.Background(), strings.NewReader(in2), chem.Limits{MaxBytes: 64 << 10})
	if err != nil || len(s2.Atoms) != 1 || s2.Cell != nil {
		t.Fatalf("ATOMS with trailing datagrid failed: s=%+v err=%v", s2, err)
	}
}

func TestParseXSFErrorsAndLimits(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"empty", "# only comments\n"},
		{"animated header", "ANIMSTEPS 2\n" + crystalXSF},
		{"animated ATOMS index", "ATOMS 1\n6 0 0 0\n"},
		{"animated PRIMVEC index", "CRYSTAL\nPRIMVEC 1\n5 0 0\n0 5 0\n0 0 5\n"},
		{"animated PRIMCOORD index", "CRYSTAL\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\nPRIMCOORD 1\n1 1\n1 0 0 0\n"},
		{"wrong coord flag", "CRYSTAL\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\nPRIMCOORD\n1 2\n1 0 0 0\n"},
		{"missing primvec", "CRYSTAL\nPRIMCOORD\n1 1\n1 0 0 0\n"},
		{"missing primcoord", "CRYSTAL\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\n"},
		{"convcoord unsupported", "CRYSTAL\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\nCONVCOORD\n"},
		{"slab unsupported", "SLAB\nPRIMVEC\n"},
		{"molecule unsupported", "MOLECULE\n"},
		{"bad atom number zero", "ATOMS\n0 0 0 0\n"},
		{"bad atom number 119", "ATOMS\n119 0 0 0\n"},
		{"bad atom symbol", "ATOMS\nQ 0 0 0\n"},
		{"nan coordinate", "ATOMS\nC NaN 0 0\n"},
		{"hex coordinate", "ATOMS\nC 0x1p2 0 0\n"},
		{"bad force", "ATOMS\nC 0 0 0 0 Inf 0\n"},
		{"five fields", "ATOMS\nC 0 0 0 0\n"},
		{"degenerate primvec", "CRYSTAL\nPRIMVEC\n1 0 0\n2 0 0\n0 0 1\nPRIMCOORD\n0 1\n"},
		{"truncated primvec", "CRYSTAL\nPRIMVEC\n1 0 0\n0 1 0\n"},
		{"truncated primcoord", "CRYSTAL\nPRIMVEC\n5 0 0\n0 5 0\n0 0 5\nPRIMCOORD\n2 1\n1 0 0 0\n"},
		{"unterminated datagrid block", "BEGIN_BLOCK_DATAGRID_3D\nx\n1 2 3\n"},
		{"mismatched datagrid end", "BEGIN_BLOCK_DATAGRID_2D\nx\nEND_BLOCK_DATAGRID_3D\n"},
		{"primvec outside crystal", "PRIMVEC\n5 0 0\n0 5 0\n0 0 5\n"},
		{"unknown keyword", "FOO\n1 2 3\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParseXSF(context.Background(), strings.NewReader(tc.in), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected error with nil structure, got s=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *chem.ParseError, got %T: %v", err, err)
			}
			if pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("non-positive location: %+v", pe)
			}
		})
	}

	var le *chem.LimitError
	_, err := chem.ParseXSF(context.Background(), strings.NewReader("ATOMS\nC 0 0 0\nO 1 1 1\n"), chem.Limits{MaxAtoms: 1})
	if !errors.As(err, &le) {
		t.Fatalf("ATOMS MaxAtoms not enforced: %v", err)
	}
	_, err = chem.ParseXSF(context.Background(), strings.NewReader(crystalXSF), chem.Limits{MaxAtoms: 1})
	if !errors.As(err, &le) {
		t.Fatalf("PRIMCOORD MaxAtoms not enforced: %v", err)
	}
	bigGrid := "BEGIN_BLOCK_DATAGRID_3D\n" + strings.Repeat(strings.Repeat("1.0 ", 100)+"\n", 2000) + "END_BLOCK_DATAGRID_3D\n"
	_, err = chem.ParseXSF(context.Background(), strings.NewReader(bigGrid+"ATOMS\nC 0 0 0\n"), chem.Limits{MaxBytes: 4096})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("MaxBytes inside skipped datagrid not enforced: %v", err)
	}

	var nilCtx context.Context
	if _, err := chem.ParseXSF(nilCtx, strings.NewReader(crystalXSF), chem.Limits{}); err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := chem.ParseXSF(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := chem.ParseXSF(context.Background(), strings.NewReader(crystalXSF), chem.Limits{MaxBytes: -1}); err == nil {
		t.Fatal("negative limit accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseXSF(ctx, strings.NewReader(crystalXSF), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func FuzzParseXSF(f *testing.F) {
	for _, s := range []string{
		crystalXSF,
		"ATOMS\n6 0 0 0 0 0 0\nH 1 0 0\n",
		"BEGIN_BLOCK_DATAGRID_3D\nx\nBEGIN_DATAGRID_3D_y\n1 1 1\n0 0 0\n1 0 0\n0 1 0\n0 0 1\n0\nEND_DATAGRID_3D\nEND_BLOCK_DATAGRID_3D\nATOMS\nO 0 0 0\n",
		"CRYSTAL\nPRIMVEC\n5 0 0\n1 4 0\n0 1 3\nPRIMCOORD\n0 1\n",
		"ATOMS 1\n6 0 0 0\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 1000, MaxBonds: 1000}
		s, err := chem.ParseXSF(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if len(s.Atoms) > lim.MaxAtoms {
			t.Fatalf("MaxAtoms exceeded: %d", len(s.Atoms))
		}
		for i, a := range s.Atoms {
			if a.HasFractional != (s.Cell != nil) {
				t.Fatal("Cell/HasFractional mismatch")
			}
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatalf("non-dense atom identity: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			if s.Cell == nil && a.HasFractional {
				t.Fatal("HasFractional with nil cell")
			}
		}
	})
}
