package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestRunSummaryTextWithoutOutput(t *testing.T) {
	var stdout bytes.Buffer
	err := runWithWriter([]string{
		"-input", crystalPath(),
		"-summary",
		"-representation", "wireframe",
		"-select", "0",
		"-cells", "2",
	}, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	out := stdout.String()
	for _, want := range []string{
		"model_epoch: 1\n",
		"atoms: 424\n",
		"periodic: true\n",
		"representation: wireframe\n",
		"supercell: [2, 2, 2]\n",
		"selected: 1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary output missing %q:\n%s", want, out)
		}
	}
}

func TestRunSummaryJSONStableAndSupercell(t *testing.T) {
	args := []string{
		"-input", crystalPath(),
		"-summary",
		"-json",
		"-representation", "cpk",
		"-cells", "2",
	}
	var first bytes.Buffer
	if err := runWithWriter(args, &first); err != nil {
		t.Fatal(err)
	}
	var second bytes.Buffer
	if err := runWithWriter(args, &second); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatalf("JSON output is not deterministic:\n%s\n%s", first.Bytes(), second.Bytes())
	}

	var typed viewer.Summary
	if err := json.Unmarshal(first.Bytes(), &typed); err != nil {
		t.Fatalf("summary JSON does not decode into viewer.Summary: %v", err)
	}
	if typed.Representation != viewer.RepresentationSpaceFilling || typed.Supercell != [3]int{2, 2, 2} {
		t.Errorf("decoded viewer.Summary = %+v", typed)
	}

	var got map[string]any
	if err := json.Unmarshal(first.Bytes(), &got); err != nil {
		t.Fatalf("decode summary JSON: %v\n%s", err, first.Bytes())
	}
	for _, key := range []string{"model_epoch", "revision", "atoms", "bonds", "periodic", "representation", "supercell", "selected"} {
		if _, ok := got[key]; !ok {
			t.Errorf("summary JSON missing key %q: %v", key, got)
		}
	}
	if got["representation"] != float64(viewer.RepresentationSpaceFilling) {
		t.Errorf("representation = %v, want %d", got["representation"], viewer.RepresentationSpaceFilling)
	}
	if got["periodic"] != true {
		t.Errorf("periodic = %v, want true", got["periodic"])
	}
	if got["atoms"] != float64(424) {
		t.Errorf("atoms = %v, want 424", got["atoms"])
	}
	supercell, ok := got["supercell"].([]any)
	if !ok || len(supercell) != 3 || supercell[0] != float64(2) || supercell[1] != float64(2) || supercell[2] != float64(2) {
		t.Errorf("supercell = %v, want [2 2 2]", got["supercell"])
	}
}

func TestRunRepresentationsPNG(t *testing.T) {
	for _, rep := range []string{"ball-and-stick", "wireframe", "cpk"} {
		t.Run(rep, func(t *testing.T) {
			outPath := filepath.Join(t.TempDir(), "out.png")
			var stdout bytes.Buffer
			if err := runWithWriter([]string{
				"-input", waterPath(),
				"-out", outPath,
				"-representation", rep,
				"-width", "160",
				"-height", "120",
				"-summary",
			}, &stdout); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			img, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 160 || img.Bounds().Dy() != 120 {
				t.Fatalf("PNG bounds = %v, want 160x120", img.Bounds())
			}
			if !strings.Contains(stdout.String(), "representation: "+rep) {
				t.Errorf("summary does not report representation %s: %s", rep, stdout.String())
			}
		})
	}
}

func TestRunSelectionOccurrencesAndValidation(t *testing.T) {
	occs, err := parseSelection("2, 0, 2")
	if err != nil {
		t.Fatal(err)
	}
	if len(occs) != 2 || occs[0].BaseCellAtom != 2 || occs[1].BaseCellAtom != 0 {
		t.Fatalf("parseSelection = %+v, want atoms 2 and 0", occs)
	}
	for _, occ := range occs {
		if occ.CellOffset != (chem.CellOffset{}) {
			t.Errorf("CellOffset = %v, want zero", occ.CellOffset)
		}
	}

	var stdout bytes.Buffer
	if err := runWithWriter([]string{
		"-input", waterPath(),
		"-select", "1,1,0",
		"-summary",
		"-json",
	}, &stdout); err != nil {
		t.Fatal(err)
	}
	var got viewer.Summary
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Selected != 2 {
		t.Errorf("selected = %d, want 2 after deduplication", got.Selected)
	}

	for _, selectVal := range []string{"99", "0,,1", "", "-1", "abc"} {
		err := runWithWriter([]string{"-input", waterPath(), "-select", selectVal, "-summary"}, &bytes.Buffer{})
		if err == nil {
			t.Errorf("-select %q succeeded, want error", selectVal)
		}
	}
}

func TestRunMeasureDistanceTextAndJSON(t *testing.T) {
	wantOH := math.Hypot(0.757, 0.586)

	var textOut bytes.Buffer
	if err := runWithWriter([]string{
		"-input", waterPath(),
		"-measure", "0,1",
	}, &textOut); err != nil {
		t.Fatal(err)
	}
	text := strings.TrimSpace(textOut.String())
	if !strings.HasPrefix(text, "distance: ") || !strings.HasSuffix(text, " Å") {
		t.Fatalf("unexpected measurement text %q", text)
	}
	num := strings.TrimSuffix(strings.TrimPrefix(text, "distance: "), " Å")
	gotVal, err := strconv.ParseFloat(num, 64)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(gotVal-wantOH) > 1e-5 {
		t.Errorf("distance = %f, want %f", gotVal, wantOH)
	}

	var jsonOut bytes.Buffer
	if err := runWithWriter([]string{
		"-input", waterPath(),
		"-measure", "1,2",
		"-json",
	}, &jsonOut); err != nil {
		t.Fatal(err)
	}
	var m measurementJSON
	if err := json.Unmarshal(jsonOut.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	wantHH := math.Hypot(1.514, 0)
	if math.Abs(m.Distance-wantHH) > 1e-6 {
		t.Errorf("JSON distance = %f, want %f", m.Distance, wantHH)
	}
	if m.Unit != "angstrom" || m.From != 1 || m.To != 2 || m.ModelEpoch != 1 || m.Revision == 0 {
		t.Errorf("unexpected measurement metadata: %+v", m)
	}

	var bothOut bytes.Buffer
	if err := runWithWriter([]string{
		"-input", waterPath(),
		"-summary",
		"-measure", "0,1",
		"-json",
	}, &bothOut); err != nil {
		t.Fatal(err)
	}
	var both struct {
		Summary     viewer.Summary  `json:"summary"`
		Measurement measurementJSON `json:"measurement"`
	}
	if err := json.Unmarshal(bothOut.Bytes(), &both); err != nil {
		t.Fatal(err)
	}
	if both.Summary.Atoms != 3 || math.Abs(both.Measurement.Distance-wantOH) > 1e-6 {
		t.Errorf("unexpected combined JSON: %+v", both)
	}
}

func TestRunMeasureValidation(t *testing.T) {
	for _, measureVal := range []string{"0", "0,1,2", "a,1", "0,99", "-1,0", ""} {
		err := runWithWriter([]string{"-input", waterPath(), "-measure", measureVal}, &bytes.Buffer{})
		if err == nil {
			t.Errorf("-measure %q succeeded, want error", measureVal)
		}
	}
}

func TestRunExpectedRevisionAndStale(t *testing.T) {
	var out bytes.Buffer
	if err := runWithWriter([]string{
		"-input", crystalPath(),
		"-expected-rev", "1",
		"-cells", "2",
		"-representation", "wireframe",
		"-select", "0",
		"-summary",
	}, &out); err != nil {
		t.Fatalf("expected revision 1 should match initial session revision: %v", err)
	}

	if err := runWithWriter([]string{
		"-input", waterPath(),
		"-expected-rev", "0",
		"-summary",
	}, &bytes.Buffer{}); err != nil {
		t.Fatalf("expected-rev 0 should use current revision: %v", err)
	}

	err := runWithWriter([]string{
		"-input", waterPath(),
		"-expected-rev", "999",
		"-summary",
	}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected stale revision error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "stale") {
		t.Fatalf("error does not mention stale: %v", err)
	}
	if !errors.Is(err, viewer.ErrStaleRevision) {
		t.Fatalf("error does not wrap viewer.ErrStaleRevision: %v", err)
	}
}

func TestRunStrictFlags(t *testing.T) {
	cases := [][]string{
		{"-input", waterPath(), "-bogus"},
		{"-input", waterPath(), "-summary", "positional"},
		{"-input", waterPath(), "-select", "0"},
		{"-input", waterPath(), "-summary", "-expected-rev", "-1"},
		{"-input", waterPath(), "-representation", "space-filling"},
		{"-input", waterPath(), "-summary", "-cells", "0"},
		{"-input", waterPath(), "-summary", "-width", "0"},
	}
	for _, args := range cases {
		if err := runWithWriter(args, &bytes.Buffer{}); err == nil {
			t.Errorf("args %v succeeded, want error", args)
		}
	}

	var defaultJSON bytes.Buffer
	if err := runWithWriter([]string{"-input", waterPath(), "-json"}, &defaultJSON); err != nil {
		t.Fatalf("-json alone should emit summary: %v", err)
	}
	var sum viewer.Summary
	if err := json.Unmarshal(defaultJSON.Bytes(), &sum); err != nil || sum.Atoms != 3 {
		t.Fatalf("unexpected default summary JSON: %+v, err=%v", sum, err)
	}
}

func TestRunGzipInputsAndBound(t *testing.T) {
	dir := t.TempDir()
	xyzGz := filepath.Join(dir, "water.xyz.gz")
	writeGzipFile(t, xyzGz, mustReadFile(t, waterPath()))

	var out bytes.Buffer
	if err := runWithWriter([]string{"-input", xyzGz, "-summary", "-json"}, &out); err != nil {
		t.Fatalf("run .xyz.gz: %v", err)
	}
	var got viewer.Summary
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Atoms != 3 || got.Periodic {
		t.Errorf("unexpected gzip summary: %+v", got)
	}

	cifGz := filepath.Join(dir, "cell.cif.gz")
	writeGzipFile(t, cifGz, mustReadFile(t, crystalPath()))
	if err := runWithWriter([]string{"-input", cifGz, "-summary"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("run .cif.gz: %v", err)
	}

	badGz := filepath.Join(dir, "bad.xyz.gz")
	if err := os.WriteFile(badGz, []byte("not a gzip header"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runWithWriter([]string{"-input", badGz, "-summary"}, &bytes.Buffer{}); err == nil {
		t.Fatal("expected corrupt gzip error")
	}

	bombGz := filepath.Join(dir, "bomb.xyz.gz")
	f, err := os.Create(bombGz)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	if _, err := gz.Write([]byte("1\ncomment\nH 0 0 0\n")); err != nil {
		t.Fatal(err)
	}
	padding := bytes.Repeat([]byte(" "), 1024)
	padding[1023] = '\n'
	for i := 0; i < 40_000; i++ {
		if _, err := gz.Write(padding); err != nil {
			t.Fatal(err)
		}
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	err = runWithWriter([]string{"-input", bombGz, "-summary"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "MaxBytes") {
		t.Fatalf("expected MaxBytes limit error for gzip bomb, got %v", err)
	}
}

func waterPath() string {
	return filepath.Join("..", "..", "testdata", "corpus", "water.xyz")
}

func crystalPath() string {
	return filepath.Join("..", "..", "testdata", "corpus", "mof-mof5-1516287.cif")
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeGzipFile(t *testing.T, path string, data []byte) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunExtXYZSummary(t *testing.T) {
	input := filepath.Join("..", "..", "chem", "testdata", "water-cell.extxyz")
	var stdout bytes.Buffer
	if err := runWithWriter([]string{"-input", input, "-summary", "-json"}, &stdout); err != nil {
		t.Fatal(err)
	}
	var summary viewer.Summary
	if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if !summary.Periodic || summary.Atoms == 0 {
		t.Fatalf("unexpected ExtXYZ summary: %+v", summary)
	}
}

func TestRunCorpusSamplesPNG(t *testing.T) {
	cases := []struct {
		name     string
		atoms    int
		periodic bool
	}{
		{"mof-mof5-1516287.cif", 424, true},
		{"mof-utsa74-4130301.cif", 360, true},
		{"md-water-rvv10-frame10.extxyz", 96, true},
		{"md-tio2-water-frame100.xyz", 480, false},
		{"protein-lysozyme-1lyz.extxyz", 1001, false},
		{"protein-ubiquitin-1ubq.extxyz", 602, false},
		{"complex-cobalamin-2313075.extxyz", 103, false},
		{"complex-ni-porphyrin-1502956.extxyz", 221, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(t.TempDir(), "out.png")
			var stdout bytes.Buffer
			if err := runWithWriter([]string{
				"-input", filepath.Join("..", "..", "testdata", "corpus", tc.name),
				"-out", outPath,
				"-width", "320",
				"-height", "240",
				"-summary",
				"-json",
			}, &stdout); err != nil {
				t.Fatal(err)
			}
			var summary viewer.Summary
			if err := json.Unmarshal(stdout.Bytes(), &summary); err != nil {
				t.Fatalf("decode summary JSON: %v\n%s", err, stdout.String())
			}
			if summary.Atoms != tc.atoms || summary.Periodic != tc.periodic {
				t.Errorf("summary = %+v, want atoms=%d periodic=%t", summary, tc.atoms, tc.periodic)
			}
			f, err := os.Open(outPath)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			img, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 {
				t.Fatalf("PNG bounds = %v, want 320x240", img.Bounds())
			}
		})
	}
}
