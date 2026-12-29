package mygoview

import (
	"context"
	"errors"
	"image"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const testTimeout = 3 * time.Second

type fakeCall struct {
	ctx      context.Context
	dst      *image.RGBA
	bounds   image.Rectangle
	rev      uint64
	opts     viewer.RenderOptions
	gate     chan struct{}
	color    [4]byte
	released bool
}

type fakeRenderer struct {
	mu          sync.Mutex
	gated       bool
	honorCancel bool
	calls       []*fakeCall
	started     chan *fakeCall
	active      int
	maxActive   int
	dstUses     map[*image.RGBA]int
	lastSnap    viewer.Snapshot
	lastOpts    viewer.RenderOptions
	palette     [][4]byte
}

func newFakeRenderer(gated, honorCancel bool) *fakeRenderer {
	return &fakeRenderer{
		gated:       gated,
		honorCancel: honorCancel,
		started:     make(chan *fakeCall, 64),
		dstUses:     make(map[*image.RGBA]int),
		palette:     [][4]byte{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {200, 100, 40, 255}},
	}
}

func (f *fakeRenderer) Render(ctx context.Context, dst *image.RGBA, snap viewer.Snapshot, opts viewer.RenderOptions) error {
	f.mu.Lock()
	idx := len(f.calls)
	color := f.palette[idx%len(f.palette)]
	call := &fakeCall{
		ctx:    ctx,
		dst:    dst,
		bounds: dst.Bounds(),
		rev:    snap.Revision,
		opts:   opts,
		gate:   make(chan struct{}),
		color:  color,
	}
	f.calls = append(f.calls, call)
	f.lastSnap = snap
	f.lastOpts = opts
	f.dstUses[dst]++
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	gated, honorCancel := f.gated, f.honorCancel
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		f.active--
		f.mu.Unlock()
	}()

	f.started <- call

	if gated {
		if honorCancel {
			select {
			case <-call.gate:
			case <-ctx.Done():
				return ctx.Err()
			}
		} else {
			<-call.gate
		}
	}

	for i := 0; i+3 < len(dst.Pix); i += 4 {
		dst.Pix[i] = color[0]
		dst.Pix[i+1] = color[1]
		dst.Pix[i+2] = color[2]
		dst.Pix[i+3] = color[3]
	}
	return nil
}

func (f *fakeRenderer) release(call *fakeCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !call.released {
		call.released = true
		close(call.gate)
	}
}

func (f *fakeRenderer) releaseAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if !c.released {
			c.released = true
			close(c.gate)
		}
	}
}

func (f *fakeRenderer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeRenderer) maxInFlight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxActive
}

func (f *fakeRenderer) uniqueDstsForSize(w, h int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := make(map[*image.RGBA]bool)
	for ptr := range f.dstUses {
		if ptr.Bounds().Dx() == w && ptr.Bounds().Dy() == h {
			seen[ptr] = true
		}
	}
	return len(seen)
}

func (f *fakeRenderer) lastCall(t *testing.T) *fakeCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		t.Fatal("renderer was not called")
	}
	return f.calls[len(f.calls)-1]
}

func (f *fakeRenderer) lastSnapshot() viewer.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastSnap
}

func awaitStarted(t *testing.T, f *fakeRenderer) *fakeCall {
	t.Helper()
	select {
	case c := <-f.started:
		return c
	case <-time.After(testTimeout):
		t.Fatal("timed out waiting for Render to start")
		return nil
	}
}

func currentSeq(p *presenter) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seq
}

func settleLatest(t *testing.T, tt *ui.Tester, p *presenter) {
	t.Helper()
	for range 80 {
		tt.Frame()
		seq := currentSeq(p)
		if seq > 0 && p.appliedSeq == seq {
			return
		}
		select {
		case <-p.jobPosted:
		case <-time.After(testTimeout):
			t.Fatalf("timed out settling latest frame (seq=%d, applied=%d)", seq, p.appliedSeq)
		}
	}
	t.Fatal("latest frame did not settle within pump budget")
}

func onlyPresenter(t *testing.T, c *Component) *presenter {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.mounts) != 1 {
		t.Fatalf("mounted presenters = %d, want 1", len(c.mounts))
	}
	for p := range c.mounts {
		return p
	}
	return nil
}

func mountedCount(c *Component) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.mounts)
}

func waitWorkerDone(t *testing.T, p *presenter) {
	t.Helper()
	select {
	case <-p.workerDone:
	case <-time.After(testTimeout):
		t.Fatal("worker goroutine did not exit")
	}
}

func newSession(t *testing.T) *viewer.Session {
	t.Helper()
	s, err := viewer.NewSession(&chem.Structure{}, viewer.Camera{
		Projection:  viewer.ProjectionOrthographic,
		Eye:         viewer.Vec3{0, 0, 10},
		Target:      viewer.Vec3{0, 0, 0},
		Up:          viewer.Vec3{0, 1, 0},
		OrthoHeight: 10,
		Near:        0.1,
		Far:         100,
	}, viewer.Style{Representation: viewer.RepresentationBallAndStick, AtomRadiusScale: 1, BondRadius: 0.2})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	return s
}

func TestNewValidationAndDefaults(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	if _, err := New(Options{Session: nil, Renderer: f}); !errors.Is(err, ErrNilSession) {
		t.Fatalf("nil session error = %v, want ErrNilSession", err)
	}
	if _, err := New(Options{Session: s, Renderer: nil}); !errors.Is(err, ErrNilRenderer) {
		t.Fatalf("nil renderer error = %v, want ErrNilRenderer", err)
	}
	c, err := New(Options{Session: s, Renderer: f, RenderOptions: viewer.RenderOptions{Scale: 3}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.opts.RenderOptions.Scale != 1 {
		t.Fatalf("normalized scale = %v, want 1", c.opts.RenderOptions.Scale)
	}
	if c.opts.ClickSlop != defaultClickSlopDIP {
		t.Fatalf("default click slop = %v, want %v", c.opts.ClickSlop, defaultClickSlopDIP)
	}
}

func TestMainThreadPresentationAndIdleAtRest(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.MinWidth(0), style.MinHeight(0)) }, 120, 80)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	for len(f.started) > 0 {
		<-f.started
	}
	f.mu.Lock()
	f.gated = true
	f.mu.Unlock()

	if bw, bh := p.bitmap.Size(); bw != 120 || bh != 80 {
		t.Fatalf("bitmap size = %dx%d, want 120x80 physical px", bw, bh)
	}
	assertCenterPixel(t, tt, f.palette[0])

	// Change camera externally; the worker renders and posts, but Bitmap.Update
	// must wait until the main thread runs the posted callback.
	appliedBefore := p.appliedSeq
	s.SetCamera(orbitCamera(s.Snapshot().Camera, 30, 10))
	c.Invalidate()
	tt.Frame() // runs requestFrame on main; worker renders asynchronously afterwards
	pending := awaitStarted(t, f)
	seqWant := currentSeq(p)
	if p.appliedSeq != appliedBefore {
		t.Fatalf("frame applied while render was still blocked: appliedSeq %d -> %d", appliedBefore, p.appliedSeq)
	}
	f.release(pending)
	waitPostedSeq(t, p, seqWant)
	if p.appliedSeq != appliedBefore {
		t.Fatalf("frame applied before main-thread pump: appliedSeq %d -> %d", appliedBefore, p.appliedSeq)
	}
	tt.Frame() // runs the posted deliver callback on main
	if p.appliedSeq != seqWant {
		t.Fatalf("appliedSeq after main pump = %d, want %d", p.appliedSeq, seqWant)
	}
	assertCenterPixel(t, tt, f.palette[1])

	// While idle, neither renders nor frames nor frame requests may continue.
	callsBefore := f.count()
	framesBefore := tt.Stats().Frames
	tt.Frame()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if got := f.count(); got != callsBefore {
		t.Fatalf("idle render calls changed from %d to %d", callsBefore, got)
	}
	if got := tt.Stats().Frames; got != framesBefore {
		t.Fatalf("idle painted frame count changed from %d to %d", framesBefore, got)
	}
	if tt.FrameRequested() {
		t.Fatal("window requested another frame while idle")
	}

	tt.Close()
	waitWorkerDone(t, p)
}

func waitPostedSeq(t *testing.T, p *presenter, wantSeq uint64) {
	t.Helper()
	for {
		select {
		case seq := <-p.jobPosted:
			if seq >= wantSeq {
				return
			}
		case <-time.After(testTimeout):
			t.Fatalf("timed out waiting for worker to post frame seq %d", wantSeq)
		}
	}
}

func assertCenterPixel(t *testing.T, tt *ui.Tester, want [4]byte) {
	t.Helper()
	img := tt.Image()
	cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
	got := img.RGBAAt(cx, cy)
	if got.R != want[0] || got.G != want[1] || got.B != want[2] || got.A != want[3] {
		t.Fatalf("center pixel = %v, want %v (image bounds %v)", got, want, img.Bounds())
	}
}

func TestSupersededRenderCancelCoalesceAndStaleDrop(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(true, false) // job 1 ignores ctx until its gate is closed
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View() }, 100, 60)
	defer tt.Close()
	p := onlyPresenter(t, c)
	defer f.releaseAll()

	seqAtStart := currentSeq(p)
	call1 := awaitStarted(t, f) // Render #1 -> red, blocks on gate

	// Two newer requests while worker is still busy on job 1: the first queued
	// request is canceled and overwritten before it can ever call Render.
	c.Invalidate()
	c.Invalidate()
	tt.Frame() // runs the two posted requestFrame closures on main

	if call1.ctx.Err() == nil {
		t.Fatal("superseded render context was not canceled")
	}
	p.mu.Lock()
	pendingSeq := uint64(0)
	if p.pending != nil {
		pendingSeq = p.pending.seq
	}
	p.mu.Unlock()
	if wantSeq := seqAtStart + 2; currentSeq(p) != wantSeq || pendingSeq != wantSeq {
		t.Fatalf("seq/current pending = %d/%d, want coalesced latest %d", currentSeq(p), pendingSeq, wantSeq)
	}

	f.release(call1) // stale red frame finishes late
	call3 := awaitStarted(t, f)
	// Worker posted stale deliver(seq1) before starting Render #2 (call3).
	tt.Frame() // runs stale deliver(seq1) on main; call3 still blocked

	if p.appliedSeq != 0 || p.hasFrame {
		t.Fatalf("stale frame was presented: appliedSeq=%d hasFrame=%v", p.appliedSeq, p.hasFrame)
	}
	img := tt.Image()
	cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
	got := img.RGBAAt(cx, cy)
	red := f.palette[0]
	if got.R == red[0] && got.G == red[1] && got.B == red[2] && got.A == red[3] {
		t.Fatalf("stale red frame became visible at center: %v", got)
	}
	if f.count() != 2 {
		t.Fatalf("Render calls = %d, want 2 (coalesced middle request must not render)", f.count())
	}
	if len(p.slots) < 1 || len(p.slots) > 2 || cap(p.slots) != bufferSlots {
		t.Fatalf("slots len/cap = %d/%d, want bounded pool", len(p.slots), cap(p.slots))
	}

	f.release(call3)
	settleLatest(t, tt, p)
	assertCenterPixel(t, tt, f.palette[1]) // green frame from Render #2

	if got := f.uniqueDstsForSize(100, 60); got > bufferSlots {
		t.Fatalf("distinct RGBA buffers for steady size = %d, want <= %d", got, bufferSlots)
	}
	if f.maxInFlight() != 1 {
		t.Fatalf("max concurrent Render calls = %d, want 1 (single worker)", f.maxInFlight())
	}
}

func TestShouldPresentSequenceMatrix(t *testing.T) {
	baseErr := errors.New("render failed")

	cases := []struct {
		name        string
		err         error
		ctxErr      error
		closed      bool
		seq, cur    uint64
		appliedSeq  uint64
		interactive bool
		want        bool
	}{
		{name: "newest sequence applies", seq: 3, cur: 3, appliedSeq: 1, want: true},
		{name: "out-of-order older delivery after newer frame is dropped", seq: 2, cur: 3, appliedSeq: 2, want: false},
		{name: "late completion superseded by newer request is dropped", seq: 2, cur: 4, appliedSeq: 1, want: false},
		{name: "duplicate delivery of applied frame dropped", seq: 3, cur: 3, appliedSeq: 3, want: false},
		{name: "future unrequested sequence dropped", seq: 5, cur: 4, appliedSeq: 1, want: false},
		{name: "render error dropped", err: baseErr, seq: 4, cur: 4, appliedSeq: 1, want: false},
		{name: "canceled job dropped", ctxErr: context.Canceled, seq: 4, cur: 4, appliedSeq: 1, want: false},
		{name: "unmounted dropped", closed: true, seq: 4, cur: 4, appliedSeq: 1, want: false},
		{name: "interactive completion newer than applied presents despite newer pending request", seq: 2, cur: 5, appliedSeq: 1, interactive: true, want: true},
		{name: "interactive completion older than applied frame dropped", seq: 2, cur: 5, appliedSeq: 3, interactive: true, want: false},
		{name: "interactive canceled completion dropped", ctxErr: context.Canceled, seq: 2, cur: 5, appliedSeq: 1, interactive: true, want: false},
		{name: "interactive completion after unmount dropped", closed: true, seq: 2, cur: 5, appliedSeq: 1, interactive: true, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldPresent(tc.err, tc.ctxErr, tc.closed, tc.seq, tc.cur, tc.appliedSeq, tc.interactive); got != tc.want {
				t.Fatalf("shouldPresent = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBoundedBuffersAcrossRendersAndResize(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.MinWidth(0), style.MinHeight(0)) }, 90, 70)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	for i := range 40 {
		s.SetCamera(orbitCamera(s.Snapshot().Camera, 5, 3))
		c.Invalidate()
		settleLatest(t, tt, p)
		if i == 15 {
			tt.Resize(150, 110)
			settleLatest(t, tt, p)
		}
	}
	settleLatest(t, tt, p)

	if got := f.uniqueDstsForSize(150, 110); got != bufferSlots {
		t.Fatalf("steady-state distinct RGBA buffers = %d, want exactly %d (reused)", got, bufferSlots)
	}
	if len(p.slots) > cap(p.slots) || cap(p.slots) != bufferSlots {
		t.Fatalf("slot pool grew: len=%d cap=%d", len(p.slots), cap(p.slots))
	}
	if f.maxInFlight() != 1 {
		t.Fatalf("max concurrent renders = %d, want 1", f.maxInFlight())
	}
	last := f.lastCall(t)
	if last.bounds.Dx() != 150 || last.bounds.Dy() != 110 {
		t.Fatalf("last dst bounds = %v, want 150x110", last.bounds)
	}
}

func TestUnmountCleanupVariants(t *testing.T) {
	t.Run("Show false cancels in-flight render and exits worker", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(true, true) // cooperative: exits on ctx cancellation
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		visible := ui.NewSignal(true)

		tt := ui.NewTester(func() {
			ui.Show(visible.Get, func() { c.View() })
		}, 120, 80)
		defer tt.Close()
		p := onlyPresenter(t, c)
		call1 := awaitStarted(t, f) // worker blocked inside Render

		visible.Set(false)
		tt.Frame()

		if call1.ctx.Err() == nil {
			t.Fatal("unmount did not cancel in-flight render context")
		}
		waitWorkerDone(t, p)
		if mountedCount(c) != 0 {
			t.Fatalf("mounts after unmount = %d, want 0", mountedCount(c))
		}
		if p.bitmap != nil {
			t.Fatal("bitmap reference retained after unmount cleanup")
		}

		// Late callbacks and explicit invalidations after unmount are harmless no-ops.
		// Borrow one slot token so deliver returns the same token without growing the pool.
		callsBefore := f.count()
		p.ctxUI.Post(func() {
			poolBuf := <-p.slots
			job := &renderJob{seq: 1, ctx: context.Background()}
			p.deliver(job, poolBuf, nil)
		})
		c.Invalidate()
		tt.Frame()
		if len(p.slots) != bufferSlots {
			t.Fatalf("slot tokens after late delivery = %d, want %d", len(p.slots), bufferSlots)
		}
		if f.count() != callsBefore || p.bitmap != nil {
			t.Fatal("late delivery after unmount touched presenter state")
		}
	})

	t.Run("Tester Close cancels worker", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(true, true)
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()

		tt := ui.NewTester(func() { c.View() }, 100, 80)
		p := onlyPresenter(t, c)
		awaitStarted(t, f)
		tt.Close()
		waitWorkerDone(t, p)
		if mountedCount(c) != 0 {
			t.Fatalf("mounts after window close = %d, want 0", mountedCount(c))
		}
	})

	t.Run("Component Close detaches mounts and is idempotent", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(false, true)
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(func() { c.View() }, 100, 80)
		defer tt.Close()
		p := onlyPresenter(t, c)
		settleLatest(t, tt, p)

		c.Close()
		c.Close()
		waitWorkerDone(t, p)
		tt.Frame() // run posted teardownMain

		tt2 := ui.NewTester(func() { c.View() }, 50, 50)
		defer tt2.Close()
		tt2.Frame()
		if mountedCount(c) != 0 {
			t.Fatal("View on closed component registered a new mount")
		}
	})

	t.Run("Repeated mount and unmount leaves no workers behind", func(t *testing.T) {
		s := newSession(t)
		f := newFakeRenderer(false, true)
		c, err := New(Options{Session: s, Renderer: f})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		visible := ui.NewSignal(false)
		tt := ui.NewTester(func() {
			ui.Show(visible.Get, func() { c.View() })
		}, 60, 40)
		defer tt.Close()

		for range 20 {
			visible.Set(true)
			tt.Frame()
			p := onlyPresenter(t, c)
			visible.Set(false)
			tt.Frame()
			waitWorkerDone(t, p)
		}
		if mountedCount(c) != 0 {
			t.Fatalf("mounts after 20 cycles = %d, want 0", mountedCount(c))
		}
	})
}

func TestMultiInstanceMountIsolation(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	showA := ui.NewSignal(true)
	showB := ui.NewSignal(true)

	var elA, elB ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Show(showA.Get, func() { elA = c.View().Style(style.Width(80), style.Height(40)) })
			ui.Show(showB.Get, func() { elB = c.View().Style(style.Width(80), style.Height(40)) })
		})
	}, 100, 120)
	defer tt.Close()
	tt.Frame()

	c.mu.Lock()
	var pa, pb *presenter
	for p := range c.mounts {
		switch p.el {
		case elA:
			pa = p
		case elB:
			pb = p
		}
	}
	c.mu.Unlock()
	if pa == nil || pb == nil || pa == pb {
		t.Fatalf("expected 2 distinct mounts for elA and elB, got %p %p", pa, pb)
	}
	settleLatest(t, tt, pa)
	settleLatest(t, tt, pb)

	showA.Set(false)
	tt.Frame()
	waitWorkerDone(t, pa)
	surv := pb

	callsBefore := f.count()
	surv.owner.Invalidate()
	settleLatest(t, tt, surv)
	if f.count() <= callsBefore {
		t.Fatal("surviving mount stopped rendering after sibling unmounted")
	}
}

func TestDPRResizeAndPhysicalPixelBounds(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View().Style(style.MinWidth(0), style.MinHeight(0)) }, 160, 120)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	last := f.lastCall(t)
	if last.bounds.Dx() != 160 || last.bounds.Dy() != 120 || last.opts.Scale != 1 {
		t.Fatalf("initial render bounds/scale = %v/%v, want 160x120/1", last.bounds, last.opts.Scale)
	}

	tt.Resize(240, 180)
	settleLatest(t, tt, p)
	last = f.lastCall(t)
	if last.bounds.Dx() != 240 || last.bounds.Dy() != 180 {
		t.Fatalf("resized render bounds = %v, want 240x180", last.bounds)
	}

	tt.SetScale(2)
	settleLatest(t, tt, p)
	last = f.lastCall(t)
	if last.bounds.Dx() != 480 || last.bounds.Dy() != 360 {
		t.Fatalf("DPR 2 render bounds = %v, want 480x360 physical px", last.bounds)
	}
	if bw, bh := p.bitmap.Size(); bw != 480 || bh != 360 {
		t.Fatalf("DPR 2 bitmap size = %dx%d, want 480x360", bw, bh)
	}

	// Content zoom (Context.SetZoom) multiplies pixels per content DIP.
	tt.SetZoom(1.25)
	settleLatest(t, tt, p)
	if math.Abs(float64(p.vp.dpr-2.5)) > 1e-4 {
		t.Fatalf("effective pixels per content DIP = %v, want 2.5", p.vp.dpr)
	}
	wPhys, hPhys := p.physicalSize()
	last = f.lastCall(t)
	if last.bounds.Dx() != wPhys || last.bounds.Dy() != hPhys {
		t.Fatalf("SetZoom render bounds = %v, want %dx%d", last.bounds, wPhys, hPhys)
	}
}

type clickRecord struct {
	x, y float32
}

func TestInputGesturesCoordinatesAndCancel(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	var clicks []clickRecord
	c, err := New(Options{
		Session:  s,
		Renderer: f,
		OnClick:  func(x, y float32) { clicks = append(clicks, clickRecord{x, y}) },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	var el ui.Element
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(30))).Children(func() {
			el = c.View().Style(style.Width(200), style.Height(100), style.MinWidth(0), style.MinHeight(0))
		})
	}, 300, 220)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	r := el.Bounds()
	t.Logf("element bounds = %+v", r)
	if r.W <= 0 || r.H <= 0 {
		t.Fatalf("element box has no size: %+v", r)
	}
	win := func(lx, ly float32) ui.Point {
		wx, wy := el.LocalToWindow(lx, ly)
		return ui.Point{X: wx, Y: wy}
	}
	if r.X == 0 && r.Y == 0 {
		t.Fatalf("expected non-zero element origin to test local coordinates, got %+v", r)
	}

	// Plain click within slop: local DIP coordinates, no camera change, no render.
	cam0 := s.Snapshot().Camera
	callsBefore := f.count()
	p0 := win(40, 50)
	tt.ClickAt(p0)
	tt.Frame()
	if len(clicks) != 1 {
		t.Fatalf("clicks after tap = %v, want 1", clicks)
	}
	wantLocalX, wantLocalY := float32(40), float32(50)
	if math.Abs(float64(clicks[0].x-wantLocalX)) > 0.01 || math.Abs(float64(clicks[0].y-wantLocalY)) > 0.01 {
		t.Fatalf("OnClick coords = (%v, %v), want local DIPs (%v, %v)", clicks[0].x, clicks[0].y, wantLocalX, wantLocalY)
	}
	if s.Snapshot().Camera != cam0 {
		t.Fatal("tap changed camera")
	}
	if f.count() != callsBefore {
		t.Fatal("tap without camera change triggered a render")
	}

	// Small move within click slop still clicks and does not rotate.
	tt.PressButton(win(40, 50), 0, 1)
	tt.MoveTo(win(42, 51))
	tt.ReleaseButton(win(42, 51), 0)
	if len(clicks) != 2 || s.Snapshot().Camera != cam0 {
		t.Fatalf("sub-slop move should click without camera change: clicks=%v", clicks)
	}

	// Left drag rotates and never fires OnClick.
	tt.PressButton(win(40, 50), 0, 1)
	tt.MoveTo(win(100, 70))
	tt.ReleaseButton(win(100, 70), 0)
	settleLatest(t, tt, p)
	if len(clicks) != 2 {
		t.Fatalf("drag triggered click: %v", clicks)
	}
	camRot := s.Snapshot().Camera
	if camRot == cam0 {
		t.Fatal("left drag did not rotate camera")
	}
	distRot := math.Sqrt(
		float64((camRot.Eye[0]-camRot.Target[0])*(camRot.Eye[0]-camRot.Target[0]) +
			(camRot.Eye[1]-camRot.Target[1])*(camRot.Eye[1]-camRot.Target[1]) +
			(camRot.Eye[2]-camRot.Target[2])*(camRot.Eye[2]-camRot.Target[2])),
	)
	if math.Abs(distRot-10) > 1e-3 {
		t.Fatalf("orbit distance changed from 10 to %v", distRot)
	}

	// Release far away without intermediate move is still a drag, not a click.
	clicksBefore := len(clicks)
	tt.PressButton(win(10, 10), 0, 1)
	tt.ReleaseButton(win(60, 50), 0)
	settleLatest(t, tt, p)
	if len(clicks) != clicksBefore {
		t.Fatal("release-jump beyond slop triggered a click")
	}

	// Shift + left drag pans Target and Eye together.
	camBeforePan := s.Snapshot().Camera
	tt.HoldModifiers(ui.Shift)
	tt.PressButton(win(50, 50), 0, 1)
	tt.MoveTo(win(70, 40)) // dx=+20, dy=-10 in local DIPs
	tt.ReleaseButton(win(70, 40), 0)
	tt.HoldModifiers(0)
	settleLatest(t, tt, p)
	camPan := s.Snapshot().Camera
	// OrthoHeight=10 over box height 100 DIPs -> 0.1 world units per DIP.
	// Expected shift: right * (-20 * 0.1) + up * (-10 * 0.1), with initial basis right=+X, up=+Y
	// (basis rotated by orbit above; verify against panCamera formula).
	wantPan := panCamera(camBeforePan, 20, -10, 100)
	if math.Abs(float64(camPan.Target[0]-wantPan.Target[0])) > 1e-4 ||
		math.Abs(float64(camPan.Target[1]-wantPan.Target[1])) > 1e-4 ||
		math.Abs(float64(camPan.Target[2]-wantPan.Target[2])) > 1e-4 {
		t.Fatalf("pan target = %v, want %v", camPan.Target, wantPan.Target)
	}
	if camPan.Target == camBeforePan.Target {
		t.Fatal("pan did not move camera target")
	}

	// Wheel zoom in and out changes orthographic height and renders once per event.
	hBefore := s.Snapshot().Camera.OrthoHeight
	tt.Scroll(win(50, 50), 0, -40)
	settleLatest(t, tt, p)
	hIn := s.Snapshot().Camera.OrthoHeight
	if hIn >= hBefore {
		t.Fatalf("negative scrollDY should zoom in: OrthoHeight %v -> %v", hBefore, hIn)
	}

	tt.Scroll(win(50, 50), 0, 40)
	settleLatest(t, tt, p)
	if got := s.Snapshot().Camera.OrthoHeight; math.Abs(float64(got-hBefore)) > 1e-4 {
		t.Fatalf("zoom in then out OrthoHeight = %v, want ~%v", got, hBefore)
	}

	// PointerCancel during a small pending tap: no click, no later ghost moves.
	camBeforeCancel := s.Snapshot().Camera
	clicksBeforeCancel := len(clicks)
	tt.PressButton(win(30, 30), 0, 1)
	tt.MoveTo(win(32, 31))
	tt.CancelPress()
	tt.MoveTo(win(150, 150))
	tt.ReleaseButton(win(150, 150), 0)
	settleLatest(t, tt, p)
	if len(clicks) != clicksBeforeCancel || s.Snapshot().Camera != camBeforeCancel {
		t.Fatal("PointerCancel during pending tap leaked a click or camera change")
	}

	// PointerCancel mid-drag stops rotation and never clicks on later release.
	tt.PressButton(win(30, 30), 0, 1)
	tt.MoveTo(win(90, 60))
	tt.CancelPress()
	camAfterCancel := s.Snapshot().Camera
	tt.MoveTo(win(160, 90))
	tt.ReleaseButton(win(160, 90), 0)
	settleLatest(t, tt, p)
	if s.Snapshot().Camera != camAfterCancel {
		t.Fatal("pointer moved camera after PointerCancel")
	}
	if len(clicks) != clicksBeforeCancel {
		t.Fatal("PointerCancel followed by release fired a click")
	}

	// Pointer is reusable for a clean click after cancel.
	tt.ClickAt(win(40, 50))
	if len(clicks) != clicksBeforeCancel+1 {
		t.Fatal("click after PointerCancel did not fire")
	}

	// DPR 2 renders at 2x physical pixels while OnClick stays in local DIPs.
	tt.SetScale(2)
	settleLatest(t, tt, p)
	last := f.lastCall(t)
	if last.bounds.Dx() != 400 || last.bounds.Dy() != 200 {
		t.Fatalf("DPR 2 element render bounds = %v, want 400x200", last.bounds)
	}
	clicksBeforeDPR := len(clicks)
	tt.ClickAt(win(40, 50))
	tt.Frame()
	if len(clicks) != clicksBeforeDPR+1 ||
		math.Abs(float64(clicks[len(clicks)-1].x-40)) > 0.01 ||
		math.Abs(float64(clicks[len(clicks)-1].y-50)) > 0.01 {
		t.Fatalf("DPR 2 click coordinates = %v, want local (40, 50)", clicks)
	}
}

func TestExternalSessionChangeRequiresInvalidate(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tt := ui.NewTester(func() { c.View() }, 100, 80)
	defer tt.Close()
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	callsBefore := f.count()
	revBefore := f.lastSnapshot().Revision
	st := s.Snapshot().Style
	st.AtomRadiusScale = 2.5
	s.SetStyle(st)
	tt.Frame()
	if f.count() != callsBefore {
		t.Fatal("external session change rendered without Invalidate; expected explicit invalidation")
	}
	c.Invalidate()
	settleLatest(t, tt, p)
	if got := f.lastSnapshot().Revision; got <= revBefore {
		t.Fatalf("rendered snapshot revision = %d, want > %d", got, revBefore)
	}
	if f.lastSnapshot().Style.AtomRadiusScale != 2.5 {
		t.Fatalf("rendered snapshot style = %+v, want AtomRadiusScale 2.5", f.lastSnapshot().Style)
	}
}
