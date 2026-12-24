package chem_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func checkQEFuzzStructure(t *testing.T, s *chem.Structure, maxAtoms int) {
	t.Helper()
	if s == nil || s.Cell == nil {
		t.Fatal("successful QE parse must return non-nil structure and cell")
	}
	if len(s.Atoms) == 0 || len(s.Atoms) > maxAtoms {
		t.Fatalf("unexpected atom count %d", len(s.Atoms))
	}
	if s.Cell.Periodic != [3]bool{true, true, true} {
		t.Fatalf("expected periodic cell, got %+v", s.Cell.Periodic)
	}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected identity at %d: %+v", i, a)
		}
		if !a.HasFractional || a.OccupancyKnown {
			t.Fatalf("unexpected fractional/occupancy flags at %d", i)
		}
		for _, v := range a.Position {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("non-finite Position")
			}
		}
		for _, v := range a.Fractional {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("non-finite Fractional")
			}
		}
		back := s.Cell.FractionalToCartesian(a.Fractional)
		if dist(back, a.Position) > 1e-8*math.Max(1, dist(a.Position, chem.Vec3{})) {
			t.Fatalf("fractional/cartesian mismatch: %v vs %v", back, a.Position)
		}
	}
}

func FuzzParseQE(f *testing.F) {
	for _, s := range []string{
		"&SYSTEM ibrav=2, celldm(1)=10.2, nat=2, ntyp=1 /\nATOMIC_SPECIES\n Si 28 Si.UPF\nATOMIC_POSITIONS (crystal)\n Si 0 0 0\n Si 1/4 1/4 1/4\n",
		"&CONTROL calculation='relax', prefix='a/b' /\n&SYSTEM ibrav=0, nat=1, ntyp=1 /\nCELL_PARAMETERS (angstrom)\n 5 0 0\n 0 5 0\n 0 0 5\nATOMIC_SPECIES\n C 12 C.UPF\nATOMIC_POSITIONS (alat)\n C 1/3 3^(-1/2) 0.5\n",
		"&SYSTEM ibrav=14, A=5, B=6, C=7, cosAB=0.1, cosAC=0.2, cosBC=-0.1, nat=1, ntyp=1 &END\nATOMIC_SPECIES\n Fe 55.8 Fe.UPF\nATOMIC_POSITIONS (bohr)\n Fe 0.1d0 0.2 -0.3\n",
		"&SYSTEM ibrav=-13, celldm(1)=9, celldm(2)=1.3, celldm(3)=1.1, celldm(5)=0.2, nat=1, ntyp=1 /\nATOMIC_SPECIES\n O 16 O.UPF\nATOMIC_POSITIONS\n O 0.1 0.2 0.3 1 0 1\n",
		"&SYSTEM ibrav=0, nat=1, ntyp=1 /\nCELL_PARAMETERS\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_SPECIES\n H 1 H.UPF\nATOMIC_POSITIONS (bohr)\n H 0 0 0\n",
		"not a namelist or card\n",
		"&SYSTEM nAt=1 ntYp=1/\nATOMIC_SPECIES\nSi 0 0\nATOMIC_POSITIONS\nSi\t. 0 0",
		"&SYSTEM ibrav=0, nat=2, ntyp=1 /\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		ctx := context.Background()
		s, err := chem.ParseQE(ctx, strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000})
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure returned with error")
			}
			var pe *chem.ParseError
			var le *chem.LimitError
			if !errors.As(err, &pe) && !errors.As(err, &le) {
				t.Fatalf("unexpected error type %T: %v", err, err)
			}
			return
		}
		checkQEFuzzStructure(t, s, 2000)
	})
}

func FuzzParseQEOutput(f *testing.F) {
	for _, s := range []string{
		`     lattice parameter (alat)  =      10.2000  a.u.
     number of atoms/cell      =             2
     crystal axes: (cart. coord. in units of alat)
               a(1) = (   1.000000,   0.000000,   0.000000 )
               a(2) = (   0.000000,   1.000000,   0.000000 )
               a(3) = (   0.000000,   0.000000,   1.000000 )
Begin final coordinates
ATOMIC_POSITIONS (crystal)
 Si   0.0000000000   0.0000000000   0.0000000000
 Si   0.2500000000   0.2500000000   0.2500000000
End final coordinates
Begin final coordinates
CELL_PARAMETERS (alat= 10.50000000)
 -0.5 0.0 0.5
 0.0 0.5 0.5
 -0.5 0.5 0.0
ATOMIC_POSITIONS (alat)
 Si 0.0 0.0 0.0 1 1 1
 Si 0.1 0.2 0.3 0 1 0
End final coordinates
`,
		"Begin final coordinates\nEnd final coordinates\n",
		"Begin final coordinates\nBegin final coordinates\n",
		"Begin final coordinates\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\n",
		"Begin final coordinates\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseQEOutput(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000})
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure returned with error")
			}
			var pe *chem.ParseError
			var le *chem.LimitError
			if !errors.As(err, &pe) && !errors.As(err, &le) {
				t.Fatalf("unexpected error type %T: %v", err, err)
			}
			return
		}
		checkQEFuzzStructure(t, s, 2000)
	})
}
