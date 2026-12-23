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
