package mygoview

import (
	"fmt"

	"github.com/OwenChan-0216/gomolview/chem"
)

// geometryMeasurer is satisfied by *viewer.Session once MeasureAngle and
// MeasureDihedral are available. Interfaces let this package build and test
// against the new methods before and after they land in viewer.
type geometryMeasurer interface {
	MeasureAngle(a, b, c chem.AtomOccurrence) (float64, error)
	MeasureDihedral(a, b, c, d chem.AtomOccurrence) (float64, error)
}

// measurementText returns the summary line for the most recent 2, 3, or 4
// selected atoms: distance for 2, angle in degrees for 3, and dihedral in
// degrees for 4 or more (using the last 4). It reads the component's change
// signal so callers must invoke it from a reactive binding on the main thread.
func (p *presenter) measurementText() string {
	p.owner.changes.Get()
	sel := p.session.Snapshot().Selection
	n := len(sel.Atoms)
	if n < 2 {
		return ""
	}
	n = min(n, 4)
	recent := sel.Atoms[len(sel.Atoms)-n:]
	switch n {
	case 2:
		d, err := p.session.MeasureDistance(recent[0], recent[1])
		if err != nil {
			return ""
		}
		return fmt.Sprintf("Distance: %.3f Å", d)
	case 3:
		if p.measurer == nil {
			return ""
		}
		deg, err := p.measurer.MeasureAngle(recent[0], recent[1], recent[2])
		if err != nil {
			return ""
		}
		return fmt.Sprintf("Angle: %.2f°", deg)
	default:
		if p.measurer == nil {
			return ""
		}
		deg, err := p.measurer.MeasureDihedral(recent[0], recent[1], recent[2], recent[3])
		if err != nil {
			return ""
		}
		return fmt.Sprintf("Dihedral: %.2f°", deg)
	}
}
