package viewer

import (
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func assertFiniteCamera(t *testing.T, cam Camera) {
	t.Helper()
	vals := []float32{
		cam.Eye[0], cam.Eye[1], cam.Eye[2],
		cam.Target[0], cam.Target[1], cam.Target[2],
		cam.Up[0], cam.Up[1], cam.Up[2],
		cam.OrthoHeight, cam.FovY, cam.Near, cam.Far,
	}
	for _, v := range vals {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatalf("camera has non-finite field: %+v", cam)
		}
	}
	if cam.OrthoHeight <= 0 || cam.Near <= 0 || cam.Near >= cam.Far {
		t.Fatalf("invalid ortho height or clip planes: %+v", cam)
	}
	if lengthF64(subF64(toF64(cam.Target), toF64(cam.Eye))) < 0.5 {
		t.Fatalf("Eye and Target too close for raster camera contract: %+v", cam)
	}
}

func toF64(v Vec3) chem.Vec3 { return chem.Vec3{float64(v[0]), float64(v[1]), float64(v[2])} }

func lengthF64(v chem.Vec3) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

func subF64(a, b chem.Vec3) chem.Vec3 { return chem.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func dotF64(a, b chem.Vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func crossF64(a, b chem.Vec3) chem.Vec3 {
	return chem.Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func scaleF64(v chem.Vec3, s float64) chem.Vec3 { return chem.Vec3{v[0] * s, v[1] * s, v[2] * s} }

func normF64(v chem.Vec3) chem.Vec3 {
	l := lengthF64(v)
	if l == 0 {
		return chem.Vec3{}
	}
	return scaleF64(v, 1/l)
}

func checkSceneFitsCamera(t *testing.T, sc *scene.Scene, cam Camera, aspect float64) {
	t.Helper()
	assertFiniteCamera(t, cam)
	forward := normF64(subF64(toF64(cam.Target), toF64(cam.Eye)))
	right := normF64(crossF64(forward, toF64(cam.Up)))
	up := normF64(crossF64(right, forward))
	orthoW := float64(cam.OrthoHeight) * aspect
	orthoH := float64(cam.OrthoHeight)

	checkPoint := func(p scene.Vec3, r float64) {
		rel := subF64(chem.Vec3{float64(p[0]), float64(p[1]), float64(p[2])}, toF64(cam.Eye))
		u := dotF64(rel, right)
		v := dotF64(rel, up)
		d := dotF64(rel, forward)
		if math.Abs(u)+r > orthoW/2+1e-3 || math.Abs(v)+r > orthoH/2+1e-3 {
			t.Errorf("point %+v r=%v outside ortho view: u=%v v=%v orthoW=%v orthoH=%v", p, r, u, v, orthoW, orthoH)
		}
		if d-r < float64(cam.Near)-1e-3 || d+r > float64(cam.Far)+1e-3 {
			t.Errorf("point %+v r=%v outside Near/Far: depth=%v near=%v far=%v", p, r, d, cam.Near, cam.Far)
		}
	}
	for _, sp := range sc.Spheres {
		if sp.Flags&scene.FlagHidden == 0 {
			checkPoint(sp.Center, float64(sp.Radius))
		}
	}
	for _, cy := range sc.Cylinders {
		if cy.Flags&scene.FlagHidden == 0 {
			checkPoint(cy.Start, float64(cy.Radius))
			checkPoint(cy.End, float64(cy.Radius))
		}
	}
	for _, ln := range sc.Lines {
		if ln.Flags&scene.FlagHidden == 0 {
			checkPoint(ln.Start, 0)
			checkPoint(ln.End, 0)
		}
	}
}

func TestFitCameraToViewportOrientationAndAspect(t *testing.T) {
	sc := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{-12, -1, -2}, Radius: 2},
			{Center: scene.Vec3{12, 1, 2}, Radius: 2},
		},
		Cylinders: []scene.Cylinder{
			{Start: scene.Vec3{-12, -1, -2}, End: scene.Vec3{12, 1, 2}, Radius: 0.5},
		},
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{0, -4, 0}, End: scene.Vec3{0, 4, 0}, WidthPx: 1},
		},
	}
	// Rotated camera looking along a non-axis direction.
	cam := Camera{
		Projection:  ProjectionOrthographic,
		Eye:         Vec3{10, 8, 20},
		Target:      Vec3{1, 2, 3},
		Up:          Vec3{0.2, 1, 0.1},
		OrthoHeight: 5,
		Near:        1,
		Far:         50,
	}
	dirBefore := normF64(subF64(toF64(cam.Target), toF64(cam.Eye)))
	rightBefore := normF64(crossF64(dirBefore, toF64(cam.Up)))
	upOrth := normF64(crossF64(rightBefore, dirBefore))

	for _, sz := range [][2]float32{{600, 200}, {150, 450}, {300, 300}} {
		got := fitSceneCameraViewport(sc, cam, sz[0], sz[1])
		aspect := float64(sz[0] / sz[1])
		checkSceneFitsCamera(t, sc, got, aspect)

		dirAfter := normF64(subF64(toF64(got.Target), toF64(got.Eye)))
		if lengthF64(subF64(dirAfter, dirBefore)) > 1e-5 {
			t.Errorf("size %v changed forward direction: before=%v after=%v", sz, dirBefore, dirAfter)
		}
		upAfter := normF64(toF64(got.Up))
		if lengthF64(subF64(upAfter, upOrth)) > 1e-5 {
			t.Errorf("size %v changed up orientation: want %v got %v", sz, upOrth, upAfter)
		}
	}
}

func TestFitCameraToViewportWideTallGeometryExtent(t *testing.T) {
	// A wide flat structure along X: fitting a tall viewport must zoom out
	// vertically so horizontal extent still fits inside width = height*aspect.
	sc := &scene.Scene{
		Lines: []scene.LineSegment{
			{Start: scene.Vec3{-50, -2, 0}, End: scene.Vec3{50, 2, 0}, WidthPx: 2},
		},
	}
	cam := Camera{Projection: ProjectionOrthographic, Eye: Vec3{0, 0, 40}, Target: Vec3{}, Up: Vec3{0, 1, 0}}
	wide := fitSceneCameraViewport(sc, cam, 1000, 200)
	tall := fitSceneCameraViewport(sc, cam, 200, 1000)
	square := fitSceneCameraViewport(sc, cam, 400, 400)
	checkSceneFitsCamera(t, sc, wide, 5)
	checkSceneFitsCamera(t, sc, tall, 0.2)
	checkSceneFitsCamera(t, sc, square, 1)

	if wide.OrthoHeight*5 < 100*1.19 || wide.OrthoHeight*5 > 100*1.21 {
		t.Errorf("wide OrthoHeight=%v does not tightly fit width 100 with 1.2 margin", wide.OrthoHeight)
	}
	if tall.OrthoHeight < 100*1.19 {
		t.Errorf("tall OrthoHeight=%v must be governed by horizontal span 100 / aspect 0.2", tall.OrthoHeight)
	}
	// DPR independence: only the ratio matters.
	hidpi := fitSceneCameraViewport(sc, cam, 800, 160)
	if hidpi != wide {
		t.Errorf("same aspect ratio gave different camera: %+v vs %+v", hidpi, wide)
	}
}

func TestFitCameraToViewportSphereAndCylinderRadius(t *testing.T) {
	sc := &scene.Scene{
		Spheres:   []scene.Sphere{{Center: scene.Vec3{0, 0, 0}, Radius: 5}},
		Cylinders: []scene.Cylinder{{Start: scene.Vec3{-4, 0, 0}, End: scene.Vec3{4, 0, 0}, Radius: 1}},
	}
	cam := Camera{Projection: ProjectionOrthographic, Eye: Vec3{0, 0, 30}, Target: Vec3{}, Up: Vec3{0, 1, 0}}
	got := fitSceneCameraViewport(sc, cam, 100, 100)
	// Sphere radius 5 alone spans 10; CPK radius must be included, not just centers.
	if got.OrthoHeight < 12 || got.OrthoHeight > 12.001 {
		t.Fatalf("OrthoHeight = %v, want 10*1.2 = 12 including sphere radius", got.OrthoHeight)
	}
}

func TestFitCameraToViewportHiddenExcludedAndDegenerateInputs(t *testing.T) {
	sc := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{0, 0, 0}, Radius: 1},
			{Center: scene.Vec3{500, 500, 500}, Radius: 10, Flags: scene.FlagHidden},
		},
	}
	base := Camera{Projection: ProjectionOrthographic, Eye: Vec3{0, 0, 20}, Target: Vec3{}, Up: Vec3{0, 1, 0}, OrthoHeight: 8, Near: 1, Far: 50}
	got := fitSceneCameraViewport(sc, base, 100, 100)
	if got.OrthoHeight > 3 {
		t.Fatalf("hidden sphere inflated fit extent: OrthoHeight=%v, want ~2.4", got.OrthoHeight)
	}

	nan32 := float32(math.NaN())
	inf32 := float32(math.Inf(1))
	degenerateCams := []Camera{
		{}, // zero camera
		{Projection: ProjectionOrthographic, Eye: Vec3{1, 2, 3}, Target: Vec3{1, 2, 3}, Up: Vec3{0, 0, 0}},
		{Projection: ProjectionOrthographic, Eye: Vec3{0, 0, 10}, Target: Vec3{}, Up: Vec3{0, 0, 1}}, // Up parallel to forward
		{Projection: ProjectionOrthographic, Eye: Vec3{nan32, 0, 10}, Target: Vec3{}, Up: Vec3{0, 1, 0}},
		{Projection: ProjectionOrthographic, Eye: Vec3{1e38, -1e38, 1e38}, Target: Vec3{3e38, 0, -3e38}, Up: Vec3{0, 1, 0}, OrthoHeight: inf32, Near: nan32, Far: -1},
	}
	sizes := [][2]float32{
		{100, 100}, {0, 100}, {100, 0}, {-10, 50}, {nan32, 50}, {50, inf32}, {0, 0},
	}
	for i, c := range degenerateCams {
		for j, sz := range sizes {
			out := fitSceneCameraViewport(sc, c, sz[0], sz[1])
			if out.Projection != c.Projection {
				t.Errorf("cam %d size %d changed projection", i, j)
			}
			checkSceneFitsCamera(t, sc, out, 1) // invalid sizes fall back to 1:1; valid sizes still contain small molecule
		}
	}

	for _, empty := range []*scene.Scene{nil, {}} {
		for _, c := range degenerateCams {
			out := fitSceneCameraViewport(empty, c, 0, nan32)
			assertFiniteCamera(t, out)
		}
	}

	hugeScene := &scene.Scene{
		Spheres: []scene.Sphere{
			{Center: scene.Vec3{-3e38, 0, 0}, Radius: 1e37},
			{Center: scene.Vec3{3e38, 0, 0}, Radius: 1e37},
		},
	}
	for _, c := range degenerateCams {
		assertFiniteCamera(t, fitSceneCameraViewport(hugeScene, c, 100, 100))
	}
}

func TestSessionFitCameraToViewportPreservesSceneStyleSelection(t *testing.T) {
	s := newWaterSession(t)
	if err := s.SelectAtoms(SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: 1}}); err != nil {
		t.Fatal(err)
	}
	orbit := s.Snapshot().Camera
	orbit.Target = Vec3{5, 6, 7}
	orbit.Eye = Vec3{17, 14, 23}
	orbit.Up = Vec3{0.1, 1, 0.2}
	orbit.OrthoHeight = 80
	s.SetCamera(orbit)
	s.SetStyle(Style{Representation: RepresentationSpaceFilling, AtomRadiusScale: 1, BondRadius: 0.2})

	before := s.Snapshot()
	s.FitCameraToViewport(600, 200)
	after := s.Snapshot()
	if after.scene != before.scene {
		t.Fatal("FitCameraToViewport rebuilt the compiled scene")
	}
	if after.Style.Representation != before.Style.Representation || len(after.Selection.Atoms) != 1 {
		t.Fatal("FitCameraToViewport changed style or selection")
	}
	if after.Revision <= before.Revision {
		t.Fatal("FitCameraToViewport did not advance revision on change")
	}
	dirBefore := normF64(subF64(toF64(orbit.Target), toF64(orbit.Eye)))
	dirAfter := normF64(subF64(toF64(after.Camera.Target), toF64(after.Camera.Eye)))
	if lengthF64(subF64(dirBefore, dirAfter)) > 1e-5 {
		t.Fatalf("FitCameraToViewport changed direction: before=%v after=%v", dirBefore, dirAfter)
	}
	checkSceneFitsCamera(t, after.scene, after.Camera, 3)

	// Hard reset restores default axial direction and origin target while
	// retaining representation and selection.
	s.FitCamera()
	reset := s.Snapshot().Camera
	if reset.Target != (Vec3{}) || reset.Up != (Vec3{0, 1, 0}) || reset.Projection != ProjectionOrthographic {
		t.Fatalf("FitCamera hard reset camera = %+v", reset)
	}
	if reset.Eye[0] != 0 || reset.Eye[1] != 0 || reset.Eye[2] <= 0 {
		t.Fatalf("FitCamera default eye = %+v, want on +Z axis", reset.Eye)
	}
	snapReset := s.Snapshot()
	if snapReset.Style.Representation != RepresentationSpaceFilling || len(snapReset.Selection.Atoms) != 1 {
		t.Fatal("FitCamera hard reset lost style or selection")
	}
}
