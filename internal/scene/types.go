package scene

import "github.com/OwenChan-0216/gomolview/chem"

// Vec3 is a three-dimensional scene-space vector in Angstroms.
// Scene coordinates equal source coordinates minus Scene.Origin, converted to float32.
type Vec3 [3]float32

// Color contains straight, non-premultiplied RGBA components in the range [0, 1].
type Color [4]float32

// PickKind identifies the kind of object referenced by a PickTarget.
type PickKind uint8

const (
	// PickNone identifies the reserved empty pick target.
	PickNone PickKind = iota
	// PickAtom identifies an atom occurrence.
	PickAtom
	// PickBond identifies a bond occurrence and its two endpoints.
	PickBond
)

// PickTarget maps a snapshot-local PickID back to stable domain identities.
type PickTarget struct {
	Kind PickKind
	Atom chem.AtomOccurrence
	Bond chem.BondID
	From chem.AtomOccurrence
	To   chem.AtomOccurrence
}

// Primitive flags control visibility and display state.
const (
	// FlagHidden excludes a primitive from rendering and picking.
	FlagHidden uint32 = 1 << iota
	// FlagSelected marks a primitive as selected.
	FlagSelected
)

// Sphere is one renderable atom sphere.
type Sphere struct {
	Center Vec3
	Radius float32
	Color  Color
	Flags  uint32
	PickID uint32
}

// Cylinder is one renderable bond cylinder. ColorA and ColorB apply to the
// Start and End halves respectively.
type Cylinder struct {
	Start  Vec3
	End    Vec3
	Radius float32
	ColorA Color
	ColorB Color
	Flags  uint32
	PickID uint32
}

// LineSegment is one renderable line with a width in physical pixels.
// When TwoColor is true, the Start half uses Color and the End half uses
// ColorB, meeting at the 3D midpoint; otherwise Color applies to the whole
// segment and ColorB is ignored.
type LineSegment struct {
	Start    Vec3
	End      Vec3
	Color    Color
	ColorB   Color
	WidthPx  float32
	Flags    uint32
	PickID   uint32
	TwoColor bool
}

// AtomDisplacement is a display offset vector in Angstroms for a base-cell atom.
// It is rendered as non-pickable arrow lines and never alters atom coordinates.
type AtomDisplacement struct {
	Atom   chem.BaseCellAtomID
	Vector chem.Vec3
}

// Cursor is a non-pickable screen-facing ring marker centered on an atom
// occurrence. Radius is the ring centerline radius in scene units.
type Cursor struct {
	Center Vec3
	Radius float32
	Color  Color
}

// Scene is an immutable render snapshot at the corresponding Session revision.
// PickID zero means no target; every nonzero PickID is an index into Picks,
// whose first entry is reserved for PickNone. Primitive radii must be positive,
// and line widths must be positive physical pixels. Cursor is an optional
// non-pickable overlay and never adds entries to Picks or the geometry slices.
type Scene struct {
	Revision  uint64
	Origin    chem.Vec3
	Spheres   []Sphere
	Cylinders []Cylinder
	Lines     []LineSegment
	Cursor    *Cursor
	Picks     []PickTarget
}
