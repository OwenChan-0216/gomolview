package viewer

import (
	"fmt"

	"github.com/OwenChan-0216/gomolview/chem"
)

// SetCursorAtom sets, moves, or clears the keyboard atom-roaming cursor. The
// cursor is independent of Selection and does not modify selection state.
// Passing nil clears an active cursor. Setting, moving, and clearing an active
// cursor recompile the scene and increment the revision; clearing an inactive
// cursor or setting the current occurrence is a no-op. Camera, style, selection,
// scene parameters, and model epoch are preserved. The cursor is preserved and
// follows atom positions across SetTrajectoryFrame and other scene
// recompilations, and is cleared by SetStructure. A nonzero CellOffset requires
// a lattice and is allowed only along periodic lattice directions. On error all
// session state remains unchanged.
func (s *Session) SetCursorAtom(cursor *chem.AtomOccurrence) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cursor == nil {
		if s.cursor == nil {
			return nil
		}
		return s.applyCursorLocked(nil)
	}
	next := *cursor
	if s.cursor != nil && *s.cursor == next && s.scene != nil && s.sceneErr == nil {
		return nil
	}
	if _, err := s.occurrencePositionLocked(next); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidCursorAtom, err)
	}
	if s.structure.Cell != nil {
		for d := 0; d < 3; d++ {
			if next.CellOffset[d] != 0 && !s.structure.Cell.Periodic[d] {
				return fmt.Errorf("%w: cell offset %v on non-periodic axis %d", ErrInvalidCursorAtom, next.CellOffset, d)
			}
		}
	}
	return s.applyCursorLocked(&next)
}

func (s *Session) applyCursorLocked(next *chem.AtomOccurrence) error {
	compiled, err := compileScene(s.structure, s.style, s.selection, s.sceneParams, s.displacements, next, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	if next == nil {
		s.cursor = nil
	} else {
		occ := *next
		s.cursor = &occ
	}
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}
