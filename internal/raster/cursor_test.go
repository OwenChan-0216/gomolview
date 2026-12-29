package raster

import (
	"bytes"
	"context"
	"image"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func renderCursorScene(t *testing.T, s *scene.Scene, cam Camera, w, h int, opts Options) (*image.RGBA, []float32, *Renderer) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := NewRenderer()
	if err := r.Render(context.Background(), img, s, cam, opts); err != nil {
		t.Fatal(err)
	}
	return img, append([]float32(nil), r.depth...), r
}

func cursorPixelCount(img *image.RGBA) (int, float64, float64, float64) {
	w := img.Bounds().Dx()
	var count int
	var sumX, sumY float64
	for idx := 0; idx < w*img.Bounds().Dy(); idx++ {
		p := pixelBytesAt(img, idx)
		if int(p[2]) > 140 && int(p[1]) > 120 && int(p[2])-int(p[0]) > 70 {
			count++
			sumX += float64(idx%w) + 0.5
			sumY += float64(idx/w) + 0.5
		}
	}
	if count == 0 {
		return 0, 0, 0, 0
	}
	cx, cy := sumX/float64(count), sumY/float64(count)
	var sumR float64
	for idx := 0; idx < w*img.Bounds().Dy(); idx++ {
		p := pixelBytesAt(img, idx)
		if int(p[2]) > 140 && int(p[1]) > 120 && int(p[2])-int(p[0]) > 70 {
			sumR += math.Hypot(float64(idx%w)+0.5-cx, float64(idx/w)+0.5-cy)
		}
	}
	return count, cx, cy, sumR / float64(count)
}

func TestCursorAlwaysOnTopLeavesDepthAlphaAndPickUnchanged(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	const w, h = 140, 120
	opts := Options{Scale: 1, Background: [4]float32{0.12, 0.16, 0.2, 0.4}, Workers: 3}
	base := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{0, 0, -12}, Radius: 0.5, Color: scene.Color{0.3, 0.8, 0.4, 1}, PickID: 1},
			{Center: scene.Vec3{0, 0, -7}, Radius: 2.5, Color: scene.Color{0.85, 0.25, 0.2, 1}, PickID: 2},
		},
		Picks: []scene.PickTarget{{}, {Kind: scene.PickAtom}, {Kind: scene.PickAtom}},
	}
	withCursor := *base
	withCursor.Cursor = &scene.Cursor{Center: scene.Vec3{0, 0, -12}, Radius: 1.4, Color: scene.Color{0, 0.88, 1, 1}}

	baseImg, baseDepth, r := renderCursorScene(t, base, cam, w, h, opts)
	curImg, curDepth, curRenderer := renderCursorScene(t, &withCursor, cam, w, h, opts)
	assertPremultiplied(t, curImg)
	count, _, _, _ := cursorPixelCount(curImg)
	if count < 100 {
		t.Fatalf("fully occluded cursor cyan pixel count = %d, want >= 100", count)
	}
	for idx := 0; idx < w*h; idx++ {
		if baseDepth[idx] != curDepth[idx] {
			t.Fatalf("cursor modified depth buffer at pixel %d: %v -> %v", idx, baseDepth[idx], curDepth[idx])
		}
		bp, cp := pixelBytesAt(baseImg, idx), pixelBytesAt(curImg, idx)
		if bp[3] != cp[3] {
			t.Fatalf("cursor modified alpha at pixel %d: %v -> %v", idx, bp[3], cp[3])
		}
	}

	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x += 2 {
			before, beforeFound, err := r.Pick(context.Background(), base, cam, w, h, x, y, opts)
			if err != nil {
				t.Fatal(err)
			}
			after, afterFound, err := curRenderer.Pick(context.Background(), &withCursor, cam, w, h, x, y, opts)
			if err != nil {
				t.Fatal(err)
			}
			if beforeFound != afterFound || before != after {
				t.Fatalf("Pick(%d,%d) changed by cursor: (%+v,%v) -> (%+v,%v)", x, y, before, beforeFound, after, afterFound)
			}
			if afterFound && after.PickID != 1 && after.PickID != 2 {
				t.Fatalf("Pick(%d,%d) hit unexpected target %+v", x, y, after)
			}
		}
	}
}

func TestCursorOverEmptySpaceDoesNotCreatePickTarget(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	const w, h = 140, 120
	opts := Options{Scale: 1, Background: [4]float32{0.05, 0.05, 0.08, 1}, Workers: 1}
	s := &scene.Scene{Cursor: &scene.Cursor{Center: scene.Vec3{1.5, 0.5, -10}, Radius: 1.2, Color: scene.Color{0, 0.88, 1, 1}}}
	img, _, r := renderCursorScene(t, s, cam, w, h, opts)
	ringPixels := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := pixelBytesAt(img, y*w+x)
			if int(p[2]) > 180 && int(p[1]) > 150 {
				ringPixels++
				if _, found, err := r.Pick(context.Background(), s, cam, w, h, x, y, opts); err != nil || found {
					t.Fatalf("cursor ring pixel (%d,%d) produced a pick: found=%v err=%v", x, y, found, err)
				}
			}
		}
	}
	if ringPixels < 100 {
		t.Fatalf("ring over empty space drew only %d pixels", ringPixels)
	}
}

func TestCursorNilScaleDPRParallelAndOrthoHeight(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	base := &scene.Scene{
		Spheres: []scene.Sphere{{Center: scene.Vec3{0.4, -0.1, -10}, Radius: 0.5, Color: scene.Color{0.9, 0.4, 0.2, 1}, PickID: 1}},
		Picks:   []scene.PickTarget{{}, {Kind: scene.PickAtom}},
	}
	nilCursor := *base
	nilCursor.Cursor = nil
	a, _, _ := renderCursorScene(t, base, cam, 100, 80, Options{Scale: 1, Background: [4]float32{0.1, 0.1, 0.1, 1}, Workers: 1})
	b, _, _ := renderCursorScene(t, &nilCursor, cam, 100, 80, Options{Scale: 1, Background: [4]float32{0.1, 0.1, 0.1, 1}, Workers: 4})
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("nil Cursor changed baseline render")
	}

	s := *base
	s.Cursor = &scene.Cursor{Center: scene.Vec3{0.4, -0.1, -10}, Radius: 1.0, Color: scene.Color{0, 0.88, 1, 1}}
	opts := Options{Scale: 1, Background: [4]float32{0.1, 0.1, 0.1, 1}, Workers: 1}
	img1, _, _ := renderCursorScene(t, &s, cam, 160, 120, opts)
	parallelOpts := opts
	parallelOpts.Workers = 6
	imgPar, _, _ := renderCursorScene(t, &s, cam, 160, 120, parallelOpts)
	if !bytes.Equal(img1.Pix, imgPar.Pix) {
		t.Fatal("cursor render differs between serial and parallel workers")
	}
	n1, _, _, r1 := cursorPixelCount(img1)
	if n1 < 40 {
		t.Fatalf("base DPR cyan pixels = %d", n1)
	}

	imgDPR2, _, _ := renderCursorScene(t, &s, cam, 320, 240, opts)
	n2, _, _, r2 := cursorPixelCount(imgDPR2)
	if n2 < n1*3 || math.Abs(r2/r1-2) > 0.15 {
		t.Fatalf("DPR scaling count=%d/%d radius ratio=%.3f", n2, n1, r2/r1)
	}

	imgScale, _, _ := renderCursorScene(t, &s, cam, 160, 120, Options{Scale: 0.5, Background: opts.Background, Workers: 3})
	ns, csx, csy, _ := cursorPixelCount(imgScale)
	_, cx, cy, _ := cursorPixelCount(img1)
	if ns < 20 || math.Hypot(csx-cx, csy-cy) > 2 {
		t.Fatalf("Scale 0.5 cursor mismatch: count=%d center=(%.2f,%.2f) vs (%.2f,%.2f)", ns, csx, csy, cx, cy)
	}

	zoomCam := cam
	zoomCam.OrthoHeight = cam.OrthoHeight / 2
	imgZoom, _, _ := renderCursorScene(t, &s, zoomCam, 160, 120, opts)
	nz, _, _, rz := cursorPixelCount(imgZoom)
	if nz < n1*3 || math.Abs(rz/r1-2) > 0.15 {
		t.Fatalf("OrthoHeight scaling count=%d/%d radius ratio=%.3f", nz, n1, rz/r1)
	}
}
