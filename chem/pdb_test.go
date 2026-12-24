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

func formatPDBAtomLine(record string, serial int, nameField, alt string, pos [3]float64, occ, elem string) string {
	b := []byte(strings.Repeat(" ", 80))
	copy(b[0:6], fmt.Sprintf("%-6s", record))
	copy(b[6:11], fmt.Sprintf("%5d", serial))
	copy(b[12:16], nameField)
	if alt != "" {
		b[16] = alt[0]
	}
	copy(b[17:20], "ALA")
	b[21] = 'A'
	copy(b[22:26], "   1")
	copy(b[30:38], fmt.Sprintf("%8.3f", pos[0]))
	copy(b[38:46], fmt.Sprintf("%8.3f", pos[1]))
	copy(b[46:54], fmt.Sprintf("%8.3f", pos[2]))
	if occ != "" {
		copy(b[54:60], fmt.Sprintf("%6s", occ))
	}
	if elem != "" {
		copy(b[76:78], fmt.Sprintf("%2s", elem))
	}
	return string(b)
}

func formatPDBConect(serials ...int) string {
	b := []byte(strings.Repeat(" ", 6+5*len(serials)))
	copy(b[0:6], "CONECT")
	for i, s := range serials {
		copy(b[6+5*i:11+5*i], fmt.Sprintf("%5d", s))
	}
	return strings.TrimRight(string(b), " ")
}

func parsePDBString(t *testing.T, in string, lim chem.Limits) (*chem.Structure, error) {
	t.Helper()
	return chem.ParsePDB(context.Background(), strings.NewReader(in), lim)
}

func TestParsePDBFixedColumnsAndElements(t *testing.T) {
	t.Parallel()
	lines := []string{
		formatPDBAtomLine("ATOM", 10, " CA ", "A", [3]float64{1.25, -2.5, 3.75}, "0.50", ""),
		formatPDBAtomLine("HETATM", 20, "ZN  ", "", [3]float64{-0.5, 0.25, 8}, "", "ZN"),
		formatPDBAtomLine("HETATM", 30, "1HB ", "", [3]float64{4, 5, 6}, "1.00", ""),
		formatPDBAtomLine("ATOM", 40, "Fe  ", "", [3]float64{7, 8, 9}, "0.25", ""),
		formatPDBAtomLine("ATOM", 50, "CA  ", "", [3]float64{10, 11, 12}, "0.75", "CA"),
		formatPDBAtomLine("HETATM", 60, "X1  ", "", [3]float64{1, 2, 3}, "", "Xx"),
	}
	in := strings.Join(lines, "\r\n") + "\r\n"
	s, err := parsePDBString(t, in, chem.Limits{})
	if err != nil {
		t.Fatalf("ParsePDB: %v", err)
	}
	if s.Cell != nil || len(s.Bonds) != 0 || len(s.Atoms) != len(lines) {
		t.Fatalf("unexpected structure metadata: atoms=%d bonds=%d cell=%v", len(s.Atoms), len(s.Bonds), s.Cell)
	}
	wantElem := []chem.Element{chem.ElementC, chem.ElementZn, chem.ElementH, chem.ElementFe, chem.ElementCa, chem.ElementUnknown}
	for i, a := range s.Atoms {
		if a.Element != wantElem[i] {
			t.Errorf("atom %d element = %v, want %v", i, a.Element, wantElem[i])
		}
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.SymmetryOperation != 0 {
			t.Errorf("atom %d identity fields: %+v", i, a)
		}
		if a.HasFractional || a.Fractional != (chem.Fractional{}) {
			t.Errorf("atom %d must not have fractional coordinates: %+v", i, a)
		}
	}
	if a := s.Atoms[0]; a.AlternateLocation != "A" || !a.OccupancyKnown || a.Occupancy != 0.5 || a.Label != "CA" || a.Position != [3]float64{1.25, -2.5, 3.75} {
		t.Fatalf("first atom fields mismatch: %+v", a)
	}
	// Left-aligned uppercase CA with a missing element column is still carbon conservatively.
	leftAligned, err := parsePDBString(t, formatPDBAtomLine("ATOM", 70, "CA  ", "", [3]float64{}, "1", "")+"\n", chem.Limits{})
	if err != nil || leftAligned.Atoms[0].Element != chem.ElementC {
		t.Fatalf("conservative CA inference failed: %+v %v", leftAligned, err)
	}
	if s.Atoms[1].OccupancyKnown || s.Atoms[1].Occupancy != 0 {
		t.Fatalf("blank occupancy should be unknown: %+v", s.Atoms[1])
	}
}

func TestParsePDBFirstModelAndConect(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("CONECT    1    2\n")
	b.WriteString("MODEL        1\n")
	b.WriteString(formatPDBAtomLine("ATOM", 1, " CA ", "", [3]float64{0, 0, 0}, "1.00", "C") + "\n")
	b.WriteString(formatPDBAtomLine("ATOM", 2, " C  ", "", [3]float64{1.3, 0, 0}, "1.00", "C") + "\n")
	b.WriteString("ENDMDL\nMODEL        2\n")
	b.WriteString(formatPDBAtomLine("ATOM", 3, " N  ", "", [3]float64{99, 99, 99}, "1.00", "N") + "\n")
	b.WriteString("CONECT    1    3\nENDMDL\n")
	b.WriteString(formatPDBConect(1, 2, 3, 99, 1) + "\n")
	b.WriteString(formatPDBConect(2, 1) + "\n")
	b.WriteString(formatPDBConect(2, 99) + "\n")
	b.WriteString(formatPDBConect(888, 1) + "\n")
	b.WriteString(formatPDBConect(1, 1) + "\n")

	s, err := parsePDBString(t, b.String(), chem.Limits{})
	if err != nil {
		t.Fatalf("ParsePDB: %v", err)
	}
	if len(s.Atoms) != 2 {
		t.Fatalf("first model atom count = %d, want 2", len(s.Atoms))
	}
	if len(s.Bonds) != 1 {
		t.Fatalf("deduplicated bond count = %d, want 1: %+v", len(s.Bonds), s.Bonds)
	}
	bond := s.Bonds[0]
	if bond.ID != 0 || bond.From != 0 || bond.To != 1 || bond.Shift != (chem.CellOffset{}) ||
		bond.Source != chem.BondSourceFile || bond.Kind != chem.BondKindUnspecified || bond.OrderKnown {
		t.Fatalf("unexpected explicit bond: %+v", bond)
	}
	if len(s.Diagnostics) < 4 {
		t.Fatalf("expected diagnostics for serials 3, 99, 888 and self-bond, got %+v", s.Diagnostics)
	}
	for _, d := range s.Diagnostics {
		if string(d.Kind) != "connectivity" || d.Line <= 0 || d.Column <= 0 {
			t.Errorf("invalid connectivity diagnostic: %+v", d)
		}
	}

	// CONECT serials from model 2 are not connected to model 1 serials even when reused.
	in2 := "MODEL 1\n" + formatPDBAtomLine("ATOM", 5, " C  ", "", [3]float64{}, "1", "C") + "\nENDMDL\n" +
		"MODEL 2\n" + formatPDBAtomLine("ATOM", 6, " O  ", "", [3]float64{1, 0, 0}, "1", "O") + "\nENDMDL\n" +
		formatPDBConect(5, 6) + "\n"
	s2, err := parsePDBString(t, in2, chem.Limits{})
	if err != nil || len(s2.Bonds) != 0 || len(s2.Diagnostics) == 0 {
		t.Fatalf("model-2 endpoint must be reported missing: atoms=%v bonds=%v diags=%v err=%v", s2 != nil, lenOrZeroBonds(s2), lenOrZeroDiags(s2), err)
	}
}

func lenOrZeroBonds(s *chem.Structure) int {
	if s == nil {
		return 0
	}
	return len(s.Bonds)
}

func lenOrZeroDiags(s *chem.Structure) int {
	if s == nil {
		return 0
	}
	return len(s.Diagnostics)
}

func TestParsePDBDiagnosticsBounded(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString(formatPDBAtomLine("ATOM", 1, " C  ", "", [3]float64{}, "1", "C") + "\n")
	for i := 0; i < 400; i++ {
		b.WriteString(formatPDBConect(1, 1000+i) + "\n")
	}
	s, err := parsePDBString(t, b.String(), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Diagnostics) != 257 || !strings.Contains(s.Diagnostics[256].Message, "truncated") {
		t.Fatalf("expected 256 detailed plus 1 summary diagnostic, got %d: %+v", len(s.Diagnostics), s.Diagnostics[len(s.Diagnostics)-1])
	}
}

func TestParsePDBErrorsLimitsAndCancellation(t *testing.T) {
	t.Parallel()
	valid := formatPDBAtomLine("ATOM", 1, " C  ", "", [3]float64{0, 0, 0}, "1.00", "C")

	cases := []struct {
		name string
		in   string
		col  int
	}{
		{"bad serial", valid[:6] + "  abc" + valid[11:] + "\n", 7},
		{"NaN coordinate", formatPDBAtomLine("ATOM", 1, " C  ", "", [3]float64{0, 0, 0}, "1", "C")[:30] + "     NaN" + strings.Repeat(" ", 42) + "\n", 31},
		{"bad occupancy", formatPDBAtomLine("ATOM", 1, " C  ", "", [3]float64{0, 0, 0}, "1.5", "C") + "\n", 55},
		{"truncated", "ATOM      1  C  \n", 31},
		{"empty", "", 1},
		{"no atoms", "HEADER test\nMODEL 1\nENDMDL\n", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := parsePDBString(t, tc.in, chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected error, got s=%v err=%v", s != nil, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Line < 1 || pe.Column < 1 || pe.Format != "PDB" {
				t.Fatalf("expected located PDB ParseError, got %T %v", err, err)
			}
			if tc.col > 0 && pe.Column != tc.col {
				t.Fatalf("column = %d, want %d (%v)", pe.Column, tc.col, err)
			}
		})
	}

	three := valid + "\n" + formatPDBAtomLine("ATOM", 2, " O  ", "", [3]float64{1.2, 0, 0}, "1", "O") + "\n" +
		formatPDBAtomLine("ATOM", 3, " N  ", "", [3]float64{0, 1.3, 0}, "1", "N") + "\n" +
		formatPDBConect(1, 2) + "\n" + formatPDBConect(2, 3) + "\n"

	assertLimit := func(t *testing.T, err error, resource string) {
		t.Helper()
		var le *chem.LimitError
		if !errors.As(err, &le) || le.Resource != resource {
			t.Fatalf("expected %s LimitError, got %v", resource, err)
		}
	}
	_, err := parsePDBString(t, three, chem.Limits{MaxAtoms: 2})
	assertLimit(t, err, "MaxAtoms")
	_, err = parsePDBString(t, three, chem.Limits{MaxBonds: 1})
	assertLimit(t, err, "MaxBonds")
	_, err = parsePDBString(t, three, chem.Limits{MaxBytes: 30})
	assertLimit(t, err, "MaxBytes")
	if _, err := parsePDBString(t, three, chem.Limits{MaxAtoms: -1}); err == nil {
		t.Fatal("negative limits must fail")
	}
	var nilCtx context.Context
	if _, err := chem.ParsePDB(nilCtx, strings.NewReader(three), chem.Limits{}); err == nil {
		t.Fatal("nil context must fail")
	}
	if _, err := chem.ParsePDB(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader must fail")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParsePDB(ctx, strings.NewReader(three), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled context error = %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	r := &pdbCancelReader{r: strings.NewReader(strings.Repeat(valid+"\n", 200)), cancel: cancel2, after: 300}
	_, err = chem.ParsePDB(ctx2, r, chem.Limits{MaxBytes: 1 << 20})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream cancellation error = %v", err)
	}
}

type pdbCancelReader struct {
	r      io.Reader
	cancel context.CancelFunc
	after  int
	read   int
}

func (r *pdbCancelReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.read += n
	if r.read >= r.after {
		r.cancel()
	}
	return n, err
}

func TestParsePDBInferBondsSupplementsExplicit(t *testing.T) {
	t.Parallel()
	in := formatPDBAtomLine("ATOM", 1, " C1 ", "", [3]float64{0, 0, 0}, "1", "C") + "\n" +
		formatPDBAtomLine("ATOM", 2, " C2 ", "", [3]float64{1.3, 0, 0}, "1", "C") + "\n" +
		formatPDBAtomLine("HETATM", 3, " O1 ", "", [3]float64{2.6, 0, 0}, "1", "O") + "\n" +
		formatPDBConect(1, 2) + "\n" + formatPDBConect(2, 1) + "\n"
	s, err := parsePDBString(t, in, chem.Limits{})
	if err != nil || len(s.Bonds) != 1 {
		t.Fatalf("explicit parse: bonds=%v err=%v", s != nil, err)
	}
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fileCount, inferredCount := 0, 0
	for _, b := range bonds {
		switch b.Source {
		case chem.BondSourceFile:
			fileCount++
		case chem.BondSourceInferred:
			inferredCount++
			if b.OrderKnown {
				t.Fatal("inferred bond must not assert order")
			}
		}
	}
	if fileCount != 1 || inferredCount == 0 || len(s.Bonds) != 1 {
		t.Fatalf("InferBonds did not preserve/supplement cleanly: file=%d inferred=%d total=%d", fileCount, inferredCount, len(bonds))
	}
	for _, a := range s.Atoms {
		for _, v := range a.Position {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("non-finite coordinate")
			}
		}
	}
}

func FuzzParsePDB(f *testing.F) {
	for _, s := range []string{
		formatPDBAtomLine("ATOM", 1, " CA ", "A", [3]float64{1, 2, 3}, "0.5", "") + "\n" + formatPDBConect(1, 2) + "\n",
		"MODEL 1\n" + formatPDBAtomLine("HETATM", 10, "ZN  ", "", [3]float64{0, 0, 0}, "1", "Zn") + "\nENDMDL\nMODEL 2\nENDMDL\n",
		formatPDBAtomLine("ATOM", 1, "1HB ", "", [3]float64{0, 0, 0}, "", "") + "\r\n",
		"CONECT bad\n", "ATOM  1\n", "",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 20000}
		s, err := chem.ParsePDB(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if s.Cell != nil || len(s.Atoms) == 0 || len(s.Atoms) > 2000 || len(s.Bonds) > 20000 {
			t.Fatalf("unexpected structure bounds: %+v", s)
		}
		ids := make(map[chem.BaseCellAtomID]bool, len(s.Atoms))
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.HasFractional || a.SymmetryOperation != 0 {
				t.Fatalf("invalid atom identity: %+v", a)
			}
			if a.OccupancyKnown && (a.Occupancy < 0 || a.Occupancy > 1 || math.IsNaN(a.Occupancy)) {
				t.Fatalf("invalid occupancy: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			ids[a.ID] = true
		}
		seenBond := make(map[[2]chem.BaseCellAtomID]bool, len(s.Bonds))
		for i, b := range s.Bonds {
			if b.ID != chem.BondID(i) || b.Source != chem.BondSourceFile || !ids[b.From] || !ids[b.To] || b.From >= b.To || b.Shift != (chem.CellOffset{}) {
				t.Fatalf("invalid file bond: %+v", b)
			}
			pair := [2]chem.BaseCellAtomID{b.From, b.To}
			if seenBond[pair] {
				t.Fatalf("duplicate bond: %+v", b)
			}
			seenBond[pair] = true
		}
	})
}
