package mygoview

import (
	"errors"
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/icons"
	"github.com/OwenChan-0216/gomolview/viewer"
)

// ErrNilComponent reports ControlsOptions without a Component.
var ErrNilComponent = errors.New("mygoview: nil component")

const maxSupercellMultiplier = 64

// ControlsOptions configures a Controls panel. Session is the viewer session
// mutated by the controls, and Component is invalidated after every mutation
// so mounted viewers render the result.
type ControlsOptions struct {
	// Session is the shared viewer session. It must be non-nil.
	Session *viewer.Session
	// Component is invalidated after session changes. It must be non-nil.
	Component *Component
}

// Controls is a MyGo control panel for representation, uniform supercell
// replication, camera fitting, selection clearing, structure and selection
// summaries, and selected atom properties. Handlers run on the main thread.
type Controls struct {
	session   *viewer.Session
	component *Component

	supercell *ui.Signal[int]
	errText   *ui.Signal[string]
	version   *ui.Signal[uint64]
}

// NewControls creates a Controls panel from opts. It returns ErrNilSession
// when opts.Session is nil and ErrNilComponent when opts.Component is nil.
// The initial supercell display reflects the session's current multipliers;
// pressing the stepper buttons applies one uniform multiplier on every axis.
func NewControls(opts ControlsOptions) (*Controls, error) {
	if opts.Session == nil {
		return nil, ErrNilSession
	}
	if opts.Component == nil {
		return nil, ErrNilComponent
	}
	s := opts.Session.Summary().Supercell
	n := max(s[0], s[1], s[2])
	if n < 1 {
		n = 1
	}
	return &Controls{
		session:   opts.Session,
		component: opts.Component,
		supercell: ui.NewSignal(n),
		errText:   ui.NewSignal(""),
		version:   ui.NewSignal[uint64](0),
	}, nil
}

// View builds the controls element tree in the current MyGo view context.
// Button labels and status text are in English. Text bindings read only
// session state and tracked signals, never writing signals while binding.
func (c *Controls) View() ui.Element {
	root := ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(8))
	root.Children(func() {
		ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
			ui.Button("Ball and Stick").Style(style.Padding(4, 8)).Disabled(c.component.Animating).OnClick(func() {
				c.setRepresentation(viewer.RepresentationBallAndStick)
			})
			ui.Button("Wireframe").Style(style.Padding(4, 8)).Disabled(c.component.Animating).OnClick(func() {
				c.setRepresentation(viewer.RepresentationWireframe)
			})
			ui.Button("CPK").Style(style.Padding(4, 8)).Disabled(c.component.Animating).OnClick(func() {
				c.setRepresentation(viewer.RepresentationSpaceFilling)
			})
		})
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Button("").Label("-").Tooltip("Decrease supercell").Key("supercell-decrease").Style(toolbarIconButtonStyle()).Disabled(func() bool {
				return c.component.Animating() || c.supercell.Get() <= 1
			}).OnClick(func() {
				c.stepSupercell(-1)
			}).Children(func() {
				toolbarIcon(icons.Minus)
			})
			ui.Text(func() string {
				c.trackSession()
				s := c.session.Summary().Supercell
				return fmt.Sprintf("Supercell: %dx%dx%d", s[0], s[1], s[2])
			})
			ui.Button("").Label("+").Tooltip("Increase supercell").Key("supercell-increase").Style(toolbarIconButtonStyle()).Disabled(c.component.Animating).OnClick(func() {
				c.stepSupercell(1)
			}).Children(func() {
				toolbarIcon(icons.Plus)
			})
		})
		ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
			ui.Button("").Label("Fit Camera").Tooltip("Fit Camera").Key("controls-fit-camera").Style(toolbarIconButtonStyle()).Disabled(c.component.Animating).OnClick(func() {
				c.fitCamera()
			}).Children(func() {
				toolbarIcon(icons.Scan)
			})
			ui.Button("").Label("Clear Selection").Tooltip("Clear Selection").Key("controls-clear-selection").Style(toolbarIconButtonStyle()).Disabled(c.component.Animating).OnClick(func() {
				c.clearSelection()
			}).Children(func() {
				toolbarIcon(icons.Eraser)
			})
		})
		ui.Text(func() string {
			c.trackSession()
			s := c.session.Summary()
			return fmt.Sprintf("Structure: %d atoms, %d bonds (periodic: %t)", s.Atoms, s.Bonds, s.Periodic)
		})
		ui.Text(func() string {
			c.trackSession()
			s := c.session.Summary()
			return "Representation: " + representationLabel(s.Representation)
		})
		ui.Text(func() string {
			c.trackSession()
			return fmt.Sprintf("Selected: %d", c.session.Summary().Selected)
		})
		ui.Text(func() string {
			c.trackSession()
			return c.propertiesText()
		})
		ui.Text(func() string {
			c.trackSession()
			return c.distanceText()
		})
		ui.Show(func() bool { return c.errText.Get() != "" }, func() {
			ui.Text(func() string { return "Error: " + c.errText.Get() })
		})
	})
	return root
}

func toolbarIconButtonStyle() style.Attr {
	return style.Of(style.Width(28), style.Height(28), style.Padding(4), style.Shrink(0))
}

func toolbarIcon(svg *ui.SVG) ui.Element {
	return ui.Icon(svg).Style(style.Width(16), style.Height(16))
}

func (c *Controls) trackSession() {
	c.version.Get()
	c.component.changes.Get()
}

func (c *Controls) bumpVersion() {
	c.version.Update(func(v uint64) uint64 { return v + 1 })
}

func (c *Controls) setRepresentation(rep viewer.Representation) {
	if c.component.isAnimating() {
		return
	}
	snap := c.session.Snapshot()
	st := snap.Style
	st.Representation = rep
	if err := c.session.SetStyleIfRevision(snap.Revision, st); err != nil {
		c.errText.Set(err.Error())
		return
	}
	c.errText.Set("")
	c.fitViewportCamera()
	c.afterFitChange()
	c.bumpVersion()
}

func (c *Controls) stepSupercell(delta int) {
	if c.component.isAnimating() {
		return
	}
	n := min(max(c.supercell.Peek()+delta, 1), maxSupercellMultiplier)
	if n == c.supercell.Peek() {
		return
	}
	if err := c.session.SetSceneParams(viewer.SceneParams{Supercell: [3]int{n, n, n}}); err != nil {
		c.errText.Set(err.Error())
		return
	}
	c.supercell.Set(n)
	c.errText.Set("")
	c.fitViewportCamera()
	c.afterFitChange()
	c.bumpVersion()
}

// fitViewportCamera animates a viewport-aware fit of the session camera while
// preserving the current viewing direction. Handlers run on the main thread;
// when Component is not mounted (or its viewport has no positive size yet),
// viewportDIP returns (0, 0) and the fit uses a 1:1 aspect ratio.
func (c *Controls) fitViewportCamera() {
	c.component.FitCamera()
}

func (c *Controls) afterFitChange() {
	if c.component.isAnimating() {
		c.component.notifyChangedMain()
		return
	}
	c.component.Invalidate()
}

func (c *Controls) fitCamera() {
	if c.component.isAnimating() {
		return
	}
	c.fitViewportCamera()
	c.afterFitChange()
	c.bumpVersion()
}

func (c *Controls) clearSelection() {
	if c.component.isAnimating() {
		return
	}
	c.session.ClearSelection()
	c.component.Invalidate()
	c.bumpVersion()
}

func (c *Controls) propertiesText() string {
	sel := c.session.Snapshot().Selection
	if len(sel.Atoms) == 0 {
		return "No atom selected"
	}
	occ := sel.Active
	if !sel.HasActive {
		occ = sel.Atoms[0]
	}
	st := c.session.Structure()
	for _, atom := range st.Atoms {
		if atom.ID != occ.BaseCellAtom {
			continue
		}
		symbol := atom.Element.Symbol()
		if symbol == "" {
			symbol = atom.Label
		}
		if symbol == "" {
			symbol = "X"
		}
		pos := atom.Position
		if st.Cell != nil {
			vecs := [3]chem.Vec3{st.Cell.A, st.Cell.B, st.Cell.C}
			for d := 0; d < 3; d++ {
				mult := float64(occ.CellOffset[d])
				for k := 0; k < 3; k++ {
					pos[k] += mult * vecs[d][k]
				}
			}
		}
		return fmt.Sprintf("Atom %s (ID %d) at (%.3f, %.3f, %.3f) Angstrom", symbol, occ.BaseCellAtom, pos[0], pos[1], pos[2])
	}
	return fmt.Sprintf("Atom %d not found in structure", occ.BaseCellAtom)
}

func (c *Controls) distanceText() string {
	sel := c.session.Snapshot().Selection
	if len(sel.Atoms) < 2 {
		return ""
	}
	d, err := c.session.MeasureDistance(sel.Atoms[0], sel.Atoms[1])
	if err != nil {
		return fmt.Sprintf("Distance error: %v", err)
	}
	return fmt.Sprintf("Distance: %.3f Angstrom", d)
}

func representationLabel(rep viewer.Representation) string {
	switch rep {
	case viewer.RepresentationBallAndStick:
		return "Ball and Stick"
	case viewer.RepresentationWireframe:
		return "Wireframe"
	case viewer.RepresentationSpaceFilling:
		return "CPK"
	default:
		return fmt.Sprintf("Unknown (%d)", rep)
	}
}
