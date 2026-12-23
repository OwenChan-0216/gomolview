package raster

import (
	"context"
	"fmt"
	"image"
	"math"
	"testing"
)

func BenchmarkRenderStages(b *testing.B) {
	s, cam := makeBenchmarkScene()
	ctx := context.Background()
	for _, dims := range [][2]int{{1920, 1080}, {3840, 2160}} {
		for _, scale := range []float32{1, 0.5, 0.35} {
			name := fmt.Sprintf("%dx%d_scale%g", dims[0], dims[1], scale)
			b.Run(name+"/bands", func(b *testing.B) {
				w, h := dims[0], dims[1]
				dst := image.NewRGBA(image.Rect(0, 0, w, h))
				r := NewRenderer()
				opts := Options{Scale: scale, Background: [4]float32{0.03, 0.04, 0.06, 1}}
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatal(err)
				}
				norm, err := opts.normalize()
				if err != nil {
					b.Fatal(err)
				}
				basis, err := newViewBasis(cam, w, h)
				if err != nil {
					b.Fatal(err)
				}
				iw := max(1, int(math.Round(float64(w)*norm.scale)))
				ih := max(1, int(math.Round(float64(h)*norm.scale)))
				b.ReportAllocs()
				b.ResetTimer()
				reportPixelCounts(b, w, h, scale)
				for i := 0; i < b.N; i++ {
					if err := r.renderBands(ctx, s, basis, iw, ih, w, norm); err != nil {
						b.Fatalf("renderBands: %v", err)
					}
				}
			})
			b.Run(name+"/resolve", func(b *testing.B) {
				w, h := dims[0], dims[1]
				dst := image.NewRGBA(image.Rect(0, 0, w, h))
				r := NewRenderer()
				opts := Options{Scale: scale, Background: [4]float32{0.03, 0.04, 0.06, 1}}
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatal(err)
				}
				iw := max(1, int(math.Round(float64(w)*float64(scale))))
				ih := max(1, int(math.Round(float64(h)*float64(scale))))
				norm, err := opts.normalize()
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				reportPixelCounts(b, w, h, scale)
				for i := 0; i < b.N; i++ {
					if err := r.resolve(ctx, w, h, iw, ih, norm.workers); err != nil {
						b.Fatalf("resolve: %v", err)
					}
				}
			})
			b.Run(name+"/dst_copy", func(b *testing.B) {
				w, h := dims[0], dims[1]
				dst := image.NewRGBA(image.Rect(0, 0, w, h))
				r := NewRenderer()
				opts := Options{Scale: scale, Background: [4]float32{0.03, 0.04, 0.06, 1}}
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatal(err)
				}
				norm, err := opts.normalize()
				if err != nil {
					b.Fatal(err)
				}
				b.SetBytes(int64(w * h * 4))
				b.ReportAllocs()
				b.ResetTimer()
				reportPixelCounts(b, w, h, scale)
				for i := 0; i < b.N; i++ {
					if err := r.copyToDestination(ctx, dst, norm.workers); err != nil {
						b.Fatalf("copyToDestination: %v", err)
					}
				}
			})
		}
	}
}
