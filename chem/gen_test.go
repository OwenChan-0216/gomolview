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

func TestParseGENFractionalFixture(t *testing.T) {
	f, err := os.Open("testdata/gen-fractional.gen")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s, err := chem.ParseGEN(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseGEN fixture failed: %v", err)
	}
	if s.Cell == nil || s.Cell.Periodic != [3]bool{true, true, true} || len(s.Atoms) != 2 {
		t.Fatalf("unexpected periodic structure: %+v", s)
	}
	if s.Atoms[0].Element != chem.ElementSi || s.Atoms[1].Element != chem.ElementC ||
		s.Atoms[0].Label != "Si" || s.Atoms[1].Label != "C" {
		t.Fatalf("type table mapping wrong: %+v", s.Atoms)
	}
	genCloseVec(t, s.Atoms[1].Position, chem.Vec3{1, 1, 1}, 1e-12)
	if !s.Atoms[1].HasFractional || s.Atoms[1].ID != 1 || s.Atoms[1].SourceSite != 1 {
		t.Fatalf("fractional flag or ID missing: %+v", s.Atoms[1])
	}
	if len(s.Diagnostics) != 0 {
		t.Fatalf("zero origin should produce no diagnostic: %+v", s.Diagnostics)
	}
}

func TestParseGENClusterAndSupercellModes(t *testing.T) {
	t.Run("C Cartesian D exponents and serials", func(t *testing.T) {
		input := "# heading\n2 c\n# types\nC cl\n\n10 1 1D0 -2.5 3.0\n-4 2 0.1 0.2 0.3\n# end\n"
		s, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatalf("C GEN failed: %v", err)
		}
		if s.Cell != nil || s.Atoms[0].HasFractional || s.Atoms[1].Element != chem.ElementCl {
			t.Fatalf("unexpected C mode structure: %+v", s)
		}
		if s.Atoms[1].Label != "cl" {
			t.Fatalf("Label should preserve table token, got %q", s.Atoms[1].Label)
		}
		genCloseVec(t, s.Atoms[0].Position, chem.Vec3{1, -2.5, 3}, 1e-12)
	})

	t.Run("S nonzero origin ignored with diagnostic", func(t *testing.T) {
		input := "2 S\nO H\n7 1 1.0 2.0 3.0\n8 2 4.0 5.0 6.0\n1 2 3\n2 0 0\n0 4 0\n0 0 5\n"
		s, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		genCloseVec(t, s.Atoms[0].Position, chem.Vec3{1, 2, 3}, 1e-12)
		got := s.Cell.FractionalToCartesian(s.Atoms[0].Fractional)
		genCloseVec(t, got, s.Atoms[0].Position, 1e-12)
		if len(s.Diagnostics) != 1 || s.Diagnostics[0].Kind != chem.DiagnosticCoordinateOrigin {
			t.Fatalf("expected non-zero origin diagnostic, got %+v", s.Diagnostics)
		}
	})

	t.Run("zero atom C", func(t *testing.T) {
		s, err := chem.ParseGEN(context.Background(), strings.NewReader("0 C\nC H\n"), chem.Limits{})
		if err != nil || len(s.Atoms) != 0 || s.Cell != nil {
			t.Fatalf("zero atom C GEN failed: %+v %v", s, err)
		}
	})
}

func TestParseGENNegativeCases(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"comment only", "# only\n"},
		{"helical upper", "1 H\nC\n1 1 0 0 0\n0 0 0\n1 0 0\n"},
		{"helical lower", "1 h\nC\n"},
		{"unknown mode", "1 X\nC\n"},
		{"header extra", "1 C extra\nC\n"},
		{"header one field", "1\nC\n"},
		{"negative count", "-1 C\nC\n"},
		{"float count", "1.5 C\nC\n"},
		{"empty species table", "1 C\n# none\n"},
		{"unknown species", "1 C\nXx\n1 1 0 0 0\n"},
		{"duplicate species case", "2 C\nC c\n1 1 0 0 0\n"},
		{"type index zero", "1 C\nC\n1 0 0 0 0\n"},
		{"type index negative", "1 C\nC\n1 -1 0 0 0\n"},
		{"type index past end", "1 C\nC\n1 2 0 0 0\n"},
		{"bad serial", "1 C\nC\nx 1 0 0 0\n"},
		{"float serial", "1 C\nC\n1.0 1 0 0 0\n"},
		{"short atom row", "1 C\nC\n1 1 0 0\n"},
		{"extra atom field", "1 C\nC\n1 1 0 0 0 extra\n"},
		{"nan coordinate", "1 C\nC\n1 1 NaN 0 0\n"},
		{"inf coordinate", "1 C\nC\n1 1 Inf 0 0\n"},
		{"hex coordinate", "1 C\nC\n1 1 0x1 0 0\n"},
		{"missing origin", "1 S\nC\n1 1 0 0 0\n"},
		{"short origin", "1 S\nC\n1 1 0 0 0\n0 0\n"},
		{"bad origin", "1 S\nC\n1 1 0 0 0\n0 x 0\n"},
		{"missing lattice row", "1 F\nC\n1 1 0 0 0\n0 0 0\n1 0 0\n0 1 0\n"},
		{"degenerate lattice", "1 F\nC\n1 1 0 0 0\n0 0 0\n1 0 0\n2 0 0\n0 0 1\n"},
		{"trailing extra row", "1 C\nC\n1 1 0 0 0\nextra\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParseGEN(context.Background(), strings.NewReader(tc.input), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected nil structure and error, got %+v, %v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Format != "GEN" {
				t.Fatalf("expected GEN ParseError, got %T: %v", err, err)
			}
		})
	}
}

func TestParseGENLimitsAndContext(t *testing.T) {
	input := "2 C\nC O\n1 1 0 0 0\n2 2 1 2 3\n"
	if _, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{MaxAtoms: 1}); err == nil {
		t.Fatal("expected MaxAtoms LimitError")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Limit != 1 {
			t.Fatalf("unexpected LimitError: %v", err)
		}
	}
	if _, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 5}); err == nil {
		t.Fatal("expected MaxBytes LimitError")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("unexpected MaxBytes error: %v", err)
		}
	}
	if _, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{MaxSymmetryOperations: -1}); err == nil {
		t.Fatal("expected negative limits rejection")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseGEN(ctx, strings.NewReader(input), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	var nilCtx context.Context
	if _, err := chem.ParseGEN(nilCtx, strings.NewReader(input), chem.Limits{}); err == nil {
		t.Fatal("expected nil context error")
	}
	if _, err := chem.ParseGEN(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("expected nil reader error")
	}

	commentLines := strings.Repeat("#"+strings.Repeat("a", 1000)+"\n", 1100)
	if _, err := chem.ParseGEN(context.Background(), strings.NewReader(commentLines+"1 C\nC\n1 1 0 0 0\n"), chem.Limits{MaxBytes: 1 << 20}); err == nil {
		t.Fatal("expected MaxBytes LimitError while skipping comments")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError on comment flood, got %v", err)
		}
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	gr := &genCancelReader{cancel: cancel2}
	if _, err := chem.ParseGEN(ctx2, gr, chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation while skipping comments, got %v", err)
	}
}

type genCancelReader struct {
	cancel context.CancelFunc
	reads  int
}

func (r *genCancelReader) Read(p []byte) (int, error) {
	r.reads++
	if r.reads >= 3 {
		r.cancel()
	}
	copy(p, "#c\n")
	return 3, nil
}

func FuzzParseGEN(f *testing.F) {
	if data, err := os.ReadFile("testdata/gen-fractional.gen"); err == nil {
		f.Add(string(data))
	}
	for _, s := range []string{
		"2 C\nC O\n1 1 0 0 0\n2 2 1 2 3\n",
		"2 S\nC O\n1 1 0 0 0\n2 2 1 2 3\n0 0 0\n5 0 0\n0 5 0\n0 0 5\n",
		"2 F\nC O\n1 1 -0.5 0.5 1.5\n2 2 1 0.25 0.75\n1 2 3\n5 0 0\n0 5 0\n0 0 5\n",
		"0 C\nH\n# end\n",
		"3 h\nC\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseGEN(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000})
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if len(s.Atoms) > 2000 || len(s.Bonds) != 0 {
			t.Fatal("limits violated")
		}
		if s.Cell == nil {
			for _, a := range s.Atoms {
				if a.HasFractional {
					t.Fatal("cluster atom has fractional flag without cell")
				}
			}
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.Element == chem.ElementUnknown {
				t.Fatalf("bad identity or element: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			if a.HasFractional {
				got := s.Cell.FractionalToCartesian(a.Fractional)
				scale := math.Max(1, genVecNorm(a.Position))
				if poscarDiffNorm(got, a.Position) > 1e-8*scale {
					t.Fatalf("fractional/cartesian mismatch: %v vs %v", got, a.Position)
				}
			}
		}
	})
}

func genCloseVec(t *testing.T, got, want chem.Vec3, tol float64) {
	t.Helper()
	if poscarDiffNorm(got, want) > tol {
		t.Fatalf("vector %v != %v (tol %g)", got, want, tol)
	}
}

func genVecNorm(v chem.Vec3) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}
