package chem_test

import (
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

const orthoAtomDump = "ITEM: TIMESTEP\n10\nITEM: NUMBER OF ATOMS\n2\n" +
	"ITEM: BOX BOUNDS pp pp pp\n0 10\n0 20\n0 30\n" +
	"ITEM: ATOMS id type xs ys zs\n1 1 0.1 0.2 0.3\n2 8 0.4 0.5 0.6\n"

func TestParseLAMMPSDumpOrthogonalAtomStyle(t *testing.T) {
	in := strings.Replace(orthoAtomDump, "BOX BOUNDS pp pp pp", "BOX BOUNDS pp ff ss", 1)
	s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseLAMMPSDump failed: %v", err)
	}
	if s.Cell == nil || s.Cell.Periodic != [3]bool{true, false, false} {
		t.Fatalf("unexpected cell or periodic flags: %+v", s.Cell)
	}
	if s.Cell.A != (chem.Vec3{10, 0, 0}) || s.Cell.B != (chem.Vec3{0, 20, 0}) || s.Cell.C != (chem.Vec3{0, 0, 30}) {
		t.Fatalf("unexpected lattice vectors: %+v", *s.Cell)
	}
	if len(s.Atoms) != 2 || s.Bonds != nil {
		t.Fatalf("unexpected atom/bond count: %d / %v", len(s.Atoms), s.Bonds)
	}
	for i, a := range s.Atoms {
		if a.Element != chem.ElementUnknown {
			t.Fatalf("atom %d inferred element %v from numeric type without element column", i, a.Element)
		}
		if a.ID != chem.BaseCellAtomID(i+1) || a.SourceSite != chem.SourceSiteID(i) {
			t.Fatalf("unexpected atom identity: %+v", a)
		}
		if !a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected flags: %+v", a)
		}
	}
	a0 := s.Atoms[0]
	if a0.Label != "1" {
		t.Fatalf("expected type label, got %q", a0.Label)
	}
	wantPos := chem.Vec3{1, 4, 9}
	for k := range 3 {
		if math.Abs(a0.Position[k]-wantPos[k]) > 1e-12 || math.Abs(a0.Fractional[k]-[]float64{0.1, 0.2, 0.3}[k]) > 1e-12 {
			t.Fatalf("position/fractional mismatch: %+v vs %+v", a0.Position, a0.Fractional)
		}
	}

	symType := "ITEM: TIMESTEP\n0\nITEM: NUMBER OF ATOMS\n1\nITEM: BOX BOUNDS pp pp pp\n0 5\n0 5\n0 5\nITEM: ATOMS id type x y z\n7 Si 1 2 3\n"
	s2, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(symType), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if s2.Atoms[0].Element != chem.ElementUnknown || s2.Atoms[0].Label != "Si" || s2.Atoms[0].ID != 7 {
		t.Fatalf("type symbol was treated as element: %+v", s2.Atoms[0])
	}
}

func TestParseLAMMPSDumpElementAndCartesianOrigin(t *testing.T) {
	in := "ITEM: TIMESTEP\n5\nITEM: NUMBER OF ATOMS\n3\n" +
		"ITEM: BOX BOUNDS pf pp fp\n2 12\n-4 6\n10 20\n" +
		"ITEM: ATOMS id element type x y z q\n42 Si 99 3 0 11 -0.5\n43 custom_label 8 2 2 12 0\n44 6 1 2 4 13 0.2\n"
	s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseLAMMPSDump failed: %v", err)
	}
	if s.Cell.Periodic != [3]bool{false, true, false} {
		t.Fatalf("unexpected per-axis PBC: %v", s.Cell.Periodic)
	}
	if s.Atoms[0].Element != chem.ElementSi || s.Atoms[0].Label != "Si" || s.Atoms[0].ID != 42 {
		t.Fatalf("unexpected element atom: %+v", s.Atoms[0])
	}
	if s.Atoms[1].Element != chem.ElementUnknown || s.Atoms[1].Label != "custom_label" {
		t.Fatalf("unrecognized element label handling mismatch: %+v", s.Atoms[1])
	}
	if s.Atoms[2].Element != chem.ElementC {
		t.Fatalf("numeric element atomic number not recognized: %+v", s.Atoms[2])
	}
	if s.Atoms[0].Position != (chem.Vec3{3, 0, 11}) {
		t.Fatalf("Cartesian Position altered: %v", s.Atoms[0].Position)
	}
	wantFrac := chem.Fractional{0.1, 0.4, 0.1}
	for k := range 3 {
		if math.Abs(s.Atoms[0].Fractional[k]-wantFrac[k]) > 1e-12 {
			t.Fatalf("fractional relative to origin mismatch: got %v want %v", s.Atoms[0].Fractional, wantFrac)
		}
	}
}

func TestParseLAMMPSDumpRestrictedTriclinicBounds(t *testing.T) {
	cases := []struct {
		name       string
		xlo, xhi   float64
		ylo, yhi   float64
		zlo, zhi   float64
		xy, xz, yz float64
		scaled     chem.Fractional
	}{
		{"positive tilt", 1, 11, 2, 7, 0.5, 8.5, 1.5, -1, -0.5, chem.Fractional{0.25, 0.5, 0.75}},
		{"negative x tilt sum", -3, 7, -2, 8, 5, 12, -4, -3, 1.2, chem.Fractional{-0.2, 1.1, 0.5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lx, ly, lz := tc.xhi-tc.xlo, tc.yhi-tc.ylo, tc.zhi-tc.zlo
			xloB := tc.xlo + math.Min(0, math.Min(tc.xy, math.Min(tc.xz, tc.xy+tc.xz)))
			xhiB := tc.xhi + math.Max(0, math.Max(tc.xy, math.Max(tc.xz, tc.xy+tc.xz)))
			yloB := tc.ylo + math.Min(0, tc.yz)
			yhiB := tc.yhi + math.Max(0, tc.yz)

			var sb strings.Builder
			sb.WriteString("ITEM: TIMESTEP\n0\nITEM: NUMBER OF ATOMS\n1\nITEM: BOX BOUNDS xy xz yz pp fp ff\n")
			sb.WriteString(f64str(xloB) + " " + f64str(xhiB) + " " + f64str(tc.xy) + "\n")
			sb.WriteString(f64str(yloB) + " " + f64str(yhiB) + " " + f64str(tc.xz) + "\n")
			sb.WriteString(f64str(tc.zlo) + " " + f64str(tc.zhi) + " " + f64str(tc.yz) + "\n")
			sb.WriteString("ITEM: ATOMS id element xs ys zs\n")
			sb.WriteString("9 Xe " + f64str(tc.scaled[0]) + " " + f64str(tc.scaled[1]) + " " + f64str(tc.scaled[2]) + "\n")

			s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(sb.String()), chem.Limits{})
			if err != nil {
				t.Fatalf("ParseLAMMPSDump failed: %v", err)
			}
			if s.Cell.Periodic != [3]bool{true, false, false} {
				t.Fatalf("unexpected PBC: %v", s.Cell.Periodic)
			}
			wantA := chem.Vec3{lx, 0, 0}
			wantB := chem.Vec3{tc.xy, ly, 0}
			wantC := chem.Vec3{tc.xz, tc.yz, lz}
			if dist3(s.Cell.A, wantA) > 1e-12 || dist3(s.Cell.B, wantB) > 1e-12 || dist3(s.Cell.C, wantC) > 1e-12 {
				t.Fatalf("lattice mismatch: got %+v want A=%v B=%v C=%v", *s.Cell, wantA, wantB, wantC)
			}
			wantPos := chem.Vec3{
				tc.xlo + tc.scaled[0]*lx + tc.scaled[1]*tc.xy + tc.scaled[2]*tc.xz,
				tc.ylo + tc.scaled[1]*ly + tc.scaled[2]*tc.yz,
				tc.zlo + tc.scaled[2]*lz,
			}
			if dist3(s.Atoms[0].Position, wantPos) > 1e-10 {
				t.Fatalf("position mismatch: got %v want %v", s.Atoms[0].Position, wantPos)
			}
		})
	}
}

func TestParseLAMMPSDumpFirstFrameAndLimits(t *testing.T) {
	second := "ITEM: TIMESTEP\n11\nITEM: NUMBER OF ATOMS\n99\nnot even parsed\n"
	s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(orthoAtomDump+second), chem.Limits{})
	if err != nil {
		t.Fatalf("first frame with trailing frame failed: %v", err)
	}
	if len(s.Atoms) != 2 || s.Atoms[0].ID != 1 {
		t.Fatalf("did not return first frame: %+v", s.Atoms)
	}

	_, err = chem.ParseLAMMPSDump(context.Background(), strings.NewReader(orthoAtomDump+second), chem.Limits{MaxBytes: int64(len(orthoAtomDump) + 4)})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("expected MaxBytes LimitError including skipped trailing data, got %v", err)
	}

	_, err = chem.ParseLAMMPSDump(context.Background(), strings.NewReader(orthoAtomDump), chem.Limits{MaxAtoms: 1})
	if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
		t.Fatalf("expected MaxAtoms LimitError, got %v", err)
	}
}

func TestParseLAMMPSDumpErrors(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"missing magic header", "ITEM: NUMBER OF ATOMS\n" + orthoAtomDump},
		{"bad timestep", strings.Replace(orthoAtomDump, "10\n", "ten\n", 1)},
		{"negative count", strings.Replace(orthoAtomDump, "\n2\nITEM: BOX", "\n-2\nITEM: BOX", 1)},
		{"general triclinic", strings.Replace(orthoAtomDump, "pp pp pp", "abc origin", 1)},
		{"bad boundary flag", strings.Replace(orthoAtomDump, "pp pp pp", "pp pp px", 1)},
		{"inverted bounds", strings.Replace(orthoAtomDump, "0 10", "10 10", 1)},
		{"nonfinite bound", strings.Replace(orthoAtomDump, "0 10", "0 Inf", 1)},
		{"partial scaled", strings.Replace(orthoAtomDump, "id type xs ys zs", "id type xs ys x", 1)},
		{"no coords", strings.Replace(orthoAtomDump, "id type xs ys zs", "id type vx vy vz", 1)},
		{"duplicate column", strings.Replace(orthoAtomDump, "id type xs ys zs", "id type xs xs ys", 1)},
		{"field count mismatch", strings.Replace(orthoAtomDump, "1 1 0.1 0.2 0.3", "1 1 0.1 0.2", 1)},
		{"nan coord", strings.Replace(orthoAtomDump, "0.1", "NaN", 1)},
		{"duplicate id", strings.Replace(orthoAtomDump, "2 8", "1 8", 1)},
		{"overflow id", strings.Replace(orthoAtomDump, "1 1 0.1", "4294967296 1 0.1", 1)},
		{"truncated atoms", orthoAtomDump[:strings.LastIndex(orthoAtomDump, "2 8")]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(tc.in), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected error with nil structure, got s=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *chem.ParseError, got %T: %v", err, err)
			}
			if pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("expected 1-based line/column, got %d/%d", pe.Line, pe.Column)
			}
		})
	}

	s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(strings.Replace(orthoAtomDump, "0.4", "bad", 1)), chem.Limits{})
	var pe *chem.ParseError
	if err == nil || !errors.As(err, &pe) || pe.Line != 11 || pe.Column <= 1 {
		t.Fatalf("expected coordinate ParseError at line 11, got s=%v pe=%+v err=%v", s, pe, err)
	}

	var nilCtx context.Context
	if _, err := chem.ParseLAMMPSDump(nilCtx, strings.NewReader(orthoAtomDump), chem.Limits{}); err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := chem.ParseLAMMPSDump(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(orthoAtomDump), chem.Limits{MaxBytes: -1}); err == nil {
		t.Fatal("negative limit accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseLAMMPSDump(ctx, strings.NewReader(orthoAtomDump), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestParseLAMMPSDumpHeaderEOFErrors(t *testing.T) {
	inputs := []string{
		"",
		"ITEM: TIMESTEP\n",
		"ITEM: TIMESTEP\n1\n",
		"ITEM: TIMESTEP\n1\nITEM: NUMBER OF ATOMS\n",
		"ITEM: TIMESTEP\n1\nITEM: NUMBER OF ATOMS\n1\n",
		"ITEM: TIMESTEP\n1\nITEM: NUMBER OF ATOMS\n1\nITEM: BOX BOUNDS pp pp pp\n",
		"ITEM: TIMESTEP\n1\nITEM: NUMBER OF ATOMS\n1\nITEM: BOX BOUNDS pp pp pp\n0 1\n0 1\n0 1\n",
	}
	for i, in := range inputs {
		s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(in), chem.Limits{})
		var pe *chem.ParseError
		if err == nil || s != nil || !errors.As(err, &pe) || pe.Line <= 0 {
			t.Fatalf("header EOF case %d: expected located ParseError, got s=%v err=%v", i, s, err)
		}
	}

	_, err := chem.ParseLAMMPSDump(context.Background(), lammpsFailReader{}, chem.Limits{})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected underlying read error, got %v", err)
	}
}

type lammpsFailReader struct{}

func (lammpsFailReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestParseLAMMPSDumpCancellationDuringRows(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &cancelAfterReader{data: orthoAtomDump, cancel: cancel, after: 2}
	_, err := chem.ParseLAMMPSDump(ctx, r, chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

type cancelAfterReader struct {
	data   string
	pos    int
	reads  int
	after  int
	cancel context.CancelFunc
}

func (r *cancelAfterReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	if r.reads >= r.after {
		r.cancel()
	}
	r.reads++
	n := min(len(p), 32, len(r.data)-r.pos)
	copy(p, r.data[r.pos:r.pos+n])
	r.pos += n
	return n, nil
}

func FuzzParseLAMMPSDump(f *testing.F) {
	for _, s := range []string{
		orthoAtomDump,
		"ITEM: TIMESTEP\n0\nITEM: NUMBER OF ATOMS\n0\nITEM: BOX BOUNDS xy xz yz ff ff ff\n-1 5 2\n0 10 -1\n2 7 -3\nITEM: ATOMS element xs ys zs\n",
		"ITEM: TIMESTEP\n1\nITEM: NUMBER OF ATOMS\n1\nITEM: BOX BOUNDS xy xz yz pp pp pp\n0 4 1\n-2 3 1\n0 5 0\nITEM: ATOMS id type x y z\n4 C 1.5 0 3\n",
		"ITEM: TIMESTEP\nx\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 1000, MaxBonds: 1000}
		s, err := chem.ParseLAMMPSDump(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if len(s.Atoms) > lim.MaxAtoms || s.Cell == nil {
			t.Fatalf("limit or cell invariant violated: %+v", s)
		}
		for i, a := range s.Atoms {
			if a.SourceSite != chem.SourceSiteID(i) || !a.HasFractional {
				t.Fatalf("bad atom identity or flags: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
		}
	})
}

func f64str(v float64) string {
	return strconv.FormatFloat(v, 'g', 17, 64)
}

func dist3(a, b chem.Vec3) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
