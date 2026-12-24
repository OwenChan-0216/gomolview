package viewer

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func newCrystalSession(t *testing.T) (*Session, *chem.Structure) {
	t.Helper()
	cell, err := chem.NewLattice(10, 12, 14, 60, 70, 80)
	if err != nil {
		t.Fatal(err)
	}
	structure := &chem.Structure{
		Epoch: 4,
		Atoms: []chem.Atom{
			{ID: 7, Element: 6, Position: chem.Vec3{1, 2, 3}},
			{ID: 9, Element: 8, Position: chem.Vec3{2, 1, 0.5}},
			{ID: 12, Element: 1, Position: chem.Vec3{0.5, 0.25, 0.75}},
		},
		Bonds: []chem.PeriodicBond{
			{ID: 1, From: 7, To: 9, Kind: chem.BondKindCovalent, Source: chem.BondSourceFile},
			{ID: 2, From: 9, To: 12, Shift: chem.CellOffset{1, 0, 0}, Kind: chem.BondKindCovalent, Source: chem.BondSourceInferred},
		},
		Cell: &cell,
	}
	session, err := NewSession(structure, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	return session, structure
}

func closeFloat(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(a))
}

func shiftedPosition(t *testing.T, cell *chem.Lattice, base chem.Vec3, off chem.CellOffset) chem.Vec3 {
	t.Helper()
	out := base
	if cell == nil {
		return out
	}
	vecs := [3]chem.Vec3{cell.A, cell.B, cell.C}
	for d := 0; d < 3; d++ {
		for k := 0; k < 3; k++ {
			out[k] += float64(off[d]) * vecs[d][k]
		}
	}
	return out
}

func TestSummaryFieldsAndJSONTags(t *testing.T) {
	session, structure := newCrystalSession(t)
	before := session.Snapshot()
	if err := session.SetSceneParams(SceneParams{Supercell: [3]int{2, 3, 0}}); err != nil {
		t.Fatal(err)
	}
	if err := session.SelectAtoms(SelectionReplace, []chem.AtomOccurrence{
		{BaseCellAtom: 7},
		{BaseCellAtom: 9, CellOffset: chem.CellOffset{1, 0, 0}},
	}); err != nil {
		t.Fatal(err)
	}
	summary := session.Summary()
	if summary.ModelEpoch != structure.Epoch || summary.Revision != session.Snapshot().Revision {
		t.Fatalf("unexpected epoch/revision in summary: %+v", summary)
	}
	if summary.Atoms != 3 || summary.Bonds != 2 || !summary.Periodic {
		t.Fatalf("unexpected counts/periodic: %+v", summary)
	}
	if summary.Representation != RepresentationBallAndStick || summary.Supercell != [3]int{2, 3, 1} || summary.Selected != 2 {
		t.Fatalf("unexpected style/supercell/selected: %+v", summary)
	}
	after := session.Snapshot()
	if before.Revision >= after.Revision {
		t.Fatal("expected setup mutations to advance revision")
	}

	encoded, err := json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"model_epoch", "revision", "atoms", "bonds", "periodic", "representation", "supercell", "selected"}
	if len(fields) != len(wantKeys) {
		t.Fatalf("got %d JSON fields, want %d: %s", len(fields), len(wantKeys), encoded)
	}
	for _, key := range wantKeys {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing JSON key %q in %s", key, encoded)
		}
	}

	water := newWaterSession(t)
	waterSummary := water.Summary()
	if waterSummary.Periodic || waterSummary.Supercell != [3]int{1, 1, 1} {
		t.Fatalf("molecular summary should default to non-periodic unit cell: %+v", waterSummary)
	}
}

func TestSummaryEffectiveSupercellRespectsPartialPeriodicity(t *testing.T) {
	cell := chem.Lattice{
		A:        chem.Vec3{10, 0, 0},
		B:        chem.Vec3{0, 10, 0},
		C:        chem.Vec3{0, 0, 10},
		Periodic: [3]bool{true, false, true},
	}
	structure := &chem.Structure{
		Atoms: []chem.Atom{{ID: 1, Element: 6, Position: chem.Vec3{1, 2, 3}}},
		Cell:  &cell,
	}
	session, err := NewSession(structure, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SetSceneParams(SceneParams{Supercell: [3]int{2, 4, 3}}); err != nil {
		t.Fatal(err)
	}
	if got := session.Summary().Supercell; got != [3]int{2, 1, 3} {
		t.Fatalf("effective supercell = %v, want [2 1 3]", got)
	}
}

func TestMeasureDistanceUsesOccurrenceOffsets(t *testing.T) {
	session, structure := newCrystalSession(t)
	before := session.Snapshot()
	a := chem.AtomOccurrence{BaseCellAtom: 7, CellOffset: chem.CellOffset{0, 0, 0}}
	b := chem.AtomOccurrence{BaseCellAtom: 9, CellOffset: chem.CellOffset{1, -1, 2}}

	got, err := session.MeasureDistance(a, b)
	if err != nil {
		t.Fatal(err)
	}
	pa := shiftedPosition(t, structure.Cell, structure.Atoms[0].Position, a.CellOffset)
	pb := shiftedPosition(t, structure.Cell, structure.Atoms[1].Position, b.CellOffset)
	dx, dy, dz := pb[0]-pa[0], pb[1]-pa[1], pb[2]-pa[2]
	want := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if !closeFloat(got, want) {
		t.Fatalf("distance = %v, want %v", got, want)
	}

	// Cross-boundary image of atom 9 at offset (1,0,0) is separated by one
	// lattice A vector minus the base separation from atom 7 at offset zero.
	crossA := chem.AtomOccurrence{BaseCellAtom: 7}
	crossB := chem.AtomOccurrence{BaseCellAtom: 9, CellOffset: chem.CellOffset{1, 0, 0}}
	cross, err := session.MeasureDistance(crossA, crossB)
	if err != nil {
		t.Fatal(err)
	}
	naiveBase, err := session.MeasureDistance(crossA, chem.AtomOccurrence{BaseCellAtom: 9})
	if err != nil {
		t.Fatal(err)
	}
	if crossFloatEq(cross, naiveBase) {
		t.Fatalf("cross-periodic distance %v ignored cell offset (base distance %v)", cross, naiveBase)
	}

	// Shifting both occurrences by the same lattice vector preserves distance.
	shift := chem.CellOffset{3, -2, 1}
	shiftA := chem.AtomOccurrence{BaseCellAtom: a.BaseCellAtom, CellOffset: addOffset(a.CellOffset, shift)}
	shiftB := chem.AtomOccurrence{BaseCellAtom: b.BaseCellAtom, CellOffset: addOffset(b.CellOffset, shift)}
	gotShifted, err := session.MeasureDistance(shiftA, shiftB)
	if err != nil {
		t.Fatal(err)
	}
	if !closeFloat(got, gotShifted) {
		t.Fatalf("translational invariance failed: %v vs %v", got, gotShifted)
	}

	after := session.Snapshot()
	if before.Revision != after.Revision || before.scene != after.scene {
		t.Fatal("MeasureDistance changed revision or scene")
	}

	unknown := chem.AtomOccurrence{BaseCellAtom: 999}
	if _, err := session.MeasureDistance(a, unknown); !errors.Is(err, ErrAtomNotFound) {
		t.Fatalf("got %v, want ErrAtomNotFound", err)
	}
}

func TestMeasureDistanceWithoutLattice(t *testing.T) {
	water := newWaterSession(t)
	a := chem.AtomOccurrence{BaseCellAtom: 0}
	b := chem.AtomOccurrence{BaseCellAtom: 1}
	d, err := water.MeasureDistance(a, b)
	if err != nil {
		t.Fatal(err)
	}
	want := math.Sqrt(0.75*0.75 + 0.58*0.58)
	if !closeFloat(d, want) {
		t.Fatalf("O-H distance = %v, want %v", d, want)
	}
	b.CellOffset = chem.CellOffset{0, 0, 1}
	if _, err := water.MeasureDistance(a, b); err == nil {
		t.Fatal("expected error for nonzero offset without lattice")
	}
}

func addOffset(a, b chem.CellOffset) chem.CellOffset {
	return chem.CellOffset{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crossFloatEq(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func assertStaleRevision(t *testing.T, err error, wantCurrent uint64) {
	t.Helper()
	if !errors.Is(err, ErrStaleRevision) {
		t.Fatalf("error = %v, want ErrStaleRevision", err)
	}
	var stale *StaleRevisionError
	if !errors.As(err, &stale) {
		t.Fatalf("error %T does not unwrap to StaleRevisionError", err)
	}
	if stale.Current != wantCurrent || stale.Expected == wantCurrent {
		t.Fatalf("stale details = %+v, want Current=%d", stale, wantCurrent)
	}
	if !strings.Contains(err.Error(), strconv.FormatUint(wantCurrent, 10)) {
		t.Fatalf("error %q does not include current revision %d", err, wantCurrent)
	}
}

func TestCASStyleAndSceneParamsAtomicity(t *testing.T) {
	session, _ := newCrystalSession(t)
	initial := session.Snapshot()

	assertStaleRevision(t, session.SetStyleIfRevision(initial.Revision+1, Style{Representation: RepresentationWireframe}), initial.Revision)
	afterStale := session.Snapshot()
	if afterStale.Revision != initial.Revision || afterStale.scene != initial.scene || afterStale.Style != initial.Style {
		t.Fatal("stale style update modified session")
	}

	if err := session.SetStyleIfRevision(initial.Revision, Style{Representation: RepresentationWireframe}); err != nil {
		t.Fatal(err)
	}
	wire := session.Snapshot()
	if wire.Revision != initial.Revision+1 || wire.Style.Representation != RepresentationWireframe || wire.scene == initial.scene {
		t.Fatalf("valid style CAS did not commit: rev %d -> %d", initial.Revision, wire.Revision)
	}
	if wire.scene.Revision != wire.Revision {
		t.Fatalf("scene revision = %d, want %d", wire.scene.Revision, wire.Revision)
	}
	if err := session.SetStyleIfRevision(wire.Revision, wire.Style); err != nil {
		t.Fatal(err)
	}
	if noop := session.Snapshot(); noop.Revision != wire.Revision || noop.scene != wire.scene {
		t.Fatal("identical style CAS rebuilt scene or bumped revision")
	}

	badStyle := wire.Style
	badStyle.AtomRadiusScale = -2
	if err := session.SetStyleIfRevision(wire.Revision, badStyle); err == nil {
		t.Fatal("expected invalid style error")
	}
	if failed := session.Snapshot(); failed.Revision != wire.Revision || failed.scene != wire.scene || failed.Style != wire.Style {
		t.Fatal("failed style compile changed session state")
	}

	beforeParams := session.Snapshot()
	if err := session.SetSceneParamsIfRevision(beforeParams.Revision+5, SceneParams{Supercell: [3]int{2, 1, 1}}); err == nil {
		t.Fatal("expected stale scene params error")
	} else {
		assertStaleRevision(t, err, beforeParams.Revision)
	}
	badParams := SceneParams{Supercell: [3]int{3, 1, 1}, HiddenAtoms: []chem.AtomOccurrence{{BaseCellAtom: 7}}}
	// Negative supercell is invalid even with matching revision.
	badParams.Supercell[1] = -1
	if err := session.SetSceneParamsIfRevision(beforeParams.Revision, badParams); err == nil {
		t.Fatal("expected negative supercell error")
	}
	if failed := session.Snapshot(); failed.Revision != beforeParams.Revision || failed.scene != beforeParams.scene {
		t.Fatal("failed scene params compile changed session")
	}

	goodParams := SceneParams{Supercell: [3]int{2, 2, 1}, HiddenAtoms: []chem.AtomOccurrence{{BaseCellAtom: 12}}}
	if err := session.SetSceneParamsIfRevision(beforeParams.Revision, goodParams); err != nil {
		t.Fatal(err)
	}
	goodParams.HiddenAtoms[0].BaseCellAtom = 999
	applied := session.Snapshot()
	if applied.Revision != beforeParams.Revision+1 {
		t.Fatalf("scene params CAS revision = %d", applied.Revision)
	}
	if err := session.SetSceneParamsIfRevision(applied.Revision, SceneParams{Supercell: [3]int{2, 2, 1}, HiddenAtoms: []chem.AtomOccurrence{{BaseCellAtom: 12}}}); err != nil {
		t.Fatal(err)
	}
	if noop := session.Snapshot(); noop.Revision != applied.Revision || noop.scene != applied.scene {
		t.Fatal("identical scene params rebuilt scene")
	}
}

func TestSelectionModesCopyAndSceneFlags(t *testing.T) {
	session, _ := newCrystalSession(t)
	if err := session.SetSceneParams(SceneParams{Supercell: [3]int{2, 1, 1}}); err != nil {
		t.Fatal(err)
	}
	atomA := chem.AtomOccurrence{BaseCellAtom: 7, CellOffset: chem.CellOffset{0, 0, 0}}
	atomB := chem.AtomOccurrence{BaseCellAtom: 9, CellOffset: chem.CellOffset{1, 0, 0}}
	atomC := chem.AtomOccurrence{BaseCellAtom: 12, CellOffset: chem.CellOffset{0, 0, 0}}

	input := []chem.AtomOccurrence{atomA, atomB, atomA}
	if err := session.SelectAtoms(SelectionReplace, input); err != nil {
		t.Fatal(err)
	}
	input[0] = atomC
	snap := session.Snapshot()
	if len(snap.Selection.Atoms) != 2 || snap.Selection.Atoms[0] != atomA || snap.Selection.Atoms[1] != atomB {
		t.Fatalf("replace selection = %+v", snap.Selection)
	}
	if !snap.Selection.HasActive || snap.Selection.Active != atomB {
		t.Fatalf("replace active = %+v", snap.Selection)
	}

	snap.Selection.Atoms[0] = atomC
	if again := session.Snapshot(); again.Selection.Atoms[0] != atomA {
		t.Fatal("Snapshot selection slice aliases session state")
	}

	if err := session.SelectAtoms(SelectionAdd, []chem.AtomOccurrence{atomB, atomC}); err != nil {
		t.Fatal(err)
	}
	if got := session.Snapshot().Selection.Atoms; !slices.Equal(got, []chem.AtomOccurrence{atomA, atomB, atomC}) {
		t.Fatalf("add selection = %+v", got)
	}

	if err := session.SelectAtoms(SelectionToggle, []chem.AtomOccurrence{atomB, atomC, atomB}); err != nil {
		t.Fatal(err)
	}
	toggled := session.Snapshot().Selection
	// atomB and atomC are both selected, and duplicate input atoms toggle once.
	if !slices.Equal(toggled.Atoms, []chem.AtomOccurrence{atomA}) {
		t.Fatalf("toggle selection = %+v", toggled.Atoms)
	}
	if err := session.SelectAtoms(SelectionToggle, []chem.AtomOccurrence{atomB, atomC}); err != nil {
		t.Fatal(err)
	}
	if got := session.Snapshot().Selection.Atoms; !slices.Equal(got, []chem.AtomOccurrence{atomA, atomB, atomC}) {
		t.Fatalf("toggle back selection = %+v", got)
	}
	assertSceneSelectionFlags(t, session.Snapshot())

	beforeInvalid := session.Snapshot()
	if err := session.SelectAtoms(SelectionMode(99), []chem.AtomOccurrence{atomA}); !errors.Is(err, ErrInvalidSelectionMode) {
		t.Fatalf("got %v, want ErrInvalidSelectionMode", err)
	}
	if after := session.Snapshot(); after.Revision != beforeInvalid.Revision || after.scene != beforeInvalid.scene {
		t.Fatal("invalid mode modified session")
	}

	session.ClearSelection()
	cleared := session.Snapshot()
	if len(cleared.Selection.Atoms) != 0 || cleared.Selection.HasActive {
		t.Fatalf("clear selection = %+v", cleared.Selection)
	}
	assertSceneSelectionFlags(t, cleared)
}

func TestSetSelectionCopiesInputAndSkipsUnchangedScene(t *testing.T) {
	session := newWaterSession(t)
	atoms := []chem.AtomOccurrence{{BaseCellAtom: 0}, {BaseCellAtom: 1}}
	selection := Selection{Atoms: atoms, Active: atoms[0], HasActive: true}
	session.SetSelection(selection)
	atoms[0] = chem.AtomOccurrence{BaseCellAtom: 99}
	if got := session.Snapshot().Selection.Atoms[0]; got.BaseCellAtom != 0 {
		t.Fatal("SetSelection did not copy input slice")
	}

	before := session.Snapshot()
	rev := before.Revision
	// Only Active changes: selection changes and revision advances, scene flags stay valid.
	session.SetSelection(Selection{Atoms: before.Selection.Atoms, Active: chem.AtomOccurrence{BaseCellAtom: 1}, HasActive: true})
	activeOnly := session.Snapshot()
	if activeOnly.Revision != rev+1 || activeOnly.scene != before.scene {
		t.Fatalf("active-only change rev=%d sceneReused=%v", activeOnly.Revision, activeOnly.scene == before.scene)
	}

	// Identical selection is a no-op.
	session.SetSelection(activeOnly.Selection)
	if noop := session.Snapshot(); noop.Revision != activeOnly.Revision || noop.scene != activeOnly.scene {
		t.Fatal("no-op SetSelection changed revision or scene")
	}

	// Selection atoms change rebuilds scene flags.
	session.SetSelectionIfRevision(activeOnly.Revision, Selection{Atoms: []chem.AtomOccurrence{{BaseCellAtom: 2}}})
	changed := session.Snapshot()
	if changed.Revision != activeOnly.Revision+1 || changed.scene == activeOnly.scene {
		t.Fatal("atom selection change did not rebuild scene")
	}
	assertSceneSelectionFlags(t, changed)
}

func assertSceneSelectionFlags(t *testing.T, snap Snapshot) {
	t.Helper()
	want := occurrenceSet(snap.Selection.Atoms)
	for _, sphere := range snap.scene.Spheres {
		target := snap.scene.Picks[sphere.PickID]
		_, expected := want[target.Atom]
		hasFlag := sphere.Flags&scene.FlagSelected != 0
		if hasFlag != expected {
			t.Fatalf("sphere atom %+v FlagSelected=%v, want %v", target.Atom, hasFlag, expected)
		}
	}
}

func TestCASSelectionRevisionLinearizableUnderConcurrency(t *testing.T) {
	session, _ := newCrystalSession(t)
	initial := session.Snapshot().Revision
	var successes atomic.Uint64
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			expected := initial
			for attempt := 0; attempt < 50; attempt++ {
				occ := chem.AtomOccurrence{
					BaseCellAtom: 7,
					CellOffset:   chem.CellOffset{int32(worker), int32(attempt), 0},
				}
				err := session.SetSelectionIfRevision(expected, Selection{Atoms: []chem.AtomOccurrence{occ}})
				if err == nil {
					successes.Add(1)
					expected++
					continue
				}
				if !errors.Is(err, ErrStaleRevision) {
					t.Errorf("unexpected CAS error: %v", err)
					return
				}
				expected = session.Snapshot().Revision
				_ = session.Summary()
			}
		}(g)
	}
	wg.Wait()
	if got := session.Snapshot().Revision; got != initial+successes.Load() {
		t.Fatalf("final revision %d != initial %d + successes %d", got, initial, successes.Load())
	}
}

func TestSceneRebuildRules(t *testing.T) {
	session, _ := newCrystalSession(t)
	base := session.Snapshot()
	_ = session.Summary()
	_, _ = session.MeasureDistance(chem.AtomOccurrence{BaseCellAtom: 7}, chem.AtomOccurrence{BaseCellAtom: 9})
	if got := session.Snapshot(); got.scene != base.scene || got.Revision != base.Revision {
		t.Fatal("read-only queries rebuilt scene")
	}

	cam := base.Camera
	cam.Eye[2] += 2
	session.SetCamera(cam)
	afterCam := session.Snapshot()
	if afterCam.scene != base.scene || afterCam.Revision != base.Revision+1 {
		t.Fatal("camera move rebuilt scene or failed to advance revision")
	}

	session.SetStyle(afterCam.Style)
	if same := session.Snapshot(); same.scene != afterCam.scene || same.Revision != afterCam.Revision {
		t.Fatal("no-op SetStyle rebuilt scene")
	}

	// Active-only changes update selection without touching scene flags.
	nextSelection := afterCam.Selection
	nextSelection.Active = chem.AtomOccurrence{BaseCellAtom: 9}
	nextSelection.HasActive = true
	if err := session.SetSelectionIfRevision(afterCam.Revision, nextSelection); err != nil {
		t.Fatal(err)
	}
	if activeOnly := session.Snapshot(); activeOnly.scene != afterCam.scene || activeOnly.Revision != afterCam.Revision+1 {
		t.Fatal("active-only selection change rebuilt scene or skipped revision")
	}
}

func TestSetStructureAndEpochGuard(t *testing.T) {
	session, first := newCrystalSession(t)
	if err := session.SelectAtoms(SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 7}}); err != nil {
		t.Fatal(err)
	}
	initial := session.Snapshot()

	second := &chem.Structure{
		Epoch: first.Epoch, // Same source epoch value must still yield a fresh session epoch.
		Atoms: []chem.Atom{
			{ID: 100, Element: 7, Position: chem.Vec3{0, 0, 0}},
			{ID: 200, Element: 7, Position: chem.Vec3{3, 0, 0}},
		},
	}
	staleEpoch := session.Snapshot().ModelEpoch
	if err := session.SetStructureIfEpoch(staleEpoch+10, second); !errors.Is(err, ErrStaleEpoch) {
		t.Fatalf("got %v, want ErrStaleEpoch", err)
	} else if !strings.Contains(err.Error(), strconv.FormatUint(uint64(session.Snapshot().ModelEpoch), 10)) {
		t.Fatalf("error %q missing current epoch", err)
	}
	if got := session.Snapshot(); got.ModelEpoch != initial.ModelEpoch || got.Revision != initial.Revision {
		t.Fatal("failed epoch CAS changed session")
	}

	if err := session.SetStructureIfEpoch(staleEpoch, second); err != nil {
		t.Fatal(err)
	}
	loaded := session.Snapshot()
	if loaded.ModelEpoch == initial.ModelEpoch || loaded.Revision != initial.Revision+1 {
		t.Fatalf("SetStructure did not advance epoch/revision: %+v", loaded)
	}
	if len(loaded.Selection.Atoms) != 0 || loaded.scene != session.Snapshot().scene {
		t.Fatal("expected empty selection after structure load")
	}
	if sum := session.Summary(); sum.Atoms != 2 || sum.ModelEpoch != loaded.ModelEpoch {
		t.Fatalf("summary after SetStructure = %+v", sum)
	}
	if _, err := session.MeasureDistance(chem.AtomOccurrence{BaseCellAtom: 7}, chem.AtomOccurrence{BaseCellAtom: 100}); !errors.Is(err, ErrAtomNotFound) {
		t.Fatalf("old atom ID should not exist after replacement: %v", err)
	}

	third := &chem.Structure{
		Epoch: 99,
		Atoms: []chem.Atom{{ID: 5, Element: 6}, {ID: 5, Element: 8}},
	}
	beforeBad := session.Snapshot()
	beforeStructure := session.Structure()
	if err := session.SetStructure(third); err == nil {
		t.Fatal("expected compile failure for duplicate atom IDs")
	}
	if after := session.Snapshot(); session.Structure() != beforeStructure || after.Revision != beforeBad.Revision ||
		after.ModelEpoch != beforeBad.ModelEpoch || after.scene != beforeBad.scene {
		t.Fatal("failed SetStructure mutated session")
	}
	if err := session.SetStructure(nil); !errors.Is(err, ErrNilStructure) {
		t.Fatalf("got %v, want ErrNilStructure", err)
	}
}
