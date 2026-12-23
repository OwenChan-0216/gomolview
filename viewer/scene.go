package viewer

import (
	"math"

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
// On error, the previous parameters, scene, and revision remain unchanged.
func (s *Session) SetSceneParams(params SceneParams) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	params.HiddenAtoms = append([]chem.AtomOccurrence(nil), params.HiddenAtoms...)
	compiled, err := compileScene(s.structure, s.style, s.selection, params, s.revision+1)
	if err != nil {
		return err
	}
	s.sceneParams = params
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

func (s *Session) recompileLocked() error {
	compiled, err := compileScene(s.structure, s.style, s.selection, s.sceneParams, s.revision)
	if err != nil {
		s.scene = nil
		return err
	}
	s.scene = compiled
	return nil
}

func compileScene(structure *chem.Structure, style Style, selection Selection, params SceneParams, revision uint64) (*scene.Scene, error) {
	return scene.Compile(structure, scene.Params{
		Revision:         revision,
		Representation:   scene.Representation(style.Representation),
		AtomRadiusScale:  style.AtomRadiusScale,
		BondRadius:       style.BondRadius,
		Supercell:        params.Supercell,
		MaxCellInstances: params.MaxCellInstances,
		SelectedAtoms:    selection.Atoms,
		HiddenAtoms:      params.HiddenAtoms,
	})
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
