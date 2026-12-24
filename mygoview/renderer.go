package mygoview

import (
	"context"
	"image"

	"github.com/OwenChan-0216/gomolview/viewer"
)

// FrameRenderer synchronously renders into a caller-owned destination.
// The destination's bounds specify physical pixels. The snapshot and destination
// must not be mutated by the renderer, and the renderer must not retain either
// after returning. A destination from a canceled or failed render is invalid
// and must not be displayed.
type FrameRenderer interface {
	Render(ctx context.Context, dst *image.RGBA, snapshot viewer.Snapshot, opts viewer.RenderOptions) error
}

// Picker casts a ray through one physical pixel of a snapshot. *viewer.Renderer
// implements Picker. Implementations must be safe to call off the main thread
// and must honor ctx cancellation.
type Picker interface {
	Pick(ctx context.Context, snapshot viewer.Snapshot, width, height, x, y int, opts viewer.RenderOptions) (viewer.PickResult, bool, error)
}
