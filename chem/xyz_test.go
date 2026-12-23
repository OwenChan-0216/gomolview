package chem_test

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestParseXYZWaterCorpus(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../testdata/corpus/water.xyz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	s, err := chem.ParseXYZ(context.Background(), f, chem.Limits{})
	if err != nil {
		t.Fatalf("ParseXYZ: %v", err)
	}
	if len(s.Atoms) != 3 || s.Cell != nil || len(s.Bonds) != 0 {
		t.Fatalf("unexpected water structure: %+v", s)
	}
	wantElem := []chem.Element{chem.ElementO, chem.ElementH, chem.ElementH}
	for i, a := range s.Atoms {
		if a.Element != wantElem[i] || a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) {
			t.Fatalf("atom %d = %+v", i, a)
		}
		if a.HasFractional || a.OccupancyKnown || a.SymmetryOperation != 0 {
			t.Fatalf("unexpected flags on atom %d: %+v", i, a)
		}
	}
	wantPos := []chem.Vec3{{0, 0, 0}, {0.757, 0.586, 0}, {-0.757, 0.586, 0}}
	for i, p := range wantPos {
		if dist(s.Atoms[i].Position, p) > 1e-12 {
			t.Errorf("atom %d pos %v != %v", i, s.Atoms[i].Position, p)
		}
	}

	bonds, err := chem.InferBonds(context.Background(), s, chem.Limits{}, chem.BondInferenceOptions{})
	if err != nil {
		t.Fatalf("InferBonds: %v", err)
	}
	if len(bonds) != 2 || len(s.Bonds) != 0 {
		t.Fatalf("expected 2 inferred bonds and unchanged input, got %d bonds (input %d)", len(bonds), len(s.Bonds))
	}
	for _, b := range bonds {
		if b.Source != chem.BondSourceInferred || b.OrderKnown || b.Order != 0 || b.Shift != (chem.CellOffset{}) {
			t.Errorf("inferred bond metadata wrong: %+v", b)
		}
	}
}

func TestParseXYZTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		limits    chem.Limits
		wantAtoms int
		wantErr   bool
		wantLine  int
		wantLimit bool
	}{
		{"single atom no trailing newline", "1\ncomment\nHe 1 2 3", chem.Limits{}, 1, false, 0, false},
		{"CRLF", "2\r\nc\r\nC 0 0 0\r\nO 1 2 3\r\n", chem.Limits{}, 2, false, 0, false},
		{"blank lines skipped and extra fields ignored", "1\n\n\nC 0 0 0 0.5 extra\n\n", chem.Limits{}, 1, false, 0, false},
		{"zero atoms", "0\nempty\n\n", chem.Limits{}, 0, false, 0, false},
		{"lowercase and number and D element", "3\nc\nsi 0 0 0\n6 1 1 1\nD 2 2 2\n", chem.Limits{}, 3, false, 0, false},
		{"non-integer count", "1.5\nc\n", chem.Limits{}, 0, true, 1, false},
		{"negative count", "-2\nc\n", chem.Limits{}, 0, true, 1, false},
		{"garbage count", "three\nc\n", chem.Limits{}, 0, true, 1, false},
		{"two count fields", "1 2\nc\nC 0 0 0\n", chem.Limits{}, 0, true, 1, false},
		{"missing comment line", "1\n", chem.Limits{}, 0, true, 2, false},
		{"too few atoms", "2\nc\nC 0 0 0\n", chem.Limits{}, 0, true, 4, false},
		{"extra atom rejected", "1\nc\nC 0 0 0\nH 1 1 1\n", chem.Limits{}, 0, true, 4, false},
		{"unknown element", "1\nc\nXx 0 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"missing coordinate", "1\nc\nC 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"NaN coordinate", "1\nc\nC NaN 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"positive Inf coordinate", "1\nc\nC +Inf 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"negative Inf coordinate", "1\nc\nC -Inf 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"hex float rejected", "1\nc\nC 0x1p0 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"underscore float rejected", "1\nc\nC 1_0 0 0\n", chem.Limits{}, 0, true, 3, false},
		{"negative MaxAtoms", "0\nc\n", chem.Limits{MaxAtoms: -1}, 0, true, 0, false},
		{"MaxAtoms checked before body", "50\nc\n", chem.Limits{MaxAtoms: 10}, 0, true, 0, true},
		{"MaxBytes exceeded", "1\nc\nC 0 0 0\n", chem.Limits{MaxBytes: 10}, 0, true, 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := chem.ParseXYZ(context.Background(), strings.NewReader(tc.in), tc.limits)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got structure %+v", s)
				}
				if s != nil {
					t.Fatal("expected nil structure on error")
				}
				if tc.wantLimit {
					var le *chem.LimitError
					if !errors.As(err, &le) {
						t.Fatalf("expected LimitError, got %T %v", err, err)
					}
				} else if tc.wantLine > 0 {
					var pe *chem.ParseError
					if !errors.As(err, &pe) {
						t.Fatalf("expected ParseError, got %T %v", err, err)
					}
					if pe.Line != tc.wantLine || pe.Column <= 0 {
						t.Fatalf("position = line %d col %d, want line %d", pe.Line, pe.Column, tc.wantLine)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(s.Atoms) != tc.wantAtoms {
				t.Fatalf("got %d atoms, want %d", len(s.Atoms), tc.wantAtoms)
			}
		})
	}
}

func TestParseXYZLongLineAndReaderError(t *testing.T) {
	t.Parallel()
	longLine := "1\nc\nC " + strings.Repeat("1", (1<<20)+16) + " 0 0\n"
	_, err := chem.ParseXYZ(context.Background(), strings.NewReader(longLine), chem.Limits{})
	var pe *chem.ParseError
	if !errors.As(err, &pe) {
		t.Fatalf("expected ParseError for long line, got %v", err)
	}

	wantErr := errors.New("disk read failure")
	_, err = chem.ParseXYZ(context.Background(), &failingReader{err: wantErr}, chem.Limits{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped/propagated reader error, got %v", err)
	}

	// Atoms numbered atomically preserve 2D positions and finiteness.
	s, err := chem.ParseXYZ(context.Background(), strings.NewReader("2\nc\nC 1e-300 -1e300 0\nH -1e300 1e-300 0\n"), chem.Limits{})
	if err != nil || len(s.Atoms) != 2 {
		t.Fatalf("finite extreme coordinates should parse: %v", err)
	}
	for _, a := range s.Atoms {
		for _, v := range a.Position {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatal("non-finite position in output")
			}
		}
	}
}

type failingReader struct {
	err error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	copy(p, "1\n")
	return 2, f.err
}

type cancelOnReadContext struct {
	context.Context
	cancelAfter int
	calls       int
}

func (c *cancelOnReadContext) Err() error {
	c.calls++
	if c.calls >= c.cancelAfter {
		return context.Canceled
	}
	return nil
}

func (c *cancelOnReadContext) Done() <-chan struct{} {
	if c.calls >= c.cancelAfter {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return c.Context.Done()
}

func TestParseXYZContextCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := chem.ParseXYZ(ctx, strings.NewReader("1\nc\nC 0 0 0\n"), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// Cancel deterministically after initial setup checks while parsing a multi-atom file.
	var b strings.Builder
	b.WriteString("200\ncomment\n")
	for i := 0; i < 200; i++ {
		b.WriteString("C 0 0 0\n")
	}
	cc := &cancelOnReadContext{Context: context.Background(), cancelAfter: 25}
	_, err = chem.ParseXYZ(cc, strings.NewReader(b.String()), chem.Limits{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected mid-parse context.Canceled, got %v", err)
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("should not be EOF")
	}
}

func dist(a, b chem.Vec3) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
