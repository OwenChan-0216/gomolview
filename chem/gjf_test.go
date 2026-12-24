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

func TestParseGJFCartesianBasic(t *testing.T) {
	t.Parallel()
	in := "%mem=1GB\r\n%nprocshared=2\r\n#p hf/6-31g(d)\r\nopt freq\r\n\r\nwater molecule\r\nsecond title line\r\n\r\n-1 2\r\n  O 0.0 0.0 0.0\r\nH 0.757 0.586 0.0\r\nD 0.0 -0.9 0.0\r\n8 0.1 0.2 0.3"
	s, err := chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseGJF failed: %v", err)
	}
	if s.Cell != nil || len(s.Bonds) != 0 {
		t.Fatalf("unexpected Cell or Bonds: %+v", s)
	}
	wantElem := []chem.Element{chem.ElementO, chem.ElementH, chem.ElementH, chem.ElementO}
	wantLabel := []string{"O", "H", "D", "8"}
	wantPos := []chem.Vec3{{0, 0, 0}, {0.757, 0.586, 0}, {0, -0.9, 0}, {0.1, 0.2, 0.3}}
	if len(s.Atoms) != len(wantElem) {
		t.Fatalf("atom count = %d, want %d", len(s.Atoms), len(wantElem))
	}
	for i, a := range s.Atoms {
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
			t.Fatalf("atom %d identity: ID=%d SourceSite=%d", i, a.ID, a.SourceSite)
		}
		if a.Element != wantElem[i] || a.Label != wantLabel[i] || a.Position != wantPos[i] {
			t.Fatalf("atom %d = elem %v label %q pos %v, want elem %v label %q pos %v", i, a.Element, a.Label, a.Position, wantElem[i], wantLabel[i], wantPos[i])
		}
		if a.HasFractional || a.OccupancyKnown || a.Occupancy != 0 || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected flags on atom %d: %+v", i, a)
		}
	}
}

func TestParseGJFBohrAndUnitsOverride(t *testing.T) {
	t.Parallel()
	const bohr = 0.529177210903
	for _, tc := range []struct {
		name  string
		route string
		wantX float64
	}{
		{"default angstrom", "# hf/sto-3g", 2},
		{"units=bohr", "#p hf/sto-3g units=bohr", 2 * bohr},
		{"units(bohr) uppercase", "#p hf/sto-3g UNITS(BOHR)", 2 * bohr},
		{"units=au", "#p units=au", 2 * bohr},
		{"later angstrom overrides bohr", "#p units=bohr\nopt Units=Angstrom", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := tc.route + "\n\nt\n\n0 1\nC 2 0 0\n\n"
			s, err := chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{})
			if err != nil {
				t.Fatalf("ParseGJF failed: %v", err)
			}
			if math.Abs(s.Atoms[0].Position[0]-tc.wantX) > 1e-14 {
				t.Fatalf("x = %.16g, want %.16g", s.Atoms[0].Position[0], tc.wantX)
			}
		})
	}
}

func TestParseGJFPseudoAtoms(t *testing.T) {
	t.Parallel()
	in := "# hf/sto-3g\n\ndummy and ghost\n\n0 1\nX 0 0 0\nbq 1 2 3\n0 -1 -2 -3\nBq 4 5 6\n"
	s, err := chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseGJF failed: %v", err)
	}
	labels := []string{"X", "bq", "0", "Bq"}
	for i, a := range s.Atoms {
		if a.Element != chem.ElementUnknown || a.Label != labels[i] || a.Element.CovalentRadius() != 0 {
			t.Fatalf("pseudo atom %d unexpected: %+v", i, a)
		}
	}
	if s.Atoms[2].Position != (chem.Vec3{-1, -2, -3}) {
		t.Fatalf("pseudo position wrong: %v", s.Atoms[2].Position)
	}
}

func TestParseGJFRejections(t *testing.T) {
	t.Parallel()
	validHead := "# hf/sto-3g\n\ntitle\n\n0 1\n"
	cases := []struct {
		name    string
		in      string
		line    int
		wantMsg string
	}{
		{"percent chk", "%chk=water.chk\n# hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\n", 1, "checkpoint"},
		{"percent oldchk case", "%MEM=1G\n%OldChk = old.chk\n# hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\n", 2, "checkpoint"},
		{"geom check", "#p hf/6-31g geom=check\n\nt\n\n0 1\nC 0 0 0\n", 1, "checkpoint"},
		{"geom allcheck", "#p geom=(allcheck)\n\nt\n\n0 1\nC 0 0 0\n", 1, "checkpoint"},
		{"guess read", "#p hf/6-31g guess=read\n\nt\n\n0 1\nC 0 0 0\n", 1, "checkpoint"},
		{"z-matrix route", "# hf/sto-3g z-matrix\n\nt\n\n0 1\nC 0 0 0\n", 1, "Z-matrix"},
		{"zmat route case", "#p opt=zmat hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\n", 1, "Z-matrix"},
		{"z-matrix on later route line", "#p hf/6-31g(d)\nOpt=(Z-Matrix,Cartesian)\n\nt\n\n0 1\nC 0 0 0\n", 2, "Z-matrix"},
		{"z-matrix two field row", "# hf/sto-3g\n\nt\n\n0 1\nO\n", 6, "Cartesian"},
		{"z-matrix three field row", validHead + "O 1 1.04\n", 6, "Z-matrix"},
		{"at include first line", "@water.gjf\n# hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\n", 1, "inclusion"},
		{"at include inside geometry", validHead + "C 0 0 0\n  @extra.gjf\n", 7, "inclusion"},
		{"TV bare in geometry", validHead + "C 0 0 0\nTV\n1 0 0 0 1 0\n", 7, "PBC TV"},
		{"tv with numbers", validHead + "tv 1.0 0.0 0.0 0.0 1.0 0.0\n", 6, "PBC TV"},
		{"TV after blank geometry terminator", validHead + "C 0 0 0\n\nTV\n", 8, "PBC TV"},
		{"extra modredundant after blank", validHead + "C 0 0 0\n\nB 1 2 1.3\n", 8, "unexpected content"},
		{"extra basis section after blank", validHead + "C 0 0 0\n\nC 0\nSP 1 1.0\n****\n", 8, "unexpected content"},
		{"missing route", "%mem=1G\n\nt\n\n0 1\nC 0 0 0\n", 3, "route"},
		{"route without terminating blank", "# hf/sto-3g", 2, "blank line"},
		{"missing title", "# hf/sto-3g\n\n\n0 1\nC 0 0 0\n", 3, "title"},
		{"title without blank", "# hf/sto-3g\n\ntitle", 4, "title section"},
		{"missing charge line", "# hf/sto-3g\n\nt\n\n", 5, "charge/multiplicity"},
		{"charge three fields", "# hf/sto-3g\n\nt\n\n0 1 2\nC 0 0 0\n", 5, "two integers"},
		{"charge decimal", "# hf/sto-3g\n\nt\n\n0.5 1\nC 0 0 0\n", 5, "invalid charge"},
		{"charge overflow", "# hf/sto-3g\n\nt\n\n999999999999 1\nC 0 0 0\n", 5, "invalid charge"},
		{"mult zero", "# hf/sto-3g\n\nt\n\n0 0\nC 0 0 0\n", 5, "multiplicity"},
		{"mult negative", "# hf/sto-3g\n\nt\n\n0 -1\nC 0 0 0\n", 5, "multiplicity"},
		{"mult underscore", "# hf/sto-3g\n\nt\n\n0 1_0\nC 0 0 0\n", 5, "multiplicity"},
		{"unknown element", validHead + "Foo 0 0 0\n", 6, "unknown element"},
		{"atomic number 119", validHead + "119 0 0 0\n", 6, "unknown element"},
		{"nan coordinate", validHead + "C NaN 0 0\n", 6, "invalid Cartesian coordinate"},
		{"inf coordinate", validHead + "C 0 -Inf 0\n", 6, "invalid Cartesian coordinate"},
		{"hex coordinate", validHead + "C 0x1p0 0 0\n", 6, "invalid Cartesian coordinate"},
		{"extra coordinate fields", validHead + "C 0 0 0 1.2\n", 6, "4 fields"},
		{"empty geometry blank then eof", validHead + "\n", 6, "contains no atoms"},
		{"unknown units value", "# hf/sto-3g units=nm\n\nt\n\n0 1\nC 0 0 0\n", 1, "Units"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := chem.ParseGJF(context.Background(), strings.NewReader(tc.in), chem.Limits{})
			if err == nil || s != nil {
				t.Fatalf("expected error and nil structure, got s=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *ParseError, got %T: %v", err, err)
			}
			if pe.Format != "GJF" || pe.Line != tc.line || pe.Column <= 0 {
				t.Fatalf("ParseError position = format %s line %d col %d, want GJF line %d col>0 (%v)", pe.Format, pe.Line, pe.Column, tc.line, pe)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantMsg)
			}
		})
	}
}

func TestParseGJFLimitsAndArguments(t *testing.T) {
	t.Parallel()
	in := "# hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\nH 0 0 1\nH 0 1 0\n"
	s, err := chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{MaxAtoms: 2})
	if err == nil || s != nil {
		t.Fatal("expected MaxAtoms error")
	}
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Limit != 2 || le.Count != 3 {
		t.Fatalf("expected MaxAtoms limit 2 count 3, got %T %v", err, err)
	}

	_, err = chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{MaxBytes: 12})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("expected MaxBytes LimitError, got %v", err)
	}

	longLine := "# hf/sto-3g\n\nt\n\n0 1\nC " + strings.Repeat("1", (1<<20)+8) + " 0 0\n"
	_, err = chem.ParseGJF(context.Background(), strings.NewReader(longLine), chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected ParseError for >1 MiB line, got %v", err)
	}

	if _, err := chem.ParseGJF(context.Background(), strings.NewReader(in), chem.Limits{MaxAtoms: -1}); err == nil {
		t.Fatal("expected error for negative MaxAtoms")
	}
	var nilCtx context.Context
	if _, err := chem.ParseGJF(nilCtx, strings.NewReader(in), chem.Limits{}); err == nil {
		t.Fatal("expected error for nil context")
	}
	if _, err := chem.ParseGJF(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("expected error for nil reader")
	}

	sentinel := errors.New("gjf disk failure")
	_, err = chem.ParseGJF(context.Background(), &qmFailingReader{err: sentinel}, chem.Limits{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected underlying reader error, got %v", err)
	}
}

type qmFailingReader struct {
	err error
}

func (r *qmFailingReader) Read(p []byte) (int, error) {
	return 0, r.err
}

type qmCancelContext struct {
	context.Context
	cancelAfter int
	calls       int
}

func (c *qmCancelContext) Err() error {
	c.calls++
	if c.calls >= c.cancelAfter {
		return context.Canceled
	}
	return nil
}

func (c *qmCancelContext) Done() <-chan struct{} {
	return c.Context.Done()
}

func TestParseGJFContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s, err := chem.ParseGJF(ctx, strings.NewReader("# hf/sto-3g\n\nt\n\n0 1\nC 0 0 0\n"), chem.Limits{})
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Fatalf("expected context.Canceled and nil structure, got %v %v", s, err)
	}

	var b strings.Builder
	b.WriteString("# hf/sto-3g\n\nt\n\n0 1\n")
	for i := 0; i < 100; i++ {
		b.WriteString("C 0 0 0\n")
	}
	cc := &qmCancelContext{Context: context.Background(), cancelAfter: 40}
	s, err = chem.ParseGJF(cc, strings.NewReader(b.String()), chem.Limits{})
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Fatalf("expected mid-parse context.Canceled, got s=%v err=%v", s, err)
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("cancellation must not wrap io.EOF")
	}
}

func FuzzParseGJF(f *testing.F) {
	for _, s := range []string{
		"# hf/6-31g(d)\n\nwater\n\n0 1\nO 0 0 0\nH 0.7 0.5 0\nH -0.7 0.5 0\n\n",
		"#p units=bohr\n\nt\n\n-1 2\nX 0 0 0\nBq 1.0 2.0 3.0\n",
		"%chk=x.chk\n# hf\n\nt\n\n0 1\nC 0 0 0\n",
		"# z-matrix hf\n\nt\n\n0 1\nO 1 1.0\n",
		"# hf\n\nt\n\n0 1\nC 0 0 0\nTV\n",
		"@inc.gjf\n",
		"", "\r\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000}
		s, err := chem.ParseGJF(context.Background(), strings.NewReader(input), lim)
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure returned with error")
			}
			return
		}
		if len(s.Atoms) == 0 || len(s.Atoms) > 2000 || s.Cell != nil || len(s.Bonds) != 0 {
			t.Fatalf("unexpected structure shape: atoms=%d cell=%v bonds=%d", len(s.Atoms), s.Cell, len(s.Bonds))
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatalf("non-sequential identity at %d", i)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite position in GJF result")
				}
			}
		}
	})
}
