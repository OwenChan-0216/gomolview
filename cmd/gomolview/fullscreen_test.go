package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

type minSizeCall struct {
	width, height int
}

type fakeFullscreenWindow struct {
	full      bool
	emitOnSet bool
	calls     []bool
	minCalls  []minSizeCall
	minWidth  int
	minHeight int
	nextID    int
	enter     map[int]func()
	leave     map[int]func()
}

func newFakeFullscreenWindow(initialFull, emitOnSet bool) *fakeFullscreenWindow {
	return &fakeFullscreenWindow{
		full:      initialFull,
		emitOnSet: emitOnSet,
		enter:     make(map[int]func()),
		leave:     make(map[int]func()),
	}
}

func (f *fakeFullscreenWindow) SetFullScreen(v bool) {
	f.calls = append(f.calls, v)
	changed := f.full != v
	f.full = v
	if f.emitOnSet && changed {
		f.fire(v)
	}
}

func (f *fakeFullscreenWindow) IsFullScreen() bool { return f.full }

func (f *fakeFullscreenWindow) SetMinimumSize(width, height int) {
	f.minCalls = append(f.minCalls, minSizeCall{width: width, height: height})
	f.minWidth = width
	f.minHeight = height
}

func (f *fakeFullscreenWindow) OnEnterFullScreen(fn func()) func() {
	f.nextID++
	id := f.nextID
	f.enter[id] = fn
	return func() { delete(f.enter, id) }
}

func (f *fakeFullscreenWindow) OnLeaveFullScreen(fn func()) func() {
	f.nextID++
	id := f.nextID
	f.leave[id] = fn
	return func() { delete(f.leave, id) }
}

// systemSet simulates the OS or a native menu toggling the window behind the
// app's back, without going through Window.SetFullScreen.
func (f *fakeFullscreenWindow) systemSet(v bool) {
	f.full = v
	f.fire(v)
}

func (f *fakeFullscreenWindow) fire(on bool) {
	callbacks := f.leave
	if on {
		callbacks = f.enter
	}
	listeners := make([]func(), 0, len(callbacks))
	for _, fn := range callbacks {
		listeners = append(listeners, fn)
	}
	for _, fn := range listeners {
		fn()
	}
}

type fullscreenFixture struct {
	session   *viewer.Session
	component *mygoview.Component
	timeline  *mygoview.TimelineControls
	els       *shellElements
	win       *fakeFullscreenWindow
	tt        *ui.Tester
	closed    bool
}

func newFullscreenFixture(t *testing.T, showControls, withTimeline, emitOnSet bool, width, height float32) *fullscreenFixture {
	t.Helper()
	structurePath := waterPath()
	if withTimeline {
		structurePath = waterJSONLPath()
	}
	structure, doc, err := loadInputWithFormat(context.Background(), structurePath, "auto")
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
	t.Cleanup(component.Close)
	controls, err := mygoview.NewControls(mygoview.ControlsOptions{
		Session:   session,
		Component: component,
	})
	if err != nil {
		t.Fatal(err)
	}

	var timeline *mygoview.TimelineControls
	if withTimeline {
		if doc == nil {
			t.Fatal("expected trajectory document for timeline fixture")
		}
		timeline, err = mygoview.NewTimelineControls(mygoview.TimelineOptions{
			Document:  doc,
			Session:   session,
			Component: component,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(timeline.Close)
	}

	f := &fullscreenFixture{
		session:   session,
		component: component,
		timeline:  timeline,
		win:       newFakeFullscreenWindow(false, emitOnSet),
	}
	f.tt = ui.NewTester(func() {
		f.els = mountWindowShell(session, component, controls, "water.xyz", showControls, timeline, f.win)
	}, width, height)
	t.Cleanup(f.closeTester)
	return f
}

func (f *fullscreenFixture) closeTester() {
	if f.closed {
		return
	}
	f.closed = true
	f.tt.Close()
}

func setNonDefaultCameraAndSelection(t *testing.T, session *viewer.Session) viewer.Camera {
	t.Helper()
	atomID := session.Structure().Atoms[0].ID
	if err := session.SelectAtoms(viewer.SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: atomID}}); err != nil {
		t.Fatal(err)
	}
	cam := viewer.Camera{
		Projection:  viewer.ProjectionOrthographic,
		Eye:         viewer.Vec3{14, 9, 12},
		Target:      viewer.Vec3{1, 1.5, 0.5},
		Up:          viewer.Vec3{0.2, 1, 0.1},
		OrthoHeight: 35,
		Near:        0.5,
		Far:         200,
	}
	session.SetCamera(cam)
	return cam
}

func TestFullscreenShowsOnlyViewportAndRestoresOriginalPanels(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1200, 800)
	cam := setNonDefaultCameraAndSelection(t, f.session)
	canvasID := f.els.canvas.ID()
	assertRectNear(t, "initial viewport", f.els.viewport.Bounds(), sidebarWidth, 0, 1200-sidebarWidth-controlsSidebarSize, 800)

	f.component.SetFullScreen(true)
	f.tt.Frame()

	if !f.component.FullScreen() || !f.win.IsFullScreen() {
		t.Fatalf("fullscreen states: component=%v window=%v, want both true", f.component.FullScreen(), f.win.IsFullScreen())
	}
	if !slices.Equal(f.win.calls, []bool{true}) {
		t.Fatalf("SetFullScreen calls = %v, want [true]", f.win.calls)
	}
	if f.els.sidebar.Valid() || f.els.controlsPanel.Valid() {
		t.Fatal("sidebar or right controls panel still mounted in fullscreen")
	}
	assertRectNear(t, "fullscreen viewport", f.els.viewport.Bounds(), 0, 0, 1200, 800)
	assertRectNear(t, "fullscreen canvas", f.els.canvas.Bounds(), 0, 0, 1200, 800)
	if !f.els.canvas.Valid() || f.els.canvas.ID() != canvasID {
		t.Fatalf("canvas remounted or invalid: id=%d before=%d valid=%v", f.els.canvas.ID(), canvasID, f.els.canvas.Valid())
	}
	for _, name := range []string{"Fit Camera", "Clear Selection", "Reset view", "Zoom in", "Zoom out"} {
		if got := countButtonNamed(f.tt, name); got != 1 {
			t.Fatalf("%s overlay button count = %d, want 1 in fullscreen", name, got)
		}
	}

	// Repeated writes and duplicate native notifications are idempotent.
	f.component.SetFullScreen(true)
	f.win.systemSet(true)
	f.tt.Frame()
	if len(f.win.calls) != 1 || f.els.canvas.ID() != canvasID || !f.els.canvas.Valid() {
		t.Fatalf("non-idempotent enter: calls=%v canvasID=%d", f.win.calls, f.els.canvas.ID())
	}

	f.component.SetFullScreen(false)
	f.tt.Frame()
	if f.component.FullScreen() || f.win.IsFullScreen() {
		t.Fatal("still fullscreen after component.SetFullScreen(false)")
	}
	if !slices.Equal(f.win.calls, []bool{true, false}) {
		t.Fatalf("SetFullScreen calls after exit = %v, want [true false]", f.win.calls)
	}
	if !f.els.sidebar.Valid() || !f.els.controlsPanel.Valid() {
		t.Fatal("sidebar or controls panel not remounted after exit")
	}
	if !f.tt.Checked("Show controls") {
		t.Fatal("original Show controls state lost after fullscreen")
	}
	assertRectNear(t, "restored sidebar", f.els.sidebar.Bounds(), 0, 0, sidebarWidth, 800)
	assertRectNear(t, "restored viewport", f.els.viewport.Bounds(), sidebarWidth, 0, 1200-sidebarWidth-controlsSidebarSize, 800)
	assertRectNear(t, "restored controls", f.els.controlsPanel.Bounds(), 1200-controlsSidebarSize, 0, controlsSidebarSize, 800)
	if got := f.session.Snapshot().Camera; got != cam {
		t.Fatalf("camera changed across fullscreen: got %+v want %+v", got, cam)
	}
	if len(f.session.Snapshot().Selection.Atoms) != 1 {
		t.Fatal("selection lost across fullscreen")
	}

	f.component.SetFullScreen(false)
	f.tt.Frame()
	if len(f.win.calls) != 2 {
		t.Fatalf("redundant SetFullScreen calls on repeated exit: %v", f.win.calls)
	}
}

func TestFullscreenNativeWindowEventsSyncComponent(t *testing.T) {
	f := newFullscreenFixture(t, false, false, false, 1000, 700)
	if f.els.controlsPanel.Valid() || !f.els.sidebar.Valid() {
		t.Fatal("unexpected initial panel visibility for showControls=false")
	}

	// Simulates system window menu or OS fullscreen action: OS state and native
	// callbacks change first, and the host must follow without re-calling SetFullScreen.
	f.win.systemSet(true)
	f.tt.Frame()
	if !f.component.FullScreen() || !f.win.IsFullScreen() {
		t.Fatal("native enter event did not sync Component fullScreen=true")
	}
	if len(f.win.calls) != 0 {
		t.Fatalf("native enter bounced back into Window.SetFullScreen: %v", f.win.calls)
	}
	if f.els.sidebar.Valid() {
		t.Fatal("sidebar still visible after native enter")
	}
	assertRectNear(t, "native-enter viewport", f.els.viewport.Bounds(), 0, 0, 1000, 700)

	f.win.systemSet(false)
	f.tt.Frame()
	if f.component.FullScreen() {
		t.Fatal("native leave event did not sync Component fullScreen=false")
	}
	if len(f.win.calls) != 0 {
		t.Fatalf("native leave bounced back into Window.SetFullScreen: %v", f.win.calls)
	}
	if !f.els.sidebar.Valid() || f.els.controlsPanel.Valid() {
		t.Fatal("original Show controls=false layout not restored after native leave")
	}
	if f.tt.Checked("Show controls") {
		t.Fatal("Show controls checkbox became checked after fullscreen cycle")
	}
	assertRectNear(t, "native-leave viewport", f.els.viewport.Bounds(), sidebarWidth, 0, 1000-sidebarWidth, 700)
}

func TestFullscreenInitiallyFullscreenNativeWindow(t *testing.T) {
	structure, err := loadStructure(context.Background(), waterPath())
	if err != nil {
		t.Fatal(err)
	}
	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	component, err := mygoview.New(mygoview.Options{Session: session, Renderer: viewer.NewRenderer()})
	if err != nil {
		t.Fatal(err)
	}
	defer component.Close()
	controls, err := mygoview.NewControls(mygoview.ControlsOptions{Session: session, Component: component})
	if err != nil {
		t.Fatal(err)
	}

	fw := newFakeFullscreenWindow(true, true)
	var els *shellElements
	tt := ui.NewTester(func() {
		els = mountWindowShell(session, component, controls, "water.xyz", true, nil, fw)
	}, 900, 600)
	defer tt.Close()

	if !component.FullScreen() || !els.canvas.Valid() || els.sidebar.Valid() {
		t.Fatalf("already-fullscreen native window not reflected: full=%v sidebar=%v", component.FullScreen(), els.sidebar.Valid())
	}
	if len(fw.calls) != 0 {
		t.Fatalf("initial native fullscreen caused redundant SetFullScreen calls: %v", fw.calls)
	}
	assertRectNear(t, "initial fullscreen viewport", els.viewport.Bounds(), 0, 0, 900, 600)
}

func TestFullscreenF11SingleToggleForCanvasAndSidebarFocus(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1100, 750)

	if err := f.tt.Focus("Show controls"); err != nil {
		t.Fatal(err)
	}
	f.tt.Key(0, ui.KeyF11)
	f.tt.Frame()
	if !f.component.FullScreen() || !f.win.IsFullScreen() || !slices.Equal(f.win.calls, []bool{true}) {
		t.Fatalf("F11 with sidebar focus did not toggle once: component=%v win=%v calls=%v", f.component.FullScreen(), f.win.IsFullScreen(), f.win.calls)
	}

	// Sidebar is gone in fullscreen; canvas focus handles the next F11.
	f.els.canvas.Focus()
	f.tt.Key(0, ui.KeyF11)
	f.tt.Frame()
	if f.component.FullScreen() || f.win.IsFullScreen() || !slices.Equal(f.win.calls, []bool{true, false}) {
		t.Fatalf("F11 exit with canvas focus did not toggle once: calls=%v", f.win.calls)
	}
	if !f.tt.Checked("Show controls") {
		t.Fatal("F11 changed Show controls checkbox state")
	}

	f.els.canvas.Focus()
	f.tt.Key(0, ui.KeyF11)
	f.tt.Frame()
	f.els.canvas.Focus()
	f.tt.Key(0, ui.KeyF11)
	f.tt.Frame()
	if want := []bool{true, false, true, false}; !slices.Equal(f.win.calls, want) {
		t.Fatalf("repeated F11 calls = %v, want %v", f.win.calls, want)
	}
	if len(f.tt.Untracked()) != 0 {
		t.Fatalf("fullscreen shell untracked signal reads: %v", f.tt.Untracked())
	}
	if len(f.tt.StaticEffects()) != 0 {
		t.Fatalf("fullscreen shell static effects: %v", f.tt.StaticEffects())
	}
}

func TestFullscreenTimelineUnmountsAndRemountsPreservingFrame(t *testing.T) {
	f := newFullscreenFixture(t, true, true, true, 1200, 900)
	if f.els.timeline == nil || !f.els.timeline.Valid() {
		t.Fatal("timeline not initially mounted")
	}
	if err := f.tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Frame 2 / 6") {
		t.Fatalf("expected Frame 2 / 6 before fullscreen, texts=%v", f.tt.Texts())
	}
	oldTimelineID := f.els.timeline.ID()
	canvasID := f.els.canvas.ID()

	f.component.ToggleFullScreen()
	f.tt.Frame()
	if !f.component.FullScreen() || !f.win.IsFullScreen() {
		t.Fatal("ToggleFullScreen did not enter fullscreen")
	}
	if f.els.timeline != nil && f.els.timeline.Valid() {
		t.Fatal("timeline element still mounted in fullscreen")
	}
	if got := countButtonNamed(f.tt, "Play"); got != 0 {
		t.Fatalf("Play button count in fullscreen = %d, want 0", got)
	}
	assertRectNear(t, "trajectory fullscreen viewport", f.els.viewport.Bounds(), 0, 0, 1200, 900)

	f.component.ToggleFullScreen()
	f.tt.Frame()
	if f.component.FullScreen() || f.win.IsFullScreen() {
		t.Fatal("still fullscreen after ToggleFullScreen exit")
	}
	if f.els.timeline == nil || !f.els.timeline.Valid() {
		t.Fatal("timeline not remounted after exiting fullscreen")
	}
	if f.els.timeline.ID() == oldTimelineID {
		t.Fatalf("timeline element ID unchanged (%d), expected rebuilt element", oldTimelineID)
	}
	if got := countButtonNamed(f.tt, "Play"); got != 1 {
		t.Fatalf("Play button count after exit = %d, want 1", got)
	}
	if !f.tt.HasExactText("Frame 2 / 6") {
		t.Fatalf("timeline frame position lost after rebuild: %v", f.tt.Texts())
	}
	if f.els.canvas.ID() != canvasID || !f.els.canvas.Valid() {
		t.Fatal("Component canvas was recreated while timeline unmounted")
	}
	if len(f.tt.Untracked()) != 0 {
		t.Fatalf("trajectory fullscreen shell untracked signal reads: %v", f.tt.Untracked())
	}
}

func TestFullscreenResizeDPRAndPresenterInteraction(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1200, 800)
	cam := setNonDefaultCameraAndSelection(t, f.session)
	canvasID := f.els.canvas.ID()

	f.component.SetFullScreen(true)
	f.tt.Frame()
	f.tt.Resize(1440, 900)
	f.tt.Frame()
	assertRectNear(t, "fullscreen resized viewport", f.els.viewport.Bounds(), 0, 0, 1440, 900)
	assertRectNear(t, "fullscreen resized canvas", f.els.canvas.Bounds(), 0, 0, 1440, 900)

	f.tt.SetScale(2)
	assertRectNear(t, "fullscreen DPR=2 viewport", f.els.viewport.Bounds(), 0, 0, 1440, 900)
	if !f.els.canvas.Valid() || f.els.canvas.ID() != canvasID {
		t.Fatal("canvas element lost during fullscreen resize/DPR change")
	}

	// Arrow pan on the focused canvas proves the original presenter and its
	// handlers still work while fullscreen.
	f.els.canvas.Focus()
	f.tt.Key(0, ui.KeyUp)
	f.tt.Advance(200 * time.Millisecond)
	panned := f.session.Snapshot().Camera
	if panned == cam {
		t.Fatal("canvas arrow pan in fullscreen did not move camera")
	}
	if len(f.session.Snapshot().Selection.Atoms) != 1 {
		t.Fatal("canvas arrow pan cleared selection")
	}
	f.tt.SetScale(1)

	f.component.SetFullScreen(false)
	f.tt.Frame()
	assertRectNear(t, "restored resized sidebar", f.els.sidebar.Bounds(), 0, 0, sidebarWidth, 900)
	assertRectNear(t, "restored resized viewport", f.els.viewport.Bounds(), sidebarWidth, 0, 1440-sidebarWidth-controlsSidebarSize, 900)
	assertRectNear(t, "restored resized controls", f.els.controlsPanel.Bounds(), 1440-controlsSidebarSize, 0, controlsSidebarSize, 900)
	if got := f.session.Snapshot().Camera; got != panned {
		t.Fatalf("camera changed on fullscreen exit: got %+v want %+v", got, panned)
	}

	f.tt.Resize(960, 600)
	f.tt.Frame()
	assertRectNear(t, "post-fullscreen resized viewport", f.els.viewport.Bounds(), sidebarWidth, 0, 960-sidebarWidth-controlsSidebarSize, 600)
}

func TestFullscreenCallbacksAndWatchCleanedUpOnViewClose(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1000, 700)
	if len(f.win.enter) != 1 || len(f.win.leave) != 1 {
		t.Fatalf("registered listeners: enter=%d leave=%d, want 1 each", len(f.win.enter), len(f.win.leave))
	}

	f.closeTester()
	if len(f.win.enter) != 0 || len(f.win.leave) != 0 {
		t.Fatalf("listeners leaked after view close: enter=%d leave=%d", len(f.win.enter), len(f.win.leave))
	}

	f.win.systemSet(true)
	if f.component.FullScreen() {
		t.Fatal("stale enter callback updated component after view close")
	}
	f.component.SetFullScreen(true)
	if !f.component.FullScreen() {
		t.Fatal("component.SetFullScreen(true) failed directly")
	}
	f.win.systemSet(false)
	if !f.component.FullScreen() {
		t.Fatal("stale leave callback updated component after view close")
	}
	if len(f.win.calls) != 0 {
		t.Fatalf("Watch still called Window.SetFullScreen after view close: %v", f.win.calls)
	}
}

func TestFullscreenOverlayButtonEntersAndRestores(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1200, 800)
	if countButtonNamed(f.tt, "Enter fullscreen") != 1 || countButtonNamed(f.tt, "Exit fullscreen") != 0 {
		t.Fatal("expected Enter fullscreen overlay button initially")
	}

	if err := f.tt.Click("Enter fullscreen"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if !f.component.FullScreen() || !f.win.IsFullScreen() || !slices.Equal(f.win.calls, []bool{true}) {
		t.Fatalf("overlay Enter fullscreen click did not enter OS fullscreen: calls=%v", f.win.calls)
	}
	if f.els.sidebar.Valid() || f.els.controlsPanel.Valid() {
		t.Fatal("panels still visible after overlay enter")
	}
	if countButtonNamed(f.tt, "Exit fullscreen") != 1 || countButtonNamed(f.tt, "Enter fullscreen") != 0 {
		t.Fatalf("fullscreen overlay labels: Enter=%d Exit=%d, want only Exit fullscreen", countButtonNamed(f.tt, "Enter fullscreen"), countButtonNamed(f.tt, "Exit fullscreen"))
	}
	exitInfo, ok := f.tt.AccessByRole(ui.RoleButton, "Exit fullscreen")
	if !ok {
		t.Fatal("Exit fullscreen button missing from access tree")
	}
	vp := f.els.viewport.Bounds()
	if exitInfo.Bounds.X < vp.X || exitInfo.Bounds.X+exitInfo.Bounds.W > vp.X+vp.W ||
		exitInfo.Bounds.Y < vp.Y || exitInfo.Bounds.Y+exitInfo.Bounds.H > vp.Y+vp.H {
		t.Fatalf("Exit fullscreen button %+v outside fullscreen viewport %+v", exitInfo.Bounds, vp)
	}

	if err := f.tt.Click("Exit fullscreen"); err != nil {
		t.Fatal(err)
	}
	f.tt.Frame()
	if f.component.FullScreen() || f.win.IsFullScreen() || !slices.Equal(f.win.calls, []bool{true, false}) {
		t.Fatalf("overlay Exit fullscreen click did not restore window: calls=%v", f.win.calls)
	}
	if !f.els.sidebar.Valid() || !f.els.controlsPanel.Valid() {
		t.Fatal("panels not restored after overlay exit click")
	}
}

func TestFullscreenEscapeClearsSelectionBeforeLeaving(t *testing.T) {
	f := newFullscreenFixture(t, true, false, true, 1000, 700)
	setNonDefaultCameraAndSelection(t, f.session)

	f.component.SetFullScreen(true)
	f.tt.Frame()
	f.els.canvas.Focus()

	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if !f.component.FullScreen() || len(f.session.Snapshot().Selection.Atoms) != 0 {
		t.Fatalf("first Esc should clear selection and stay fullscreen: full=%v selected=%d", f.component.FullScreen(), len(f.session.Snapshot().Selection.Atoms))
	}

	f.els.canvas.Focus()
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if f.component.FullScreen() || f.win.IsFullScreen() || !slices.Equal(f.win.calls, []bool{true, false}) {
		t.Fatalf("second Esc with empty selection did not leave fullscreen: full=%v calls=%v", f.component.FullScreen(), f.win.calls)
	}
}
