package mygoview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/internal/icons"
)

// FullScreen reports whether viewport fullscreen mode has been requested.
// It reads a signal, so it can be passed directly to Show, Watch, or a
// function binding in the host shell. After Close it always reports false.
func (c *Component) FullScreen() bool {
	return c.fullScreen.Get() && !c.isClosed()
}

// SetFullScreen updates the viewport fullscreen request state shared by all
// mounts of this Component. The component never calls MyGo Window fullscreen
// APIs itself: the host shell observes FullScreen (for example with Watch) to
// enter or leave system fullscreen and hide or show side panels. Changing this
// state never moves the camera or changes selection. Calling it after Close
// is a no-op. Call on the main thread.
func (c *Component) SetFullScreen(v bool) {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed || c.fullScreen.Peek() == v {
		return
	}
	c.fullScreen.Set(v)
}

// ToggleFullScreen flips the state reported by FullScreen. Call on the main
// thread.
func (c *Component) ToggleFullScreen() {
	if c.isClosed() {
		return
	}
	c.SetFullScreen(!c.fullScreen.Peek())
}

func (p *presenter) toggleFullScreen() {
	if p.owner.isAnimating() || p.stopped() {
		return
	}
	p.owner.ToggleFullScreen()
}

func (p *presenter) fullScreenLabel() string {
	if p.owner.fullScreen.Get() {
		return "Exit fullscreen"
	}
	return "Enter fullscreen"
}

func (p *presenter) fullScreenIcon() *ui.SVG {
	if p.owner.fullScreen.Get() {
		return icons.Minimize
	}
	return icons.Maximize
}

func (p *presenter) overlayFullScreenButton() ui.Element {
	return ui.Button("").Label(p.fullScreenLabel).Tooltip(p.fullScreenLabel).Key("fullscreen").Style(
		style.Width(viewportButtonSizeDIP),
		style.Height(viewportButtonSizeDIP),
		style.Shrink(0),
		style.Padding(4),
		style.Radius(6),
		style.Background(style.RGBA(0, 0, 0, 0.62)),
		style.BorderColor(style.RGBA(255, 255, 255, 0.24)),
		style.TextColor(style.RGB(235, 238, 245)),
		style.Hover(style.Background(style.RGBA(0, 0, 0, 0.82))),
	).OnClick(p.toggleFullScreen).Children(func() {
		ui.Icon(p.fullScreenIcon).Style(style.Width(16), style.Height(16))
	})
}
