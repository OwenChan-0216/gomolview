package main

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/mygoview"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func runWindow(session *viewer.Session, title string, width, height int, scale float32) error {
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
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "GoMolView - " + title,
			Width:   width,
			Height:  height,
			Content: ui.View(func() { component.View() }),
		})
	})
	if err := mygo.App.Run(); err != nil {
		return fmt.Errorf("run native viewer: %w", err)
	}
	return nil
}
