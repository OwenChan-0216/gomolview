package viewer

import (
	"context"
	"errors"
	"image"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/raster"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

var (
	// ErrSceneNotCompiled reports a snapshot without a valid compiled scene.
	ErrSceneNotCompiled = errors.New("viewer: scene is not compiled")
	// ErrUnsupportedProjection reports a projection not supported by the CPU backend.
	ErrUnsupportedProjection = errors.New("viewer: unsupported projection")
)

// Renderer presents viewer snapshots through the internal CPU rasterizer.
// Use NewRenderer; the zero value is not ready for use.
type Renderer struct {
	cpu *raster.Renderer
}

// NewRenderer creates a reusable UI-independent renderer.
func NewRenderer() *Renderer {
	return &Renderer{cpu: raster.NewRenderer()}
}

// Render synchronously renders a snapshot into caller-owned physical pixels.
func (r *Renderer) Render(ctx context.Context, dst *image.RGBA, snapshot Snapshot, opts RenderOptions) error {
	if snapshot.sceneErr != nil {
		return snapshot.sceneErr
	}
	if snapshot.scene == nil {
		return ErrSceneNotCompiled
	}
	camera, err := toRasterCamera(snapshot.Camera)
	if err != nil {
		return err
	}
	return r.cpu.Render(ctx, dst, snapshot.scene, camera, raster.Options{
		Scale:          opts.Scale,
		Background:     opts.Background,
		SelectionColor: opts.SelectionColor,
	})
}

// PickKind identifies the domain object returned by Pick.
type PickKind uint8

const (
	// PickAtom identifies an atom occurrence.
	PickAtom PickKind = iota + 1
	// PickBond identifies a bond occurrence.
	PickBond
)

// PickResult identifies a hit using stable domain identities rather than
// exposing internal scene or raster types. Depth is a linear view-space distance.
type PickResult struct {
	Kind  PickKind
	Atom  chem.AtomOccurrence
	Bond  chem.BondID
	From  chem.AtomOccurrence
	To    chem.AtomOccurrence
	Depth float32
}

// Pick casts a ray through a physical pixel and returns the nearest pickable hit.
func (r *Renderer) Pick(ctx context.Context, snapshot Snapshot, width, height, x, y int, opts RenderOptions) (PickResult, bool, error) {
	if snapshot.sceneErr != nil {
		return PickResult{}, false, snapshot.sceneErr
	}
	if snapshot.scene == nil {
		return PickResult{}, false, ErrSceneNotCompiled
	}
	camera, err := toRasterCamera(snapshot.Camera)
	if err != nil {
		return PickResult{}, false, err
	}
	hit, found, err := r.cpu.Pick(ctx, snapshot.scene, camera, width, height, x, y, raster.Options{
		Scale:          opts.Scale,
		Background:     opts.Background,
		SelectionColor: opts.SelectionColor,
	})
	if err != nil || !found {
		return PickResult{}, false, err
	}
	result := PickResult{Depth: hit.Depth}
	switch hit.Target.Kind {
	case scene.PickAtom:
		result.Kind = PickAtom
		result.Atom = hit.Target.Atom
	case scene.PickBond:
		result.Kind = PickBond
		result.Bond = hit.Target.Bond
		result.From = hit.Target.From
		result.To = hit.Target.To
	default:
		return PickResult{}, false, nil
	}
	return result, true, nil
}

func toRasterCamera(camera Camera) (raster.Camera, error) {
	if camera.Projection != ProjectionOrthographic {
		return raster.Camera{}, ErrUnsupportedProjection
	}
	return raster.Camera{
		Eye:         scene.Vec3(camera.Eye),
		Target:      scene.Vec3(camera.Target),
		Up:          scene.Vec3(camera.Up),
		OrthoHeight: camera.OrthoHeight,
		Near:        camera.Near,
		Far:         camera.Far,
	}, nil
}
