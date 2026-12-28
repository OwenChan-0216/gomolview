package mygoview

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	cameraAnimDuration = 160 * time.Millisecond
	cameraAnimTick     = 16 * time.Millisecond
)

type cameraAnimation struct {
	gen   uint64
	from  viewer.Camera
	to    viewer.Camera
	start time.Time
	ctx   *ui.Context
}

// Animating reports whether a Fit, Reset, or animated zoom camera animation is
// currently running. It reads a signal, so it can be passed directly to
// Disabled, for example Disabled(component.Animating).
func (c *Component) Animating() bool {
	return c.animating.Get() && !c.isClosed()
}

// ResetCamera animates the camera to Session.DefaultCamera(), keeping the
// current structure, representation, and selection. While an animation is
// running, new Fit or Reset requests are ignored. With Reduce Motion, no
// mounts, or after Close, the target is applied at once without animating.
// Call on the main thread.
func (c *Component) ResetCamera() {
	c.startCameraAnimation(func() viewer.Camera { return c.opts.Session.DefaultCamera() })
}

// FitCamera animates the camera to the viewport-aware fit of the current
// viewing direction, using the component's oldest valid mount dimensions (or
// a 1:1 fallback when unmounted). FitCamera preserves structure,
// representation, and selection and ignores overlapping requests. Call on the
// main thread.
func (c *Component) FitCamera() {
	width, height := c.viewportDIP()
	c.FitCameraToViewport(width, height)
}

// FitCameraToViewport is FitCamera with explicit viewport DIP dimensions.
// Non-positive or non-finite dimensions fall back to a 1:1 aspect ratio. Call
// on the main thread.
func (c *Component) FitCameraToViewport(width, height float32) {
	c.startCameraAnimation(func() viewer.Camera {
		return c.opts.Session.FittedCamera(width, height)
	})
}

// CancelCameraAnimation stops a running camera animation at its current frame
// and restores full-quality rendering on live mounts. It is a no-op when no
// animation is running. Call on the main thread.
func (c *Component) CancelCameraAnimation() {
	c.cancelCameraAnimation(true)
}

func (c *Component) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

func (c *Component) isAnimating() bool {
	if c.isClosed() {
		return false
	}
	return c.animating.Peek()
}

func (c *Component) startCameraAnimation(target func() viewer.Camera) {
	c.mu.Lock()
	busy := c.closed || c.anim != nil
	c.mu.Unlock()
	if busy {
		return
	}
	ctx, mounts := c.animationContextAndMounts()
	if ctx != nil && (ctx.Preferences().ReduceMotion || ctx.Instant()) {
		c.opts.Session.SetCamera(target())
		c.notifyCameraApplied(true)
		return
	}
	if ctx == nil {
		c.opts.Session.SetCamera(target())
		c.notifyCameraApplied(true)
		return
	}

	cam := &cameraAnimation{
		from:  c.opts.Session.Snapshot().Camera,
		to:    target(),
		start: ctx.Now(),
		ctx:   ctx,
	}
	c.mu.Lock()
	if c.closed || c.anim != nil {
		c.mu.Unlock()
		return
	}
	c.animGen++
	cam.gen = c.animGen
	c.anim = cam
	c.animCtx = ctx
	c.mu.Unlock()

	for _, p := range mounts {
		p.prepareForCameraAnimation()
	}
	c.animating.Set(true)
	c.scheduleCameraAnimTick(cam)
}

func (c *Component) animationContextAndMounts() (*ui.Context, []*presenter) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var best *presenter
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
		if p.ctxUI != nil && (best == nil || p.mountID < best.mountID) {
			best = p
		}
	}
	if best == nil || c.closed {
		return nil, mounts
	}
	return best.ctxUI, mounts
}

func (c *Component) mountsSnapshot() []*presenter {
	c.mu.Lock()
	defer c.mu.Unlock()
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	return mounts
}

func (c *Component) scheduleCameraAnimTick(cam *cameraAnimation) {
	cancel := cam.ctx.After(cameraAnimTick, func() {
		c.stepCameraAnimation(cam.gen)
	})
	c.mu.Lock()
	if !c.closed && c.anim != nil && c.anim.gen == cam.gen {
		c.animCancel = cancel
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	cancel()
}

func (c *Component) stepCameraAnimation(gen uint64) {
	c.mu.Lock()
	if c.closed || c.anim == nil || c.anim.gen != gen {
		c.mu.Unlock()
		return
	}
	anim := *c.anim
	c.animCancel = nil
	c.mu.Unlock()

	frac := float64(anim.ctx.Now().Sub(anim.start)) / float64(cameraAnimDuration)
	if frac >= 1 || math.IsNaN(frac) {
		c.mu.Lock()
		if c.anim != nil && c.anim.gen == gen {
			c.anim = nil
			c.animGen++
		}
		c.mu.Unlock()
		c.opts.Session.SetCamera(anim.to)
		if c.animating.Peek() {
			c.animating.Set(false)
		}
		c.notifyCameraApplied(true)
		return
	}

	eased := easeInOutCubic(min(max(frac, 0), 1))
	cam := viewer.InterpolateCamera(anim.from, anim.to, eased)
	c.opts.Session.SetCamera(cam)
	for _, p := range c.mountsSnapshot() {
		p.requestInteractiveFrame()
	}
	c.scheduleCameraAnimTick(&anim)
}

func (c *Component) cancelCameraAnimation(renderFull bool) {
	c.mu.Lock()
	cancel := c.animCancel
	c.animCancel = nil
	c.anim = nil
	c.animGen++
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if c.animating.Peek() {
		c.animating.Set(false)
	}
	if renderFull {
		for _, p := range c.mountsSnapshot() {
			p.requestFrame()
		}
	}
}

func (c *Component) notifyCameraApplied(fullQuality bool) {
	if fullQuality {
		for _, p := range c.mountsSnapshot() {
			p.requestFrame()
		}
	}
	c.notifyChangedMain()
}

func (c *Component) notifyChangedMain() {
	c.changes.Update(func(v uint64) uint64 { return v + 1 })
}

func (c *Component) mountRemovedMain() {
	c.mu.Lock()
	remaining := len(c.mounts)
	active := c.anim != nil
	c.mu.Unlock()
	if remaining == 0 && active {
		c.cancelCameraAnimation(false)
	}
}

func easeInOutCubic(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

func (p *presenter) prepareForCameraAnimation() {
	p.resetPointer()
	p.panMode = false
	p.interacting = false
	if p.idleCancel != nil {
		p.idleCancel()
		p.idleCancel = nil
	}
	p.mu.Lock()
	if p.pickCancel != nil {
		p.pickCancel()
		p.pickCancel = nil
	}
	p.pickSeq++
	p.mu.Unlock()
}
