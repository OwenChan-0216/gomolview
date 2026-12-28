package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

// Matches mygoview's unexported timelineFrameInterval (150 ms per frame tick).
const psi4TimelineTick = 150 * time.Millisecond

func psi4JSONLPath() string {
	return filepath.Join("..", "..", "testdata", "trajectory", "psi4_opt", "psi4_opt_converged.jsonl")
}

func TestPsi4JSONLLoadSummaryAndPNG(t *testing.T) {
	ctx := context.Background()
	st, doc, err := loadInputWithFormat(ctx, psi4JSONLPath(), "auto")
	if err != nil {
		t.Fatal(err)
	}
	if doc == nil || len(doc.Frames) != 4 || !doc.Complete || doc.Header.Source.Program != "psi4" {
		t.Fatalf("unexpected psi4 trajectory doc: %+v", doc != nil)
	}
	if st == nil || len(st.Atoms) != 3 || len(st.Bonds) != 2 {
		t.Fatalf("frame 0 structure atoms/bonds = %d/%d", len(st.Atoms), len(st.Bonds))
	}
	for _, b := range st.Bonds {
		if b.Source != chem.BondSourceInferred {
			t.Fatalf("trajectory bond source = %v, want inferred", b.Source)
		}
	}
	wantFrame0 := [3]chem.Vec3{
		{0, 0, 0.065638073183},
		{0, 0.7572, -0.520861926817},
		{0, -0.7572, -0.520861926817},
	}
	for i, at := range st.Atoms {
		if at.Position != wantFrame0[i] || at.ID != chem.BaseCellAtomID(i) {
			t.Fatalf("loaded frame 0 atom %d = %+v", i, at)
		}
	}

	explicitSt, explicitDoc, err := loadInputWithFormat(ctx, psi4JSONLPath(), "jsonl")
	if err != nil || explicitDoc == nil || len(explicitSt.Atoms) != 3 {
		t.Fatalf("explicit -format jsonl load failed: st=%v doc=%v err=%v", explicitSt != nil, explicitDoc != nil, err)
	}

	var stdout bytes.Buffer
	if err := runWithWriter([]string{"-input", psi4JSONLPath(), "-summary"}, &stdout); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "atoms: 3\n") || !strings.Contains(stdout.String(), "periodic: false\n") {
		t.Fatalf("unexpected psi4 summary output: %q", stdout.String())
	}

	stdout.Reset()
	if err := runWithWriter([]string{"-input", psi4JSONLPath(), "-format", "jsonl", "-summary", "-json", "-measure", "0,1"}, &stdout); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Summary     *viewer.Summary  `json:"summary"`
		Measurement *measurementJSON `json:"measurement"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil || payload.Summary == nil || payload.Summary.Atoms != 3 {
		t.Fatalf("psi4 JSON summary = %+v err=%v raw=%s", payload.Summary, err, stdout.String())
	}
	if payload.Measurement == nil || math.Abs(payload.Measurement.Distance-0.9577755948028744) > 1e-12 {
		t.Fatalf("psi4 O-H measurement = %+v, want distance ~0.957775594803 A", payload.Measurement)
	}

	pngPath := filepath.Join(t.TempDir(), "psi4_frame0.png")
	stdout.Reset()
	if err := runWithWriter([]string{"-input", psi4JSONLPath(), "-out", pngPath, "-width", "320", "-height", "240"}, &stdout); err != nil {
		t.Fatalf("render psi4 JSONL to PNG: %v", err)
	}
	pf, err := os.Open(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	img, err := png.Decode(pf)
	if err != nil {
		t.Fatalf("decode rendered PNG: %v", err)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 240 {
		t.Fatalf("PNG bounds = %v, want 320x240", img.Bounds())
	}
	colors := map[[4]uint32]int{}
	for y := 0; y < 240; y += 2 {
		for x := 0; x < 320; x += 2 {
			r, g, b, a := img.At(x, y).RGBA()
			colors[[4]uint32{r, g, b, a}]++
		}
	}
	if len(colors) < 8 {
		t.Fatalf("rendered PNG looks blank: distinct sampled colors = %d", len(colors))
	}
}

func TestPsi4JSONLTimelineControlsInteraction(t *testing.T) {
	structure, doc, err := loadInputWithFormat(context.Background(), psi4JSONLPath(), "auto")
	if err != nil {
		t.Fatal(err)
	}
	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	session.FitCamera()
	component, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: viewer.NewRenderer(),
		RenderOptions: viewer.RenderOptions{
			Quality: viewer.QualityInteractive,
			Scale:   1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer component.Close()
	timeline, err := mygoview.NewTimelineControls(mygoview.TimelineOptions{
		Document:  doc,
		Session:   session,
		Component: component,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer timeline.Close()

	camCustom := session.Snapshot().Camera
	camCustom.OrthoHeight *= 1.35
	session.SetCamera(camCustom)
	if err := session.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 0}, {BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	before := session.Snapshot()

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			component.View().Style(style.Height(240), style.Shrink(0))
			timeline.View()
		})
	}, 720, 900)
	defer tt.Close()

	assertPreserved := func(stage string) {
		t.Helper()
		snap := session.Snapshot()
		if snap.Camera != before.Camera || snap.Style != before.Style || snap.ModelEpoch != before.ModelEpoch {
			t.Fatalf("%s: camera/style/epoch changed: cam=%v style=%v epoch=%d", stage, snap.Camera, snap.Style, snap.ModelEpoch)
		}
		if len(snap.Selection.Atoms) != 2 || snap.Selection.Atoms[0].BaseCellAtom != 0 || snap.Selection.Atoms[1].BaseCellAtom != 2 {
			t.Fatalf("%s: selection changed: %+v", stage, snap.Selection)
		}
	}

	assertSessionFrame := func(stage string, idx int) {
		t.Helper()
		snapSt := session.Structure()
		for a := range 3 {
			if snapSt.Atoms[a].Position != doc.Frames[idx].Positions[a] || snapSt.Atoms[a].ID != chem.BaseCellAtomID(a) {
				t.Fatalf("%s: session atom %d pos=%v, want frame %d pos %v", stage, a, snapSt.Atoms[a].Position, idx, doc.Frames[idx].Positions[a])
			}
		}
		assertPreserved(stage)
	}

	accessDisabled := func(name string) bool {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("button %q missing in access tree: %v", name, tt.Texts())
		}
		return info.Disabled
	}

	if !tt.HasExactText("Frame 1 / 4") || !tt.HasText("Step 1") || !tt.HasText("Converged: false") {
		t.Fatalf("initial timeline labels wrong: %v", tt.Texts())
	}
	if !accessDisabled("Prev") || accessDisabled("Next") {
		t.Fatal("initial Prev/Next disabled state wrong")
	}
	energyCharts, gradCharts := 0, 0
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleImage {
			continue
		}
		if strings.HasPrefix(info.Name, "Energy chart") {
			energyCharts++
		}
		if strings.HasPrefix(info.Name, "Max gradient chart") {
			gradCharts++
		}
	}
	if energyCharts != 1 || gradCharts != 1 {
		t.Fatalf("energy/max-gradient chart count = %d/%d, want 1/1 (psi4 maxGradient present)", energyCharts, gradCharts)
	}

	// Step forward twice and back once via buttons.
	for _, tc := range []struct {
		btn   string
		frame int
		label string
	}{{"Next", 1, "Frame 2 / 4"}, {"Next", 2, "Frame 3 / 4"}, {"Prev", 1, "Frame 2 / 4"}} {
		if err := tt.Click(tc.btn); err != nil {
			t.Fatalf("click %s: %v", tc.btn, err)
		}
		if !tt.HasExactText(tc.label) {
			t.Fatalf("after %s label missing %q: %v", tc.btn, tc.label, tt.Texts())
		}
		assertSessionFrame("after "+tc.btn, tc.frame)
	}

	// Jump to last frame via slider keyboard End, then Prev to frame 2.
	if err := tt.Focus("Frame"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	if !tt.HasExactText("Frame 4 / 4") || !tt.HasText("Converged: true") || accessDisabled("Next") != true {
		t.Fatalf("End key did not reach converged last frame: %v", tt.Texts())
	}
	assertSessionFrame("End key last frame", 3)
	if err := tt.Click("Prev"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Frame 3 / 4") {
		t.Fatalf("Prev from last frame failed: %v", tt.Texts())
	}

	// Play from frame 2 through the end; playback stops on the converged frame.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if countButtonNamed(tt, "Pause") != 1 || countButtonNamed(tt, "Play") != 0 {
		t.Fatalf("Play click did not switch to Pause button: %v", tt.Texts())
	}
	tt.Advance(psi4TimelineTick)
	if !tt.HasExactText("Frame 4 / 4") || countButtonNamed(tt, "Play") != 1 {
		t.Fatalf("playback did not advance and stop at last frame: %v", tt.Texts())
	}
	tt.Advance(time.Second)
	if !tt.HasExactText("Frame 4 / 4") || !tt.HasText("Converged: true") {
		t.Fatalf("playback resumed or left last frame after stop: %v", tt.Texts())
	}
	assertSessionFrame("playback stopped at converged frame", 3)

	// Pressing Play on last frame restarts from frame 0; Pause halts immediately.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Frame 1 / 4") || countButtonNamed(tt, "Pause") != 1 {
		t.Fatalf("restart on last frame did not start from frame 0: %v", tt.Texts())
	}
	assertSessionFrame("playback restart at frame 0", 0)
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * psi4TimelineTick)
	if !tt.HasExactText("Frame 1 / 4") || countButtonNamed(tt, "Play") != 1 {
		t.Fatalf("Pause did not freeze playback: %v", tt.Texts())
	}

	// Prev/Next once more after playback to verify controls remain live.
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Frame 2 / 4") {
		t.Fatalf("Next after playback failed: %v", tt.Texts())
	}
	assertSessionFrame("Next after playback", 1)

	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) != 0 {
		t.Fatalf("static effects/watches: %v", se)
	}
}
