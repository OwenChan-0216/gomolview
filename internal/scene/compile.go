package scene

import (
	"errors"
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
)

// Representation identifies the molecular display representation.
type Representation uint8

const (
	// RepresentationBallAndStick draws atoms as spheres (30% of the selected
	// radius scheme's base radius by default) and bonds as cylinders with
	// ColorA/ColorB halves (endpoint element colors by default).
	RepresentationBallAndStick Representation = iota
	// RepresentationWireframe draws bonds as LineSegments with Color on the From
	// half and ColorB on the To half (TwoColor set for element two-color bonds)
	// and omits atom
	// spheres. Bond PickTargets are attached to the lines so bonds remain
	// pickable.
	RepresentationWireframe
	// RepresentationSpaceFilling draws atoms as van der Waals-radius spheres
	// (the CPK space-filling model) and omits bond cylinders and lines.
	RepresentationSpaceFilling

	// RepresentationCPK is an alias for RepresentationSpaceFilling.
	RepresentationCPK = RepresentationSpaceFilling
)

// Default values applied by Compile when the corresponding Params field is zero.
const (
	// DefaultAtomRadiusScale is the default dimensionless atom radius factor.
	DefaultAtomRadiusScale float32 = 1
	// DefaultBondRadius is the default bond cylinder radius in Angstroms.
	// At 0.12 Angstroms a default hydrogen sphere (0.36 Angstroms) has three
	// times the stick radius.
	DefaultBondRadius float32 = 0.12
	// DefaultMaxCellInstances is the default cap on expanded atom occurrences.
	DefaultMaxCellInstances = 10000

	// ballAndStickVDWScale scales van der Waals radii for ball-and-stick
	// spheres. It sits between PyMOL preset.ball_and_stick's 0.25
	// (https://github.com/schrodinger/pymol-open-source/blob/master/modules/pymol/preset.py)
	// and VESTA's non-space-filling 0.40 sphere factor
	// (https://jp-minerals.org/vesta/en/doc/VESTAch5.html), keeping H/O at the
	// van der Waals ratio rather than the much smaller covalent H/O ratio.
	// This is a project display choice, not a chemical or standardized value.
	ballAndStickVDWScale float32 = 0.30

	wireframeLineWidthPx     float32 = 2
	cellLineWidthPx          float32 = 1
	displacementLineWidthPx  float32 = 3
	maxDisplacementComponent         = 1e6
	cursorRingRadiusFactor   float32 = 1.45
)

// Sentinel errors reported by Compile. Callers should match them with errors.Is.
var (
	// ErrNilStructure reports a nil structure passed to Compile.
	ErrNilStructure = errors.New("scene: nil structure")
	// ErrInvalidParams reports negative, non-finite, unsupported, or otherwise
	// invalid display parameters.
	ErrInvalidParams = errors.New("scene: invalid parameters")
	// ErrInvalidStructure reports inconsistent topology such as duplicate atom
	// IDs, bonds referencing unknown atoms, zero-Shift self-bonds, or periodic
	// shifts without a lattice.
	ErrInvalidStructure = errors.New("scene: invalid structure")
	// ErrLimitExceeded reports expansion larger than MaxCellInstances or the
	// representable integer range.
	ErrLimitExceeded = errors.New("scene: limit exceeded")
)

// Params specifies display settings for compiling a chem.Structure into a
// backend-independent Scene. Zero values select documented defaults; negative
// values (and NaN or Inf scales/radii) are rejected.
//
// Supercell replication is non-destructive: structure is never mutated and atom
// positions are computed as Atom.Position + off.A + ... without wrapping into
// the base cell. Boundary bond policy: a PeriodicBond template is expanded once
// per supercell origin offset O as From occurrence (b.From, O) and To
// occurrence (b.To, O+b.Shift); the bond primitive is emitted only when both
// endpoint occurrences lie inside the generated supercell occurrence set, so
// dangling bonds pointing out of the supercell block are omitted and every
// emitted bond connects two present atom occurrences.
type Params struct {
	// Revision is copied verbatim to Scene.Revision; the caller owns revision
	// numbering (zero is allowed).
	Revision uint64
	// Representation selects ball-and-stick, wireframe, or CPK space-filling
	// output. The zero value is RepresentationBallAndStick.
	Representation Representation
	// AtomRadiusScale multiplies the mode's base sphere radius (the selected
	// radius scheme's sphere radius; by default 30% of the table van der Waals
	// radius in ball-and-stick mode and full van der Waals in space-filling). Zero selects DefaultAtomRadiusScale
	// (1, the unscaled default sphere size for the mode). It must be finite
	// and non-negative, and the resulting sphere radius must be positive and
	// finite.
	AtomRadiusScale float32
	// BallAndStickVDWScale overrides the van der Waals sphere fraction used in
	// ball-and-stick mode (0.30 by default) and ignored when RadiusCordero uses
	// covalent base radii. Zero selects the 0.30 default. It must be finite and
	// non-negative; AtomRadiusScale multiplies the resulting base radius.
	BallAndStickVDWScale float32
	// Palette customizes element colors, radii, bond colors, and overlay colors.
	// Zero fields select the pre-palette defaults.
	Palette Palette
	// BondRadius is the cylinder radius in Angstroms for ball-and-stick mode.
	// Zero selects DefaultBondRadius. It must be finite and non-negative. It
	// is unused by wireframe and space-filling modes.
	BondRadius float32
	// Supercell gives replication factors along lattice vectors A, B, C. A
	// zero component selects 1; negative components are invalid. Along a
	// direction with Lattice.Periodic[d] == false the effective multiplier is
	// forced to 1 (only offset 0 is generated). Multipliers greater than 1
	// require structure.Cell to be non-nil. Offsets run over [0, n[d]).
	Supercell [3]int
	// MaxCellInstances bounds the number of expanded atom occurrences
	// (len(Atoms) times the number of generated cell offsets) as well as each
	// effective supercell axis length. Zero selects DefaultMaxCellInstances;
	// negative values are invalid.
	MaxCellInstances int
	// SelectedAtoms lists atom occurrences marked FlagSelected. Bond
	// primitives are marked FlagSelected only when both endpoint occurrences
	// are selected. Entries outside the expanded supercell are ignored.
	SelectedAtoms []chem.AtomOccurrence
	// HiddenAtoms lists atom occurrences marked FlagHidden. Hidden primitives
	// and bond primitives with at least one hidden endpoint carry FlagHidden
	// and PickID zero (so they are excluded from rendering and picking).
	// FlagSelected is orthogonal to FlagHidden and is still set when both
	// apply. Entries outside the expanded supercell are ignored.
	HiddenAtoms []chem.AtomOccurrence
	// Displacements lists per-base-cell-atom display offset vectors in
	// Angstroms. Non-zero vectors on visible atom occurrences emit an arrow
	// made of LineSegments with PickID zero and Flags zero; atom IDs absent
	// from the structure are ignored and duplicate atom IDs are rejected.
	Displacements []AtomDisplacement
	// CursorAtom selects the atom occurrence for a non-pickable ring marker
	// (cyan by default, or Palette.Cursor). Unknown atom IDs, offsets without a lattice, and offsets along
	// non-periodic lattice directions return ErrInvalidParams. Nonzero offsets
	// along periodic directions address that periodic image. A cursor on a
	// HiddenAtoms occurrence produces no marker.
	CursorAtom *chem.AtomOccurrence
}

// Compile derives an immutable render snapshot from structure and params. It
// performs no bond inference and no symmetry expansion: only the bonds already
// present in structure.Bonds are expanded, and their provenance remains in the
// source structure. All returned slices are freshly allocated and owned by the
// returned Scene, which callers must treat as read-only.
//
// Scene coordinates equal Cartesian source coordinates minus Scene.Origin
// (the bounding-box midpoint of the expanded atoms) converted to float32.
// Picks[0] is always reserved as PickTarget{Kind: PickNone}; hidden primitives
// have PickID zero and all other primitives carry a valid nonzero index into
// Picks. Line widths and primitive radii are positive. Cell lines (when
// structure.Cell is non-nil) are the 12 edges of the supercell parallelepiped
// spanned by n[0]*A, n[1]*B, n[2]*C, with PickID zero and no selection/hidden
// flags. Bonds whose two endpoints coincide in scene space are skipped.
// Displacement arrows are appended to Lines with PickID zero and do not
// add entries to Picks.
func Compile(structure *chem.Structure, params Params) (*Scene, error) {
	if structure == nil {
		return nil, ErrNilStructure
	}
	p, err := normalizeParams(params)
	if err != nil {
		return nil, err
	}
	cell := chem.Lattice{}
	hasCell := structure.Cell != nil
	if hasCell {
		cell = *structure.Cell
	}

	atomIndexByID := make(map[chem.BaseCellAtomID]int, len(structure.Atoms))
	for i, a := range structure.Atoms {
		if _, dup := atomIndexByID[a.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate atom ID %d", ErrInvalidStructure, a.ID)
		}
		atomIndexByID[a.ID] = i
	}
	for _, b := range structure.Bonds {
		if _, ok := atomIndexByID[b.From]; !ok {
			return nil, fmt.Errorf("%w: bond %d references unknown From atom %d", ErrInvalidStructure, b.ID, b.From)
		}
		if _, ok := atomIndexByID[b.To]; !ok {
			return nil, fmt.Errorf("%w: bond %d references unknown To atom %d", ErrInvalidStructure, b.ID, b.To)
		}
		if b.From == b.To && b.Shift == (chem.CellOffset{}) {
			return nil, fmt.Errorf("%w: zero-shift self-bond %d", ErrInvalidStructure, b.ID)
		}
		if !hasCell && b.Shift != (chem.CellOffset{}) {
			return nil, fmt.Errorf("%w: bond %d has nonzero shift without lattice", ErrInvalidStructure, b.ID)
		}
	}

	n, numCells, err := effectiveSupercell(p, structure, hasCell)
	if err != nil {
		return nil, err
	}
	totalOcc := len(structure.Atoms) * numCells
	if totalOcc > p.MaxCellInstances {
		return nil, fmt.Errorf("%w: %d atom occurrences exceed %d", ErrLimitExceeded, totalOcc, p.MaxCellInstances)
	}

	entries, origin := buildOccurrences(structure, cell, hasCell, n, numCells, p)
	if err != nil {
		return nil, err
	}

	out := &Scene{
		Revision:  p.Revision,
		Origin:    origin,
		Spheres:   make([]Sphere, 0),
		Cylinders: make([]Cylinder, 0),
		Lines:     make([]LineSegment, 0),
		Picks:     []PickTarget{{Kind: PickNone}},
	}

	if p.Representation != RepresentationWireframe {
		out.Spheres = make([]Sphere, 0, len(entries))
		for _, e := range entries {
			pickID, err := appendPick(out, e.flags, PickTarget{Kind: PickAtom, Atom: e.occ})
			if err != nil {
				return nil, err
			}
			radius := e.sphereBase * p.AtomRadiusScale
			if !(radius > 0) || math.IsInf(float64(radius), 0) {
				return nil, fmt.Errorf("%w: non-positive or non-finite sphere radius %v", ErrInvalidParams, radius)
			}
			out.Spheres = append(out.Spheres, Sphere{
				Center: e.center,
				Radius: radius,
				Color:  e.color,
				Flags:  e.flags,
				PickID: pickID,
			})
		}
	}

	for ci := 0; ci < numCells; ci++ {
		originOff := offsetForLinear(ci, n)
		for _, b := range structure.Bonds {
			toOff64 := [3]int64{
				int64(originOff[0]) + int64(b.Shift[0]),
				int64(originOff[1]) + int64(b.Shift[1]),
				int64(originOff[2]) + int64(b.Shift[2]),
			}
			inBlock := true
			for d := 0; d < 3; d++ {
				if toOff64[d] < 0 || toOff64[d] >= int64(n[d]) {
					inBlock = false
					break
				}
			}
			if !inBlock {
				continue
			}
			toOff := chem.CellOffset{int32(toOff64[0]), int32(toOff64[1]), int32(toOff64[2])}
			fromIdx := cellLinearIndex(originOff, n)*len(structure.Atoms) + atomIndexByID[b.From]
			toIdx := cellLinearIndex(toOff, n)*len(structure.Atoms) + atomIndexByID[b.To]
			fromE, toE := entries[fromIdx], entries[toIdx]
			if fromE.center == toE.center {
				continue
			}
			flags := uint32(0)
			if fromE.flags&FlagSelected != 0 && toE.flags&FlagSelected != 0 {
				flags |= FlagSelected
			}
			if fromE.flags&FlagHidden != 0 || toE.flags&FlagHidden != 0 {
				flags |= FlagHidden
			}
			pickID, err := appendPick(out, flags, PickTarget{
				Kind: PickBond,
				Bond: b.ID,
				From: fromE.occ,
				To:   toE.occ,
			})
			if err != nil {
				return nil, err
			}
			bondA, bondB := bondColorsFor(p.palette.BondColors, fromE.color, toE.color)
			switch p.Representation {
			case RepresentationBallAndStick:
				out.Cylinders = append(out.Cylinders, Cylinder{
					Start:  fromE.center,
					End:    toE.center,
					Radius: p.BondRadius,
					ColorA: bondA,
					ColorB: bondB,
					Flags:  flags,
					PickID: pickID,
				})
			case RepresentationWireframe:
				out.Lines = append(out.Lines, LineSegment{
					Start:    fromE.center,
					End:      toE.center,
					Color:    bondA,
					ColorB:   bondB,
					TwoColor: p.palette.BondColors == BondColorElements,
					WidthPx:  wireframeLineWidthPx,
					Flags:    flags,
					PickID:   pickID,
				})
			case RepresentationSpaceFilling:
			}
		}
	}

	if hasCell {
		out.Lines = append(out.Lines, cellLines(cell, n, origin, p.palette.CellLine)...)
	}
	out.Lines = appendDisplacementLines(out.Lines, entries, p.Displacements, origin, p.palette.Vibration)
	if p.CursorAtom != nil {
		cursor, ok, err := buildCursor(*p.CursorAtom, structure, cell, hasCell, entries, origin, p)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Cursor = &cursor
		}
	}
	return out, nil
}

type normalizedParams struct {
	Params
	sphereVDWScale float32
	palette        Palette
}

func normalizeParams(in Params) (normalizedParams, error) {
	out := normalizedParams{Params: in}
	out.sphereVDWScale = in.BallAndStickVDWScale
	if out.sphereVDWScale == 0 {
		out.sphereVDWScale = ballAndStickVDWScale
	}
	if !finiteNonNegative(out.sphereVDWScale) || out.sphereVDWScale <= 0 {
		return normalizedParams{}, fmt.Errorf("%w: BallAndStickVDWScale must be finite and positive, got %v", ErrInvalidParams, in.BallAndStickVDWScale)
	}
	pal, err := normalizePalette(in.Palette)
	if err != nil {
		return normalizedParams{}, err
	}
	out.palette = pal
	if in.CursorAtom != nil {
		cursor := *in.CursorAtom
		out.CursorAtom = &cursor
	}
	if len(in.Displacements) > 0 {
		out.Displacements = append([]AtomDisplacement(nil), in.Displacements...)
		seen := make(map[chem.BaseCellAtomID]struct{}, len(out.Displacements))
		for _, d := range out.Displacements {
			if _, dup := seen[d.Atom]; dup {
				return normalizedParams{}, fmt.Errorf("%w: duplicate displacement atom ID %d", ErrInvalidParams, d.Atom)
			}
			seen[d.Atom] = struct{}{}
			for _, c := range d.Vector {
				if math.IsNaN(c) || math.IsInf(c, 0) || math.Abs(c) > maxDisplacementComponent {
					return normalizedParams{}, fmt.Errorf("%w: invalid displacement component %v for atom %d", ErrInvalidParams, c, d.Atom)
				}
			}
		}
	}
	if in.Representation != RepresentationBallAndStick &&
		in.Representation != RepresentationWireframe &&
		in.Representation != RepresentationSpaceFilling {
		return normalizedParams{}, fmt.Errorf("%w: unsupported representation %d", ErrInvalidParams, in.Representation)
	}
	if !finiteNonNegative(in.AtomRadiusScale) {
		return normalizedParams{}, fmt.Errorf("%w: AtomRadiusScale must be finite and non-negative, got %v", ErrInvalidParams, in.AtomRadiusScale)
	}
	if out.AtomRadiusScale == 0 {
		out.AtomRadiusScale = DefaultAtomRadiusScale
	}
	if !finiteNonNegative(in.BondRadius) {
		return normalizedParams{}, fmt.Errorf("%w: BondRadius must be finite and non-negative, got %v", ErrInvalidParams, in.BondRadius)
	}
	if out.BondRadius == 0 {
		out.BondRadius = DefaultBondRadius
	}
	for d := 0; d < 3; d++ {
		if in.Supercell[d] < 0 {
			return normalizedParams{}, fmt.Errorf("%w: negative supercell factor %d on axis %d", ErrInvalidParams, in.Supercell[d], d)
		}
		if out.Supercell[d] == 0 {
			out.Supercell[d] = 1
		}
	}
	if in.MaxCellInstances < 0 {
		return normalizedParams{}, fmt.Errorf("%w: negative MaxCellInstances %d", ErrInvalidParams, in.MaxCellInstances)
	}
	if out.MaxCellInstances == 0 {
		out.MaxCellInstances = DefaultMaxCellInstances
	}
	return out, nil
}

func finiteNonNegative(v float32) bool {
	return v >= 0 && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func effectiveSupercell(p normalizedParams, s *chem.Structure, hasCell bool) ([3]int, int, error) {
	n := p.Supercell
	if !hasCell {
		for d := 0; d < 3; d++ {
			if n[d] != 1 {
				return [3]int{}, 0, fmt.Errorf("%w: supercell factor %d on axis %d requires a lattice", ErrInvalidParams, n[d], d)
			}
		}
		return [3]int{1, 1, 1}, 1, nil
	}
	maxInst := p.MaxCellInstances
	numCells := 1
	for d := 0; d < 3; d++ {
		if !s.Cell.Periodic[d] {
			n[d] = 1
		}
		if n[d] > maxInst || n[d] > math.MaxInt32 {
			return [3]int{}, 0, fmt.Errorf("%w: supercell axis %d factor %d exceeds limit %d", ErrLimitExceeded, d, n[d], maxInst)
		}
		if numCells > maxInst/n[d] {
			return [3]int{}, 0, fmt.Errorf("%w: supercell cell count exceeds %d", ErrLimitExceeded, maxInst)
		}
		numCells *= n[d]
	}
	if len(s.Atoms) > 0 && numCells > maxInst/len(s.Atoms) {
		return [3]int{}, 0, fmt.Errorf("%w: atom occurrences exceed %d", ErrLimitExceeded, maxInst)
	}
	return n, numCells, nil
}

type occurrenceEntry struct {
	occ        chem.AtomOccurrence
	cart       chem.Vec3
	center     Vec3
	color      Color
	sphereBase float32
	flags      uint32
}

func buildOccurrences(s *chem.Structure, cell chem.Lattice, hasCell bool, n [3]int, numCells int, p normalizedParams) ([]occurrenceEntry, chem.Vec3) {
	selected := make(map[chem.AtomOccurrence]struct{}, len(p.SelectedAtoms))
	for _, occ := range p.SelectedAtoms {
		selected[occ] = struct{}{}
	}
	hidden := make(map[chem.AtomOccurrence]struct{}, len(p.HiddenAtoms))
	for _, occ := range p.HiddenAtoms {
		hidden[occ] = struct{}{}
	}

	entries := make([]occurrenceEntry, 0, len(s.Atoms)*numCells)
	var minC, maxC [3]float64
	for ci := 0; ci < numCells; ci++ {
		off := offsetForLinear(ci, n)
		for _, a := range s.Atoms {
			cart := translateCart(a.Position, off, cell, hasCell)
			color := elementColorFor(p.palette.ElementColors, a.Element)
			sphereBase := radiusBaseFor(p.palette.Radii, a.Element, p.sphereVDWScale, p.Representation == RepresentationSpaceFilling)
			occ := chem.AtomOccurrence{BaseCellAtom: a.ID, CellOffset: off}
			flags := uint32(0)
			if _, ok := selected[occ]; ok {
				flags |= FlagSelected
			}
			if _, ok := hidden[occ]; ok {
				flags |= FlagHidden
			}
			if len(entries) == 0 {
				minC, maxC = [3]float64(cart), [3]float64(cart)
			} else {
				for d := 0; d < 3; d++ {
					if cart[d] < minC[d] {
						minC[d] = cart[d]
					}
					if cart[d] > maxC[d] {
						maxC[d] = cart[d]
					}
				}
			}
			entries = append(entries, occurrenceEntry{
				occ:        occ,
				cart:       cart,
				color:      color,
				sphereBase: sphereBase,
				flags:      flags,
			})
		}
	}
	origin := chem.Vec3{}
	if len(entries) > 0 {
		for d := 0; d < 3; d++ {
			origin[d] = minC[d] + (maxC[d]-minC[d])/2
		}
	}
	for i := range entries {
		entries[i].center = toSceneVec(entries[i].cart, origin)
	}
	return entries, origin
}

func translateCart(pos chem.Vec3, off chem.CellOffset, cell chem.Lattice, hasCell bool) chem.Vec3 {
	out := pos
	if !hasCell {
		return out
	}
	vecs := [3]chem.Vec3{cell.A, cell.B, cell.C}
	for d := 0; d < 3; d++ {
		mult := float64(off[d])
		for k := 0; k < 3; k++ {
			out[k] += mult * vecs[d][k]
		}
	}
	return out
}

func toSceneVec(cart, origin chem.Vec3) Vec3 {
	return Vec3{
		float32(cart[0] - origin[0]),
		float32(cart[1] - origin[1]),
		float32(cart[2] - origin[2]),
	}
}

func buildCursor(occ chem.AtomOccurrence, s *chem.Structure, cell chem.Lattice, hasCell bool, entries []occurrenceEntry, origin chem.Vec3, p normalizedParams) (Cursor, bool, error) {
	var atom *chem.Atom
	for i := range s.Atoms {
		if s.Atoms[i].ID == occ.BaseCellAtom {
			atom = &s.Atoms[i]
			break
		}
	}
	if atom == nil {
		return Cursor{}, false, fmt.Errorf("%w: cursor atom ID %d not in structure", ErrInvalidParams, occ.BaseCellAtom)
	}
	if !hasCell && occ.CellOffset != (chem.CellOffset{}) {
		return Cursor{}, false, fmt.Errorf("%w: cursor cell offset %v requires a lattice", ErrInvalidParams, occ.CellOffset)
	}
	for d := 0; d < 3; d++ {
		if occ.CellOffset[d] != 0 && hasCell && !cell.Periodic[d] {
			return Cursor{}, false, fmt.Errorf("%w: cursor cell offset %v on non-periodic axis %d", ErrInvalidParams, occ.CellOffset, d)
		}
	}
	atomBase := radiusBaseFor(p.palette.Radii, atom.Element, p.sphereVDWScale, p.Representation == RepresentationSpaceFilling)
	atomRadius := atomBase * p.AtomRadiusScale
	if !(atomRadius > 0) || math.IsInf(float64(atomRadius), 0) {
		return Cursor{}, false, fmt.Errorf("%w: non-positive or non-finite cursor radius %v", ErrInvalidParams, atomRadius)
	}

	var center Vec3
	hidden := false
	foundEntry := false
	for i := range entries {
		if entries[i].occ == occ {
			center = entries[i].center
			hidden = entries[i].flags&FlagHidden != 0
			foundEntry = true
			break
		}
	}
	if !foundEntry {
		center = toSceneVec(translateCart(atom.Position, occ.CellOffset, cell, hasCell), origin)
		for _, h := range p.HiddenAtoms {
			if h == occ {
				hidden = true
				break
			}
		}
	}
	if hidden {
		return Cursor{}, false, nil
	}
	return Cursor{
		Center: center,
		Radius: atomRadius * cursorRingRadiusFactor,
		Color:  p.palette.Cursor,
	}, true, nil
}

func cellLinearIndex(off chem.CellOffset, n [3]int) int {
	return (int(off[0])*n[1]+int(off[1]))*n[2] + int(off[2])
}

func offsetForLinear(ci int, n [3]int) chem.CellOffset {
	i2 := ci % n[2]
	q := ci / n[2]
	i1 := q % n[1]
	i0 := q / n[1]
	return chem.CellOffset{int32(i0), int32(i1), int32(i2)}
}

func appendPick(s *Scene, flags uint32, target PickTarget) (uint32, error) {
	if flags&FlagHidden != 0 {
		return 0, nil
	}
	if uint64(len(s.Picks)) >= math.MaxUint32 {
		return 0, fmt.Errorf("%w: pick table exceeds uint32 range", ErrLimitExceeded)
	}
	s.Picks = append(s.Picks, target)
	return uint32(len(s.Picks) - 1), nil
}

func appendDisplacementLines(lines []LineSegment, entries []occurrenceEntry, displacements []AtomDisplacement, origin chem.Vec3, color Color) []LineSegment {
	if len(displacements) == 0 {
		return lines
	}
	byAtom := make(map[chem.BaseCellAtomID]chem.Vec3, len(displacements))
	for _, d := range displacements {
		byAtom[d.Atom] = d.Vector
	}
	for _, e := range entries {
		if e.flags&FlagHidden != 0 {
			continue
		}
		vec, ok := byAtom[e.occ.BaseCellAtom]
		if !ok {
			continue
		}
		length := math.Sqrt(vec[0]*vec[0] + vec[1]*vec[1] + vec[2]*vec[2])
		if length == 0 {
			continue
		}
		ux := float32(vec[0] / length)
		uy := float32(vec[1] / length)
		uz := float32(vec[2] / length)
		start := e.center
		tipCart := e.cart
		for axis := 0; axis < 3; axis++ {
			tipCart[axis] += vec[axis]
		}
		tip := toSceneVec(tipCart, origin)
		if tip == start {
			continue
		}
		headLen := float32(0.3 * length)
		halfWidth := float32(0.15 * length)
		var ref [3]float32
		if math.Abs(float64(uz)) < 0.9 {
			ref = [3]float32{0, 0, 1}
		} else {
			ref = [3]float32{1, 0, 0}
		}
		px := uy*ref[2] - uz*ref[1]
		py := uz*ref[0] - ux*ref[2]
		pz := ux*ref[1] - uy*ref[0]
		pLen := float32(math.Sqrt(float64(px*px + py*py + pz*pz)))
		if pLen == 0 {
			continue
		}
		px /= pLen
		py /= pLen
		pz /= pLen
		bx := tip[0] - ux*headLen
		by := tip[1] - uy*headLen
		bz := tip[2] - uz*headLen
		wing1 := Vec3{bx + px*halfWidth, by + py*halfWidth, bz + pz*halfWidth}
		wing2 := Vec3{bx - px*halfWidth, by - py*halfWidth, bz - pz*halfWidth}
		lines = append(lines,
			LineSegment{Start: start, End: tip, Color: color, WidthPx: displacementLineWidthPx},
			LineSegment{Start: tip, End: wing1, Color: color, WidthPx: displacementLineWidthPx},
			LineSegment{Start: tip, End: wing2, Color: color, WidthPx: displacementLineWidthPx},
		)
	}
	return lines
}

func cellLines(cell chem.Lattice, n [3]int, origin chem.Vec3, color Color) []LineSegment {
	vecs := [3]chem.Vec3{cell.A, cell.B, cell.C}
	cornerPos := func(bits int) Vec3 {
		cart := [3]float64{}
		for d := 0; d < 3; d++ {
			if bits&(1<<d) != 0 {
				mult := float64(n[d])
				for k := 0; k < 3; k++ {
					cart[k] += mult * vecs[d][k]
				}
			}
		}
		return toSceneVec(cart, origin)
	}
	var corners [8]Vec3
	for b := 0; b < 8; b++ {
		corners[b] = cornerPos(b)
	}
	lines := make([]LineSegment, 0, 12)
	for d := 0; d < 3; d++ {
		bit := 1 << d
		for b := 0; b < 8; b++ {
			if b&bit == 0 {
				lines = append(lines, LineSegment{
					Start:   corners[b],
					End:     corners[b|bit],
					Color:   color,
					WidthPx: cellLineWidthPx,
				})
			}
		}
	}
	return lines
}
