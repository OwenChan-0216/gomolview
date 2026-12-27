package viewer

import (
	"math"
	"testing"
)

func TestInterpolateCameraExactEndpointsAndMidpoint(t *testing.T) {
	from := Camera{
		Projection:  ProjectionOrthographic,
		Eye:         Vec3{10, 0, 20},
		Target:      Vec3{2, 3, 4},
		Up:          Vec3{0, 1, 0},
		OrthoHeight: 12,
		Near:        1,
		Far:         80,
	}
	to := Camera{
		Projection:  ProjectionOrthographic,
		Eye:         Vec3{-5, 8, 30},
		Target:      Vec3{-2, 1, 6},
		Up:          Vec3{0, 1, 0},
		OrthoHeight: 40,
		Near:        0.5,
		Far:         120,
	}
	if got := InterpolateCamera(from, to, 0); got != from {
		t.Fatalf("t=0 got %+v, want exact %+v", got, from)
	}
	if got := InterpolateCamera(from, to, 1); got != to {
		t.Fatalf("t=1 got %+v, want exact %+v", got, to)
	}
	if got := InterpolateCamera(from, to, math.NaN()); got != from {
		t.Fatalf("t=NaN got %+v, want from", got)
	}
	mid := InterpolateCamera(from, to, 0.5)
	assertFiniteCamera(t, mid)
	wantTarget := Vec3{0, 2, 5}
	if mid.Target != wantTarget {
		t.Fatalf("mid Target = %v, want %v", mid.Target, wantTarget)
	}
}

func TestInterpolateCameraShortestRotationAndOrthogonality(t *testing.T) {
	base := Camera{
		Projection:  ProjectionOrthographic,
		Eye:         Vec3{0, 0, 20},
		Target:      Vec3{},
		Up:          Vec3{0, 1, 0},
		OrthoHeight: 10,
		Near:        1,
		Far:         100,
	}
	// Rotate yaw by +120 deg and -120 deg (same quarter-turns can be ambiguous,
	// shortest slerp path must stay within 120 deg of both endpoints).
	for _, deg := range []float64{120, -120, 179, -179, 270, -270} {
		rad := deg * math.Pi / 180
		eye := Vec3{float32(20 * math.Sin(rad)), 0, float32(20 * math.Cos(rad))}
		to := base
		to.Eye = eye
		to.Up = Vec3{0, 1, 0}
		for _, step := range []float64{0.1, 0.25, 0.5, 0.75, 0.9} {
			got := InterpolateCamera(base, to, step)
			assertFiniteCamera(t, got)
			f := normF64(subF64(toF64(got.Target), toF64(got.Eye)))
			f0 := normF64(subF64(toF64(base.Target), toF64(base.Eye)))
			f1 := normF64(subF64(toF64(to.Target), toF64(to.Eye)))
			ang0 := math.Acos(min(max(dotF64(f, f0), -1), 1))
			ang1 := math.Acos(min(max(dotF64(f, f1), -1), 1))
			total := math.Acos(min(max(dotF64(f0, f1), -1), 1))
			if ang0 > math.Abs(rad)+1e-3 || ang1 > math.Abs(rad)+1e-3 || math.Abs(ang0+ang1-total) > 1e-3 {
				t.Fatalf("deg=%v step=%v not on shortest arc: ang0=%v ang1=%v total=%v", deg, step, ang0, ang1, total)
			}
			up := normF64(toF64(got.Up))
			if math.Abs(dotF64(up, f)) > 1e-5 {
				t.Fatalf("Up not orthogonal to forward: dot=%v cam=%+v", dotF64(up, f), got)
			}
		}
	}
}

func TestInterpolateCameraDegenerateAndExtremeInputs(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	cams := []Camera{
		{},
		{Projection: ProjectionPerspective, Eye: Vec3{1, 2, 3}, Target: Vec3{1, 2, 3}, Up: Vec3{0, 0, 0}},
		{Eye: Vec3{0, 0, 10}, Target: Vec3{}, Up: Vec3{0, 0, -1}, OrthoHeight: -5, Near: -1, Far: 0},
		{Eye: Vec3{nan, inf, -inf}, Target: Vec3{nan, 0, 0}, Up: Vec3{nan, inf, 0}, OrthoHeight: nan, FovY: inf, Near: nan, Far: inf},
		{Eye: Vec3{3e38, -3e38, 3e38}, Target: Vec3{-3e38, 3e38, -3e38}, Up: Vec3{1, 1e-30, 0}, OrthoHeight: 1e30, Near: 1e-30, Far: 1e35},
	}
	for i, a := range cams {
		for j, b := range cams {
			for _, frac := range []float64{0.01, 0.25, 0.5, 0.75, 0.99} {
				got := InterpolateCamera(a, b, frac)
				if got.OrthoHeight <= 0 || math.IsNaN(float64(got.OrthoHeight)) || math.IsInf(float64(got.OrthoHeight), 0) {
					t.Fatalf("pair (%d,%d) t=%v invalid OrthoHeight: %+v", i, j, frac, got)
				}
				assertFiniteCamera(t, got)
			}
		}
	}
}

func TestSessionCameraEndpointsMatchMutatingFit(t *testing.T) {
	s := newWaterSession(t)
	s.FitCamera()
	wantDefault := s.Snapshot().Camera
	if got := s.DefaultCamera(); got != wantDefault {
		t.Fatalf("DefaultCamera = %+v, want %v", got, wantDefault)
	}
	rev := s.Snapshot().Revision
	_ = s.DefaultCamera()
	_ = s.FittedCamera(640, 240)
	if s.Snapshot().Revision != rev {
		t.Fatal("read-only camera endpoints advanced revision")
	}
	custom := s.Snapshot().Camera
	custom.Eye = Vec3{9, 7, 25}
	custom.Target = Vec3{1, 2, 0}
	custom.Up = Vec3{0.1, 1, 0}
	s.SetCamera(custom)
	want := s.FittedCamera(640, 240)
	s.FitCameraToViewport(640, 240)
	if got := s.Snapshot().Camera; got != want {
		t.Fatalf("FittedCamera = %+v, FitCameraToViewport = %+v", want, got)
	}
}
