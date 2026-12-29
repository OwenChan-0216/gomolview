package mygoview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/internal/icons"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	// MinViewportWidthDIP is the default minimum viewport width in DIPs.
	MinViewportWidthDIP = 360
	// MinViewportHeightDIP is the default minimum viewport height in DIPs.
	MinViewportHeightDIP = 214

	defaultClickSlopDIP    = 4
	maxDimensionPx         = 16384
	bufferSlots            = 2
	interactivePixelBudget = 1_000_000
	interactiveMaxScale    = 0.75
	interactiveIdleDelay   = 150 * time.Millisecond
)

// ErrNilSession reports Options without a Session.
var ErrNilSession = errors.New("mygoview: nil session")

// ErrNilRenderer reports Options without a FrameRenderer.
var ErrNilRenderer = errors.New("mygoview: nil frame renderer")

// Options configures a Component.
type Options struct {
	// Session is the shared viewer session rendered by the component.
	// The component never closes or replaces the session.
	Session *viewer.Session
	// Renderer renders snapshots synchronously on the component's single
	// worker goroutine.
	Renderer FrameRenderer
	// RenderOptions are passed to Renderer on every frame. A Scale outside
	// (0, 1] defaults to 1. Destination bounds are always full physical size;
	// during interaction Scale is capped and reduced to an internal pixel
	// budget, and the configured Scale is restored once stationary or on release.
	// When RenderOptions is non-zero it takes precedence over Theme.RenderOptions;
	// leave it zero to use Theme.RenderOptions (or DefaultTheme.RenderOptions).
	RenderOptions viewer.RenderOptions
	// Theme optionally sets the initial scene palette, canvas background, and
	// viewport overlay colors. A zero Theme keeps the session's current palette
	// and uses DefaultTheme's overlay and render options (unless RenderOptions
	// is non-zero); a non-zero Theme applies its ScenePalette to Session.
	Theme Theme
	// ClickSlop is the maximum pointer travel in DIPs that still counts as
	// a click rather than a drag. Values <= 0 default to 4 DIPs.
	ClickSlop float32
	// OnClick runs on the main thread for a primary-button release that
	// neither dragged nor canceled. x and y are local DIP coordinates in
	// the component's box. Nil disables click callbacks.
	OnClick func(x, y float32)
	// Picker casts click rays for default atom and bond selection. When nil
	// and Renderer implements Picker (as *viewer.Renderer does), Renderer is
	// used. A plain click replaces the selection (a picked bond selects both
	// endpoints); Ctrl+click toggles the picked atoms in the selection. Neither
	// moves the camera.
	Picker Picker
	// OnPick runs on the main thread after a click pick finishes and is not
	// stale or canceled. found reports whether the ray hit an object; on a
	// hit the default selection update has already been applied. Pick and
	// selection errors skip OnPick. Nil disables the callback.
	OnPick func(result viewer.PickResult, found bool)
}

// Component adapts a viewer.Session and a FrameRenderer to a native MyGo
// element presented through ui.Bitmap. A Component may be mounted more than
// once; each mount has its own single render worker and bounded buffers.
// Bitmap.Update and all MyGo element operations run on the main thread.
type Component struct {
	mu             sync.Mutex
	opts           Options
	theme          Theme
	paletteApplied bool
	overlayTheme   *ui.Signal[OverlayTheme]
	mounts         map[*presenter]struct{}
	mountSeq       uint64
	closed         bool
	changes        ui.Signal[uint64]
	animating      ui.Signal[bool]
	fullScreen     ui.Signal[bool]

	anim       *cameraAnimation
	animCancel func()
	animCtx    *ui.Context
	animGen    uint64
}

// New creates a Component from opts. The caller owns Session and Renderer.
// If opts.Theme is non-zero, its normalized ScenePalette is applied to Session
// before New returns; a palette error leaves Session unchanged and returns nil,
// error. New never closes Session or Renderer.
func New(opts Options) (*Component, error) {
	if opts.Session == nil {
		return nil, ErrNilSession
	}
	if opts.Renderer == nil {
		return nil, ErrNilRenderer
	}
	if opts.Picker == nil {
		if picker, ok := opts.Renderer.(Picker); ok {
			opts.Picker = picker
		}
	}

	themeProvided := opts.Theme != (Theme{})
	theme := normalizeTheme(opts.Theme)
	if opts.RenderOptions != (viewer.RenderOptions{}) {
		theme.RenderOptions = normalizeRenderOptions(opts.RenderOptions)
	}
	if err := validateRenderOptions(theme.RenderOptions); err != nil {
		return nil, err
	}
	if themeProvided {
		if err := opts.Session.SetScenePalette(theme.ScenePalette); err != nil {
			return nil, fmt.Errorf("mygoview: set scene palette: %w", err)
		}
	}
	opts.RenderOptions = theme.RenderOptions
	opts.Theme = theme
	if opts.ClickSlop <= 0 {
		opts.ClickSlop = defaultClickSlopDIP
	}
	return &Component{
		opts:           opts,
		theme:          theme,
		paletteApplied: themeProvided,
		overlayTheme:   ui.NewSignal(theme.Overlay),
		mounts:         make(map[*presenter]struct{}),
	}, nil
}

// View builds a native ui.Bitmap-backed element in the current MyGo view
// context and mounts a presenter for it. The element is the minimal embedded
// viewport: it renders the chemical scene plus small in-viewport overlays:
// a vertical icon-only button group in the top-right corner (Reset view, Fit
// Camera, Clear Selection, Enter fullscreen), a vertical icon-only button group
// in the bottom-right corner (Zoom in, Zoom out), a measurement summary
// (distance, angle, or dihedral of the most recent 2, 3, or 4 selected atoms)
// in the bottom-left, and a keyboard atom-roaming HUD in the top-left while
// roaming is active. Each overlay button is 28x28 DIP with an accessible name,
// tooltip, key, and Lucide icon; all six ignore clicks and handler calls while a
// camera animation is running, without losing keyboard focus.
//
// Reset view animates the camera to its default hard-reset orientation and
// fitted zoom (immediately with Reduce Motion) while keeping structure,
// representation, and selection. Fit Camera animates a viewport-aware fit that
// preserves viewing direction and selection. Clear Selection clears the atom
// selection and exits atom roaming without moving the camera. Zoom in and Zoom
// out animate orthographic OrthoHeight (or perspective Eye distance) over the
// 160 ms camera animation to zoomCamera endpoints exp(∓0.24) per click
// (equivalent to wheel scrollDY ∓120) without moving Target or the viewing
// direction, rendering at interactive pixel budget during ticks and restoring
// full quality at the endpoint. Overlapping zoom or other camera animation
// requests are ignored; with Reduce Motion the target applies immediately.
// Viewport button clicks never reach canvas picking or OnClick.
//
// The fullscreen button and F11 only toggle the Component's fullscreen request
// state (Enter fullscreen / Maximize when off, Exit fullscreen / Minimize when
// on). The host shell observes FullScreen to drive system fullscreen and panel
// visibility; switching fullscreen never resets camera or selection.
//
// Application chrome such as representation buttons, supercell controls,
// structure summaries, and trajectory/vibration controls belongs to Controls,
// TimelineControls, or the host shell (typically in a side panel) and is not
// added here.
//
// Mouse wheel zooms immediately, primary-button drag orbits, and Shift+drag
// pans. When the viewport or an overlay inside it has focus (and no camera
// animation is running):
//   - Arrow keys or W/A/S/D pan (W/A/S/D match Up/Left/Down/Right) with the
//     shared 160 ms camera animation.
//   - I/J/K/L orbit (J/L yaw left/right, I/K pitch up/down with Eye rising on I)
//     with the same 160 ms camera animation.
//   - F5 runs Reset view; Ctrl+F runs Fit Camera.
//   - Ctrl+Equal (Shift allowed, i.e. Ctrl++) or Ctrl+NumpadAdd zooms in with
//     the animated Zoom in step; Ctrl+Minus or Ctrl+NumpadSubtract zooms out.
//   - F11 toggles the viewport fullscreen request state.
//   - Esc clears all selected atoms and the roam cursor, and exits keyboard
//     roaming. When nothing is selected and roaming is inactive, Esc is left
//     to the host shell (so it can leave system fullscreen).
//
// Keyboard pan/orbit keys compute one fixed-step endpoint from the current
// camera and run the shortest-path 160 ms animation with interactive rendering,
// applying immediately under Reduce Motion. Keys pressed during an animation
// (including held-key auto-repeat) are ignored rather than queued, so overlap
// never accumulates. Wheel zoom and pointer drag pan/orbit stay immediate.
//
// Keyboard atom roaming starts with Tab while the viewport box itself has
// focus: Tab steps forward and Shift+Tab backward through Structure().Atoms in
// stable order (wrapping around, starting at the first atom on Tab and the last
// on Shift+Tab), moving both the shared 3D cyan session cursor and the top-left
// HUD in sync without changing the current selection. Enter applies
// SelectionToggle on the cursor atom only and keeps the roam cursor: other
// selected atoms are kept and Active follows viewer selection rules so
// measurements stay consistent. The top-left HUD shows the cursor atom's
// 1-based index/total, ID, element symbol, selected state, and key hints.
// Pressing Esc exits roaming and releases the next Tab to normal MyGo focus
// traversal (no keyboard trap); Tab on an overlay button also uses normal
// focus traversal. Pressing the mouse on the canvas, Clear Selection, or
// unmount/Close clears both the Session cursor and roam state; an invalid or
// empty structure also clears both. Same-epoch trajectory frame switches keep
// the cursor on the same atom identity so it follows the moved geometry, and
// ModelEpoch changes clear it via the Session.
//
// The default style fills its parent with MinWidth(MinViewportWidthDIP) and
// MinHeight(MinViewportHeightDIP), and can be extended on the returned
// element. A caller can override those minimums explicitly, for example with
// .Style(style.MinWidth(0), style.MinHeight(0)). Cleanup runs when MyGo
// disposes the element's scope (for example when removed or when the window
// closes). Calling View on a closed Component returns an inert box. Target
// sizes beyond 16384 physical pixels on either axis are not rendered.
func (c *Component) View() ui.Element {
	p := c.newPresenter()
	rootStyle := []style.Attr{
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.MinWidth(MinViewportWidthDIP),
		style.MinHeight(MinViewportHeightDIP),
	}
	if p == nil {
		return ui.Box().Style(rootStyle...)
	}

	el := ui.Box().Style(rootStyle...).Focusable()
	p.el = el
	p.bitmap = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))

	sizeReader := el.Size()
	scaleReader := p.ctxUI.Scale()
	ui.Watch(func() viewport {
		s := sizeReader.Get()
		return viewport{w: s.Width, h: s.Height, dpr: scaleReader.Get() * p.ctxUI.Zoom()}
	}, func(v, _ viewport) {
		p.vp = v
		vp := v
		p.vpDIP.Store(&vp)
		p.hudMaxWidth.Set(hudMaxWidthDIP(v.w))
		p.requestFrame()
	})

	el.Draw(func(paint *ui.Painter, r ui.Rect) {
		if p.hasFrame && p.bitmap != nil {
			paint.Image(p.bitmap, r, ui.FillBox)
		}
	})
	el.OnPointer(p.onPointer)
	el.OnScroll(p.onScroll)
	el.OnKey(p.onKey)
	el.OnFocus(func(on bool) {
		if on {
			p.tabReleased = false
		}
	})
	el.Children(p.overlayChildren)

	ui.OnCleanup(func() {
		p.stop()
		p.teardownMain()
		c.removeMount(p)
		c.mountRemovedMain()
	})
	go p.runWorker()
	return el
}

const (
	viewportOverlayMarginDIP = 8
	viewportOverlayGapDIP    = 6
	viewportButtonSizeDIP    = 28
)

func hudMaxWidthDIP(viewportWidth float32) float32 {
	reserved := float32(2*viewportOverlayMarginDIP + viewportButtonSizeDIP + 2*viewportOverlayGapDIP)
	return max(0, viewportWidth-reserved)
}

func (p *presenter) hudBoxStyle() style.Attr {
	return style.Of(
		style.MinWidth(0),
		style.MaxWidth(p.hudMaxWidth),
		style.Overflow(style.Clip),
		style.Padding(4, 8),
		style.Radius(4),
		style.Background(func() style.Color { return p.owner.overlayTheme.Get().Background }),
	)
}

func (p *presenter) hudTextColor(alpha float32) func() style.Color {
	return func() style.Color { return p.owner.overlayTheme.Get().Foreground.Alpha(alpha) }
}

func (p *presenter) overlayChildren() {
	ui.Column().Style(
		style.Position(style.Absolute),
		style.Top(viewportOverlayMarginDIP),
		style.Right(viewportOverlayMarginDIP),
		style.Gap(viewportOverlayGapDIP),
	).PassThrough(true).Children(func() {
		p.overlayIconButton("Reset view", "reset-view", icons.RotateCcw, p.resetView)
		p.overlayIconButton("Fit Camera", "fit-camera", icons.Focus, p.fitView)
		p.overlayIconButton("Clear Selection", "clear-selection", icons.Eraser, p.clearSelection)
		p.overlayFullScreenButton()
	})

	ui.Column().Style(
		style.Position(style.Absolute),
		style.Right(viewportOverlayMarginDIP),
		style.Bottom(viewportOverlayMarginDIP),
		style.Gap(viewportOverlayGapDIP),
	).PassThrough(true).Children(func() {
		p.overlayIconButton("Zoom in", "zoom-in", icons.ZoomIn, func() {
			p.zoomBy(-zoomButtonScrollStep)
		})
		p.overlayIconButton("Zoom out", "zoom-out", icons.ZoomOut, func() {
			p.zoomBy(zoomButtonScrollStep)
		})
	})

	ui.Show(func() bool { return p.measurementText() != "" }, func() {
		ui.Box().PassThrough(true).Style(
			style.Position(style.Absolute),
			style.Left(viewportOverlayMarginDIP),
			style.Bottom(viewportOverlayMarginDIP),
			p.hudBoxStyle(),
		).Children(func() {
			ui.Text(p.measurementText).Style(
				style.FontSize(12),
				style.TextColor(p.hudTextColor(1)),
				style.MinWidth(0),
				style.SingleLine(true),
				style.Overflow(style.Clip),
			)
		})
	})

	ui.Show(func() bool { return p.roamText() != "" }, func() {
		ui.Box().PassThrough(true).Style(
			style.Position(style.Absolute),
			style.Left(viewportOverlayMarginDIP),
			style.Top(viewportOverlayMarginDIP),
			p.hudBoxStyle(),
		).Children(func() {
			ui.Column().PassThrough(true).Style(
				style.Gap(2),
				style.MinWidth(0),
				style.Overflow(style.Clip),
			).Children(func() {
				ui.Text(p.roamText).Style(
					style.FontSize(12),
					style.TextColor(p.hudTextColor(1)),
					style.MinWidth(0),
					style.SingleLine(true),
					style.Overflow(style.Clip),
				)
				ui.Text(roamHintText).Style(
					style.FontSize(11),
					style.TextColor(p.hudTextColor(0.82)),
					style.MinWidth(0),
					style.SingleLine(true),
					style.Overflow(style.Clip),
				)
			})
		})
	})
}

func (p *presenter) overlayButtonStyle() style.Attr {
	return style.Dynamic(func() style.Attr {
		return overlayButtonColorStyle(p.owner.overlayTheme.Get())
	})
}

func (p *presenter) overlayIconButton(label, key string, icon *ui.SVG, onClick func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Key(key).Style(
		overlayButtonBaseStyle(),
		p.overlayButtonStyle(),
	).OnClick(onClick).Children(func() {
		ui.Icon(icon).Style(style.Width(16), style.Height(16))
	})
}

func (p *presenter) resetView() {
	if p.owner.isAnimating() || p.stopped() {
		return
	}
	p.resetPointer()
	p.interacting = false
	if p.idleCancel != nil {
		p.idleCancel()
		p.idleCancel = nil
	}
	p.owner.ResetCamera()
}

func (p *presenter) fitView() {
	if p.owner.isAnimating() || p.stopped() {
		return
	}
	p.resetPointer()
	p.interacting = false
	if p.idleCancel != nil {
		p.idleCancel()
		p.idleCancel = nil
	}
	p.owner.FitCamera()
	p.owner.notifyChangedMain()
}

func (p *presenter) clearSelection() {
	if p.owner.isAnimating() || p.stopped() {
		return
	}
	p.clearRoamCursorMain()
	p.session.ClearSelection()
	p.requestFramesAndNotify()
}

// zoomBy animates the camera to zoomCamera(base, scrollDY) over the shared
// 160 ms camera animation. Overlapping requests are ignored; Reduce Motion (or
// an unmounted presenter) applies the endpoint immediately at full quality.
func (p *presenter) zoomBy(scrollDY float32) {
	if p.owner.isAnimating() || p.stopped() || scrollDY == 0 {
		return
	}
	base := p.session.Snapshot().Camera
	target := zoomCamera(base, scrollDY)
	p.owner.startCameraAnimation(func() viewer.Camera { return target })
}

func (p *presenter) stopped() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// viewportDIP returns the DIP width and height of a mounted viewport for
// camera fitting. When multiple mounts exist it deterministically chooses the
// live mount with the lowest mount ID among those reporting positive finite
// dimensions (a remounted view gets a fresh higher ID), and returns (0, 0)
// when no mount is usable. Sizes are published through an atomic pointer from the main-thread
// layout watch, so this helper is free of data races on p.vp.
func (c *Component) viewportDIP() (float32, float32) {
	c.mu.Lock()
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	c.mu.Unlock()

	var best *presenter
	var bestVP *viewport
	for _, p := range mounts {
		vp := p.vpDIP.Load()
		if vp == nil || !(vp.w > 0) || !(vp.h > 0) ||
			math.IsInf(float64(vp.w), 0) || math.IsInf(float64(vp.h), 0) {
			continue
		}
		if best == nil || p.mountID < best.mountID {
			best, bestVP = p, vp
		}
	}
	if best == nil {
		return 0, 0
	}
	return bestVP.w, bestVP.h
}

// Invalidate schedules a new render on the main thread for every mounted
// view, without changing the camera, and notifies Controls views observing
// this component. Call it after mutating the session from outside the
// component (such as SetStyle or SetSelection), because Session does not push
// change notifications. It is safe to call from any goroutine. Invalidate does
// not refresh charts drawn by the host or Agent outside this Component, even
// after SetTheme.
func (c *Component) Invalidate() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	c.mu.Unlock()
	if len(mounts) == 0 {
		return
	}
	mounts[0].ctxUI.Post(func() {
		c.changes.Update(func(v uint64) uint64 { return v + 1 })
	})
	for _, p := range mounts {
		p.ctxUI.Post(p.requestFrame)
	}
}

// Close cancels pending and in-flight renders of all mounts, cancels any
// running camera animation timer, and prevents new mounts from starting
// workers. It is idempotent and safe to call from any goroutine; MyGo elements
// and their pixels are released on the main thread.
func (c *Component) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	mounts := make([]*presenter, 0, len(c.mounts))
	for p := range c.mounts {
		mounts = append(mounts, p)
	}
	clear(c.mounts)
	c.anim = nil
	c.animGen++
	animCtx := c.animCtx
	c.mu.Unlock()
	if animCtx != nil {
		animCtx.Post(func() {
			c.cancelCameraAnimation(false)
		})
	}
	for _, p := range mounts {
		p.stop()
		p.ctxUI.Post(p.teardownMain)
	}
}

func (c *Component) newPresenter() *presenter {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	ctxUI := ui.Current()
	baseCtx, baseCancel := context.WithCancel(context.Background())
	measurer, _ := any(c.opts.Session).(geometryMeasurer)
	c.mountSeq++
	p := &presenter{
		owner:       c,
		mountID:     c.mountSeq,
		ctxUI:       ctxUI,
		session:     c.opts.Session,
		renderer:    c.opts.Renderer,
		picker:      c.opts.Picker,
		measurer:    measurer,
		onClick:     c.opts.OnClick,
		onPick:      c.opts.OnPick,
		clickSlop:   c.opts.ClickSlop,
		hudMaxWidth: ui.NewSignal(hudMaxWidthDIP(MinViewportWidthDIP)),
		baseCtx:     baseCtx,
		baseCancel:  baseCancel,
		stopCh:      make(chan struct{}),
		wake:        make(chan struct{}, 1),
		slots:       make(chan *image.RGBA, bufferSlots),
		workerDone:  make(chan struct{}),
		jobPosted:   make(chan uint64, 64),
	}
	p.setRenderOptions(c.opts.RenderOptions)
	p.slots <- nil
	p.slots <- nil
	c.mounts[p] = struct{}{}
	return p
}

func (c *Component) removeMount(p *presenter) {
	c.mu.Lock()
	delete(c.mounts, p)
	c.mu.Unlock()
}

type viewport struct {
	w, h, dpr float32
}

type renderJob struct {
	seq         uint64
	ctx         context.Context
	cancel      context.CancelFunc
	snapshot    viewer.Snapshot
	opts        viewer.RenderOptions
	w, h        int
	interactive bool
}

type presenter struct {
	owner       *Component
	mountID     uint64
	vpDIP       atomic.Pointer[viewport]
	ctxUI       *ui.Context
	el          ui.Element
	session     *viewer.Session
	renderer    FrameRenderer
	picker      Picker
	measurer    geometryMeasurer
	renderOpts  atomic.Pointer[viewer.RenderOptions]
	hudMaxWidth *ui.Signal[float32]
	onClick     func(x, y float32)
	onPick      func(result viewer.PickResult, found bool)
	clickSlop   float32

	baseCtx    context.Context
	baseCancel context.CancelFunc
	stopCh     chan struct{}
	wake       chan struct{}
	// slots holds exactly bufferSlots tokens as free-buffer entries (nil or
	// reusable *image.RGBA). Tokens live outside slots only while held by the
	// worker, by an un-run deliver closure, or in p.presented when non-nil.
	slots      chan *image.RGBA
	workerDone chan struct{}
	jobPosted  chan uint64

	// Fields below are guarded by mu.
	mu             sync.Mutex
	closed         bool
	seq            uint64
	pending        *renderJob
	activeCancel   context.CancelFunc
	activeInteract bool
	pickSeq        uint64
	pickCancel     context.CancelFunc
	pickErr        error
	pickDone       chan struct{}

	// Main-thread-only fields below are touched only on the main thread.
	vp          viewport
	appliedSeq  uint64
	presented   *image.RGBA
	bitmap      *ui.Bitmap
	hasFrame    bool
	mainCleaned bool
	interacting bool
	idleCancel  func()
	roam        ui.Signal[roamCursorState]
	tabReleased bool

	pressed  bool
	dragging bool
	panMode  bool
	pressX   float32
	pressY   float32
	lastX    float32
	lastY    float32
}

func (p *presenter) requestFrame() {
	p.scheduleFrame(false)
}

func (p *presenter) requestInteractiveFrame() {
	p.scheduleFrame(true)
}

func (p *presenter) setRenderOptions(opts viewer.RenderOptions) {
	p.renderOpts.Store(&opts)
}

func (p *presenter) renderOptions() viewer.RenderOptions {
	if opts := p.renderOpts.Load(); opts != nil {
		return *opts
	}
	return viewer.RenderOptions{Scale: 1}
}

func (p *presenter) scheduleFrame(interactive bool) {
	w, h := p.physicalSize()
	if w <= 0 || h <= 0 || w > maxDimensionPx || h > maxDimensionPx {
		return
	}
	opts := p.renderOptions()
	if interactive {
		opts.Scale = interactiveScale(w, h, opts.Scale)
	}
	job := &renderJob{
		snapshot:    p.session.Snapshot(),
		opts:        opts,
		w:           w,
		h:           h,
		interactive: interactive,
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.seq++
	job.seq = p.seq
	job.ctx, job.cancel = context.WithCancel(p.baseCtx)
	if p.activeCancel != nil && (!interactive || !p.activeInteract) {
		p.activeCancel()
	}
	if p.pending != nil {
		p.pending.cancel()
	}
	p.pending = job
	p.mu.Unlock()

	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func interactiveScale(w, h int, userScale float32) float32 {
	scale := math.Min(float64(userScale), interactiveMaxScale)
	if w > 0 && h > 0 {
		budgetScale := math.Sqrt(float64(interactivePixelBudget) / (float64(w) * float64(h)))
		scale = math.Min(scale, budgetScale)
	}
	return float32(scale)
}

func (p *presenter) physicalSize() (int, int) {
	if p.vp.dpr <= 0 || p.vp.w <= 0 || p.vp.h <= 0 {
		return 0, 0
	}
	w := math.Round(float64(p.vp.w * p.vp.dpr))
	h := math.Round(float64(p.vp.h * p.vp.dpr))
	if w > math.MaxInt32 || h > math.MaxInt32 {
		return 0, 0
	}
	return int(w), int(h)
}

func (p *presenter) stop() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.pending = nil
	if p.pickCancel != nil {
		p.pickCancel()
		p.pickCancel = nil
	}
	p.mu.Unlock()

	p.baseCancel()
	close(p.stopCh)
}

func (p *presenter) teardownMain() {
	if p.mainCleaned {
		return
	}
	p.mainCleaned = true
	if p.idleCancel != nil {
		p.idleCancel()
		p.idleCancel = nil
	}
	p.interacting = false
	p.resetPointer()
	if p.clearRoamCursorMain() {
		for _, m := range p.owner.mountsSnapshot() {
			if m != p {
				m.requestFrame()
			}
		}
	}
	p.tabReleased = false
	p.presented = nil
	p.bitmap = nil
	p.hasFrame = false
}

func (p *presenter) runWorker() {
	defer close(p.workerDone)
	for {
		select {
		case <-p.stopCh:
			return
		case <-p.wake:
		}
		for {
			select {
			case <-p.stopCh:
				return
			default:
			}
			p.mu.Lock()
			job := p.pending
			p.pending = nil
			if job != nil {
				p.activeCancel = job.cancel
				p.activeInteract = job.interactive
			} else {
				p.activeCancel = nil
				p.activeInteract = false
			}
			p.mu.Unlock()
			if job == nil {
				break
			}
			p.renderOne(job)
		}
	}
}

func (p *presenter) renderOne(job *renderJob) {
	if job.ctx.Err() != nil {
		job.cancel()
		return
	}
	var buf *image.RGBA
	select {
	case <-p.stopCh:
		job.cancel()
		return
	case <-job.ctx.Done():
		job.cancel()
		return
	case buf = <-p.slots:
	}
	if job.ctx.Err() != nil {
		job.cancel()
		p.slots <- buf
		return
	}

	rect := image.Rect(0, 0, job.w, job.h)
	if buf == nil || buf.Bounds() != rect {
		buf = image.NewRGBA(rect)
	} else {
		clear(buf.Pix)
	}
	err := p.renderer.Render(job.ctx, buf, job.snapshot, job.opts)
	p.ctxUI.Post(func() { p.deliver(job, buf, err) })
	select {
	case p.jobPosted <- job.seq:
	default:
	}
}

// deliver runs on the main thread. A presented buffer stays owned by MyGo
// until the next Bitmap.Update; the previously presented buffer (when
// non-nil, since the initial nil holds no token) is returned to slots only
// after that next Update replaces it.
func shouldPresent(err error, ctxErr error, closed bool, seq, currentSeq, appliedSeq uint64, interactive bool) bool {
	if closed || err != nil || ctxErr != nil || seq > currentSeq || seq <= appliedSeq {
		return false
	}
	return interactive || seq == currentSeq
}

func (p *presenter) deliver(job *renderJob, buf *image.RGBA, err error) {
	ctxErr := job.ctx.Err()
	if job.cancel != nil {
		job.cancel()
	}
	p.mu.Lock()
	closed := p.closed
	currentSeq := p.seq
	p.mu.Unlock()

	if !shouldPresent(err, ctxErr, closed, job.seq, currentSeq, p.appliedSeq, job.interactive) {
		p.slots <- buf
		return
	}
	p.bitmap.Update(buf)
	prev := p.presented
	p.presented = buf
	p.appliedSeq = job.seq
	p.hasFrame = true
	p.el.Repaint()
	if prev != nil {
		p.slots <- prev
	}
}

func (p *presenter) resetPointer() {
	p.pressed = false
	p.dragging = false
}

func (p *presenter) noteInteractiveInput() {
	p.interacting = true
	if p.idleCancel != nil {
		p.idleCancel()
	}
	p.idleCancel = p.ctxUI.After(interactiveIdleDelay, func() {
		p.idleCancel = nil
		if !p.interacting {
			return
		}
		p.interacting = false
		p.requestFrame()
	})
}

func (p *presenter) endInteraction() {
	p.interacting = false
	if p.idleCancel != nil {
		p.idleCancel()
		p.idleCancel = nil
	}
	p.requestFrame()
}

func (p *presenter) onPointer(ev ui.PointerEvent) {
	if p.owner.isAnimating() {
		if ev.Kind == ui.PointerCancel {
			p.resetPointer()
		}
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if p.clearRoamCursorMain() {
			p.requestFramesAndNotify()
		}
		p.tabReleased = false
		p.pressed = true
		p.dragging = false
		p.panMode = ev.Mods&ui.Shift != 0
		p.pressX, p.pressY = ev.X, ev.Y
		p.lastX, p.lastY = ev.X, ev.Y
	case ui.PointerMove:
		if !p.pressed || ev.Button != 0 {
			return
		}
		if !p.dragging {
			dx, dy := ev.X-p.pressX, ev.Y-p.pressY
			slop := p.clickSlop * p.clickSlop
			if dx*dx+dy*dy <= slop {
				return
			}
			p.dragging = true
		}
		dx, dy := ev.X-p.lastX, ev.Y-p.lastY
		p.lastX, p.lastY = ev.X, ev.Y
		if dx == 0 && dy == 0 {
			return
		}
		cam := p.session.Snapshot().Camera
		if p.panMode {
			cam = panCamera(cam, dx, dy, p.vp.h)
		} else {
			cam = orbitCamera(cam, dx, dy)
		}
		p.session.SetCamera(cam)
		p.noteInteractiveInput()
		p.requestInteractiveFrame()
	case ui.PointerRelease:
		if ev.Button != 0 || !p.pressed {
			return
		}
		dx, dy := ev.X-p.pressX, ev.Y-p.pressY
		withinSlop := dx*dx+dy*dy <= p.clickSlop*p.clickSlop
		wasDrag := p.dragging || !withinSlop
		wasInteracting := p.dragging || p.interacting
		p.resetPointer()
		if wasInteracting {
			p.endInteraction()
		}
		if !wasDrag && ev.X >= 0 && ev.X <= p.vp.w && ev.Y >= 0 && ev.Y <= p.vp.h {
			if p.onClick != nil {
				p.onClick(ev.X, ev.Y)
			}
			mode := viewer.SelectionReplace
			if ev.Mods&ui.Ctrl != 0 {
				mode = viewer.SelectionToggle
			}
			p.startPick(ev.X, ev.Y, mode)
		}
	case ui.PointerCancel:
		wasInteracting := p.dragging || p.interacting
		p.resetPointer()
		if wasInteracting {
			p.endInteraction()
		}
	}
}

func (p *presenter) onScroll(ev ui.ScrollEvent) bool {
	if p.owner.isAnimating() {
		return false
	}
	if ev.DY == 0 {
		return false
	}
	cam := zoomCamera(p.session.Snapshot().Camera, ev.DY)
	p.session.SetCamera(cam)
	p.noteInteractiveInput()
	p.requestInteractiveFrame()
	return true
}
