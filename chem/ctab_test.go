package chem_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func buildV2000Counts(na, nb int, version string) string {
	return fmt.Sprintf("%3d%3d%3d%3d%3d%3d%3d%3d%3d%3d%3d %s", na, nb, 0, 0, 0, 0, 0, 0, 0, 0, 999, version)
}

func v2000AtomLine(x, y, z float64, symbol string) string {
	return fmt.Sprintf("%10.4f%10.4f%10.4f %-3s", x, y, z, symbol)
}

func v2000BondLine(a, b, typ int) string {
	return fmt.Sprintf("%3d%3d%3d", a, b, typ)
}

func TestParseMOLV2000FixedColumnsAndProperties(t *testing.T) {
	header2 := "     RDKit          2D"
	if len(header2) < 22 || header2[20:22] != "2D" {
		t.Fatalf("bad test fixture dimension columns: %q", header2)
	}
	input := strings.Join([]string{
		"methane-ish",
		header2,
		"",
		buildV2000Counts(4, 3, "V2000"),
		v2000AtomLine(0, 0, 0, "C"),
		v2000AtomLine(1.2, 0, 0, "R#"),
		v2000AtomLine(0, 1.2, 0, "*"),
		v2000AtomLine(0, 0, 0, "D"),
		v2000BondLine(1, 2, 1),
		v2000BondLine(1, 3, 4),
		v2000BondLine(2, 4, 5),
		"M  CHG  2   1  -1   2  -1",
		"M  ISO  1   1  13",
		"M  STY  1   1   3",
		"M  SAL   1  2   2   3",
		"M  END",
	}, "\n") + "\n"

	s, err := chem.ParseMOL(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMOL failed: %v", err)
	}
	if s.Cell != nil || len(s.Atoms) != 4 || len(s.Bonds) != 3 {
		t.Fatalf("unexpected structure shape: %+v", s)
	}
	wantElem := []chem.Element{chem.ElementC, chem.ElementUnknown, chem.ElementUnknown, chem.ElementH}
	wantLabel := []string{"C", "R#", "*", "D"}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) ||
			a.Element != wantElem[i] || a.Label != wantLabel[i] || a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Fatalf("atom %d unexpected: %+v", i, a)
		}
	}
	if s.Bonds[0].Kind != chem.BondKindCovalent || s.Bonds[0].Order != 1 || !s.Bonds[0].OrderKnown || s.Bonds[0].Source != chem.BondSourceFile {
		t.Fatalf("single bond unexpected: %+v", s.Bonds[0])
	}
	if s.Bonds[1].Order != 1.5 || !s.Bonds[1].OrderKnown {
		t.Fatalf("aromatic bond unexpected: %+v", s.Bonds[1])
	}
	if s.Bonds[2].Kind != chem.BondKindQuery || s.Bonds[2].OrderKnown || s.Bonds[2].Order != 0 {
		t.Fatalf("query bond unexpected: %+v", s.Bonds[2])
	}
	found2D := false
	for _, d := range s.Diagnostics {
		if string(d.Kind) == "geometry_2d" && d.Line == 2 && d.Column > 0 {
			found2D = true
		}
	}
	if !found2D {
		t.Fatalf("expected 2D diagnostic, got %+v", s.Diagnostics)
	}
}

func TestParseMOLV2000BondTypesOneToTen(t *testing.T) {
	var lines []string
	lines = append(lines, "types", "tool", "", buildV2000Counts(11, 10, "V2000"))
	for i := 0; i < 11; i++ {
		lines = append(lines, v2000AtomLine(float64(i), 0, 0, "C"))
	}
	for typ := 1; typ <= 10; typ++ {
		lines = append(lines, v2000BondLine(typ, typ+1, typ))
	}
	lines = append(lines, "M  END")
	s, err := chem.ParseMOL(context.Background(), strings.NewReader(strings.Join(lines, "\n")), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMOL 1..10 failed: %v", err)
	}
	if len(s.Bonds) != 10 || len(s.Diagnostics) != 0 {
		t.Fatalf("unexpected bonds/diagnostics: %d %+v", len(s.Bonds), s.Diagnostics)
	}
	for i, b := range s.Bonds {
		if b.ID != chem.BondID(i) || b.Source != chem.BondSourceFile || b.Shift != (chem.CellOffset{}) {
			t.Fatalf("bond identity mismatch: %+v", b)
		}
	}
	if s.Bonds[8].Kind != chem.BondKindCoordination || s.Bonds[8].OrderKnown {
		t.Fatalf("type 9 mismatch: %+v", s.Bonds[8])
	}
	if s.Bonds[9].Kind != chem.BondKindHydrogen || s.Bonds[9].OrderKnown {
		t.Fatalf("type 10 mismatch: %+v", s.Bonds[9])
	}
}

func TestParseMOLV3000ContinuationsQuotesIndicesAndTypes(t *testing.T) {
	input := strings.Join([]string{
		"v3000 test",
		"  gomolview            2D",
		"comment",
		buildV2000Counts(0, 0, "V3000"),
		"M  V30 BEGIN CTAB",
		"M  V30 COUNTS 4 10 1 0 0",
		"M  V30 BEGIN ATOM",
		"M  V30 42 \"C\" 0.0 0.0 0.0 0 CHG=1 -",
		"M  V30 CFG=2",
		"M  V30 7 'O' 1.5 0.0 0.0 0",
		"M  V30 105 \"R 1\" 3.0 0.0 0.0 0 LABEL=\"atom label\"",
		"M  V30 9 N 0 2.0 0 0",
		"M  V30 END ATOM",
		"M  V30 BEGIN BOND",
		"M  V30 99 1 42 7 CFG=-",
		"M  V30 2",
		"M  V30 12 2 42 105",
		"M  V30 5 3 42 9",
		"M  V30 200 4 7 105",
		"M  V30 1 5 7 9",
		"M  V30 2 6 7 9",
		"M  V30 3 7 7 9",
		"M  V30 4 8 7 9",
		"M  V30 50 9 105 9",
		"M  V30 61 10 42 9 CFG=1",
		"M  V30 END BOND",
		"M  V30 BEGIN SGROUP",
		"M  V30 1 ST 3 2 1 2 -",
		"M  V30 DATA=FOO",
		"M  V30 END SGROUP",
		"M  V30 END CTAB",
		"M  END",
	}, "\n")

	s, err := chem.ParseMOL(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMOL V3000 failed: %v", err)
	}
	if len(s.Atoms) != 4 || len(s.Bonds) != 10 {
		t.Fatalf("unexpected counts atoms=%d bonds=%d", len(s.Atoms), len(s.Bonds))
	}
	if s.Atoms[0].Label != "C" || s.Atoms[0].Element != chem.ElementC ||
		s.Atoms[1].Label != "O" || s.Atoms[2].Label != "R 1" || s.Atoms[2].Element != chem.ElementUnknown ||
		s.Atoms[3].Label != "N" || s.Atoms[3].Element != chem.ElementN {
		t.Fatalf("unexpected V3000 labels/elements: %+v", s.Atoms)
	}
	// Bond 0 endpoints refer to V30 indices 42 and 7, which map to rows 0 and 1.
	if s.Bonds[0].From != 0 || s.Bonds[0].To != 1 || s.Bonds[0].Order != 1 || !s.Bonds[0].OrderKnown {
		t.Fatalf("non-sequential index mapping failed: %+v", s.Bonds[0])
	}
	if s.Bonds[1].From != 0 || s.Bonds[1].To != 2 || s.Bonds[1].Order != 2 {
		t.Fatalf("second endpoint mapping failed: %+v", s.Bonds[1])
	}
	if s.Bonds[8].Kind != chem.BondKindCoordination || s.Bonds[9].Kind != chem.BondKindHydrogen {
		t.Fatalf("V3000 type 9/10 kind mismatch: %+v %+v", s.Bonds[8], s.Bonds[9])
	}
	has2D := false
	for _, d := range s.Diagnostics {
		if string(d.Kind) == "geometry_2d" {
			has2D = true
		}
	}
	if !has2D {
		t.Fatalf("expected V3000 2D diagnostic, got %+v", s.Diagnostics)
	}
}

func TestParseSDFFirstRecordAndDiagnostics(t *testing.T) {
	rec := func(title string) string {
		return strings.Join([]string{
			title, "tool", "", buildV2000Counts(1, 0, "V2000"),
			v2000AtomLine(1, 2, 3, "N"), "M  END",
		}, "\n")
	}

	single, err := chem.ParseSDF(context.Background(), strings.NewReader(rec("one")+"\n> <ID>\nabc\n"), chem.Limits{})
	if err != nil || len(single.Atoms) != 1 || len(single.Diagnostics) != 0 {
		t.Fatalf("single SDF without $$$$ failed: s=%+v err=%v", single, err)
	}

	multiInput := rec("first") + "\n> <ID>\nfirst-data\n$$$$\n" + rec("second") + "\n> <ID>\nsecond\n$$$$\n"
	multi, err := chem.ParseSDF(context.Background(), strings.NewReader(multiInput), chem.Limits{})
	if err != nil {
		t.Fatalf("multi SDF failed: %v", err)
	}
	if len(multi.Atoms) != 1 || multi.Atoms[0].Element != chem.ElementN {
		t.Fatalf("wrong first record selected: %+v", multi.Atoms)
	}
	if len(multi.Diagnostics) != 1 || string(multi.Diagnostics[0].Kind) != "sdf_first_record" || multi.Diagnostics[0].Line <= 0 {
		t.Fatalf("expected first-record diagnostic, got %+v", multi.Diagnostics)
	}

	withTerm, err := chem.ParseSDF(context.Background(), strings.NewReader(rec("one")+"\n$$$$\n   \n"), chem.Limits{})
	if err != nil || len(withTerm.Diagnostics) != 0 {
		t.Fatalf("single record with trailing delimiter should have no first-record diagnostic: %+v %v", withTerm.Diagnostics, err)
	}
}

func TestCTABErrorsLimitsAndCancellation(t *testing.T) {
	valid := strings.Join([]string{
		"t", "tool", "", buildV2000Counts(2, 1, "V2000"),
		v2000AtomLine(0, 0, 0, "C"), v2000AtomLine(1, 0, 0, "O"),
		v2000BondLine(1, 2, 1), "M  END",
	}, "\n")

	t.Run("bad coordinate column", func(t *testing.T) {
		badAtom := fmt.Sprintf("%10s%10.4f%10.4f %-3s", "NaN", float64(0), float64(0), "C")
		bad := strings.Replace(valid, v2000AtomLine(0, 0, 0, "C"), badAtom, 1)
		_, err := chem.ParseMOL(context.Background(), strings.NewReader(bad), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Line != 5 || pe.Column != 8 {
			t.Fatalf("expected positioned ParseError at line 5, column 8, got %v", err)
		}
	})
	t.Run("bad endpoint and self bond", func(t *testing.T) {
		for _, bond := range []string{v2000BondLine(1, 3, 1), v2000BondLine(2, 2, 1), v2000BondLine(1, 2, 11)} {
			bad := strings.Replace(valid, v2000BondLine(1, 2, 1), bond, 1)
			_, err := chem.ParseMOL(context.Background(), strings.NewReader(bad), chem.Limits{})
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Line != 7 || pe.Column <= 0 {
				t.Fatalf("bond %q expected positioned ParseError at line 7, got %v", bond, err)
			}
		}
	})
	t.Run("limits before allocation", func(t *testing.T) {
		_, err := chem.ParseMOL(context.Background(), strings.NewReader(valid), chem.Limits{MaxAtoms: 1})
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
			t.Fatalf("expected MaxAtoms LimitError, got %v", err)
		}
		b2 := strings.Replace(valid, buildV2000Counts(2, 1, "V2000"), buildV2000Counts(2, 2, "V2000"), 1)
		b2 = strings.Replace(b2, "M  END", v2000BondLine(2, 1, 1)+"\nM  END", 1)
		_, err = chem.ParseMOL(context.Background(), strings.NewReader(b2), chem.Limits{MaxBonds: 1})
		if !errors.As(err, &le) || le.Resource != "MaxBonds" {
			t.Fatalf("expected MaxBonds LimitError, got %v", err)
		}
		_, err = chem.ParseMOL(context.Background(), strings.NewReader(valid), chem.Limits{MaxBytes: 20})
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError, got %v", err)
		}
		_, err = chem.ParseMOL(context.Background(), strings.NewReader(valid), chem.Limits{MaxAtoms: -1})
		if err == nil {
			t.Fatal("expected negative limits error")
		}
	})
	t.Run("cancellation and nil arguments", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := chem.ParseMOL(ctx, strings.NewReader(valid), chem.Limits{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		_, err = chem.ParseMOL(context.Background(), strings.NewReader(valid), chem.Limits{})
		if err != nil {
			t.Fatalf("baseline parse failed: %v", err)
		}
		var nilCtx context.Context
		if _, err := chem.ParseMOL(nilCtx, strings.NewReader(valid), chem.Limits{}); err == nil {
			t.Fatal("nil context should fail")
		}
		if _, err := chem.ParseMOL(context.Background(), nil, chem.Limits{}); err == nil {
			t.Fatal("nil reader should fail")
		}
	})
	t.Run("reaction container rejected", func(t *testing.T) {
		_, err := chem.ParseMOL(context.Background(), strings.NewReader("$RXN\nR\n\n"), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) {
			t.Fatalf("expected ParseError for $RXN, got %v", err)
		}
	})
	t.Run("V3000 duplicate index and unknown endpoint", func(t *testing.T) {
		base := []string{
			"t", "tool", "", buildV2000Counts(0, 0, "V3000"),
			"M  V30 BEGIN CTAB", "M  V30 COUNTS %s 1 0 0 0",
			"M  V30 BEGIN ATOM",
			"M  V30 %s C 0 0 0 0",
			"M  V30 %s O 1 0 0 0",
			"M  V30 END ATOM",
			"M  V30 BEGIN BOND", "M  V30 5 1 %s %s", "M  V30 END BOND",
			"M  V30 END CTAB", "M  END",
		}
		join := func(na, i1, i2, e1, e2 string) string {
			cp := append([]string(nil), base...)
			cp[5] = fmt.Sprintf(cp[5], na)
			cp[7] = fmt.Sprintf(cp[7], i1)
			cp[8] = fmt.Sprintf(cp[8], i2)
			cp[11] = fmt.Sprintf(cp[11], e1, e2)
			return strings.Join(cp, "\n")
		}
		for _, tc := range []string{
			join("2", "5", "5", "5", "6"),
			join("2", "5", "6", "5", "99"),
			join("2", "5", "6", "0", "6"),
			join("2", "5", "6", "5", "5"),
		} {
			s, err := chem.ParseMOL(context.Background(), strings.NewReader(tc), chem.Limits{})
			var pe *chem.ParseError
			if !errors.As(err, &pe) || s != nil {
				t.Fatalf("expected positioned ParseError, got s=%v err=%v", s, err)
			}
		}
	})
}

func TestCTABConcurrentAndReadOnly(t *testing.T) {
	input := strings.Join([]string{
		"t", "tool", "", buildV2000Counts(2, 1, "V2000"),
		v2000AtomLine(0, 0, 0, "C"), v2000AtomLine(1.4, 0, 0, "O"),
		v2000BondLine(1, 2, 2), "M  END",
	}, "\n")
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			s, err := chem.ParseMOL(context.Background(), strings.NewReader(input), chem.Limits{})
			if err == nil && (len(s.Bonds) != 1 || s.Bonds[0].Order != 2) {
				err = errors.New("unexpected bond")
			}
			errs <- err
		}()
	}
	for i := 0; i < 8; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

func FuzzParseMOL(f *testing.F) {
	f.Add(validFuzzV2000())
	f.Add(strings.ReplaceAll(validFuzzV2000(), "\n", "\r\n"))
	f.Add(strings.Join([]string{
		"v3", "tool 2D", "", buildV2000Counts(0, 0, "V3000"),
		"M  V30 BEGIN CTAB", "M  V30 COUNTS 2 1 0 0 0",
		"M  V30 BEGIN ATOM", "M  V30 20 \"R#\" 0 0 0 0", "M  V30 3 C 1 0 0 0", "M  V30 END ATOM",
		"M  V30 BEGIN BOND", "M  V30 9 4 20 -", "M  V30 3", "M  V30 END BOND",
		"M  V30 END CTAB", "M  END",
	}, "\n"))
	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseMOL(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 5000})
		if err != nil {
			if s != nil {
				t.Fatal("ParseMOL returned structure with error")
			}
			return
		}
		checkParsedMoleculeInvariant(t, s, 2000, 5000)
	})
}

func FuzzParseSDF(f *testing.F) {
	rec := validFuzzV2000() + "> <k>\nv\n$$$$\n"
	f.Add(rec)
	f.Add(rec + strings.ReplaceAll(rec, "C", "O"))
	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseSDF(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 5000})
		if err != nil {
			if s != nil {
				t.Fatal("ParseSDF returned structure with error")
			}
			return
		}
		checkParsedMoleculeInvariant(t, s, 2000, 5000)
	})
}

func validFuzzV2000() string {
	return strings.Join([]string{
		"seed", "tool", "", buildV2000Counts(2, 1, "V2000"),
		v2000AtomLine(0, 0, 0, "C"), v2000AtomLine(1.3, 0, 0, "O"),
		v2000BondLine(1, 2, 1), "M  END",
	}, "\n") + "\n"
}

func checkParsedMoleculeInvariant(t *testing.T, s *chem.Structure, maxAtoms, maxBonds int) {
	t.Helper()
	if len(s.Atoms) > maxAtoms || len(s.Bonds) > maxBonds || s.Cell != nil {
		t.Fatalf("limits or Cell violated: atoms=%d bonds=%d", len(s.Atoms), len(s.Bonds))
	}
	ids := make(map[chem.BaseCellAtomID]bool, len(s.Atoms))
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.HasFractional {
			t.Fatalf("unexpected atom identity/fractional: %+v", a)
		}
		for _, v := range a.Position {
			if v != v || v > 1e308 || v < -1e308 {
				t.Fatal("non-finite position")
			}
		}
		ids[a.ID] = true
	}
	for i, b := range s.Bonds {
		if b.ID != chem.BondID(i) || !ids[b.From] || !ids[b.To] || b.Source != chem.BondSourceFile || (b.From == b.To && b.Shift == (chem.CellOffset{})) {
			t.Fatalf("invalid explicit bond: %+v", b)
		}
	}
}
