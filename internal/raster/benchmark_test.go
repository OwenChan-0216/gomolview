package raster

import (
	"context"
	"image"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func makeBenchmarkScene() (*scene.Scene, Camera) {
	const (
		nx          = 25
		ny          = 12
		nz          = 5
		sphereCount = nx * ny * nz
		lineCount   = 240
		spacing     = 2.3
	)
	var state uint64 = 0x9e3779b97f4a7c15
	rnd := func() float64 {
		state = state*6364136223846793005 + 1442695040888963407
		return float64((state>>11)&((1<<53)-1)) / float64(1<<53)
	}
	palette := [][4]float32{
		{0.75, 0.22, 0.2, 1}, {0.25, 0.55, 0.9, 1}, {0.3, 0.78, 0.4, 1},
		{0.88, 0.76, 0.2, 1}, {0.65, 0.35, 0.85, 1},
	}
	s := &scene.Scene{Spheres: make([]scene.Sphere, sphereCount)}
	latticeIndex := func(gx, gy, gz int) int { return gx + nx*(gy+ny*gz) }
	for gz := 0; gz < nz; gz++ {
		for gy := 0; gy < ny; gy++ {
			for gx := 0; gx < nx; gx++ {
				i := latticeIndex(gx, gy, gz)
				col := palette[i%len(palette)]
				s.Spheres[i] = scene.Sphere{
					Center: scene.Vec3{
						float32((float64(gx)-(nx-1)/2.0)*spacing + (rnd()-0.5)*0.2),
						float32((float64(gy)-(ny-1)/2.0)*spacing + (rnd()-0.5)*0.2),
						float32((float64(gz)-(nz-1)/2.0)*spacing + (rnd()-0.5)*0.2),
					},
					Radius: float32(0.55 + rnd()*0.45),
					Color:  scene.Color(col),
					PickID: uint32(i + 1),
				}
			}
		}
	}
	cylinders := make([]scene.Cylinder, 0, (nx-1)*ny*nz+nx*(ny-1)*nz)
	addBond := func(aIdx, bIdx int) {
		ca := palette[aIdx%len(palette)]
		cb := palette[bIdx%len(palette)]
		id := uint32(sphereCount + len(cylinders) + 1)
		cylinders = append(cylinders, scene.Cylinder{
			Start: s.Spheres[aIdx].Center, End: s.Spheres[bIdx].Center,
			Radius: 0.16, ColorA: scene.Color(ca), ColorB: scene.Color(cb), PickID: id,
		})
	}
	for gz := 0; gz < nz; gz++ {
		for gy := 0; gy < ny; gy++ {
			for gx := 0; gx < nx; gx++ {
				if gx+1 < nx {
					addBond(latticeIndex(gx, gy, gz), latticeIndex(gx+1, gy, gz))
				}
				if gy+1 < ny {
					addBond(latticeIndex(gx, gy, gz), latticeIndex(gx, gy+1, gz))
				}
			}
		}
	}
	s.Cylinders = cylinders
	s.Lines = make([]scene.LineSegment, lineCount)
	s.Picks = make([]scene.PickTarget, sphereCount+len(cylinders)+1)
	for i := 0; i < lineCount; i++ {
		z := float32(rnd()*20 - 10)
		s.Lines[i] = scene.LineSegment{
			Start:   scene.Vec3{-31, float32(rnd()*30 - 15), z},
			End:     scene.Vec3{31, float32(rnd()*30 - 15), z},
			Color:   scene.Color{0.8, 0.85, 0.9, 1},
			WidthPx: float32(1 + rnd()*2),
		}
	}
	for i := 1; i < len(s.Picks); i++ {
		s.Picks[i].Kind = scene.PickAtom
	}
	cam := Camera{
		Eye:         scene.Vec3{0, 0, 40},
		Target:      scene.Vec3{0, 0, 0},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 34,
		Near:        5,
		Far:         90,
	}
	return s, cam
}

func BenchmarkRender(b *testing.B) {
	s, cam := makeBenchmarkScene()
	cases := []struct {
		name    string
		scale   float32
		workers int
	}{
		{"1280x720_scale1_workers1", 1, 1},
		{"1280x720_scale1_workers_auto", 1, 0},
		{"1280x720_scale0.5_workers_auto", 0.5, 0},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			const w, h = 1280, 720
			dst := image.NewRGBA(image.Rect(0, 0, w, h))
			r := NewRenderer()
			opts := Options{Scale: tc.scale, Background: [4]float32{0.03, 0.04, 0.06, 1}, Workers: tc.workers}
			ctx := context.Background()
			if err := r.Render(ctx, dst, s, cam, opts); err != nil {
				b.Fatalf("warm-up Render: %v", err)
			}
			b.SetBytes(int64(w * h * 4))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatalf("Render: %v", err)
				}
			}
		})
	}
}

func BenchmarkPick(b *testing.B) {
	s, cam := makeBenchmarkScene()
	const w, h = 1280, 720
	r := NewRenderer()
	points := make([][2]int, 4096)
	for i := range points {
		points[i] = [2]int{(i * 37) % w, (i * 91) % h}
	}
	ctx := context.Background()
	opts := Options{Scale: 1}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := points[i&4095]
		if _, _, err := r.Pick(ctx, s, cam, w, h, p[0], p[1], opts); err != nil {
			b.Fatalf("Pick: %v", err)
		}
	}
}
