package raster

import (
	"bytes"
	"context"
	"image"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

type selectionTestFrame struct {
	img      *image.RGBA
	depth    []float32
	renderer *Renderer
}

func renderSelectionTestFrame(t *testing.T, s *scene.Scene, cam Camera, opts Options) selectionTestFrame {
	t.Helper()
	if opts.Workers == 0 {
		opts.Workers = 1
	}
	w, h := 140, 120
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := NewRenderer()
	if err := r.Render(context.Background(), img, s, cam, opts); err != nil {
		t.Fatalf("Render: %v", err)
	}
	depth := append([]float32(nil), r.depth...)
	return selectionTestFrame{img: img, depth: depth, renderer: r}
}

func cloneSelectionTestScene(s *scene.Scene) *scene.Scene {
	c := *s
	c.Spheres = append([]scene.Sphere(nil), s.Spheres...)
	c.Cylinders = append([]scene.Cylinder(nil), s.Cylinders...)
	c.Lines = append([]scene.LineSegment(nil), s.Lines...)
	c.Picks = append([]scene.PickTarget(nil), s.Picks...)
	return &c
}

func pixelBytesAt(img *image.RGBA, idx int) []byte {
	o := (idx/img.Bounds().Dx())*img.Stride + (idx%img.Bounds().Dx())*4
	return img.Pix[o : o+4]
}

func assertPremultiplied(t *testing.T, img *image.RGBA) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r > a || g > a || b > a {
			t.Fatalf("non-premultiplied pixel at byte %d: [%d %d %d %d]", i, r, g, b, a)
		}
	}
}

func TestSelectionHighlightTargetsOnlyAndPreservesAlphaDepthAndPick(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	const w, h = 140, 120
	bg := [4]float32{0.12, 0.24, 0.36, 0.35}
	opts := Options{Scale: 1, Background: bg, Workers: 3}
	base := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{-2.8, 1.8, -10}, Radius: 1.0, Color: scene.Color{0.2, 0.55, 0.9, 0.62}, PickID: 1},
		},
		Cylinders: []scene.Cylinder{
			{Start: scene.Vec3{0.8, 1.8, -10}, End: scene.Vec3{3.4, 0.9, -10}, Radius: 0.38, ColorA: scene.Color{0.9, 0.25, 0.2, 0.72}, ColorB: scene.Color{0.2, 0.8, 0.35, 0.72}, PickID: 2},
		},
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{-3.2, -2.1, -10}, End: scene.Vec3{3.2, -1.5, -10}, Color: scene.Color{0.3, 0.7, 0.95, 0.58}, WidthPx: 5, PickID: 3},
		},
		Picks: []scene.PickTarget{
			{},
			{Kind: scene.PickAtom},
			{Kind: scene.PickBond},
			{Kind: scene.PickBond},
		},
	}
	wantBg := packColor(scene.Color(bg), 1)
	baseFrame := renderSelectionTestFrame(t, base, cam, opts)
	assertPremultiplied(t, baseFrame.img)

	cases := []struct {
		name    string
		pickID  uint32
		isolate func() *scene.Scene
	}{
		{
			name:   "sphere",
			pickID: 1,
			isolate: func() *scene.Scene {
				s := cloneSelectionTestScene(base)
				s.Cylinders = nil
				s.Lines = nil
				return s
			},
		},
		{
			name:   "cylinder",
			pickID: 2,
			isolate: func() *scene.Scene {
				s := cloneSelectionTestScene(base)
				s.Spheres = nil
				s.Lines = nil
				return s
			},
		},
		{
			name:   "line",
			pickID: 3,
			isolate: func() *scene.Scene {
				s := cloneSelectionTestScene(base)
				s.Spheres = nil
				s.Cylinders = nil
				return s
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			selectedScene := cloneSelectionTestScene(base)
			switch tc.name {
			case "sphere":
				selectedScene.Spheres[0].Flags |= scene.FlagSelected
			case "cylinder":
				selectedScene.Cylinders[0].Flags |= scene.FlagSelected
			case "line":
				selectedScene.Lines[0].Flags |= scene.FlagSelected
			}
			selFrame := renderSelectionTestFrame(t, selectedScene, cam, opts)
			isoFrame := renderSelectionTestFrame(t, tc.isolate(), cam, opts)
			assertPremultiplied(t, selFrame.img)

			diffCount, footprintCount, goldCount := 0, 0, 0
			for idx := 0; idx < w*h; idx++ {
				bp := pixelBytesAt(baseFrame.img, idx)
				sp := pixelBytesAt(selFrame.img, idx)
				if bp[3] != sp[3] {
					t.Fatalf("pixel %d alpha changed: %v -> %v", idx, bp, sp)
				}
				if baseFrame.depth[idx] != selFrame.depth[idx] {
					t.Fatalf("pixel %d depth changed: %v -> %v", idx, baseFrame.depth[idx], selFrame.depth[idx])
				}
				targetPixel := !math.IsInf(float64(isoFrame.depth[idx]), 1) && baseFrame.depth[idx] == isoFrame.depth[idx]
				if targetPixel {
					footprintCount++
				}
				if !bytes.Equal(bp, sp) {
					if !targetPixel {
						t.Fatalf("non-target pixel %d changed: %v -> %v", idx, bp, sp)
					}
					diffCount++
					if sp[0] > sp[1] && sp[1] > sp[2] && int(sp[0])-int(sp[2]) > 30 {
						goldCount++
					}
				} else if math.IsInf(float64(baseFrame.depth[idx]), 1) && !bytes.Equal(bp, []byte{wantBg.r, wantBg.g, wantBg.b, wantBg.a}) {
					t.Fatalf("background pixel %d = %v, want %v", idx, bp, wantBg)
				}

				x, y := idx%w, idx/w
				beforePick, beforeFound, err := baseFrame.renderer.Pick(context.Background(), base, cam, w, h, x, y, opts)
				if err != nil {
					t.Fatalf("baseline Pick: %v", err)
				}
				afterPick, afterFound, err := selFrame.renderer.Pick(context.Background(), selectedScene, cam, w, h, x, y, opts)
				if err != nil {
					t.Fatalf("selected Pick: %v", err)
				}
				if beforeFound != afterFound || beforePick != afterPick {
					t.Fatalf("Pick(%d,%d) changed: (%+v,%v) -> (%+v,%v)", x, y, beforePick, beforeFound, afterPick, afterFound)
				}
			}
			if footprintCount < 20 || diffCount != footprintCount || goldCount < 5 {
				t.Fatalf("highlight coverage mismatch: footprint=%d diff=%d gold=%d", footprintCount, diffCount, goldCount)
			}
		})
	}
}

func TestSelectionHighlightOcclusion(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	const w, h = 140, 120
	occluder := scene.Sphere{
		Center: scene.Vec3{-0.6, 0.1, -8}, Radius: 1.25,
		Color: scene.Color{0.85, 0.2, 0.3, 1}, PickID: 2,
	}
	cases := []struct {
		name string
		make func() (*scene.Scene, func(*scene.Scene))
	}{
		{
			name: "sphere",
			make: func() (*scene.Scene, func(*scene.Scene)) {
				target := scene.Sphere{Center: scene.Vec3{0.5, 0, -12}, Radius: 1.7, Color: scene.Color{0.2, 0.6, 0.9, 1}, PickID: 1}
				return &scene.Scene{Spheres: []scene.Sphere{target, occluder}}, func(s *scene.Scene) { s.Spheres[0].Flags |= scene.FlagSelected }
			},
		},
		{
			name: "cylinder",
			make: func() (*scene.Scene, func(*scene.Scene)) {
				target := scene.Cylinder{Start: scene.Vec3{-2.4, 0, -12}, End: scene.Vec3{2.4, 0.2, -12}, Radius: 0.38, ColorA: scene.Color{0.9, 0.3, 0.2, 1}, ColorB: scene.Color{0.2, 0.4, 0.95, 1}, PickID: 1}
				return &scene.Scene{Cylinders: []scene.Cylinder{target}, Spheres: []scene.Sphere{occluder}}, func(s *scene.Scene) { s.Cylinders[0].Flags |= scene.FlagSelected }
			},
		},
		{
			name: "line",
			make: func() (*scene.Scene, func(*scene.Scene)) {
				target := scene.LineSegment{Start: scene.Vec3{-2.8, 0, -12}, End: scene.Vec3{2.8, 0, -12}, Color: scene.Color{0.3, 0.8, 0.9, 1}, WidthPx: 4, PickID: 1}
				return &scene.Scene{Lines: []scene.LineSegment{target}, Spheres: []scene.Sphere{occluder}}, func(s *scene.Scene) { s.Lines[0].Flags |= scene.FlagSelected }
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			base, selectTarget := tc.make()
			base.Picks = []scene.PickTarget{{}, {Kind: scene.PickAtom}, {Kind: scene.PickAtom}}
			sel := cloneSelectionTestScene(base)
			selectTarget(sel)

			targetOnly := &scene.Scene{Picks: base.Picks}
			switch tc.name {
			case "sphere":
				targetOnly.Spheres = []scene.Sphere{base.Spheres[0]}
			case "cylinder":
				targetOnly.Cylinders = []scene.Cylinder{base.Cylinders[0]}
			case "line":
				targetOnly.Lines = []scene.LineSegment{base.Lines[0]}
			}
			occluderOnly := &scene.Scene{Spheres: []scene.Sphere{occluder}, Picks: base.Picks}
			opts := Options{Scale: 1, Background: [4]float32{0.05, 0.06, 0.08, 1}, Workers: 2}
			baseFrame := renderSelectionTestFrame(t, base, cam, opts)
			selFrame := renderSelectionTestFrame(t, sel, cam, opts)
			targetFrame := renderSelectionTestFrame(t, targetOnly, cam, opts)
			occluderFrame := renderSelectionTestFrame(t, occluderOnly, cam, opts)

			diffCount, occludedTargetPixels := 0, 0
			for idx := 0; idx < w*h; idx++ {
				td, od := targetFrame.depth[idx], occluderFrame.depth[idx]
				targetVisible := !math.IsInf(float64(td), 1) && (math.IsInf(float64(od), 1) || td < od)
				if !math.IsInf(float64(td), 1) && !targetVisible {
					occludedTargetPixels++
				}
				bp, sp := pixelBytesAt(baseFrame.img, idx), pixelBytesAt(selFrame.img, idx)
				if !targetVisible && !bytes.Equal(bp, sp) {
					t.Fatalf("occluded/back pixel %d changed: %v -> %v (target depth %v, occluder depth %v)", idx, bp, sp, td, od)
				}
				if baseFrame.depth[idx] != selFrame.depth[idx] {
					t.Fatalf("pixel %d depth changed under occlusion", idx)
				}
				if !bytes.Equal(bp, sp) {
					diffCount++
				}
			}
			if occludedTargetPixels < 20 || diffCount < 10 {
				t.Fatalf("scene does not exercise partial occlusion: occluded=%d diff=%d", occludedTargetPixels, diffCount)
			}

			basis, err := newViewBasis(cam, w, h)
			if err != nil {
				t.Fatal(err)
			}
			ox, oy, _ := basis.project(toVec3(occluder.Center), w, h)
			px, py := int(ox), int(oy)
			beforePick, beforeFound, err := baseFrame.renderer.Pick(context.Background(), base, cam, w, h, px, py, opts)
			if err != nil {
				t.Fatal(err)
			}
			afterPick, afterFound, err := selFrame.renderer.Pick(context.Background(), sel, cam, w, h, px, py, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !beforeFound || beforePick.PickID != 2 || beforeFound != afterFound || beforePick != afterPick {
				t.Fatalf("occluder Pick changed: (%+v,%v) -> (%+v,%v)", beforePick, beforeFound, afterPick, afterFound)
			}
		})
	}

	t.Run("fully_occluded", func(t *testing.T) {
		t.Parallel()
		front := scene.Sphere{Center: scene.Vec3{0, 0, -8}, Radius: 2, Color: scene.Color{0.9, 0.2, 0.3, 1}, PickID: 2}
		back := scene.Sphere{Center: scene.Vec3{0.2, -0.1, -12}, Radius: 0.5, Color: scene.Color{0.2, 0.8, 0.4, 1}, PickID: 1, Flags: scene.FlagSelected}
		unselected := back
		unselected.Flags = 0
		s1 := &scene.Scene{Spheres: []scene.Sphere{back, front}}
		s2 := &scene.Scene{Spheres: []scene.Sphere{unselected, front}}
		opts := Options{Scale: 1, Background: [4]float32{0.1, 0.1, 0.1, 1}, Workers: 1}
		f1 := renderSelectionTestFrame(t, s1, cam, opts)
		f2 := renderSelectionTestFrame(t, s2, cam, opts)
		if !bytes.Equal(f1.img.Pix, f2.img.Pix) {
			t.Fatal("fully occluded selected sphere changed rendered pixels")
		}
	})
}

func TestSelectionTwoColorCylinderAndHiddenSemantics(t *testing.T) {
	t.Parallel()
	cam := simpleCamera()
	bg := [4]float32{0.08, 0.1, 0.14, 0.42}
	cy := scene.Cylinder{
		Start: scene.Vec3{-2, 0, -10}, End: scene.Vec3{2, 0, -10}, Radius: 0.75,
		ColorA: scene.Color{0.95, 0.12, 0.25, 0.55}, ColorB: scene.Color{0.12, 0.3, 0.95, 0.55},
	}
	s1 := &scene.Scene{Cylinders: []scene.Cylinder{cy}}
	cy.Flags |= scene.FlagSelected
	s2 := &scene.Scene{Cylinders: []scene.Cylinder{cy}}
	f1 := renderSelectionTestFrame(t, s1, cam, Options{Background: bg, Workers: 1})
	f2 := renderSelectionTestFrame(t, s2, cam, Options{Background: bg, Workers: 1})
	assertPremultiplied(t, f2.img)
	for i := 3; i < len(f1.img.Pix); i += 4 {
		if f1.img.Pix[i] != f2.img.Pix[i] {
			t.Fatalf("cylinder alpha changed at byte %d", i)
		}
	}
	basis, err := newViewBasis(cam, 140, 120)
	if err != nil {
		t.Fatal(err)
	}
	ax, ay, _ := basis.project(vec3{-1, 0, -10}, 140, 120)
	bx, by, _ := basis.project(vec3{1, 0, -10}, 140, 120)
	pa := pixelBytesAt(f2.img, int(ay)*140+int(ax))
	pb := pixelBytesAt(f2.img, int(by)*140+int(bx))
	if pa[0] <= pa[2]+20 || pb[2] <= pb[0]+20 {
		t.Fatalf("selected cylinder lost ColorA/ColorB identity: A=%v B=%v", pa, pb)
	}

	hiddenScene := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{-2, 1, -10}, Radius: 1, Color: scene.Color{1, 0, 0, 1}, Flags: scene.FlagHidden | scene.FlagSelected, PickID: 1},
		},
		Cylinders: []scene.Cylinder{
			{Start: scene.Vec3{0, 0, -10}, End: scene.Vec3{2, 1, -10}, Radius: 0.5, ColorA: scene.Color{0, 1, 0, 1}, ColorB: scene.Color{0, 1, 0, 1}, Flags: scene.FlagHidden | scene.FlagSelected, PickID: 2},
		},
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{-2, -2, -10}, End: scene.Vec3{2, -2, -10}, Color: scene.Color{0, 0, 1, 1}, WidthPx: 4, Flags: scene.FlagHidden | scene.FlagSelected, PickID: 3},
		},
		Picks: make([]scene.PickTarget, 4),
	}
	opts := Options{Background: bg, Workers: 2}
	hiddenFrame := renderSelectionTestFrame(t, hiddenScene, cam, opts)
	emptyFrame := renderSelectionTestFrame(t, &scene.Scene{}, cam, opts)
	if !bytes.Equal(hiddenFrame.img.Pix, emptyFrame.img.Pix) {
		t.Fatal("FlagHidden|FlagSelected primitives affected rendering")
	}
	for y := 0; y < 120; y++ {
		for x := 0; x < 140; x++ {
			if _, found, err := hiddenFrame.renderer.Pick(context.Background(), hiddenScene, cam, 140, 120, x, y, opts); err != nil || found {
				t.Fatalf("hidden selected primitive picked at (%d,%d): found=%v err=%v", x, y, found, err)
			}
		}
	}
}

func TestSelectionHighlightParallelAndScaleDeterminism(t *testing.T) {
	t.Parallel()
	s, cam := complexTestScene()
	s.Spheres[0].Flags |= scene.FlagSelected
	s.Spheres[2].Flags |= scene.FlagSelected
	s.Cylinders[0].Flags |= scene.FlagSelected
	s.Cylinders[1].Flags |= scene.FlagSelected
	s.Lines[0].Flags |= scene.FlagSelected
	s.Lines[1].Flags |= scene.FlagSelected

	r := NewRenderer()
	a := image.NewRGBA(image.Rect(0, 0, 101, 77))
	b := image.NewRGBA(image.Rect(0, 0, 101, 77))
	if err := r.Render(context.Background(), a, s, cam, Options{Scale: 0.5, Workers: 1, Background: [4]float32{0.1, 0.2, 0.3, 0.5}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Render(context.Background(), b, s, cam, Options{Scale: 0.5, Workers: 4, Background: [4]float32{0.1, 0.2, 0.3, 0.5}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("selected render differs between serial and parallel execution at Scale 0.5")
	}
	assertPremultiplied(t, a)
}
