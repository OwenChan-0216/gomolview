package viewer

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func trajectorySession(t *testing.T) (*Session, *chem.Structure) {
	t.Helper()
	st := &chem.Structure{
		Epoch: 7,
		Atoms: []chem.Atom{
			{ID: 3, SourceSite: 0, Element: chem.ElementO, Label: "O", Position: chem.Vec3{0, 0, 0}},
			{ID: 5, SourceSite: 1, Element: chem.ElementH, Label: "H1", Position: chem.Vec3{0.96, 0, 0}},
			{ID: 9, SourceSite: 2, Element: chem.ElementH, Label: "H2", Position: chem.Vec3{-0.2, 0.94, 0}},
		},
		Bonds: []chem.PeriodicBond{
			{ID: 1, From: 3, To: 5, Kind: chem.BondKindCovalent, Source: chem.BondSourceInferred},
		},
	}
	s, err := NewSession(st, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	return s, st
}

func cloneForFrame(t *testing.T, st *chem.Structure) *chem.Structure {
	t.Helper()
	c := *st
	c.Atoms = slices.Clone(st.Atoms)
	c.Bonds = slices.Clone(st.Bonds)
	return &c
}

func countPickZeroLines(s Snapshot) int {
	n := 0
	for _, ln := range s.scene.Lines {
		if ln.PickID == 0 && ln.Color[0] > 0.9 && ln.Color[2] > 0.5 && ln.Color[1] < 0.2 {
			n++
		}
	}
	return n
}

func TestSetTrajectoryFramePreservesSessionStateAndAtomicity(t *testing.T) {
	s, first := trajectorySession(t)
	cam := s.Snapshot().Camera
	cam.Target = Vec3{0.1, 0.2, 0.3}
	s.SetCamera(cam)
	s.SetStyle(Style{Representation: RepresentationWireframe, AtomRadiusScale: 1.2, BondRadius: 0.1})
	if err := s.SetSceneParams(SceneParams{MaxCellInstances: 1234}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: 5, Vector: Vec3{0.5, 0.2, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSelectionIfRevision(s.Snapshot().Revision, Selection{
		Atoms:     []chem.AtomOccurrence{{BaseCellAtom: 5}, {BaseCellAtom: 9}},
		Active:    chem.AtomOccurrence{BaseCellAtom: 9},
		HasActive: true,
	}); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot()
	arrowCount := countPickZeroLines(before)
	if arrowCount != 3 {
		t.Fatalf("setup arrow segments = %d, want 3", arrowCount)
	}

	next := cloneForFrame(t, first)
	next.Atoms[1].Position = chem.Vec3{1.1, 0.05, -0.02}
	if err := s.SetTrajectoryFrame(next); err != nil {
		t.Fatalf("SetTrajectoryFrame: %v", err)
	}
	after := s.Snapshot()
	if after.ModelEpoch != before.ModelEpoch || after.Revision != before.Revision+1 {
		t.Fatalf("epoch/revision = %d/%d, want %d/%d", after.ModelEpoch, after.Revision, before.ModelEpoch, before.Revision+1)
	}
	if s.Structure() != next {
		t.Fatal("session did not switch to new structure pointer")
	}
	if first.Atoms[1].Position != (chem.Vec3{0.96, 0, 0}) {
		t.Fatal("original structure was mutated in place")
	}
	if !slices.Equal(after.Selection.Atoms, before.Selection.Atoms) || after.Selection.Active != before.Selection.Active {
		t.Fatalf("selection not preserved: %+v vs %+v", after.Selection, before.Selection)
	}
	if after.Camera != before.Camera || after.Style != before.Style {
		t.Fatal("camera or style changed on frame switch")
	}
	if s.sceneParams.MaxCellInstances != 1234 {
		t.Fatal("scene params changed on frame switch")
	}
	if got := countPickZeroLines(after); got != arrowCount {
		t.Fatalf("displacement overlay lost on frame switch: got %d want %d", got, arrowCount)
	}
	if after.scene == before.scene || after.scene.Lines[0].End == before.scene.Lines[0].End {
		t.Fatal("scene was not rebuilt with new atom positions")
	}

	mismatches := []struct {
		name string
		mut  func(*chem.Structure)
	}{
		{"epoch", func(c *chem.Structure) { c.Epoch++ }},
		{"id", func(c *chem.Structure) { c.Atoms[0].ID = 99 }},
		{"element", func(c *chem.Structure) { c.Atoms[0].Element = chem.ElementN }},
		{"order", func(c *chem.Structure) { c.Atoms[0], c.Atoms[1] = c.Atoms[1], c.Atoms[0] }},
		{"count", func(c *chem.Structure) { c.Atoms = c.Atoms[:2] }},
		{"source site", func(c *chem.Structure) { c.Atoms[2].SourceSite = 7 }},
		{"nan position", func(c *chem.Structure) { c.Atoms[2].Position[0] = math.NaN() }},
		{"bad bond", func(c *chem.Structure) {
			c.Bonds = append(c.Bonds, chem.PeriodicBond{ID: 99, From: 3, To: 999})
		}},
	}
	for _, mc := range mismatches {
		t.Run(mc.name, func(t *testing.T) {
			bad := cloneForFrame(t, next)
			mc.mut(bad)
			beforeBad := s.Snapshot()
			beforeStruct := s.Structure()
			if err := s.SetTrajectoryFrame(bad); err == nil {
				t.Fatal("expected SetTrajectoryFrame error")
			}
			afterBad := s.Snapshot()
			if s.Structure() != beforeStruct || afterBad.Revision != beforeBad.Revision ||
				afterBad.scene != beforeBad.scene || afterBad.ModelEpoch != beforeBad.ModelEpoch ||
				!slices.Equal(afterBad.Selection.Atoms, beforeBad.Selection.Atoms) {
				t.Fatal("failed SetTrajectoryFrame mutated session state")
			}
		})
	}
	if err := s.SetTrajectoryFrame(nil); !errors.Is(err, ErrNilStructure) {
		t.Fatalf("nil structure error = %v, want ErrNilStructure", err)
	}
}

func TestSetVibrationVectorsLifecycleAndPickIsolation(t *testing.T) {
	s, first := trajectorySession(t)
	if err := s.SetVibrationVectors([]AtomDisplacement{
		{Atom: 3, Vector: Vec3{0.8, 0.3, 0}},
		{Atom: 9, Vector: Vec3{0, 0, 0}},
	}); err != nil {
		t.Fatal(err)
	}
	initial := s.Snapshot()
	if got := countPickZeroLines(initial); got != 3 {
		t.Fatalf("arrow lines = %d, want 3 (zero vector skipped)", got)
	}
	// Picks table is unchanged because arrows carry PickID zero.
	plain, err := scene.Compile(first, scene.Params{})
	if err != nil {
		t.Fatal(err)
	}
	if len(initial.scene.Picks) != len(plain.Picks) {
		t.Fatalf("Picks count changed by overlay: %d vs %d", len(initial.scene.Picks), len(plain.Picks))
	}

	// Overlay survives style, scene params, selection and SetTrajectoryFrame recompiles.
	if err := s.SetStyleIfRevision(initial.Revision, Style{Representation: RepresentationBallAndStick}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSceneParams(SceneParams{MaxCellInstances: 500}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSelectionIfRevision(s.Snapshot().Revision, Selection{Atoms: []chem.AtomOccurrence{{BaseCellAtom: 3}}}); err != nil {
		t.Fatal(err)
	}
	moved := cloneForFrame(t, first)
	moved.Atoms[0].Position[0] += 0.05
	if err := s.SetTrajectoryFrame(moved); err != nil {
		t.Fatal(err)
	}
	if got := countPickZeroLines(s.Snapshot()); got != 3 {
		t.Fatalf("overlay lost after recompilations: %d lines", got)
	}

	// Failed updates are atomic.
	badInputs := [][]AtomDisplacement{
		{{Atom: 999, Vector: Vec3{1, 0, 0}}},
		{{Atom: 3, Vector: Vec3{1, 0, 0}}, {Atom: 3, Vector: Vec3{0, 1, 0}}},
		{{Atom: 3, Vector: Vec3{float32(math.NaN()), 0, 0}}},
		{{Atom: 3, Vector: Vec3{float32(math.Inf(1)), 0, 0}}},
		{{Atom: 3, Vector: Vec3{2e6, 0, 0}}},
		{{Atom: 3, Vector: Vec3{1, 0, 0}}, {Atom: 5, Vector: Vec3{1, 0, 0}}, {Atom: 9, Vector: Vec3{1, 0, 0}}, {Atom: 3, Vector: Vec3{1, 0, 0}}},
	}
	for i, vectors := range badInputs {
		before := s.Snapshot()
		if err := s.SetVibrationVectors(vectors); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
		after := s.Snapshot()
		if after.Revision != before.Revision || after.scene != before.scene {
			t.Fatalf("case %d: failed update mutated session", i)
		}
	}

	// Render and pick: arrows never produce atom/bond picks or bogus targets.
	renderer := NewRenderer()
	dst := image.NewRGBA(image.Rect(0, 0, 80, 80))
	opts := RenderOptions{Scale: 1, Background: [4]float32{0, 0, 0, 1}}
	snap := s.Snapshot()
	if err := renderer.Render(context.Background(), dst, snap, opts); err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 80; y += 3 {
		for x := 0; x < 80; x += 3 {
			res, hit, err := renderer.Pick(context.Background(), snap, 80, 80, x, y, opts)
			if err != nil {
				t.Fatal(err)
			}
			if hit && res.Kind != PickAtom && res.Kind != PickBond {
				t.Fatalf("unexpected pick kind from arrow: %+v", res)
			}
		}
	}

	// SetStructure clears the overlay; nil also clears it.
	if err := s.SetVibrationVectors(nil); err != nil {
		t.Fatal(err)
	}
	if got := countPickZeroLines(s.Snapshot()); got != 0 {
		t.Fatalf("nil vectors did not clear overlay: %d lines", got)
	}
	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: 3, Vector: Vec3{1, 0, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStructure(first); err != nil {
		t.Fatal(err)
	}
	if got := countPickZeroLines(s.Snapshot()); got != 0 {
		t.Fatalf("SetStructure did not clear overlay: %d lines", got)
	}
}

func TestFitCameraIncludesDisplacementLines(t *testing.T) {
	s, _ := trajectorySession(t)
	beforeHeight := s.Snapshot().Camera.OrthoHeight
	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: 3, Vector: Vec3{20, 0, 0}}}); err != nil {
		t.Fatal(err)
	}
	s.FitCamera()
	afterHeight := s.Snapshot().Camera.OrthoHeight
	if afterHeight <= beforeHeight*2 {
		t.Fatalf("FitCamera did not include long displacement arrow: before=%v after=%v", beforeHeight, afterHeight)
	}
}
