package trajectory_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/trajectory"
)

func ramanStream(modeJSON, unitsExtra string) string {
	lines := linesOf(shortExample)
	header := strings.Replace(lines[0], `"frequency":"cm^-1"`, `"frequency":"cm^-1"`+unitsExtra, 1)
	vib := `{"type":"vibrations","frameIndex":1,"modes":[` + modeJSON + `]}`
	return joinLines([]string{header, lines[1], lines[2], vib, lines[4]})
}

const ramanBaseMode = `{"index":1,"frequency":2185.3,"kind":"vibration","displacement":[[0.0,0.0,0.0],[-1.0,0.0,0.0]]`

func TestParseRamanActivityAndUnits(t *testing.T) {
	t.Run("defaults when omitted", func(t *testing.T) {
		doc, err := parseString(t, ramanStream(ramanBaseMode+`}`, ``), trajectory.ParseOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if doc.Header.Units.RamanActivity != trajectory.RamanActivityUnit || trajectory.RamanActivityUnit != "angstrom^4/amu" {
			t.Fatalf("default RamanActivity unit = %q", doc.Header.Units.RamanActivity)
		}
		m := doc.Vibrations.Modes[0]
		if m.HasRamanActivity || m.RamanActivity != 0 {
			t.Fatalf("omitted ramanActivity = %+v", m)
		}
	})

	t.Run("explicit unit and values including zero", func(t *testing.T) {
		for _, val := range []string{"12.75", "0"} {
			doc, err := parseString(t, ramanStream(ramanBaseMode+`,"ramanActivity":`+val+`}`,
				`,"ramanActivity":"angstrom^4/amu"`), trajectory.ParseOptions{})
			if err != nil {
				t.Fatal(err)
			}
			m := doc.Vibrations.Modes[0]
			want := 0.0
			if val != "0" {
				want = 12.75
			}
			if !m.HasRamanActivity || m.RamanActivity != want {
				t.Fatalf("ramanActivity %s parsed as %+v, want %v", val, m, want)
			}
		}
	})

	t.Run("invalid values units and duplicates", func(t *testing.T) {
		cases := []struct {
			name string
			in   string
			opts trajectory.ParseOptions
			want error
		}{
			{"negative", ramanStream(ramanBaseMode+`,"ramanActivity":-0.5}`, ``), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
			{"negative inf literal overflow", ramanStream(ramanBaseMode+`,"ramanActivity":-1e999}`, ``), trajectory.ParseOptions{}, trajectory.ErrNonFiniteNumber},
			{"overflow", ramanStream(ramanBaseMode+`,"ramanActivity":1e999}`, ``), trajectory.ParseOptions{}, trajectory.ErrNonFiniteNumber},
			{"string NaN", ramanStream(ramanBaseMode+`,"ramanActivity":"NaN"}`, ``), trajectory.ParseOptions{}, trajectory.ErrProtocol},
			{"float string", ramanStream(ramanBaseMode+`,"ramanActivity":"1.5"}`, ``), trajectory.ParseOptions{}, trajectory.ErrProtocol},
			{"bool", ramanStream(ramanBaseMode+`,"ramanActivity":true}`, ``), trajectory.ParseOptions{}, trajectory.ErrProtocol},
			{"wrong unit", ramanStream(ramanBaseMode+`,"ramanActivity":1}`, `,"ramanActivity":"A^4/amu"`), trajectory.ParseOptions{}, trajectory.ErrInvalidUnit},
			{"km/mol unit", ramanStream(ramanBaseMode+`}`, `,"ramanActivity":"km/mol"`), trajectory.ParseOptions{}, trajectory.ErrInvalidUnit},
			{"duplicate mode key", ramanStream(ramanBaseMode+`,"ramanActivity":1,"ramanActivity":2}`, ``), trajectory.ParseOptions{}, trajectory.ErrDuplicateKey},
			{"duplicate mode key escaped lax", ramanStream(ramanBaseMode+`,"ramanActivity":1,"raman\u0041ctivity":2}`, ``), trajectory.ParseOptions{AllowUnknownFields: true}, trajectory.ErrDuplicateKey},
			{"duplicate unit key", ramanStream(ramanBaseMode+`}`, `,"ramanActivity":"angstrom^4/amu","ramanActivity":"angstrom^4/amu"`), trajectory.ParseOptions{}, trajectory.ErrDuplicateKey},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				doc, err := parseString(t, tc.in, tc.opts)
				if !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want errors.Is %v (doc=%v)", err, tc.want, doc != nil)
				}
			})
		}
	})
}

func TestWaterSampleRamanAndExtXYZLossy(t *testing.T) {
	data, err := os.ReadFile("../testdata/trajectory/water_optimization.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := trajectory.Parse(context.Background(), bytes.NewReader(data), trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if doc.Header.Units.RamanActivity != "angstrom^4/amu" {
		t.Fatalf("water RamanActivity unit = %q", doc.Header.Units.RamanActivity)
	}
	wantRaman := []float64{0, 0, 0, 0, 0, 0, 3.16224008, 36.68887077, 13.96112734}
	for i, m := range doc.Vibrations.Modes {
		if !m.HasRamanActivity || m.RamanActivity < 0 {
			t.Fatalf("water mode %d raman = %+v (has=%v)", m.Index, m.RamanActivity, m.HasRamanActivity)
		}
		if m.RamanActivity != wantRaman[i] {
			t.Errorf("water mode %d raman = %v, want %v", m.Index, m.RamanActivity, wantRaman[i])
		}
		if m.Kind == trajectory.KindRigid && m.RamanActivity != 0 {
			t.Errorf("rigid mode %d raman = %v, want 0", m.Index, m.RamanActivity)
		}
	}
	var out bytes.Buffer
	rep, err := trajectory.WriteExtXYZ(context.Background(), &out, doc)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.DroppedVibrations || rep.FramesWritten != 6 {
		t.Fatalf("export report = %+v", rep)
	}
	if strings.Count(out.String(), "has_vibrations=T") != 1 || !strings.HasPrefix(out.String(), "3\n") || strings.Count(out.String(), "\n3\n") != 5 {
		t.Fatalf("ExtXYZ frames or vibration markers wrong")
	}
}
