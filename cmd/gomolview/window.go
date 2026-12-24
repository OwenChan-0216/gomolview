package main

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	sidebarWidth        = 216
	controlsSidebarSize = 300
)

type shellElements struct {
	sidebar       ui.Element
	viewport      ui.Element
	controlsPanel *ui.Element
}

func runWindow(session *viewer.Session, title string, width, height int, scale float32, showControls bool) error {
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

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "GoMolView - " + title,
			Width:   width,
			Height:  height,
			Content: ui.View(func() { shellView(session, component, controls, title, showControls) }),
		})
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run native viewer: %w", err)
	}
	return nil
}

func shellView(session *viewer.Session, component *mygoview.Component, controls *mygoview.Controls, title string, showControls bool) shellElements {
	showPanel := ui.NewSignal(showControls)
	summary := session.Summary()

	out := shellElements{controlsPanel: new(ui.Element)}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Gap(0),
	).Children(func() {
		out.sidebar = ui.Column().Style(
			s.Width(sidebarWidth), s.Height(s.Fill), s.Shrink(0), s.Gap(8), s.Padding(12),
			s.Background(s.Palette.Surface),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold))
			ui.Divider()
			ui.Text("Structure").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			ui.Textf("Atoms: %d", summary.Atoms).Style(s.FontSize(12))
			ui.Textf("Bonds: %d", summary.Bonds).Style(s.FontSize(12))
			ui.Textf("Periodic: %t", summary.Periodic).Style(s.FontSize(12))
			ui.Divider()
			ui.Button("Fit camera").Style(s.AlignSelf(s.Stretch)).OnClick(func() {
				session.FitCamera()
				component.Invalidate()
			})
			ui.Checkbox(showPanel, "Show controls")
			ui.Text("Drag: orbit\nShift+drag: pan\nScroll: zoom").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		out.viewport = ui.Box().Style(
			s.Grow(1), s.Basis(0), s.Height(s.Fill), s.MinWidth(0),
		).Children(func() {
			component.View()
		})

		ui.Show(showPanel, func() {
			*out.controlsPanel = ui.Column().Style(
				s.Width(controlsSidebarSize), s.Height(s.Fill), s.Shrink(0),
			).Children(func() {
				controls.View()
			})
		})
	})
	return out
}
