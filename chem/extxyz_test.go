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

func TestParseExtXYZFixture(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/water-cell.extxyz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	s, err := chem.ParseExtXYZ(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseExtXYZ: %v", err)
	}
	if s.Cell == nil || len(s.Atoms) != 3 || len(s.Bonds) != 0 {
		t.Fatalf("unexpected structure summary: atoms=%d cell=%v bonds=%d", len(s.Atoms), s.Cell, len(s.Bonds))
	}
	if s.Cell.A != (chem.Vec3{8, 0, 0}) || s.Cell.B != (chem.Vec3{0.4, 7.5, 0}) || s.Cell.C != (chem.Vec3{0.1, 0.3, 9.2}) {
		t.Fatalf("column-vector lattice mapping wrong: A=%v B=%v C=%v", s.Cell.A, s.Cell.B, s.Cell.C)
	}
	if s.Cell.Periodic != ([3]bool{true, true, true}) {
		t.Fatalf("Periodic = %v", s.Cell.Periodic)
	}
	wantPos := []chem.Vec3{{0.95, 1.1, 2.2}, {1.705, 1.56, 2.51}, {0.24, 1.635, 2.67}}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || !a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Errorf("atom %d metadata: %+v", i, a)
		}
		if dist(a.Position, wantPos[i]) > 1e-12 {
			t.Errorf("atom %d position = %v, want %v", i, a.Position, wantPos[i])
		}
		if got := s.Cell.FractionalToCartesian(a.Fractional); dist(got, a.Position) > 1e-12 {
			t.Errorf("fractional roundtrip = %v, want %v", got, a.Position)
		}
	}
}

func TestParseExtXYZFeaturesTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		wantCell  bool
		wantPBC   [3]bool
		wantIDs   []chem.BaseCellAtomID
		checkFunc func(*testing.T, *chem.Structure)
	}{
		{
			name: "column vector lattice and partial pbc",
			in: "2\nLattice=\"2 0.5 0 0.3 4 0.2 0.1 0.4 5\" Properties=species:S:1:pos:R:3:forces:R:3 pbc=\"T T F\"\n" +
				"Si 1 2 3 0.1 0.2 0.3\nO -1 -2 -3 -0.1 -0.2 -0.3\n",
			wantCell: true,
			wantPBC:  [3]bool{true, true, false},
			wantIDs:  []chem.BaseCellAtomID{0, 1},
			checkFunc: func(t *testing.T, s *chem.Structure) {
				if s.Cell.A != (chem.Vec3{2, 0.5, 0}) || s.Cell.B != (chem.Vec3{0.3, 4, 0.2}) || s.Cell.C != (chem.Vec3{0.1, 0.4, 5}) {
					t.Fatalf("lattice vectors = %v %v %v", s.Cell.A, s.Cell.B, s.Cell.C)
				}
			},
		},
		{
			name:     "reordered properties and sparse explicit IDs",
			in:       "2\nProperties=id:I:1:pos:R:3:species:S:1:tag:S:1:flag:L:1 Lattice=\"4 0 0 0 4 0 0 0 4\"\n42 1 2 3 Si a T\n7 -1 0 0.5 O \"tag2\" false\n",
			wantCell: true,
			wantPBC:  [3]bool{true, true, true},
			wantIDs:  []chem.BaseCellAtomID{42, 7},
			checkFunc: func(t *testing.T, s *chem.Structure) {
				if s.Atoms[0].SourceSite != 0 || s.Atoms[1].SourceSite != 1 || s.Atoms[0].Label != "Si" || s.Atoms[1].Element != chem.ElementO {
					t.Fatalf("atom identity/labels wrong: %+v", s.Atoms)
				}
			},
		},
		{
			name:     "quotes spaces around equals and escapes",
			in:       "1\nLattice = '3 0 0 0 3 0 0 0 3' Properties = 'species:S:1:pos:R:3' pbc = \"T F T\" note=\"say \\\"hi\\\" \\= ok\"\nC 0.5d0 -0 2e-1\n",
			wantCell: true,
			wantPBC:  [3]bool{true, false, true},
			wantIDs:  []chem.BaseCellAtomID{0},
			checkFunc: func(t *testing.T, s *chem.Structure) {
				if s.Atoms[0].Position != (chem.Vec3{0.5, 0, 0.2}) {
					t.Fatalf("position = %v", s.Atoms[0].Position)
				}
			},
		},
		{
			name:     "no lattice molecular extxyz",
			in:       "2\nProperties=pos:R:3:species:S:1 comment=\"free molecule\"\n0 0 0 H\n0.9 0 0 H\n\n",
			wantCell: false,
			wantIDs:  []chem.BaseCellAtomID{0, 1},
			checkFunc: func(t *testing.T, s *chem.Structure) {
				for _, a := range s.Atoms {
					if a.HasFractional || a.Element != chem.ElementH {
						t.Fatalf("unexpected molecular flags: %+v", a)
					}
				}
			},
		},
		{
			name:     "all false pbc without lattice",
			in:       "1\nProperties=species:S:1:pos:R:3 pbc=\"F F F\"\nHe 0 0 0\n",
			wantCell: false,
			wantIDs:  []chem.BaseCellAtomID{0},
		},
		{
			name:     "zero atoms CRLF",
			in:       "0\r\nProperties=species:S:1:pos:R:3 Lattice='5 0 0 0 5 0 0 0 5'\r\n",
			wantCell: true,
			wantPBC:  [3]bool{true, true, true},
			wantIDs:  nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(tc.in), chem.Limits{})
			if err != nil {
				t.Fatalf("ParseExtXYZ: %v", err)
			}
			if (s.Cell != nil) != tc.wantCell {
				t.Fatalf("Cell presence = %v, want %v", s.Cell != nil, tc.wantCell)
			}
			if s.Cell != nil && s.Cell.Periodic != tc.wantPBC {
				t.Errorf("Periodic = %v, want %v", s.Cell.Periodic, tc.wantPBC)
			}
			if len(s.Atoms) != len(tc.wantIDs) {
				t.Fatalf("atom count = %d, want %d", len(s.Atoms), len(tc.wantIDs))
			}
			for i, a := range s.Atoms {
				if a.ID != tc.wantIDs[i] {
					t.Errorf("atom %d ID = %d, want %d", i, a.ID, tc.wantIDs[i])
				}
				if a.SourceSite != chem.SourceSiteID(i) {
					t.Errorf("atom %d SourceSite = %d", i, a.SourceSite)
				}
			}
			if len(s.Bonds) != 0 {
				t.Errorf("expected no implicit bonds, got %d", len(s.Bonds))
			}
			if tc.checkFunc != nil {
				tc.checkFunc(t, s)
			}
		})
	}
}

func TestParseExtXYZErrorsTable(t *testing.T) {
	t.Parallel()
	validHeader := "Properties=species:S:1:pos:R:3"
	cases := []struct {
		name      string
		in        string
		limits    chem.Limits
		wantLimit string
		noPos     bool
	}{
		{name: "empty input", in: ""},
		{name: "bad count", in: "x\nc\n"},
		{name: "negative count", in: "-1\nc\n"},
		{name: "two count fields", in: "1 2\nc\n"},
		{name: "missing metadata line", in: "1\n"},
		{name: "missing Properties", in: "1\ncomment\nC 0 0 0\n"},
		{name: "malformed Properties", in: "1\nProperties=species:S:pos:R:3\nC 0 0 0\n"},
		{name: "duplicate property", in: "1\nProperties=species:S:1:pos:R:3:pos:R:3\nC 0 0 0\n"},
		{name: "missing species", in: "1\nProperties=pos:R:3\n0 0 0\n"},
		{name: "missing pos", in: "1\nProperties=species:S:1\nC\n"},
		{name: "pos wrong count", in: "1\nProperties=species:S:1:pos:R:2\nC 0 0\n"},
		{name: "species wrong type", in: "1\nProperties=species:I:1:pos:R:3\n6 0 0 0\n"},
		{name: "unknown property type", in: "1\nProperties=species:S:1:pos:R:3:v:X:1\nC 0 0 0 1\n"},
		{name: "zero property count", in: "1\nProperties=species:S:1:pos:R:3:v:R:0\nC 0 0 0\n"},
		{name: "id wrong type", in: "1\nProperties=species:S:1:pos:R:3:id:S:1\nC 0 0 0 a\n"},
		{name: "id negative", in: "1\nProperties=species:S:1:pos:R:3:id:I:1\nC 0 0 0 -1\n"},
		{name: "id overflow", in: "1\nProperties=species:S:1:pos:R:3:id:I:1\nC 0 0 0 4294967296\n"},
		{name: "duplicate id", in: "2\nProperties=species:S:1:pos:R:3:id:I:1\nC 0 0 0 5\nO 1 1 1 5\n"},
		{name: "extra R column NaN", in: "1\nProperties=species:S:1:pos:R:3:forces:R:3\nC 0 0 0 NaN 0 0\n"},
		{name: "extra I column invalid", in: "1\nProperties=species:S:1:pos:R:3:charge:I:1\nC 0 0 0 abc\n"},
		{name: "extra L column invalid", in: "1\nProperties=species:S:1:pos:R:3:sel:L:1\nC 0 0 0 yes\n"},
		{name: "Lattice eight values", in: "1\n" + validHeader + " Lattice=\"1 0 0 0 1 0 0 1\"\nC 0 0 0\n"},
		{name: "Lattice matrix syntax unsupported", in: "1\n" + validHeader + " Lattice=[[5,0,0],[0,5,0],[0,0,5]]\nC 0 0 0\n"},
		{name: "Lattice NaN", in: "1\n" + validHeader + " Lattice=\"5 0 0 0 NaN 0 0 0 5\"\nC 0 0 0\n"},
		{name: "degenerate Lattice", in: "1\n" + validHeader + " Lattice=\"1 2 3 2 4 6 0 0 0\"\nC 0 0 0\n"},
		{name: "pbc wrong count", in: "1\n" + validHeader + " pbc=\"T T\"\nC 0 0 0\n"},
		{name: "pbc numeric logical rejected", in: "1\n" + validHeader + " Lattice=\"5 0 0 0 5 0 0 0 5\" pbc=\"1 0 T\"\nC 0 0 0\n"},
		{name: "pbc true without Lattice", in: "1\n" + validHeader + " pbc=\"T F F\"\nC 0 0 0\n"},
		{name: "too few row fields", in: "1\n" + validHeader + "\nC 0 0\n"},
		{name: "too many row fields", in: "1\n" + validHeader + "\nC 0 0 0 extra\n"},
		{name: "blank line inside atom rows", in: "2\n" + validHeader + "\nC 0 0 0\n\nO 1 1 1\n"},
		{name: "trailing extra row", in: "1\n" + validHeader + "\nC 0 0 0\nO 1 1 1\n"},
		{name: "NaN coordinate", in: "1\n" + validHeader + "\nC NaN 0 0\n"},
		{name: "unknown species", in: "1\n" + validHeader + "\nXx 0 0 0\n"},
		{name: "duplicate metadata key", in: "1\nProperties=species:S:1:pos:R:3 Properties=species:S:1:pos:R:3\nC 0 0 0\n"},
		{name: "bare flag without equals", in: "1\nProperties=species:S:1:pos:R:3 periodic\nC 0 0 0\n"},
		{name: "unterminated quote", in: "1\nProperties=\"species:S:1:pos:R:3\nC 0 0 0\n"},
		{name: "characters after quote", in: "1\nProperties='species:S:1:pos:R:3'junk\nC 0 0 0\n"},
		{name: "unbalanced bracket metadata", in: "1\nProperties=species:S:1:pos:R:3 foo=[1, 2\nC 0 0 0\n"},
		{name: "MaxAtoms", in: "5\n" + validHeader + "\n", limits: chem.Limits{MaxAtoms: 4}, wantLimit: "MaxAtoms"},
		{name: "MaxBytes", in: "1\n" + validHeader + "\nC 0 0 0\n", limits: chem.Limits{MaxBytes: 20}, wantLimit: "MaxBytes"},
		{name: "negative limit", in: "0\n" + validHeader + "\n", limits: chem.Limits{MaxAtoms: -1}, noPos: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(tc.in), tc.limits)
			if err == nil {
				t.Fatalf("expected error, got structure %+v", s)
			}
			if s != nil {
				t.Fatal("expected nil structure on error")
			}
			if tc.wantLimit != "" {
				var le *chem.LimitError
				if !errors.As(err, &le) || !strings.HasPrefix(le.Resource, tc.wantLimit) {
					t.Fatalf("expected LimitError resource %q, got %T %v", tc.wantLimit, err, err)
				}
				return
			}
			if tc.noPos {
				return
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected ParseError, got %T %v", err, err)
			}
			if pe.Format != "ExtXYZ" || pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("bad ParseError position: %+v", pe)
			}
		})
	}
}

func TestParseExtXYZLimitsReaderAndCancellation(t *testing.T) {
	t.Parallel()
	longLine := "1\nProperties=species:S:1:pos:R:3 comment=" + strings.Repeat("x", (1<<20)+8) + "\nC 0 0 0\n"
	_, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(longLine), chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected long-line ParseError, got %v", err)
	}

	wantErr := errors.New("extxyz disk failure")
	_, err = chem.ParseExtXYZ(context.Background(), &failingReader{err: wantErr}, chem.Limits{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected reader error, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = chem.ParseExtXYZ(ctx, strings.NewReader("1\nProperties=species:S:1:pos:R:3\nC 0 0 0\n"), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected pre-cancel context.Canceled, got %v", err)
	}

	var b strings.Builder
	b.WriteString("200\nProperties=species:S:1:pos:R:3\n")
	for i := 0; i < 200; i++ {
		b.WriteString("C 0 0 0\n")
	}
	cc := &cancelOnReadContext{Context: context.Background(), cancelAfter: 30}
	_, err = chem.ParseExtXYZ(cc, strings.NewReader(b.String()), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected mid-parse context.Canceled, got %v", err)
	}

	// Extreme but finite positions with a valid lattice must stay finite or fail cleanly.
	s, err := chem.ParseExtXYZ(context.Background(), strings.NewReader("1\nProperties=species:S:1:pos:R:3 Lattice=\"10 0 0 0 10 0 0 0 10\"\nC 1e-300 -1e300 0\n"), chem.Limits{})
	if err == nil {
		for _, v := range s.Atoms[0].Position {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("non-finite output position")
			}
		}
	}
}
