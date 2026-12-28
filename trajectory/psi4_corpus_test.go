package trajectory_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
)

const psi4CorpusJSONL = "../testdata/trajectory/psi4_opt/psi4_opt_converged.jsonl"
const psi4CorpusExtXYZ = "../testdata/trajectory/psi4_opt/psi4_opt_converged.xyz"
const psi4CorpusSHA256 = "69c3907d3b89644227cf7e1503affb1f3945901b288a95f98ad9f6ac99f24238"

func TestPsi4CorpusParseStrictAndValues(t *testing.T) {
	raw, err := os.ReadFile(psi4CorpusJSONL)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != psi4CorpusSHA256 {
		t.Fatalf("psi4 JSONL sha256 = %s, want %s", got, psi4CorpusSHA256)
	}

	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 6 || strings.HasPrefix(string(raw), "\xef\xbb\xbf") {
		t.Fatalf("expected 6 LF-terminated lines without BOM, got %d lines", len(lines))
	}
	for i, line := range lines {
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		var obj map[string]any
		if err := dec.Decode(&obj); err != nil {
			t.Fatalf("strict line %d decode: %v", i+1, err)
		}
		assertOnlyKeys(t, i+1, obj)
	}

	f, err := os.Open(psi4CorpusJSONL)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := trajectory.Parse(context.Background(), f, trajectory.ParseOptions{})
	if err != nil {
		t.Fatalf("trajectory.Parse strict: %v", err)
	}
	if !doc.Complete || doc.Truncated || !doc.End.Complete || doc.End.FrameCount != 4 || doc.Vibrations != nil {
		t.Fatalf("unexpected document status: complete=%v truncated=%v end=%+v vib=%v", doc.Complete, doc.Truncated, doc.End, doc.Vibrations)
	}
	if doc.Header.Schema != trajectory.SchemaV1 || doc.Header.Source.Program != "psi4" || doc.Header.Source.Version != "1.3.2" || doc.Header.Source.Method != "RHF/STO-3G" {
		t.Fatalf("unexpected source header: %+v", doc.Header.Source)
	}
	if !doc.Header.HasCharge || doc.Header.Charge != 0 || doc.Header.UnpairedElectrons != 0 || doc.Header.AtomCount != 3 || len(doc.Header.Atoms) != 3 {
		t.Fatalf("unexpected header charge/atoms: %+v", doc.Header)
	}
	wantElems := []string{"O", "H", "H"}
	for i, a := range doc.Header.Atoms {
		if a.ID != uint32(i) || a.Element != wantElems[i] || a.Label != wantElems[i] {
			t.Fatalf("atom spec %d = %+v", i, a)
		}
	}

	wantEnergy := []float64{-74.96302313852718, -74.9657668442534, -74.96587154443694, -74.96590106584067}
	wantMaxGrad := []float64{0.061427758406, 0.010316738933, 0.00329678784, 0.000357655091}
	wantConverged := []bool{false, false, false, true}
	wantPos := [4][3]chem.Vec3{
		{{0, 0, 0.065638073183}, {0, 0.7572, -0.520861926817}, {0, -0.7572, -0.520861926817}},
		{{0, 0, 0.072611995951}, {0, 0.751472305693, -0.57620253439}, {0, -0.751472305693, -0.57620253439}},
		{{0, 0, 0.070828320245}, {0, 0.763089456751, -0.56204842048}, {0, -0.763089456751, -0.56204842048}},
		{{0, 0, 0.071200378847}, {0, 0.757932545822, -0.565000840481}, {0, -0.757932545822, -0.565000840481}},
	}
	if len(doc.Frames) != 4 {
		t.Fatalf("frame count = %d, want 4", len(doc.Frames))
	}
	for i, fr := range doc.Frames {
		if fr.Index != i || !fr.HasStep || fr.Step != i+1 {
			t.Errorf("frame %d index/step flags wrong: %+v", i, fr)
		}
		if !fr.HasEnergy || fr.Energy != wantEnergy[i] {
			t.Errorf("frame %d energy = (%v, %v), want %v", i, fr.Energy, fr.HasEnergy, wantEnergy[i])
		}
		if fr.Converged != wantConverged[i] {
			t.Errorf("frame %d converged = %v, want %v", i, fr.Converged, wantConverged[i])
		}
		if !fr.HasMaxGradient || fr.MaxGradient != wantMaxGrad[i] {
			t.Errorf("frame %d maxGradient = (%v, %v), want %v", i, fr.MaxGradient, fr.HasMaxGradient, wantMaxGrad[i])
		}
		if fr.HasGradientNorm || fr.GradientNorm != 0 {
			t.Errorf("frame %d gradientNorm should be omitted, got %+v", i, fr)
		}
		if len(fr.Positions) != 3 {
			t.Fatalf("frame %d positions len = %d", i, len(fr.Positions))
		}
		for a := range 3 {
			if fr.Positions[a] != wantPos[i][a] {
				t.Errorf("frame %d atom %d pos = %v, want %v", i, a, fr.Positions[a], wantPos[i][a])
			}
		}
		if i > 0 && fr.Energy >= doc.Frames[i-1].Energy {
			t.Errorf("energy did not decrease at frame %d: %v >= %v", i, fr.Energy, doc.Frames[i-1].Energy)
		}
	}

	// Structure snapshots are fresh, share identity/epoch, and match final geometry.
	lastSt, err := doc.Structure(3)
	if err != nil {
		t.Fatal(err)
	}
	firstSt, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	if lastSt.Cell != nil || lastSt.Epoch != firstSt.Epoch {
		t.Fatalf("unexpected structure cell/epoch: %+v", lastSt)
	}
	lastSt.Atoms[0].Position[0] = 99
	againSt, err := doc.Structure(3)
	if err != nil {
		t.Fatal(err)
	}
	if againSt.Atoms[0].Position != wantPos[3][0] {
		t.Fatalf("mutating returned structure leaked into document: %v", againSt.Atoms[0].Position)
	}
	for a := range 3 {
		at := againSt.Atoms[a]
		if at.ID != chem.BaseCellAtomID(a) || at.SourceSite != chem.SourceSiteID(a) || at.Element.Symbol() != wantElems[a] || at.Position != wantPos[3][a] {
			t.Fatalf("final structure atom %d = %+v", a, at)
		}
	}
	if _, err := doc.Structure(4); err == nil {
		t.Fatal("expected out-of-range frame error")
	}
}

func assertOnlyKeys(t *testing.T, lineNum int, obj map[string]any) {
	t.Helper()
	allowed := map[string][]string{
		"header": {"type", "schema", "docId", "title", "source", "units", "atomCount", "atoms", "charge", "unpairedElectrons"},
		"frame":  {"type", "index", "positions", "energy", "converged", "step", "maxGradient"},
		"end":    {"type", "frameCount", "complete", "reason"},
	}
	typeName, ok := obj["type"].(string)
	if !ok {
		t.Fatalf("line %d missing string type", lineNum)
	}
	keys, ok := allowed[typeName]
	if !ok {
		t.Fatalf("line %d unexpected type %q", lineNum, typeName)
	}
	allowedSet := make(map[string]bool, len(keys))
	for _, k := range keys {
		allowedSet[k] = true
	}
	for k := range obj {
		if !allowedSet[k] {
			t.Errorf("line %d unexpected field %q", lineNum, k)
		}
	}
}

func TestPsi4CorpusExtXYZCrossCheckAndExportSync(t *testing.T) {
	jf, err := os.Open(psi4CorpusJSONL)
	if err != nil {
		t.Fatal(err)
	}
	defer jf.Close()
	doc, err := trajectory.Parse(context.Background(), jf, trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}

	xyzBytes, err := os.ReadFile(psi4CorpusExtXYZ)
	if err != nil {
		t.Fatal(err)
	}
	sts := parsePsi4ExtXYZFrames(t, string(xyzBytes))
	if len(sts) != 4 {
		t.Fatalf("ExtXYZ frame count = %d, want 4", len(sts))
	}
	wantMaxGradMeta := []string{"0.061427758406", "0.010316738933", "0.00329678784", "0.000357655091"}
	for i, st := range sts {
		if st.Cell != nil || len(st.Atoms) != 3 {
			t.Fatalf("ExtXYZ frame %d non-molecular or wrong atom count: %+v", i, st)
		}
		for a, at := range st.Atoms {
			wantID := chem.BaseCellAtomID(doc.Header.Atoms[a].ID)
			if at.ID != wantID || at.SourceSite != chem.SourceSiteID(a) || at.Element.Symbol() != doc.Header.Atoms[a].Element {
				t.Fatalf("ExtXYZ frame %d atom %d identity mismatch: %+v", i, a, at)
			}
			if at.Position != doc.Frames[i].Positions[a] {
				t.Fatalf("ExtXYZ frame %d atom %d pos = %v, want %v", i, a, at.Position, doc.Frames[i].Positions[a])
			}
		}
		comment := strings.Split(string(xyzBytes), "\n")[i*5+1]
		if !strings.Contains(comment, `energy_unit="hartree"`) || !strings.Contains(comment, " max_gradient="+wantMaxGradMeta[i]) {
			t.Fatalf("ExtXYZ frame %d missing unit or max_gradient metadata: %s", i, comment)
		}
		if strings.Contains(comment, "gradient_norm") || strings.Contains(comment, "has_vibrations") {
			t.Fatalf("ExtXYZ frame %d has unexpected gradient_norm/vibration marker: %s", i, comment)
		}
	}
	if !strings.Contains(strings.Split(string(xyzBytes), "\n")[3*5+1], "converged=T") {
		t.Fatal("last ExtXYZ frame must carry converged=T")
	}

	var exported bytes.Buffer
	report, err := trajectory.WriteExtXYZ(context.Background(), &exported, doc)
	if err != nil {
		t.Fatalf("WriteExtXYZ: %v", err)
	}
	if report.DroppedVibrations || report.FramesWritten != 4 {
		t.Fatalf("WriteExtXYZ report = %+v", report)
	}
	if !bytes.Equal(exported.Bytes(), xyzBytes) {
		t.Fatal("committed ExtXYZ differs from fresh WriteExtXYZ output")
	}
	_ = parsePsi4ExtXYZFrames(t, exported.String())
}

func parsePsi4ExtXYZFrames(t *testing.T, text string) []*chem.Structure {
	t.Helper()
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 4096), 1<<20)
	var out []*chem.Structure
	for sc.Scan() {
		countLine := strings.TrimSpace(sc.Text())
		if countLine == "" {
			continue
		}
		n, err := strconv.Atoi(countLine)
		if err != nil {
			t.Fatalf("invalid ExtXYZ atom count %q: %v", countLine, err)
		}
		var sb strings.Builder
		sb.WriteString(countLine)
		sb.WriteByte('\n')
		for range n + 1 {
			if !sc.Scan() {
				t.Fatalf("unexpected EOF inside ExtXYZ frame %d", len(out))
			}
			sb.WriteString(sc.Text())
			sb.WriteByte('\n')
		}
		st, err := chem.ParseExtXYZ(context.Background(), strings.NewReader(sb.String()), chem.DefaultLimits())
		if err != nil {
			t.Fatalf("chem.ParseExtXYZ frame %d: %v", len(out), err)
		}
		out = append(out, st)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
