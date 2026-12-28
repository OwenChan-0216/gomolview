package raster

import (
	"context"
	"image"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

var (
	testWireOColor = scene.Color{1, 13.0 / 255, 13.0 / 255, 1}
	testWireHColor = scene.Color{1, 1, 1, 1}
)

func wireCamera() Camera {
	return Camera{
		Eye:         scene.Vec3{0, 0, 10},
		Target:      scene.Vec3{0, 0, 0},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 4,
		Near:        1,
		Far:         30,
	}
}

func pixelAt(dst *image.RGBA, x, y int) pixel {
	i := dst.PixOffset(x, y)
	return pixel{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3]}
}

func worldToPixel(t *testing.T, cam Camera, w, h int, p scene.Vec3) (int, int) {
	t.Helper()
	basis, err := newViewBasis(cam, w, h)
	if err != nil {
		t.Fatal(err)
	}
	sx, sy, _ := basis.project(toVec3(p), w, h)
	return int(math.Floor(sx)), int(math.Floor(sy))
}

func quarterPoint(a, b scene.Vec3, f float64) scene.Vec3 {
	var out scene.Vec3
	for i := 0; i < 3; i++ {
		out[i] = float32(float64(a[i]) + f*float64(b[i]-a[i]))
	}
	return out
}

func TestWireframeWaterOHColors(t *testing.T) {
	t.Parallel()
	const w, h = 200, 80
	cam := wireCamera()
	// OrthoHeight 4 at 200x80 gives orthoW=10: x in [-5,5] maps to [0,200].
	bond := scene.LineSegment{
		Start:    scene.Vec3{-1.5, 0, 0},
		End:      scene.Vec3{1.5, 0, 0},
		Color:    testWireOColor,
		ColorB:   testWireHColor,
		TwoColor: true,
		WidthPx:  8,
		PickID:   1,
	}
	s := &scene.Scene{
		Lines: []scene.LineSegment{bond},
		Picks: []scene.PickTarget{
			{Kind: scene.PickNone},
			{Kind: scene.PickBond, Bond: 42},
		},
	}
	bg := [4]float32{0.1, 0.2, 0.3, 1}
	opts := Options{Background: bg, Workers: 2}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	r := NewRenderer()
	if err := r.Render(context.Background(), dst, s, cam, opts); err != nil {
		t.Fatal(err)
	}

	colO := packColor(testWireOColor, 1)
	colH := packColor(testWireHColor, 1)
	if colO == colH {
		t.Fatal("test colors must differ")
	}
	// Quarter points along O-H: world x=-0.75 and x=+0.75.
	xO, yMid := worldToPixel(t, cam, w, h, scene.Vec3{-0.75, 0, 0})
	xH, _ := worldToPixel(t, cam, w, h, scene.Vec3{0.75, 0, 0})
	_, yC := worldToPixel(t, cam, w, h, scene.Vec3{0, 0, 0})
	for dy := -1; dy <= 1; dy++ {
		if got := pixelAt(dst, xO, yMid+dy); got != colO {
			t.Errorf("O side pixel (%d,%d) = %+v, want O red %+v", xO, yMid+dy, got, colO)
		}
		if got := pixelAt(dst, xH, yMid+dy); got != colH {
			t.Errorf("H side pixel (%d,%d) = %+v, want H white %+v", xH, yMid+dy, got, colH)
		}
	}
	// Near the two physical endpoints the respective endpoint colors dominate.
	xNearStart, _ := worldToPixel(t, cam, w, h, scene.Vec3{-1.4, 0, 0})
	xNearEnd, _ := worldToPixel(t, cam, w, h, scene.Vec3{1.4, 0, 0})
	if got := pixelAt(dst, xNearStart, yC); got != colO {
		t.Errorf("near Start = %+v, want O red %+v", got, colO)
	}
	if got := pixelAt(dst, xNearEnd, yC); got != colH {
		t.Errorf("near End = %+v, want H white %+v", got, colH)
	}

	// Depth/color continuity across the midpoint: along the center row inside
	// the segment endpoints every pixel is either O red or H white (no gap,
	// no all-red line, no dark seam), and the switch happens at the midpoint.
	centers := 0
	for x := xNearStart; x <= xNearEnd; x++ {
		got := pixelAt(dst, x, yC)
		switch got {
		case colO:
			centers++
		case colH:
		default:
			t.Fatalf("unexpected color %+v along bond center row at x=%d (seam or all-red regression)", got, x)
		}
	}
	// Screen midpoint of Start/End.
	sx0, _, _ := mustBasis(t, cam, w, h).project(toVec3(bond.Start), w, h)
	sx1, _, _ := mustBasis(t, cam, w, h).project(toVec3(bond.End), w, h)
	midScreenX := 0.5 * (sx0 + sx1)
	leftOfMid := int(midScreenX) - 3
	rightOfMid := int(midScreenX) + 3
	if got := pixelAt(dst, leftOfMid, yC); got != colO {
		t.Errorf("just left of midpoint x=%d got %+v, want O red", leftOfMid, got)
	}
	if got := pixelAt(dst, rightOfMid, yC); got != colH {
		t.Errorf("just right of midpoint x=%d got %+v, want H white", rightOfMid, got)
	}

	// Pick on either half resolves to the original bond PickTarget.
	for _, px := range []int{xO, xH} {
		res, found, err := r.Pick(context.Background(), s, cam, w, h, px, yC, opts)
		if err != nil || !found {
			t.Fatalf("Pick at x=%d: found=%v err=%v", px, found, err)
		}
		if res.PickID != 1 || res.Target.Kind != scene.PickBond || res.Target.Bond != 42 {
			t.Errorf("Pick at x=%d = %+v (id %d), want bond 42 PickID 1", px, res.Target, res.PickID)
		}
	}
}

func mustBasis(t *testing.T, cam Camera, w, h int) viewBasis {
	t.Helper()
	b, err := newViewBasis(cam, w, h)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTwoColorLineMatchesReferenceRotatedAndOccluded(t *testing.T) {
	t.Parallel()
	const w, h = 120, 90
	cam := Camera{
		Eye:         scene.Vec3{3.5, 2.2, 11},
		Target:      scene.Vec3{0.1, -0.2, -1},
		Up:          scene.Vec3{0.05, 1, 0.1},
		OrthoHeight: 9,
		Near:        1.5,
		Far:         30,
	}
	colA := scene.Color{0.9, 0.1, 0.15, 1}
	colB := scene.Color{0.15, 0.75, 0.95, 1}
	s := &scene.Scene{
		Spheres: []scene.Sphere{
			// In front of one half: must occlude the line.
			{Center: scene.Vec3{-1.4, 0.5, 1.4}, Radius: 0.55, Color: scene.Color{0.2, 0.8, 0.25, 1}, PickID: 2},
			// Behind the line: must be occluded by the line.
			{Center: scene.Vec3{1.2, -0.5, -3.2}, Radius: 0.5, Color: scene.Color{0.9, 0.8, 0.1, 1}, PickID: 3},
		},
		Lines: []scene.LineSegment{
			{
				Start: scene.Vec3{-3.2, -1.1, 1}, End: scene.Vec3{3.1, 1.4, -3},
				Color: colA, ColorB: colB, TwoColor: true,
				WidthPx: 5, PickID: 1,
			},
			{
				// Monochrome line with non-zero ColorB must ignore ColorB.
				Start: scene.Vec3{-3, 2.5, -2}, End: scene.Vec3{3, 2.5, -2},
				Color: colB, ColorB: colA, TwoColor: false,
				WidthPx: 4, PickID: 4,
			},
			{
				// Crosses the near plane so clipping interacts with midpoint color.
				Start: scene.Vec3{3.2, 2.0, 10.5}, End: scene.Vec3{-2.5, -1.8, -2},
				Color: colB, ColorB: colA, TwoColor: true,
				WidthPx: 4, PickID: 5,
			},
		},
		Picks: []scene.PickTarget{
			{Kind: scene.PickNone},
			{Kind: scene.PickBond, Bond: 7},
			{Kind: scene.PickAtom},
			{Kind: scene.PickAtom},
			{Kind: scene.PickBond, Bond: 8},
		},
	}
	bgOpts := Options{Scale: 1, Background: [4]float32{0.04, 0.05, 0.06, 1}, Workers: 3}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	r := NewRenderer()
	if err := r.Render(context.Background(), dst, s, cam, bgOpts); err != nil {
		t.Fatal(err)
	}

	// Reference ray comparison (also covers selection-free two-color split).
	refB := newRefBasis(cam, w, h)
	norm, err := bgOpts.normalize()
	if err != nil {
		t.Fatal(err)
	}
	mismatches := 0
	maxDiff := 0
	nearCapEdge := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o, d := refB.pixelRay(float64(x), float64(y), w, h)
			want := referenceRay(refB, float64(x)+0.5, float64(y)+0.5, o, d, w, h, s, norm.background)
			got := pixelAt(dst, x, y)
			gotDepth := float64(r.depth[y*w+x])
			// The reference tracer's strict t >= near check rejects rounded-down
			// depths right on the near-plane end cap; exclude only that thin ring.
			if math.Abs(gotDepth-refB.near) < 1e-4 || math.Abs(want.depth-refB.near) < 1e-4 {
				nearCapEdge++
				continue
			}
			diff := maxChannelDiff(got, want.col)
			maxDiff = max(maxDiff, diff)
			depthOK := math.Abs(gotDepth-want.depth) <= 1e-3 || (math.IsInf(gotDepth, 1) && math.IsInf(want.depth, 1))
			if diff > 2 || !depthOK {
				mismatches++
				if mismatches <= 5 {
					t.Errorf("pixel (%d,%d): got %+v depth=%v, want %+v depth=%v", x, y, got, gotDepth, want.col, want.depth)
				}
			}
		}
	}
	if nearCapEdge == 0 || nearCapEdge > 64 {
		t.Fatalf("unexpected near-plane cap ring pixel count: %d", nearCapEdge)
	}
	if mismatches != 0 {
		t.Fatalf("%d pixels differ from reference (max channel diff %d)", mismatches, maxDiff)
	}

	// Check monochrome line ignores ColorB at its midpoint vicinity.
	monoMid := quarterPoint(s.Lines[1].Start, s.Lines[1].End, 0.5)
	mx, my := worldToPixel(t, cam, w, h, monoMid)
	if got := pixelAt(dst, mx, my); got != packColor(colB, 1) {
		t.Errorf("monochrome line midpoint = %+v, want Color %+v", got, packColor(colB, 1))
	}
}

func TestTwoColorLineReversedSameElementAndScale(t *testing.T) {
	t.Parallel()
	const w, h = 160, 60
	cam := wireCamera()
	base := scene.LineSegment{
		Start:    scene.Vec3{-1.6, 0, 0},
		End:      scene.Vec3{1.6, 0, 0},
		Color:    testWireOColor,
		ColorB:   testWireHColor,
		TwoColor: true,
		WidthPx:  8,
		PickID:   1,
	}
	picks := []scene.PickTarget{{Kind: scene.PickNone}, {Kind: scene.PickBond}}
	colO := packColor(testWireOColor, 1)
	colH := packColor(testWireHColor, 1)

	t.Run("reversed endpoints swap halves", func(t *testing.T) {
		s := &scene.Scene{Lines: []scene.LineSegment{base}}
		s.Lines[0].Start, s.Lines[0].End = base.End, base.Start
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := NewRenderer().Render(context.Background(), dst, s, cam, Options{Workers: 1}); err != nil {
			t.Fatal(err)
		}
		// Start moved to +x with Color (O red), so left half is now End/ColorB.
		xLeft, yc := worldToPixel(t, cam, w, h, scene.Vec3{-0.8, 0, 0})
		xRight, _ := worldToPixel(t, cam, w, h, scene.Vec3{0.8, 0, 0})
		if got := pixelAt(dst, xLeft, yc); got != colH {
			t.Errorf("reversed left quarter = %+v, want H white %+v", got, colH)
		}
		if got := pixelAt(dst, xRight, yc); got != colO {
			t.Errorf("reversed right quarter = %+v, want O red %+v", got, colO)
		}
	})

	t.Run("same element two-color stays uniform", func(t *testing.T) {
		s := &scene.Scene{Lines: []scene.LineSegment{base}, Picks: picks}
		s.Lines[0].ColorB = s.Lines[0].Color
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := NewRenderer().Render(context.Background(), dst, s, cam, Options{Workers: 1}); err != nil {
			t.Fatal(err)
		}
		_, yc := worldToPixel(t, cam, w, h, scene.Vec3{0, 0, 0})
		for x := 55; x <= 105; x++ {
			if got := pixelAt(dst, x, yc); got != colO {
				t.Fatalf("same-element bond pixel x=%d = %+v, want uniform %+v", x, got, colO)
			}
		}
	})

	t.Run("reduced internal scale DPR keeps halves and width", func(t *testing.T) {
		s := &scene.Scene{Lines: []scene.LineSegment{base}}
		r := NewRenderer()
		dstFull := image.NewRGBA(image.Rect(0, 0, w, h))
		dstHalf := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := r.Render(context.Background(), dstFull, s, cam, Options{Scale: 1, Workers: 1}); err != nil {
			t.Fatal(err)
		}
		if err := r.Render(context.Background(), dstHalf, s, cam, Options{Scale: 0.5, Workers: 1}); err != nil {
			t.Fatal(err)
		}
		xO, yc := worldToPixel(t, cam, w, h, scene.Vec3{-0.8, 0, 0})
		xH, _ := worldToPixel(t, cam, w, h, scene.Vec3{0.8, 0, 0})
		for _, dst := range []*image.RGBA{dstFull, dstHalf} {
			if got := pixelAt(dst, xO, yc); got != colO {
				t.Errorf("Scale render O quarter = %+v, want %+v", got, colO)
			}
			if got := pixelAt(dst, xH, yc); got != colH {
				t.Errorf("Scale render H quarter = %+v, want %+v", got, colH)
			}
		}
		measureThickness := func(dst *image.RGBA) int {
			n := 0
			for y := 0; y < h; y++ {
				if pixelAt(dst, xO, y) == colO {
					n++
				}
			}
			return n
		}
		thFull := measureThickness(dstFull)
		thHalf := measureThickness(dstHalf)
		if thFull < 6 || math.Abs(float64(thFull-thHalf)) > 2 {
			t.Errorf("line thickness full=%d half-scale=%d, expected ~8 and DPR-stable", thFull, thHalf)
		}
	})
}

func TestTwoColorLineSelectionBothHalves(t *testing.T) {
	t.Parallel()
	const w, h = 160, 60
	cam := wireCamera()
	bond := scene.LineSegment{
		Start:    scene.Vec3{-1.6, 0, 0},
		End:      scene.Vec3{1.6, 0, 0},
		Color:    testWireOColor,
		ColorB:   testWireHColor,
		TwoColor: true,
		WidthPx:  10,
		Flags:    scene.FlagSelected,
		PickID:   1,
	}
	s := &scene.Scene{Lines: []scene.LineSegment{bond}}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := NewRenderer().Render(context.Background(), dst, s, cam, Options{Workers: 1}); err != nil {
		t.Fatal(err)
	}

	// Pick a row close to line center (ay=30) where interior selection weight applies.
	_, yc := worldToPixel(t, cam, w, h, scene.Vec3{0, 0, 0})
	wantO := mixSelectionGold(packColor(testWireOColor, 1), selectionLineWeight)
	wantH := mixSelectionGold(packColor(testWireHColor, 1), selectionLineWeight)
	if wantO == wantH {
		t.Fatal("selected half colors must remain distinguishable")
	}
	xO, _ := worldToPixel(t, cam, w, h, scene.Vec3{-0.8, 0, 0})
	xH, _ := worldToPixel(t, cam, w, h, scene.Vec3{0.8, 0, 0})
	gotO, gotH := pixelAt(dst, xO, yc), pixelAt(dst, xH, yc)
	if gotO != wantO {
		t.Errorf("selected O half = %+v, want gold-mixed O %+v", gotO, wantO)
	}
	if gotH != wantH {
		t.Errorf("selected H half = %+v, want gold-mixed H %+v", gotH, wantH)
	}
	// Selection must not turn both halves into one uniform red/gold segment.
	if gotO == gotH {
		t.Fatalf("selected O and H halves rendered identically: %+v", gotO)
	}
}
