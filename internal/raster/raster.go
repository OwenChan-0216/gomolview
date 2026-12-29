package raster

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"math"
	"runtime"
	"sync"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

const (
	maxWorkers          = 64
	parallelRowMinPixel = 1 << 18
)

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
// straight (non-premultiplied) RGBA components in [0, 1]. SelectionColor sets
// the straight RGBA base color of selection highlights; zero selects the default
// gold and non-zero components must be in [0, 1]. Workers is the maximum
// number of row-band workers: values <= 0 use runtime.GOMAXPROCS, and values
// above 64 are capped at 64. Cancellation is provided through context.Context.
type Options struct {
	Scale          float32
	Background     [4]float32
	SelectionColor [4]float32
	Workers        int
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
	colX     []float64
	rowY     []float64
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

	if cap(r.colX) < iw {
		r.colX = make([]float64, iw)
	} else {
		r.colX = r.colX[:iw]
	}
	if cap(r.rowY) < ih {
		r.rowY = make([]float64, ih)
	} else {
		r.rowY = r.rowY[:ih]
	}
	for x := 0; x < iw; x++ {
		r.colX[x] = ((float64(x)+0.5)/float64(iw) - 0.5) * basis.orthoW
	}
	for y := 0; y < ih; y++ {
		r.rowY[y] = (0.5 - (float64(y)+0.5)/float64(ih)) * basis.orthoH
	}

	if err := r.renderBands(ctx, s, basis, iw, ih, w, norm); err != nil {
		return err
	}
	if err := r.resolve(ctx, w, h, iw, ih, norm.workers); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.copyToDestination(ctx, dst, norm.workers)
}

func (r *Renderer) renderBands(ctx context.Context, s *scene.Scene, basis viewBasis, iw, ih, physW int, norm normalizedOptions) error {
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
			r.bandErrs[index] = r.renderBand(ctx, s, basis, iw, ih, physW, top, bottom, norm.background, &norm.selectionTable)
		}(i, y0, y1)
	}
	lastTop := (workerCount - 1) * bandRows
	r.bandErrs[workerCount-1] = r.renderBand(ctx, s, basis, iw, ih, physW, lastTop, ih, norm.background, &norm.selectionTable)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return err
	}
	for i := 0; i < workerCount; i++ {
		if r.bandErrs[i] != nil {
			return r.bandErrs[i]
		}
	}
	return nil
}

func (r *Renderer) copyToDestination(ctx context.Context, dst *image.RGBA, workers int) error {
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if workers <= 1 || h <= 1 || w*h < parallelRowMinPixel {
		r.copyRows(dst, bounds, 0, h)
		return ctx.Err()
	}
	return r.runRowBands(ctx, h, workers, func(top, bottom int) error {
		r.copyRows(dst, bounds, top, bottom)
		return nil
	})
}

func (r *Renderer) copyRows(dst *image.RGBA, bounds image.Rectangle, top, bottom int) {
	w := bounds.Dx()
	for y := top; y < bottom; y++ {
		srcStart := y * w * 4
		dstStart := dst.PixOffset(bounds.Min.X, bounds.Min.Y+y)
		copy(dst.Pix[dstStart:dstStart+w*4], r.staging[srcStart:srcStart+w*4])
	}
}

func (r *Renderer) runRowBands(ctx context.Context, rows, workers int, fn func(top, bottom int) error) error {
	workerCount := min(workers, rows)

	if cap(r.bandErrs) < workerCount {
		r.bandErrs = make([]error, workerCount)
	} else {
		r.bandErrs = r.bandErrs[:workerCount]
	}
	for i := range r.bandErrs {
		r.bandErrs[i] = nil
	}

	var wg sync.WaitGroup
	for i := 0; i < workerCount-1; i++ {
		top := i * rows / workerCount
		bottom := (i + 1) * rows / workerCount
		wg.Add(1)
		go func(index, top, bottom int) {
			defer wg.Done()
			r.bandErrs[index] = fn(top, bottom)
		}(i, top, bottom)
	}
	r.bandErrs[workerCount-1] = fn((workerCount-1)*rows/workerCount, rows)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return err
	}
	for i := 0; i < workerCount; i++ {
		if r.bandErrs[i] != nil {
			return r.bandErrs[i]
		}
	}
	return nil
}

// Pick casts a ray through physical pixel (x, y) (zero-based from the top-left
// of the viewport, pixel center at x+0.5) into a viewport of width by height
// physical pixels. It returns the nearest unclipped primitive in [Near, Far].
// Hidden primitives and FlagHidden primitives are excluded. If the nearest hit
// has PickID zero, or PickID is outside Scene.Picks, found is false because that
// surface has no target. Scale is validated as for Render; Background,
// SelectionColor, and Workers do not affect ray geometry.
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

	ox := ((float64(x)+0.5)/float64(width) - 0.5) * basis.orthoW
	oy := (0.5 - (float64(y)+0.5)/float64(height)) * basis.orthoH
	origin := addVec(basis.eye, addVec(scaleVec(basis.right, ox), scaleVec(basis.up, oy)))
	dir := basis.forward
	bestT := math.Inf(1)
	var bestID uint32
	near, far := basis.near, basis.far

	for i := range s.Spheres {
		if i&127 == 0 {
			if err := ctx.Err(); err != nil {
				return PickResult{}, false, err
			}
		}
		sp := &s.Spheres[i]
		if hidden(sp.Flags) || sp.Radius <= 0 {
			continue
		}
		cx, cy, cz := cameraCoords(basis, toVec3(sp.Center))
		radius := float64(sp.Radius)
		farLimit := min(far, bestT)
		if cz-radius > farLimit || cz+radius < near || ox < cx-radius || ox > cx+radius || oy < cy-radius || oy > cy+radius {
			continue
		}
		dx, dy := ox-cx, oy-cy
		chord2 := radius*radius - dx*dx - dy*dy
		if chord2 < 0 {
			continue
		}
		root := math.Sqrt(chord2)
		t := max(cz-root, near)
		if hi := min(cz+root, farLimit); t <= hi && t < bestT {
			bestT, bestID = t, sp.PickID
		}
	}

	for i := range s.Cylinders {
		if i&63 == 0 {
			if err := ctx.Err(); err != nil {
				return PickResult{}, false, err
			}
		}
		cy := &s.Cylinders[i]
		if hidden(cy.Flags) || cy.Radius <= 0 {
			continue
		}
		sx, sy, sz := cameraCoords(basis, toVec3(cy.Start))
		ex, ey, ez := cameraCoords(basis, toVec3(cy.End))
		radius := float64(cy.Radius)
		farLimit := min(far, bestT)
		if min(sz, ez)-radius > farLimit || max(sz, ez)+radius < near ||
			ox < min(sx, ex)-radius || ox > max(sx, ex)+radius ||
			oy < min(sy, ey)-radius || oy > max(sy, ey)+radius {
			continue
		}
		g, ok := newCylinderGeom(sx, sy, sz, ex, ey, ez, radius)
		if !ok {
			continue
		}
		t, _, _, hitOK := g.intersect(ox, oy, near, farLimit)
		if hitOK && t < bestT {
			bestT, bestID = t, cy.PickID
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
	scale          float64
	workers        int
	background     pixel
	selectionTable [256]pixel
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
	var selTable [256]pixel
	selBase := pixel{r: 255, g: 199, b: 41}
	if o.SelectionColor != ([4]float32{}) {
		for _, v := range o.SelectionColor {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || v < 0 || v > 1 {
				return normalizedOptions{}, ErrInvalidOptions
			}
		}
		selBase = packColor(scene.Color(o.SelectionColor), 1)
	}
	selTable = makeSelectionColorTable(selBase)
	return normalizedOptions{
		scale:          scale,
		workers:        workers,
		background:     packColor(scene.Color(bg), 1),
		selectionTable: selTable,
	}, nil
}

func (r *Renderer) renderBand(ctx context.Context, s *scene.Scene, basis viewBasis, iw, ih, physW, y0, y1 int, bg pixel, selTable *[256]pixel) error {
	inf := float32(math.Inf(1))
	for y := y0; y < y1; y++ {
		row := y * iw
		dstPix := r.pixels[row : row+iw]
		dstDepth := r.depth[row : row+iw]
		for x := 0; x < iw; x++ {
			dstPix[x] = bg
			dstDepth[x] = inf
		}
	}

	lx, ly, lz := lightCameraCoords(basis)
	near, far := basis.near, basis.far
	sX := float64(iw) / basis.orthoW
	sY := float64(ih) / basis.orthoH
	invOrthoW := 1 / basis.orthoW
	widthF := float64(iw)
	halfIW := 0.5 * float64(iw)
	halfIH := 0.5 * float64(ih)

	for i := range s.Spheres {
		if i&7 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		sp := &s.Spheres[i]
		if hidden(sp.Flags) || sp.Radius <= 0 {
			continue
		}
		cx, cy, cz := cameraCoords(basis, toVec3(sp.Center))
		radius := float64(sp.Radius)
		if cz+radius < near || cz-radius > far {
			continue
		}
		cxPx := cx*sX + halfIW
		cyPx := halfIH - cy*sY
		rxPx := radius * sX
		ryPx := radius * sY
		outerXMin, outerXMax, okX := pixelRange(cxPx-rxPx, cxPx+rxPx, iw)
		outerYMin, outerYMax, okY := pixelRange(cyPx-ryPx, cyPx+ryPx, ih)
		if !okX || !okY {
			continue
		}
		ymin := max(outerYMin, y0)
		ymax := min(outerYMax, y1-1)
		if ymin > ymax {
			continue
		}
		if sp.Flags&scene.FlagSelected != 0 {
			if err := r.renderSelectedSphereRows(ctx, sp, basis, iw, outerXMin, outerXMax, ymin, ymax, lx, ly, lz, selTable); err != nil {
				return err
			}
			continue
		}
		r2 := radius * radius
		invR := 1 / radius
		baseCol := makeBaseShadeColor(sp.Color)

		for y := ymin; y <= ymax; y++ {
			if (y-ymin)&7 == 7 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			oy := r.rowY[y]
			dy := oy - cy
			rem := r2 - dy*dy
			if rem < 0 {
				continue
			}
			halfX := math.Sqrt(rem)
			leftF := ((cx-halfX)*invOrthoW+0.5)*widthF - 0.5
			rightF := ((cx+halfX)*invOrthoW+0.5)*widthF - 0.5
			xmin := max(outerXMin, int(math.Ceil(leftF))-1)
			xmax := min(outerXMax, int(math.Floor(rightF))+1)
			if xmin > xmax {
				continue
			}
			xs := r.colX[xmin : xmax+1]
			depths := r.depth[y*iw+xmin : y*iw+xmax+1]
			colors := r.pixels[y*iw+xmin : y*iw+xmax+1]
			for j, ox := range xs {
				dx := ox - cx
				chord2 := rem - dx*dx
				if chord2 < 0 {
					continue
				}
				root := math.Sqrt(chord2)
				t0 := cz - root
				t1 := cz + root
				t := t0
				nearSlice := false
				if t < near {
					t = near
					nearSlice = true
				}
				if t > t1 || t > far {
					continue
				}
				tf := float32(t)
				if tf >= depths[j] {
					continue
				}
				dz := t - cz
				invN := invR
				if nearSlice {
					invN = 1 / math.Sqrt(dx*dx+dy*dy+dz*dz)
				}
				dotL := (dx*lx + dy*ly + dz*lz) * invN
				colors[j] = baseCol.shade(shadeFromDot(dotL))
				depths[j] = tf
			}
		}
	}

	for i := range s.Cylinders {
		if i&7 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		cy := &s.Cylinders[i]
		if hidden(cy.Flags) {
			continue
		}
		sx, sy, sz := cameraCoords(basis, toVec3(cy.Start))
		ex, ey, ez := cameraCoords(basis, toVec3(cy.End))
		radius := float64(cy.Radius)
		if max(sz, ez)+radius < near || min(sz, ez)-radius > far {
			continue
		}
		g, ok := newCylinderGeom(sx, sy, sz, ex, ey, ez, radius)
		if !ok {
			continue
		}
		axPx := sx*sX + halfIW
		ayPx := halfIH - sy*sY
		bxPx := ex*sX + halfIW
		byPx := halfIH - ey*sY
		rxPx := radius * sX
		ryPx := radius * sY
		outerXMin, outerXMax, okX := pixelRange(min(axPx, bxPx)-rxPx, max(axPx, bxPx)+rxPx, iw)
		outerYMin, outerYMax, okY := pixelRange(min(ayPx, byPx)-ryPx, max(ayPx, byPx)+ryPx, ih)
		if !okX || !okY {
			continue
		}
		ymin := max(outerYMin, y0)
		ymax := min(outerYMax, y1-1)
		if ymin > ymax {
			continue
		}

		if cy.Flags&scene.FlagSelected != 0 {
			if err := r.renderSelectedCylinderRows(ctx, cy, g, basis, iw, outerXMin, outerXMax, ymin, ymax, lx, ly, lz, selTable); err != nil {
				return err
			}
			continue
		}
		colA := makeBaseShadeColor(cy.ColorA)
		colB := makeBaseShadeColor(cy.ColorB)
		axisDotL := g.ux*lx + g.uy*ly + g.uz*lz
		shadeStartCap := shadeFromDot(-axisDotL)
		shadeEndCap := shadeFromDot(axisDotL)
		shadeNear := shadeFromDot(-lz)
		dxLat := ex - sx
		dyLat := ey - sy
		segLatLen := math.Sqrt(dxLat*dxLat + dyLat*dyLat)

		for y := ymin; y <= ymax; y++ {
			if (y-ymin)&7 == 7 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			oy := r.rowY[y]
			rowLoW, rowHiW, rowOK := capsuleRowRange(oy, sx, sy, ex, ey, radius, segLatLen)
			if !rowOK {
				continue
			}
			leftF := (rowLoW*invOrthoW+0.5)*widthF - 0.5
			rightF := (rowHiW*invOrthoW+0.5)*widthF - 0.5
			xmin := max(outerXMin, int(math.Ceil(leftF))-1)
			xmax := min(outerXMax, int(math.Floor(rightF))+1)
			if xmin > xmax {
				continue
			}
			xs := r.colX[xmin : xmax+1]
			depths := r.depth[y*iw+xmin : y*iw+xmax+1]
			colors := r.pixels[y*iw+xmin : y*iw+xmax+1]
			for j, ox := range xs {
				t, h, part, hitOK := g.intersect(ox, oy, near, far)
				if !hitOK {
					continue
				}
				tf := float32(t)
				if tf >= depths[j] {
					continue
				}
				var col baseShadeColor
				var shade float64
				if h < g.halfLength {
					col = colA
				} else {
					col = colB
				}
				switch part {
				case hitStartCap:
					shade = shadeStartCap
				case hitEndCap:
					shade = shadeEndCap
				case hitNearClip:
					shade = shadeNear
				default:
					nx := ox - (g.sx + h*g.ux)
					ny := oy - (g.sy + h*g.uy)
					nz := t - (g.sz + h*g.uz)
					n2 := nx*nx + ny*ny + nz*nz
					if n2 > 1e-24 {
						dotL := (nx*lx + ny*ly + nz*lz) / math.Sqrt(n2)
						shade = shadeFromDot(dotL)
					} else {
						shade = shadeNear
					}
				}
				colors[j] = col.shade(shade)
				depths[j] = tf
			}
		}
	}

	for i := range s.Lines {
		if i&31 == 0 {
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
		paint := linePaint{colA: packColor(ln.Color, 1), twoColor: ln.TwoColor}
		if ln.TwoColor {
			paint.colB = packColor(ln.ColorB, 1)
			s0, e0 := toVec3(ln.Start), toVec3(ln.End)
			mid := scaleVec(addVec(s0, e0), 0.5)
			paint.midX, paint.midY, _ = basis.project(mid, iw, ih)
		}
		if ln.Flags&scene.FlagSelected != 0 {
			if err := r.renderSelectedLineRows(ctx, ln.WidthPx, paint, iw, physW, xmin, xmax, ymin, ymax, ax, ay, ad, bx, by, bd, selTable); err != nil {
				return err
			}
			continue
		}
		dx, dy := bx-ax, by-ay
		segLen2 := dx*dx + dy*dy
		halfW2 := halfW * halfW
		segLen := math.Sqrt(segLen2)
		invSegLen2 := 0.0
		if segLen2 > 1e-12 {
			invSegLen2 = 1 / segLen2
		}
		for y := ymin; y <= ymax; y++ {
			if (y-ymin)&15 == 15 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			py := float64(y) + 0.5
			rowLo, rowHi, rowOK := capsuleRowRange(py, ax, ay, bx, by, halfW, segLen)
			if !rowOK {
				continue
			}
			xStart := max(xmin, int(math.Ceil(rowLo-0.5))-1)
			xEnd := min(xmax, int(math.Floor(rowHi-0.5))+1)
			if xStart > xEnd {
				continue
			}
			depths := r.depth[y*iw+xStart : y*iw+xEnd+1]
			colors := r.pixels[y*iw+xStart : y*iw+xEnd+1]
			for j := range depths {
				px := float64(xStart+j) + 0.5
				t := 0.0
				if segLen2 > 1e-12 {
					t = min(1, max(0, ((px-ax)*dx+(py-ay)*dy)*invSegLen2))
				}
				cx, cy := ax+t*dx, ay+t*dy
				distX, distY := px-cx, py-cy
				if distX*distX+distY*distY > halfW2 {
					continue
				}
				depth := ad + t*(bd-ad)
				if float32(depth) < depths[j] {
					colors[j] = paint.colorAt(px, py, dx, dy)
					depths[j] = float32(depth)
				}
			}
		}
	}

	return r.renderCursorRows(ctx, s.Cursor, basis, iw, ih, y0, y1)
}

func (r *Renderer) resolve(ctx context.Context, w, h, iw, ih, workers int) error {
	if workers <= 1 || h <= 1 || w*h < parallelRowMinPixel {
		return r.resolveRows(ctx, w, h, iw, ih, 0, h)
	}
	return r.runRowBands(ctx, h, workers, func(top, bottom int) error {
		return r.resolveRows(ctx, w, h, iw, ih, top, bottom)
	})
}

func (r *Renderer) resolveRows(ctx context.Context, w, h, iw, ih, y0, y1 int) error {
	// For Scale <= 1, internal resolution never exceeds physical resolution, so
	// each destination pixel advances the source index by zero or one step.
	denX := 2 * w
	remX0 := iw % denX
	ix0 := iw / denX
	for y := y0; y < y1; y++ {
		if (y-y0)&15 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		iy := min(ih-1, (2*y+1)*ih/(2*h))
		src := r.pixels[iy*iw : iy*iw+iw]
		dst := r.staging[y*w*4 : (y+1)*w*4]
		if iw == w {
			packRow(dst, src)
			continue
		}
		ix := ix0
		rem := remX0
		for o := 0; o+4 <= len(dst); o += 4 {
			putPixel(dst[o:o+4], src[ix])
			rem += 2 * iw
			if rem >= denX {
				rem -= denX
				ix++
			}
		}
	}
	return ctx.Err()
}

func packRow(dst []byte, src []pixel) {
	for i, p := range src {
		putPixel(dst[4*i:4*i+4], p)
	}
}

func putPixel(dst []byte, p pixel) {
	binary.LittleEndian.PutUint32(dst[:4], uint32(p.r)|uint32(p.g)<<8|uint32(p.b)<<16|uint32(p.a)<<24)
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
