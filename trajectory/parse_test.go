package trajectory_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
)

const shortExample = `{"type":"header","schema":"gomolview.trajectory/v1","docId":"demo-co-001","title":"CO demo","source":{"program":"xtb","version":"6.8.0"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":2,"atoms":[{"id":0,"element":"C","label":"C1"},{"id":1,"element":"O","label":"O1"}]}
{"type":"frame","index":0,"step":0,"energy":-15.1234,"converged":false,"positions":[[0.0,0.0,0.0],[1.18,0.0,0.0]]}
{"type":"frame","index":1,"step":1,"energy":-15.2345,"converged":true,"positions":[[0.0,0.0,0.0],[1.13,0.0,0.0]]}
{"type":"vibrations","frameIndex":1,"modes":[{"index":1,"frequency":2185.3,"kind":"vibration","displacement":[[0.0,0.0,0.0],[-1.0,0.0,0.0]],"irIntensity":48.2,"reducedMass":6.8584}]}
{"type":"end","frameCount":2,"complete":true}`

func parseString(t *testing.T, input string, opts trajectory.ParseOptions) (*trajectory.Document, error) {
	t.Helper()
	return trajectory.Parse(context.Background(), strings.NewReader(input), opts)
}

func TestParseWaterEndToEndAndExtXYZRoundTrip(t *testing.T) {
	f, err := os.Open("../testdata/trajectory/water_optimization.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	doc, err := trajectory.Parse(context.Background(), f, trajectory.ParseOptions{})
	if err != nil {
		t.Fatalf("Parse water JSONL: %v", err)
	}
	if !doc.Complete || doc.Truncated || !doc.End.Complete || doc.End.FrameCount != 6 {
		t.Fatalf("unexpected completeness/end state: %+v", doc)
	}
	if doc.Header.Schema != trajectory.SchemaV1 || doc.Header.DocID != "oxtb-water-opt-freq-20261228" || doc.Header.AtomCount != 3 {
		t.Fatalf("unexpected header: %+v", doc.Header)
	}
	if doc.Header.Units.Gradient != "hartree/bohr" || doc.Header.Units.IRIntensity != "km/mol" {
		t.Fatalf("units defaults not populated: %+v", doc.Header.Units)
	}
	wantLabels := []string{"O", "H1", "H2"}
	for i, a := range doc.Header.Atoms {
		if a.Label != wantLabels[i] || a.ID != uint32(i) {
			t.Fatalf("atom %d = %+v", i, a)
		}
	}
	if len(doc.Frames) != 6 || !doc.Frames[5].Converged || doc.Frames[0].HasGradientNorm || !doc.Frames[1].HasGradientNorm {
		t.Fatalf("unexpected frame flags/count: %+v", doc.Frames)
	}
	if doc.Vibrations == nil || doc.Vibrations.FrameIndex != 5 || len(doc.Vibrations.Modes) != 9 {
		t.Fatalf("unexpected vibrations: %+v", doc.Vibrations)
	}
	for i, m := range doc.Vibrations.Modes {
		wantKind := trajectory.KindVibration
		if i < 6 {
			wantKind = trajectory.KindRigid
		}
		if m.Kind != wantKind || m.Index != i+1 {
			t.Errorf("mode %d kind/index = %s/%d", i, m.Kind, m.Index)
		}
	}

	s0, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	s5, err := doc.Structure(5)
	if err != nil {
		t.Fatal(err)
	}
	if s0.Epoch != s5.Epoch || s0 == s5 || &s0.Atoms[0] == &s5.Atoms[0] {
		t.Fatal("Structure did not return fresh slices with stable shared Epoch")
	}
	if s5.Cell != nil {
		t.Fatal("v1 structure must have nil Cell")
	}
	for i, a := range s5.Atoms {
		wantElem := []chem.Element{chem.ElementO, chem.ElementH, chem.ElementH}[i]
		if a.ID != chem.BaseCellAtomID(i) || a.SourceSite != chem.SourceSiteID(i) || a.Element != wantElem || a.Label != wantLabels[i] {
			t.Errorf("structure atom %d identity mismatch: %+v", i, a)
		}
		if a.Position != doc.Frames[5].Positions[i] {
			t.Errorf("structure atom %d position = %v, want %v", i, a.Position, doc.Frames[5].Positions[i])
		}
	}
	s0.Atoms[0].Position[0] = 999
	again0, err := doc.Structure(0)
	if err != nil || again0.Atoms[0].Position != doc.Frames[0].Positions[0] {
		t.Fatal("mutating returned Structure affected document")
	}
	if _, err := doc.Structure(-1); !errors.Is(err, trajectory.ErrInvalidFrameIndex) {
		t.Fatalf("Structure(-1) err = %v", err)
	}
	if _, err := doc.Structure(6); !errors.Is(err, trajectory.ErrInvalidFrameIndex) {
		t.Fatalf("Structure(6) err = %v", err)
	}

	modePos := 6 // Slice index 6 corresponds to mode.index == 7.
	disp, err := doc.DisplacedStructure(modePos, 0.5)
	if err != nil {
		t.Fatalf("DisplacedStructure: %v", err)
	}
	ref := doc.Frames[doc.Vibrations.FrameIndex].Positions
	mode := doc.Vibrations.Modes[modePos]
	for i := range disp.Atoms {
		for k := 0; k < 3; k++ {
			want := ref[i][k] + 0.5*mode.Displacement[i][k]
			if got := disp.Atoms[i].Position[k]; got != want {
				t.Fatalf("displaced atom %d axis %d = %v, want %v", i, k, got, want)
			}
		}
	}
	if _, err := doc.DisplacedStructure(-1, 0); !errors.Is(err, trajectory.ErrInvalidFrameIndex) {
		t.Fatalf("DisplacedStructure(-1) err = %v", err)
	}
	if _, err := doc.DisplacedStructure(9, 0); !errors.Is(err, trajectory.ErrInvalidFrameIndex) {
		t.Fatalf("DisplacedStructure(9) err = %v", err)
	}

	var out bytes.Buffer
	report, err := trajectory.WriteExtXYZ(context.Background(), &out, doc)
	if err != nil {
		t.Fatalf("WriteExtXYZ: %v", err)
	}
	if !report.DroppedVibrations || report.FramesWritten != 6 {
		t.Fatalf("unexpected export report: %+v", report)
	}
	parsedFrames := parseAllExtXYZ(t, out.String())
	if len(parsedFrames) != 6 {
		t.Fatalf("parsed ExtXYZ frames = %d, want 6", len(parsedFrames))
	}
	for i, ps := range parsedFrames {
		if ps.Cell != nil || len(ps.Atoms) != 3 {
			t.Fatalf("ExtXYZ frame %d cell/atom count wrong", i)
		}
		for j, a := range ps.Atoms {
			if a.ID != chem.BaseCellAtomID(j) || a.Position != doc.Frames[i].Positions[j] {
				t.Fatalf("ExtXYZ frame %d atom %d mismatch: id=%d pos=%v want %v", i, j, a.ID, a.Position, doc.Frames[i].Positions[j])
			}
			if i == doc.Vibrations.FrameIndex && a.Label != doc.Header.Atoms[j].Element {
				t.Fatalf("species must use element symbol, got %q", a.Label)
			}
		}
	}

	// Exporting a document without vibrations reports no dropped vibrations.
	noVib, err := parseString(t, shortExampleWithoutVibrations(t), trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	report, err = trajectory.WriteExtXYZ(context.Background(), &out, noVib)
	if err != nil {
		t.Fatal(err)
	}
	if report.DroppedVibrations || report.FramesWritten != 2 {
		t.Fatalf("no-vibration report = %+v", report)
	}
	if strings.Contains(out.String(), "has_vibrations") {
		t.Fatal("has_vibrations written without vibrations")
	}
	_ = parseAllExtXYZ(t, out.String())
}

func parseAllExtXYZ(t *testing.T, text string) []*chem.Structure {
	t.Helper()
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 4096), 1<<20)
	var frames []*chem.Structure
	for sc.Scan() {
		countLine := strings.TrimSpace(sc.Text())
		if countLine == "" {
			continue
		}
		n, err := strconv.Atoi(countLine)
		if err != nil {
			t.Fatalf("bad ExtXYZ count line %q: %v", countLine, err)
		}
		var sb strings.Builder
		sb.WriteString(countLine)
		sb.WriteByte('\n')
		for i := 0; i < n+1; i++ {
			if !sc.Scan() {
				t.Fatalf("unexpected EOF inside ExtXYZ frame %d", len(frames))
			}
			sb.WriteString(sc.Text())
			sb.WriteByte('\n')
		}
		st, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(sb.String()), chem.Limits{})
		if err != nil {
			t.Fatalf("chem.ParseExtXYZ failed on exported frame %d: %v\n%s", len(frames), err, sb.String())
		}
		frames = append(frames, st)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return frames
}

func shortExampleWithoutVibrations(t *testing.T) string {
	t.Helper()
	lines := strings.Split(shortExample, "\n")
	if len(lines) != 5 {
		t.Fatal("unexpected short example line count")
	}
	return strings.Join([]string{lines[0], lines[1], lines[2], lines[4]}, "\n")
}

func TestParseShortExampleCRLFLabelsAndEscaping(t *testing.T) {
	s := shortExampleWithoutVibrations(t)
	s = strings.Replace(s, `{"id":0,"element":"C","label":"C1"}`, `{"id":0,"element":"C"}`, 1)
	s = strings.Replace(s, `"demo-co-001"`, `"a\"b\\c"`, 1)
	crlf := strings.ReplaceAll(s, "\n", "\r\n") + "\r\n  \t \r\n"
	doc, err := parseString(t, crlf, trajectory.ParseOptions{})
	if err != nil {
		t.Fatalf("CRLF/blank line parse: %v", err)
	}
	if doc.Header.Atoms[0].Label != "C" || doc.Header.DocID != `a"b\c` {
		t.Fatalf("default label or escaped docID wrong: %+v", doc.Header)
	}
	if !doc.Frames[0].HasEnergy || !doc.Frames[0].HasStep || !doc.Complete {
		t.Fatalf("optional flags or complete missing: %+v", doc.Frames[0])
	}
	var out bytes.Buffer
	if _, err := trajectory.WriteExtXYZ(context.Background(), &out, doc); err != nil {
		t.Fatal(err)
	}
	_ = parseAllExtXYZ(t, out.String())
}
