package trajectory_test

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
)

func TestMaxGradientParseZeroOmissionAndExtXYZ(t *testing.T) {
	const stream = `{"type":"header","schema":"gomolview.trajectory/v1","docId":"gmax-test","source":{"program":"oxtb","version":"0.6.0"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":1,"atoms":[{"id":0,"element":"He"}]}
{"type":"frame","index":0,"positions":[[0,0,0]],"energy":-2.9,"gradientNorm":0.01}
{"type":"frame","index":1,"positions":[[0,0,0]],"maxGradient":0}
{"type":"frame","index":2,"positions":[[0,0,0]],"gradientNorm":0.00766,"maxGradient":0.004394769}
{"type":"end","frameCount":3,"complete":true}
`
	doc, err := parseString(t, stream, trajectory.ParseOptions{})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.Frames[0].HasMaxGradient || doc.Frames[0].MaxGradient != 0 {
		t.Fatalf("frame 0 maxGradient = (%v, %v), want omitted", doc.Frames[0].MaxGradient, doc.Frames[0].HasMaxGradient)
	}
	if !doc.Frames[1].HasMaxGradient || doc.Frames[1].MaxGradient != 0 {
		t.Fatalf("explicit maxGradient=0 lost flag: %+v", doc.Frames[1])
	}
	f2 := doc.Frames[2]
	if !f2.HasMaxGradient || f2.MaxGradient != 0.004394769 || !f2.HasGradientNorm || f2.GradientNorm != 0.00766 {
		t.Fatalf("frame 2 gradient fields conflated: %+v", f2)
	}

	var out bytes.Buffer
	if _, err := trajectory.WriteExtXYZ(context.Background(), &out, doc); err != nil {
		t.Fatalf("WriteExtXYZ: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3*3 {
		t.Fatalf("exported line count = %d, want 9:\n%s", len(lines), out.String())
	}
	comments := []string{lines[1], lines[4], lines[7]}
	if strings.Contains(comments[0], "max_gradient") {
		t.Fatalf("frame 0 exported omitted max_gradient: %s", comments[0])
	}
	if !strings.Contains(comments[1], " max_gradient=0") {
		t.Fatalf("explicit zero maxGradient not exported: %s", comments[1])
	}
	if !strings.Contains(comments[2], " max_gradient=0.004394769") || !strings.Contains(comments[2], " gradient_norm=0.00766") {
		t.Fatalf("frame 2 export wrong: %s", comments[2])
	}
	_ = parseAllExtXYZ(t, out.String())
}

func TestMaxGradientRejectsInvalidValuesStrictly(t *testing.T) {
	const header = `{"type":"header","schema":"gomolview.trajectory/v1","docId":"gmax-bad","source":{"program":"oxtb","version":"0.6.0"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":1,"atoms":[{"id":0,"element":"He"}]}`
	cases := []struct {
		name  string
		field string
		want  error
	}{
		{"negative", `"maxGradient":-0.0001`, trajectory.ErrNonFiniteNumber},
		{"overflow", `"maxGradient":1e999`, trajectory.ErrNonFiniteNumber},
		{"string", `"maxGradient":"0.01"`, nil},
		{"bool", `"maxGradient":true`, nil},
		{"array", `"maxGradient":[0.01]`, nil},
		{"duplicate", `"maxGradient":0.01,"maxGradient":0.02`, trajectory.ErrDuplicateKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stream := header + "\n" + `{"type":"frame","index":0,` + tc.field + `,"positions":[[0,0,0]]}` + "\n" +
				`{"type":"end","frameCount":1,"complete":true}` + "\n"
			for _, allowUnknown := range []bool{false, true} {
				_, err := trajectory.Parse(context.Background(), strings.NewReader(stream), trajectory.ParseOptions{AllowUnknownFields: allowUnknown})
				if err == nil {
					t.Fatalf("maxGradient %s accepted (allowUnknown=%v)", tc.field, allowUnknown)
				}
				if tc.want != nil && !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want errors.Is %v", err, tc.want)
				}
			}
		})
	}
}

func TestWriteExtXYZRejectsInvalidMaxGradient(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    trajectory.Frame
	}{
		{"negative flag", trajectory.Frame{HasMaxGradient: true, MaxGradient: -1}},
		{"negative unflagged", trajectory.Frame{MaxGradient: -2}},
		{"nan flag", trajectory.Frame{HasMaxGradient: true, MaxGradient: math.NaN()}},
		{"inf flag", trajectory.Frame{HasMaxGradient: true, MaxGradient: math.Inf(1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := &trajectory.Document{
				Header: trajectory.Header{
					DocID: "bad-export",
					Atoms: []trajectory.AtomSpec{{ID: 0, Element: "He"}},
				},
				Frames: []trajectory.Frame{tc.f},
			}
			doc.Frames[0].Positions = []chem.Vec3{{0, 0, 0}}
			var out bytes.Buffer
			_, err := trajectory.WriteExtXYZ(context.Background(), &out, doc)
			if !errors.Is(err, trajectory.ErrNonFiniteNumber) {
				t.Fatalf("WriteExtXYZ err = %v, want ErrNonFiniteNumber", err)
			}
		})
	}
}

func TestWaterFixtureMaxGradientMatchesGmaxColumn(t *testing.T) {
	f, err := os.Open("../testdata/trajectory/water_optimization.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := trajectory.Parse(context.Background(), f, trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0, 4.394769e-03, 3.171913e-03, 2.421719e-03, 1.335327e-04, 6.382351e-05}
	for i, fr := range doc.Frames {
		if i == 0 {
			if fr.HasMaxGradient {
				t.Fatalf("frame 0 fabricated maxGradient: %v", fr.MaxGradient)
			}
			continue
		}
		if !fr.HasMaxGradient || fr.MaxGradient != want[i] {
			t.Errorf("frame %d maxGradient = (%v, %v), want %v", i, fr.MaxGradient, fr.HasMaxGradient, want[i])
		}
	}

	xyzBytes, err := os.ReadFile("../testdata/trajectory/water_optimization.xyz")
	if err != nil {
		t.Fatal(err)
	}
	xyzLines := strings.Split(strings.TrimSpace(string(xyzBytes)), "\n")
	if len(xyzLines) != 6*5 {
		t.Fatalf("fixture ExtXYZ lines = %d, want 30", len(xyzLines))
	}
	for i := 0; i < 6; i++ {
		comment := xyzLines[i*5+1]
		if i == 0 && strings.Contains(comment, "max_gradient") {
			t.Fatalf("fixture frame 0 has max_gradient: %s", comment)
		}
		if i > 0 && !strings.Contains(comment, "max_gradient=") {
			t.Fatalf("fixture frame %d missing max_gradient: %s", i, comment)
		}
	}

	var exported bytes.Buffer
	if _, err := trajectory.WriteExtXYZ(context.Background(), &exported, doc); err != nil {
		t.Fatalf("WriteExtXYZ water: %v", err)
	}
	expLines := strings.Split(strings.TrimSpace(exported.String()), "\n")
	for i := 0; i < 6; i++ {
		comment := expLines[i*5+1]
		if i == 0 && strings.Contains(comment, "max_gradient") {
			t.Fatalf("WriteExtXYZ added max_gradient to frame 0: %s", comment)
		}
		if i > 0 && !strings.Contains(comment, " max_gradient=") {
			t.Fatalf("WriteExtXYZ frame %d missing max_gradient: %s", i, comment)
		}
	}
	_ = parseAllExtXYZ(t, exported.String())
}
