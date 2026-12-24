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

func TestParsePOSCARFixtureSelectiveCartesian(t *testing.T) {
	f, err := os.Open("testdata/poscar-bn-sd.vasp")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	s, err := chem.ParsePOSCAR(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParsePOSCAR fixture failed: %v", err)
	}
	if s.Cell == nil || s.Cell.Periodic != [3]bool{true, true, true} {
		t.Fatalf("unexpected cell: %+v", s.Cell)
	}
	if len(s.Atoms) != 2 || len(s.Bonds) != 0 {
		t.Fatalf("unexpected atom/bond counts: %d/%d", len(s.Atoms), len(s.Bonds))
	}
	if s.Atoms[0].Element != chem.ElementB || s.Atoms[1].Element != chem.ElementN {
		t.Fatalf("unexpected elements: %v, %v", s.Atoms[0].Element, s.Atoms[1].Element)
	}
	poscarCloseVec(t, s.Cell.A, chem.Vec3{4, 0, 0}, 1e-12)
	poscarCloseVec(t, s.Cell.B, chem.Vec3{0, 4, 0}, 1e-12)
	poscarCloseVec(t, s.Atoms[0].Position, chem.Vec3{1, 0.5, 0}, 1e-12)
	poscarCloseVec(t, s.Atoms[1].Position, chem.Vec3{0.5, 1, 0.5}, 1e-12)
	if !s.Atoms[0].HasFractional || s.Atoms[0].ID != 0 || s.Atoms[1].SourceSite != 1 {
		t.Fatalf("atom metadata not preserved: %+v", s.Atoms)
	}
	poscarCloseVec(t, chem.Vec3(s.Atoms[0].Fractional), chem.Vec3{0.25, 0.125, 0}, 1e-12)
	if len(s.Diagnostics) != 1 || s.Diagnostics[0].Kind != chem.DiagnosticSelectiveDynamics || s.Diagnostics[0].Line != 8 {
		t.Fatalf("expected one Selective Dynamics diagnostic on line 8, got %+v", s.Diagnostics)
	}
}

func TestParsePOSCARDirectAndScalingModes(t *testing.T) {
	t.Run("direct unwrapped", func(t *testing.T) {
		input := "Si\n1\n4 0 0\n0 4 0\n0 0 4\nSi\n1\nDirect\n-0.25 1.25 0.5 label\n"
		s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Diagnostics) != 0 {
			t.Fatalf("unexpected diagnostics: %+v", s.Diagnostics)
		}
		poscarCloseVec(t, s.Atoms[0].Position, chem.Vec3{-1, 5, 2}, 1e-12)
		poscarCloseVec(t, chem.Vec3(s.Atoms[0].Fractional), chem.Vec3{-0.25, 1.25, 0.5}, 1e-12)
	})

	t.Run("negative volume with Cartesian positions", func(t *testing.T) {
		input := "scaled volume\n-48\n1 0 0\n0 2 0\n0 0 3\nC\n1\nCartesian\n0.5 1 1.5\n"
		s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		vol := s.Cell.A[0] * s.Cell.B[1] * s.Cell.C[2]
		if math.Abs(vol-48) > 1e-12 {
			t.Fatalf("target volume = %g, want 48", vol)
		}
		poscarCloseVec(t, s.Cell.A, chem.Vec3{2, 0, 0}, 1e-12)
		poscarCloseVec(t, s.Cell.B, chem.Vec3{0, 4, 0}, 1e-12)
		poscarCloseVec(t, s.Cell.C, chem.Vec3{0, 0, 6}, 1e-12)
		poscarCloseVec(t, s.Atoms[0].Position, chem.Vec3{1, 2, 3}, 1e-12)
	})

	t.Run("three component scaling", func(t *testing.T) {
		input := "components\n2 3 4\n1 1 1\n2 0 1\n0 3 1\nFe\n1\nCartesian\n1 2 3\n"
		s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		poscarCloseVec(t, s.Cell.A, chem.Vec3{2, 3, 4}, 1e-12)
		poscarCloseVec(t, s.Cell.B, chem.Vec3{4, 0, 4}, 1e-12)
		poscarCloseVec(t, s.Cell.C, chem.Vec3{0, 9, 4}, 1e-12)
		poscarCloseVec(t, s.Atoms[0].Position, chem.Vec3{2, 6, 12}, 1e-12)
	})

	t.Run("Kartesian and lowercase selective", func(t *testing.T) {
		input := "k\n1D0\n1 0 0\n0 1 0\n0 0 1\nC O\n0 1\nselective dynamics\nk\n1D-1 2 3 F T F\n"
		s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Atoms) != 1 || s.Atoms[0].Element != chem.ElementO {
			t.Fatalf("expected one oxygen atom, got %+v", s.Atoms)
		}
		poscarCloseVec(t, s.Atoms[0].Position, chem.Vec3{0.1, 2, 3}, 1e-12)
	})
}

func TestParsePOSCARNegativeCases(t *testing.T) {
	validPrefix := "c\n1\n4 0 0\n0 4 0\n0 0 4\nSi\n1\nDirect\n"
	cases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"missing comment", ""},
		{"short lattice", "c\n1\n1 0 0\n"},
		{"zero scale", "c\n0\n1 0 0\n0 1 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"},
		{"negative three scale", "c\n1 -2 1\n1 0 0\n0 1 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"},
		{"nan scale", "c\nNaN\n1 0 0\n0 1 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"},
		{"negative volume degenerate raw", "c\n-10\n1 0 0\n2 0 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"},
		{"degenerate scaled lattice", "c\n1\n1 0 0\n2 0 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"},
		{"vasp4 numeric species", "c\n1\n1 0 0\n0 1 0\n0 0 1\n2\nDirect\n0 0 0\n"},
		{"mixed numeric species", "c\n1\n1 0 0\n0 1 0\n0 0 1\n0 N\n1 0\nDirect\n0 0 0\n"},
		{"unknown species", "c\n1\n1 0 0\n0 1 0\n0 0 1\nXx\n1\nDirect\n0 0 0\n"},
		{"empty species", "c\n1\n1 0 0\n0 1 0\n0 0 1\n \n1\nDirect\n0 0 0\n"},
		{"mismatched counts", "c\n1\n1 0 0\n0 1 0\n0 0 1\nSi O\n1\nDirect\n0 0 0\n"},
		{"negative count", "c\n1\n1 0 0\n0 1 0\n0 0 1\nSi\n-1\nDirect\n"},
		{"fractional count", "c\n1\n1 0 0\n0 1 0\n0 0 1\nSi\n1.5\nDirect\n"},
		{"empty mode", validPrefix[:len(validPrefix)-len("Direct\n")] + "\n0 0 0\n"},
		{"bad mode", strings.Replace(validPrefix, "Direct", "Reciprocal", 1) + "0 0 0\n"},
		{"truncated rows", validPrefix},
		{"short row", strings.Replace(validPrefix, "Direct", "Direct\n0 0", 1) + "\n"},
		{"nan position", validPrefix + "NaN 0 0\n"},
		{"hex position", validPrefix + "0x1 0 0\n"},
		{"sd missing flags", "c\n1\n1 0 0\n0 1 0\n0 0 1\nSi\n1\nSelective\nDirect\n0 0 0 T F\n"},
		{"sd invalid flag", "c\n1\n1 0 0\n0 1 0\n0 0 1\nSi\n1\nSelective\nDirect\n0 0 0 T X T\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(tc.input), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected parse failure with nil structure, got %+v, %v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Format != "POSCAR" {
				t.Fatalf("expected POSCAR ParseError, got %T: %v", err, err)
			}
		})
	}
}

func TestParsePOSCARLimitsContextAndReaderErrors(t *testing.T) {
	input := "c\n1\n4 0 0\n0 4 0\n0 0 4\nSi O\n1 1\nDirect\n0 0 0\n0.5 0.5 0.5\n"
	if _, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{MaxAtoms: 1}); err == nil {
		t.Fatal("expected MaxAtoms LimitError")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
			t.Fatalf("got %T %v", err, err)
		}
	}
	if _, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 8}); err == nil {
		t.Fatal("expected MaxBytes LimitError")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("got %T %v", err, err)
		}
	}
	if _, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{MaxBonds: -1}); err == nil {
		t.Fatal("expected negative limit rejection")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParsePOSCAR(ctx, strings.NewReader(input), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	var nilCtx context.Context
	if _, err := chem.ParsePOSCAR(nilCtx, strings.NewReader(input), chem.Limits{}); err == nil {
		t.Fatal("expected nil context error")
	}
	if _, err := chem.ParsePOSCAR(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("expected nil reader error")
	}
	sentinel := errors.New("reader failure")
	if _, err := chem.ParsePOSCAR(context.Background(), errorReaderPoscar{sentinel}, chem.Limits{}); !errors.Is(err, sentinel) {
		t.Fatalf("expected reader error, got %v", err)
	}

	longLine := "c\n1\n" + strings.Repeat(" ", 1<<20) + "1\n0 0 0\n0 1 0\n0 0 1\nSi\n1\nDirect\n0 0 0\n"
	if _, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(longLine), chem.Limits{}); err == nil {
		t.Fatal("expected overlong line rejection")
	}

}

type errorReaderPoscar struct{ err error }

func (r errorReaderPoscar) Read([]byte) (int, error) { return 0, r.err }

type cancelAfterPoscar struct {
	cancel context.CancelFunc
	reader *strings.Reader
}

func (r *cancelAfterPoscar) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if r.cancel != nil {
		r.cancel()
	}
	return n, err
}

func TestParsePOSCARCancelMidStream(t *testing.T) {
	text := "c\n1\n4 0 0\n0 4 0\n0 0 4\nH\n4\nDirect\n" +
		"0.0 0.0 0.0\n0.1 0.2 0.3\n0.2 0.3 0.4\n0.3 0.4 0.5\n"
	ctx, cancel := context.WithCancel(context.Background())
	cr := &cancelAfterPoscar{reader: strings.NewReader(text), cancel: cancel}
	_, err := chem.ParsePOSCAR(ctx, cr, chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation mid-stream, got %v", err)
	}
}

func FuzzParsePOSCAR(f *testing.F) {
	if data, err := os.ReadFile("testdata/poscar-bn-sd.vasp"); err == nil {
		f.Add(string(data))
	}
	for _, s := range []string{
		"c\n1\n4 0 0\n0 4 0\n0 0 4\nSi O\n1 1\nDirect\n0 0 0\n0.25 0.25 0.25\n",
		"c\n-40\n1 0 0\n0 1 0\n0 0 2\nC\n1\nCartesian\n0.5 0.5 0.5\n",
		"c\n2 3 4\n1 1 1\n2 0 1\n0 3 1\nFe\n1\nK\n1 2 3\n",
		"c\n1\n1 0 0\n0 1 0\n0 0 1\nX\n1\nDirect\n0 0 0 T F T\n",
		"c\n0\n1 0 0\n0 1 0\n0 0 1\nC\n0\nDirect\n",
		"c\n1\n1 0 0\n0 1 0\n0 0 1\n0 N\n1 0\nDirect\n0 0 0\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParsePOSCAR(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000})
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure on error")
			}
			return
		}
		if s.Cell == nil || len(s.Atoms) > 2000 || len(s.Bonds) != 0 {
			t.Fatalf("unexpected structure shape: %+v", s)
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.Element == chem.ElementUnknown {
				t.Fatalf("invalid atom identity/element: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			if a.HasFractional {
				got := s.Cell.FractionalToCartesian(a.Fractional)
				scale := math.Max(1, poscarNorm(got))
				if poscarDiffNorm(got, a.Position) > 1e-9*scale {
					t.Fatalf("fractional/cartesian mismatch: %v vs %v", got, a.Position)
				}
			}
		}
	})
}

func poscarCloseVec(t *testing.T, got, want chem.Vec3, tol float64) {
	t.Helper()
	if poscarDiffNorm(got, want) > tol {
		t.Fatalf("vector %v != %v (tol %g)", got, want, tol)
	}
}

func poscarNorm(v chem.Vec3) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func poscarDiffNorm(a, b chem.Vec3) float64 {
	d := chem.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
	return poscarNorm(d)
}
