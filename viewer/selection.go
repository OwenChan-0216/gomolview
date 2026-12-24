package viewer

import (
	"errors"
	"fmt"
	"slices"

	"github.com/OwenChan-0216/gomolview/chem"
)

// SelectionMode controls how SelectAtoms combines input occurrences with the
// current selection.
type SelectionMode uint8

const (
	// SelectionReplace replaces the selected atoms with the input atoms.
	SelectionReplace SelectionMode = iota
	// SelectionAdd adds occurrences not already selected to the selection.
	SelectionAdd
	// SelectionToggle removes already-selected input occurrences and adds the rest.
	SelectionToggle
	// SelectionClear clears all selected and active atoms; input atoms are ignored.
	SelectionClear
)

// ErrInvalidSelectionMode reports a SelectionMode outside the defined constants.
var ErrInvalidSelectionMode = errors.New("viewer: invalid selection mode")

// SelectAtoms applies mode to atoms and updates the selection and selection
// flags in the compiled scene. Input slices are copied, occurrences are
// deduplicated in first-seen order, and Active is set to the last affected atom
// that remains selected (or the last remaining atom when none was added).
// Unchanged selections do not increment the revision or rebuild the scene.
func (s *Session) SelectAtoms(mode SelectionMode, atoms []chem.AtomOccurrence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := selectionWithMode(s.selection, mode, atoms)
	if err != nil {
		return err
	}
	return s.applySelectionLocked(next)
}

// ClearSelection removes all selected and active atoms. It is equivalent to
// SetSelection(Selection{}).
func (s *Session) ClearSelection() {
	s.SetSelection(Selection{})
}

func selectionWithMode(current Selection, mode SelectionMode, atoms []chem.AtomOccurrence) (Selection, error) {
	switch mode {
	case SelectionReplace:
		next := Selection{Atoms: dedupeOccurrences(atoms)}
		if len(next.Atoms) > 0 {
			next.Active = next.Atoms[len(next.Atoms)-1]
			next.HasActive = true
		}
		return next, nil
	case SelectionAdd:
		next := current.clone()
		present := occurrenceSet(next.Atoms)
		added := dedupeOccurrences(atoms)
		for _, atom := range added {
			if _, ok := present[atom]; !ok {
				next.Atoms = append(next.Atoms, atom)
				present[atom] = struct{}{}
			}
		}
		next.Active, next.HasActive = resolvedActive(current, next.Atoms, present, added)
		return next, nil
	case SelectionToggle:
		next := current.clone()
		present := occurrenceSet(next.Atoms)
		toggled := dedupeOccurrences(atoms)
		for _, atom := range toggled {
			if _, ok := present[atom]; ok {
				filtered := next.Atoms[:0]
				for _, existing := range next.Atoms {
					if existing != atom {
						filtered = append(filtered, existing)
					}
				}
				next.Atoms = filtered
				delete(present, atom)
			} else {
				next.Atoms = append(next.Atoms, atom)
				present[atom] = struct{}{}
			}
		}
		next.Active, next.HasActive = resolvedActive(current, next.Atoms, present, toggled)
		return next, nil
	case SelectionClear:
		return Selection{}, nil
	default:
		return Selection{}, fmt.Errorf("%w: %d", ErrInvalidSelectionMode, mode)
	}
}

func resolvedActive(current Selection, nextAtoms []chem.AtomOccurrence, present map[chem.AtomOccurrence]struct{}, candidates []chem.AtomOccurrence) (chem.AtomOccurrence, bool) {
	for i := len(candidates) - 1; i >= 0; i-- {
		if _, ok := present[candidates[i]]; ok {
			return candidates[i], true
		}
	}
	if current.HasActive {
		if _, ok := present[current.Active]; ok {
			return current.Active, true
		}
	}
	if len(nextAtoms) > 0 {
		return nextAtoms[len(nextAtoms)-1], true
	}
	return chem.AtomOccurrence{}, false
}

func dedupeOccurrences(atoms []chem.AtomOccurrence) []chem.AtomOccurrence {
	if len(atoms) == 0 {
		return nil
	}
	seen := make(map[chem.AtomOccurrence]struct{}, len(atoms))
	out := make([]chem.AtomOccurrence, 0, len(atoms))
	for _, atom := range atoms {
		if _, ok := seen[atom]; ok {
			continue
		}
		seen[atom] = struct{}{}
		out = append(out, atom)
	}
	return out
}

func occurrenceSet(atoms []chem.AtomOccurrence) map[chem.AtomOccurrence]struct{} {
	out := make(map[chem.AtomOccurrence]struct{}, len(atoms))
	for _, atom := range atoms {
		out[atom] = struct{}{}
	}
	return out
}

func selectionEqual(a, b Selection) bool {
	return a.Active == b.Active && a.HasActive == b.HasActive && slices.Equal(a.Atoms, b.Atoms)
}
