package trajectory_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/trajectory"
)

func TestParseLimitsAndLongLines(t *testing.T) {
	lines := linesOf(shortExample)

	// A single record line over 100 KiB (well beyond bufio.Scanner's default 64 KiB)
	// parses successfully under default options.
	endOne := strings.Replace(lines[4], `"frameCount":2`, `"frameCount":1`, 1)
	padded := strings.Repeat(" ", 100_000) + lines[0] + "\n" + lines[1] + "\n" + endOne
	doc, err := parseString(t, padded, trajectory.ParseOptions{})
	if err != nil || len(doc.Frames) != 1 || !doc.Complete {
		t.Fatalf("long (>100 KiB) header line failed: err=%v", err)
	}

	if _, err := parseString(t, shortExample, trajectory.ParseOptions{MaxLineBytes: -1}); !errors.Is(err, trajectory.ErrInvalidOptions) {
		t.Fatalf("negative MaxLineBytes err = %v", err)
	}
	if _, err := parseString(t, shortExample, trajectory.ParseOptions{MaxBytes: -1}); !errors.Is(err, trajectory.ErrInvalidOptions) {
		t.Fatalf("negative MaxBytes err = %v", err)
	}
	if _, err := parseString(t, shortExample, trajectory.ParseOptions{MaxAtoms: -1}); !errors.Is(err, trajectory.ErrInvalidOptions) {
		t.Fatalf("negative MaxAtoms err = %v", err)
	}

	cases := []struct {
		name string
		in   string
		opts trajectory.ParseOptions
	}{
		{"MaxLineBytes", shortExample, trajectory.ParseOptions{MaxLineBytes: 120}},
		{"MaxBytes", shortExample, trajectory.ParseOptions{MaxBytes: 500}},
		{"MaxFrames", shortExample, trajectory.ParseOptions{MaxFrames: 1}},
		{
			"MaxModes",
			lines[0] + "\n" + lines[1] + "\n" + `{"type":"vibrations","frameIndex":0,"modes":[{"index":1,"frequency":10,"displacement":[[1,0,0],[0,1,0]]},{"index":2,"frequency":20,"displacement":[[1,0,0],[0,1,0]]}]}` + "\n" + `{"type":"end","frameCount":1,"complete":true}`,
			trajectory.ParseOptions{MaxModes: 1},
		},
		{
			"MaxAtoms before atoms payload decode",
			`{"type":"header","schema":"gomolview.trajectory/v1","docId":"x","source":{"program":"xtb","version":"1"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":5,"atoms":123}` + "\n",
			trajectory.ParseOptions{MaxAtoms: 3},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := parseString(t, tc.in, tc.opts)
			if !errors.Is(err, trajectory.ErrLimitExceeded) {
				t.Fatalf("err = %v, want ErrLimitExceeded", err)
			}
			if doc != nil && doc.Complete {
				t.Fatal("limit error returned Complete=true")
			}
		})
	}
}

type cancelOnFirstRead struct {
	r      strings.Reader
	cancel context.CancelFunc
}

func (c *cancelOnFirstRead) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.cancel()
	return n, err
}

func TestParseContextCancellationAndNilInputs(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := trajectory.Parse(ctx, strings.NewReader(shortExample), trajectory.ParseOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled ctx err = %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	r := &cancelOnFirstRead{r: *strings.NewReader(shortExample), cancel: cancel2}
	doc, err := trajectory.Parse(ctx2, r, trajectory.ParseOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream cancellation err = %v, want context.Canceled", err)
	}
	if doc != nil && doc.Complete {
		t.Fatal("cancelled parse reported Complete=true")
	}

	var nilCtx context.Context
	if _, err := trajectory.Parse(nilCtx, strings.NewReader(shortExample), trajectory.ParseOptions{}); err == nil {
		t.Fatal("nil context must fail")
	}
	if _, err := trajectory.Parse(context.Background(), nil, trajectory.ParseOptions{}); err == nil {
		t.Fatal("nil reader must fail")
	}
}
