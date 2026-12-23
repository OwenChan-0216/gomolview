package raster

import (
	"errors"
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func vecClose(a, b vec3, tol float64) bool {
	return math.Abs(a[0]-b[0]) <= tol && math.Abs(a[1]-b[1]) <= tol && math.Abs(a[2]-b[2]) <= tol
}

func TestCameraBasisAndRays(t *testing.T) {
	t.Parallel()
	cam := Camera{
		Eye:         scene.Vec3{1, 2, 10},
		Target:      scene.Vec3{1, 2, -5},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 10,
		Near:        2,
		Far:         40,
	}
	basis, err := newViewBasis(cam, 200, 100)
	if err != nil {
		t.Fatalf("newViewBasis: %v", err)
	}
	if !vecClose(basis.forward, vec3{0, 0, -1}, 1e-12) ||
		!vecClose(basis.right, vec3{1, 0, 0}, 1e-12) ||
		!vecClose(basis.up, vec3{0, 1, 0}, 1e-12) {
		t.Fatalf("unexpected basis: right=%v up=%v forward=%v", basis.right, basis.up, basis.forward)
	}
	if math.Abs(basis.orthoW-20) > 1e-12 {
		t.Fatalf("orthoW = %v, want 20", basis.orthoW)
	}

	origin, dir := basis.ray(100, 50, 200, 100)
	if !vecClose(origin, vec3{1, 2, 10}, 1e-12) || !vecClose(dir, basis.forward, 1e-12) {
		t.Fatalf("center ray origin=%v dir=%v", origin, dir)
	}
	sx, sy, depth := basis.project(vec3{2, 2.5, -3}, 200, 100)
	if math.Abs(sx-110) > 1e-9 || math.Abs(sy-45) > 1e-9 || math.Abs(depth-13) > 1e-9 {
		t.Fatalf("project = (%v, %v, %v), want (110, 45, 13)", sx, sy, depth)
	}
	o2, _ := basis.ray(sx, sy, 200, 100)
	if math.Abs(o2[0]-2) > 1e-9 || math.Abs(o2[1]-2.5) > 1e-9 {
		t.Fatalf("ray at projected point has lateral origin %v, want (2, 2.5)", o2[:2])
	}
}

func TestCameraValidation(t *testing.T) {
	t.Parallel()
	valid := Camera{
		Eye:         scene.Vec3{0, 0, 0},
		Target:      scene.Vec3{0, 0, -1},
		Up:          scene.Vec3{0, 1, 0},
		OrthoHeight: 10,
		Near:        1,
		Far:         20,
	}
	cases := []struct {
		name string
		mut  func(*Camera)
	}{
		{"same eye and target", func(c *Camera) { c.Target = c.Eye }},
		{"collinear up", func(c *Camera) { c.Up = scene.Vec3{0, 0, 1} }},
		{"zero ortho height", func(c *Camera) { c.OrthoHeight = 0 }},
		{"negative ortho height", func(c *Camera) { c.OrthoHeight = -1 }},
		{"zero near", func(c *Camera) { c.Near = 0 }},
		{"near equals far", func(c *Camera) { c.Near = c.Far }},
		{"far less than near", func(c *Camera) { c.Far = 0.5 }},
		{"nan ortho height", func(c *Camera) { c.OrthoHeight = float32(math.NaN()) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := valid
			tc.mut(&c)
			if _, err := newViewBasis(c, 64, 64); !errors.Is(err, ErrInvalidCamera) {
				t.Fatalf("error = %v, want ErrInvalidCamera", err)
			}
		})
	}
}

func TestIntersectSphereTable(t *testing.T) {
	t.Parallel()
	dir := vec3{0, 0, -1}
	cases := []struct {
		name   string
		origin vec3
		center vec3
		radius float64
		near   float64
		far    float64
		wantT  float64
		wantOK bool
	}{
		{
			name: "front surface", origin: vec3{0, 0, 0}, center: vec3{0, 0, -10},
			radius: 2, near: 1, far: 30, wantT: 8, wantOK: true,
		},
		{
			name: "offset chord", origin: vec3{1, 0, 0}, center: vec3{0, 0, -10},
			radius: 2, near: 1, far: 30, wantT: 10 - math.Sqrt(3), wantOK: true,
		},
		{
			name: "tangent", origin: vec3{2, 0, 0}, center: vec3{0, 0, -10},
			radius: 2, near: 1, far: 30, wantT: 10, wantOK: true,
		},
		{
			name: "lateral miss", origin: vec3{2.01, 0, 0}, center: vec3{0, 0, -10},
			radius: 2, near: 1, far: 30, wantOK: false,
		},
		{
			name: "near slices sphere", origin: vec3{0, 0, 0}, center: vec3{0, 0, -1.2},
			radius: 1, near: 1, far: 30, wantT: 1, wantOK: true,
		},
		{
			name: "sphere before near", origin: vec3{0, 0, 0}, center: vec3{0, 0, -0.5},
			radius: 0.3, near: 1, far: 30, wantOK: false,
		},
		{
			name: "sphere after far", origin: vec3{0, 0, 0}, center: vec3{0, 0, -35},
			radius: 1, near: 1, far: 30, wantOK: false,
		},
		{
			name: "origin inside sphere clipped by near", origin: vec3{0, 0, -10}, center: vec3{0, 0, -10},
			radius: 2, near: 1, far: 30, wantT: 1, wantOK: true,
		},
		{
			name: "zero radius rejected", origin: vec3{0, 0, 0}, center: vec3{0, 0, -10},
			radius: 0, near: 1, far: 30, wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotT, ok := intersectSphere(tc.origin, dir, tc.center, tc.radius, tc.near, tc.far)
			if ok != tc.wantOK {
				t.Fatalf("hit = %v, want %v (t=%v)", ok, tc.wantOK, gotT)
			}
			if ok && math.Abs(gotT-tc.wantT) > 1e-9 {
				t.Fatalf("t = %v, want %v", gotT, tc.wantT)
			}
		})
	}
}

func TestIntersectCylinderTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		origin   vec3
		dir      vec3
		start    vec3
		end      vec3
		radius   float64
		near     float64
		far      float64
		wantT    float64
		wantPart uint8
		wantOK   bool
	}{
		{
			name: "perpendicular side", origin: vec3{0, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{-2, 0, -10}, end: vec3{2, 0, -10}, radius: 0.5,
			near: 1, far: 30, wantT: 9.5, wantPart: hitSide, wantOK: true,
		},
		{
			name: "beyond end cap", origin: vec3{2.5, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{-2, 0, -10}, end: vec3{2, 0, -10}, radius: 0.5,
			near: 1, far: 30, wantOK: false,
		},
		{
			name: "parallel axis enters end cap", origin: vec3{0.2, 0.1, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -12}, end: vec3{0, 0, -8}, radius: 0.5,
			near: 1, far: 30, wantT: 8, wantPart: hitEndCap, wantOK: true,
		},
		{
			name: "parallel axis enters start cap", origin: vec3{0.2, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -8}, end: vec3{0, 0, -12}, radius: 0.5,
			near: 1, far: 30, wantT: 8, wantPart: hitStartCap, wantOK: true,
		},
		{
			name: "parallel axis misses radius", origin: vec3{0.6, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -12}, end: vec3{0, 0, -8}, radius: 0.5,
			near: 1, far: 30, wantOK: false,
		},
		{
			name: "tilted axis oblique ray", origin: vec3{1, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, -2, -10}, end: vec3{2, 2, -10}, radius: 0.4,
			near: 1, far: 30, wantT: 9.6, wantPart: hitSide, wantOK: true,
		},
		{
			name: "near slices interior", origin: vec3{0, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -0.5}, end: vec3{0, 0, -5}, radius: 1,
			near: 1, far: 30, wantT: 1, wantPart: hitNearClip, wantOK: true,
		},
		{
			name: "near plane slices finite cylinder", origin: vec3{0.5, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -0.5}, end: vec3{0, 0, -4}, radius: 1,
			near: 1, far: 30, wantT: 1, wantPart: hitNearClip, wantOK: true,
		},
		{
			name: "start cap before far clip", origin: vec3{0, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -29}, end: vec3{0, 0, -35}, radius: 1,
			near: 1, far: 30, wantT: 29, wantPart: hitStartCap, wantOK: true,
		},
		{
			name: "zero length rejected", origin: vec3{0, 0, 0}, dir: vec3{0, 0, -1},
			start: vec3{0, 0, -10}, end: vec3{0, 0, -10}, radius: 1,
			near: 1, far: 30, wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			hit := intersectCylinder(tc.origin, tc.dir, tc.start, tc.end, tc.radius, tc.near, tc.far)
			if hit.ok != tc.wantOK {
				t.Fatalf("hit.ok = %v, want %v (t=%v)", hit.ok, tc.wantOK, hit.t)
			}
			if !tc.wantOK {
				return
			}
			if math.Abs(hit.t-tc.wantT) > 1e-9 {
				t.Fatalf("t = %v, want %v", hit.t, tc.wantT)
			}
			if hit.part != tc.wantPart {
				t.Fatalf("part = %v, want %v", hit.part, tc.wantPart)
			}
		})
	}
}
