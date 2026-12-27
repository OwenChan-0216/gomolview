package viewer

import (
	"errors"
	"fmt"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
)

// ErrDegenerateGeometry reports a measurement whose geometry is undefined,
// such as coincident points for an angle or collinear points for a dihedral.
var ErrDegenerateGeometry = errors.New("viewer: degenerate measurement geometry")

// collinearTolerance bounds the sine of the angle between a bond and the
// central bond axis below which the two bonds are treated as collinear.
const collinearTolerance = 1e-12

// SelectionMeasurementKind identifies the geometric measurement supported by
// the number of atoms in a Selection.
type SelectionMeasurementKind uint8

const (
	// SelectionMeasurementNone indicates that the selection size does not
	// support a distance, angle, or dihedral measurement.
	SelectionMeasurementNone SelectionMeasurementKind = iota
	// SelectionMeasurementDistance indicates a two-atom distance measurement.
	SelectionMeasurementDistance
	// SelectionMeasurementAngle indicates a three-atom angle measurement with
	// the middle atom as the vertex.
	SelectionMeasurementAngle
	// SelectionMeasurementDihedral indicates a four-atom dihedral measurement.
	SelectionMeasurementDihedral
)

// MeasurementKind reports the measurement supported by len(s.Atoms): distance
// for 2 atoms, angle for 3 atoms, and dihedral for 4 atoms. All other counts
// return SelectionMeasurementNone. It does not validate atom identities or
// geometry.
func (s Selection) MeasurementKind() SelectionMeasurementKind {
	switch len(s.Atoms) {
	case 2:
		return SelectionMeasurementDistance
	case 3:
		return SelectionMeasurementAngle
	case 4:
		return SelectionMeasurementDihedral
	default:
		return SelectionMeasurementNone
	}
}

// MeasureAngle returns the angle in degrees between the vectors b->a and b->c,
// with b as the vertex. Positions follow MeasureDistance semantics: each
// occurrence position is its base-cell atom's Cartesian Position translated by
// its CellOffset lattice vectors, without minimum-image wrapping. The result
// lies in [0, 180] and is never NaN or Inf. Unknown atoms, nonzero CellOffset
// without a lattice, non-finite positions, or zero-length b->a or b->c vectors
// (a or c coincident with b) return an error and leave session state unchanged.
func (s *Session) MeasureAngle(a, b, c chem.AtomOccurrence) (float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pa, err := s.occurrencePositionLocked(a)
	if err != nil {
		return 0, err
	}
	pb, err := s.occurrencePositionLocked(b)
	if err != nil {
		return 0, err
	}
	pc, err := s.occurrencePositionLocked(c)
	if err != nil {
		return 0, err
	}
	u, okU := unitVector(subVec(pa, pb))
	v, okV := unitVector(subVec(pc, pb))
	if !okU || !okV {
		return 0, fmt.Errorf("%w: angle (%d,%d,%d) has coincident or non-finite positions", ErrDegenerateGeometry, a.BaseCellAtom, b.BaseCellAtom, c.BaseCellAtom)
	}
	cosine := math.Max(-1, math.Min(1, dotVec(u, v)))
	return math.Acos(cosine) * (180 / math.Pi), nil
}

// MeasureDihedral returns the signed torsion angle in degrees for the chain
// a-b-c-d using the IUPAC (Klyne-Prelog) convention: viewed from b toward c,
// the angle is positive when the proximal bond b->a must be rotated clockwise
// through less than 180 degrees to eclipse the distal bond c->d. Equivalently,
// with u the unit vector along b->c, v the component of b->a perpendicular to
// u, and w the component of c->d perpendicular to u, the angle is
// atan2((u x v) . w, v . w) converted to degrees, in [-180, 180] with cis = 0
// and trans = 180 (or -180 for zero rounding). Reversing the chain to
// (d,c,b,a) yields the same value. Positions follow MeasureDistance semantics,
// including CellOffset lattice translations without minimum-image wrapping.
// Unknown atoms, nonzero CellOffset without a lattice, non-finite positions,
// coincident b and c, or collinear (a,b,c) or (b,c,d) points (perpendicular
// component below 1e-12 of the bond length) return an error and never produce
// NaN or Inf. Session state is not modified.
func (s *Session) MeasureDihedral(a, b, c, d chem.AtomOccurrence) (float64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pa, err := s.occurrencePositionLocked(a)
	if err != nil {
		return 0, err
	}
	pb, err := s.occurrencePositionLocked(b)
	if err != nil {
		return 0, err
	}
	pc, err := s.occurrencePositionLocked(c)
	if err != nil {
		return 0, err
	}
	pd, err := s.occurrencePositionLocked(d)
	if err != nil {
		return 0, err
	}
	axis, okAxis := unitVector(subVec(pc, pb))
	if !okAxis {
		return 0, fmt.Errorf("%w: dihedral central bond (%d,%d) has zero or non-finite length", ErrDegenerateGeometry, b.BaseCellAtom, c.BaseCellAtom)
	}
	vn, okV := perpendicularUnit(subVec(pa, pb), axis)
	wn, okW := perpendicularUnit(subVec(pd, pc), axis)
	if !okV || !okW {
		return 0, fmt.Errorf("%w: dihedral (%d,%d,%d,%d) has collinear bonds or non-finite positions", ErrDegenerateGeometry, a.BaseCellAtom, b.BaseCellAtom, c.BaseCellAtom, d.BaseCellAtom)
	}
	x := dotVec(vn, wn)
	y := dotVec(crossVec(axis, vn), wn)
	deg := math.Atan2(y, x) * (180 / math.Pi)
	if deg == 0 {
		return 0, nil
	}
	if math.IsNaN(deg) || math.IsInf(deg, 0) {
		return 0, fmt.Errorf("%w: dihedral result is non-finite", ErrDegenerateGeometry)
	}
	return deg, nil
}

func subVec(a, b chem.Vec3) chem.Vec3 {
	return chem.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dotVec(a, b chem.Vec3) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crossVec(a, b chem.Vec3) chem.Vec3 {
	return chem.Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func normVec(v chem.Vec3) float64 {
	return math.Hypot(math.Hypot(v[0], v[1]), v[2])
}

func unitVector(v chem.Vec3) (chem.Vec3, bool) {
	n := normVec(v)
	if !(n > 0) || math.IsInf(n, 0) {
		return chem.Vec3{}, false
	}
	u := chem.Vec3{v[0] / n, v[1] / n, v[2] / n}
	for _, c := range u {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return chem.Vec3{}, false
		}
	}
	return u, true
}

func perpendicularUnit(bond, axis chem.Vec3) (chem.Vec3, bool) {
	n := normVec(bond)
	if !(n > 0) || math.IsInf(n, 0) {
		return chem.Vec3{}, false
	}
	d := dotVec(bond, axis)
	perp := chem.Vec3{
		bond[0] - d*axis[0],
		bond[1] - d*axis[1],
		bond[2] - d*axis[2],
	}
	if normVec(perp) <= collinearTolerance*n {
		return chem.Vec3{}, false
	}
	return unitVector(perp)
}
