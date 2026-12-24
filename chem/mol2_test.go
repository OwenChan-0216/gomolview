package chem_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestParseMOL2NonContiguousIDsTypesAndSections(t *testing.T) {
	input := strings.Join([]string{
		"# leading comment",
		"@<TRIPOS>MOLECULE",
		"demo molecule",
		" 8 8 1 0 0",
		"SMALL",
		"NO_CHARGES",
		"####",
		"",
		"@<TRIPOS>ATOM",
		" 10 C1 0.0 0.0 0.0 C.3 1 RES1 0.0",
		" 25 C2 1.4 0.0 0.0 C.2 1 RES1",
		"  3 N1 0.0 1.4 0.0 N.am 1 RES1",
		" 99 O1 0.0 0.0 1.4 O.co2 1 RES1",
		"  7 Du 5 5 5 Du 1 RES1",
		" 42 LP 1 1 1 LP 1 RES1",
		" 88 Cl1 2 0 0 Cl.1 1 RES1",
		" 64 S1 3 0 0 S.o2 1 RES1",
		"@<TRIPOS>BOND",
		" 1 10 25 1",
		" 2 10 3 am",
		" 3 25 99 2",
		" 4 25 99 ar",
		" 5 3 99 du",
		" 6 3 99 un",
		" 7 10 99 nc",
		" 8 10 42 hb",
		"@<TRIPOS>SUBSTRUCTURE",
		" 1 RES1 1 TEMP 0 ****  ****  0 ROOT",
	}, "\n") + "\n"

	s, err := chem.ParseMOL2(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMOL2 failed: %v", err)
	}
	if len(s.Atoms) != 8 || len(s.Bonds) != 7 {
		t.Fatalf("expected 8 atoms and 7 non-nc bonds, got %d and %d", len(s.Atoms), len(s.Bonds))
	}
	wantElem := []chem.Element{
		chem.ElementC, chem.ElementC, chem.ElementN, chem.ElementO,
		chem.ElementUnknown, chem.ElementUnknown, chem.ElementCl, chem.ElementS,
	}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.Element != wantElem[i] {
			t.Fatalf("atom %d mismatch: %+v want elem %v", i, a, wantElem[i])
		}
	}
	// atom_id 10 -> row 0, 25 -> row 1, 3 -> row 2, 99 -> row 3, 42 -> row 5.
	if s.Bonds[0].From != 0 || s.Bonds[0].To != 1 || s.Bonds[0].Order != 1 || !s.Bonds[0].OrderKnown {
		t.Fatalf("bond 0 mapping/order wrong: %+v", s.Bonds[0])
	}
	if s.Bonds[1].Kind != chem.BondKindCovalent || s.Bonds[1].OrderKnown {
		t.Fatalf("am bond should have unknown order: %+v", s.Bonds[1])
	}
	if s.Bonds[3].Order != 1.5 || !s.Bonds[3].OrderKnown || s.Bonds[3].From != 1 || s.Bonds[3].To != 3 {
		t.Fatalf("ar bond mapping/order wrong: %+v", s.Bonds[3])
	}
	for _, idx := range []int{4, 5} {
		if s.Bonds[idx].OrderKnown || s.Bonds[idx].Source != chem.BondSourceFile {
			t.Fatalf("du/un bond must be explicit with unknown order: %+v", s.Bonds[idx])
		}
	}
	if s.Bonds[6].Kind != chem.BondKindHydrogen || s.Bonds[6].From != 0 || s.Bonds[6].To != 5 {
		t.Fatalf("hb bond mismatch: %+v", s.Bonds[6])
	}
	if s.Cell != nil {
		t.Fatal("MOL2 must not invent a cell")
	}
}

func TestParseMOL2ZeroBondsWithoutBondSection(t *testing.T) {
	input := strings.Join([]string{
		"@<TRIPOS>MOLECULE", "single", "1 0 0 0 0", "SMALL", "NO_CHARGES",
		"@<TRIPOS>ATOM", "50 He 0 0 0 He", "",
	}, "\n")
	s, err := chem.ParseMOL2(context.Background(), strings.NewReader(input), chem.Limits{})
	if err != nil || len(s.Atoms) != 1 || len(s.Bonds) != 0 || s.Atoms[0].Element != chem.ElementHe {
		t.Fatalf("unexpected zero-bond MOL2 result: %+v %v", s, err)
	}
}

func TestParseMOL2ErrorsLimitsAndCancellation(t *testing.T) {
	valid := strings.Join([]string{
		"@<TRIPOS>MOLECULE", "m", "2 1 0 0 0", "SMALL", "NO_CHARGES",
		"@<TRIPOS>ATOM", "10 C1 0 0 0 C.3", "20 O1 1 0 0 O.2",
		"@<TRIPOS>BOND", "5 10 20 1",
	}, "\n")

	t.Run("bad endpoint", func(t *testing.T) {
		s, err := chem.ParseMOL2(context.Background(), strings.NewReader(strings.Replace(valid, "5 10 20 1", "5 10 99 1", 1)), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Line != 10 || pe.Column <= 0 || s != nil {
			t.Fatalf("expected line 10 ParseError, got %+v %v", pe, err)
		}
	})
	t.Run("duplicate atom id", func(t *testing.T) {
		s, err := chem.ParseMOL2(context.Background(), strings.NewReader(strings.Replace(valid, "20 O1", "10 O1", 1)), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Line != 8 || s != nil {
			t.Fatalf("expected duplicate atom ParseError, got %v", err)
		}
	})
	t.Run("self bond and bad type", func(t *testing.T) {
		for _, row := range []string{"5 10 10 1", "5 10 20 xx"} {
			_, err := chem.ParseMOL2(context.Background(), strings.NewReader(strings.Replace(valid, "5 10 20 1", row, 1)), chem.Limits{})
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("row %q expected ParseError, got %v", row, err)
			}
		}
	})
	t.Run("limits", func(t *testing.T) {
		_, err := chem.ParseMOL2(context.Background(), strings.NewReader(valid), chem.Limits{MaxAtoms: 1})
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
			t.Fatalf("expected MaxAtoms LimitError, got %v", err)
		}
		_, err = chem.ParseMOL2(context.Background(), strings.NewReader(valid), chem.Limits{MaxBytes: 30})
		if !errors.As(err, &le) || le.Resource != "MaxBytes" {
			t.Fatalf("expected MaxBytes LimitError, got %v", err)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := chem.ParseMOL2(ctx, strings.NewReader(valid), chem.Limits{})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}

func FuzzParseMOL2(f *testing.F) {
	f.Add(strings.Join([]string{
		"@<TRIPOS>MOLECULE", "seed", "3 3 0 0 0", "SMALL", "NO_CHARGES",
		"@<TRIPOS>ATOM", "10 C 0 0 0 C.3", "30 O 1 0 0 O.3", "7 Du 0 1 0 Du",
		"@<TRIPOS>BOND", "1 10 30 1", "2 30 7 nc", "3 10 7 ar",
	}, "\n"))
	f.Fuzz(func(t *testing.T, input string) {
		s, err := chem.ParseMOL2(context.Background(), strings.NewReader(input), chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 5000})
		if err != nil {
			if s != nil {
				t.Fatal("ParseMOL2 returned structure with error")
			}
			return
		}
		if len(s.Atoms) > 2000 || len(s.Bonds) > 5000 || s.Cell != nil {
			t.Fatalf("resource budget violated: %+v", s)
		}
		ids := make(map[chem.BaseCellAtomID]bool, len(s.Atoms))
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatalf("atom identity mismatch: %+v", a)
			}
			ids[a.ID] = true
		}
		for i, b := range s.Bonds {
			if b.ID != chem.BondID(i) || !ids[b.From] || !ids[b.To] || b.Source != chem.BondSourceFile || (b.From == b.To && b.Shift == (chem.CellOffset{})) {
				t.Fatalf("invalid MOL2 bond: %+v", b)
			}
		}
	})
}
