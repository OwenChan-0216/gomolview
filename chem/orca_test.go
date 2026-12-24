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

func TestParseORCAInlineXYZBasic(t *testing.T) {
	t.Parallel()
	in := "! B3LYP def2-SVP\n%pal nprocs 2 end\n# comment line\n* xyz -1 2\nC 0 0 0 # carbon\n\nH 0.0 0.0 1.09\n8 1.2 -0.4 0.5\n*\n%basis\nG 1 1.0\nend\n"
	s, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseORCA failed: %v", err)
	}
	if len(s.Atoms) != 3 || s.Cell != nil || len(s.Bonds) != 0 {
		t.Fatalf("unexpected structure: %+v", s)
	}
	if s.Atoms[0].Element != chem.ElementC || s.Atoms[0].Label != "C" || s.Atoms[0].Position != (chem.Vec3{}) {
		t.Fatalf("atom 0 unexpected: %+v", s.Atoms[0])
	}
	if s.Atoms[2].Element != chem.ElementO || s.Atoms[2].Label != "8" || s.Atoms[2].Position != (chem.Vec3{1.2, -0.4, 0.5}) {
		t.Fatalf("atom 2 unexpected: %+v", s.Atoms[2])
	}
	if s.Atoms[2].ID != 2 || s.Atoms[2].SourceSite != 2 || s.Atoms[2].HasFractional || s.Atoms[2].OccupancyKnown {
		t.Fatalf("atom 2 flags/identity unexpected: %+v", s.Atoms[2])
	}

	s2, err := chem.ParseORCA(context.Background(), strings.NewReader("*xyz 0 1\r\nN 0 0 0\r\n*\r\n"), chem.Limits{})
	if err != nil || len(s2.Atoms) != 1 || s2.Atoms[0].Element != chem.ElementN {
		t.Fatalf("attached *xyz with CRLF failed: s=%v err=%v", s2, err)
	}
}

func TestParseORCAUnits(t *testing.T) {
	t.Parallel()
	const bohr = 0.529177210903
	cases := []struct {
		name string
		in   string
		want float64
	}{
		{"default angstrom", "* xyz 0 1\nC 2 0 0\n*\n", 2},
		{"keyword Bohr", "! B3LYP Bohr\n* xyz 0 1\nC 2 0 0\n*\n", 2 * bohr},
		{"keyword Bohrs case insensitive", "! bohrs\n* xyz 0 1\nC 2 0 0\n*\n", 2 * bohr},
		{"keyword Units=Bohr", "! Units=Bohr\n* xyz 0 1\nC 2 0 0\n*\n", 2 * bohr},
		{"keyword override back to Angs", "! Bohr\n! Units=Angs\n* xyz 0 1\nC 2 0 0\n*\n", 2},
		{"coords Units Bohrs", "%coords\n Units Bohrs\n CTyp xyz\n Charge 0\n Mult 1\nend\n* xyz 0 1\nC 2 0 0\n*\n", 2 * bohr},
		{"coords Units=Bohr", "%coords\n Units=Bohr\nend\n* xyz 0 1\nC 2 0 0\n*\n", 2 * bohr},
		{"same unit after block allowed", "! Bohr\n* xyz 0 1\nC 2 0 0\n*\n! Bohrs\n", 2 * bohr},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := chem.ParseORCA(context.Background(), strings.NewReader(tc.in), chem.Limits{})
			if err != nil {
				t.Fatalf("ParseORCA failed: %v", err)
			}
			if math.Abs(s.Atoms[0].Position[0]-tc.want) > 1e-14 {
				t.Fatalf("x = %.16g, want %.16g", s.Atoms[0].Position[0], tc.want)
			}
		})
	}

	_, err := chem.ParseORCA(context.Background(), strings.NewReader("* xyz 0 1\nC 0 0 0\n*\n! Bohr\n"), chem.Limits{})
	if err == nil || !strings.Contains(err.Error(), "Units") {
		t.Fatalf("expected Units-after-coordinates error, got %v", err)
	}
}

func TestParseORCASpecialLabelsAndQPositions(t *testing.T) {
	t.Parallel()
	in := "! Bohr\n* xyz 0 1\n" +
		"H 0 0 0\n" +
		"DA 1 2 3\n" +
		"X 4 5 6\n" +
		"Xx 7 8 9\n" +
		"C: 1.5 2.5 3.5\n" +
		"8: 0 1 2\n" +
		"Q -0.25 3.5 -4.5 5.5\n*\n"
	s, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{})
	if err != nil {
		t.Fatalf("ParseORCA failed: %v", err)
	}
	if len(s.Atoms) != 7 {
		t.Fatalf("atom count = %d, want 7", len(s.Atoms))
	}
	const bohr = 0.529177210903
	if s.Atoms[0].Element != chem.ElementH {
		t.Fatalf("H element = %v", s.Atoms[0].Element)
	}
	for i := 1; i < len(s.Atoms); i++ {
		if s.Atoms[i].Element != chem.ElementUnknown {
			t.Fatalf("atom %d expected ElementUnknown, got %v", i, s.Atoms[i].Element)
		}
	}
	ghost := s.Atoms[4]
	if ghost.Label != "C:" || math.Abs(ghost.Position[0]-1.5*bohr) > 1e-14 {
		t.Fatalf("ghost label/position wrong: %+v", ghost)
	}
	q := s.Atoms[6]
	if q.Label != "Q" || math.Abs(q.Position[0]-3.5*bohr) > 1e-14 || math.Abs(q.Position[1]+4.5*bohr) > 1e-14 || math.Abs(q.Position[2]-5.5*bohr) > 1e-14 {
		t.Fatalf("Q point charge coordinates must come from fields 3-5: %+v", q)
	}

	_, err = chem.ParseORCA(context.Background(), strings.NewReader("* xyz 0 1\n  Q -0.25 1.0 2.0\n*\n"), chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) || pe.Line != 2 || pe.Column != 3 {
		t.Fatalf("Q field count error location wrong: %v", err)
	}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader("* xyz 0 1\nQ bad 1.0 2.0 3.0\n*\n"), chem.Limits{})
	if !errors.As(err, &pe) || pe.Column != 3 {
		t.Fatalf("Q charge column should point to field 2: %v", err)
	}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader("* xyz 0 1\nQ 0.5 1.0 2.0 NaN\n*\n"), chem.Limits{})
	if !errors.As(err, &pe) || pe.Column != 15 {
		t.Fatalf("Q z coordinate error should point to field 5 (col 15): %v", err)
	}
}

type orcaCloseCounter struct {
	closes int
	err    error
}

func (c *orcaCloseCounter) Close() error {
	c.closes++
	return c.err
}

type orcaReadCloser struct {
	io.Reader
	counter *orcaCloseCounter
}

func (r *orcaReadCloser) Close() error {
	return r.counter.Close()
}

func TestParseORCAXYZFileContract(t *testing.T) {
	t.Parallel()
	ext := "3\nexternal comment\nH 0 0 0\nC: 1 0 0\nQ -0.5 0 0 2\n"
	cc := &orcaCloseCounter{}
	gotName := ""
	resolver := func(name string) (io.Reader, io.Closer, error) {
		gotName = name
		return strings.NewReader(ext), cc, nil
	}
	in := "! Bohr\n* xyzfile 0 1 'controlled/path.xyz'\n"
	s, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{}, chem.ORCAOptions{ResolveXYZ: resolver})
	if err != nil {
		t.Fatalf("xyzfile parse failed: %v", err)
	}
	if gotName != "controlled/path.xyz" {
		t.Fatalf("resolver received name %q", gotName)
	}
	if cc.closes != 1 {
		t.Fatalf("closer called %d times, want exactly once", cc.closes)
	}
	if len(s.Atoms) != 3 || s.Atoms[1].Element != chem.ElementUnknown || s.Atoms[2].Position[0] != 0 || s.Atoms[2].Position[1] != 0 {
		t.Fatalf("unexpected external atoms: %+v", s.Atoms)
	}
	if math.Abs(s.Atoms[2].Position[2]-2*0.529177210903) > 1e-15 {
		t.Fatalf("external Q coordinate scaling wrong: %v", s.Atoms[2].Position)
	}

	// Nil closer falls back to closing a Closer reader once.
	rc := &orcaCloseCounter{}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader("* xyzfile 0 1 a.xyz\n"), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return &orcaReadCloser{Reader: strings.NewReader("1\nc\nHe 0 0 0\n"), counter: rc}, nil, nil
		},
	})
	if err != nil || rc.closes != 1 {
		t.Fatalf("fallback reader close failed: closes=%d err=%v", rc.closes, err)
	}

	// Inline xyz works with nil ResolveXYZ and does not require external setup.
	if _, err := chem.ParseORCA(context.Background(), strings.NewReader("* xyz 0 1\nHe 0 0 0\n*\n"), chem.Limits{}, chem.ORCAOptions{}); err != nil {
		t.Fatalf("inline xyz with zero options failed: %v", err)
	}
}

func TestParseORCAXYZFileErrorsAndCleanup(t *testing.T) {
	t.Parallel()
	header := "* xyzfile 0 1 sub/coords.xyz\n"

	// Nil resolver returns a located ParseError and no panic.
	s, err := chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{})
	var pe *chem.ParseError
	if err == nil || s != nil || !errors.As(err, &pe) || pe.Line != 1 || pe.Column != 15 || !strings.Contains(err.Error(), "ResolveXYZ") {
		t.Fatalf("nil ResolveXYZ error unexpected: s=%v pe=%+v err=%v", s, pe, err)
	}

	// External malformed row reports external line number, names file, and closes once.
	cc := &orcaCloseCounter{}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return strings.NewReader("2\ncomment\nBadLabel 0 0 0\nHe 0 0 1\n"), cc, nil
		},
	})
	pe = nil
	if !errors.As(err, &pe) || pe.Line != 3 || cc.closes != 1 || !strings.Contains(err.Error(), "sub/coords.xyz") {
		t.Fatalf("external ParseError contract failed: pe=%+v closes=%d err=%v", pe, cc.closes, err)
	}

	// External MaxAtoms checked from count header before reading atom rows.
	cc = &orcaCloseCounter{}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{MaxAtoms: 1}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return strings.NewReader("5\ncomment\n"), cc, nil
		},
	})
	var le *chem.LimitError
	if !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Count != 5 || cc.closes != 1 {
		t.Fatalf("external MaxAtoms failed: le=%v closes=%d err=%v", le, cc.closes, err)
	}

	// External MaxBytes propagates LimitError and closes once.
	cc = &orcaCloseCounter{}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{MaxBytes: 35}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return strings.NewReader("5\nc\nC 0 0 0\nC 1 1 1\nC 2 2 2\nC 3 3 3\nC 4 4 4\n"), cc, nil
		},
	})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" || cc.closes != 1 {
		t.Fatalf("external MaxBytes failed: le=%v closes=%d err=%v", le, cc.closes, err)
	}

	// Resolver error is wrapped with %w semantics and its closer still closed.
	resolveErr := errors.New("sandbox denied")
	cc = &orcaCloseCounter{}
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return nil, cc, resolveErr
		},
	})
	if !errors.Is(err, resolveErr) || cc.closes != 1 {
		t.Fatalf("resolver error wrap/close failed: closes=%d err=%v", cc.closes, err)
	}

	// Nil reader from resolver is an explicit error.
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return nil, nil, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "nil reader") {
		t.Fatalf("expected nil reader error, got %v", err)
	}

	// Close error on otherwise valid parse is surfaced and structure discarded.
	closeErr := errors.New("close failure")
	cc = &orcaCloseCounter{err: closeErr}
	s, err = chem.ParseORCA(context.Background(), strings.NewReader(header), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return strings.NewReader("1\nc\nNe 0 0 0\n"), cc, nil
		},
	})
	if s != nil || !errors.Is(err, closeErr) || cc.closes != 1 {
		t.Fatalf("close error handling failed: s=%v closes=%d err=%v", s, cc.closes, err)
	}

	// Cancellation during external parse still closes external closer once.
	extCancel := &qmCancelContext{Context: context.Background(), cancelAfter: 8}
	cc = &orcaCloseCounter{}
	s, err = chem.ParseORCA(extCancel, strings.NewReader(header), chem.Limits{}, chem.ORCAOptions{
		ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
			return strings.NewReader("50\nc\n" + strings.Repeat("C 0 0 0\n", 50)), cc, nil
		},
	})
	if s != nil || !errors.Is(err, context.Canceled) || cc.closes != 1 {
		t.Fatalf("external cancellation cleanup failed: closes=%d err=%v", cc.closes, err)
	}
}

func TestParseORCARejections(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		in      string
		line    int
		wantMsg string
	}{
		{"int block", "* int 0 1\nC 0 0 0 0.0 0.0 0.0\n*\n", 1, "unsupported coordinate type"},
		{"internal block", "* INTERNAL 0 1\nC 0 0 0\n*\n", 1, "unsupported coordinate type"},
		{"gzmt block", "* gzmt 0 1\nC\nO 1 1.4\n*\n", 1, "gzmt"},
		{"gzmtfile block", "* gzmtfile 0 1 x.gzmt\n", 1, "unsupported coordinate type"},
		{"mixed internal row", "* xyz 0 1\nC 1 2 3 1.0 90.0 0.0\n*\n", 2, "4 fields"},
		{"parameter line after blank", "* xyz 0 1\nC 0 0 0\n\nR1 = 1.4\n*\n", 4, "4 fields"},
		{"extra header args", "* xyz 0 1 param\nC 0 0 0\n*\n", 1, "without extra or parameterized"},
		{"unterminated block", "* xyz 0 1\nC 0 0 0\n", 3, "unterminated"},
		{"tokens after closing star", "* xyz 0 1\nC 0 0 0\n* extra\n", 3, "closing '*'"},
		{"second xyz block", "* xyz 0 1\nC 0 0 0\n*\n* xyz 0 1\nH 0 0 0\n*\n", 4, "multiple or mixed"},
		{"xyz then xyzfile", "* xyz 0 1\nC 0 0 0\n*\n* xyzfile 0 1 a.xyz\n", 4, "multiple or mixed"},
		{"new job", "* xyz 0 1\nC 0 0 0\n*\n$new_job\n* xyz 0 1\nH 0 0 0\n*\n", 4, "$new_job"},
		{"coords inline subblock", "%coords\n CTyp xyz\n coords\n C 0 0 0\n end\nend\n", 3, "%%coords coordinate data"},
		{"coords CTyp int", "%coords\n CTyp int\n Units Bohr\nend\n", 2, "CTyp"},
		{"coords bad units", "%coords\n Units nm\nend\n", 2, "Units"},
		{"unterminated coords", "%coords\n Units Bohr\n", 3, "unterminated"},
		{"no coordinate block", "! B3LYP def2-SVP\n", 1, "no * xyz or * xyzfile"},
		{"empty xyz block", "* xyz 0 1\n\n*\n", 3, "no atoms"},
		{"xyzfile missing filename", "* xyzfile 0 1\n", 1, "explicit single-token filename"},
		{"xyzfile empty quoted name", "* xyzfile 0 1 ''\n", 1, "must not be empty"},
		{"charge noninteger", "* xyz 0.5 1\nC 0 0 0\n*\n", 1, "invalid charge"},
		{"mult zero", "* xyz 0 0\nC 0 0 0\n*\n", 1, "multiplicity"},
		{"embedding label", "* xyz 0 1\nC> 0 0 0\n*\n", 2, "embedding-potential"},
		{"frozen coordinate dollar", "* xyz 0 1\nC 0 0$ 0\n*\n", 2, "invalid Cartesian coordinate"},
		{"unknown label", "* xyz 0 1\nQq 0 0 0 1\n*\n", 2, "4 fields"},
		{"nan coordinate", "* xyz 0 1\nC NaN 0 0\n*\n", 2, "invalid Cartesian coordinate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Fix expected line for EOF-unterminated cases below explicitly.
			s, err := chem.ParseORCA(context.Background(), strings.NewReader(tc.in), chem.Limits{}, chem.ORCAOptions{
				ResolveXYZ: func(string) (io.Reader, io.Closer, error) {
					return strings.NewReader("1\nc\nC 0 0 0\n"), nil, nil
				},
			})
			if err == nil || s != nil {
				t.Fatalf("expected error, got s=%v err=%v", s, err)
			}
			var pe *chem.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("expected *ParseError, got %T: %v", err, err)
			}
			if pe.Format != "ORCA" || pe.Line != tc.line || pe.Column <= 0 {
				t.Fatalf("position = %s line %d col %d, want ORCA line %d (msg %v)", pe.Format, pe.Line, pe.Column, tc.line, pe)
			}
			wantMsg := tc.wantMsg
			if wantMsg == "%%coords coordinate data" {
				wantMsg = "%coords coordinate data"
			}
			if !strings.Contains(err.Error(), wantMsg) {
				t.Fatalf("error %q does not contain %q", err.Error(), wantMsg)
			}
		})
	}
}

func TestParseORCALimitsAndContext(t *testing.T) {
	t.Parallel()
	in := "* xyz 0 1\nC 0 0 0\nH 0 0 1\nH 0 1 0\n*\n"
	s, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{MaxAtoms: 2})
	var le *chem.LimitError
	if s != nil || !errors.As(err, &le) || le.Resource != "MaxAtoms" || le.Count != 3 {
		t.Fatalf("inline MaxAtoms failed: s=%v le=%v err=%v", s, le, err)
	}

	_, err = chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{MaxBytes: 14})
	if !errors.As(err, &le) || le.Resource != "MaxBytes" {
		t.Fatalf("main MaxBytes failed: %v", err)
	}

	longLine := "* xyz 0 1\nC " + strings.Repeat("1", (1<<20)+4) + " 0 0\n*\n"
	_, err = chem.ParseORCA(context.Background(), strings.NewReader(longLine), chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) || pe.Line != 2 {
		t.Fatalf("long line ParseError expected, got %v", err)
	}

	if _, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{MaxBytes: -1}); err == nil {
		t.Fatal("negative MaxBytes must fail")
	}
	var nilCtx context.Context
	if _, err := chem.ParseORCA(nilCtx, strings.NewReader(in), chem.Limits{}); err == nil {
		t.Fatal("nil context must fail")
	}
	if _, err := chem.ParseORCA(context.Background(), nil, chem.Limits{}); err == nil {
		t.Fatal("nil reader must fail")
	}
	if _, err := chem.ParseORCA(context.Background(), strings.NewReader(in), chem.Limits{}, chem.ORCAOptions{}, chem.ORCAOptions{}); err == nil {
		t.Fatal("more than one ORCAOptions value must fail")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s, err = chem.ParseORCA(ctx, strings.NewReader(in), chem.Limits{})
	if s != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled context: s=%v err=%v", s, err)
	}

	cc := &qmCancelContext{Context: context.Background(), cancelAfter: 25}
	s, err = chem.ParseORCA(cc, strings.NewReader("* xyz 0 1\n"+strings.Repeat("C 0 0 0\n", 100)+"*\n"), chem.Limits{})
	if s != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-parse cancellation: s=%v err=%v", s, err)
	}
}

func FuzzParseORCA(f *testing.F) {
	const goodExt = "2\nexternal\nH 0 0 0\nQ -0.5 0 0 1\n"
	for _, tc := range [][2]string{
		{"* xyz 0 1\nO 0 0 0\nH 0.7 0.5 0\nH -0.7 0.5 0\n*\n", goodExt},
		{"! Bohr\n* xyz -1 2\nC: 0 0 0\nDA 1 2 3\nQ -0.3 1.0 2.0 3.0\n*\n", goodExt},
		{"* int 0 1\nC 0 0 0\n*\n", goodExt},
		{"* gzmt 0 1\nC\n*\n", goodExt},
		{"* xyzfile 0 1 coords.xyz\n", goodExt},
		{"* xyzfile 0 1 coords.xyz\n", "3\nc\nC: 0 0 0\nX 1 2 3\nQ 0.2 4 5 6\n"},
		{"* xyzfile 0 1 coords.xyz\n", "bad\n"},
		{"%coords\n Units Bohrs\nend\n* xyz 0 1\nC 1 2 3\n*\n", ""},
		{"", ""},
	} {
		f.Add(tc[0], tc[1])
	}
	f.Fuzz(func(t *testing.T, input, external string) {
		lim := chem.Limits{MaxBytes: 1 << 20, MaxAtoms: 2000}
		calls := 0
		closed := 0
		resolver := func(name string) (io.Reader, io.Closer, error) {
			calls++
			if name == "" {
				return nil, nil, errors.New("empty name passed to resolver")
			}
			return strings.NewReader(external), closeFunc(func() error {
				closed++
				return nil
			}), nil
		}
		s, err := chem.ParseORCA(context.Background(), strings.NewReader(input), lim, chem.ORCAOptions{ResolveXYZ: resolver})
		if closed != calls {
			t.Fatalf("closer imbalance: calls=%d closes=%d", calls, closed)
		}
		if err != nil {
			if s != nil {
				t.Fatal("non-nil structure with error")
			}
			return
		}
		if len(s.Atoms) == 0 || len(s.Atoms) > 2000 || s.Cell != nil || len(s.Bonds) != 0 {
			t.Fatalf("unexpected structure shape: %+v", s)
		}
		for i, a := range s.Atoms {
			if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
				t.Fatalf("bad identity at %d", i)
			}
			for _, v := range a.Position {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatal("non-finite coordinate")
				}
			}
		}
	})
}

type closeFunc func() error

func (f closeFunc) Close() error { return f() }
