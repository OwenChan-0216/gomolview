package viewer

import (
	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// Vec3 is a three-dimensional view-space vector in Angstroms.
type Vec3 [3]float32

// Color contains straight, non-premultiplied RGBA components in [0, 1].
type Color = [4]float32

// Projection identifies the camera projection model.
type Projection uint8

const (
	// ProjectionOrthographic uses parallel view rays.
	ProjectionOrthographic Projection = iota
	// ProjectionPerspective uses view rays passing through the eye.
	ProjectionPerspective
)

// Camera defines a right-handed view. Target and Eye are scene-space positions
// in Angstroms. Up is a unit vector orthogonal to Target-Eye. OrthoHeight is
// the full visible vertical extent in Angstroms and is positive for orthographic
// projection. FovY is in radians and is in (0, pi) for perspective projection.
// Near and Far are positive view-space distances in Angstroms with Near < Far.
type Camera struct {
	Projection  Projection
	Eye         Vec3
	Target      Vec3
	Up          Vec3
	OrthoHeight float32
	FovY        float32
	Near        float32
	Far         float32
}

// Representation identifies the molecular display representation.
type Representation uint8

const (
	// RepresentationBallAndStick displays atoms as spheres and bonds as cylinders.
	RepresentationBallAndStick Representation = iota
	// RepresentationWireframe displays the molecular framework as lines.
	RepresentationWireframe
	// RepresentationSpaceFilling displays atoms with their space-filling radii.
	RepresentationSpaceFilling
)

// Style controls scene compilation. AtomRadiusScale is a positive dimensionless
// factor. BondRadius is in Angstroms and is positive for ball-and-stick display.
// BallAndStickVDWScale overrides the ball-and-stick van der Waals sphere fraction
// (zero selects the default 0.30); BondColors overrides the palette bond coloring
// when non-zero (BondColorDefault).
type Style struct {
	Representation       Representation
	AtomRadiusScale      float32
	BondRadius           float32
	BallAndStickVDWScale float32
	BondColors           BondColorScheme
}

// Selection contains domain identities rather than snapshot-local slice indices.
// Atoms preserves first-insertion order (input order for SelectAtoms and
// SetSelection, deduplicated in first-seen order by SelectAtoms). It is not a
// strict most-recent-last list: re-adding an already-selected atom with
// SelectionAdd keeps its earlier slice position even though Active becomes
// that atom. For geometry measurements on the trailing 2, 3, or 4 entries of
// Atoms, MeasureAngle uses Atoms[len-2] as vertex and MeasureDihedral uses
// Atoms[len-3] and Atoms[len-2] as the central bond; Active identifies the most
// recently selected atom and may sit anywhere in Atoms. Use MeasurementKind to
// map a selection size to the measurement it supports.
type Selection struct {
	Atoms     []chem.AtomOccurrence
	Active    chem.AtomOccurrence
	HasActive bool
}

func (s Selection) clone() Selection {
	s.Atoms = append([]chem.AtomOccurrence(nil), s.Atoms...)
	return s
}

// Snapshot is a consistent view of a Session at one Revision. Treat it as
// read-only while sharing it with a renderer or another goroutine. ModelEpoch
// identifies the current structure generation and advances on SetStructure.
// Camera changes do not rebuild chemical topology or periodic geometry.
type Snapshot struct {
	Revision   uint64
	ModelEpoch chem.ModelEpoch
	Camera     Camera
	Style      Style
	Selection  Selection

	scene    *scene.Scene
	sceneErr error
}

// Quality identifies the rendering quality budget.
type Quality uint8

const (
	// QualityInteractive prioritizes input responsiveness.
	QualityInteractive Quality = iota
	// QualityFinal prioritizes stationary image quality.
	QualityFinal
)

// RenderOptions controls one frame. Scale is the internal rendering resolution
// relative to the destination's physical pixels and must be in (0, 1].
// Background contains straight, non-premultiplied RGBA components. SelectionColor
// optionally overrides the selection highlight base color (zero selects the
// default gold); it is applied per frame without scene recompilation.
type RenderOptions struct {
	Quality        Quality
	Scale          float32
	Background     [4]float32
	SelectionColor Color
}
