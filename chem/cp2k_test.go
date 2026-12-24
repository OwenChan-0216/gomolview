package chem_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

const cp2kTestBohr = 0.529177210903

func cp2kWrap(cell, coord, extraSub string) string {
	return "&FORCE_EVAL\n  &SUBSYS\n" + cell + "\n" + coord + "\n" + extraSub + "\n  &END SUBSYS\n&END FORCE_EVAL\n"
}

func cp2kVecNear(a, b chem.Vec3, tol float64) bool {
	for i := 0; i < 3; i++ {
		if math.Abs(a[i]-b[i]) > tol {
			return false
		}
	}
	return true
}

func TestParseCP2KOfficialWater(t *testing.T) {
	input := `&GLOBAL
  PROJECT h2o
  RUN_TYPE ENERGY
&END GLOBAL

&FORCE_EVAL
  METHOD Quickstep
  &DFT
    BASIS_SET_FILE_NAME BASIS_MOLOPT
    POTENTIAL_FILE_NAME GTH_POTENTIALS
    &MGRID
      CUTOFF 400
      REL_CUTOFF 50
    &END MGRID
    &POISSON
      PERIODIC NONE
      PSOLVER MT
    &END POISSON
    &SCF
      EPS_SCF 1.0E-6
      MAX_SCF 50
    &END SCF
    &XC
      &XC_FUNCTIONAL PBE
      &END XC_FUNCTIONAL
    &END XC
  &END DFT
  &SUBSYS
    &CELL
      ABC 10.0 10.0 10.0
      PERIODIC NONE
    &END CELL
    &COORD
      O  5.0000  5.0000  5.0000
      H  5.7586  5.0000  5.5043
      H  4.2414  5.0000  5.5043
    &END COORD
    &KIND O
      BASIS_SET DZVP-MOLOPT-GTH
      POTENTIAL GTH-PBE-q6
    &END KIND
    &KIND H
      BASIS_SET DZVP-MOLOPT-GTH
      POTENTIAL GTH-PBE-q1
    &END KIND
  &END SUBSYS
&END FORCE_EVAL
`
	s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseCP2K: %v", err)
	}
	if s.Cell == nil {
		t.Fatal("expected non-nil Cell")
	}
	if s.Cell.Periodic != ([3]bool{}) {
		t.Fatalf("CELL PERIODIC NONE should give all-false periodicity, got %v", s.Cell.Periodic)
	}
	if !cp2kVecNear(s.Cell.A, chem.Vec3{10, 0, 0}, 1e-12) ||
		!cp2kVecNear(s.Cell.B, chem.Vec3{0, 10, 0}, 1e-12) ||
		!cp2kVecNear(s.Cell.C, chem.Vec3{0, 0, 10}, 1e-12) {
		t.Fatalf("unexpected cell vectors: %+v", s.Cell)
	}
	wantElem := []chem.Element{chem.ElementO, chem.ElementH, chem.ElementH}
	wantPos := []chem.Vec3{{5, 5, 5}, {5.7586, 5, 5.5043}, {4.2414, 5, 5.5043}}
	if len(s.Atoms) != 3 || len(s.Bonds) != 0 {
		t.Fatalf("expected 3 atoms and 0 bonds, got %d atoms, %d bonds", len(s.Atoms), len(s.Bonds))
	}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
			t.Fatalf("unexpected atom identity: %+v", a)
		}
		if a.Element != wantElem[i] || !cp2kVecNear(a.Position, wantPos[i], 1e-12) {
			t.Fatalf("atom %d element/position mismatch: %+v", i, a)
		}
		if !a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected atom flags: %+v", a)
		}
	}
	if s.Atoms[1].Label != "H" {
		t.Fatalf("Label should be kind name, got %q", s.Atoms[1].Label)
	}
}

func TestParseCP2KCellFormsUnitsAndPeriodic(t *testing.T) {
	t.Run("ABC with angles and aliases", func(t *testing.T) {
		cell := "&CELL\n  ABC 10 20 30\n  ALPHA_BETA_GAMMA 60 70 80\n&END CELL"
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		want, err := chem.NewLattice(10, 20, 30, 60, 70, 80)
		if err != nil {
			t.Fatal(err)
		}
		if !cp2kVecNear(s.Cell.A, want.A, 1e-12) || !cp2kVecNear(s.Cell.B, want.B, 1e-12) || !cp2kVecNear(s.Cell.C, want.C, 1e-12) {
			t.Fatalf("cell mismatch: got %+v want %+v", s.Cell, want)
		}
		if s.Cell.Periodic != [3]bool{true, true, true} {
			t.Fatalf("default PERIODIC should be XYZ, got %v", s.Cell.Periodic)
		}

		rad := math.Pi / 180
		cell2 := "&CELL\n  abc 10 20 30\n  angles [rad] " + fmt.Sprint(60*rad) + " " + fmt.Sprint(70*rad) + " " + fmt.Sprint(80*rad) + "\n  periodic yz\n  symmetry none\n&END CELL"
		s2, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell2, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if !cp2kVecNear(s2.Cell.A, want.A, 1e-12) || !cp2kVecNear(s2.Cell.B, want.B, 1e-12) || !cp2kVecNear(s2.Cell.C, want.C, 1e-12) {
			t.Fatalf("rad angles mismatch: got %+v want %+v", s2.Cell, want)
		}
		if s2.Cell.Periodic != [3]bool{false, true, true} {
			t.Fatalf("PERIODIC yz mismatch: %v", s2.Cell.Periodic)
		}
	})

	t.Run("ABC precedence over vectors", func(t *testing.T) {
		cell := "&CELL\n  A 1 2 3\n  ABC 5 6 7\n&END CELL"
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if !cp2kVecNear(s.Cell.A, chem.Vec3{5, 0, 0}, 1e-12) {
			t.Fatalf("ABC should take precedence over A/B/C: %+v", s.Cell.A)
		}
	})

	t.Run("explicit vectors keep orientation", func(t *testing.T) {
		cell := "&CELL\n  A 0 4 0\n  B -5 0 0\n  C 1 2 3\n  PERIODIC XZ\n&END CELL"
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if !cp2kVecNear(s.Cell.A, chem.Vec3{0, 4, 0}, 1e-12) ||
			!cp2kVecNear(s.Cell.B, chem.Vec3{-5, 0, 0}, 1e-12) ||
			!cp2kVecNear(s.Cell.C, chem.Vec3{1, 2, 3}, 1e-12) {
			t.Fatalf("explicit vectors were not preserved: %+v", s.Cell)
		}
		if s.Cell.Periodic != [3]bool{true, false, true} {
			t.Fatalf("PERIODIC XZ mismatch: %v", s.Cell.Periodic)
		}
	})

	t.Run("PERIODIC table", func(t *testing.T) {
		cases := map[string][3]bool{
			"XYZ": {true, true, true}, "NONE": {}, "X": {true, false, false}, "y": {false, true, false},
			"Z": {false, false, true}, "XY": {true, true, false}, "xz": {true, false, true}, "YZ": {false, true, true},
		}
		for p, want := range cases {
			cell := "&CELL\n  ABC 5 5 5\n  PERIODIC " + p + "\n&END CELL"
			s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
			if err != nil {
				t.Fatalf("PERIODIC %s: %v", p, err)
			}
			if s.Cell.Periodic != want {
				t.Fatalf("PERIODIC %s: got %v want %v", p, s.Cell.Periodic, want)
			}
		}
	})

	t.Run("length units", func(t *testing.T) {
		cases := []struct {
			line string
			want [3]float64
		}{
			{"ABC [bohr] 2 4 6", [3]float64{2 * cp2kTestBohr, 4 * cp2kTestBohr, 6 * cp2kTestBohr}},
			{"ABC [length] 2 2 2", [3]float64{2 * cp2kTestBohr, 2 * cp2kTestBohr, 2 * cp2kTestBohr}},
			{"ABC 1 [nm] 2 3", [3]float64{1, 20, 30}},
			{"ABC [Bohr] 2 [Angstrom] 10 20", [3]float64{2 * cp2kTestBohr, 10, 20}},
			{"ABC [m] 1e-10 2e-10 3e-10", [3]float64{1, 2, 3}},
			{"ABC [pm] 100 200 300", [3]float64{1, 2, 3}},
		}
		for _, tc := range cases {
			cell := "&CELL\n  " + tc.line + "\n&END CELL"
			s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, "&COORD\nC 0 0 0\n&END COORD", "")), chem.Limits{})
			if err != nil {
				t.Fatalf("%s: %v", tc.line, err)
			}
			if !cp2kVecNear(s.Cell.A, chem.Vec3{tc.want[0], 0, 0}, 1e-12) ||
				!cp2kVecNear(s.Cell.B, chem.Vec3{0, tc.want[1], 0}, 1e-12) ||
				!cp2kVecNear(s.Cell.C, chem.Vec3{0, 0, tc.want[2]}, 1e-12) {
				t.Fatalf("%s: got %+v want %+v", tc.line, s.Cell, tc.want)
			}
		}
	})
}

func TestParseCP2KCoordUnitsScaledAndKinds(t *testing.T) {
	input := cp2kWrap(
		"&CELL\nABC 10 20 30\n&END CELL",
		"&COORD\nUNIT bohr\nC1 1 2 3 molA extra ignored\n&END COORD",
		"&KIND C1\nELEMENT C\nBASIS_SET DZVP\n&END KIND",
	)
	s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	wantPos := chem.Vec3{cp2kTestBohr, 2 * cp2kTestBohr, 3 * cp2kTestBohr}
	if s.Atoms[0].Element != chem.ElementC || s.Atoms[0].Label != "C1" || !cp2kVecNear(s.Atoms[0].Position, wantPos, 1e-12) {
		t.Fatalf("UNIT bohr atom mismatch: %+v", s.Atoms[0])
	}
	frac, err := s.Cell.CartesianToFractional(wantPos)
	if err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 3; k++ {
		if math.Abs(s.Atoms[0].Fractional[k]-frac[k]) > 1e-12 {
			t.Fatalf("fractional mismatch: got %v want %v", s.Atoms[0].Fractional, frac)
		}
	}

	// SCALED with explicit vectors and multiple kinds with case-sensitive names.
	input2 := cp2kWrap(
		"&CELL\nA 4 0 0\nB 1 5 0\nC 0 2 6\nPERIODIC NONE\n&END CELL",
		"&COORD\nSCALED\nC1 0.5 0 0\nC2 0 0.5 0\nSi 0 0 0.25\n&END",
		"&KIND C1\nELEMENT C\n&END KIND\n&KIND C2\nELEMENT_SYMBOL O\n&END KIND\n&KIND Si\nMASS 28\n&END KIND",
	)
	s2, err := chem.ParseCP2K(context.Background(), strings.NewReader(input2), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Atoms) != 3 {
		t.Fatalf("expected 3 atoms, got %d", len(s2.Atoms))
	}
	wantElems := []chem.Element{chem.ElementC, chem.ElementO, chem.ElementSi}
	for i, a := range s2.Atoms {
		if a.Element != wantElems[i] {
			t.Fatalf("atom %d element = %v, want %v", i, a.Element, wantElems[i])
		}
		if !a.HasFractional || !cp2kVecNear(a.Position, s2.Cell.FractionalToCartesian(a.Fractional), 1e-12) {
			t.Fatalf("scaled position/fractional mismatch: %+v", a)
		}
	}

	// COORD UNIT [nm] and SCALED OFF; ELEMENT D maps to H when omitted kind uses D symbol.
	input3 := cp2kWrap(
		"&CELL\nABC [nm] 1 1 1\n&END CELL",
		"&COORD\nUNIT [nm]\nSCALED OFF\nD 0.1 0.2 0.3\n&END COORD",
		"",
	)
	s3, err := chem.ParseCP2K(context.Background(), strings.NewReader(input3), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if s3.Atoms[0].Element != chem.ElementH || !cp2kVecNear(s3.Atoms[0].Position, chem.Vec3{1, 2, 3}, 1e-12) {
		t.Fatalf("D kind and nm unit mismatch: %+v", s3.Atoms[0])
	}
}

func TestParseCP2KExpressions(t *testing.T) {
	cell := "&CELL\n  A 0.3*COS(60) SIN(30) -SQRT(3)/2\n  B TAN(45) EXP(0) LOG10(100)\n  C 1D-1 1.0D1 2/3\n&END CELL"
	coord := "&COORD\nUNIT angstrom\nC 2*0.5 +1.5 1.0d-1\n&END COORD"
	s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap(cell, coord, "")), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !cp2kVecNear(s.Cell.A, chem.Vec3{0.15, 0.5, -math.Sqrt(3) / 2}, 1e-12) {
		t.Fatalf("A vector expression mismatch: %+v", s.Cell.A)
	}
	if !cp2kVecNear(s.Cell.B, chem.Vec3{1, 1, 2}, 1e-12) {
		t.Fatalf("B vector expression mismatch: %+v", s.Cell.B)
	}
	if !cp2kVecNear(s.Cell.C, chem.Vec3{0.1, 10, 2.0 / 3.0}, 1e-12) {
		t.Fatalf("C vector expression mismatch: %+v", s.Cell.C)
	}
	if !cp2kVecNear(s.Atoms[0].Position, chem.Vec3{1, 1.5, 0.1}, 1e-12) {
		t.Fatalf("coord expression mismatch: %+v", s.Atoms[0].Position)
	}

	badExprs := []string{
		"1+2", "1-2", "1**2", "(2)*3", "cos(60)", "Cos(60)", "ASIN(0.5)", "PI",
		"COS(1/2)", "COS(SIN(30))", "COS(60", "COS(60))", "1/0", "SQRT(-1)", "LOG(0)",
		"LOG10(-5)", "EXP(10000)", "1e999", "NaN", "Inf", "-Inf", "0x10", "1_0", "2x",
		"COS()", "1**", "*2", "2*", "--2",
	}
	for _, expr := range badExprs {
		badCoord := "&COORD\nC " + expr + " 0 0\n&END COORD"
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(cp2kWrap("&CELL\nABC 10 10 10\n&END CELL", badCoord, "")), chem.Limits{})
		if err == nil || s != nil {
			t.Fatalf("expression %q: expected error with nil structure, got %v (s=%v)", expr, err, s)
		}
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Format != "CP2K" {
			t.Fatalf("expression %q: expected CP2K *ParseError, got %T (%v)", expr, err, err)
		}
	}
}

func TestParseCP2KPreprocessorAndSyntax(t *testing.T) {
	valid := `# comment
@set l 5
@SET factor 2
&FORCE_EVAL
  &SUBSYS
    &CELL
      ABC $l ${l} ${unset-6} \
        # comment inside continuation
      &END CELL
    &COORD
      A ${factor} 0.0 ${undef-default}
    &END COORD
    &KIND A
      ELEMENT H
    &END KIND
  &END SUBSYS
&END FORCE_EVAL
`
	// Use clean numeric coordinates without braces in numeric expressions.
	valid = strings.Replace(valid, "A ${factor} 0.0 ${undef-default}", "A ${factor} 0.0 ${undef-1}", 1)
	s, err := chem.ParseCP2K(context.Background(), strings.NewReader(valid), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !cp2kVecNear(s.Cell.A, chem.Vec3{5, 0, 0}, 1e-12) || !cp2kVecNear(s.Cell.B, chem.Vec3{0, 5, 0}, 1e-12) || !cp2kVecNear(s.Cell.C, chem.Vec3{0, 0, 6}, 1e-12) {
		t.Fatalf("unexpected cell from @SET: %+v", s.Cell)
	}
	if !cp2kVecNear(s.Atoms[0].Position, chem.Vec3{2, 0, 1}, 1e-12) || s.Atoms[0].Element != chem.ElementH {
		t.Fatalf("unexpected atom from @SET: %+v", s.Atoms[0])
	}

	// ${v-5} when v is defined as 0 must expand to 0; keyword name via variable.
	zeroCase := `@SET v 0
@SET kw ABC
&FORCE_EVAL
&SUBSYS
&CELL
$kw ${w-4} 5 6
&END
&COORD
H ${v-5} 0 0
&END
&END
&END
`
	s2, err := chem.ParseCP2K(context.Background(), strings.NewReader(zeroCase), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !cp2kVecNear(s2.Cell.A, chem.Vec3{4, 0, 0}, 1e-12) || !cp2kVecNear(s2.Cell.B, chem.Vec3{0, 5, 0}, 1e-12) || s2.Atoms[0].Position[0] != 0 {
		t.Fatalf("${v-5} default/defined behavior mismatch: %+v, %+v", s2.Cell.A, s2.Atoms[0].Position)
	}

	// CRLF line endings and extra whitespace.
	crlf := strings.ReplaceAll(cp2kWrap("&CELL\nABC 4 5 6\n&END CELL", "&COORD\nHe 1 2 3\n&END COORD", ""), "\n", "\r\n")
	s3, err := chem.ParseCP2K(context.Background(), strings.NewReader(crlf), chem.Limits{})
	if err != nil || s3.Atoms[0].Element != chem.ElementHe {
		t.Fatalf("CRLF parse failed: %v", err)
	}
}

func TestParseCP2KRejections(t *testing.T) {
	cellOK := "&CELL\nABC 10 10 10\n&END CELL"
	coordOK := "&COORD\nC 0 0 0\n&END COORD"
	wrapOK := func(c, co, ex string) string { return cp2kWrap(c, co, ex) }

	cases := []struct {
		name  string
		input string
	}{
		{"no force eval", "&GLOBAL\nPROJECT x\n&END GLOBAL\n"},
		{"two force evals", cp2kWrap(cellOK, coordOK, "") + cp2kWrap(cellOK, coordOK, "")},
		{"nested force eval", "&OUTER\n" + cp2kWrap(cellOK, coordOK, "") + "&END OUTER\n"},
		{"two subsys", "&FORCE_EVAL\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&END FORCE_EVAL\n"},
		{"subsys outside force eval", "&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n" + cp2kWrap(cellOK, coordOK, "")},
		{"subsys not direct child", "&FORCE_EVAL\n&WRAP\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&END WRAP\n&END FORCE_EVAL\n"},
		{"missing subsys", "&FORCE_EVAL\nMETHOD QS\n&END FORCE_EVAL\n"},
		{"missing cell", cp2kWrap("", coordOK, "")},
		{"two cells", cp2kWrap(cellOK+"\n"+cellOK, coordOK, "")},
		{"missing coord", cp2kWrap(cellOK, "", "")},
		{"two coord sections", cp2kWrap(cellOK, coordOK+"\n"+coordOK, "")},
		{"empty coord", cp2kWrap(cellOK, "&COORD\n# nothing\n&END COORD", "")},
		{"cell file name", cp2kWrap("&CELL\nABC 10 10 10\nCELL_FILE_NAME cell.cif\n&END CELL", coordOK, "")},
		{"cell file format CIF", cp2kWrap("&CELL\nABC 10 10 10\nCELL_FILE_FORMAT CIF\n&END CELL", coordOK, "")},
		{"cell file format EXTXYZ", cp2kWrap("&CELL\nABC 10 10 10\nCELL_FILE_FORMAT EXTXYZ\n&END CELL", coordOK, "")},
		{"cell file format no value", cp2kWrap("&CELL\nABC 10 10 10\nCELL_FILE_FORMAT\n&END CELL", coordOK, "")},
		{"topology coord file name", wrapOK(cellOK, coordOK, "&TOPOLOGY\nCOORD_FILE_NAME pos.xyz\n&END TOPOLOGY")},
		{"topology COORD_FILE alias", wrapOK(cellOK, coordOK, "&TOPOLOGY\nCOORD_FILE \"a.xyz\"\n&END TOPOLOGY")},
		{"topology coord format XYZ", wrapOK(cellOK, coordOK, "&TOPOLOGY\nCOORD_FILE_FORMAT XYZ\n&END TOPOLOGY")},
		{"topology COORDINATE alias PDB", wrapOK(cellOK, coordOK, "&TOPOLOGY\nCOORDINATE PDB\n&END TOPOLOGY")},
		{"topology file name even with OFF format", wrapOK(cellOK, coordOK, "&TOPOLOGY\nCOORD_FILE_FORMAT OFF\nCOORD_FILE_NAME pos.xyz\n&END TOPOLOGY")},
		{"use element as kind false also rejected", wrapOK(cellOK, coordOK, "&TOPOLOGY\nUSE_ELEMENT_AS_KIND F\n&END TOPOLOGY")},
		{"two topology sections", wrapOK(cellOK, coordOK, "&TOPOLOGY\n&END TOPOLOGY\n&TOPOLOGY\n&END TOPOLOGY")},
		{"@IF directive", "@IF 1 == 1\n" + cp2kWrap(cellOK, coordOK, "") + "@ENDIF\n"},
		{"@IF lowercase inside", cp2kWrap(cellOK, "@if 1 == 1\nC 0 0 0\n@ENDIF", "")},
		{"@ENDIF stray", "@ENDIF\n" + cp2kWrap(cellOK, coordOK, "")},
		{"@INCLUDE directive", "@include 'coords.inc'\n" + cp2kWrap(cellOK, coordOK, "")},
		{"unknown directive", "@FOO bar\n" + cp2kWrap(cellOK, coordOK, "")},
		{"@SET invalid name digit", "@SET 1abc 5\n" + cp2kWrap(cellOK, coordOK, "")},
		{"@SET invalid char dash", "@SET a-b 5\n" + cp2kWrap(cellOK, coordOK, "")},
		{"@SET missing value", "@SET abc \n" + cp2kWrap(cellOK, coordOK, "")},
		{"@SET missing all", "@SET\n"},
		{"undefined $var", strings.Replace(cp2kWrap(cellOK, coordOK, ""), "ABC 10 10 10", "ABC $undef 10 10", 1)},
		{"undefined ${var}", strings.Replace(cp2kWrap(cellOK, coordOK, ""), "ABC 10 10 10", "ABC ${undef} 10 10", 1)},
		{"dangling $", cp2kWrap(cellOK, "&COORD\nC 0 0 $\n&END COORD", "")},
		{"unterminated ${", cp2kWrap(cellOK, "&COORD\nC 0 0 ${abc\n&END COORD", "")},
		{"$ followed by digit", cp2kWrap(cellOK, "&COORD\nC 0 0 $1\n&END COORD", "")},
		{"self recursive var", "@SET x $x\n" + strings.Replace(cp2kWrap(cellOK, coordOK, ""), "ABC 10 10 10", "ABC $x 10 10", 1)},
		{"mutual recursive var", "@SET x $y\n@SET y $x\n" + strings.Replace(cp2kWrap(cellOK, coordOK, ""), "ABC 10 10 10", "ABC $x 10 10", 1)},
		{"muc 2 in cell", cp2kWrap("&CELL\nABC 10 10 10\nMULTIPLE_UNIT_CELL 2 1 1\n&END CELL", coordOK, "")},
		{"muc 0 in cell", cp2kWrap("&CELL\nABC 10 10 10\nMULTIPLE_UNIT_CELL 1 0 1\n&END CELL", coordOK, "")},
		{"muc float 1.0 in cell", cp2kWrap("&CELL\nABC 10 10 10\nMULTIPLE_UNIT_CELL 1.0 1 1\n&END CELL", coordOK, "")},
		{"muc wrong count", cp2kWrap("&CELL\nABC 10 10 10\nMULTIPLE_UNIT_CELL 1 1\n&END CELL", coordOK, "")},
		{"muc in topology", wrapOK(cellOK, coordOK, "&TOPOLOGY\nMULTIPLE_UNIT_CELL 1 1 3\n&END TOPOLOGY")},
		{"canonicalize TRUE", cp2kWrap("&CELL\nA 1 0 0\nB 0 1 0\nC 0 0 1\nCANONICALIZE TRUE\n&END CELL", coordOK, "")},
		{"canonicalize AUTO", cp2kWrap("&CELL\nABC 10 10 10\nCANONICALIZE AUTO\n&END CELL", coordOK, "")},
		{"canonicalize lone", cp2kWrap("&CELL\nABC 10 10 10\nCANONICALIZE\n&END CELL", coordOK, "")},
		{"symmetry CUBIC", cp2kWrap("&CELL\nABC 10 10 10\nSYMMETRY CUBIC\n&END CELL", coordOK, "")},
		{"symmetry MONOCLINIC", cp2kWrap("&CELL\nABC 10 10 10\nSYMMETRY monoclinic\n&END CELL", coordOK, "")},
		{"QMMM subsection", "&FORCE_EVAL\n&QMMM\n&END QMMM\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&END FORCE_EVAL\n"},
		{"METHOD QMMM", "&FORCE_EVAL\nMETHOD QMMM\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&END FORCE_EVAL\n"},
		{"METHOD mixed lowercase", "&FORCE_EVAL\nmethod mixed\n&SUBSYS\n" + cellOK + "\n" + coordOK + "\n&END SUBSYS\n&END FORCE_EVAL\n"},
		{"partial vectors", cp2kWrap("&CELL\nA 10 0 0\nB 0 10 0\n&END CELL", coordOK, "")},
		{"degenerate vectors", cp2kWrap("&CELL\nA 1 0 0\nB 2 0 0\nC 0 0 1\n&END CELL", coordOK, "")},
		{"degenerate ABC angles volume", cp2kWrap("&CELL\nABC 10 10 10\nALPHA_BETA_GAMMA 170 170 170\n&END CELL", coordOK, "")},
		{"invalid ABC angle zero", cp2kWrap("&CELL\nABC 10 10 10\nALPHA_BETA_GAMMA 0 90 90\n&END CELL", coordOK, "")},
		{"negative ABC", cp2kWrap("&CELL\nABC -1 10 10\n&END CELL", coordOK, "")},
		{"duplicate ABC", cp2kWrap("&CELL\nABC 10 10 10\nABC 11 11 11\n&END CELL", coordOK, "")},
		{"duplicate angles aliases", cp2kWrap("&CELL\nABC 10 10 10\nANGLES 90 90 90\nALPHA_BETA_GAMMA 90 90 90\n&END CELL", coordOK, "")},
		{"duplicate PERIODIC", cp2kWrap("&CELL\nABC 10 10 10\nPERIODIC XYZ\nPERIODIC NONE\n&END CELL", coordOK, "")},
		{"unknown CELL keyword", cp2kWrap("&CELL\nABCC 10 10 10\n&END CELL", coordOK, "")},
		{"invalid PERIODIC", cp2kWrap("&CELL\nABC 10 10 10\nPERIODIC AB\n&END CELL", coordOK, "")},
		{"angle unit on ABC", cp2kWrap("&CELL\nABC [deg] 10 10 10\n&END CELL", coordOK, "")},
		{"length unit on angles", cp2kWrap("&CELL\nABC 10 10 10\nANGLES [bohr] 90 90 90\n&END CELL", coordOK, "")},
		{"malformed unit token", cp2kWrap("&CELL\nABC [bohr 10 10 10\n&END CELL", coordOK, "")},
		{"too many ABC values", cp2kWrap("&CELL\nABC 10 10 10 10\n&END CELL", coordOK, "")},
		{"too few ABC values", cp2kWrap("&CELL\nABC 10 10\n&END CELL", coordOK, "")},
		{"COORD UNIT deg", cp2kWrap(cellOK, "&COORD\nUNIT deg\nC 0 0 0\n&END COORD", "")},
		{"COORD UNIT unknown", cp2kWrap(cellOK, "&COORD\nUNIT parsec\nC 0 0 0\n&END COORD", "")},
		{"COORD duplicate UNIT", cp2kWrap(cellOK, "&COORD\nUNIT bohr\nUNIT nm\nC 0 0 0\n&END COORD", "")},
		{"COORD SCALED invalid", cp2kWrap(cellOK, "&COORD\nSCALED maybe\nC 0 0 0\n&END COORD", "")},
		{"COORD SCALED duplicate", cp2kWrap(cellOK, "&COORD\nSCALED T\nSCALED F\nC 0 0 0\n&END COORD", "")},
		{"COORD row too short", cp2kWrap(cellOK, "&COORD\nC 0 0\n&END COORD", "")},
		{"unknown kind no ELEMENT", cp2kWrap(cellOK, "&COORD\nmykind 0 0 0\n&END COORD", "")},
		{"unknown ELEMENT symbol", cp2kWrap(cellOK, "&COORD\nK1 0 0 0\n&END COORD", "&KIND K1\nELEMENT Foo\n&END KIND")},
		{"duplicate KIND", cp2kWrap(cellOK, coordOK, "&KIND C\nELEMENT C\n&END KIND\n&KIND C\nELEMENT C\n&END KIND")},
		{"duplicate ELEMENT in KIND", cp2kWrap(cellOK, coordOK, "&KIND C\nELEMENT C\nELEMENT O\n&END KIND")},
		{"KIND without name", cp2kWrap(cellOK, coordOK, "&KIND\nELEMENT C\n&END KIND")},
		{"KIND with two names", cp2kWrap(cellOK, coordOK, "&KIND C O\nELEMENT C\n&END KIND")},
		{"case-sensitive kind mismatch", cp2kWrap(cellOK, "&COORD\nc1 0 0 0\n&END COORD", "&KIND C1\nELEMENT C\n&END KIND")},
		{"unclosed section", "&FORCE_EVAL\n&SUBSYS\n"},
		{"mismatched &END name", "&FORCE_EVAL\n&END SUBSYS\n"},
		{"stray &END", "&END FORCE_EVAL\n"},
		{"bare &", "&\n"},
		{"extra after &END", "&FORCE_EVAL\n&END FORCE_EVAL extra\n"},
		{"outside section", "ABC 10 10 10\n" + cp2kWrap(cellOK, coordOK, "")},
		{"unterminated quote", "&GLOBAL\nPROJECT 'oops\n&END GLOBAL\n"},
		{"char after quote", "&GLOBAL\nPROJECT 'x'y\n&END GLOBAL\n"},
		{"unterminated continuation", cp2kWrap(cellOK, coordOK, "") + "ABC 10 \\"},
		{"deep nesting", strings.Repeat("&A\n", 65) + strings.Repeat("&END\n", 65)},
		{"unknown syntax case sensitivity of FORMAT", "junk"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := chem.ParseCP2K(context.Background(), strings.NewReader(tc.input), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected error and nil structure, got s=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *chem.ParseError, got %T: %v", err, err)
			}
			if pe.Format != "CP2K" {
				t.Fatalf("ParseError.Format = %q, want CP2K", pe.Format)
			}
			if pe.Line < 0 || pe.Column < 0 || (pe.Line == 0 && pe.Column != 0) {
				t.Fatalf("invalid ParseError position: %+v", pe)
			}
		})
	}
}

type cp2kChunkCancelReader struct {
	r        io.Reader
	ctx      context.CancelFunc
	cancelAt int
	read     int
}

func (c *cp2kChunkCancelReader) Read(p []byte) (int, error) {
	if len(p) > 16 {
		p = p[:16]
	}
	n, err := c.r.Read(p)
	c.read += n
	if c.read >= c.cancelAt {
		c.ctx()
	}
	return n, err
}

func TestParseCP2KLimitsContextAndPositions(t *testing.T) {
	input := cp2kWrap("&CELL\nABC 10 10 10\n&END CELL", "&COORD\nC 0 0 0\nO 1 2 3\nH 4 5 6\n&END COORD", "")

	t.Run("negative limits", func(t *testing.T) {
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), chem.Limits{MaxAtoms: -1})
		if err == nil || s != nil {
			t.Fatalf("expected error for negative MaxAtoms, got %v", err)
		}
	})

	t.Run("MaxAtoms", func(t *testing.T) {
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), chem.Limits{MaxAtoms: 2})
		if s != nil {
			t.Fatal("non-nil structure with MaxAtoms error")
		}
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Limit != 2 || le.Count != 3 {
			t.Fatalf("expected MaxAtoms LimitError limit=2 count=3, got %v", err)
		}
	})

	t.Run("MaxBytes on physical stream", func(t *testing.T) {
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 40})
		if s != nil {
			t.Fatal("non-nil structure with MaxBytes error")
		}
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError, got %v", err)
		}
	})

	t.Run("MaxBytes on expanded lines", func(t *testing.T) {
		val := strings.Repeat("0123456789", 5)
		phys := "@SET v " + val + "\n&FORCE_EVAL\n&SUBSYS\n&CELL\nABC 10 10 10\n&END CELL\n&COORD\nC $v $v $v 0\nH $v $v $v 0\n&END COORD\n&END SUBSYS\n&END FORCE_EVAL\n"
		// Physical stream is smaller than the budget; each expanded atom line stays below maxLine,
		// but their combined expanded byte count exceeds MaxBytes.
		budget := int64(len(phys)) + 20
		if budget >= 210 {
			t.Fatalf("test setup budget too large: %d", budget)
		}
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(phys), chem.Limits{MaxBytes: budget})
		if s != nil {
			t.Fatal("non-nil structure on expanded MaxBytes error")
		}
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError from expanded lines, got %v", err)
		}
	})

	t.Run("single physical line over 1 MiB", func(t *testing.T) {
		big := "&GLOBAL\n# " + strings.Repeat("x", 1<<20) + "\n&END GLOBAL\n" + input
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(big), chem.Limits{})
		if err == nil || s != nil {
			t.Fatalf("expected line length error, got %v", err)
		}
	})

	t.Run("pre-cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		s, err := chem.ParseCP2K(ctx, strings.NewReader(input), chem.Limits{})
		if s != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got s=%v err=%v", s, err)
		}
	})

	t.Run("mid-stream context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := &cp2kChunkCancelReader{r: strings.NewReader(strings.Repeat(input, 20)), ctx: cancel, cancelAt: 64}
		s, err := chem.ParseCP2K(ctx, r, chem.Limits{MaxBytes: 1 << 20})
		if s != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected mid-stream context.Canceled, got s=%v err=%v", s, err)
		}
	})

	t.Run("nil context and reader", func(t *testing.T) {
		var nilCtx context.Context
		if s, err := chem.ParseCP2K(nilCtx, strings.NewReader(input), chem.Limits{}); err == nil || s != nil {
			t.Fatalf("nil ctx: expected error, got %v", err)
		}
		if s, err := chem.ParseCP2K(context.Background(), nil, chem.Limits{}); err == nil || s != nil {
			t.Fatalf("nil reader: expected error, got %v", err)
		}
	})

	t.Run("error line and column location", func(t *testing.T) {
		text := "# line 1\n&FORCE_EVAL\n  &SUBSYS\n    &CELL\n      ABC 10 10 10\n    &END CELL\n    &COORD\n      C 0 0 0\n      H 1.0 bad 2.0\n    &END COORD\n  &END SUBSYS\n&END FORCE_EVAL\n"
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(text), chem.Limits{})
		if err == nil || s != nil {
			t.Fatalf("expected coordinate error, got %v", err)
		}
		var pe *chem.ParseError
		if !errors.As(err, &pe) {
			t.Fatalf("expected *ParseError, got %T", err)
		}
		wantCol := strings.Index("      H 1.0 bad 2.0", "bad") + 1
		if pe.Line != 9 || pe.Column != wantCol || !strings.Contains(pe.Msg, `"bad"`) {
			t.Fatalf("got line %d col %d, want line 9 col %d (msg %s)", pe.Line, pe.Column, wantCol, pe.Msg)
		}
	})
}

func FuzzParseCP2K(f *testing.F) {
	seeds := []string{
		cp2kWrap("&CELL\nABC 10 10 10\nPERIODIC XYZ\n&END CELL", "&COORD\nO 0 0 0\nH 0.7 0 0\nH -0.7 0 0\n&END COORD", "&KIND O\nELEMENT O\n&END KIND"),
		cp2kWrap("&CELL\nA [bohr] 10 0 0\nB 0.5*10 10 0\nC 1 2 10\nPERIODIC XY\n&END CELL", "&COORD\nSCALED T\nSi 0.25 0.25 0.25\n&END COORD", ""),
		"@SET a 4\n@SET b ${a}*2\n&FORCE_EVAL\n&SUBSYS\n&CELL\nABC $a ${b} 8\nANGLES 90 90 120\n&END\n&COORD\nC 2/3 0.3*COS(60) -SQRT(3)/2\n&END\n&END\n&END\n",
		"&FORCE_EVAL\n&SUBSYS\n&CELL\nABC 10 10 10\nCELL_FILE_NAME x.cif\n&END CELL\n&END SUBSYS\n&END FORCE_EVAL\n",
		"@INCLUDE 'x.inc'\n@IF 1 == 1\n@ENDIF\n",
		"&FORCE_EVAL\n&SUBSYS\n&CELL\nABC [deg] $x ${x 10\n&END\n&COORD\n\x00\xff C 'unclosed\n&END\n",
		"&FORCE_EVAL\n&FORCE_EVAL\n&END\n",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 50000}
		s, err := chem.ParseCP2K(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("ParseCP2K returned non-nil structure alongside error")
			}
			return
		}
		if s == nil || s.Cell == nil {
			t.Fatal("successful parse returned nil structure or nil Cell")
		}
		if len(s.Atoms) == 0 || len(s.Atoms) > 2000 || len(s.Bonds) != 0 {
			t.Fatalf("unexpected atom/bond counts: %d/%d", len(s.Atoms), len(s.Bonds))
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatalf("non-sequential identity at %d: %+v", i, a)
			}
			if a.Element < 1 || a.Element > 118 {
				t.Fatalf("unexpected Element %d at %d", a.Element, i)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite Cartesian position")
				}
			}
			if !a.HasFractional {
				t.Fatal("HasFractional false with non-nil Cell")
			}
			for _, v := range a.Fractional {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite fractional coordinate")
				}
			}
			back := s.Cell.FractionalToCartesian(a.Fractional)
			maxAbs := 1.0
			for _, v := range a.Position {
				maxAbs = math.Max(maxAbs, math.Abs(v))
			}
			if !cp2kVecNear(back, a.Position, 1e-8*maxAbs) {
				t.Fatalf("fractional/cartesian roundtrip mismatch: %v vs %v", back, a.Position)
			}
		}
	})
}
