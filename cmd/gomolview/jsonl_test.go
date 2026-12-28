package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func waterJSONLPath() string {
	return filepath.Join("..", "..", "testdata", "trajectory", "water_optimization.jsonl")
}

func TestJSONLFormatSelectionAndLoading(t *testing.T) {
	for _, tc := range []struct {
		format string
		ext    string
		want   string
	}{
		{"auto", ".jsonl", "jsonl"},
		{"auto", ".JSONL", "jsonl"},
		{"jsonl", ".dat", "jsonl"},
		{"JSONL", ".dat", "jsonl"},
	} {
		got, err := selectStructureFormat(tc.format, tc.ext, "input"+tc.ext, nil)
		if err != nil || got != tc.want {
			t.Fatalf("selectStructureFormat(%q, %q) = (%q, %v), want %q", tc.format, tc.ext, got, err, tc.want)
		}
	}

	structure, doc, err := loadInputWithFormat(context.Background(), waterJSONLPath(), "auto")
	if err != nil {
		t.Fatal(err)
	}
	if doc == nil || len(doc.Frames) != 6 || structure == nil || len(structure.Atoms) != 3 {
		t.Fatalf("unexpected JSONL load: frames=%v structure=%+v", doc != nil, structure)
	}

	// Explicit -format jsonl overrides a non-JSONL extension.
	data, err := os.ReadFile(waterJSONLPath())
	if err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(t.TempDir(), "trajectory.data")
	if err := os.WriteFile(renamed, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadStructure(context.Background(), renamed); err == nil {
		t.Fatal("expected extension-only load to reject .data")
	}
	st2, doc2, err := loadInputWithFormat(context.Background(), renamed, "jsonl")
	if err != nil || doc2 == nil || len(st2.Atoms) != 3 {
		t.Fatalf("explicit jsonl load failed: st=%v doc=%v err=%v", st2 != nil, doc2 != nil, err)
	}

	// Gzipped .jsonl.gz auto-detects after stripping .gz in loadInputWithFormat.
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	if _, err := gzw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	gzPath := filepath.Join(t.TempDir(), "traj.jsonl.gz")
	if err := os.WriteFile(gzPath, gzBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	gzSt, gzDoc, err := loadInputWithFormat(context.Background(), gzPath, "auto")
	if err != nil || gzDoc == nil || len(gzDoc.Frames) != 6 || len(gzSt.Atoms) != 3 {
		t.Fatalf("gzipped JSONL load failed: doc=%v err=%v", gzDoc != nil, err)
	}

	// A non-JSONL file never yields a trajectory document.
	plain, plainDoc, err := loadInputWithFormat(context.Background(), waterPath(), "auto")
	if err != nil || plainDoc != nil || plain == nil {
		t.Fatalf("XYZ load returned doc=%v err=%v", plainDoc, err)
	}
}

func TestJSONLSummaryAndMeasureFrameZero(t *testing.T) {
	var stdout bytes.Buffer
	if err := runWithWriter([]string{"-input", waterJSONLPath(), "-summary"}, &stdout); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "atoms: 3\n") || !strings.Contains(stdout.String(), "periodic: false\n") {
		t.Fatalf("unexpected JSONL summary: %q", stdout.String())
	}

	stdout.Reset()
	if err := runWithWriter([]string{"-input", waterJSONLPath(), "-summary", "-json", "-measure", "0,1"}, &stdout); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Summary *viewer.Summary `json:"summary"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil || payload.Summary == nil || payload.Summary.Atoms != 3 {
		t.Fatalf("JSONL JSON summary = %+v err=%v raw=%s", payload, err, stdout.String())
	}

	// Explicit -format jsonl works end-to-end through runWithWriter as well.
	stdout.Reset()
	if err := runWithWriter([]string{"-input", waterJSONLPath(), "-format", "jsonl", "-summary"}, &stdout); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "atoms: 3\n") {
		t.Fatalf("explicit -format jsonl summary = %q", stdout.String())
	}

	var help bytes.Buffer
	if err := runWithWriter([]string{"-h"}, &help); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(help.String(), "jsonl") || !strings.Contains(help.String(), ".jsonl") {
		t.Fatalf("help text missing jsonl documentation: %s", help.String())
	}
}

func TestShellMountsTimelineOnlyForTrajectory(t *testing.T) {
	structure, doc, err := loadInputWithFormat(context.Background(), waterJSONLPath(), "auto")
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
	controls, err := mygoview.NewControls(mygoview.ControlsOptions{Session: session, Component: component})
	if err != nil {
		t.Fatal(err)
	}
	timeline, err := mygoview.NewTimelineControls(mygoview.TimelineOptions{
		Document:  doc,
		Session:   session,
		Component: component,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer timeline.Close()

	var trajEls *shellElements
	tt := ui.NewTester(func() {
		trajEls = shellView(session, component, controls, "water_optimization.jsonl", true, timeline)
	}, 1100, 700)
	if trajEls.timeline == nil || !trajEls.timeline.Valid() {
		t.Fatal("JSONL shell did not mount timeline element")
	}
	if !tt.HasText("Frame 1 / 6") || countButtonNamed(tt, "Play") != 1 {
		t.Fatalf("JSONL timeline controls missing in shell: %v", tt.Texts())
	}
	vpRect := trajEls.viewport.Bounds()
	cpRect := trajEls.controlsPanel.Bounds()
	tlRect := trajEls.timeline.Bounds()
	if tlRect.H <= 0 || tlRect.X < cpRect.X || tlRect.X+tlRect.W > cpRect.X+cpRect.W+1 {
		t.Fatalf("timeline rect %+v not inside right controls panel %+v", tlRect, cpRect)
	}
	if vpRect.Y != 0 || vpRect.H != cpRect.H {
		t.Fatalf("viewport should fill full center height without bottom timeline: viewport=%+v panel=%+v", vpRect, cpRect)
	}
	if len(tt.Untracked()) != 0 {
		t.Fatalf("shell untracked reads: %v", tt.Untracked())
	}
	tt.Close()

	var plainEls *shellElements
	plainTT := ui.NewTester(func() {
		plainEls = shellView(session, component, controls, "water.xyz", false, nil)
	}, 1100, 700)
	defer plainTT.Close()
	if plainEls.timeline != nil {
		t.Fatal("non-JSONL shell mounted a timeline element")
	}
	if plainTT.HasText("Frame 1 / 6") || countButtonNamed(plainTT, "Play") != 0 {
		t.Fatalf("non-JSONL shell exposed timeline controls: %v", plainTT.Texts())
	}
	if countButtonNamed(plainTT, "Reset view") != 1 {
		t.Fatal("non-JSONL shell lost viewport Reset view button")
	}
}
