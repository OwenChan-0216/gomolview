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

func minimalCIF2(body string) string {
	return "##CIF_2.0\n" + body
}

func TestParseCIF2MagicVariantsAndBasicSites(t *testing.T) {
	body := minimalCIFHeader + atomLoopHeader + "C1 C 0.1(2) 0.2 0.3 ?\nO1 O 0.4 0.5 0.6 0.75\n"
	for _, header := range []string{
		"##CIF_2.0\n",
		`#\#CIF_2.0` + "\n",
		"\uFEFF##CIF_2.0\n",
		"\uFEFF" + `#\#CIF_2.0` + "\r\n",
		"##CIF_2.0 generated-by-test comment\n",
	} {
		in := header + strings.ReplaceAll(body, "\n", "\r\n")
		s, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
		if err != nil {
			t.Fatalf("magic variant %q failed: %v", header, err)
		}
		if len(s.Atoms) != 2 || s.Cell == nil || s.Cell.A[0] != 5 {
			t.Fatalf("unexpected structure: %+v", s)
		}
		if s.Atoms[0].Element != chem.ElementC || s.Atoms[1].Element != chem.ElementO {
			t.Fatalf("element semantics mismatch: %+v", s.Atoms)
		}
		if s.Atoms[0].OccupancyKnown || !s.Atoms[1].OccupancyKnown || s.Atoms[1].Occupancy != 0.75 {
			t.Fatalf("occupancy handling mismatch: %+v", s.Atoms)
		}
		for _, a := range s.Atoms {
			if a.SymmetryOperation != 0 || !a.HasFractional {
				t.Fatalf("implicit P1 flags mismatch: %+v", a)
			}
		}
	}
}

func TestParseCIF2ReusesCIFSemantics(t *testing.T) {
	for _, path := range []string{
		"testdata/p1-simple-cubic.cif",
		"testdata/p21c-explicit-ops.cif",
		"testdata/triclinic-p1.cif",
		"testdata/special-position-p21c.cif",
		"testdata/cartesian-uncertainty.cif",
		"testdata/geom-bond-p21c.cif",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := chem.ParseCIF(context.Background(), strings.NewReader(string(data)), chem.Limits{})
		if err != nil {
			t.Fatalf("ParseCIF reference failed for %s: %v", path, err)
		}
		got, err := chem.ParseCIF2(context.Background(), strings.NewReader("##CIF_2.0\n"+string(data)), chem.Limits{})
		if err != nil {
			t.Fatalf("ParseCIF2 failed for %s: %v", path, err)
		}
		if len(got.Atoms) != len(ref.Atoms) || len(got.Bonds) != len(ref.Bonds) || got.Cell == nil {
			t.Fatalf("shape mismatch for %s: atoms %d/%d bonds %d/%d", path, len(got.Atoms), len(ref.Atoms), len(got.Bonds), len(ref.Bonds))
		}
		for i := range got.Atoms {
			a, b := got.Atoms[i], ref.Atoms[i]
			if a.Element != b.Element || a.Label != b.Label || a.SourceSite != b.SourceSite || a.SymmetryOperation != b.SymmetryOperation || dist3(a.Position, b.Position) > 1e-9 {
				t.Fatalf("atom %d mismatch for %s: %+v vs %+v", i, path, a, b)
			}
		}
		for i := range got.Bonds {
			a, b := got.Bonds[i], ref.Bonds[i]
			if a.From != b.From || a.To != b.To || a.Shift != b.Shift || a.Source != b.Source {
				t.Fatalf("bond %d mismatch for %s: %+v vs %+v", i, path, a, b)
			}
		}
	}
}

func TestParseCIF2QuotesAndSemicolonText(t *testing.T) {
	in := minimalCIF2(minimalCIFHeader +
		"_description\n; opening line has text\nsecond 'quoted' line\n;\n" +
		"_note '''multi\nline with \"double\" and 'single'\nend'''\n" +
		"_nonascii 'Café αβγ'\n" +
		atomLoopHeader + "'''C'1''' C 0.1 0.2 0.3 1\n")
	s, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("CIF2 strings parse failed: %v", err)
	}
	if s.Atoms[0].Label != "C'1" || s.Atoms[0].Element != chem.ElementC {
		t.Fatalf("unexpected triple-quoted label: %+v", s.Atoms[0])
	}
}

func TestParseCIF2ListsAndTablesBounded(t *testing.T) {
	in := minimalCIF2(minimalCIFHeader +
		"_matrix [ [1 2 3] [4 5 6] ]\n" +
		"_nested_tables { 'a': {x:[1 2] y:2} unquoted:[3 4] '''multi key''':\"v\" }\n" +
		"_empty1 [] _empty2 {} _mixed [ [] {} [] ]\n" +
		"_bare 'semi;colon'\n_plain plain'quote\n" +
		"loop_\n_note_a\n_note_b\n1 [10 20]\n{'k':5} 2\n{u:3 v:4} \"s\"\nstop_\n" +
		atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n")
	s, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("bounded container handling failed: %v", err)
	}
	if len(s.Atoms) != 1 {
		t.Fatalf("expected 1 atom, got %d", len(s.Atoms))
	}

	deep := minimalCIF2(minimalCIFHeader + "_deep " + strings.Repeat("[", 70) + strings.Repeat("]", 70) + "\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n")
	_, err = chem.ParseCIF2(context.Background(), strings.NewReader(deep), chem.Limits{})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "CIF2 container nesting depth" {
		t.Fatalf("expected container depth LimitError, got %v", err)
	}

	containerBad := []string{
		"_bad [1 2",
		"_bad [1 }",
		"_bad { 'a':1 ]",
		"_bad {'a' 1}",
		"_bad {'a' : 1}",
		"_bad {'a':}",
		"_bad {'a':]",
		"_bad {[1]:2}",
		"_bad [[1][2]]",
		"_bad {'a':[1 2]'b':3}",
		"_bad [_atom_site_label]",
		"_bad ;unterminated\nno close\n",
		"_cell_length_a [5]",
		"_atom_site_fract_x {a:1}",
	}
	for _, extra := range containerBad {
		_, err := chem.ParseCIF2(context.Background(), strings.NewReader(minimalCIF2(extra+"\n"+minimalCIFHeader+atomLoopHeader+"C1 C 0.1 0.2 0.3 1\n")), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Format != "CIF2" {
			t.Fatalf("expected CIF2 ParseError for %q, got %v", extra, err)
		}
	}

	badLoop := minimalCIF2(minimalCIFHeader + "loop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\nC1 [0.1] 0.2 0.3\n")
	_, err = chem.ParseCIF2(context.Background(), strings.NewReader(badLoop), chem.Limits{})
	if !errors.As(err, new(*chem.ParseError)) {
		t.Fatalf("expected ParseError for list in atom loop, got %v", err)
	}
}

func TestParseCIF2RejectsSTAR2AndCIF1Syntax(t *testing.T) {
	cases := []string{
		"\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n", // leading newline before magic
		"##CIF_2.1\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n",
		"##CIF_2.0extra\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n",
		"data_x\n" + minimalCIFHeader,
		minimalCIF2("save_foo\n_a 1\nsave_\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n"),
		minimalCIF2(minimalCIFHeader + "save_ outer\nsave_ inner\nsave_\nsave_\n"),
		minimalCIF2("global_\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n"),
		minimalCIF2("_frame $ref\n" + minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\n"),
		minimalCIF2("data_\n"),
		minimalCIF2(minimalCIFHeader + "stop_\n"),
		minimalCIF2(minimalCIFHeader + "_a\nloop_\n_b\n1\n"),
		minimalCIF2(minimalCIFHeader + "_a 1 _a 2\n"),
		minimalCIF2(minimalCIFHeader + atomLoopHeader + "'it''s' C 0 0 0 1\n"),
		minimalCIF2(minimalCIFHeader + atomLoopHeader + "'multi\nline' C 0 0 0 1\n"),
		minimalCIF2(minimalCIFHeader + atomLoopHeader + "'unterminated\n"),
		minimalCIF2(minimalCIFHeader + "'''\nunclosed\n"),
	}
	for i, in := range cases {
		s, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || s != nil || pe.Format != "CIF2" || pe.Line <= 0 || pe.Column <= 0 {
			t.Fatalf("case %d: expected located CIF2 ParseError, got s=%v pe=%+v err=%v", i, s, pe, err)
		}
	}
}

func TestParseCIF2UTF8AndControlValidation(t *testing.T) {
	base := []byte(minimalCIF2(minimalCIFHeader + "_title 'PLACEHOLDER'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"))
	for _, bad := range [][]byte{
		{0xff, 0xfe},
		{0xc0, 0x80}, // overlong encoding
		{0xe2, 0x82}, // truncated 3-byte sequence
	} {
		in := strings.Replace(string(base), "PLACEHOLDER", string(bad), 1)
		_, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
		var pe *chem.ParseError
		if !errors.As(err, &pe) || pe.Format != "CIF2" {
			t.Fatalf("invalid UTF-8 %v not rejected with ParseError: %v", bad, err)
		}
	}
	// Invalid UTF-8 inside a comment and inside triple-quoted string must also fail.
	_, err := chem.ParseCIF2(context.Background(), strings.NewReader("##CIF_2.0\n# comment "+string([]byte{0xff})+"\n"), chem.Limits{})
	if !errors.As(err, new(*chem.ParseError)) {
		t.Fatalf("invalid UTF-8 in comment accepted: %v", err)
	}
	for _, bad := range []string{"\x00", "\x01", "\x0b", "\x1f", "\x7f"} {
		in := strings.Replace(string(base), "PLACEHOLDER", "ok"+bad+"bad", 1)
		_, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{})
		if !errors.As(err, new(*chem.ParseError)) {
			t.Fatalf("control char %q accepted: %v", bad, err)
		}
	}
}

func TestParseCIF2LimitsAndCancellation(t *testing.T) {
	in := minimalCIF2(minimalCIFHeader + atomLoopHeader + "C1 C 0 0 0 1\nC2 C 0.5 0.5 0.5 1\n")
	var le *chem.LimitError
	if _, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{MaxAtoms: 1}); !errors.As(err, &le) {
		t.Fatalf("MaxAtoms not enforced: %v", err)
	}
	if _, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{MaxBytes: 50}); !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("MaxBytes not enforced: %v", err)
	}

	symLoop := minimalCIF2(minimalCIFHeader + "loop_\n_space_group_symop_operation_xyz\n'x,y,z'\n'-x,-y,-z'\n" + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n")
	if _, err := chem.ParseCIF2(context.Background(), strings.NewReader(symLoop), chem.Limits{MaxSymmetryOperations: 1}); !errors.As(err, &le) {
		t.Fatalf("MaxSymmetryOperations not enforced: %v", err)
	}
	if _, err := chem.ParseCIF2(context.Background(), strings.NewReader(symLoop), chem.Limits{MaxCellInstances: 1}); !errors.As(err, &le) {
		t.Fatalf("MaxCellInstances not enforced: %v", err)
	}

	var nilCtx context.Context
	if _, err := chem.ParseCIF2(nilCtx, strings.NewReader(in), chem.Limits{}); err == nil {
		t.Fatal("nil context accepted")
	}
	if _, err := chem.ParseCIF2(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := chem.ParseCIF2(context.Background(), strings.NewReader(in), chem.Limits{MaxAtoms: -1}); err == nil {
		t.Fatal("negative limits accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseCIF2(ctx, strings.NewReader(in), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	r := &cancelAfterReader{data: minimalCIF2("data_c\n_meta [" + strings.Repeat("1 2 3 4 5 6 7 8 9 0 ", 2000) + "]\n"), cancel: cancel2, after: 2}
	_, err := chem.ParseCIF2(ctx2, r, chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation during stream, got %v", err)
	}

	// ParseError location points to offending value line and byte column.
	prefix := minimalCIF2(minimalCIFHeader + atomLoopHeader)
	text := prefix + "C1 C bad 0 0 1\n"
	s, err := chem.ParseCIF2(context.Background(), strings.NewReader(text), chem.Limits{})
	var pe *chem.ParseError
	wantLine := strings.Count(prefix, "\n") + 1
	if err == nil || s != nil || !errors.As(err, &pe) || pe.Line != wantLine || pe.Column != 6 {
		t.Fatalf("expected coordinate error at line %d col 6, got s=%v pe=%+v err=%v", wantLine, s, pe, err)
	}
}

func FuzzParseCIF2(f *testing.F) {
	seeds := []string{
		minimalCIF2(minimalCIFHeader + atomLoopHeader + "C1 C 0.1 0.2 0.3 1\n"),
		"#\\#CIF_2.0\n" + minimalCIFHeader + "_sym 'x,y,z'\nloop_\n_atom_site_label\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\nA C 0 0 0\n",
		minimalCIF2(minimalCIFHeader + "_t { 'a':[1 2 {'b':(3)}] c:'''hi''' } " + "[]\n"),
		minimalCIF2(minimalCIFHeader + "_t [ [1] {a:b} [] {} ]\n"),
		string([]byte{0xef, 0xbb, 0xbf, '#', '#', 'C', 'I', 'F', '_', '2', '.', '0', '\n', 'd', 'a', 't', 'a', '_', 0xff, '\n'}),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 1000, MaxSymmetryOperations: 64, MaxCellInstances: 10000, MaxBonds: 10000}
		s, err := chem.ParseCIF2(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			var pe *chem.ParseError
			if errors.As(err, &pe) && pe.Format != "CIF2" {
				t.Fatalf("ParseError Format = %q, want CIF2: %v", pe.Format, err)
			}
			return
		}
		if s.Cell == nil || len(s.Atoms) == 0 || len(s.Atoms) > lim.MaxAtoms {
			t.Fatalf("unexpected structure shape: %+v", s)
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) {
				t.Fatalf("non-dense atom ID: %v", a.ID)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position")
				}
			}
			for _, v := range a.Fractional {
				if !(v >= 0 && v < 1) {
					t.Fatalf("fractional out of range: %v", v)
				}
			}
			if a.OccupancyKnown && (a.Occupancy < 0 || a.Occupancy > 1) {
				t.Fatalf("occupancy out of range: %v", a.Occupancy)
			}
		}
	})
}
