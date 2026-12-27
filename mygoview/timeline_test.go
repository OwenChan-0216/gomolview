package mygoview

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const testTimelineViewportHeight = 240

type timelineFixture struct {
	doc       *trajectory.Document
	session   *viewer.Session
	component *Component
	timeline  *TimelineControls
	renderer  *fakeRenderer
	tester    *ui.Tester
	presenter *presenter
}

func waterTrajectoryJSONLPath() string {
	return filepath.Join("..", "testdata", "trajectory", "water_optimization.jsonl")
}

func loadWaterTrajectoryDoc(t *testing.T) *trajectory.Document {
	t.Helper()
	f, err := os.Open(waterTrajectoryJSONLPath())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := trajectory.Parse(context.Background(), f, trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func newTimelineFixture(t *testing.T, doc *trajectory.Document) *timelineFixture {
	t.Helper()
	st0, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	bonds, err := chem.InferBonds(context.Background(), st0, chem.DefaultLimits(), chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	st0.Bonds = bonds
	s, err := viewer.NewSession(st0, viewer.Camera{}, viewer.Style{
		Representation:  viewer.RepresentationBallAndStick,
		AtomRadiusScale: 1,
		BondRadius:      0.2,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.FitCamera()

	r := newFakeRenderer(false, true)
	comp, err := New(Options{Session: s, Renderer: r})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(comp.Close)

	tl, err := NewTimelineControls(TimelineOptions{Document: doc, Session: s, Component: comp})
	if err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			comp.View().Style(style.Height(testTimelineViewportHeight), style.Shrink(0))
			tl.View()
		})
	}, 640, 900)
	t.Cleanup(tt.Close)
	p := onlyPresenter(t, comp)
	settleLatest(t, tt, p)

	return &timelineFixture{
		doc:       doc,
		session:   s,
		component: comp,
		timeline:  tl,
		renderer:  r,
		tester:    tt,
		presenter: p,
	}
}

func assertTimelineCleanSignals(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) != 0 {
		t.Fatalf("static effects/watch: %v", se)
	}
}

func assertSessionVectorsMatch(t *testing.T, s *viewer.Session, want []viewer.AtomDisplacement) {
	t.Helper()
	rev := s.Snapshot().Revision
	if err := s.SetVibrationVectors(want); err != nil {
		t.Fatalf("probe SetVibrationVectors: %v", err)
	}
	if got := s.Snapshot().Revision; got != rev {
		t.Fatalf("vibration overlay mismatch: idempotent SetVibrationVectors changed revision %d -> %d", rev, got)
	}
}

func accessControlDisabled(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) bool {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("control role=%v name=%q not found in access tree", role, name)
	}
	return info.Disabled
}

func TestNewTimelineControlsValidation(t *testing.T) {
	doc := loadWaterTrajectoryDoc(t)
	st, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := viewer.NewSession(st, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	comp, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer comp.Close()

	if got, err := NewTimelineControls(TimelineOptions{Document: nil, Session: s, Component: comp}); got != nil || !errors.Is(err, ErrNilDocument) {
		t.Fatalf("nil doc = (%v, %v), want ErrNilDocument", got, err)
	}
	if got, err := NewTimelineControls(TimelineOptions{Document: doc, Session: nil, Component: comp}); got != nil || !errors.Is(err, ErrNilSession) {
		t.Fatalf("nil session = (%v, %v), want ErrNilSession", got, err)
	}
	if got, err := NewTimelineControls(TimelineOptions{Document: doc, Session: s, Component: nil}); got != nil || !errors.Is(err, ErrNilComponent) {
		t.Fatalf("nil component = (%v, %v), want ErrNilComponent", got, err)
	}
	if got, err := NewTimelineControls(TimelineOptions{Document: &trajectory.Document{}, Session: s, Component: comp}); got != nil || !errors.Is(err, ErrEmptyTrajectory) {
		t.Fatalf("empty doc = (%v, %v), want ErrEmptyTrajectory", got, err)
	}
}

func TestTimelineStepSliderPrevNextAndPreservation(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	s := f.session
	tl := f.timeline

	camCustom := orbitCamera(s.Snapshot().Camera, 65, -25)
	s.SetCamera(camCustom)
	if err := s.SetStyleIfRevision(s.Snapshot().Revision, viewer.Style{
		Representation:  viewer.RepresentationWireframe,
		AtomRadiusScale: 1.1,
		BondRadius:      0.2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}); err != nil {
		t.Fatal(err)
	}
	epochBefore := s.Snapshot().ModelEpoch
	camBefore := s.Snapshot().Camera
	styleBefore := s.Snapshot().Style

	assertPreserved := func(stage string) {
		t.Helper()
		snap := s.Snapshot()
		if snap.Camera != camBefore || snap.Style != styleBefore || snap.ModelEpoch != epochBefore {
			t.Fatalf("%s changed camera/style/epoch: cam=%v style=%v epoch=%d", stage, snap.Camera, snap.Style, snap.ModelEpoch)
		}
		if len(snap.Selection.Atoms) != 2 || snap.Selection.Atoms[0].BaseCellAtom != 1 || snap.Selection.Atoms[1].BaseCellAtom != 2 {
			t.Fatalf("%s changed selection: %+v", stage, snap.Selection)
		}
	}

	if !tt.HasExactText("Frame 1 / 6") {
		t.Fatalf("initial frame label missing: %v", tt.Texts())
	}
	if !accessControlDisabled(t, tt, ui.RoleButton, "Prev") || accessControlDisabled(t, tt, ui.RoleButton, "Next") {
		t.Fatal("initial Prev/Next disabled states wrong")
	}

	rendersBefore := f.renderer.count()
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasExactText("Frame 2 / 6") || tl.currentFrame() != 1 {
		t.Fatalf("after Next: frame=%d texts=%v", tl.currentFrame(), tt.Texts())
	}
	if !tt.HasText("Step 1") || !tt.HasText("Converged: false") {
		t.Fatalf("frame metadata missing after Next: %v", tt.Texts())
	}
	assertPreserved("Next")

	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Prev"); err != nil {
		t.Fatal(err)
	}
	if tl.currentFrame() != 1 || !tt.HasExactText("Frame 2 / 6") {
		t.Fatalf("after Next,Next,Prev frame = %d", tl.currentFrame())
	}

	// Direct click on the slider track jumps straight to the clicked integer index.
	sr, ok := tt.Find("Frame")
	if !ok || sr.W <= 20 {
		t.Fatalf("slider box = %+v ok=%v", sr, ok)
	}
	const targetIdx = 4
	targetX := sr.X + 10 + (sr.W-20)*float32(targetIdx)/5.0
	tt.ClickAt(ui.Point{X: targetX, Y: sr.Y + sr.H/2})
	if tl.currentFrame() != targetIdx || !tt.HasExactText("Frame 5 / 6") {
		t.Fatalf("slider track click jumped to frame %d (pos=%v), want %d", tl.currentFrame(), tl.framePos.Peek(), targetIdx)
	}
	assertPreserved("slider click")

	// Keyboard Home/End on the focused slider also jump and update the session.
	if err := tt.Focus("Frame"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	if tl.currentFrame() != 0 || !tt.HasExactText("Frame 1 / 6") {
		t.Fatalf("Home on slider: frame = %d", tl.currentFrame())
	}
	tt.Key(0, ui.KeyEnd)
	if tl.currentFrame() != 5 || !tt.HasExactText("Frame 6 / 6") || accessControlDisabled(t, tt, ui.RoleButton, "Next") != true {
		t.Fatalf("End on slider: frame = %d Next disabled=%v", tl.currentFrame(), accessControlDisabled(t, tt, ui.RoleButton, "Next"))
	}
	assertPreserved("slider keys")

	if f.renderer.count() <= rendersBefore {
		t.Fatal("frame changes did not schedule component renders via Invalidate")
	}
	assertTimelineCleanSignals(t, tt)
}

func TestTimelinePlayPauseAndRestartFromLastFrame(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	tl := f.timeline

	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if !tl.playing.Peek() || !tt.HasExactText("Pause") || tl.playCancel == nil {
		t.Fatalf("Play did not start timer: playing=%v", tl.playing.Peek())
	}

	// Advance through three 150 ms steps: frame index should be 3.
	tt.Advance(3 * timelineFrameInterval)
	if tl.currentFrame() != 3 || !tl.playing.Peek() {
		t.Fatalf("after 3 steps frame = %d playing=%v, want 3 and true", tl.currentFrame(), tl.playing.Peek())
	}

	// Pause via the Pause button and verify timers stop advancing frames.
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if tl.playing.Peek() || tl.playCancel != nil {
		t.Fatal("Pause left playback active")
	}
	tt.Advance(time.Second)
	if tl.currentFrame() != 3 {
		t.Fatalf("frame advanced after Pause: %d", tl.currentFrame())
	}

	// Resume from frame 3 and play continuously to the last frame, which stops.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * timelineFrameInterval)
	if tl.currentFrame() != 5 || tl.playing.Peek() || tl.playCancel != nil {
		t.Fatalf("play to end: frame=%d playing=%v, want frame=5 playing=false", tl.currentFrame(), tl.playing.Peek())
	}
	if !tt.HasExactText("Play") || !tt.HasExactText("Frame 6 / 6") {
		t.Fatalf("end state labels wrong: %v", tt.Texts())
	}
	tt.Advance(time.Second)
	if tl.currentFrame() != 5 {
		t.Fatal("playback did not stay stopped at last frame")
	}

	// Pressing Play again on the last frame restarts from frame 0.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if !tl.playing.Peek() || tl.currentFrame() != 0 {
		t.Fatalf("restart from last frame: frame=%d playing=%v", tl.currentFrame(), tl.playing.Peek())
	}

	// Dragging the slider while playing cancels the frame timer and keeps the drop frame.
	sr, ok := tt.Find("Frame")
	if !ok {
		t.Fatal("slider not found")
	}
	fromX := sr.X + 10
	toX := sr.X + 10 + (sr.W-20)*(3.0/5.0)
	tt.Drag(ui.Point{X: fromX, Y: sr.Y + sr.H/2}, ui.Point{X: toX, Y: sr.Y + sr.H/2})
	if tl.playing.Peek() || tl.playCancel != nil {
		t.Fatal("slider drag did not cancel playback timer")
	}
	stoppedAt := tl.currentFrame()
	if stoppedAt == 0 {
		t.Fatalf("slider drag did not jump away from 0: %d", stoppedAt)
	}
	tt.Advance(2 * time.Second)
	if tl.currentFrame() != stoppedAt {
		t.Fatalf("frame advanced after drag cancellation: was %d now %d", stoppedAt, tl.currentFrame())
	}
	assertTimelineCleanSignals(t, tt)
}

func TestTimelineVibrationModesArrowsAndOscillation(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	tl := f.timeline
	s := f.session

	// Only kind=vibration modes are listed (water has 3 vibration and 6 rigid modes).
	if len(tl.modes) != 3 {
		t.Fatalf("filtered modes = %d, want 3 vibration modes", len(tl.modes))
	}
	camBefore := s.Snapshot().Camera
	st := viewer.Style{Representation: viewer.RepresentationSpaceFilling, AtomRadiusScale: 0.9, BondRadius: 0.2}
	if err := s.SetStyleIfRevision(s.Snapshot().Revision, st); err != nil {
		t.Fatal(err)
	}
	if err := s.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 0}}); err != nil {
		t.Fatal(err)
	}
	epochBefore := s.Snapshot().ModelEpoch

	// Start optimization playback, then selecting a mode must stop it and jump to reference frame.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mode 7 — 1539.6 cm^-1") || tt.HasText("Mode 1 —") {
		t.Fatalf("mode dropdown options wrong (rigid leaked or vibration missing): %v", tt.Texts())
	}
	modeLabel := "Mode 7 — 1539.6 cm^-1"
	if err := tt.Click(modeLabel); err != nil {
		t.Fatal(err)
	}
	if tl.playing.Peek() || tl.playCancel != nil {
		t.Fatal("mode selection did not stop optimization playback")
	}
	if tl.currentFrame() != tl.refFrame || tl.refFrame != 5 || !tt.HasExactText("Frame 6 / 6") {
		t.Fatalf("mode selection did not jump to reference frame: frame=%d ref=%d", tl.currentFrame(), tl.refFrame)
	}
	if !tt.HasText("IR intensity: 133.2 km/mol") || !tt.HasText("Reduced mass: 1.085 amu") {
		t.Fatalf("mode IR/reduced mass details missing: %v", tt.Texts())
	}
	assertSessionVectorsMatch(t, s, tl.modes[0].vectors)
	if len(tl.modes[0].vectors) == 0 {
		t.Fatal("selected mode produced no arrows")
	}

	// Switching to another vibration mode replaces arrows cleanly.
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode 8 — 3642.6 cm^-1"); err != nil {
		t.Fatal(err)
	}
	assertSessionVectorsMatch(t, s, tl.modes[1].vectors)

	// Back to first mode and start oscillation.
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(modeLabel); err != nil {
		t.Fatal(err)
	}
	eqSt, err := f.doc.Structure(tl.refFrame)
	if err != nil {
		t.Fatal(err)
	}

	if err := tt.Click("Vibrate"); err != nil {
		t.Fatal(err)
	}
	if !tl.vibrating.Peek() || tl.vibCancel == nil {
		t.Fatal("Vibrate did not start vibration timer")
	}
	// Frame slider and Play must be disabled while vibration oscillates, while
	// Mode select stays enabled so the user can switch or clear modes.
	if !accessControlDisabled(t, tt, ui.RoleSlider, "Frame") || !accessControlDisabled(t, tt, ui.RoleButton, "Play") {
		t.Fatal("vibration did not disable frame slider/Play")
	}
	if accessControlDisabled(t, tt, ui.RolePopUpButton, "Mode") {
		t.Fatal("Mode select unexpectedly disabled during vibration")
	}

	// Advance past one tick and check positions oscillated away from equilibrium on both sides.
	tt.Advance(2 * vibrationTickInterval)
	pos1 := s.Structure().Atoms[1].Position
	if !positionsDiffer(pos1, eqSt.Atoms[1].Position, 1e-4) {
		t.Fatalf("first vibration tick did not move atom: %+v vs %+v", pos1, eqSt.Atoms[1].Position)
	}
	// Advance roughly half a cycle to reach opposite sign of displacement.
	tt.Advance(9 * vibrationTickInterval)
	pos2 := s.Structure().Atoms[1].Position
	d1 := pos1[1] - eqSt.Atoms[1].Position[1]
	d2 := pos2[1] - eqSt.Atoms[1].Position[1]
	if math.Abs(d1) < 1e-4 || d1*d2 >= 0 {
		t.Fatalf("expected sinusoidal motion on both sides of equilibrium: d1=%v d2=%v", d1, d2)
	}
	// Visual excursion magnitude stays in the intended ~0.2-0.3 Angstrom envelope.
	maxExcursion := 0.0
	for i := range eqSt.Atoms {
		dx := s.Structure().Atoms[i].Position[0] - eqSt.Atoms[i].Position[0]
		dy := s.Structure().Atoms[i].Position[1] - eqSt.Atoms[i].Position[1]
		dz := s.Structure().Atoms[i].Position[2] - eqSt.Atoms[i].Position[2]
		maxExcursion = math.Max(maxExcursion, math.Sqrt(dx*dx+dy*dy+dz*dz))
	}
	if maxExcursion <= 0 || maxExcursion > vibrationVisualAmplitude*1.05 {
		t.Fatalf("visual excursion = %v, want within (0, %v]", maxExcursion, vibrationVisualAmplitude)
	}

	// Vibration frame updates preserve camera/style/selection/epoch.
	snap := s.Snapshot()
	if snap.Camera != camBefore || snap.Style != st || snap.ModelEpoch != epochBefore ||
		len(snap.Selection.Atoms) != 1 || snap.Selection.Atoms[0].BaseCellAtom != 0 {
		t.Fatalf("vibration changed camera/style/selection/epoch: %+v", snap)
	}

	// Stop restores equilibrium geometry at reference frame.
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	if tl.vibrating.Peek() || tl.vibCancel != nil {
		t.Fatal("Stop left vibration timer active")
	}
	if tl.displaced {
		t.Fatal("Stop left displaced flag set")
	}
	for i, a := range s.Structure().Atoms {
		if positionsDiffer(a.Position, eqSt.Atoms[i].Position, 1e-12) {
			t.Fatalf("Stop did not restore equilibrium position for atom %d: %+v vs %+v", i, a.Position, eqSt.Atoms[i].Position)
		}
	}

	// None option clears arrows.
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("None"); err != nil {
		t.Fatal(err)
	}
	assertSessionVectorsMatch(t, s, nil)
	if tt.HasText("IR intensity: 133.2") {
		t.Fatal("mode details still visible after choosing None")
	}

	// Switching mode during vibration cancels the vibration timer.
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(modeLabel); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Vibrate"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * vibrationTickInterval)
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode 9 — 3650.9 cm^-1"); err != nil {
		t.Fatal(err)
	}
	if tl.vibrating.Peek() || tl.vibCancel != nil {
		t.Fatal("switching mode during vibration did not cancel vibration timer")
	}
	tt.Advance(time.Second)

	// Once vibration oscillation is off, moving the frame slider exits mode preview and clears arrows.
	if err := tt.Focus("Frame"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	if tl.modeValue.Peek() != modeNoneValue || tl.currentFrame() != 0 || !tt.HasExactText("Frame 1 / 6") {
		t.Fatalf("slider move did not leave mode preview cleanly: mode=%q frame=%d", tl.modeValue.Peek(), tl.currentFrame())
	}
	assertSessionVectorsMatch(t, s, nil)
	assertTimelineCleanSignals(t, tt)
}

func TestTimelineImaginaryFrequencyAndRigidFiltering(t *testing.T) {
	const stream = `{"type":"header","schema":"gomolview.trajectory/v1","docId":"imag-1","source":{"program":"xtb","version":"6.8.0"},"units":{"length":"angstrom","energy":"hartree","frequency":"cm^-1"},"atomCount":2,"atoms":[{"id":10,"element":"C"},{"id":11,"element":"O"}]}
{"type":"frame","index":0,"positions":[[0,0,0],[1.2,0,0]]}
{"type":"frame","index":1,"positions":[[0,0,0],[1.13,0,0]]}
{"type":"vibrations","frameIndex":1,"modes":[{"index":1,"frequency":-0.00002,"kind":"rigid","displacement":[[1,0,0],[-1,0,0]]},{"index":2,"frequency":-412.5,"kind":"vibration","displacement":[[0,1,0],[0,-1,0]]}]}
{"type":"end","frameCount":2,"complete":true}
`
	doc, err := trajectory.Parse(context.Background(), strings.NewReader(stream), trajectory.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	f := newTimelineFixture(t, doc)
	tt := f.tester
	if len(f.timeline.modes) != 1 {
		t.Fatalf("filtered modes = %d, want 1", len(f.timeline.modes))
	}
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mode 2 — 412.5i cm^-1") || tt.HasText("Mode 1 —") {
		t.Fatalf("imaginary mode label or rigid filtering wrong: %v", tt.Texts())
	}
	if err := tt.Click("Mode 2 — 412.5i cm^-1"); err != nil {
		t.Fatal(err)
	}
	assertTimelineCleanSignals(t, tt)
}

func TestTimelineCameraAnimationLock(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	comp := f.component
	tl := f.timeline

	// Start frame playback, then raise the component's signal-backed camera animation flag.
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(timelineFrameInterval)
	frameBeforeAnim := tl.currentFrame()

	comp.animating.Set(true)
	tt.Frame()

	if tl.playing.Peek() || tl.playCancel != nil {
		t.Fatal("camera animation start did not stop frame playback")
	}
	for _, tc := range []struct {
		role ui.AccessRole
		name string
	}{
		{ui.RoleButton, "Prev"},
		{ui.RoleButton, "Next"},
		{ui.RoleSlider, "Frame"},
		{ui.RoleButton, "Play"},
		{ui.RolePopUpButton, "Mode"},
		{ui.RoleButton, "Vibrate"},
		{ui.RoleButton, "Stop"},
	} {
		if !accessControlDisabled(t, tt, tc.role, tc.name) {
			t.Fatalf("%q not disabled during camera animation", tc.name)
		}
	}

	// Pointer and programmatic clicks must not change frames while locked.
	sr, ok := tt.Find("Frame")
	if !ok {
		t.Fatal("slider not found during lock")
	}
	tt.ClickAt(ui.Point{X: sr.X + sr.W - 10, Y: sr.Y + sr.H/2})
	if tl.currentFrame() != frameBeforeAnim {
		t.Fatalf("slider click changed frame while locked: %d vs %d", tl.currentFrame(), frameBeforeAnim)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if tl.currentFrame() != frameBeforeAnim {
		t.Fatal("Next click changed frame while locked")
	}
	tt.Advance(time.Second)
	if tl.currentFrame() != frameBeforeAnim {
		t.Fatal("timeline advanced while camera animation lock held")
	}

	comp.animating.Set(false)
	tt.Frame()
	if accessControlDisabled(t, tt, ui.RoleButton, "Next") || accessControlDisabled(t, tt, ui.RoleSlider, "Frame") {
		t.Fatal("controls stayed disabled after camera animation finished")
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if tl.currentFrame() == frameBeforeAnim {
		t.Fatal("Next did not resume working after lock released")
	}
	assertTimelineCleanSignals(t, tt)
}

func TestTimelineCleanupCancelsTimersAndClearsOverlay(t *testing.T) {
	doc := loadWaterTrajectoryDoc(t)
	st0, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := viewer.NewSession(st0, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	comp, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	defer comp.Close()
	tl, err := NewTimelineControls(TimelineOptions{Document: doc, Session: s, Component: comp})
	if err != nil {
		t.Fatal(err)
	}

	showTimeline := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Show(func() bool { return showTimeline.Get() }, func() {
				tl.View()
			})
		})
	}, 700, 600)
	defer tt.Close()
	assertTimelineCleanSignals(t, tt)

	// Select a mode and start vibration through UI clicks, then unmount mid-vibration.
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode 7 — 1539.6 cm^-1"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Vibrate"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * vibrationTickInterval)
	if !tl.vibrating.Peek() || !tl.displaced {
		t.Fatal("test setup expected active displaced vibration")
	}

	showTimeline.Set(false)
	tt.Frame()

	if tl.vibrating.Peek() || tl.vibCancel != nil || tl.playCancel != nil || tl.playing.Peek() {
		t.Fatal("unmount cleanup did not cancel timers")
	}
	if tl.modeValue.Peek() != modeNoneValue || tl.displaced {
		t.Fatal("unmount cleanup left mode or displaced state")
	}
	assertSessionVectorsMatch(t, s, nil)
	eqSt, err := doc.Structure(tl.currentFrame())
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range s.Structure().Atoms {
		if positionsDiffer(a.Position, eqSt.Atoms[i].Position, 1e-12) {
			t.Fatalf("cleanup did not restore equilibrium position of atom %d", i)
		}
	}

	// Remounting works and starts clean; Close() outside scope also clears state.
	showTimeline.Set(true)
	tt.Frame()
	assertTimelineCleanSignals(t, tt)
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tl.Close()
	tt.Frame()
	if tl.playing.Peek() || tl.playCancel != nil {
		t.Fatal("Close did not cancel playback timer")
	}
	assertTimelineCleanSignals(t, tt)
}

func TestTimelineErrorDisplayedInPanel(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	s := f.session

	// Replace the session structure with an incompatible atom count so
	// SetTrajectoryFrame rejects subsequent timeline frames.
	bad := &chem.Structure{Epoch: s.Snapshot().ModelEpoch + 1, Atoms: []chem.Atom{{
		ID: 99, Element: chem.ElementC, Position: chem.Vec3{0, 0, 0},
	}}}
	if err := s.SetStructure(bad); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Error:") {
		t.Fatalf("expected error text in timeline panel after failed frame switch, got %v", tt.Texts())
	}
	assertTimelineCleanSignals(t, tt)
}

func positionsDiffer(a, b chem.Vec3, tol float64) bool {
	return math.Abs(a[0]-b[0]) > tol || math.Abs(a[1]-b[1]) > tol || math.Abs(a[2]-b[2]) > tol
}
