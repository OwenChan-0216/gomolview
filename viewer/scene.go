package viewer

import (
	"math"
	"slices"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// SceneParams controls geometry derivation that is independent of atom style.
// Zero Supercell components and MaxCellInstances select scene package defaults.
type SceneParams struct {
	Supercell        [3]int
	MaxCellInstances int
	HiddenAtoms      []chem.AtomOccurrence
}

// SetSceneParams replaces geometry parameters and compiles a new scene.
// Unchanged parameters are a no-op. On error, the previous parameters, scene,
// and revision remain unchanged.
func (s *Session) SetSceneParams(params SceneParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.applySceneParamsLocked(params)
}

// SetSceneParamsIfRevision replaces geometry parameters only when the current
// revision equals expected. A stale revision returns an error matching
// ErrStaleRevision. On compile error, all state remains unchanged.
func (s *Session) SetSceneParamsIfRevision(expected uint64, params SceneParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revision != expected {
		return &StaleRevisionError{Expected: expected, Current: s.revision}
	}
	return s.applySceneParamsLocked(params)
}

func (s *Session) applySceneParamsLocked(params SceneParams) error {
	params.HiddenAtoms = append([]chem.AtomOccurrence(nil), params.HiddenAtoms...)
	if sceneParamsEqual(s.sceneParams, params) && s.scene != nil && s.sceneErr == nil {
		return nil
	}
	compiled, err := compileScene(s.structure, s.style, s.selection, params, s.displacements, s.cursor, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.sceneParams = params
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

func sceneParamsEqual(a, b SceneParams) bool {
	return a.Supercell == b.Supercell &&
		a.MaxCellInstances == b.MaxCellInstances &&
		slices.Equal(a.HiddenAtoms, b.HiddenAtoms)
}

func (s *Session) recompileLocked() error {
	compiled, err := compileScene(s.structure, s.style, s.selection, s.sceneParams, s.displacements, s.cursor, s.palette, s.revision)
	if err != nil {
		s.scene = nil
		return err
	}
	s.scene = compiled
	return nil
}

func compileScene(structure *chem.Structure, style Style, selection Selection, params SceneParams, displacements []AtomDisplacement, cursor *chem.AtomOccurrence, palette ScenePalette, revision uint64) (*scene.Scene, error) {
	scenePalette, err := toScenePalette(palette, style.BondColors)
	if err != nil {
		return nil, err
	}
	sceneDisplacements := make([]scene.AtomDisplacement, len(displacements))
	for i, d := range displacements {
		sceneDisplacements[i] = scene.AtomDisplacement{
			Atom: d.Atom,
			Vector: chem.Vec3{
				float64(d.Vector[0]),
				float64(d.Vector[1]),
				float64(d.Vector[2]),
			},
		}
	}
	return scene.Compile(structure, scene.Params{
		Revision:             revision,
		Representation:       scene.Representation(style.Representation),
		AtomRadiusScale:      style.AtomRadiusScale,
		BallAndStickVDWScale: style.BallAndStickVDWScale,
		Palette:              scenePalette,
		BondRadius:           style.BondRadius,
		Supercell:            params.Supercell,
		MaxCellInstances:     params.MaxCellInstances,
		SelectedAtoms:        selection.Atoms,
		HiddenAtoms:          params.HiddenAtoms,
		Displacements:        sceneDisplacements,
		CursorAtom:           cursor,
	})
}

// FitCamera hard-resets the camera to the default view of the currently
// compiled scene without rebuilding geometry: default axial orientation, scene
// origin centering, and default fitted zoom. Representation and selection are
// preserved. To fit the scene while keeping the current viewing direction, use
// FitCameraToViewport instead.
func (s *Session) FitCamera() {
	s.mu.Lock()
	defer s.mu.Unlock()
	camera := fitSceneCamera(s.scene)
	if s.camera == camera {
		return
	}
	s.camera = camera
	s.revision++
}

func fitSceneCamera(sc *scene.Scene) Camera {
	minV := [3]float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
	maxV := [3]float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
	include := func(p scene.Vec3, margin float32) {
		for axis, value := range p {
			minV[axis] = min(minV[axis], value-margin)
			maxV[axis] = max(maxV[axis], value+margin)
		}
	}
	for _, primitive := range sc.Spheres {
		include(primitive.Center, primitive.Radius)
	}
	for _, primitive := range sc.Cylinders {
		include(primitive.Start, primitive.Radius)
		include(primitive.End, primitive.Radius)
	}
	for _, primitive := range sc.Lines {
		include(primitive.Start, 0)
		include(primitive.End, 0)
	}
	extent := 1.0
	for axis := range minV {
		if minV[axis] <= maxV[axis] {
			extent = math.Max(extent, float64(maxV[axis]-minV[axis]))
		}
	}
	extent *= 1.2
	distance := extent * 2
	near := math.Max(0.001, distance-extent)
	return Camera{
		Projection:  ProjectionOrthographic,
		Eye:         Vec3{0, 0, float32(distance)},
		Target:      Vec3{},
		Up:          Vec3{0, 1, 0},
		OrthoHeight: float32(extent),
		Near:        float32(near),
		Far:         float32(distance + extent*2),
	}
}
