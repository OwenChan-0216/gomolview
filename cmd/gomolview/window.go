package main

import (
	"fmt"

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
	timeline      *ui.Element
	controlsPanel *ui.Element
}

func runWindow(session *viewer.Session, title string, width, height int, scale float32, showControls bool, doc *trajectory.Document) error {
	component, err := mygoview.New(mygoview.Options{
		Session:  session,
		Renderer: viewer.NewRenderer(),
		RenderOptions: viewer.RenderOptions{
			Quality:    viewer.QualityInteractive,
			Scale:      scale,
			Background: [4]float32{0.03, 0.04, 0.06, 1},
		},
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
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "GoMolView - " + title,
			Width:   width,
			Height:  height,
			Content: ui.View(func() { shellView(session, component, controls, title, showControls, timeline) }),
		})
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run native viewer: %w", err)
	}
	return nil
}

func shellView(_ *viewer.Session, component *mygoview.Component, controls *mygoview.Controls, title string, showControls bool, timeline *mygoview.TimelineControls) *shellElements {
	showPanel := ui.NewSignal(showControls)

	out := &shellElements{controlsPanel: new(ui.Element)}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Gap(0),
	).Children(func() {
		out.sidebar = ui.Column().Style(
			s.Width(sidebarWidth), s.Height(s.Fill), s.Shrink(0), s.Gap(8), s.Padding(12),
			s.Background(s.Palette.Surface),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Divider()
			ui.Checkbox(showPanel, "Show controls")
			ui.Text("Drag: orbit\nShift+drag: pan\nScroll: zoom").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		out.viewport = ui.Column().Style(
			s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinWidth(0), s.Gap(0),
		).Children(func() {
			component.View().Style(s.Grow(1), s.Basis(0), s.Width(s.Fill), s.MinHeight(0))
		})

		ui.Show(showPanel, func() {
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
