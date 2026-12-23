package raster

import (
	"context"
	"errors"
	"image"
	"math"
	"runtime"
	"sync"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

const maxWorkers = 64

var (
	// ErrNilScene reports a nil scene snapshot.
	ErrNilScene = errors.New("raster: nil scene")
	// ErrNilDestination reports a nil or unusable destination image.
	ErrNilDestination = errors.New("raster: nil or invalid destination image")
	// ErrInvalidCamera reports a camera with invalid basis or clip parameters.
	ErrInvalidCamera = errors.New("raster: invalid orthographic camera")
	// ErrInvalidOptions reports unsupported scale, background, or viewport values.
	ErrInvalidOptions = errors.New("raster: invalid render options")
)

// Options controls internal rendering resolution, background, and bounded
// parallelism. Scale is the internal render resolution relative to physical
// pixels; zero selects 1 and values must be in (0, 1]. Background contains
// straight (non-premultiplied) RGBA components in [0, 1]. Workers is the maximum
// number of row-band workers: values <= 0 use runtime.GOMAXPROCS, and values
// above 64 are capped at 64. Cancellation is provided through context.Context.
type Options struct {
	Scale      float32
	Background [4]float32
	Workers    int
}

// PickResult describes the nearest ray hit in a scene. Target is the entry from
// Scene.Picks indexed by PickID, and Depth is linear view-space distance in
// Angstroms from the plane through Camera.Eye perpendicular to the view axis.
type PickResult struct {
	Target scene.PickTarget
	PickID uint32
	Depth  float32
}

// Renderer renders scene snapshots on the CPU and reuses its internal color,
// linear-depth, and staging buffers across Render calls. Render calls are
// serialized on a Renderer, while Pick is stateless and may run concurrently
// with Render or other Pick calls. A Renderer must not be copied after first use.
type Renderer struct {
	mu       sync.Mutex
	pixels   []pixel
	depth    []float32
	staging  []byte
	bandErrs []error
}

type pixel struct {
	r uint8
	g uint8
	b uint8
	a uint8
}

// NewRenderer creates a reusable pure Go CPU renderer with no external resources.
func NewRenderer() *Renderer {
	return &Renderer{}
}

// Render synchronously renders s into dst using orthographic analytic rays and
// premultiplied RGBA output. dst.Bounds() gives the physical pixel dimensions;
// x and y image coordinates follow dst's bounds and stride. Internal rendering
// uses iw = max(1, round(width*Scale)) and ih = max(1, round(height*Scale)),
// upsampled with nearest-neighbor sampling into dst.
//
// The scene snapshot is read-only. Buffers belonging to a Renderer are reused,
// so callers must not mutate dst concurrently. A render canceled through ctx
// returns ctx.Err() without copying a partial frame into dst. A failed or
// canceled destination must not be displayed, matching mygoview.FrameRenderer.
func (r *Renderer) Render(ctx context.Context, dst *image.RGBA, s *scene.Scene, camera Camera, opts Options) error {
	if ctx == nil {
		return ErrInvalidOptions
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s == nil {
		return ErrNilScene
	}
	if dst == nil {
		return ErrNilDestination
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || bounds.Max.X-1 < bounds.Min.X || bounds.Max.Y-1 < bounds.Min.Y {
		return ErrNilDestination
	}
	lastOffset := dst.PixOffset(bounds.Max.X-1, bounds.Max.Y-1)
	if lastOffset < 0 || lastOffset+4 > len(dst.Pix) {
		return ErrNilDestination
	}
	norm, err := opts.normalize()
	if err != nil {
		return err
	}
	basis, err := newViewBasis(camera, w, h)
	if err != nil {
		return err
	}

	iw := max(1, int(math.Round(float64(w)*norm.scale)))
	ih := max(1, int(math.Round(float64(h)*norm.scale)))

	r.mu.Lock()
	defer r.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	pixelCount := iw * ih
	if cap(r.pixels) < pixelCount {
		r.pixels = make([]pixel, pixelCount)
	} else {
		r.pixels = r.pixels[:pixelCount]
	}
	if cap(r.depth) < pixelCount {
		r.depth = make([]float32, pixelCount)
	} else {
		r.depth = r.depth[:pixelCount]
	}
	if cap(r.staging) < w*h*4 {
		r.staging = make([]byte, w*h*4)
	} else {
		r.staging = r.staging[:w*h*4]
	}

	workerCount := min(norm.workers, ih)
	if cap(r.bandErrs) < workerCount {
		r.bandErrs = make([]error, workerCount)
	} else {
		r.bandErrs = r.bandErrs[:workerCount]
		for i := range r.bandErrs {
			r.bandErrs[i] = nil
		}
	}

	bandRows := (ih + workerCount - 1) / workerCount
	var wg sync.WaitGroup
	for i := 0; i < workerCount-1; i++ {
		y0 := i * bandRows
		y1 := min(ih, y0+bandRows)
		wg.Add(1)
		go func(index, top, bottom int) {
			defer wg.Done()
			r.bandErrs[index] = r.renderBand(ctx, s, basis, iw, ih, w, top, bottom, norm.background)
		}(i, y0, y1)
	}
	lastTop := (workerCount - 1) * bandRows
	r.bandErrs[workerCount-1] = r.renderBand(ctx, s, basis, iw, ih, w, lastTop, ih, norm.background)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return err
	}
	for i := 0; i < workerCount; i++ {
		if r.bandErrs[i] != nil {
			return r.bandErrs[i]
		}
	}

	r.resolve(w, h, iw, ih)
	if err := ctx.Err(); err != nil {
		return err
	}
	for y := 0; y < h; y++ {
		srcStart := y * w * 4
		dstStart := dst.PixOffset(bounds.Min.X, bounds.Min.Y+y)
		copy(dst.Pix[dstStart:dstStart+w*4], r.staging[srcStart:srcStart+w*4])
	}
	return ctx.Err()
}

// Pick casts a ray through physical pixel (x, y) (zero-based from the top-left
// of the viewport, pixel center at x+0.5) into a viewport of width by height
// physical pixels. It returns the nearest unclipped primitive in [Near, Far].
// Hidden primitives and FlagHidden primitives are excluded. If the nearest hit
// has PickID zero, or PickID is outside Scene.Picks, found is false because that
// surface has no target. Scale is validated as for Render; Background and
// Workers do not affect ray geometry.
func (*Renderer) Pick(ctx context.Context, s *scene.Scene, camera Camera, width, height, x, y int, opts Options) (PickResult, bool, error) {
	if ctx == nil {
		return PickResult{}, false, ErrInvalidOptions
	}
	if err := ctx.Err(); err != nil {
		return PickResult{}, false, err
	}
	if s == nil {
		return PickResult{}, false, ErrNilScene
	}
	if _, err := opts.normalize(); err != nil {
		return PickResult{}, false, err
	}
	basis, err := newViewBasis(camera, width, height)
	if err != nil {
		return PickResult{}, false, err
	}
	if x < 0 || x >= width || y < 0 || y >= height {
		return PickResult{}, false, nil
	}

	origin, dir := basis.ray(float64(x)+0.5, float64(y)+0.5, width, height)
	bestT := math.Inf(1)
	var bestID uint32

	for i := range s.Spheres {
		if i&127 == 0 {
			if err := ctx.Err(); err != nil {
				return PickResult{}, false, err
			}
		}
		sp := &s.Spheres[i]
		if hidden(sp.Flags) {
			continue
		}
		t, ok := intersectSphere(origin, dir, toVec3(sp.Center), float64(sp.Radius), basis.near, basis.far)
		if ok && t < bestT {
			bestT, bestID = t, sp.PickID
		}
	}

	for i := range s.Cylinders {
		if i&127 == 0 {
			if err := ctx.Err(); err != nil {
				return PickResult{}, false, err
			}
		}
		cy := &s.Cylinders[i]
		if hidden(cy.Flags) {
			continue
		}
		hit := intersectCylinder(origin, dir, toVec3(cy.Start), toVec3(cy.End), float64(cy.Radius), basis.near, basis.far)
		if hit.ok && hit.t < bestT {
			bestT, bestID = hit.t, cy.PickID
		}
	}

	for i := range s.Lines {
		if i&63 == 0 {
			if err := ctx.Err(); err != nil {
				return PickResult{}, false, err
			}
		}
		ln := &s.Lines[i]
		if hidden(ln.Flags) || ln.WidthPx <= 0 {
			continue
		}
		start, end, ok := clipSegmentDepth(toVec3(ln.Start), toVec3(ln.End), basis)
		if !ok {
			continue
		}
		depth, dist2, ok := closestRaySegment(origin, dir, start, end, basis.near, basis.far)
		halfW := 0.5 * basis.lineWidthWorld(ln.WidthPx)
		if ok && dist2 <= halfW*halfW && depth < bestT {
			bestT, bestID = depth, ln.PickID
		}
	}

	if bestID == 0 || uint64(bestID) >= uint64(len(s.Picks)) {
		return PickResult{}, false, nil
	}
	if err := ctx.Err(); err != nil {
		return PickResult{}, false, err
	}
	return PickResult{Target: s.Picks[bestID], PickID: bestID, Depth: float32(bestT)}, true, nil
}

type normalizedOptions struct {
	scale      float64
	workers    int
	background pixel
}

func (o Options) normalize() (normalizedOptions, error) {
	scale := float64(o.Scale)
	if scale == 0 {
		scale = 1
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 1 {
		return normalizedOptions{}, ErrInvalidOptions
	}
	workers := o.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	workers = min(workers, maxWorkers)
	var bg [4]float32
	for i, v := range o.Background {
		if v < 0 || v > 1 {
			return normalizedOptions{}, ErrInvalidOptions
		}
		bg[i] = v
	}
	return normalizedOptions{
		scale:      scale,
		workers:    workers,
		background: packColor(scene.Color(bg), 1),
	}, nil
}

func (r *Renderer) renderBand(ctx context.Context, s *scene.Scene, basis viewBasis, iw, ih, physW, y0, y1 int, bg pixel) error {
	inf := float32(math.Inf(1))
	for y := y0; y < y1; y++ {
		row := y * iw
		for x := 0; x < iw; x++ {
			r.pixels[row+x] = bg
			r.depth[row+x] = inf
		}
	}

	for i := range s.Spheres {
		if i&31 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		sp := &s.Spheres[i]
		if hidden(sp.Flags) || sp.Radius <= 0 {
			continue
		}
		center := toVec3(sp.Center)
		radius := float64(sp.Radius)
		cx, cy, cd := basis.project(center, iw, ih)
		if cd+radius < basis.near || cd-radius > basis.far {
			continue
		}
		rx := radius * float64(iw) / basis.orthoW
		ry := radius * float64(ih) / basis.orthoH
		xmin, xmax, okX := pixelRange(cx-rx, cx+rx, iw)
		ymin, ymax, okY := pixelRange(cy-ry, cy+ry, ih)
		if !okX || !okY {
			continue
		}
		ymin = max(ymin, y0)
		ymax = min(ymax, y1-1)
		if ymin > ymax {
			continue
		}
		for y := ymin; y <= ymax; y++ {
			if (y-ymin)&15 == 15 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			row := y * iw
			for x := xmin; x <= xmax; x++ {
				origin, dir := basis.ray(float64(x)+0.5, float64(y)+0.5, iw, ih)
				t, ok := intersectSphere(origin, dir, center, radius, basis.near, basis.far)
				idx := row + x
				if ok && float32(t) < r.depth[idx] {
					n := normalizeVec(subVec(addVec(origin, scaleVec(dir, t)), center))
					r.pixels[idx] = packColor(sp.Color, shadeFactor(n, basis.light))
					r.depth[idx] = float32(t)
				}
			}
		}
	}

	for i := range s.Cylinders {
		if i&31 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		cy := &s.Cylinders[i]
		if hidden(cy.Flags) || cy.Radius <= 0 {
			continue
		}
		start := toVec3(cy.Start)
		end := toVec3(cy.End)
		axisVec := subVec(end, start)
		length := lengthVec(axisVec)
		if length <= 1e-9 {
			continue
		}
		axisUnit := scaleVec(axisVec, 1/length)
		radius := float64(cy.Radius)
		sx0, sy0, d0 := basis.project(start, iw, ih)
		sx1, sy1, d1 := basis.project(end, iw, ih)
		dmin, dmax := min(d0, d1)-radius, max(d0, d1)+radius
		if dmax < basis.near || dmin > basis.far {
			continue
		}
		rx := radius * float64(iw) / basis.orthoW
		ry := radius * float64(ih) / basis.orthoH
		xmin, xmax, okX := pixelRange(min(sx0, sx1)-rx, max(sx0, sx1)+rx, iw)
		ymin, ymax, okY := pixelRange(min(sy0, sy1)-ry, max(sy0, sy1)+ry, ih)
		if !okX || !okY {
			continue
		}
		ymin = max(ymin, y0)
		ymax = min(ymax, y1-1)
		if ymin > ymax {
			continue
		}
		halfLength := 0.5 * length
		for y := ymin; y <= ymax; y++ {
			if (y-ymin)&15 == 15 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			row := y * iw
			for x := xmin; x <= xmax; x++ {
				origin, dir := basis.ray(float64(x)+0.5, float64(y)+0.5, iw, ih)
				hit := intersectCylinder(origin, dir, start, end, radius, basis.near, basis.far)
				idx := row + x
				if hit.ok && float32(hit.t) < r.depth[idx] {
					color := cy.ColorA
					if hit.axial >= halfLength {
						color = cy.ColorB
					}
					n := hit.normal(origin, dir, start, axisUnit)
					r.pixels[idx] = packColor(color, shadeFactor(n, basis.light))
					r.depth[idx] = float32(hit.t)
				}
			}
		}
	}

	for i := range s.Lines {
		if i&63 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		ln := &s.Lines[i]
		if hidden(ln.Flags) || ln.WidthPx <= 0 {
			continue
		}
		start, end, ok := clipSegmentDepth(toVec3(ln.Start), toVec3(ln.End), basis)
		if !ok {
			continue
		}
		ax, ay, ad := basis.project(start, iw, ih)
		bx, by, bd := basis.project(end, iw, ih)
		halfW := 0.5 * float64(ln.WidthPx) * (float64(iw) / float64(physW))
		if halfW <= 0 {
			continue
		}
		xmin, xmax, okX := pixelRange(min(ax, bx)-halfW, max(ax, bx)+halfW, iw)
		ymin, ymax, okY := pixelRange(min(ay, by)-halfW, max(ay, by)+halfW, ih)
		if !okX || !okY {
			continue
		}
		ymin = max(ymin, y0)
		ymax = min(ymax, y1-1)
		if ymin > ymax {
			continue
		}
		dx, dy := bx-ax, by-ay
		segLen2 := dx*dx + dy*dy
		col := packColor(ln.Color, 1)
		for y := ymin; y <= ymax; y++ {
			row := y * iw
			py := float64(y) + 0.5
			for x := xmin; x <= xmax; x++ {
				px := float64(x) + 0.5
				t := 0.0
				if segLen2 > 1e-12 {
					t = math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/segLen2))
				}
				cx, cy := ax+t*dx, ay+t*dy
				distX, distY := px-cx, py-cy
				if distX*distX+distY*distY > halfW*halfW {
					continue
				}
				depth := ad + t*(bd-ad)
				idx := row + x
				if float32(depth) < r.depth[idx] {
					r.pixels[idx] = col
					r.depth[idx] = float32(depth)
				}
			}
		}
	}

	return ctx.Err()
}

func (r *Renderer) resolve(w, h, iw, ih int) {
	for y := 0; y < h; y++ {
		iy := min(ih-1, (2*y+1)*ih/(2*h))
		rowStart := y * w * 4
		for x := 0; x < w; x++ {
			ix := min(iw-1, (2*x+1)*iw/(2*w))
			p := r.pixels[iy*iw+ix]
			o := rowStart + x*4
			r.staging[o+0] = p.r
			r.staging[o+1] = p.g
			r.staging[o+2] = p.b
			r.staging[o+3] = p.a
		}
	}
}

func pixelRange(lo, hi float64, size int) (int, int, bool) {
	if math.IsNaN(lo) || math.IsNaN(hi) || hi < 0 || lo > float64(size-1) {
		return 0, 0, false
	}
	a := int(math.Floor(math.Max(0, lo)))
	b := int(math.Ceil(math.Min(float64(size-1), hi)))
	if a > b {
		return 0, 0, false
	}
	return a, b, true
}

func packColor(c scene.Color, intensity float64) pixel {
	a := clampUnit(float64(c[3]))
	intensity = clampUnit(intensity)
	return pixel{
		r: toByte(clampUnit(float64(c[0])) * a * intensity),
		g: toByte(clampUnit(float64(c[1])) * a * intensity),
		b: toByte(clampUnit(float64(c[2])) * a * intensity),
		a: toByte(a),
	}
}

func toByte(v float64) uint8 {
	return uint8(math.Round(clampUnit(v) * 255))
}

func clampUnit(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func shadeFactor(normal, light vec3) float64 {
	d := math.Max(0, dotVec(normal, light))
	return 0.28 + 0.72*d
}
