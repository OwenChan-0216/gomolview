package trajectory

import (
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
)

// Structure returns a new immutable molecular structure for the frame at
// zero-based slice index frameIndex. Atom IDs, SourceSite (row index), Element,
// and Label follow the header, and every structure derived from the document has
// the same Epoch. Positions are fresh slices owned by the returned structure;
// no document memory is shared. Bonds is nil and Cell is nil (v1 has no lattice);
// callers may run chem.InferBonds when inferred bonds are desired.
func (d *Document) Structure(frameIndex int) (*chem.Structure, error) {
	if d == nil {
		return nil, fmt.Errorf("%w: nil document", ErrInvalidFrameIndex)
	}
	if frameIndex < 0 || frameIndex >= len(d.Frames) {
		return nil, fmt.Errorf("%w: frame index %d, frame count %d", ErrInvalidFrameIndex, frameIndex, len(d.Frames))
	}
	if len(d.Header.Atoms) == 0 || len(d.Frames[frameIndex].Positions) != len(d.Header.Atoms) {
		return nil, fmt.Errorf("%w: positions length %d, atom count %d", ErrInvalidShape, len(d.Frames[frameIndex].Positions), len(d.Header.Atoms))
	}
	atoms := make([]chem.Atom, len(d.Header.Atoms))
	for i, spec := range d.Header.Atoms {
		elem, ok := chem.ElementFromSymbol(spec.Element)
		if !ok {
			return nil, fmt.Errorf("%w: unknown element %q", ErrProtocol, spec.Element)
		}
		pos := d.Frames[frameIndex].Positions[i]
		for _, v := range pos {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: non-finite position on atom %d", ErrNonFiniteNumber, i)
			}
		}
		label := spec.Label
		if label == "" {
			label = elem.Symbol()
		}
		atoms[i] = chem.Atom{
			ID:         chem.BaseCellAtomID(spec.ID),
			SourceSite: chem.SourceSiteID(i),
			Element:    elem,
			Label:      label,
			Position:   pos,
		}
	}
	return &chem.Structure{Epoch: 0, Atoms: atoms}, nil
}

// DisplacedStructure returns a new immutable structure at the equilibrium frame
// referenced by Vibrations.FrameIndex with every atom moved to
// positions[i] + amplitude * mode.Displacement[i], where modeIndex is the
// zero-based index into Vibrations.Modes. amplitude must be finite and the
// resulting coordinates must be finite. Each call returns fresh atom storage
// with the same Epoch as Structure.
func (d *Document) DisplacedStructure(modeIndex int, amplitude float64) (*chem.Structure, error) {
	if d == nil || d.Vibrations == nil {
		return nil, fmt.Errorf("%w: document has no vibrations", ErrInvalidVibration)
	}
	if modeIndex < 0 || modeIndex >= len(d.Vibrations.Modes) {
		return nil, fmt.Errorf("%w: mode index %d, mode count %d", ErrInvalidFrameIndex, modeIndex, len(d.Vibrations.Modes))
	}
	if math.IsNaN(amplitude) || math.IsInf(amplitude, 0) {
		return nil, fmt.Errorf("%w: amplitude %v", ErrNonFiniteNumber, amplitude)
	}
	refFrame := d.Vibrations.FrameIndex
	st, err := d.Structure(refFrame)
	if err != nil {
		return nil, err
	}
	mode := d.Vibrations.Modes[modeIndex]
	if len(mode.Displacement) != len(st.Atoms) {
		return nil, fmt.Errorf("%w: displacement atoms %d, atom count %d", ErrInvalidShape, len(mode.Displacement), len(st.Atoms))
	}
	for i := range st.Atoms {
		disp := mode.Displacement[i]
		for k := 0; k < 3; k++ {
			v := st.Atoms[i].Position[k] + amplitude*disp[k]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: displaced coordinate overflow at atom %d", ErrNonFiniteNumber, i)
			}
			st.Atoms[i].Position[k] = v
		}
	}
	return st, nil
}
