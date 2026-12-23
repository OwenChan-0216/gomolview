package mygoview

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/viewer"
)

func finishGatedRenderAndSettle(t *testing.T, tt *ui.Tester, p *presenter, f *fakeRenderer) {
	t.Helper()
	f.mu.Lock()
	f.gated = false
	f.mu.Unlock()
	f.releaseAll()
	settleLatest(t, tt, p)
}

func assertInteractiveScale(t *testing.T, call *fakeCall, userScale float32) {
	t.Helper()
	scale := float64(call.opts.Scale)
	if scale <= 0 || scale > interactiveMaxScale || scale > float64(userScale) {
		t.Fatalf("interactive scale = %v, want in (0, min(%v, %v)]", scale, userScale, interactiveMaxScale)
	}
	w, h := float64(call.bounds.Dx()), float64(call.bounds.Dy())
	internalPx := w * h * scale * scale
	if internalPx > interactivePixelBudget*1.01 {
		t.Fatalf("interactive internal pixels = %.0f, want <= ~%d", internalPx, interactivePixelBudget)
	}
}

func assertSlotPoolBounded(t *testing.T, p *presenter) {
	t.Helper()
	if cap(p.slots) != bufferSlots || len(p.slots) > cap(p.slots) {
		t.Fatalf("slots len/cap = %d/%d, want bounded by %d", len(p.slots), cap(p.slots), bufferSlots)
	}
}

func TestInteractiveScalePolicy(t *testing.T) {
	cases := []struct {
		w, h      int
		userScale float32
		wantScale float64
	}{
		{w: 800, h: 600, userScale: 1, wantScale: 0.75},
		{w: 800, h: 600, userScale: 0.4, wantScale: 0.4},
		{w: 2000, h: 2000, userScale: 1, wantScale: math.Sqrt(0.25)},
	}
	for _, tc := range cases {
		got := float64(interactiveScale(tc.w, tc.h, tc.userScale))
		if math.Abs(got-tc.wantScale) > 1e-5 {
			t.Fatalf("interactiveScale(%d, %d, %v) = %v, want %v", tc.w, tc.h, tc.userScale, got, tc.wantScale)
		}
	}
}

func TestContinuousLargeDragPresentsIntermediateFramesWithoutStarvation(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	const userScale = 0.8
	c, err := New(Options{
		Session:       s,
		Renderer:      f,
		RenderOptions: viewer.RenderOptions{Scale: userScale, Quality: viewer.QualityInteractive},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View() }, 1000, 700)
	defer tt.Close()
	tt.SetScale(2) // 2000x1400 physical pixels = 2.8 MP
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)
	for len(f.started) > 0 {
		<-f.started
	}

	last := f.lastCall(t)
	if last.bounds.Dx() != 2000 || last.bounds.Dy() != 1400 || last.opts.Scale != userScale {
		t.Fatalf("initial render = %v scale %v, want full physical 2000x1400 at user scale %v", last.bounds, last.opts.Scale, userScale)
	}

	f.mu.Lock()
	f.gated = true
	f.mu.Unlock()

	tt.PressButton(ui.Point{X: 100, Y: 100}, 0, 1)
	tt.MoveTo(ui.Point{X: 140, Y: 120})
	call1 := awaitStarted(t, f)
	call1Seq := currentSeq(p)
	assertInteractiveScale(t, call1, userScale)
	if call1.bounds.Dx() != 2000 || call1.bounds.Dy() != 1400 {
		t.Fatalf("interactive dst bounds = %v, want full physical 2000x1400", call1.bounds)
	}
	if call1.opts.Scale >= userScale {
		t.Fatalf("high-DPI interactive scale = %v, want lower than user scale %v", call1.opts.Scale, userScale)
	}

	// Continuous large moves arrive faster than the idle delay. Total elapsed
	// simulated time exceeds interactiveIdleDelay, so no stationary render may
	// fire and the in-flight slow frame must not be canceled.
	callsBeforeBurst := f.count()
	for i := 1; i <= 40; i++ {
		tt.MoveTo(ui.Point{X: 140 + float32(i*15), Y: 120 + float32(i*9)})
		if !p.interacting {
			t.Fatalf("idle timer fired during continuous input at move %d (elapsed %v)", i, tt.Now())
		}
	}
	if call1.ctx.Err() != nil {
		t.Fatalf("in-flight interactive render canceled by pointer moves: %v", call1.ctx.Err())
	}
	if got := f.count(); got != callsBeforeBurst {
		t.Fatalf("renders started during burst = %d, want still blocked on first (%d)", got, callsBeforeBurst)
	}
	if !p.interacting {
		t.Fatal("idle timer fired during continuous input; still interacting expected")
	}

	seqAfterMoves := currentSeq(p)
	p.mu.Lock()
	pendingSeq := uint64(0)
	pendingScale := float32(0)
	if p.pending != nil {
		pendingSeq = p.pending.seq
		pendingScale = p.pending.opts.Scale
	}
	p.mu.Unlock()
	if pendingSeq != seqAfterMoves {
		t.Fatalf("pending seq = %d, want latest coalesced seq %d", pendingSeq, seqAfterMoves)
	}
	if pendingScale > interactiveMaxScale || pendingScale > userScale {
		t.Fatalf("pending interactive scale = %v", pendingScale)
	}

	// In-flight frame completes: it must be presented on the main thread even
	// though many newer interactive requests arrived meanwhile.
	f.release(call1)
	waitPostedSeq(t, p, call1Seq)
	tt.Frame()
	if p.appliedSeq != call1Seq {
		t.Fatalf("in-flight interactive frame was starved/dropped: appliedSeq=%d, want %d (currentSeq=%d)", p.appliedSeq, call1Seq, seqAfterMoves)
	}
	assertCenterPixel(t, tt, call1.color)
	if bw, bh := p.bitmap.Size(); bw != 2000 || bh != 1400 {
		t.Fatalf("interactive bitmap size = %dx%d, want full physical 2000x1400", bw, bh)
	}

	// Only the latest pending move started rendering (middle requests coalesced).
	call2 := awaitStarted(t, f)
	call2Seq := currentSeq(p)
	if got := f.count(); got != callsBeforeBurst+1 {
		t.Fatalf("Render calls = %d, want %d (pending moves must coalesce to latest)", got, callsBeforeBurst+1)
	}
	if call2.rev <= call1.rev {
		t.Fatalf("second render snapshot revision = %d, want newer than %d", call2.rev, call1.rev)
	}
	assertInteractiveScale(t, call2, userScale)

	// Keep moving during the second in-flight render, then let it complete and
	// present as a second intermediate update before pointer release.
	for i := 41; i <= 60; i++ {
		tt.MoveTo(ui.Point{X: 140 + float32(i*15), Y: 120 + float32(i*9)})
		if !p.interacting {
			t.Fatalf("idle timer fired during second continuous burst at move %d", i)
		}
	}
	if call2.ctx.Err() != nil {
		t.Fatalf("second in-flight interactive render canceled by pointer moves: %v", call2.ctx.Err())
	}
	f.release(call2)
	waitPostedSeq(t, p, call2Seq)
	tt.Frame()
	if p.appliedSeq != call2Seq {
		t.Fatalf("second intermediate frame not presented: appliedSeq=%d, want %d", p.appliedSeq, call2Seq)
	}
	assertCenterPixel(t, tt, call2.color)
	assertSlotPoolBounded(t, p)

	// Release ends interaction: full-quality render at the user's configured Scale.
	tt.ReleaseButton(ui.Point{X: 1040, Y: 660}, 0)
	if p.pressed {
		t.Fatal("pointer still marked pressed after release")
	}
	if p.interacting {
		t.Fatal("presenter still interacting after release")
	}
	finishGatedRenderAndSettle(t, tt, p, f)

	finalCall := f.lastCall(t)
	if finalCall.opts.Scale != userScale {
		t.Fatalf("final render scale = %v, want user scale %v", finalCall.opts.Scale, userScale)
	}
	if finalCall.bounds.Dx() != 2000 || finalCall.bounds.Dy() != 1400 {
		t.Fatalf("final render bounds = %v, want 2000x1400", finalCall.bounds)
	}
	assertCenterPixel(t, tt, finalCall.color)

	if got := f.uniqueDstsForSize(2000, 1400); got > bufferSlots {
		t.Fatalf("distinct RGBA buffers for physical size = %d, want <= %d", got, bufferSlots)
	}
	assertSlotPoolBounded(t, p)
	if f.maxInFlight() != 1 {
		t.Fatalf("max concurrent Render calls = %d, want 1", f.maxInFlight())
	}
}

func TestStationaryInputRestoresFullScaleBeforeRelease(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(false, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	tt := ui.NewTester(func() { c.View() }, 900, 700)
	defer tt.Close()
	tt.SetScale(2) // 1800x1400 = 2.52 MP physical
	p := onlyPresenter(t, c)
	settleLatest(t, tt, p)

	tt.PressButton(ui.Point{X: 100, Y: 100}, 0, 1)
	tt.MoveTo(ui.Point{X: 160, Y: 130})
	settleLatest(t, tt, p)

	interactiveCall := f.lastCall(t)
	assertInteractiveScale(t, interactiveCall, 1)
	if interactiveCall.opts.Scale >= 1 {
		t.Fatalf("interactive scale = %v, want < 1 at high DPI", interactiveCall.opts.Scale)
	}
	if !p.interacting {
		t.Fatal("presenter should be interacting during drag")
	}

	// Pause shorter than the remaining timer delay: still interactive, no extra render.
	nextTimer, ok := tt.NextTimer()
	if !ok {
		t.Fatal("expected a pending idle timer during drag")
	}
	if nextTimer > 64*time.Millisecond {
		tt.Advance(nextTimer - 48*time.Millisecond)
	}
	if !p.interacting {
		t.Fatal("short pause exited interaction before idle timer deadline")
	}

	// Remaining idle delay expires: full-quality frame renders while still pressed.
	seqBeforeIdle := currentSeq(p)
	tt.Advance(interactiveIdleDelay + 64*time.Millisecond)
	if got := currentSeq(p); got <= seqBeforeIdle {
		t.Fatalf("idle timer did not request a stationary render: seq stayed %d", got)
	}
	settleLatest(t, tt, p)
	stationaryCall := f.lastCall(t)
	if stationaryCall.opts.Scale != 1 {
		t.Fatalf("stationary render scale = %v, want full user scale 1", stationaryCall.opts.Scale)
	}
	if p.interacting {
		t.Fatal("presenter still interacting after stationary timeout")
	}
	if !p.pressed {
		t.Fatal("stationary timeout should not release pointer")
	}

	// A new move while still pressed returns to interactive resolution.
	tt.MoveTo(ui.Point{X: 220, Y: 180})
	settleLatest(t, tt, p)
	resumedCall := f.lastCall(t)
	assertInteractiveScale(t, resumedCall, 1)
	if !p.interacting {
		t.Fatal("new move after stationary pause should resume interaction")
	}

	tt.ReleaseButton(ui.Point{X: 220, Y: 180}, 0)
	settleLatest(t, tt, p)
	if got := f.lastCall(t).opts.Scale; got != 1 {
		t.Fatalf("release after resumed interaction scale = %v, want 1", got)
	}

	// Scroll bursts also use interactive scale and crisp up once stationary.
	tt.Scroll(ui.Point{X: 300, Y: 200}, 0, -30)
	settleLatest(t, tt, p)
	assertInteractiveScale(t, f.lastCall(t), 1)
	tt.Advance(interactiveIdleDelay + time.Millisecond)
	settleLatest(t, tt, p)
	if got := f.lastCall(t).opts.Scale; got != 1 {
		t.Fatalf("post-scroll stationary scale = %v, want 1", got)
	}
}

func TestUnmountDuringInteractiveDragCancelsAndStopsTimers(t *testing.T) {
	s := newSession(t)
	f := newFakeRenderer(true, true)
	c, err := New(Options{Session: s, Renderer: f})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	defer f.releaseAll()
	visible := ui.NewSignal(true)

	tt := ui.NewTester(func() {
		ui.Show(visible.Get, func() { c.View() })
	}, 1200, 800)
	defer tt.Close()
	p := onlyPresenter(t, c)
	initial := awaitStarted(t, f)
	f.release(initial)
	settleLatest(t, tt, p)
	for len(f.started) > 0 {
		<-f.started
	}

	tt.PressButton(ui.Point{X: 100, Y: 100}, 0, 1)
	tt.MoveTo(ui.Point{X: 200, Y: 160})
	inFlight := awaitStarted(t, f)
	tt.MoveTo(ui.Point{X: 300, Y: 220})

	visible.Set(false)
	tt.Frame()

	if inFlight.ctx.Err() == nil {
		t.Fatal("unmount did not cancel in-flight interactive render")
	}
	waitWorkerDone(t, p)
	if mountedCount(c) != 0 {
		t.Fatalf("mounts after unmount = %d, want 0", mountedCount(c))
	}
	callsAtUnmount := f.count()
	tt.Advance(interactiveIdleDelay * 4)
	tt.Frame()
	if got := f.count(); got != callsAtUnmount {
		t.Fatalf("render calls after unmount and idle advance = %d, want %d", got, callsAtUnmount)
	}
}
