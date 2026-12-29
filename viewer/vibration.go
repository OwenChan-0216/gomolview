package viewer

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/OwenChan-0216/gomolview/chem"
)

// ErrInvalidDisplacement reports non-finite, excessive, duplicate, or otherwise
// invalid vibration displacement vectors.
var ErrInvalidDisplacement = errors.New("viewer: invalid vibration displacement")

const maxVibrationDisplacementComponent = 1e6

// AtomDisplacement describes one atom's display displacement arrow in Angstroms.
// Vector is a visual offset, not a physical vibrational amplitude.
type AtomDisplacement struct {
	Atom   chem.BaseCellAtomID
	Vector Vec3
}

// SetVibrationVectors replaces the session's vibration displacement overlay.
// An empty or nil slice clears the overlay. Atom IDs must exist in the current
// structure and be unique, and every vector component must be finite with
// magnitude at most 1e6 Angstroms. Camera, style, selection, scene parameters,
// structure, and model epoch are preserved. On error no session state changes.
// The overlay is kept across SetTrajectoryFrame and recompilations, and cleared
// by SetStructure and SetStructureIfEpoch.
func (s *Session) SetVibrationVectors(vectors []AtomDisplacement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var next []AtomDisplacement
	if len(vectors) > 0 {
		if len(vectors) > len(s.structure.Atoms) {
			return fmt.Errorf("%w: %d vectors exceed %d atoms", ErrInvalidDisplacement, len(vectors), len(s.structure.Atoms))
		}
		next = slices.Clone(vectors)
	}
	if slices.Equal(s.displacements, next) && s.scene != nil && s.sceneErr == nil {
		return nil
	}
	if len(next) > 0 {
		known := make(map[chem.BaseCellAtomID]struct{}, len(s.structure.Atoms))
		for _, a := range s.structure.Atoms {
			known[a.ID] = struct{}{}
		}
		seen := make(map[chem.BaseCellAtomID]struct{}, len(next))
		for _, d := range next {
			if _, ok := known[d.Atom]; !ok {
				return fmt.Errorf("%w: atom ID %d not in structure", ErrAtomNotFound, d.Atom)
			}
			if _, dup := seen[d.Atom]; dup {
				return fmt.Errorf("%w: duplicate atom ID %d", ErrInvalidDisplacement, d.Atom)
			}
			seen[d.Atom] = struct{}{}
			for _, c := range d.Vector {
				v := float64(c)
				if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > maxVibrationDisplacementComponent {
					return fmt.Errorf("%w: invalid component %v for atom %d", ErrInvalidDisplacement, c, d.Atom)
				}
			}
		}
	}
	compiled, err := compileScene(s.structure, s.style, s.selection, s.sceneParams, next, s.cursor, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.displacements = next
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}
