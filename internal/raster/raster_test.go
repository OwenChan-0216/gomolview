package raster

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"sync"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func simpleCamera() Camera {
	return Camera{
		Eye:         scene.Vec3{0, 0, 0},
		Target:      scene.Vec3{0, 0, -1},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 10,
		Near:        1,
		Far:         30,
	}
}

func complexTestScene() (*scene.Scene, Camera) {
	picks := make([]scene.PickTarget, 32)
	for i := 1; i < len(picks); i++ {
		if i%2 == 0 {
			picks[i] = scene.PickTarget{Kind: scene.PickAtom}
		} else {
			picks[i] = scene.PickTarget{Kind: scene.PickBond}
		}
	}
	s := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{-1.8, 0.5, -10}, Radius: 1.7, Color: scene.Color{0.9, 0.2, 0.2, 1}, PickID: 1},
			{Center: scene.Vec3{0.2, 0.3, -11.4}, Radius: 1.5, Color: scene.Color{0.2, 0.8, 0.3, 1}, PickID: 2},
			{Center: scene.Vec3{3.2, -1.4, -7}, Radius: 1.2, Color: scene.Color{0.2, 0.4, 0.95, 0.8}, PickID: 3},
			{Center: scene.Vec3{-3.8, -2.2, -1.6}, Radius: 1.1, Color: scene.Color{0.95, 0.8, 0.1, 1}, PickID: 4},
			{Center: scene.Vec3{4.5, 2.6, -26}, Radius: 1.4, Color: scene.Color{0.8, 0.2, 0.8, 1}, PickID: 5},
			{Center: scene.Vec3{0, 0, -14}, Radius: 1.2, Color: scene.Color{1, 1, 1, 1}, Flags: scene.FlagHidden, PickID: 6},
			{Center: scene.Vec3{5.5, -3.1, -2.2}, Radius: 0.6, Color: scene.Color{0.7, 0.7, 0.7, 1}, PickID: 0},
			{Center: scene.Vec3{1.8, 1.05, 11.53}, Radius: 0.85, Color: scene.Color{0.4, 0.9, 0.9, 1}, PickID: 13},
		},
		Cylinders: []scene.Cylinder{
			{Start: scene.Vec3{-4.5, 1.8, -10}, End: scene.Vec3{4.5, 1.8, -10}, Radius: 0.42, ColorA: scene.Color{0.95, 0.3, 0.2, 1}, ColorB: scene.Color{0.2, 0.5, 1, 1}, PickID: 7},
			{Start: scene.Vec3{-4, -3.5, -6}, End: scene.Vec3{3.8, 3.2, -12}, Radius: 0.35, ColorA: scene.Color{0.2, 0.9, 0.7, 1}, ColorB: scene.Color{0.95, 0.7, 0.1, 1}, PickID: 8},
			{Start: scene.Vec3{4.8, -3, -0.8}, End: scene.Vec3{4.8, -3, -6}, Radius: 0.7, ColorA: scene.Color{0.9, 0.2, 0.6, 1}, ColorB: scene.Color{0.3, 0.8, 0.3, 1}, PickID: 9},
			{Start: scene.Vec3{-2.2, 2.8, -13}, End: scene.Vec3{-0.4, -1.5, -9}, Radius: 0.55, ColorA: scene.Color{0.6, 0.4, 0.9, 1}, ColorB: scene.Color{0.9, 0.6, 0.3, 1}, PickID: 10},
			{Start: scene.Vec3{3.98, 0.885, 11.29}, End: scene.Vec3{5.96, 0.735, 11.07}, Radius: 0.7, ColorA: scene.Color{0.95, 0.5, 0.1, 1}, ColorB: scene.Color{0.1, 0.6, 0.95, 1}, PickID: 14},
		},
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{-6, -4, -14}, End: scene.Vec3{6, 4, -14}, Color: scene.Color{0.85, 0.85, 0.9, 1}, WidthPx: 2.5, PickID: 11},
			{Start: scene.Vec3{-6, 4, -3.5}, End: scene.Vec3{6, -4, -3.5}, Color: scene.Color{0.9, 0.9, 0.4, 1}, WidthPx: 3, PickID: 12},
			{Start: scene.Vec3{-5, 0, -0.5}, End: scene.Vec3{-5, 0, -20}, Color: scene.Color{0.5, 0.9, 1, 1}, WidthPx: 2, PickID: 0},
		},
		Picks: picks,
	}
	cam := Camera{
		Eye:         scene.Vec3{2.1, 1.3, 14},
		Target:      scene.Vec3{0.2, -0.3, -2},
		Up:          scene.Vec3{0.08, 1, 0.04},
		OrthoHeight: 13,
		Near:        2.2,
		Far:         38,
	}
	return s, cam
}

func TestRenderPremultipliedAndLinearDepth(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	bg := [4]float32{0.2, 0.4, 0.6, 0.5}
	dst := image.NewRGBA(image.Rect(0, 0, 80, 60))
	r := NewRenderer()

	empty := &scene.Scene{}
	if err := r.Render(context.Background(), dst, empty, cam, Options{Background: bg, Workers: 2}); err != nil {
		t.Fatalf("empty Render: %v", err)
	}
	wantBg := packColor(scene.Color(bg), 1)
	for i := 0; i < len(dst.Pix); i += 4 {
		got := pixel{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3]}
		if got != wantBg {
			t.Fatalf("background pixel = %+v, want %+v", got, wantBg)
		}
		if got.r > got.a || got.g > got.a || got.b > got.a {
			t.Fatalf("non-premultiplied background: %+v", got)
		}
	}

	// Camera looks along -Z: depth is -z from the Eye plane at z=0.
	basis, err := newViewBasis(cam, 80, 60)
	if err != nil {
		t.Fatal(err)
	}
	s := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{0, 0, -12}, Radius: 2, Color: scene.Color{0.8, 0.2, 0.1, 1}, PickID: 1},
		},
		Cylinders: []scene.Cylinder{
			{Start: scene.Vec3{-4, 0, -9}, End: scene.Vec3{4, 0, -9}, Radius: 0.35, ColorA: scene.Color{0.2, 0.7, 0.2, 1}, ColorB: scene.Color{0.1, 0.2, 0.9, 1}, PickID: 2},
		},
		Picks: make([]scene.PickTarget, 3),
	}
	if err := r.Render(context.Background(), dst, s, cam, Options{Background: bg, Workers: 3}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	// At y = center row, x maps to [-orthoW/2, +orthoW/2], orthoW = 13.333...
	// Find left/right cylinder side pixels and the sphere/cylinder overlap.
	cyRow := 30
	vOffset := (0.5 - (float64(cyRow)+0.5)/60) * basis.orthoH
	centerIdx := cyRow*80 + 40
	wantCylDepth := 9 - math.Sqrt(0.35*0.35-vOffset*vOffset)
	if gotDepth := r.depth[centerIdx]; math.Abs(float64(gotDepth)-wantCylDepth) > 1e-4 {
		t.Fatalf("cylinder-over-sphere linear depth = %v, want %v", gotDepth, wantCylDepth)
	}
	sphereRow, sphereCol := 18, 40
	sphereOnlyIdx := sphereRow*80 + sphereCol
	so, _ := basis.ray(float64(sphereCol)+0.5, float64(sphereRow)+0.5, 80, 60)
	wantSphereDepth := 12 - math.Sqrt(4-so[0]*so[0]-so[1]*so[1])
	if gotDepth := r.depth[sphereOnlyIdx]; math.Abs(float64(gotDepth)-wantSphereDepth) > 1e-4 {
		t.Fatalf("sphere linear depth = %v, want %v", gotDepth, wantSphereDepth)
	}

	// Two-color cylinder split: left half uses ColorA, right half uses ColorB.
	lx, _, _ := basis.project(vec3{-2, 0, -9}, 80, 60)
	rx, _, _ := basis.project(vec3{2, 0, -9}, 80, 60)
	ly := 30
	lp := dst.Pix[ly*dst.Stride+int(lx)*4:][:4]
	rp := dst.Pix[ly*dst.Stride+int(rx)*4:][:4]
	if lp[0] == rp[0] && lp[1] == rp[1] && lp[2] == rp[2] {
		t.Fatalf("expected distinct ColorA and ColorB halves, got %v and %v", lp, rp)
	}
	for _, p := range [][]byte{lp, rp} {
		if p[0] > p[3] || p[1] > p[3] || p[2] > p[3] {
			t.Fatalf("non-premultiplied output pixel: %v", p)
		}
	}
}

func TestLineDepthOrderingAndHidden(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	s := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{0, 0, -10}, Radius: 2, Color: scene.Color{1, 0, 0, 1}, PickID: 1},
			{Center: scene.Vec3{3, 0, -10}, Radius: 1, Color: scene.Color{1, 0, 0, 1}, Flags: scene.FlagHidden, PickID: 2},
		},
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{-2, 0, -12}, End: scene.Vec3{2, 0, -12}, Color: scene.Color{0, 0, 1, 1}, WidthPx: 2, PickID: 3},
			{Start: scene.Vec3{-2, 0.6, -7}, End: scene.Vec3{2, 0.6, -7}, Color: scene.Color{0, 1, 0, 1}, WidthPx: 3, PickID: 4},
		},
		Picks: make([]scene.PickTarget, 5),
	}
	dst := image.NewRGBA(image.Rect(0, 0, 100, 100))
	r := NewRenderer()
	if err := r.Render(context.Background(), dst, s, cam, Options{Workers: 1}); err != nil {
		t.Fatal(err)
	}
	// Center is on the red sphere (front at depth 8), occluding the blue line at depth 12.
	center := dst.Pix[(50*dst.Stride + 50*4):]
	if center[0] < 100 || center[0] <= center[2] {
		t.Fatalf("back blue line incorrectly occluded red sphere: %v", center[:4])
	}
	// y = 0.6 world maps to row 44: front green line at depth ~7 beats sphere at depth ~7.09.
	basis, _ := newViewBasis(cam, 100, 100)
	_, sy, _ := basis.project(vec3{0, 0.6, -7}, 100, 100)
	greenPx := dst.Pix[int(sy)*dst.Stride+50*4:]
	if greenPx[1] <= greenPx[0] || greenPx[1] < 200 {
		t.Fatalf("front green line missing at row %v: %v", sy, greenPx[:4])
	}
	// Hidden sphere at x=3 shows background (zero alpha) and Pick misses it.
	hx, hy, _ := basis.project(vec3{3, 0, -10}, 100, 100)
	hIdx := int(hy)*dst.Stride + int(hx)*4
	if dst.Pix[hIdx+3] != 0 {
		t.Fatalf("hidden sphere rendered: %v", dst.Pix[hIdx:hIdx+4])
	}
	if _, found, err := r.Pick(context.Background(), s, cam, 100, 100, int(hx), int(hy), Options{}); err != nil || found {
		t.Fatalf("hidden sphere picked: found=%v err=%v", found, err)
	}
}

func TestReferenceImageComparison(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	const w, h = 128, 96
	bgOpts := Options{Scale: 1, Background: [4]float32{0.05, 0.06, 0.08, 1}, Workers: 4}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	r := NewRenderer()
	if err := r.Render(context.Background(), dst, s, cam, bgOpts); err != nil {
		t.Fatalf("Render: %v", err)
	}
	basis := newRefBasis(cam, w, h)
	norm, err := bgOpts.normalize()
	if err != nil {
		t.Fatal(err)
	}
	mismatches := 0
	maxDiff := 0
	nearSlicePixels := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o, d := basis.pixelRay(float64(x), float64(y), w, h)
			want := referenceRay(basis, float64(x)+0.5, float64(y)+0.5, o, d, w, h, s, norm.background)
			if math.Abs(want.depth-basis.near) < 1e-4 {
				nearSlicePixels++
			}
			i := y*dst.Stride + x*4
			gotPix := pixel{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3]}
			diff := maxChannelDiff(gotPix, want.col)
			maxDiff = max(maxDiff, diff)
			gotDepth := float64(r.depth[y*w+x])
			depthOK := math.Abs(gotDepth-want.depth) <= 1e-3 || (math.IsInf(gotDepth, 1) && math.IsInf(want.depth, 1))
			if diff > 2 || !depthOK {
				mismatches++
				if mismatches <= 5 {
					t.Errorf("pixel (%d,%d): got %+v depth=%v, want %+v depth=%v", x, y, gotPix, gotDepth, want.col, want.depth)
				}
			}
		}
	}
	t.Logf("reference comparison %dx%d: mismatches=%d maxChannelDiff=%d nearSlicePixels=%d", w, h, mismatches, maxDiff, nearSlicePixels)
	if nearSlicePixels < 20 {
		t.Fatalf("expected near-plane clipped coverage, got %d pixels", nearSlicePixels)
	}
	if mismatches != 0 {
		t.Fatalf("%d pixels differ from reference (max channel diff %d)", mismatches, maxDiff)
	}
}

func maxChannelDiff(a, b pixel) int {
	absDiff := func(x, y uint8) int {
		d := int(x) - int(y)
		if d < 0 {
			return -d
		}
		return d
	}
	return max(absDiff(a.r, b.r), absDiff(a.g, b.g), absDiff(a.b, b.b), absDiff(a.a, b.a))
}

func TestPickMatchesReferenceAndRenderedDepth(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	const w, h = 120, 90
	r := NewRenderer()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := r.Render(context.Background(), dst, s, cam, Options{Scale: 1, Workers: 3}); err != nil {
		t.Fatal(err)
	}
	basis := newRefBasis(cam, w, h)
	checked := 0
	pickedCount := 0
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x += 2 {
			o, d := basis.pixelRay(float64(x), float64(y), w, h)
			want := referenceRay(basis, float64(x)+0.5, float64(y)+0.5, o, d, w, h, s, pixel{})
			got, found, err := r.Pick(context.Background(), s, cam, w, h, x, y, Options{})
			if err != nil {
				t.Fatalf("Pick(%d,%d): %v", x, y, err)
			}
			wantFound := want.pickID != 0
			if found != wantFound {
				t.Fatalf("Pick(%d,%d) found=%v want %v (gotID=%d wantID=%d)", x, y, found, wantFound, got.PickID, want.pickID)
			}
			if found {
				pickedCount++
				if got.PickID != want.pickID {
					t.Fatalf("Pick(%d,%d) ID=%d want %d", x, y, got.PickID, want.pickID)
				}
				if got.Target != s.Picks[want.pickID] {
					t.Fatalf("Pick target not mapped through Picks[%d]: %+v", want.pickID, got.Target)
				}
				if math.Abs(float64(got.Depth)-want.depth) > 1e-3 {
					t.Fatalf("Pick(%d,%d) depth=%v want %v", x, y, got.Depth, want.depth)
				}
				// At matching PickIDs, the rendered linear depth and Pick depth must agree.
				renderedDepth := float64(r.depth[y*w+x])
				if math.Abs(float64(got.Depth)-renderedDepth) > 1e-3 {
					t.Fatalf("Pick(%d,%d) depth=%v rendered linear depth=%v", x, y, got.Depth, renderedDepth)
				}
			}
			checked++
		}
	}
	if pickedCount < 500 || checked == 0 {
		t.Fatalf("insufficient pick coverage: picked=%d checked=%d", pickedCount, checked)
	}
	t.Logf("pick consistency: checked=%d found=%d", checked, pickedCount)
}

func TestParallelAndScaleDeterminismAndBufferReuse(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	r := NewRenderer()
	a := image.NewRGBA(image.Rect(0, 0, 101, 77))
	b := image.NewRGBA(image.Rect(0, 0, 101, 77))
	if err := r.Render(context.Background(), a, s, cam, Options{Scale: 1, Workers: 1}); err != nil {
		t.Fatal(err)
	}
	pixelsPtr := &r.pixels[0]
	depthPtr := &r.depth[0]
	if err := r.Render(context.Background(), b, s, cam, Options{Scale: 1, Workers: 4}); err != nil {
		t.Fatal(err)
	}
	if pixelsPtr != &r.pixels[0] || depthPtr != &r.depth[0] {
		t.Fatal("internal buffers were not reused across same-size renders")
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("serial and parallel output differ")
	}

	lowRes := image.NewRGBA(image.Rect(0, 0, 101, 77))
	if err := r.Render(context.Background(), lowRes, s, cam, Options{Scale: 0.5, Workers: 4}); err != nil {
		t.Fatal(err)
	}
	nonBg := 0
	for i := 3; i < len(lowRes.Pix); i += 4 {
		if lowRes.Pix[i] != 0 {
			nonBg++
		}
		if lowRes.Pix[i-3] > lowRes.Pix[i] || lowRes.Pix[i-2] > lowRes.Pix[i] || lowRes.Pix[i-1] > lowRes.Pix[i] {
			t.Fatalf("scaled output not premultiplied at %d", i)
		}
	}
	if nonBg == 0 {
		t.Fatal("scaled render is empty")
	}
}

func TestRenderBoundsStrideAndErrors(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	r := NewRenderer()
	base := image.NewRGBA(image.Rect(10, 20, 70, 60))
	sub := base.SubImage(image.Rect(15, 25, 45, 50)).(*image.RGBA)
	if err := r.Render(context.Background(), sub, s, cam, Options{}); err != nil {
		t.Fatal(err)
	}
	// Pixel just outside sub rectangle on the right must remain untouched.
	outside := base.PixOffset(45, 30)
	if base.Pix[outside] != 0 || base.Pix[outside+3] != 0 {
		t.Fatal("render wrote outside destination bounds")
	}

	invalidCams := []Camera{
		{Eye: cam.Eye, Target: cam.Eye, Up: cam.Up, OrthoHeight: 10, Near: 1, Far: 2},
		{Eye: cam.Eye, Target: cam.Target, Up: cam.Up, OrthoHeight: -1, Near: 1, Far: 2},
		{Eye: cam.Eye, Target: cam.Target, Up: cam.Up, OrthoHeight: 10, Near: 3, Far: 2},
	}
	for i, c := range invalidCams {
		if err := r.Render(context.Background(), sub, s, c, Options{}); !errors.Is(err, ErrInvalidCamera) {
			t.Fatalf("camera %d error = %v, want ErrInvalidCamera", i, err)
		}
	}
	invalidOpts := []Options{
		{Scale: -0.5}, {Scale: 1.5}, {Scale: float32(math.NaN())}, {Background: [4]float32{-0.1, 0, 0, 1}},
	}
	for i, o := range invalidOpts {
		if err := r.Render(context.Background(), sub, s, cam, o); !errors.Is(err, ErrInvalidOptions) {
			t.Fatalf("options %d error = %v, want ErrInvalidOptions", i, err)
		}
	}
	if err := r.Render(context.Background(), nil, s, cam, Options{}); !errors.Is(err, ErrNilDestination) {
		t.Fatalf("nil dst error = %v", err)
	}
	if err := r.Render(context.Background(), sub, nil, cam, Options{}); !errors.Is(err, ErrNilScene) {
		t.Fatalf("nil scene error = %v", err)
	}
	if _, _, err := r.Pick(context.Background(), s, cam, 100, 100, -1, 0, Options{}); err != nil {
		t.Fatalf("out-of-bounds Pick should return no hit, nil error: %v", err)
	}
}

type stickyCancelContext struct {
	context.Context
	mu        sync.Mutex
	remaining int
	canceled  bool
}

func (c *stickyCancelContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.canceled {
		return context.Canceled
	}
	if c.remaining > 0 {
		c.remaining--
		if c.remaining == 0 {
			c.canceled = true
			return context.Canceled
		}
	}
	return nil
}

func TestCancellationLeavesDestinationUntouched(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	r := NewRenderer()
	for _, after := range []int{1, 4, 9} {
		dst := image.NewRGBA(image.Rect(0, 0, 320, 240))
		for i := range dst.Pix {
			dst.Pix[i] = 0x5a
		}
		want := append([]byte(nil), dst.Pix...)
		ctx := &stickyCancelContext{Context: context.Background(), remaining: after}
		err := r.Render(ctx, dst, s, cam, Options{Scale: 1, Workers: 4})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("after=%d: Render error = %v, want context.Canceled", after, err)
		}
		if !bytes.Equal(dst.Pix, want) {
			t.Fatalf("after=%d: canceled render modified destination", after)
		}
		if _, _, err := r.Pick(ctx, s, cam, 320, 240, 10, 10, Options{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("Pick on canceled context error = %v", err)
		}
	}
}

func TestResolveNearestNeighborMapping(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	for _, dims := range [][2]int{{1025, 513}, {37, 29}} {
		for _, scale := range []float32{1, 0.75, 0.5, 0.35, 0.37} {
			w, h := dims[0], dims[1]
			iw := max(1, int(math.Round(float64(w)*float64(scale))))
			ih := max(1, int(math.Round(float64(h)*float64(scale))))
			base := image.NewRGBA(image.Rect(0, 0, w+40, h+30))
			sub := base.SubImage(image.Rect(13, 7, 13+w, 7+h)).(*image.RGBA)
			r := NewRenderer()
			if err := r.Render(context.Background(), sub, s, cam, Options{Scale: scale, Workers: 7}); err != nil {
				t.Fatalf("%dx%d scale=%g: Render: %v", w, h, scale, err)
			}
			for y := 0; y < h; y++ {
				iy := min(ih-1, (2*y+1)*ih/(2*h))
				for x := 0; x < w; x++ {
					ix := min(iw-1, (2*x+1)*iw/(2*w))
					p := r.pixels[iy*iw+ix]
					o := sub.PixOffset(13+x, 7+y)
					got := [4]byte{sub.Pix[o], sub.Pix[o+1], sub.Pix[o+2], sub.Pix[o+3]}
					want := [4]byte{p.r, p.g, p.b, p.a}
					if got != want {
						t.Fatalf("%dx%d scale=%g (%d,%d): pixel = %v, want %v", w, h, scale, x, y, got, want)
					}
				}
			}
		}
	}
}

type countingCancelContext struct {
	context.Context
	calls    int
	cancelAt int
}

func (c *countingCancelContext) Err() error {
	c.calls++
	if c.cancelAt > 0 && c.calls >= c.cancelAt {
		return context.Canceled
	}
	return nil
}

func TestLateCancellationLeavesDestinationUntouched(t *testing.T) {
	s, cam := complexTestScene()
	const w, h = 1025, 513
	r := NewRenderer()
	measure := &countingCancelContext{Context: context.Background()}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := r.Render(measure, dst, s, cam, Options{Scale: 0.35, Workers: 1}); err != nil {
		t.Fatal(err)
	}
	resolveChecks := 1 + (h-1)/16 + 1
	for k := 0; k < resolveChecks; k++ {
		ctx := &countingCancelContext{Context: context.Background(), cancelAt: measure.calls - 1 - k}
		canceledDst := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range canceledDst.Pix {
			canceledDst.Pix[i] = 0x5a
		}
		err := r.Render(ctx, canceledDst, s, cam, Options{Scale: 0.35, Workers: 1})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("k=%d: Render error = %v, want context.Canceled", k, err)
		}
		for i, b := range canceledDst.Pix {
			if b != 0x5a {
				t.Fatalf("k=%d: canceled render modified destination byte %d", k, i)
			}
		}
	}
}

func TestConcurrentRenderAndPick(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	r := NewRenderer()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			dst := image.NewRGBA(image.Rect(0, 0, 64, 48))
			for k := 0; k < 10; k++ {
				if err := r.Render(context.Background(), dst, s, cam, Options{Scale: 0.5, Workers: 2}); err != nil {
					t.Errorf("goroutine %d Render: %v", id, err)
					return
				}
				if _, _, err := r.Pick(context.Background(), s, cam, 64, 48, 30, 20, Options{}); err != nil {
					t.Errorf("goroutine %d Pick: %v", id, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
}
