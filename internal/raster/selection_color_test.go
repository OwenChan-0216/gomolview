package raster

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func TestSelectionColorTableAndOptions(t *testing.T) {
	if got := makeSelectionColorTable(pixel{r: 255, g: 199, b: 41}); got != selectionGoldTable {
		t.Fatal("default selection table differs from selectionGoldTable")
	}
	for _, bad := range [][4]float32{
		{-0.1, 0, 0, 1},
		{0, 1.1, 0, 1},
		{float32(math.NaN()), 0, 0, 1},
		{0, float32(math.Inf(1)), 0, 1},
	} {
		if _, err := (Options{SelectionColor: bad}).normalize(); !errors.Is(err, ErrInvalidOptions) {
			t.Fatalf("SelectionColor %v: got %v, want ErrInvalidOptions", bad, err)
		}
	}
}

func TestRenderCustomSelectionColorPixels(t *testing.T) {
	sp := &scene.Scene{
		Spheres: []scene.Sphere{{
			Center: scene.Vec3{0, 0, 0},
			Radius: 1.5,
			Color:  scene.Color{0.8, 0.2, 0.2, 1},
			Flags:  scene.FlagSelected,
			PickID: 1,
		}},
		Picks: []scene.PickTarget{{Kind: scene.PickNone}, {Kind: scene.PickAtom}},
	}
	cam := Camera{
		Eye:         scene.Vec3{0, 0, 10},
		Target:      scene.Vec3{0, 0, 0},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 6,
		Near:        1,
		Far:         20,
	}
	render := func(sel [4]float32) (*image.RGBA, pixel) {
		t.Helper()
		dst := image.NewRGBA(image.Rect(0, 0, 120, 100))
		opts := Options{Scale: 1, Background: [4]float32{0, 0, 0, 1}, SelectionColor: sel, Workers: 3}
		r := NewRenderer()
		if err := r.Render(context.Background(), dst, sp, cam, opts); err != nil {
			t.Fatal(err)
		}
		cx, cy := 60, 50
		off := dst.PixOffset(cx, cy)
		return dst, pixel{r: dst.Pix[off], g: dst.Pix[off+1], b: dst.Pix[off+2], a: dst.Pix[off+3]}
	}

	goldImg, goldCenter := render([4]float32{})
	goldExplicitImg, goldExplicitCenter := render([4]float32{1, 199.0 / 255.0, 41.0 / 255.0, 1})
	if !bytes.Equal(goldImg.Pix, goldExplicitImg.Pix) {
		t.Fatalf("explicit default gold differs from zero fallback: %v vs %v", goldCenter, goldExplicitCenter)
	}

	cyanImg, cyanCenter := render([4]float32{0, 1, 1, 1})
	if bytes.Equal(goldImg.Pix, cyanImg.Pix) {
		t.Fatal("cyan selection color produced identical frame")
	}
	if cyanCenter.r >= goldCenter.r || cyanCenter.g <= goldCenter.g || cyanCenter.b <= goldCenter.b {
		t.Fatalf("custom cyan center pixel = %+v, want less red and more green/blue than gold %+v", cyanCenter, goldCenter)
	}
	// Background corner alpha and color stay intact.
	if cyanImg.Pix[0] != 0 || cyanImg.Pix[3] != 255 {
		t.Fatalf("unexpected background pixel: %v", cyanImg.Pix[:4])
	}

	for _, opts := range []Options{
		{Scale: 1, Background: [4]float32{0, 0, 0, 1}, SelectionColor: [4]float32{0, 1, 1, 1}},
		{Scale: 1, Background: [4]float32{0, 0, 0, 1}},
	} {
		dst := image.NewRGBA(image.Rect(0, 0, 120, 100))
		if err := NewRenderer().Render(context.Background(), dst, sp, cam, opts); err != nil {
			t.Fatal(err)
		}
		hit, found, err := NewRenderer().Pick(context.Background(), sp, cam, 120, 100, 60, 50, opts)
		if err != nil || !found || hit.Target.Kind != scene.PickAtom {
			t.Fatalf("pick with SelectionColor failed: found=%v err=%v", found, err)
		}
	}
}
