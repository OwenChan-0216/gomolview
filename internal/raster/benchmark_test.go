package raster

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"sync/atomic"
	"testing"
	"time"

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
		w, h    int
		name    string
		scale   float32
		workers int
	}{
		{1280, 720, "1280x720_scale1_workers1", 1, 1},
		{1280, 720, "1280x720_scale1_workers_auto", 1, 0},
		{1280, 720, "1280x720_scale0.5_workers_auto", 0.5, 0},
	}
	for _, dims := range [][2]int{{1920, 1080}, {3840, 2160}} {
		for _, scale := range []float32{1, 0.75, 0.5, 0.35} {
			w, h := dims[0], dims[1]
			cases = append(cases, struct {
				w, h    int
				name    string
				scale   float32
				workers int
			}{w, h, fmt.Sprintf("%dx%d_scale%g_workers_auto", w, h, scale), scale, 0})
		}
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			w, h := tc.w, tc.h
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
			reportPixelCounts(b, w, h, tc.scale)
			for i := 0; i < b.N; i++ {
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatalf("Render: %v", err)
				}
			}
		})
	}
}

func BenchmarkRenderSelection(b *testing.B) {
	s, cam := makeBenchmarkScene()
	const w, h = 1920, 1080
	for _, tc := range []struct {
		name   string
		stride int
	}{
		{"unselected", 0},
		{"partial", 7},
		{"all_selected", 1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			sc := *s
			sc.Spheres = append([]scene.Sphere(nil), s.Spheres...)
			sc.Cylinders = append([]scene.Cylinder(nil), s.Cylinders...)
			sc.Lines = append([]scene.LineSegment(nil), s.Lines...)
			selectedCount := 0
			if tc.stride > 0 {
				for i := range sc.Spheres {
					if i%tc.stride == 0 {
						sc.Spheres[i].Flags |= scene.FlagSelected
						selectedCount++
					}
				}
				for i := range sc.Cylinders {
					if i%tc.stride == 0 {
						sc.Cylinders[i].Flags |= scene.FlagSelected
						selectedCount++
					}
				}
				for i := range sc.Lines {
					if i%tc.stride == 0 {
						sc.Lines[i].Flags |= scene.FlagSelected
						selectedCount++
					}
				}
			}
			dst := image.NewRGBA(image.Rect(0, 0, w, h))
			r := NewRenderer()
			opts := Options{Scale: 1, Background: [4]float32{0.03, 0.04, 0.06, 1}, Workers: 1}
			ctx := context.Background()
			if err := r.Render(ctx, dst, &sc, cam, opts); err != nil {
				b.Fatalf("warm-up Render: %v", err)
			}
			b.SetBytes(int64(w * h * 4))
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(selectedCount), "selected-primitives")
			reportPixelCounts(b, w, h, opts.Scale)
			for i := 0; i < b.N; i++ {
				if err := r.Render(ctx, dst, &sc, cam, opts); err != nil {
					b.Fatalf("Render: %v", err)
				}
			}
		})
	}
}

func BenchmarkInteractivePixelBudget(b *testing.B) {
	s, cam := makeBenchmarkScene()
	ctx := context.Background()
	for _, dims := range [][2]int{{1920, 1080}, {3840, 2160}} {
		for _, budgetMP := range []float64{0.5, 1, 1.5} {
			w, h := dims[0], dims[1]
			scale := float32(math.Sqrt(budgetMP * 1e6 / float64(w*h)))
			b.Run(fmt.Sprintf("%dx%d_budget%gMP", w, h, budgetMP), func(b *testing.B) {
				dst := image.NewRGBA(image.Rect(0, 0, w, h))
				r := NewRenderer()
				opts := Options{Scale: scale, Background: [4]float32{0.03, 0.04, 0.06, 1}}
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatalf("warm-up Render: %v", err)
				}
				b.SetBytes(int64(w * h * 4))
				b.ReportAllocs()
				b.ResetTimer()
				reportPixelCounts(b, w, h, scale)
				for i := 0; i < b.N; i++ {
					if err := r.Render(ctx, dst, s, cam, opts); err != nil {
						b.Fatalf("Render: %v", err)
					}
				}
			})
		}
	}
}

func BenchmarkRenderCancel(b *testing.B) {
	s, cam := makeBenchmarkScene()
	for _, tc := range []struct {
		w, h  int
		scale float32
	}{
		{1920, 1080, 0.5},
		{3840, 2160, 0.35},
		{3840, 2160, 1},
	} {
		b.Run(fmt.Sprintf("pre_canceled/%dx%d_scale%g", tc.w, tc.h, tc.scale), func(b *testing.B) {
			dst := image.NewRGBA(image.Rect(0, 0, tc.w, tc.h))
			r := NewRenderer()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			opts := Options{Scale: tc.scale}
			b.ReportAllocs()
			b.ResetTimer()
			reportPixelCounts(b, tc.w, tc.h, tc.scale)
			for i := 0; i < b.N; i++ {
				if err := r.Render(ctx, dst, s, cam, opts); !errors.Is(err, context.Canceled) {
					b.Fatalf("Render error = %v, want context.Canceled", err)
				}
			}
		})
		b.Run(fmt.Sprintf("in_flight/%dx%d_scale%g", tc.w, tc.h, tc.scale), func(b *testing.B) {
			dst := image.NewRGBA(image.Rect(0, 0, tc.w, tc.h))
			r := NewRenderer()
			opts := Options{Scale: tc.scale}
			ctx := context.Background()
			var start time.Time
			durations := make([]time.Duration, 5)
			for i := range durations {
				start := time.Now()
				if err := r.Render(ctx, dst, s, cam, opts); err != nil {
					b.Fatal(err)
				}
				durations[i] = time.Since(start)
			}
			slices.Sort(durations)
			delay := durations[len(durations)/2] / 2
			if delay < 200*time.Microsecond {
				delay = 200 * time.Microsecond
			}
			b.ReportAllocs()
			var canceledAt atomic.Int64
			var cancelToReturnNs int64
			b.ResetTimer()
			reportPixelCounts(b, tc.w, tc.h, tc.scale)
			b.ReportMetric(float64(delay)/float64(time.Millisecond), "cancel-delay-ms")
			for i := 0; i < b.N; i++ {
				runCtx, cancel := context.WithCancel(ctx)
				timer := time.AfterFunc(delay, func() {
					canceledAt.Store(time.Now().UnixNano())
					cancel()
				})
				start = time.Now()
				err := r.Render(runCtx, dst, s, cam, opts)
				elapsed := time.Since(start)
				timer.Stop()
				cancel()
				if !errors.Is(err, context.Canceled) {
					b.Fatalf("Render error = %v, want context.Canceled (elapsed %v, delay %v)", err, elapsed, delay)
				}
				cancelToReturnNs += time.Now().UnixNano() - canceledAt.Load()
			}
			b.StopTimer()
			b.ReportMetric(float64(cancelToReturnNs)/float64(b.N), "cancel-return-ns")
		})
	}
}

func reportPixelCounts(b *testing.B, w, h int, scale float32) {
	b.Helper()
	iw := max(1, int(math.Round(float64(w)*float64(scale))))
	ih := max(1, int(math.Round(float64(h)*float64(scale))))
	b.ReportMetric(float64(w*h)/1e6, "physical-MP")
	b.ReportMetric(float64(iw*ih)/1e6, "internal-MP")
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
