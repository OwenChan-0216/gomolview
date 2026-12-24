package chem_test

import (
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

const pdbxHeader = `data_test
_cell.length_a 20
_cell.length_b 21
_cell.length_c 22
_cell.angle_alpha 90
_cell.angle_beta 91
_cell.angle_gamma 92
loop_
_space_group_symop.id
_space_group_symop.operation_xyz
1 'x,y,z'
2 '-x,-y,-z'
`

const pdbxLoopTags = `loop_
_atom_site.group_PDB
_atom_site.id
_atom_site.type_symbol
_atom_site.label_atom_id
_atom_site.label_alt_id
_atom_site.Cartn_x
_atom_site.Cartn_y
_atom_site.Cartn_z
_atom_site.occupancy
_atom_site.pdbx_PDB_model_num
`

func parseMMCIFString(t *testing.T, in string, lim chem.Limits) (*chem.Structure, error) {
	t.Helper()
	return chem.ParseMMCIF(context.Background(), strings.NewReader(in), lim)
}

func TestParseMMCIFCartesianASUFirstModel(t *testing.T) {
	t.Parallel()
	in := pdbxHeader + pdbxLoopTags + `ATOM 1 C CA A 1.0 2.0 3.0 0.5 2
HETATM 2 O O1 . 4.0 5.0 6.0 1.0 1
ATOM 3 C CB B -1.0 0.5 9.25 ? 2
ATOM 4 N CA . 10 11 12 0.2 3
ATOM 5 O OG A 13 14 15 1 1
`
	s, err := parseMMCIFString(t, in, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMMCIF: %v", err)
	}
	if s.Cell != nil || len(s.Bonds) != 0 || len(s.Atoms) != 2 {
		t.Fatalf("ASU/model selection mismatch: atoms=%d bonds=%d cell=%v", len(s.Atoms), len(s.Bonds), s.Cell)
	}
	// First row encountered has model 2, so model 2 is the first model of this stream.
	if s.Atoms[0].Position != (chem.Vec3{1, 2, 3}) || s.Atoms[1].Position != (chem.Vec3{-1, 0.5, 9.25}) {
		t.Fatalf("positions must be verbatim unwrapped Cartesian ASU positions: %+v", s.Atoms)
	}
	if s.Atoms[0].Element != chem.ElementC || s.Atoms[1].Element != chem.ElementC || s.Atoms[0].AlternateLocation != "A" {
		t.Fatalf("element/altLoc mismatch: %+v", s.Atoms)
	}
	if !s.Atoms[0].OccupancyKnown || s.Atoms[0].Occupancy != 0.5 || s.Atoms[1].OccupancyKnown {
		t.Fatalf("occupancy mismatch: %+v", s.Atoms)
	}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.SymmetryOperation != 0 || a.HasFractional || a.Fractional != (chem.Fractional{}) {
			t.Fatalf("atom identity/cell metadata mismatch: %+v", a)
		}
	}
}

func TestParseMMCIFStandardModel1HETATMAndAlt(t *testing.T) {
	t.Parallel()
	in := pdbxHeader + pdbxLoopTags + `HETATM 1 Zn ZN . 0 0 0 1 1
ATOM 2 C N . 1.1 0 0 ? 1
ATOM 3 C CA A 2 0 0 0.4 1
ATOM 4 C CA B 2.1 0 0 0.6 1
ATOM 5 O OXT . 3 0 0 1 2
`
	s, err := parseMMCIFString(t, in, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Atoms) != 4 || s.Atoms[0].Element != chem.ElementZn || s.Atoms[0].Label != "ZN" {
		t.Fatalf("ATOM/HETATM rows mismatch: %+v", s.Atoms)
	}
	if s.Atoms[2].AlternateLocation != "A" || s.Atoms[3].AlternateLocation != "B" || s.Atoms[1].AlternateLocation != "" {
		t.Fatalf("altLoc mapping mismatch: %+v", s.Atoms)
	}

	// Without a model column all rows belong to one model; label falls back to type_symbol.
	in2 := "data_n\nloop_\n_atom_site.type_symbol\n_atom_site.Cartn_x\n_atom_site.Cartn_y\n_atom_site.Cartn_z\nC 1 2 3\nO 4 5 6 stop_\n"
	s2, err := parseMMCIFString(t, in2, chem.Limits{})
	if err != nil || len(s2.Atoms) != 2 || s2.Atoms[0].Label != "C" || s2.Atoms[1].Element != chem.ElementO {
		t.Fatalf("no-model fallback failed: %+v %v", s2, err)
	}

	// Scalar single-site dot tags are accepted.
	in3 := "data_scalar\n_atom_site.label_atom_id CA1\n_atom_site.type_symbol N\n_atom_site.Cartn_x 1.5\n_atom_site.Cartn_y 2.5\n_atom_site.Cartn_z 3.5\n"
	s3, err := parseMMCIFString(t, in3, chem.Limits{})
	if err != nil || len(s3.Atoms) != 1 || s3.Atoms[0].Position != (chem.Vec3{1.5, 2.5, 3.5}) || s3.Atoms[0].Element != chem.ElementN {
		t.Fatalf("scalar site failed: %+v %v", s3, err)
	}
}

func TestParseMMCIFMultiBlockSaveAndUncertainties(t *testing.T) {
	t.Parallel()
	in := `data_meta
_note
;semicolon
multi line text
;
save_nested
loop_
_foo.x
_bar.y
1 2
save_

` + strings.ReplaceAll(pdbxHeader+pdbxLoopTags, "\n", "\r\n") + "HETATM 1 C C1 . 1.25(4) 2 3 1 1\r\n"
	s, err := parseMMCIFString(t, in, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseMMCIF multi-block/save: %v", err)
	}
	if len(s.Atoms) != 1 || s.Atoms[0].Position[0] != 1.25 {
		t.Fatalf("unexpected atoms: %+v", s.Atoms)
	}
	foundBlockDiag := false
	for _, d := range s.Diagnostics {
		if d.Kind == chem.DiagnosticDataBlock {
			foundBlockDiag = true
		}
	}
	if !foundBlockDiag {
		t.Fatalf("missing DiagnosticDataBlock: %+v", s.Diagnostics)
	}

	// CR-only line endings are handled by the CIF lexer.
	crInput := strings.ReplaceAll("data_cr\nloop_\n_atom_site.type_symbol\n_atom_site.Cartn_x\n_atom_site.Cartn_y\n_atom_site.Cartn_z\nO 1 2 3\n", "\n", "\r")
	if cr, err := parseMMCIFString(t, crInput, chem.Limits{}); err != nil || len(cr.Atoms) != 1 {
		t.Fatalf("CR-only input failed: %v", err)
	}

	// Two candidate atom blocks are ambiguous.
	if _, err := parseMMCIFString(t, in+"\n"+pdbxHeader+pdbxLoopTags+"ATOM 1 C C . 0 0 0 1 1\n", chem.Limits{}); err == nil {
		t.Fatal("ambiguous atom_site blocks must fail")
	}
}

func TestParseMMCIFErrorsLimitsAndCancellation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
	}{
		{"fract only", "loop_\n_atom_site.label\n_atom_site.fract_x\n_atom_site.fract_y\n_atom_site.fract_z\nC1 0 0 0\n"},
		{"partial cartn", "loop_\n_atom_site.label_atom_id\n_atom_site.Cartn_x\n_atom_site.Cartn_y\nC1 0 0\n"},
		{"nan coord", pdbxLoopTags + "ATOM 1 C C . NaN 0 0 1 1\n"},
		{"missing coord", pdbxLoopTags + "ATOM 1 C C . . 0 0 1 1\n"},
		{"bad occ", pdbxLoopTags + "ATOM 1 C C . 0 0 0 1.2 1\n"},
		{"missing model", pdbxLoopTags + "ATOM 1 C C . 0 0 0 1 ?\n"},
		{"zero model", pdbxLoopTags + "ATOM 1 C C . 0 0 0 1 0\n"},
		{"incomplete row", pdbxLoopTags + "ATOM 1 C C . 0 0 0\n"},
		{"no atom tags", "_cell.length_a 5\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := "data_x\n" + tc.body
			s, err := parseMMCIFString(t, in, chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected failure, s=%v err=%v", s != nil, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) || pe.Format != "mmCIF" || pe.Line < 1 || pe.Column < 1 {
				t.Fatalf("expected located mmCIF ParseError, got %T %v", err, err)
			}
		})
	}

	// Later models are discarded during streaming and do not consume MaxAtoms.
	var ensemble strings.Builder
	ensemble.WriteString("data_e\n" + pdbxLoopTags)
	ensemble.WriteString("ATOM 1 C C . 0 0 0 1 1\n")
	for i := 0; i < 100; i++ {
		ensemble.WriteString("ATOM 2 C C . 1 1 1 1 2\n")
	}
	s, err := parseMMCIFString(t, ensemble.String(), chem.Limits{MaxAtoms: 2})
	if err != nil || len(s.Atoms) != 1 {
		t.Fatalf("later models should not hit MaxAtoms: atoms=%d err=%v", lenOrZeroAtoms(s), err)
	}

	tooMany := "data_e\n" + pdbxLoopTags + "ATOM 1 C C . 0 0 0 1 1\nATOM 2 C C . 1 1 1 1 1\n"
	_, err = parseMMCIFString(t, tooMany, chem.Limits{MaxAtoms: 1})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "MaxAtoms" {
		t.Fatalf("expected MaxAtoms LimitError, got %v", err)
	}
	_, err = parseMMCIFString(t, tooMany, chem.Limits{MaxBytes: 40})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("expected MaxBytes LimitError, got %v", err)
	}
	if _, err := parseMMCIFString(t, tooMany, chem.Limits{MaxBonds: -1}); err == nil {
		t.Fatal("negative limit must fail")
	}
	var nilCtx context.Context
	if _, err := chem.ParseMMCIF(nilCtx, strings.NewReader(tooMany), chem.Limits{}); err == nil {
		t.Fatal("nil ctx must fail")
	}
	if _, err := chem.ParseMMCIF(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader must fail")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chem.ParseMMCIF(ctx, strings.NewReader(tooMany), chem.Limits{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled error = %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	r := &mmcifCancelReader{r: strings.NewReader(ensemble.String()), cancel: cancel2, after: 200}
	_, err = chem.ParseMMCIF(ctx2, r, chem.Limits{MaxBytes: 1 << 20})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream cancellation error = %v", err)
	}
}

func lenOrZeroAtoms(s *chem.Structure) int {
	if s == nil {
		return 0
	}
	return len(s.Atoms)
}

type mmcifCancelReader struct {
	r      io.Reader
	cancel context.CancelFunc
	after  int
	read   int
}

func (r *mmcifCancelReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.read += n
	if r.read >= r.after {
		r.cancel()
	}
	return n, err
}

func TestParseMMCIFInferBondsSupplement(t *testing.T) {
	t.Parallel()
	in := "data_b\nloop_\n_atom_site.type_symbol\n_atom_site.Cartn_x\n_atom_site.Cartn_y\n_atom_site.Cartn_z\nC 0 0 0\nO 1.2 0 0\n"
	s, err := parseMMCIFString(t, in, chem.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil || len(bonds) != 1 || bonds[0].Source != chem.BondSourceInferred || bonds[0].Shift != (chem.CellOffset{}) {
		t.Fatalf("InferBonds supplement failed: %+v %v", bonds, err)
	}
}

func FuzzParseMMCIF(f *testing.F) {
	for _, s := range []string{
		"data_a\n" + pdbxLoopTags + "ATOM 1 C CA A 0.1 0.2 0.3 1 1\nATOM 2 O O . 1 2 3 ? 2\n",
		pdbxHeader + "loop_\n_atom_site.type_symbol\n_atom_site.Cartn_x\n_atom_site.Cartn_y\n_atom_site.Cartn_z\nC 0 0 0 stop_\n",
		"data_s\n_atom_site.type_symbol N\n_atom_site.Cartn_x 1\n_atom_site.Cartn_y 2\n_atom_site.Cartn_z 3\n",
		"data_bad\nloop_\n_atom_site.label_atom_id\n", "not cif", "",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000, MaxBonds: 20000, MaxSymmetryOperations: 64, MaxCellInstances: 20000}
		s, err := chem.ParseMMCIF(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if s.Cell != nil || len(s.Bonds) != 0 || len(s.Atoms) == 0 || len(s.Atoms) > 2000 {
			t.Fatalf("unexpected successful structure: atoms=%d cell=%v bonds=%d", len(s.Atoms), s.Cell, len(s.Bonds))
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.HasFractional || a.SymmetryOperation != 0 {
				t.Fatalf("invalid atom metadata: %+v", a)
			}
			if a.OccupancyKnown && (a.Occupancy < 0 || a.Occupancy > 1 || math.IsNaN(a.Occupancy)) {
				t.Fatalf("invalid occupancy: %+v", a)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite coordinate")
				}
			}
		}
	})
}
