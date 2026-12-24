package chem_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

const testBohrAng = 0.529177210903

func closeVec(t *testing.T, got, want chem.Vec3, tol float64) {
	t.Helper()
	if dist(got, want) > tol {
		t.Fatalf("vector = %v, want %v (dist %g > %g)", got, want, dist(got, want), tol)
	}
}

func parseQEOK(t *testing.T, in string) *chem.Structure {
	t.Helper()
	s, err := chem.ParseQE(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseQE failed: %v\ninput:\n%s", err, in)
	}
	return s
}

func TestParseQEIBravAllSeriesCelldm(t *testing.T) {
	type tc struct {
		ibrav int
		extra string
	}
	cases := []tc{
		{1, "celldm(2)=99.0,"},
		{2, ""},
		{3, ""},
		{-3, ""},
		{4, "celldm(3)=1.6,"},
		{5, "celldm(4)=0.25,"},
		{-5, "celldm(4)=0.25,"},
		{6, "celldm(3)=1.5,"},
		{7, "celldm(3)=1.7,"},
		{8, "celldm(2)=1.2, celldm(3)=1.4,"},
		{9, "celldm(2)=1.2, celldm(3)=1.4,"},
		{-9, "celldm(2)=1.2, celldm(3)=1.4,"},
		{91, "celldm(2)=1.2, celldm(3)=1.4,"},
		{10, "celldm(2)=1.2, celldm(3)=1.4,"},
		{11, "celldm(2)=1.2, celldm(3)=1.4,"},
		{12, "celldm(2)=1.2, celldm(3)=1.4, celldm(4)=0.3,"},
		{-12, "celldm(2)=1.2, celldm(3)=1.4, celldm(5)=0.25,"},
		{13, "celldm(2)=1.2, celldm(3)=1.4, celldm(4)=0.3,"},
		{-13, "celldm(2)=1.2, celldm(3)=1.4, celldm(5)=0.25,"},
		{14, "celldm(2)=1.2, celldm(3)=1.4, celldm(4)=0.3, celldm(5)=-0.2, celldm(6)=0.25,"},
	}
	// ibrav=1 ignores celldm(2) in latgen, but mixing it is fine when A is absent.
	for _, c := range cases {
		t.Run(fmt.Sprint(c.ibrav), func(t *testing.T) {
			const aBohr = 10.0
			in := fmt.Sprintf(`&SYSTEM
  ibrav = %d,
  celldm(1) = %g,
  %s
  nat = 1,
  ntyp = 1,
/
ATOMIC_SPECIES
  Si 28.0855 Si.UPF
ATOMIC_POSITIONS (crystal)
  Si 0.0 0.0 0.0
`, c.ibrav, aBohr, c.extra)
			s := parseQEOK(t, in)
			if s.Cell == nil || s.Cell.Periodic != [3]bool{true, true, true} {
				t.Fatalf("expected fully periodic cell, got %+v", s.Cell)
			}
			a := aBohr * testBohrAng
			b := a * 1.2
			cLen := a * 1.4
			var wantA, wantB, wantC chem.Vec3
			switch c.ibrav {
			case 1:
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{0, a, 0}, chem.Vec3{0, 0, a}
			case 2:
				wantA, wantB, wantC = chem.Vec3{-a / 2, 0, a / 2}, chem.Vec3{0, a / 2, a / 2}, chem.Vec3{-a / 2, a / 2, 0}
			case 3:
				wantA, wantB, wantC = chem.Vec3{a / 2, a / 2, a / 2}, chem.Vec3{-a / 2, a / 2, a / 2}, chem.Vec3{-a / 2, -a / 2, a / 2}
			case -3:
				wantA, wantB, wantC = chem.Vec3{-a / 2, a / 2, a / 2}, chem.Vec3{a / 2, -a / 2, a / 2}, chem.Vec3{a / 2, a / 2, -a / 2}
			case 4:
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{-a / 2, a * math.Sqrt(3) / 2, 0}, chem.Vec3{0, 0, a * 1.6}
			case 5, -5:
				term1, term2 := math.Sqrt(1+2*0.25), math.Sqrt(1-0.25)
				if c.ibrav == 5 {
					x, z := a*term2/math.Sqrt(2), a*term1/math.Sqrt(3)
					wantA = chem.Vec3{x, -x / math.Sqrt(3), z}
					wantB = chem.Vec3{0, math.Sqrt(2) * a * term2 / math.Sqrt(3), z}
					wantC = chem.Vec3{-x, -x / math.Sqrt(3), z}
				} else {
					x, y := a*(term1-2*term2)/3, a*(term1+term2)/3
					wantA, wantB, wantC = chem.Vec3{x, y, y}, chem.Vec3{y, x, y}, chem.Vec3{y, y, x}
				}
			case 6:
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{0, a, 0}, chem.Vec3{0, 0, a * 1.5}
			case 7:
				wantA, wantB, wantC = chem.Vec3{a / 2, -a / 2, a * 1.7 / 2}, chem.Vec3{a / 2, a / 2, a * 1.7 / 2}, chem.Vec3{-a / 2, -a / 2, a * 1.7 / 2}
			case 8:
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{0, b, 0}, chem.Vec3{0, 0, cLen}
			case 9:
				wantA, wantB, wantC = chem.Vec3{a / 2, b / 2, 0}, chem.Vec3{-a / 2, b / 2, 0}, chem.Vec3{0, 0, cLen}
			case -9:
				wantA, wantB, wantC = chem.Vec3{a / 2, -b / 2, 0}, chem.Vec3{a / 2, b / 2, 0}, chem.Vec3{0, 0, cLen}
			case 91:
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{0, b / 2, -cLen / 2}, chem.Vec3{0, b / 2, cLen / 2}
			case 10:
				wantA, wantB, wantC = chem.Vec3{a / 2, 0, cLen / 2}, chem.Vec3{a / 2, b / 2, 0}, chem.Vec3{0, b / 2, cLen / 2}
			case 11:
				wantA, wantB, wantC = chem.Vec3{a / 2, b / 2, cLen / 2}, chem.Vec3{-a / 2, b / 2, cLen / 2}, chem.Vec3{-a / 2, -b / 2, cLen / 2}
			case 12:
				sen := math.Sqrt(1 - 0.09)
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{b * 0.3, b * sen, 0}, chem.Vec3{0, 0, cLen}
			case -12:
				sen := math.Sqrt(1 - 0.0625)
				wantA, wantB, wantC = chem.Vec3{a, 0, 0}, chem.Vec3{0, b, 0}, chem.Vec3{cLen * 0.25, 0, cLen * sen}
			case 13:
				sen := math.Sqrt(1 - 0.09)
				wantA, wantB, wantC = chem.Vec3{a / 2, 0, -cLen / 2}, chem.Vec3{b * 0.3, b * sen, 0}, chem.Vec3{a / 2, 0, cLen / 2}
			case -13:
				sen := math.Sqrt(1 - 0.0625)
				wantA, wantB, wantC = chem.Vec3{a / 2, b / 2, 0}, chem.Vec3{-a / 2, b / 2, 0}, chem.Vec3{cLen * 0.25, 0, cLen * sen}
			case 14:
				singam := math.Sqrt(1 - 0.0625)
				term := 1 + 2*0.3*(-0.2)*0.25 - 0.09 - 0.04 - 0.0625
				wantA = chem.Vec3{a, 0, 0}
				wantB = chem.Vec3{b * 0.25, b * singam, 0}
				wantC = chem.Vec3{cLen * (-0.2), cLen * (0.3 - (-0.2)*0.25) / singam, cLen * math.Sqrt(term) / singam}
			}
			closeVec(t, s.Cell.A, wantA, 1e-10)
			closeVec(t, s.Cell.B, wantB, 1e-10)
			closeVec(t, s.Cell.C, wantC, 1e-10)
			closeVec(t, s.Atoms[0].Position, chem.Vec3{}, 1e-12)
			if len(s.Bonds) != 0 || s.Atoms[0].ID != 0 || s.Atoms[0].SourceSite != 0 {
				t.Fatalf("unexpected bonds or identity: %+v", s)
			}
		})
	}
}

func TestParseQEIBravABCosEquivalence(t *testing.T) {
	// ibrav=2 fcc: compare celldm Bohr input vs A in Angstrom and abc/cos path for triclinic/monoclinic.
	inCelldm := `&SYSTEM ibrav=2, celldm(1)=10.0, nat=1, ntyp=1 /
ATOMIC_SPECIES
 Si 28 Si.UPF
ATOMIC_POSITIONS (alat)
 Si 0.1 0.2 0.3
`
	inA := `&system IBRAV=2, A=5.29177210903, nat=1, ntyp=1 &END
ATOMIC_SPECIES
 Si 28 Si.UPF
ATOMIC_POSITIONS alat
 Si 0.1 0.2 0.3
`
	s1 := parseQEOK(t, inCelldm)
	s2 := parseQEOK(t, inA)
	if s1.Cell == nil || s2.Cell == nil {
		t.Fatal("missing cell")
	}
	closeVec(t, s1.Cell.A, s2.Cell.A, 1e-14)
	closeVec(t, s1.Cell.B, s2.Cell.B, 1e-14)
	closeVec(t, s1.Cell.C, s2.Cell.C, 1e-14)
	closeVec(t, s1.Atoms[0].Position, s2.Atoms[0].Position, 1e-14)
	// alat=10 Bohr -> alat coords scaled by 10 Bohr.
	closeVec(t, s1.Atoms[0].Position, chem.Vec3{1 * testBohrAng, 2 * testBohrAng, 3 * testBohrAng}, 1e-14)

	// Monoclinic -12 via A, B, C, cosAC.
	inMono := `&SYSTEM ibrav=-12, A=5.0, B=6.0, C=7.0, cosAC=0.2, nat=1, ntyp=1 /
ATOMIC_SPECIES
 O 16 O.UPF
ATOMIC_POSITIONS (crystal)
 O 0.5 0.25 0.125
`
	m := parseQEOK(t, inMono)
	closeVec(t, m.Cell.A, chem.Vec3{5, 0, 0}, 1e-12)
	closeVec(t, m.Cell.B, chem.Vec3{0, 6, 0}, 1e-12)
	sinB := math.Sqrt(1 - 0.04)
	closeVec(t, m.Cell.C, chem.Vec3{7 * 0.2, 0, 7 * sinB}, 1e-12)
}

func TestParseQENamelistCommentsAndArrayForms(t *testing.T) {
	// Subscripted namelists, array forms, and comments containing '/' or '&'.
	src := `! header comment / &not_a_nml
&CONTROL
  calculation = 'vc-relax',
  prefix = 'dir/with/!exclaim/and/slash',
  outdir = "./tmp",
  ! comment with / inside
/
&system
  ibrav = 0
  celldm(1) = 8.0D0
  nat = 1, ntyp = 1 ! trailing slash / in comment
&END
&CELL
  press = 0.0,
  cell_dofree = 'all',
&end
CELL_PARAMETERS (alat) ! vectors
  1 0 0
  0 1 0
  0 0 1
ATOMIC_SPECIES
  Si1 28.0855 Si.UPF ! species row comment
ATOMIC_POSITIONS
  Si1 0.25 0.5 0.75
`
	s := parseQEOK(t, src)
	if len(s.Diagnostics) != 1 || s.Diagnostics[0].Kind != chem.DiagnosticQEUnitDefault {
		t.Fatalf("expected deprecated bare ATOMIC_POSITIONS diagnostic, got %+v", s.Diagnostics)
	}
	scale := 8.0 * testBohrAng
	closeVec(t, s.Cell.A, chem.Vec3{scale, 0, 0}, 1e-12)
	closeVec(t, s.Atoms[0].Position, chem.Vec3{2 * testBohrAng, 4 * testBohrAng, 6 * testBohrAng}, 1e-12)
	if s.Atoms[0].Label != "Si1" || s.Atoms[0].Element != chem.ElementSi {
		t.Fatalf("unexpected label/element: %+v", s.Atoms[0])
	}
}

func TestParseQECellAndPositionUnits(t *testing.T) {
	cases := []struct {
		name     string
		cellUnit string
		posUnit  string
		celldm1  string
		aVal     string
		vecs     [3][3]float64
		pos      [3]float64
		wantA    chem.Vec3
		wantPos  chem.Vec3
		wantDiag bool
	}{
		{
			name:     "angstrom",
			cellUnit: "(angstrom)", posUnit: "(angstrom)",
			vecs:  [3][3]float64{{4, 0, 0}, {1, 5, 0}, {0.5, 0.25, 6}},
			pos:   [3]float64{0.4, 1.5, 0.6},
			wantA: chem.Vec3{4, 0, 0}, wantPos: chem.Vec3{0.4, 1.5, 0.6},
		},
		{
			name:     "bohr",
			cellUnit: "(bohr)", posUnit: "(bohr)",
			vecs:  [3][3]float64{{10, 0, 0}, {0, 20, 0}, {0, 0, 30}},
			pos:   [3]float64{1, 2, 3},
			wantA: chem.Vec3{10 * testBohrAng, 0, 0}, wantPos: chem.Vec3{testBohrAng, 2 * testBohrAng, 3 * testBohrAng},
		},
		{
			name:     "alat celldm",
			cellUnit: "(alat)", posUnit: "(alat)", celldm1: "10.0",
			vecs:  [3][3]float64{{1, 0, 0}, {0, 1.5, 0}, {0, 0, 2}},
			pos:   [3]float64{0.1, 0.2, 0.3},
			wantA: chem.Vec3{10 * testBohrAng, 0, 0}, wantPos: chem.Vec3{testBohrAng, 2 * testBohrAng, 3 * testBohrAng},
		},
		{
			name:     "alat A",
			cellUnit: "(ALAT)", posUnit: "(ALAT)", aVal: "4.0",
			vecs:  [3][3]float64{{1, 0, 0}, {0, 1.5, 0}, {0, 0, 2}},
			pos:   [3]float64{0.1, 0.2, 0.3},
			wantA: chem.Vec3{4, 0, 0}, wantPos: chem.Vec3{0.4, 0.8, 1.2},
		},
		{
			name:     "bare cell defaults alat",
			cellUnit: "", posUnit: "(alat)", celldm1: "10.0",
			vecs:  [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}},
			pos:   [3]float64{0.5, 0, 0},
			wantA: chem.Vec3{10 * testBohrAng, 0, 0}, wantPos: chem.Vec3{5 * testBohrAng, 0, 0}, wantDiag: true,
		},
		{
			name:     "bare cell defaults bohr",
			cellUnit: "", posUnit: "(bohr)",
			vecs:  [3][3]float64{{10, 0, 0}, {0, 10, 0}, {0, 0, 10}},
			pos:   [3]float64{1, 0, 0},
			wantA: chem.Vec3{10 * testBohrAng, 0, 0}, wantPos: chem.Vec3{testBohrAng, 0, 0}, wantDiag: true,
		},
		{
			name:     "bare positions default alat",
			cellUnit: "(angstrom)", posUnit: "",
			vecs:  [3][3]float64{{20 * testBohrAng, 0, 0}, {0, 20 * testBohrAng, 0}, {0, 0, 20 * testBohrAng}},
			pos:   [3]float64{0.25, 0.5, 0},
			wantA: chem.Vec3{20 * testBohrAng, 0, 0}, wantPos: chem.Vec3{5 * testBohrAng, 10 * testBohrAng, 0}, wantDiag: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sysExtra := ""
			if c.celldm1 != "" {
				sysExtra += "celldm(1)=" + c.celldm1 + ","
			}
			if c.aVal != "" {
				sysExtra += "A=" + c.aVal + ","
			}
			in := fmt.Sprintf(`&SYSTEM ibrav=0, nat=1, ntyp=1, %s /
CELL_PARAMETERS %s
  %g %g %g
  %g %g %g
  %g %g %g
ATOMIC_SPECIES
  C 12 C.UPF
ATOMIC_POSITIONS %s
  C %g %g %g
`, sysExtra, c.cellUnit, c.vecs[0][0], c.vecs[0][1], c.vecs[0][2],
				c.vecs[1][0], c.vecs[1][1], c.vecs[1][2], c.vecs[2][0], c.vecs[2][1], c.vecs[2][2],
				c.posUnit, c.pos[0], c.pos[1], c.pos[2])
			s := parseQEOK(t, in)
			closeVec(t, s.Cell.A, c.wantA, 1e-12)
			closeVec(t, s.Atoms[0].Position, c.wantPos, 1e-12)
			if !s.Atoms[0].HasFractional {
				t.Fatal("HasFractional must be true")
			}
			back := s.Cell.FractionalToCartesian(s.Atoms[0].Fractional)
			closeVec(t, back, s.Atoms[0].Position, 1e-12)
			if c.wantDiag && len(s.Diagnostics) == 0 {
				t.Fatal("expected unit default diagnostic")
			}
			if !c.wantDiag && len(s.Diagnostics) != 0 {
				t.Fatalf("unexpected diagnostics: %+v", s.Diagnostics)
			}
		})
	}

	// Explicit alat=value in CELL_PARAMETERS (pw.out style) also works in input.
	inExplicitAlat := `&SYSTEM ibrav=0, nat=1, ntyp=1 /
CELL_PARAMETERS (alat= 12.0)
  1 0 0
  0 1 0
  0 0 1
ATOMIC_SPECIES
  C 12 C.UPF
ATOMIC_POSITIONS (alat)
  C 0.5 0 0
`
	s := parseQEOK(t, inExplicitAlat)
	closeVec(t, s.Cell.A, chem.Vec3{12 * testBohrAng, 0, 0}, 1e-12)
	closeVec(t, s.Atoms[0].Position, chem.Vec3{6 * testBohrAng, 0, 0}, 1e-12)

	// ibrav=0 without celldm/A and bare ATOMIC_POSITIONS: alat falls back to |v1| in Bohr.
	inFallbackAlat := `&SYSTEM ibrav=0, nat=1, ntyp=1 /
CELL_PARAMETERS (bohr)
  10 0 0
  0 10 0
  0 0 10
ATOMIC_SPECIES
  C 12 C.UPF
ATOMIC_POSITIONS (alat)
  C 0.5 0 0
`
	s2 := parseQEOK(t, inFallbackAlat)
	closeVec(t, s2.Atoms[0].Position, chem.Vec3{5 * testBohrAng, 0, 0}, 1e-12)
}

func TestParseQEExpressions(t *testing.T) {
	in := `&SYSTEM ibrav=1, A=10.0, nat=4, ntyp=1 /
ATOMIC_SPECIES
 C 12 C.UPF
ATOMIC_POSITIONS (crystal)
 C 1/3 1/2*3^(-1/2) 0
 C 2^3^2 1d-1/2 -2^2
 C (-2)^2 2^-3 -(1+2)*3/4
 C +0.5 0 0 1 0 1
`
	// Last row intentionally has leading '+' in expression to be rejected; test valid first.
	inValid := strings.Replace(in, "+0.5", "3/2", 1)
	s := parseQEOK(t, inValid)
	// With A=10 Angstrom, cell A is 10 Angstrom; crystal coordinates map directly.
	closeVec(t, s.Atoms[0].Position, chem.Vec3{10.0 / 3, 10 * (0.5 / math.Sqrt(3)), 0}, 1e-12)
	closeVec(t, s.Atoms[1].Position, chem.Vec3{10 * 512, 10 * 0.05, 10 * -4}, 1e-12)
	closeVec(t, s.Atoms[2].Position, chem.Vec3{40, 10 * 0.125, -22.5}, 1e-12)
	closeVec(t, s.Atoms[3].Position, chem.Vec3{15, 0, 0}, 1e-12)

	// Leading '+' is rejected per official QE documentation.
	mustFailQE(t, strings.Replace(inValid, "C 3/2 0 0 1 0 1", "C +0.5 0 0 1 0 1", 1), "must not start with '+'")
}

func mustFailQE(t *testing.T, in string, wantSubstr string) *chem.ParseError {
	t.Helper()
	s, err := chem.ParseQE(context.Background(), strings.NewReader(in), chem.Limits{})
	if err == nil || s != nil {
		t.Fatalf("expected error for input containing %q, got s=%v err=%v", wantSubstr, s != nil, err)
	}
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected *ParseError, got %T: %v", err, err)
	}
	if pe.Format != "QE" {
		t.Fatalf("ParseError.Format = %q, want QE", pe.Format)
	}
	if wantSubstr != "" && !strings.Contains(err.Error(), wantSubstr) {
		t.Fatalf("error %q does not contain %q", err.Error(), wantSubstr)
	}
	return pe
}

func TestParseQERestrictedExpressionsErrors(t *testing.T) {
	base := func(x string) string {
		return `&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1 /
ATOMIC_SPECIES
 C 12 C.UPF
ATOMIC_POSITIONS (alat)
 C ` + x + ` 0 0
`
	}
	for _, expr := range []string{
		"1/0", "sin(1)", "1++", "1+", "(1+2", "1+2)", "0x10", "NaN", "Inf", "1_0",
		"(-1)^0.5", "1e999", "+0.5", "2^^3", "1.0.2", ".", ".e1", "1.e", strings.Repeat("1+", 200) + "1",
	} {
		t.Run(expr, func(t *testing.T) {
			pe := mustFailQE(t, base(expr), "")
			if pe.Line != 5 {
				t.Fatalf("expected error on line 5, got line %d col %d: %v", pe.Line, pe.Column, pe)
			}
			if pe.Column != fieldColInRow(" C "+expr+" 0 0", 1) {
				t.Fatalf("unexpected column %d in line %q", pe.Column, "C "+expr+" 0 0")
			}
		})
	}
}

func fieldColInRow(row string, target int) int {
	col := 1
	idx := 0
	inField := false
	for i := 0; i < len(row); i++ {
		if row[i] == ' ' || row[i] == '\t' {
			inField = false
			continue
		}
		if !inField {
			if idx == target {
				col = i + 1
				break
			}
			inField = true
			idx++
		}
	}
	return col
}

func TestParseQECardOrderAndErrors(t *testing.T) {
	goodPrefix := "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1 /\n"
	species := "ATOMIC_SPECIES\n  Si 28 Si.UPF\n"

	t.Run("positions before species", func(t *testing.T) {
		pe := mustFailQE(t, goodPrefix+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\n"+species, "ATOMIC_SPECIES must appear before")
		if pe.Line != 2 {
			t.Fatalf("expected line 2, got %d", pe.Line)
		}
	})
	t.Run("duplicate positions", func(t *testing.T) {
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "duplicate ATOMIC_POSITIONS")
	})
	t.Run("duplicate species card", func(t *testing.T) {
		mustFailQE(t, goodPrefix+species+species, "duplicate ATOMIC_SPECIES")
	})
	t.Run("duplicate species label", func(t *testing.T) {
		mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=2 /\nATOMIC_SPECIES\n Si 28 a.UPF\n Si 28 b.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "duplicate atomic species label")
	})
	t.Run("duplicate namelist and namelist after cards", func(t *testing.T) {
		mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1 /\n&system nat=2 /\n", "duplicate namelist")
		mustFailQE(t, "&CONTROL calculation='scf' /\n"+goodPrefix+species+"&CONTROL /\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "namelist must appear before cards")
	})
	t.Run("unterminated namelist", func(t *testing.T) {
		pe := mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1\n", "unterminated namelist")
		if pe.Line != 1 {
			t.Fatalf("expected line 1, got %d", pe.Line)
		}
	})
	t.Run("undeclared species in positions", func(t *testing.T) {
		pe := mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n H 0 0 0\n", "not declared in ATOMIC_SPECIES")
		if pe.Line != 5 || pe.Column != 2 {
			t.Fatalf("expected line 5 col 2, got line %d col %d", pe.Line, pe.Column)
		}
	})
	t.Run("cell parameters order with ibrav", func(t *testing.T) {
		cellCard := "CELL_PARAMETERS (angstrom)\n 5 0 0\n 0 5 0\n 0 0 5\n"
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\n"+cellCard, "must be absent")
		// CELL_PARAMETERS AFTER ATOMIC_POSITIONS for ibrav=0 is legal in QE.
		okIn := "&SYSTEM ibrav=0, nat=1, ntyp=1 /\n" + species + "ATOMIC_POSITIONS (crystal)\n Si 0.5 0.5 0.5\n" + cellCard
		s := parseQEOK(t, okIn)
		closeVec(t, s.Atoms[0].Position, chem.Vec3{2.5, 2.5, 2.5}, 1e-12)
		// ibrav=0 without CELL_PARAMETERS fails.
		mustFailQE(t, goodPrefix, "ATOMIC_POSITIONS")
		mustFailQE(t, "&SYSTEM ibrav=0, nat=1, ntyp=1 /\n"+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "CELL_PARAMETERS")
	})
	t.Run("explicit alat missing parameter", func(t *testing.T) {
		mustFailQE(t, "&SYSTEM ibrav=0, nat=1, ntyp=1 /\nCELL_PARAMETERS (alat)\n 1 0 0\n 0 1 0\n 0 0 1\n"+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "requires celldm(1) or A")
	})
	t.Run("lattice parameter specified twice", func(t *testing.T) {
		posCard := "ATOMIC_POSITIONS (alat)\n Si 0 0 0\n"
		mustFailQE(t, goodPrefix+"CELL_PARAMETERS (bohr)\n 10 0 0\n 0 10 0\n 0 0 10\n"+species+posCard, "must be absent")
		mustFailQE(t, "&SYSTEM ibrav=0, celldm(1)=10, nat=1, ntyp=1 /\nCELL_PARAMETERS (angstrom)\n 5 0 0\n 0 5 0\n 0 0 5\n"+species+"ATOMIC_POSITIONS (crystal)\n Si 0 0 0\n", "lattice parameter specified twice")
	})
	t.Run("invalid ibrav and celldm mixing", func(t *testing.T) {
		tail := species + "ATOMIC_POSITIONS (alat)\n Si 0 0 0\n"
		mustFailQE(t, "&SYSTEM ibrav=15, celldm(1)=10, nat=1, ntyp=1 /\n"+tail, "ibrav")
		mustFailQE(t, "&SYSTEM ibrav=-1, celldm(1)=10, nat=1, ntyp=1 /\n"+tail, "ibrav")
		mustFailQE(t, "&SYSTEM ibrav=4, celldm(1)=10, A=5, nat=1, ntyp=1 /\n"+tail, "do not specify both")
		mustFailQE(t, "&SYSTEM ibrav=4, A=5, celldm(3)=1.6, nat=1, ntyp=1 /\n"+tail, "do not specify both")
		mustFailQE(t, "&SYSTEM ibrav=14, A=5, B=6, C=7, cosAB=1.2, nat=1, ntyp=1 /\n"+tail, "cos")
		mustFailQE(t, "&SYSTEM ibrav=8, B=6, C=7, nat=1, ntyp=1 /\n"+tail, "A must be specified")
		mustFailQE(t, "&SYSTEM ibrav=5, celldm(1)=10, celldm(4)=-0.5, nat=1, ntyp=1 /\nATOMIC_SPECIES\n Si 28 Si.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "celldm(4)")
		mustFailQE(t, "&SYSTEM ibrav=12, celldm(1)=10, celldm(2)=1.2, celldm(3)=1.4, celldm(4)=1.0, nat=1, ntyp=1 /\nATOMIC_SPECIES\n Si 28 Si.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "celldm(4)")
		mustFailQE(t, "&SYSTEM ibrav=0, celldm(1)=10, celldm(7)=1, nat=1, ntyp=1 /\n", "out of range")
	})
	t.Run("unsupported crystal_sg and space_group", func(t *testing.T) {
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (crystal_sg)\n Si 0 0 0\n", "crystal_sg")
		mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1, space_group=225 /\n", "space_group")
	})
	t.Run("missing required namelist keys", func(t *testing.T) {
		mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, ntyp=1 /\n", "nat")
		mustFailQE(t, "&SYSTEM ibrav=1, celldm(1)=10, nat=1 /\n", "ntyp")
		mustFailQE(t, "&SYSTEM celldm(1)=10, nat=1, ntyp=1 /\nATOMIC_SPECIES\n Si 28 Si.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "ibrav")
		mustFailQE(t, species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "&SYSTEM")
		mustFailQE(t, goodPrefix+species, "ATOMIC_POSITIONS")
	})
	t.Run("bad column counts and flags", func(t *testing.T) {
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0 1 1\n", "4 or 7")
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n Si 0 0 0 1.5 1 1\n", "integer")
		mustFailQE(t, goodPrefix+species+"ATOMIC_POSITIONS (alat)\n Si NaN 0 0\n", "")
		mustFailQE(t, goodPrefix+"ATOMIC_SPECIES\n Si x Si.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "mass")
		mustFailQE(t, goodPrefix+"ATOMIC_SPECIES\n Si 28\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n", "pseudopotential")
	})
	t.Run("degenerate cell", func(t *testing.T) {
		mustFailQE(t, "&SYSTEM ibrav=0, nat=1, ntyp=1 /\nCELL_PARAMETERS (angstrom)\n 1 0 0\n 2 0 0\n 0 0 1\n"+species+"ATOMIC_POSITIONS (crystal)\n Si 0 0 0\n", "degenerate")
	})
	t.Run("other cards ignored", func(t *testing.T) {
		in := goodPrefix + species + `K_POINTS automatic
 4 4 4 0 0 0
ATOMIC_POSITIONS (alat)
 Si 0.1 0.2 0.3
ATOMIC_FORCES
 Si 0.0 0.0 0.0
HUBBARD (ortho-atomic)
 U Si-3d 4.0
`
		s := parseQEOK(t, in)
		if len(s.Atoms) != 1 {
			t.Fatalf("atoms = %d, want 1", len(s.Atoms))
		}
	})
}

type qeCancelAfterReader struct {
	r      *strings.Reader
	ctx    context.Context
	cancel context.CancelFunc
	calls  int
	after  int
}

func (c *qeCancelAfterReader) Read(p []byte) (int, error) {
	c.calls++
	if c.calls >= c.after {
		c.cancel()
	}
	return c.r.Read(p)
}

func TestParseQELimitsCancellationAndErrors(t *testing.T) {
	valid := "&SYSTEM ibrav=1, celldm(1)=10, nat=2, ntyp=1 /\nATOMIC_SPECIES\n Si 28 Si.UPF\nATOMIC_POSITIONS (alat)\n Si 0 0 0\n Si 0.5 0.5 0.5\n"

	t.Run("negative limits", func(t *testing.T) {
		_, err := chem.ParseQE(context.Background(), strings.NewReader(valid), chem.Limits{MaxAtoms: -1})
		if err == nil {
			t.Fatal("expected negative limits error")
		}
	})
	t.Run("MaxAtoms before allocation", func(t *testing.T) {
		_, err := chem.ParseQE(context.Background(), strings.NewReader(valid), chem.Limits{MaxAtoms: 1})
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Limit != 1 {
			t.Fatalf("expected MaxAtoms LimitError, got %v", err)
		}
	})
	t.Run("MaxBytes", func(t *testing.T) {
		multi := strings.Repeat("! padding line\n", 50) + valid
		_, err := chem.ParseQE(context.Background(), strings.NewReader(multi), chem.Limits{MaxBytes: 200, MaxAtoms: 10})
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError, got %v", err)
		}
	})
	t.Run("nil arguments and cancelled context", func(t *testing.T) {
		var nilCtx context.Context
		if _, err := chem.ParseQE(nilCtx, strings.NewReader(valid), chem.Limits{}); err == nil {
			t.Fatal("expected nil context error")
		}
		if _, err := chem.ParseQE(context.Background(), nil, chem.Limits{}); err == nil {
			t.Fatal("expected nil reader error")
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := chem.ParseQE(ctx, strings.NewReader(valid), chem.Limits{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
	t.Run("mid-stream cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cr := &qeCancelAfterReader{r: strings.NewReader(strings.Repeat("! padding comment line for reading\n", 500) + valid), ctx: ctx, cancel: cancel, after: 3}
		_, err := chem.ParseQE(ctx, cr, chem.Limits{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled mid-stream, got %v", err)
		}
	})
	t.Run("line length limit", func(t *testing.T) {
		longLine := "&SYSTEM ibrav=1, celldm(1)=10, nat=1, ntyp=1, prefix='" + strings.Repeat("a", 200) + "' /\n"
		_, err := chem.ParseQE(context.Background(), strings.NewReader(longLine), chem.Limits{MaxBytes: 150})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || !strings.Contains(err.Error(), "maximum length") {
			t.Fatalf("expected line length ParseError bounded by MaxBytes, got %v", err)
		}
	})
}

func mustFailQEOut(t *testing.T, in string, lim chem.Limits, wantSubstr string) *chem.ParseError {
	t.Helper()
	s, err := chem.ParseQEOutput(context.Background(), strings.NewReader(in), lim)
	if err == nil || s != nil {
		t.Fatalf("expected ParseQEOutput error (%q), got s=%v err=%v", wantSubstr, s != nil, err)
	}
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected *ParseError, got %T: %v", err, err)
	}
	if pe.Format != "QEOUT" {
		t.Fatalf("Format = %q, want QEOUT", pe.Format)
	}
	if wantSubstr != "" && !strings.Contains(err.Error(), wantSubstr) {
		t.Fatalf("error %q does not contain %q", err.Error(), wantSubstr)
	}
	return pe
}

func TestParseQEOutputLastCompleteBlockAndUnits(t *testing.T) {
	header := `     Program PWSCF v.7.3 starts
     lattice parameter (alat)  =      10.0000  a.u.
     unit-cell volume          =    1000.0000 (a.u.)^3
     number of atoms/cell      =             2
     crystal axes: (cart. coord. in units of alat)
               a(1) = (   1.000000,   0.000000,   0.000000 )
               a(2) = (   0.000000,   1.000000,   0.000000 )
               a(3) = (   0.000000,   0.000000,   1.000000 )
`
	firstBlock := `Begin final coordinates
CELL_PARAMETERS (alat= 10.00000000)
 1.0 0.0 0.0
 0.0 1.0 0.0
 0.0 0.0 1.0

ATOMIC_POSITIONS (crystal)
 Si 0.0 0.0 0.0
 Si 0.25 0.25 0.25
End final coordinates
`
	secondBlock := `
Begin final coordinates
     new unit-cell volume =    1215.50682 a.u.^3 (   180.10786 Ang^3 )
     density =       2.32919 g/cm^3

CELL_PARAMETERS (alat= 12.00000000)
 1.0 0.0 0.0
 0.0 1.0 0.0
 0.0 0.0 1.0

ATOMIC_POSITIONS (crystal)
 Si   0.1000000000   0.2000000000   0.3000000000
 Si   0.4000000000   0.5000000000   0.6000000000  0 1 0
End final coordinates

Atomic positions rescaled with new alat:
`
	truncatedTail := `Begin final coordinates
CELL_PARAMETERS (alat= 99.00000000)
`
	s, err := chem.ParseQEOutput(context.Background(), strings.NewReader(header+firstBlock+secondBlock+truncatedTail), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseQEOutput failed: %v", err)
	}
	// CELL_PARAMETERS alat=12 Bohr -> A = 12 Bohr in Angstrom.
	closeVec(t, s.Cell.A, chem.Vec3{12 * testBohrAng, 0, 0}, 1e-10)
	closeVec(t, s.Atoms[0].Position, chem.Vec3{1.2 * testBohrAng, 2.4 * testBohrAng, 3.6 * testBohrAng}, 1e-9)
	closeVec(t, chem.Vec3(s.Atoms[1].Fractional), chem.Vec3{0.4, 0.5, 0.6}, 1e-12)
	closeVec(t, s.Cell.FractionalToCartesian(s.Atoms[1].Fractional), s.Atoms[1].Position, 1e-12)
	if len(s.Atoms) != 2 || s.Atoms[1].ID != 1 || s.Atoms[1].SourceSite != 1 || !s.Cell.Periodic[2] {
		t.Fatalf("unexpected structure metadata: %+v", s)
	}
	if len(s.Diagnostics) != 0 {
		t.Fatalf("no inheritance diagnostic expected with explicit CELL_PARAMETERS: %+v", s.Diagnostics)
	}

	// alat positions in output: values are multiples of alat in Bohr.
	outAlatPos := header + `Begin final coordinates
CELL_PARAMETERS (alat= 10.0)
 1 0 0
 0 1 0
 0 0 1
ATOMIC_POSITIONS (alat)
 Si 0.1 0.2 0.3
 Si 0.4 0.5 0.6
End final coordinates
`
	s2, err := chem.ParseQEOutput(context.Background(), strings.NewReader(outAlatPos), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseQEOutput alat failed: %v", err)
	}
	closeVec(t, s2.Atoms[0].Position, chem.Vec3{1 * testBohrAng, 2 * testBohrAng, 3 * testBohrAng}, 1e-9)

	// angstrom and bohr variants in output.
	for _, unit := range []string{"angstrom", "bohr"} {
		outUnit := header + "Begin final coordinates\nCELL_PARAMETERS (" + unit + ")\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_POSITIONS (" + unit + ")\n Si 1 2 3\n Si 4 5 6\nEnd final coordinates\n"
		su, err := chem.ParseQEOutput(context.Background(), strings.NewReader(outUnit), chem.Limits{})
		if err != nil {
			t.Fatalf("unit %s failed: %v", unit, err)
		}
		scale := 1.0
		if unit == "bohr" {
			scale = testBohrAng
		}
		closeVec(t, su.Cell.A, chem.Vec3{10 * scale, 0, 0}, 1e-12)
		closeVec(t, su.Atoms[0].Position, chem.Vec3{scale, 2 * scale, 3 * scale}, 1e-12)
	}
}

func TestParseQEOutputLatticeInheritance(t *testing.T) {
	// Fixed-cell relax output: final block has no CELL_PARAMETERS.
	out := `     lattice parameter (alat)  =       7.5000  a.u.
     number of atoms/cell      =             1
     crystal axes: (cart. coord. in units of alat)
               a(1) = (   1.000000,   0.000000,   0.000000 )
               a(2) = (   0.000000,   1.000000,   0.000000 )
               a(3) = (   0.000000,   0.000000,   1.000000 )
     reciprocal axes: (cart. coord. in units 2 pi/alat)
               b(1) = (   6.283185,   0.000000,   0.000000 )

Begin final coordinates
ATOMIC_POSITIONS (crystal)
 Si   0.2500000000   0.5000000000   0.7500000000
End final coordinates
`
	s, err := chem.ParseQEOutput(context.Background(), strings.NewReader(out), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseQEOutput inheritance failed: %v", err)
	}
	found := false
	for _, d := range s.Diagnostics {
		if d.Kind == chem.DiagnosticQELatticeInherited {
			found = true
			if d.Line != 3 {
				t.Fatalf("diagnostic line = %d, want 3 (crystal axes line)", d.Line)
			}
		}
	}
	if !found {
		t.Fatalf("missing DiagnosticQELatticeInherited in %+v", s.Diagnostics)
	}
	// Inherited cell: 7.5 bohr along each axis.
	alatAng := 7.5 * testBohrAng
	closeVec(t, s.Cell.A, chem.Vec3{alatAng, 0, 0}, 1e-10)
	closeVec(t, s.Atoms[0].Position, chem.Vec3{0.25 * alatAng, 0.5 * alatAng, 0.75 * alatAng}, 1e-10)
	closeVec(t, chem.Vec3(s.Atoms[0].Fractional), chem.Vec3{0.25, 0.5, 0.75}, 1e-12)

	// Inherited lattice + ATOMIC_POSITIONS (alat).
	out2 := strings.Replace(out, "ATOMIC_POSITIONS (crystal)\n Si   0.2500000000   0.5000000000   0.7500000000", "ATOMIC_POSITIONS (alat)\n Si 0.5 1.0 1.5", 1)
	s2, err := chem.ParseQEOutput(context.Background(), strings.NewReader(out2), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseQEOutput inherited alat failed: %v", err)
	}
	closeVec(t, s2.Atoms[0].Position, chem.Vec3{0.5 * alatAng, 1.0 * alatAng, 1.5 * alatAng}, 1e-10)
}

func TestParseQEOutputErrorsAndLimits(t *testing.T) {
	mustFailQEOut(t, "", chem.Limits{}, "no complete Begin final coordinates")
	mustFailQEOut(t, "scf converged in 10 iterations\n", chem.Limits{}, "no complete")
	mustFailQEOut(t, "Begin final coordinates\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\n", chem.Limits{}, "no complete")
	pe := mustFailQEOut(t, "Begin final coordinates\nnew unit-cell volume = 1\nEnd final coordinates\n", chem.Limits{}, "ATOMIC_POSITIONS")
	if pe.Line != 1 {
		t.Fatalf("expected Begin line 1 for missing ATOMIC_POSITIONS, got %d", pe.Line)
	}
	mustFailQEOut(t, `lattice parameter (alat)  = 10.0 a.u.
crystal axes: (cart. coord. in units of alat)
 a(1) = (1, 0, 0)
 a(2) = (0, 1, 0)
 a(3) = (0, 0, 1)
Begin final coordinates
ATOMIC_POSITIONS (angstrom)
 Si bad 0 0
End final coordinates
`, chem.Limits{}, "invalid coordinate")

	// nat mismatch from summary header.
	mustFailQEOut(t, `number of atoms/cell      =             2
lattice parameter (alat)  = 10.0 a.u.
crystal axes: (cart. coord. in units of alat)
 a(1) = (1, 0, 0)
 a(2) = (0, 1, 0)
 a(3) = (0, 0, 1)
Begin final coordinates
ATOMIC_POSITIONS (angstrom)
 Si 0 0 0
End final coordinates
`, chem.Limits{}, "expected number of atoms/cell")

	// No CELL_PARAMETERS and no crystal axes to inherit.
	mustFailQEOut(t, "Begin final coordinates\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\nEnd final coordinates\n", chem.Limits{}, "omits CELL_PARAMETERS")

	// ATOMIC_POSITIONS (alat) without known alat.
	mustFailQEOut(t, "Begin final coordinates\nCELL_PARAMETERS (angstrom)\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_POSITIONS (alat)\n Si 0 0 0\nEnd final coordinates\n", chem.Limits{}, "alat is not available")

	// Zero atoms block.
	mustFailQEOut(t, "Begin final coordinates\nCELL_PARAMETERS (angstrom)\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_POSITIONS (angstrom)\nEnd final coordinates\n", chem.Limits{}, "no atoms")

	// Degenerate explicit CELL_PARAMETERS.
	mustFailQEOut(t, "Begin final coordinates\nCELL_PARAMETERS (angstrom)\n 1 0 0\n 2 0 0\n 0 0 1\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\nEnd final coordinates\n", chem.Limits{}, "degenerate")

	// Duplicate CELL_PARAMETERS inside selected block.
	mustFailQEOut(t, "Begin final coordinates\nCELL_PARAMETERS (angstrom)\n 10 0 0\n 0 10 0\n 0 0 10\nCELL_PARAMETERS (angstrom)\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\nEnd final coordinates\n", chem.Limits{}, "duplicate CELL_PARAMETERS")

	// Limits.
	validOut := "Begin final coordinates\nCELL_PARAMETERS (angstrom)\n 10 0 0\n 0 10 0\n 0 0 10\nATOMIC_POSITIONS (angstrom)\n Si 0 0 0\n Si 1 1 1\nEnd final coordinates\n"
	_, err := chem.ParseQEOutput(context.Background(), strings.NewReader(validOut), chem.Limits{MaxAtoms: 1})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
		t.Fatalf("expected MaxAtoms LimitError, got %v", err)
	}
	multiOut := strings.Repeat("! padding output line\n", 40) + validOut
	_, err = chem.ParseQEOutput(context.Background(), strings.NewReader(multiOut), chem.Limits{MaxBytes: 200})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("expected MaxBytes LimitError, got %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseQEOutput(ctx, strings.NewReader(validOut), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	var nilCtx context.Context
	if _, err := chem.ParseQEOutput(nilCtx, strings.NewReader(validOut), chem.Limits{}); err == nil {
		t.Fatal("expected nil context error")
	}
	if _, err := chem.ParseQEOutput(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("expected nil reader error")
	}
}
