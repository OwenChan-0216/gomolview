package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/trajectory"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	sidebarWidth        = 216
	controlsSidebarSize = 300
)

type shellElements struct {
	sidebar       ui.Element
	viewport      ui.Element
	canvas        ui.Element
	timeline      *ui.Element
	controlsPanel *ui.Element
	showPanel     *ui.Signal[bool]
}

// fullscreenWindow is the native window surface needed to mirror full-screen
// state and size limits. *mygo.Window implements it directly.
type fullscreenWindow interface {
	SetFullScreen(bool)
	IsFullScreen() bool
	OnEnterFullScreen(func()) func()
	OnLeaveFullScreen(func()) func()
	SetMinimumSize(width, height int)
}

func minimumContentSize(fullScreen, showPanel bool) (width, height int) {
	width = sidebarWidth + int(mygoview.MinViewportWidthDIP)
	if fullScreen {
		width = int(mygoview.MinViewportWidthDIP)
	} else if showPanel {
		width += controlsSidebarSize
	}
	return width, int(mygoview.MinViewportHeightDIP)
}

func windowOptions(title string, width, height int, showControls bool, background [4]float32, content mygo.Content) mygo.WindowOptions {
	minWidth, minHeight := minimumContentSize(false, showControls)
	return mygo.WindowOptions{
		Title:           title,
		Width:           width,
		Height:          height,
		UseContentSize:  true,
		MinWidth:        minWidth,
		MinHeight:       minHeight,
		BackgroundColor: windowBackgroundHex(background),
		Content:         content,
	}
}

func windowBackgroundHex(background [4]float32) string {
	components := [3]int{}
	for i := 0; i < 3; i++ {
		v := int(math.Round(float64(background[i]) * 255))
		components[i] = max(0, min(255, v))
	}
	return fmt.Sprintf("#%02X%02X%02X", components[0], components[1], components[2])
}

var _ fullscreenWindow = (*mygo.Window)(nil)

func runWindow(session *viewer.Session, title string, width, height int, scale float32, showControls bool, doc *trajectory.Document, theme mygoview.Theme) error {
	theme.RenderOptions.Scale = scale
	component, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: viewer.NewRenderer(),
		Theme:    theme,
	})
	if err != nil {
		return fmt.Errorf("create native viewer: %w", err)
	}
	defer component.Close()

	controls, err := mygoview.NewControls(mygoview.ControlsOptions{
		Session:   session,
		Component: component,
	})
	if err != nil {
		return fmt.Errorf("create viewer controls: %w", err)
	}

	var timeline *mygoview.TimelineControls
	if doc != nil {
		timeline, err = mygoview.NewTimelineControls(mygoview.TimelineOptions{
			Document:  doc,
			Session:   session,
			Component: component,
		})
		if err != nil {
			return fmt.Errorf("create timeline controls: %w", err)
		}
		defer timeline.Close()
	}

	mygo.App.WhenReady(func() {
		// Native UI runs its view after NewWindow returns, so win is set before
		// mountWindowShell reads it.
		var win *mygo.Window
		win = mygo.NewWindow(windowOptions("GoMolView - "+title, width, height, showControls, theme.RenderOptions.Background, ui.View(func() {
			mountWindowShell(session, component, controls, title, showControls, timeline, win)
		})))
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run native viewer: %w", err)
	}
	return nil
}

func mountWindowShell(session *viewer.Session, component *mygoview.Component, controls *mygoview.Controls, title string, showControls bool, timeline *mygoview.TimelineControls, win fullscreenWindow) *shellElements {
	bindWindowFullScreen(win, component)
	els := shellView(session, component, controls, title, showControls, timeline)
	bindWindowMinimumSize(win, component, els.showPanel)
	return els
}

func bindWindowMinimumSize(win fullscreenWindow, component *mygoview.Component, showPanel *ui.Signal[bool]) {
	ui.Watch(func() [2]int {
		width, height := minimumContentSize(component.FullScreen(), showPanel.Get())
		zoom := float64(ui.Current().Zoom())
		return [2]int{
			int(math.Ceil(float64(width) * zoom)),
			int(math.Ceil(float64(height) * zoom)),
		}
	}, func(size, _ [2]int) {
		win.SetMinimumSize(size[0], size[1])
	})
}

func bindWindowFullScreen(win fullscreenWindow, component *mygoview.Component) {
	offEnter := win.OnEnterFullScreen(func() { component.SetFullScreen(true) })
	offLeave := win.OnLeaveFullScreen(func() { component.SetFullScreen(false) })
	ui.OnCleanup(func() {
		offEnter()
		offLeave()
	})

	if win.IsFullScreen() {
		component.SetFullScreen(true)
	}

	ui.Watch(func() bool { return component.FullScreen() }, func(on, _ bool) {
		if win.IsFullScreen() != on {
			win.SetFullScreen(on)
		}
	})

	// Component's own canvas OnKey handles F11 first when the viewport or an
	// overlay is focused; this shortcut covers sidebar and other window focus.
	// Both paths only flip Component's signal once per press, and the Watch above
	// drives Window.SetFullScreen. MyGo runs at most one matching ui.Shortcut and
	// role menu accelerators run only when content leaves the key (MyGo's default
	// menu uses Ctrl+Cmd+F on macOS and has no F11 item elsewhere), so content and
	// menu paths do not double-toggle.
	ui.Shortcut(0, ui.KeyF11, component.ToggleFullScreen)

	// Canvas OnKey consumes Esc to clear selection or leave atom roaming first;
	// when it leaves Esc unhandled, Esc exits full screen.
	ui.Shortcut(0, ui.KeyEscape, func() {
		if component.FullScreen() {
			component.SetFullScreen(false)
		}
	})
}

func shellView(_ *viewer.Session, component *mygoview.Component, controls *mygoview.Controls, title string, showControls bool, timeline *mygoview.TimelineControls) *shellElements {
	showPanel := ui.NewSignal(showControls)

	out := &shellElements{controlsPanel: new(ui.Element), showPanel: showPanel}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Gap(0),
	).Children(func() {
		ui.Show(func() bool { return !component.FullScreen() }, func() {
			out.sidebar = ui.Column().Style(
				s.Width(sidebarWidth), s.Height(s.Fill), s.Shrink(0), s.Gap(8), s.Padding(12),
				s.Background(s.Palette.Surface),
			).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Divider()
				ui.Checkbox(showPanel, "Show controls")
				ui.Text("Drag: orbit\nShift+drag: pan\nScroll: zoom\nWASD: pan · IJKL: orbit\nTab: atoms · Enter: select\nF5: reset · Ctrl+F: fit · F11: fullscreen").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})

		// Keep the viewport and Component.View outside Show so entering full
		// screen reuses the mounted presenter, camera, selection, and worker.
		out.viewport = ui.Column().Style(
			s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinWidth(0), s.Gap(0),
			s.Background(func() s.Color {
				if component.FullScreen() {
					return s.RGB(0, 0, 0)
				}
				return s.Transparent
			}),
		).Children(func() {
			out.canvas = component.View().Style(s.Grow(1), s.Basis(0), s.Width(s.Fill))
		})

		ui.Show(func() bool { return showPanel.Get() && !component.FullScreen() }, func() {
			*out.controlsPanel = ui.Column().Style(
				s.Width(controlsSidebarSize), s.Height(s.Fill), s.Shrink(0), s.MinHeight(0),
			).Children(func() {
				ui.ScrollView().Style(
					s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
				).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(4)).Children(func() {
						controls.View()
						if timeline != nil {
							el := timeline.View().Style(s.Width(s.Fill), s.Shrink(0))
							out.timeline = &el
						}
					})
				})
			})
		})
	})
	return out
}
