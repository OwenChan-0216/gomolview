package viewer

import (
	"errors"
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
)

// ErrAtomNotFound reports an AtomOccurrence whose BaseCellAtom is absent from
// the session's current structure.
var ErrAtomNotFound = errors.New("viewer: atom not found in structure")

// Summary is a compact, JSON-serializable description of a Session's current
// structure and display state at one consistent revision.
type Summary struct {
	ModelEpoch     chem.ModelEpoch `json:"model_epoch"`
	Revision       uint64          `json:"revision"`
	Atoms          int             `json:"atoms"`
	Bonds          int             `json:"bonds"`
	Periodic       bool            `json:"periodic"`
	Representation Representation  `json:"representation"`
	Supercell      [3]int          `json:"supercell"`
	Selected       int             `json:"selected"`
}

// Summary returns a consistent summary without recompiling the scene or
// changing the revision. Atoms and Bonds count the source structure's base-cell
// atoms and bond templates. Periodic reports whether the structure has a cell
// lattice, and Supercell contains the effective positive multipliers.
func (s *Session) Summary() Summary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	periodic := s.structure.Cell != nil
	supercell := [3]int{1, 1, 1}
	for d := 0; d < 3; d++ {
		n := s.sceneParams.Supercell[d]
		if n == 0 {
			n = 1
		}
		if !periodic || !s.structure.Cell.Periodic[d] {
			n = 1
		}
		supercell[d] = n
	}
	return Summary{
		ModelEpoch:     s.epoch,
		Revision:       s.revision,
		Atoms:          len(s.structure.Atoms),
		Bonds:          len(s.structure.Bonds),
		Periodic:       periodic,
		Representation: s.style.Representation,
		Supercell:      supercell,
		Selected:       len(s.selection.Atoms),
	}
}

// MeasureDistance returns the Euclidean distance in Angstroms between two
// displayed atom occurrences. Each occurrence position is its base-cell atom's
// Cartesian Position translated by its CellOffset lattice vectors, so atoms in
// different periodic images are measured at those images. Callers choose the
// desired periodic image through CellOffset; the distance is not wrapped into a
// minimum image. Unknown atom IDs and nonzero offsets without a lattice return
// an error and do not modify session state.
func (s *Session) MeasureDistance(a, b chem.AtomOccurrence) (float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	posA, err := s.occurrencePositionLocked(a)
	if err != nil {
		return 0, err
	}
	posB, err := s.occurrencePositionLocked(b)
	if err != nil {
		return 0, err
	}
	dx := posB[0] - posA[0]
	dy := posB[1] - posA[1]
	dz := posB[2] - posA[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz), nil
}

func (s *Session) occurrencePositionLocked(occ chem.AtomOccurrence) (chem.Vec3, error) {
	var pos chem.Vec3
	found := false
	for _, atom := range s.structure.Atoms {
		if atom.ID == occ.BaseCellAtom {
			pos = atom.Position
			found = true
			break
		}
	}
	if !found {
		return chem.Vec3{}, fmt.Errorf("%w: base cell atom %d", ErrAtomNotFound, occ.BaseCellAtom)
	}
	hasOffset := occ.CellOffset != (chem.CellOffset{})
	if hasOffset && s.structure.Cell == nil {
		return chem.Vec3{}, fmt.Errorf("viewer: cell offset %v for atom %d requires a lattice", occ.CellOffset, occ.BaseCellAtom)
	}
	if s.structure.Cell == nil {
		return pos, nil
	}
	cell := s.structure.Cell
	vecs := [3]chem.Vec3{cell.A, cell.B, cell.C}
	for d := 0; d < 3; d++ {
		mult := float64(occ.CellOffset[d])
		for k := 0; k < 3; k++ {
			pos[k] += mult * vecs[d][k]
		}
	}
	return pos, nil
}
