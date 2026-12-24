package chem_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func customCellHeader(a, b, c, alpha, beta, gamma string) string {
	return "data_sg\n_cell_length_a " + a + "\n_cell_length_b " + b + "\n_cell_length_c " + c +
		"\n_cell_angle_alpha " + alpha + "\n_cell_angle_beta " + beta + "\n_cell_angle_gamma " + gamma + "\n"
}

func hasDiagnosticKind(s *chem.Structure, kind chem.DiagnosticKind) bool {
	for _, d := range s.Diagnostics {
		if d.Kind == kind {
			return true
		}
	}
	return false
}

func diagnosticMessages(s *chem.Structure, kind chem.DiagnosticKind) []string {
	var out []string
	for _, d := range s.Diagnostics {
		if d.Kind == kind {
			out = append(out, d.Message)
		}
	}
	return out
}

func fracSetKey(f chem.Fractional) [3]int64 {
	return [3]int64{
		int64(math.Round(f[0] * 1e6)),
		int64(math.Round(f[1] * 1e6)),
		int64(math.Round(f[2] * 1e6)),
	}
}

func TestParseCIFStandardSpaceGroupFallbackMOFGroups(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		header   string
		sym      string
		site     string
		wantMult int
	}{
		{"P-1 short", minimalCIFHeader, "_space_group_name_H-M_alt 'P -1'\n", "C1 C 0.1 0.2 0.3 1\n", 2},
		{"P21/c compact", minimalCIFHeader, "_space_group_name_H-M_alt 'P21/c'\n", "C1 C 0.1 0.2 0.3 1\n", 4},
		{"P21/c underscored", minimalCIFHeader, "_space_group_name_H-M_alt 'P 2_1/c'\n", "C1 C 0.1 0.2 0.3 1\n", 4},
		{"P21/c full H-M", minimalCIFHeader, "_space_group_name_H-M_alt 'P 1 2_1/c 1'\n", "C1 C 0.1 0.2 0.3 1\n", 4},
		{"Pm-3m MOF group", customCellHeader("10", "10", "10", "90", "90", "90"), "_space_group_name_H-M_alt 'P m -3 m'\n", "C1 C 0.12 0.23 0.34 1\n", 48},
		{"Fm-3m FCC special origin", customCellHeader("10", "10", "10", "90", "90", "90"), "_space_group_name_H-M_alt 'Fm-3m'\n", "C1 C 0 0 0 1\n", 4},
		{"Im-3m generic", customCellHeader("10", "10", "10", "90", "90", "90"), "_space_group_name_H-M_alt 'Im-3m'\n", "C1 C 0.13 0.24 0.31 1\n", 96},
		{"Fd-3m diamond origin choice 1", customCellHeader("10", "10", "10", "90", "90", "90"), "_space_group_name_H-M_alt 'Fd-3m'\n", "C1 C 0 0 0 1\n", 8},
		{"Ia-3d generic", customCellHeader("12", "12", "12", "90", "90", "90"), "_space_group_name_H-M_alt 'Ia-3d'\n", "C1 C 0.11 0.22 0.33 1\n", 96},
		{"R-3c hexagonal generic", customCellHeader("12", "12", "9", "90", "90", "120"), "_space_group_name_H-M_alt 'R-3c'\n", "C1 C 0.11 0.23 0.19 1\n", 36},
		{"P63/mmc generic", customCellHeader("10", "10", "16", "90", "90", "120"), "_space_group_name_H-M_alt 'P6_3/mmc'\n", "C1 C 0.11 0.23 0.19 1\n", 24},
		{"C2/c generic", customCellHeader("10", "12", "11", "90", "108", "90"), "_space_group_name_H-M_alt 'C2/c'\n", "C1 C 0.11 0.23 0.19 1\n", 8},
		{"explicit P1 symbol", minimalCIFHeader, "_space_group_name_H-M_alt 'P 1'\n", "C1 C 0.11 0.23 0.19 1\n", 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := tc.header + tc.sym + atomLoopHeader + tc.site
			s, err := parseCIFString(t, in, chem.Limits{})
			if err != nil {
				t.Fatalf("ParseCIF: %v", err)
			}
			if len(s.Atoms) != tc.wantMult {
				t.Fatalf("got %d atoms, want multiplicity %d", len(s.Atoms), tc.wantMult)
			}
			if !hasDiagnosticKind(s, chem.DiagnosticSymmetrySource) {
				t.Fatal("missing DiagnosticSymmetrySource")
			}
			msgs := diagnosticMessages(s, chem.DiagnosticSymmetrySource)
			if !strings.Contains(msgs[0], "assumed standard conventional setting") || !strings.Contains(msgs[0], "BSD-3-Clause") {
				t.Fatalf("fallback diagnostic lacks assumption/source: %s", msgs[0])
			}
			seen := make(map[[3]int64]bool, len(s.Atoms))
			for i, a := range s.Atoms {
				if a.ID != chem.BaseCellAtomID(i) || a.SymmetryOperation == 0 {
					t.Fatalf("unexpected ID or SymmetryOperation: %+v", a)
				}
				for _, v := range a.Fractional {
					if v < 0 || v >= 1 {
						t.Fatalf("fractional outside [0,1): %v", a.Fractional)
					}
				}
				seen[fracSetKey(a.Fractional)] = true
			}
			if len(seen) != tc.wantMult {
				t.Fatalf("expanded positions not unique: %d of %d", len(seen), tc.wantMult)
			}
		})
	}
}

func TestParseCIFStandardFallbackMatchesExplicitP21cOps(t *testing.T) {
	t.Parallel()
	s, err := parseCIFString(t, minimalCIFHeader+"_space_group_name_H-M_alt 'P 21/c'\n"+atomLoopHeader+"C1 C 0.2 0.3 0.4 1\n", chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	exp, err := parseCIFString(t, minimalCIFHeader+baseP21Ops+atomLoopHeader+"C1 C 0.2 0.3 0.4 1\n", chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Atoms) != 4 || len(exp.Atoms) != 4 {
		t.Fatalf("unexpected atom counts: %d, %d", len(s.Atoms), len(exp.Atoms))
	}
	wantSet := make(map[[3]int64]bool, 4)
	for _, a := range exp.Atoms {
		wantSet[fracSetKey(a.Fractional)] = true
	}
	for _, a := range s.Atoms {
		if !wantSet[fracSetKey(a.Fractional)] {
			t.Fatalf("fallback position %v not in explicit P21/c orbit", a.Fractional)
		}
	}
}

func TestParseCIFSpaceGroupIdentifiersAndAliases(t *testing.T) {
	t.Parallel()
	cases := []struct {
		sym     string
		wantN   int
		wantSym string
	}{
		{"_symmetry_space_group_name_H-M 'P 2_1/c'\n", 4, ""},
		{"_space_group_name_Hall '-P 2ybc'\n", 4, ""},
		{"_space_group_name_hall '  -P   2ybc '\n", 4, ""},
		{"_space_group_IT_number 14\n", 4, ""},
		{"_symmetry_int_tables_number 14\n", 4, ""},
		{"_space_group_name_H-M_alt 'P21/c'\n_space_group_IT_number 14\n", 4, ""},
		{"_space_group_name_H-M_alt 'P -1'\n", 2, ""},
		{"_space_group_name_H-M_alt 'P ¯1'\n", 2, ""},
		{"_space_group_name_H-M_alt 'P 1\u0305'\n", 2, ""},
	}
	for _, tc := range cases {
		s, err := parseCIFString(t, minimalCIFHeader+tc.sym+atomLoopHeader+"C1 C 0.2 0.3 0.4 1\n", chem.Limits{})
		if err != nil || len(s.Atoms) != tc.wantN {
			t.Fatalf("sym %q: atoms=%d err=%v, want %d", tc.sym, len(s.Atoms), err, tc.wantN)
		}
	}
}

func TestParseCIFSymmetryFallbackRejectsNonStandardSettings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
	}{
		{"P21/n non-standard HM", minimalCIFHeader + "_space_group_name_H-M_alt 'P 21/n'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"P2_1/n full HM", minimalCIFHeader + "_space_group_name_H-M_alt 'P 1 2_1/n 1'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"I2/a non-standard HM", minimalCIFHeader + "_space_group_name_H-M_alt 'I2/a'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"B2/b non-standard HM", minimalCIFHeader + "_space_group_name_H-M_alt 'B 2/b'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"origin qualifier suffix", minimalCIFHeader + "_space_group_name_H-M_alt 'P 21/c :1'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"origin choice parenthetical", minimalCIFHeader + "_space_group_name_H-M_alt 'P 21/c (origin choice 1)'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"non-standard Hall", minimalCIFHeader + "_space_group_name_Hall '-P 2yn'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"unknown Hall", minimalCIFHeader + "_space_group_name_Hall 'P 99xyz'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"R rhombohedral axes cell", customCellHeader("10", "10", "10", "60", "60", "60") + "_space_group_name_H-M_alt 'R-3c'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"monoclinic non-b unique axis cell", customCellHeader("10", "10", "10", "105", "100", "90") + "_space_group_name_H-M_alt 'P21/c'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"IT number zero", minimalCIFHeader + "_space_group_IT_number 0\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"IT number 231", minimalCIFHeader + "_space_group_IT_number 231\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"IT number fractional", minimalCIFHeader + "_space_group_IT_number 14.5\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"conflicting H-M and IT number", minimalCIFHeader + "_space_group_name_H-M_alt 'P21/c'\n_space_group_IT_number 225\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"unknown H-M mixed with valid IT number", minimalCIFHeader + "_space_group_name_H-M_alt 'garbage-symbol'\n_space_group_IT_number 14\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
		{"empty explicit symop loop", minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parseCIFString(t, tc.in, chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected ParseError, got atoms=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Line <= 0 || pe.Column <= 0 {
				t.Fatalf("expected positioned *ParseError, got %T %v", err, err)
			}
		})
	}
}

func TestParseCIFSymmetryExplicitPriorityAndUnknownHM(t *testing.T) {
	t.Parallel()
	s, err := parseCIFString(t, minimalCIFHeader+"_space_group_name_H-M_alt 'P 21/n'\n"+baseP21Ops+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n", chem.Limits{})
	if err != nil || len(s.Atoms) != 4 {
		t.Fatalf("explicit ops must take priority over non-standard H-M: atoms=%d err=%v", len(s.Atoms), err)
	}
	if !strings.Contains(diagnosticMessages(s, chem.DiagnosticSymmetrySource)[0], "4 explicit symmetry operations") {
		t.Fatalf("unexpected symmetry source diagnostic: %+v", s.Diagnostics)
	}

	one, err := parseCIFString(t, minimalCIFHeader+"_space_group_name_H-M_alt 'Fm-3m'\n_space_group_symop_operation_xyz 'x,y,z'\n"+atomLoopHeader+"C1 C 0 0 0 1\n", chem.Limits{})
	if err != nil || len(one.Atoms) != 1 || one.Atoms[0].SymmetryOperation != 1 {
		t.Fatalf("explicit single op should beat Fm-3m name: %+v err=%v", one, err)
	}

	unk, err := parseCIFString(t, minimalCIFHeader+"_space_group_name_H-M_alt 'mystery note #1'\n"+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n", chem.Limits{})
	if err != nil || len(unk.Atoms) != 1 || unk.Atoms[0].SymmetryOperation != 0 {
		t.Fatalf("unknown free-text H-M should fall back to P1 identity with warning: %+v err=%v", unk, err)
	}
	if !strings.Contains(diagnosticMessages(unk, chem.DiagnosticSymmetrySource)[0], "not recognized") {
		t.Fatalf("missing explicit unrecognized-symbol warning: %+v", unk.Diagnostics)
	}

	smallLim, err := parseCIFString(t, minimalCIFHeader+"_space_group_name_H-M_alt 'Fm-3m'\n"+atomLoopHeader+"C1 C 0.12 0.23 0.31 1\n", chem.Limits{MaxSymmetryOperations: 100})
	if err == nil {
		t.Fatalf("expected MaxSymmetryOperations LimitError, got non-nil structure %v", smallLim)
	}
	var le *chem.LimitError
	if !errors.As(err, &le) || !strings.HasPrefix(le.Resource, "MaxSymmetryOperations") {
		t.Fatalf("expected MaxSymmetryOperations LimitError, got %T %v", err, err)
	}
}

func TestParseCIFSpecialPositionAndOverlapDiagnostics(t *testing.T) {
	t.Parallel()
	invLoop := "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n"
	header10 := customCellHeader("10", "10", "10", "90", "90", "90")

	sSpecial, err := parseCIFString(t, header10+invLoop+atomLoopHeader+"O1 O 0 0 0 1\n", chem.Limits{})
	if err != nil || len(sSpecial.Atoms) != 1 {
		t.Fatalf("inversion center special position: atoms=%d err=%v", len(sSpecial.Atoms), err)
	}
	specialMsgs := diagnosticMessages(sSpecial, chem.DiagnosticSpecialPosition)
	if len(specialMsgs) != 1 || !strings.Contains(specialMsgs[0], "multiplicity 1 from 2") {
		t.Fatalf("unexpected special position diagnostic: %v", specialMsgs)
	}

	sNear, err := parseCIFString(t, header10+invLoop+atomLoopHeader+"O1 O 0 0 0.00015 1\n", chem.Limits{})
	if err != nil || len(sNear.Atoms) != 2 {
		t.Fatalf("near-special images outside 0.001 A tolerance must not merge: atoms=%d err=%v", len(sNear.Atoms), err)
	}
	nearMsgs := diagnosticMessages(sNear, chem.DiagnosticSpecialPosition)
	if len(nearMsgs) != 1 || !strings.Contains(nearMsgs[0], "near-coincident") {
		t.Fatalf("missing near-coincident tolerance diagnostic: %v", nearMsgs)
	}

	// Two distinct source sites near opposite cell boundaries (0.02 A apart
	// periodically) must not be merged, and must be flagged as overlapping.
	sOverlap, err := parseCIFString(t, header10+atomLoopHeader+"C1 C 0.999 0.5 0.5 1\nC2 C 0.001 0.5 0.5 1\n", chem.Limits{})
	if err != nil || len(sOverlap.Atoms) != 2 {
		t.Fatalf("cross-site positions must not merge: atoms=%d err=%v", len(sOverlap.Atoms), err)
	}
	if !hasDiagnosticKind(sOverlap, chem.DiagnosticSiteOverlap) {
		t.Fatalf("missing boundary-crossing site overlap diagnostic: %+v", sOverlap.Diagnostics)
	}

	// Same periodic-boundary check on a skewed cell (beta=100, gamma=75).
	skewHeader := customCellHeader("10", "10", "10", "90", "100", "75")
	sSkew, err := parseCIFString(t, skewHeader+atomLoopHeader+"C1 C 0.998 0.3 0.3 1\nC2 C 0.002 0.3 0.3 1\n", chem.Limits{})
	if err != nil || !hasDiagnosticKind(sSkew, chem.DiagnosticSiteOverlap) {
		t.Fatalf("missing skewed-cell periodic overlap diagnostic: err=%v diags=%+v", err, sSkew)
	}

	// Mutually exclusive disorder alternatives are expected to overlap and
	// are governed by the conformer policy instead of overlap noise.
	sAltOverlap, err := parseCIFString(t, header10+"loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n_atom_site_disorder_group\nA 0.3 0.3 0.3 1\nB 0.3 0.3 0.3 2\n", chem.Limits{})
	if err != nil || hasDiagnosticKind(sAltOverlap, chem.DiagnosticSiteOverlap) {
		t.Fatalf("unexpected result for mutually exclusive alternatives: err=%v structure=%+v", err, sAltOverlap)
	}

	// Bounded diagnostic count for many special positions.
	var b strings.Builder
	b.WriteString(header10 + invLoop + "loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n")
	for i := 0; i < 300; i++ {
		b.WriteString("O0 0 0 0\n")
	}
	sMany, err := parseCIFString(t, b.String(), chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	msgs := diagnosticMessages(sMany, chem.DiagnosticSpecialPosition)
	if len(msgs) != 257 || !strings.Contains(msgs[len(msgs)-1], "truncated") {
		t.Fatalf("expected 256 detailed + 1 summary special diagnostics, got %d (%v)", len(msgs), msgs[len(msgs)-1])
	}
}

func TestParseCIFDisorderAndMainConformerSelection(t *testing.T) {
	t.Parallel()
	// Equilateral triangle of 1.5 A C-C separations so distance inference alone
	// would connect all three vertices; disorder groups must prevent A-B bonds.
	in := customCellHeader("20", "20", "20", "90", "90", "90") +
		"loop_\n_atom_site_label\n_atom_site_type_symbol\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n_atom_site_occupancy\n_atom_site_disorder_group\n" +
		"CS C 0.5 0.5 0.5 1.0 0\n" +
		"CA C 0.575 0.5 0.5 0.6 1\n" +
		"CB C 0.5375 0.5649519053 0.5 0.4 2\n" +
		"CG C 0.575 0.575 0.5 0.0 0\n"
	s, err := parseCIFString(t, in, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Atoms) != 4 {
		t.Fatalf("expected 4 parsed atoms including alternatives and ghost, got %d", len(s.Atoms))
	}
	groups := map[string]string{}
	idsByLabel := map[string]chem.BaseCellAtomID{}
	for _, a := range s.Atoms {
		groups[a.Label] = a.DisorderGroup
		idsByLabel[a.Label] = a.ID
	}
	if groups["CS"] != "" || groups["CA"] != "1" || groups["CB"] != "2" || groups["CG"] != "" {
		t.Fatalf("unexpected DisorderGroup values: %v", groups)
	}

	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(bonds) != 2 {
		t.Fatalf("expected 2 shared-conformer bonds and no A-B bond, got %+v", bonds)
	}
	for _, b := range bonds {
		pair := map[chem.BaseCellAtomID]bool{b.From: true, b.To: true}
		if pair[idsByLabel["CA"]] && pair[idsByLabel["CB"]] {
			t.Fatal("inferred bond connects mutually exclusive conformers A and B")
		}
		if pair[idsByLabel["CG"]] {
			t.Fatal("inferred bond references zero-occupancy ghost atom")
		}
	}

	main, err := chem.SelectMainConformer(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(main.Atoms) != 2 || !hasDiagnosticKind(main, chem.DiagnosticMainConformer) {
		t.Fatalf("expected main conformer with 2 atoms, got %+v", main)
	}
	kept := map[string]bool{}
	for _, a := range main.Atoms {
		kept[a.Label] = true
	}
	if !kept["CS"] || !kept["CA"] || kept["CB"] || kept["CG"] {
		t.Fatalf("main conformer chose wrong labels: %v", kept)
	}
	// Input structure must remain unmodified.
	if len(s.Atoms) != 4 {
		t.Fatal("SelectMainConformer mutated input")
	}
}

func TestSelectMainConformerLocalityTieBreakAndBondRemap(t *testing.T) {
	t.Parallel()
	atoms := []chem.Atom{
		{ID: 10, SourceSite: 0, Label: "A1", Element: chem.ElementC, Position: chem.Vec3{0, 0, 0}, DisorderGroup: "1", Occupancy: 0.8, OccupancyKnown: true},
		{ID: 20, SourceSite: 1, Label: "A2", Element: chem.ElementC, Position: chem.Vec3{1.2, 0, 0}, DisorderGroup: "2", Occupancy: 0.2, OccupancyKnown: true},
		{ID: 30, SourceSite: 2, Label: "B1", Element: chem.ElementC, Position: chem.Vec3{50, 0, 0}, DisorderGroup: "1", Occupancy: 0.1, OccupancyKnown: true},
		{ID: 40, SourceSite: 3, Label: "B2", Element: chem.ElementC, Position: chem.Vec3{51.2, 0, 0}, DisorderGroup: "2", Occupancy: 0.9, OccupancyKnown: true},
		{ID: 50, SourceSite: 4, Label: "S", Element: chem.ElementO, Position: chem.Vec3{2.5, 0, 0}},
	}
	s := &chem.Structure{
		Epoch: 7,
		Atoms: atoms,
		Bonds: []chem.PeriodicBond{
			{ID: 0, From: 10, To: 20, Kind: chem.BondKindCovalent, Source: chem.BondSourceManual, Order: 2, OrderKnown: true},
			{ID: 1, From: 10, To: 50, Kind: chem.BondKindCovalent, Source: chem.BondSourceManual, Order: 1, OrderKnown: true},
		},
	}
	res, err := chem.SelectMainConformer(s)
	if err != nil {
		t.Fatal(err)
	}
	if res.Epoch != 7 || len(res.Atoms) != 3 {
		t.Fatalf("unexpected result metadata/atoms: %+v", res)
	}
	byID := map[chem.BaseCellAtomID]chem.Atom{}
	for i, a := range res.Atoms {
		if a.ID != chem.BaseCellAtomID(i) {
			t.Fatalf("non-dense atom ID %d", a.ID)
		}
		byID[a.ID] = a
	}
	kept := map[string]bool{}
	for _, a := range res.Atoms {
		kept[a.Label] = true
	}
	if !kept["A1"] || !kept["B2"] || !kept["S"] || kept["A2"] || kept["B1"] {
		t.Fatalf("independent disorder components not chosen independently: %v", kept)
	}
	if len(res.Bonds) != 1 || byID[res.Bonds[0].From].Label != "A1" || byID[res.Bonds[0].To].Label != "S" || !res.Bonds[0].OrderKnown {
		t.Fatalf("bond remapping/dropping wrong: %+v", res.Bonds)
	}
	if s.Bonds[0].From != 10 || s.Atoms[0].ID != 10 {
		t.Fatal("input structure was mutated")
	}

	// Natural tie-break: group "2" beats group "10" at equal occupancy.
	tie, err := chem.SelectMainConformer(&chem.Structure{Atoms: []chem.Atom{
		{ID: 0, Label: "ten", Position: chem.Vec3{0, 0, 0}, DisorderGroup: "10", Occupancy: 0.5, OccupancyKnown: true},
		{ID: 1, Label: "two", Position: chem.Vec3{1, 0, 0}, DisorderGroup: "2", Occupancy: 0.5, OccupancyKnown: true},
	}})
	if err != nil || len(tie.Atoms) != 1 || tie.Atoms[0].Label != "two" {
		t.Fatalf("natural tie-break failed: %+v err=%v", tie, err)
	}

	if _, err := chem.SelectMainConformer(nil); err == nil {
		t.Fatal("nil structure must return error")
	}
}

func TestParseCIFAlternateLocationAndBondPolicy(t *testing.T) {
	t.Parallel()
	in := customCellHeader("20", "20", "20", "90", "90", "90") +
		"loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n_atom_site_occupancy\n_atom_site_label_alt_id\n" +
		"C1A 0.5 0.5 0.5 0.5 A\n" +
		"C1B 0.575 0.5 0.5 0.5 B\n"
	s, err := parseCIFString(t, in, chem.Limits{})
	if err != nil || len(s.Atoms) != 2 {
		t.Fatalf("ParseCIF alt location: atoms=%d err=%v", len(s.Atoms), err)
	}
	if s.Atoms[0].AlternateLocation != "A" || s.Atoms[1].AlternateLocation != "B" {
		t.Fatalf("AlternateLocation not populated: %+v", s.Atoms)
	}
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil || len(bonds) != 0 {
		t.Fatalf("alternate locations 1.5 A apart must not be bonded together: bonds=%+v err=%v", bonds, err)
	}

	// Explicit file bonds are preserved verbatim even across conformers.
	sFile := *s
	sFile.Bonds = []chem.PeriodicBond{{From: s.Atoms[0].ID, To: s.Atoms[1].ID, Source: chem.BondSourceFile}}
	fb, err := chem.InferBonds(context.Background(), &sFile, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil || len(fb) != 1 || fb[0].Source != chem.BondSourceFile {
		t.Fatalf("explicit file bond should be preserved: %+v err=%v", fb, err)
	}
}

func TestInferBondsPeriodicBoundaryAndFiniteInputHardening(t *testing.T) {
	t.Parallel()
	lat, err := chem.NewLattice(10, 10, 10, 90, 90, 90)
	if err != nil {
		t.Fatal(err)
	}
	lat.Periodic = [3]bool{true, false, true}
	mkAtom := func(id chem.BaseCellAtomID, fx, fy, fz float64) chem.Atom {
		f := chem.Fractional{fx, fy, fz}
		return chem.Atom{ID: id, Element: chem.ElementSi, Position: lat.FractionalToCartesian(f), Fractional: f, HasFractional: true}
	}
	s := &chem.Structure{Atoms: []chem.Atom{mkAtom(0, 0.05, 0.5, 0.5), mkAtom(1, 0.95, 0.5, 0.5)}, Cell: &lat}
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil || len(bonds) != 1 || bonds[0].Shift[0] == 0 || bonds[0].Shift[1] != 0 {
		t.Fatalf("expected periodic x-wrap bond with zero y shift, got %+v err=%v", bonds, err)
	}

	s.Bonds = []chem.PeriodicBond{{From: 0, To: 1, Shift: chem.CellOffset{0, 1, 0}, Source: chem.BondSourceManual}}
	if _, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("non-periodic axis Shift must be rejected")
	}
	s.Bonds = nil

	badPos := s
	badPos.Atoms = append([]chem.Atom(nil), s.Atoms...)
	badPos.Atoms[1].Position[0] = math.NaN()
	if _, err := chem.InferBonds(context.Background(), badPos, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("NaN Cartesian position must return error")
	}

	badFrac := s
	badFrac.Atoms = append([]chem.Atom(nil), s.Atoms...)
	badFrac.Atoms[0].Fractional[0] = math.Inf(1)
	if _, err := chem.InferBonds(context.Background(), badFrac, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("Inf fractional coordinate must return error")
	}

	hugeFrac := s
	hugeFrac.Atoms = append([]chem.Atom(nil), s.Atoms...)
	hugeFrac.Atoms[0].Fractional[0] = 1e12
	if _, err := chem.InferBonds(context.Background(), hugeFrac, chem.Limits{}, chem.BondInferenceOptions{}); err == nil {
		t.Fatal("huge fractional displacement must return bounded error")
	}
}

func TestParseCIFLongLinesAndLineEndings(t *testing.T) {
	t.Parallel()
	longComment := "#" + strings.Repeat("x", 1_200_000) + "\n"
	s, err := parseCIFString(t, longComment+minimalCIFHeader+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n", chem.Limits{})
	if err != nil || len(s.Atoms) != 1 {
		t.Fatalf("1.2 MB comment line failed: atoms=%d err=%v", len(s.Atoms), err)
	}
	_, err = parseCIFString(t, longComment+minimalCIFHeader+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n", chem.Limits{MaxBytes: 5000})
	var le *chem.LimitError
	if !errors.As(err, &le) {
		t.Fatalf("MaxBytes must still bound long lines, got %v", err)
	}

	var rowBuf strings.Builder
	rowBuf.WriteString("loop_\n_atom_site_label _atom_site_type_symbol _atom_site_fract_x _atom_site_fract_y _atom_site_fract_z _atom_site_occupancy\n")
	for i := 0; i < 3000; i++ {
		f := 0.001 + float64(i)*0.0003
		fmt.Fprintf(&rowBuf, "C%d C %.4f %.4f %.4f 1 ", i, f, f, f)
	}
	sLong, err := parseCIFString(t, minimalCIFHeader+rowBuf.String(), chem.Limits{})
	if err != nil || len(sLong.Atoms) != 3000 {
		t.Fatalf("3000-row single-line loop (>1 line length) failed: atoms=%d err=%v", len(sLong.Atoms), err)
	}

	longSym := minimalCIFHeader + "_space_group_symop_operation_xyz 'x, y, z" + strings.Repeat(" ", 60_000) + "'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"
	sSym, err := parseCIFString(t, longSym, chem.Limits{})
	if err != nil || len(sSym.Atoms) != 1 {
		t.Fatalf("60 KB quoted symmetry token failed: atoms=%d err=%v", len(sSym.Atoms), err)
	}

	longErrLine := minimalCIFHeader + "_atom_site_fract_x " + strings.Repeat(" ", 100_000) + "bad\n"
	_, err = parseCIFString(t, longErrLine, chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) || pe.Line != 8 || pe.Column <= 100_000 {
		t.Fatalf("expected line 8 column >100000 on long line, got %+v (%v)", pe, err)
	}

	base := minimalCIFHeader + "_note\n;\nhello\nworld\n;\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"
	badRow := minimalCIFHeader + "_note\n;\nhello\nworld\n;\n" + atomLoopHeader + "C1 C NaN 0.2 0.3 1\n"
	lfLines := strings.Count(strings.TrimSuffix(badRow, "\n"), "\n") + 1
	for _, sep := range []string{"\n", "\r\n", "\r"} {
		input := strings.ReplaceAll(base, "\n", sep)
		s, err := parseCIFString(t, input, chem.Limits{})
		if err != nil || len(s.Atoms) != 1 {
			t.Fatalf("line ending %q parse failed: %v", sep, err)
		}
		badInput := strings.ReplaceAll(badRow, "\n", sep)
		_, err = parseCIFString(t, badInput, chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Line != lfLines {
			t.Fatalf("line ending %q expected error at line %d, got %+v (%v)", sep, lfLines, pe, err)
		}
	}
}

func TestParseCIFMultiBlockPolicy(t *testing.T) {
	t.Parallel()
	var meta strings.Builder
	for b := 0; b < 3; b++ {
		meta.WriteString("data_meta_")
		meta.WriteString(strconv.Itoa(b))
		meta.WriteString("\n_title 'metadata'\n_space_group_name_H-M_alt 'P 1'\n")
		meta.WriteString("loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n")
		meta.WriteString("loop_\n_unrelated_a\n_unrelated_b\n")
		for r := 0; r < 200; r++ {
			meta.WriteString("1 2\n")
		}
	}
	structure := minimalCIFHeader + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"
	s, err := parseCIFString(t, meta.String()+structure, chem.Limits{})
	if err != nil || len(s.Atoms) != 1 {
		t.Fatalf("multi-block selection failed: atoms=%d err=%v", len(s.Atoms), err)
	}
	if !hasDiagnosticKind(s, chem.DiagnosticDataBlock) {
		t.Fatalf("expected DiagnosticDataBlock for multi-block selection: %+v", s.Diagnostics)
	}

	// All blocks are syntax-validated: malformed loop row in metadata block is an error.
	badMeta := "data_meta\nloop_\n_a\n_b\n1\n"
	_, err = parseCIFString(t, badMeta+structure, chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected ParseError from malformed metadata block, got %v", err)
	}

	for _, in := range []string{"data_\n_cell_length_a 5\n", structure + "data_\n_title x\n"} {
		_, err := parseCIFString(t, in, chem.Limits{})
		if !errors.As(err, &pe) {
			t.Fatalf("bare data_ must return ParseError, got %v", err)
		}
	}
}

func TestParseCIFFixtureFallbackAndGeomBonds(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/shelx-p21c-fallback.cif")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s, err := chem.ParseCIF(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseCIF fixture: %v", err)
	}
	// Sites 0..2 are general positions (4 images each); Zn1 at (0,0,0) is an
	// inversion-center special position with 2 images in P21/c.
	if len(s.Atoms) != 14 {
		t.Fatalf("expected 4*3 + 2 = 14 expanded atoms, got %d", len(s.Atoms))
	}
	if len(s.Bonds) != 2 {
		t.Fatalf("expected 2 file geom bonds, got %d (%+v)", len(s.Bonds), s.Bonds)
	}
	atomByID := make(map[chem.BaseCellAtomID]chem.Atom, len(s.Atoms))
	for _, a := range s.Atoms {
		atomByID[a.ID] = a
	}
	for _, b := range s.Bonds {
		if b.Source != chem.BondSourceFile || b.OrderKnown {
			t.Fatalf("unexpected bond flags: %+v", b)
		}
		from, to := atomByID[b.From], atomByID[b.To]
		if from.Label == "C1" && to.Label == "O1" {
			if from.DisorderGroup != "" || to.DisorderGroup != "1" {
				t.Fatalf("unexpected endpoint disorder groups: %+v %+v", from, to)
			}
		}
	}
	if !hasDiagnosticKind(s, chem.DiagnosticSpecialPosition) || !hasDiagnosticKind(s, chem.DiagnosticSymmetrySource) {
		t.Fatalf("expected special position and symmetry source diagnostics, got %+v", s.Diagnostics)
	}

	// InferBonds must not add cross-conformer bonds between O1 (group 1) and C2
	// (group 2) alternative images that are geometrically close.
	inferred, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range inferred {
		if b.Source != chem.BondSourceInferred {
			continue
		}
		from, to := atomByID[b.From], atomByID[b.To]
		if from.DisorderGroup != "" && to.DisorderGroup != "" && from.DisorderGroup != to.DisorderGroup {
			t.Fatalf("cross-conformer inferred bond in fixture: %+v between %s (%s) and %s (%s)",
				b, from.Label, from.DisorderGroup, to.Label, to.DisorderGroup)
		}
	}
}

func TestParseCIFOverlapScanBudgetAndDataBlockLimit(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString(minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n")
	for i := 0; i < 2500; i++ {
		b.WriteString("C0 0.5 0.5 0.5\n")
	}
	s, err := parseCIFString(t, b.String(), chem.Limits{})
	if err != nil || len(s.Atoms) != 2500 {
		t.Fatalf("coincident sites parse failed: atoms=%d err=%v", len(s.Atoms), err)
	}
	foundScanTruncated := false
	for _, msg := range diagnosticMessages(s, chem.DiagnosticSiteOverlap) {
		if strings.Contains(msg, "overlap scan truncated") {
			foundScanTruncated = true
		}
	}
	if !foundScanTruncated {
		t.Fatal("expected bounded overlap scan truncation diagnostic")
	}

	var many strings.Builder
	for i := 0; i < 4100; i++ {
		many.WriteString("data_b\n_title x\n")
	}
	_, err = parseCIFString(t, many.String(), chem.Limits{})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "CIF data_ blocks" {
		t.Fatalf("expected CIF data_ blocks LimitError, got %v", err)
	}
}
