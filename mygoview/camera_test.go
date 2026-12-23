package mygoview

import (
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/viewer"
)

func TestOrbitCameraPreservesDistanceAndUpOrthogonality(t *testing.T) {
	cam := viewer.Camera{
		Projection:  viewer.ProjectionOrthographic,
		Eye:         viewer.Vec3{3, 4, 8},
		Target:      viewer.Vec3{1, 1, 1},
		Up:          viewer.Vec3{0, 1, 0},
		OrthoHeight: 12,
	}
	d0 := camDist(cam)
	cam = orbitCamera(cam, 500, 1800) // pitch well past the poles
	d1 := camDist(cam)
	if math.Abs(d1-d0) > 1e-4 {
		t.Fatalf("orbit distance = %v, want %v", d1, d0)
	}
	offset := toF64(cam.Eye).sub(toF64(cam.Target)).norm()
	up := toF64(cam.Up)
	if math.Abs(up.length()-1) > 1e-5 {
		t.Fatalf("Up is not unit length: %v", up)
	}
	if math.Abs(up.dot(offset)) > 1e-5 {
		t.Fatalf("Up not perpendicular to view direction: dot=%v", up.dot(offset))
	}
	if orbitCamera(cam, 0, 0) != cam {
		t.Fatal("zero orbit delta should leave camera unchanged")
	}
}

func TestPanAndZoomCamerasOrthographicAndPerspective(t *testing.T) {
	ortho := viewer.Camera{
		Projection:  viewer.ProjectionOrthographic,
		Eye:         viewer.Vec3{0, 0, 10},
		Target:      viewer.Vec3{0, 0, 0},
		Up:          viewer.Vec3{0, 1, 0},
		OrthoHeight: 20,
	}
	// box height 200 DIPs -> 0.1 Angstrom per DIP; right=+X, up=+Y.
	panned := panCamera(ortho, 50, 20, 200)
	if math.Abs(float64(panned.Target[0]-(-5))) > 1e-5 || math.Abs(float64(panned.Target[1]-2)) > 1e-5 {
		t.Fatalf("ortho pan target = %v, want (-5, 2, 0)", panned.Target)
	}
	if panned.Eye[0] != panned.Target[0]+ortho.Eye[0] {
		t.Fatalf("ortho pan Eye-Target offset changed: %v vs %v", panned.Eye, ortho.Eye)
	}
	if panCamera(ortho, 10, 10, 0) != ortho {
		t.Fatal("pan with zero box height should be a no-op")
	}

	zIn := zoomCamera(ortho, -100)
	if zIn.OrthoHeight >= ortho.OrthoHeight || zIn.Eye != ortho.Eye {
		t.Fatalf("ortho zoom in changed wrong fields: %+v", zIn)
	}
	zMin := ortho
	for range 20 {
		zMin = zoomCamera(zMin, -10000)
	}
	if zMin.OrthoHeight < minZoomSpan || zMin.OrthoHeight > minZoomSpan*1.01 {
		t.Fatalf("ortho zoom minimum clamp failed: %v", zMin.OrthoHeight)
	}

	persp := viewer.Camera{
		Projection: viewer.ProjectionPerspective,
		Eye:        viewer.Vec3{0, 0, 10},
		Target:     viewer.Vec3{0, 0, 0},
		Up:         viewer.Vec3{0, 1, 0},
		FovY:       float32(math.Pi / 3),
	}
	panP := panCamera(persp, 20, 0, 200)
	wantSpan := 2 * 10 * math.Tan(math.Pi/6) * (20.0 / 200.0)
	if math.Abs(float64(panP.Target[0]+float32(wantSpan))) > 1e-4 {
		t.Fatalf("perspective pan Target.X = %v, want %v", panP.Target[0], -wantSpan)
	}
	zoomP := zoomCamera(persp, -100)
	if camDist(zoomP) >= camDist(persp) || zoomP.OrthoHeight != 0 {
		t.Fatalf("perspective zoom did not move Eye closer: %+v", zoomP)
	}
	// Degenerate Eye == Target zoom should produce a finite camera, never NaN.
	same := viewer.Camera{Projection: viewer.ProjectionPerspective, Eye: viewer.Vec3{0, 0, 0}, Target: viewer.Vec3{0, 0, 0}}
	if got := zoomCamera(same, -50); math.IsNaN(float64(got.Eye[0])) || math.IsNaN(float64(got.Eye[2])) {
		t.Fatalf("degenerate zoom produced NaN: %+v", got)
	}
	// Up parallel to forward falls back to a valid basis.
	edge := viewer.Camera{Eye: viewer.Vec3{0, 10, 0}, Target: viewer.Vec3{0, 0, 0}, Up: viewer.Vec3{0, 1, 0}, OrthoHeight: 5}
	if got := panCamera(edge, 10, 10, 100); math.IsNaN(float64(got.Target[0])) || got.Target == edge.Target {
		t.Fatalf("parallel Up fallback failed: %+v", got)
	}
}

func camDist(cam viewer.Camera) float64 {
	return toF64(cam.Eye).sub(toF64(cam.Target)).length()
}
