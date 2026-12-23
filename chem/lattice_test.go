package chem_test

import (
	"errors"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestNewLatticeAndConversions(t *testing.T) {
	t.Parallel()

	lat, err := chem.NewLattice(4, 6, 8, 70, 80, 65)
	if err != nil {
		t.Fatalf("NewLattice: %v", err)
	}
	if !lat.Periodic[0] || !lat.Periodic[1] || !lat.Periodic[2] {
		t.Fatalf("expected all axes periodic: %+v", lat.Periodic)
	}
	if math.Abs(lat.A[0]-4) > 1e-12 || math.Abs(lat.A[1]) > 1e-12 || math.Abs(lat.A[2]) > 1e-12 {
		t.Fatalf("A vector = %v, want (4,0,0)", lat.A)
	}
	if math.Abs(lat.B[0]-6*math.Cos(65*math.Pi/180)) > 1e-12 {
		t.Fatalf("B[0] = %v", lat.B[0])
	}
	if lat.C[2] <= 0 {
		t.Fatalf("expected positive Cz, got %v", lat.C)
	}

	for _, f := range []chem.Fractional{
		{0, 0, 0}, {1, 0.5, -0.25}, {-3.7, 12.2, 0.3333333333333}, {0.999999, 1e-9, 0.5},
	} {
		p := lat.FractionalToCartesian(f)
		back, err := lat.CartesianToFractional(p)
		if err != nil {
			t.Fatalf("CartesianToFractional: %v", err)
		}
		for k := 0; k < 3; k++ {
			if math.Abs(back[k]-f[k]) > 1e-11 {
				t.Fatalf("roundtrip mismatch for %v: got %v", f, back)
			}
		}
	}
}

func TestNewLatticeInvalidParameters(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		vals [6]float64
	}{
		{"zero length", [6]float64{0, 5, 5, 90, 90, 90}},
		{"negative length", [6]float64{5, -1, 5, 90, 90, 90}},
		{"NaN length", [6]float64{math.NaN(), 5, 5, 90, 90, 90}},
		{"Inf angle", [6]float64{5, 5, 5, math.Inf(1), 90, 90}},
		{"zero angle", [6]float64{5, 5, 5, 0, 90, 90}},
		{"180 angle", [6]float64{5, 5, 5, 180, 90, 90}},
		{"flat cell", [6]float64{5, 5, 5, 10, 10, 160}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := chem.NewLattice(tc.vals[0], tc.vals[1], tc.vals[2], tc.vals[3], tc.vals[4], tc.vals[5])
			if err == nil {
				t.Fatalf("expected error for %+v", tc.vals)
			}
		})
	}

	degenerate := chem.Lattice{A: chem.Vec3{1, 0, 0}, B: chem.Vec3{2, 0, 0}, C: chem.Vec3{0, 0, 1}}
	if _, err := degenerate.CartesianToFractional(chem.Vec3{1, 2, 3}); err == nil {
		t.Fatal("expected degenerate lattice inversion error")
	}
}

func TestElementHelpers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want chem.Element
	}{
		{"H", chem.ElementH}, {"si", chem.ElementSi}, {"CL", chem.ElementCl}, {"Au", chem.ElementAu}, {"d", chem.ElementH}, {"Og", chem.ElementOg},
	} {
		got, ok := chem.ElementFromSymbol(tc.in)
		if !ok || got != tc.want {
			t.Errorf("ElementFromSymbol(%q) = %v, %v; want %v", tc.in, got, ok, tc.want)
		}
	}
	if _, ok := chem.ElementFromSymbol("Xx"); ok {
		t.Fatal("Xx must not be a known element")
	}
	if chem.ElementC.Symbol() != "C" || chem.ElementOg.Symbol() != "Og" || chem.ElementUnknown.Symbol() != "" {
		t.Fatal("unexpected Element.Symbol result")
	}
	if chem.ElementO.CovalentRadius() != 0.66 || chem.Element(120).CovalentRadius() != 0 {
		t.Fatal("unexpected CovalentRadius result")
	}
}

func TestParseErrorAndLimitErrorFormatting(t *testing.T) {
	t.Parallel()
	pe := &chem.ParseError{Format: "XYZ", Line: 3, Column: 5, Msg: "bad"}
	if pe.Error() == "" {
		t.Fatal("empty ParseError message")
	}
	le := &chem.LimitError{Resource: "MaxAtoms", Limit: 2, Count: 3}
	if le.Error() == "" {
		t.Fatal("empty LimitError message")
	}
	var target *chem.ParseError
	err := error(pe)
	if !errors.As(err, &target) {
		t.Fatal("errors.As failed for ParseError")
	}
}
