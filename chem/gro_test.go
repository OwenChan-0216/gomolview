package chem_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestParseGROFixtureFirstFrameTriclinicAndDiagnostics(t *testing.T) {
	data, err := os.ReadFile("testdata/gro-water-triclinic.gro")
	if err != nil {
		t.Fatal(err)
	}
	input := string(data) + "second frame title\nnot an integer count\nbroken trailing lines\n"
	s, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseGRO failed: %v", err)
	}
	if len(s.Atoms) != 3 || len(s.Bonds) != 0 || s.Cell == nil {
		t.Fatalf("unexpected structure counts/cell: atoms=%d", len(s.Atoms))
	}
	if s.Atoms[0].Element != chem.ElementO || s.Atoms[1].Element != chem.ElementH {
		t.Fatalf("water elements not conservatively inferred: %v %v", s.Atoms[0].Element, s.Atoms[1].Element)
	}
	if s.Atoms[2].Element != chem.ElementUnknown || s.Atoms[2].Label != "CA" {
		t.Fatalf("ambiguous CA should remain unknown with label: %+v", s.Atoms[2])
	}
	groCloseVec(t, s.Atoms[0].Position, chem.Vec3{1.26, 16.24, 16.79}, 1e-12)
	groCloseVec(t, s.Atoms[2].Position, chem.Vec3{-1, 2, 5}, 1e-12)
	groCloseVec(t, s.Cell.A, chem.Vec3{20, 0, 0}, 1e-12)
	groCloseVec(t, s.Cell.B, chem.Vec3{4, 22, 0}, 1e-12)
	groCloseVec(t, s.Cell.C, chem.Vec3{3, 2, 24}, 1e-12)
	if s.Cell.Periodic != [3]bool{true, true, true} || !s.Atoms[0].HasFractional {
		t.Fatalf("expected periodic cell and fractional coordinates")
	}
	got := s.Cell.FractionalToCartesian(s.Atoms[0].Fractional)
	groCloseVec(t, got, s.Atoms[0].Position, 1e-10)
	if len(s.Diagnostics) != 1 || s.Diagnostics[0].Kind != chem.DiagnosticElementInference ||
		s.Diagnostics[0].Line != 5 || s.Diagnostics[0].Column != 11 {
		t.Fatalf("unexpected diagnostics: %+v", s.Diagnostics)
	}
}

func TestParseGROHighPrecisionAndElementRules(t *testing.T) {
	vel := [3]float64{0.01234567, -0.07654321, 0.10000009}
	row1 := groFormatRow(1, "MOL", "Ca", 1, [3]float64{1.123456789012, -0.0000005, 3.5}, 12, &vel)
	row2 := groFormatRow(1, "MOL", "Na+", 2, [3]float64{-2.25, 0.125, 1.75}, 12, nil)
	input := "high precision\n2\n" + row1 + "\n" + row2 + "\n0.5 0.6 0.7\n"
	s, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("high-precision GRO failed: %v", err)
	}
	if s.Atoms[0].Element != chem.ElementCa || s.Atoms[1].Element != chem.ElementNa {
		t.Fatalf("canonical mixed-case element symbols not honored: %v %v", s.Atoms[0].Element, s.Atoms[1].Element)
	}
	if len(s.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics for known elements, got %+v", s.Diagnostics)
	}
	groCloseVec(t, s.Atoms[0].Position, chem.Vec3{11.23456789012, -0.000005, 35}, 1e-11)
	groCloseVec(t, s.Cell.A, chem.Vec3{5, 0, 0}, 1e-12)

	rulesInput := "rules\n5\n" +
		groFormatRow(1, "A", "OW", 1, [3]float64{0, 0, 0}, 3, nil) + "\n" +
		groFormatRow(1, "A", "C1", 2, [3]float64{0, 0, 0}, 3, nil) + "\n" +
		groFormatRow(1, "A", "2H", 3, [3]float64{0, 0, 0}, 3, nil) + "\n" +
		groFormatRow(1, "A", "CD1", 4, [3]float64{0, 0, 0}, 3, nil) + "\n" +
		groFormatRow(1, "A", "CL", 5, [3]float64{0, 0, 0}, 3, nil) + "\n" +
		"1 1 1\n"
	rs, err := chem.ParseGRO(context.Background(), strings.NewReader(rulesInput), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	wantElems := []chem.Element{chem.ElementO, chem.ElementC, chem.ElementH, chem.ElementUnknown, chem.ElementUnknown}
	for i, want := range wantElems {
		if rs.Atoms[i].Element != want {
			t.Fatalf("rule atom %d element = %v, want %v", i, rs.Atoms[i].Element, want)
		}
	}
	if len(rs.Diagnostics) != 1 || !strings.Contains(rs.Diagnostics[0].Message, "2 atom") {
		t.Fatalf("expected one summary diagnostic for 2 unknown atoms, got %+v", rs.Diagnostics)
	}
}

func TestParseGROZeroAtomsAndPositionOnlyLines(t *testing.T) {
	zero := "empty\n0\n1 2 3\n"
	s, err := chem.ParseGRO(context.Background(), strings.NewReader(zero), chem.Limits{})
	if err != nil || len(s.Atoms) != 0 || s.Cell == nil {
		t.Fatalf("zero atom GRO failed: %+v %v", s, err)
	}
	row := groFormatRow(12, "RES", "N", 99, [3]float64{-0.1, 0.2, 0.3}, 3, nil)
	s, err = chem.ParseGRO(context.Background(), strings.NewReader("no velocities\n1\n"+row+"\n1 1 1\n"), chem.Limits{})
	if err != nil {
		t.Fatalf("position-only row failed: %v", err)
	}
	groCloseVec(t, s.Atoms[0].Position, chem.Vec3{-1, 2, 3}, 1e-12)
}

func TestParseGRONegativeCases(t *testing.T) {
	baseRow := groFormatRow(1, "RES", "C1", 1, [3]float64{0.1, 0.2, 0.3}, 3, nil)
	validRow := baseRow + "  0.1  0.2  0.3"
	base := func(row, box string) string { return "t\n1\n" + row + "\n" + box + "\n" }

	badSpacing := baseRow[:28] + "  0.200 " + baseRow[36:]
	noDotRow := baseRow[:28] + "       2" + baseRow[36:]
	badVel := validRow[:44] + "     abc" + validRow[52:]

	cases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"bad count", "t\nabc\n"},
		{"extra count tokens", "t\n1 2\n"},
		{"negative count", "t\n-1\n"},
		{"missing box", "t\n0\n"},
		{"short header", "t\n1\nshort\n1 1 1\n"},
		{"bad resnr", "t\n1\n  abc" + validRow[5:] + "\n1 1 1\n"},
		{"bad serial", "t\n1\n" + validRow[:15] + "  x.1" + validRow[20:] + "\n1 1 1\n"},
		{"empty atom name", "t\n1\n" + validRow[:10] + "     " + validRow[15:] + "\n1 1 1\n"},
		{"bad spacing", base(badSpacing, "1 1 1")},
		{"position without dot", base(noDotRow, "1 1 1")},
		{"missing second dot", base(validRow[:28]+"     123"+validRow[36:], "1 1 1")},
		{"incomplete velocities", base(baseRow+"   0.1", "1 1 1")},
		{"invalid velocity", base(badVel, "1 1 1")},
		{"box two values", base(validRow, "1 1")},
		{"box four values", base(validRow, "1 1 1 0")},
		{"box nan", base(validRow, "NaN 1 1")},
		{"box overflow nm to ang", base(validRow, "1e308 1 1")},
		{"degenerate zero box", base(validRow, "0 0 0")},
		{"collinear box", base(validRow, "1 1 0 0 0 0 0 2 3")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParseGRO(context.Background(), strings.NewReader(tc.input), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected nil structure and error, got %+v, %v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Format != "GRO" {
				t.Fatalf("expected GRO ParseError, got %T: %v", err, err)
			}
		})
	}
}

func TestParseGROLimitsAndContext(t *testing.T) {
	row := groFormatRow(1, "R", "C", 1, [3]float64{0, 0, 0}, 3, nil)
	input := "t\n1\n" + row + "\n1 1 1\n"
	if _, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{MaxAtoms: 0}); err != nil {
		t.Fatalf("zero Limits field should select default: %v", err)
	}
	two := "t\n2\n" + row + "\n" + row + "\n1 1 1\n"
	if _, err := chem.ParseGRO(context.Background(), strings.NewReader(two), chem.Limits{MaxAtoms: 1}); err == nil {
		t.Fatal("expected MaxAtoms error")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
			t.Fatalf("expected MaxAtoms LimitError, got %v", err)
		}
	}
	if _, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 4}); err == nil {
		t.Fatal("expected MaxBytes error")
	} else {
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError, got %v", err)
		}
	}
	if _, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{MaxCellInstances: -2}); err == nil {
		t.Fatal("expected negative limit error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseGRO(ctx, strings.NewReader(input), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	var nilCtx context.Context
	if _, err := chem.ParseGRO(nilCtx, strings.NewReader(input), chem.Limits{}); err == nil {
		t.Fatal("expected nil context error")
	}
	if _, err := chem.ParseGRO(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("expected nil reader error")
	}
	long := "t\n1\n" + strings.Repeat("x", 1<<20) + "\n"
	if _, err := chem.ParseGRO(context.Background(), strings.NewReader(long), chem.Limits{}); err == nil {
		t.Fatal("expected overlong atom line error")
	}
}

func FuzzParseGRO(f *testing.F) {
	if data, err := os.ReadFile("testdata/gro-water-triclinic.gro"); err == nil {
		f.Add(string(data))
	}
	f.Add("t\n0\n1 2 3\n")
	f.Add("t\n1\n" + groFormatRow(1, "SOL", "OW", 1, [3]float64{0.1, 0.2, 0.3}, 3, nil) + "\n1 1 1\n")
	f.Add("t\n1\n" + groFormatRow(1, "SOL", "XX", 1, [3]float64{0.123456, 0.2, 0.3}, 6, nil) + "\n0.1 0.2 0.3 0 0 0 0 0 0\n")

	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseGRO(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000})
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if s.Cell == nil || len(s.Atoms) > 2000 || len(s.Bonds) != 0 {
			t.Fatalf("unexpected structure shape")
		}
		unknown := 0
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatal("non-dense atom identity")
			}
			if a.Element == chem.ElementUnknown {
				unknown++
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			got := s.Cell.FractionalToCartesian(a.Fractional)
			if poscarDiffNorm(got, a.Position) > 1e-8*math.Max(1, groVecNorm(a.Position)) {
				t.Fatalf("fractional/cartesian mismatch: %v vs %v", got, a.Position)
			}
		}
		if (unknown > 0) != (len(s.Diagnostics) == 1) {
			t.Fatalf("diagnostic count mismatch for %d unknown atoms", unknown)
		}
	})
}

func groFormatRow(resnr int, resname, name string, serial int, pos [3]float64, decimals int, vel *[3]float64) string {
	width := decimals + 5
	var b strings.Builder
	fmt.Fprintf(&b, "%5d%-5s%5s%5d", resnr, resname, name, serial)
	for _, v := range pos {
		fmt.Fprintf(&b, "%*.*f", width, decimals, v)
	}
	if vel != nil {
		for _, v := range vel {
			fmt.Fprintf(&b, "%*.*f", width, decimals+1, v)
		}
	}
	return b.String()
}

func groCloseVec(t *testing.T, got, want chem.Vec3, tol float64) {
	t.Helper()
	if poscarDiffNorm(got, want) > tol {
		t.Fatalf("vector %v != %v (tol %g)", got, want, tol)
	}
}

func groVecNorm(v chem.Vec3) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}
