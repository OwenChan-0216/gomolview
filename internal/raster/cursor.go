package raster

import (
	"context"
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// renderCursorRows draws an always-on-top billboard ring in screen space after
// all scene geometry. It deliberately ignores and leaves untouched r.depth so
// occluded cursors remain legible and Pick results are unchanged. Radius is
// projected from scene units into internal pixels and bounded to a fraction of
// the viewport's shorter side. All bounds are evaluated in internal pixels, so
// ring size tracks OrthoHeight between the bounds and scales consistently with
// DPR (physical viewport size) and Scale; thickness scales with ring radius.
func (r *Renderer) renderCursorRows(ctx context.Context, cursor *scene.Cursor, basis viewBasis, iw, ih, y0, y1 int) error {
	if cursor == nil {
		return ctx.Err()
	}
	if !(cursor.Radius > 0) || math.IsNaN(float64(cursor.Radius)) || math.IsInf(float64(cursor.Radius), 0) {
		return ctx.Err()
	}
	cx, cy, depth := basis.project(toVec3(cursor.Center), iw, ih)
	if depth < basis.near || depth > basis.far || math.IsNaN(cx) || math.IsNaN(cy) || math.IsInf(cx, 0) || math.IsInf(cy, 0) {
		return ctx.Err()
	}
	viewMin := math.Min(float64(iw), float64(ih))
	radiusPx := float64(cursor.Radius) / basis.orthoH * float64(ih)
	radiusPx = min(max(radiusPx, viewMin*0.04), viewMin*0.28)
	halfW := math.Max(radiusPx*0.13, viewMin*0.008)
	outer := radiusPx + halfW + 1
	xmin, xmax, okX := pixelRange(cx-outer, cx+outer, iw)
	ymin, ymax, okY := pixelRange(cy-outer, cy+outer, ih)
	if !okX || !okY {
		return ctx.Err()
	}
	ymin = max(ymin, y0)
	ymax = min(ymax, y1-1)
	if ymin > ymax {
		return ctx.Err()
	}

	var table [256]pixel
	for i := range table {
		a := float64(i)
		table[i] = pixel{
			r: uint8(math.Round(clampUnit(float64(cursor.Color[0])) * a)),
			g: uint8(math.Round(clampUnit(float64(cursor.Color[1])) * a)),
			b: uint8(math.Round(clampUnit(float64(cursor.Color[2])) * a)),
			a: uint8(i),
		}
	}
	const aa = 0.8

	for y := ymin; y <= ymax; y++ {
		if (y-ymin)&15 == 15 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		py := float64(y) + 0.5
		dy := py - cy
		colors := r.pixels[y*iw+xmin : y*iw+xmax+1]
		for x := xmin; x <= xmax; x++ {
			dx := float64(x) + 0.5 - cx
			dist := math.Abs(math.Sqrt(dx*dx+dy*dy)-radiusPx) - halfW
			if dist >= aa {
				continue
			}
			coverage := clampUnit(0.5 - dist/aa)
			weight := uint32(coverage*255 + 0.5)
			c := colors[x-xmin]
			inv := 256 - weight
			colors[x-xmin] = pixel{
				r: uint8((uint32(c.r)*inv + uint32(table[c.a].r)*weight + 128) >> 8),
				g: uint8((uint32(c.g)*inv + uint32(table[c.a].g)*weight + 128) >> 8),
				b: uint8((uint32(c.b)*inv + uint32(table[c.a].b)*weight + 128) >> 8),
				a: c.a,
			}
		}
	}
	return ctx.Err()
}
