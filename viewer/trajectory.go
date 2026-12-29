package viewer

import (
	"errors"
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
)

// ErrIncompatibleTrajectoryFrame reports a trajectory frame whose model epoch
// or atom identities do not match the session's current structure.
var ErrIncompatibleTrajectoryFrame = errors.New("viewer: incompatible trajectory frame")

// SetTrajectoryFrame replaces the current structure with another geometry frame
// of the same model without resetting selection, cursor, camera, style, scene
// parameters, palette, vibration displacements, or model epoch. The structure must be
// immutable, carry structure.Epoch equal to the session's current model epoch,
// and match the current
// atom count, order, ID, Element, SourceSite, SymmetryOperation, and lattice.
// A fresh scene is compiled before any session state changes; errors leave the
// session unchanged. The previous structure is never mutated in place.
func (s *Session) SetTrajectoryFrame(structure *chem.Structure) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if structure == nil {
		return ErrNilStructure
	}
	if structure.Epoch != s.epoch {
		return fmt.Errorf("%w: frame epoch %d, session model epoch %d", ErrIncompatibleTrajectoryFrame, structure.Epoch, s.epoch)
	}
	if err := compatibleFrameGeometry(s.structure, structure); err != nil {
		return err
	}
	compiled, err := compileScene(structure, s.style, s.selection, s.sceneParams, s.displacements, s.cursor, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.structure = structure
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

func compatibleFrameGeometry(current, next *chem.Structure) error {
	if current == nil {
		return fmt.Errorf("%w: session has no current structure", ErrIncompatibleTrajectoryFrame)
	}
	if len(next.Atoms) != len(current.Atoms) {
		return fmt.Errorf("%w: atom count %d, want %d", ErrIncompatibleTrajectoryFrame, len(next.Atoms), len(current.Atoms))
	}
	for i := range current.Atoms {
		a, b := current.Atoms[i], next.Atoms[i]
		if a.ID != b.ID || a.Element != b.Element || a.SourceSite != b.SourceSite || a.SymmetryOperation != b.SymmetryOperation {
			return fmt.Errorf("%w: atom %d identity mismatch", ErrIncompatibleTrajectoryFrame, i)
		}
		for _, c := range b.Position {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				return fmt.Errorf("%w: atom %d non-finite position", ErrIncompatibleTrajectoryFrame, i)
			}
		}
	}
	switch {
	case current.Cell == nil && next.Cell != nil:
		return fmt.Errorf("%w: lattice presence changed", ErrIncompatibleTrajectoryFrame)
	case current.Cell != nil && (next.Cell == nil || *current.Cell != *next.Cell):
		return fmt.Errorf("%w: lattice changed", ErrIncompatibleTrajectoryFrame)
	}
	return nil
}
