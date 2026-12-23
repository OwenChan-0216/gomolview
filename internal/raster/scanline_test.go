package raster

import (
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func TestPrecomputedCylinderMatchesLegacy(t *testing.T) {
	t.Parallel()
	cam := Camera{
		Eye:         scene.Vec3{3, -2, 12},
		Target:      scene.Vec3{0, 0, -1},
		Up:          scene.Vec3{0.1, 1, 0.05},
		OrthoHeight: 14,
		Near:        1.3,
		Far:         40,
	}
	basis, err := newViewBasis(cam, 160, 120)
	if err != nil {
		t.Fatal(err)
	}
	var state uint64 = 123456789
	rnd := func() float64 {
		state = state*6364136223846793005 + 1442695040888963407
		return float64((state>>11)&((1<<53)-1)) / float64(1<<53)
	}
	for i := 0; i < 3000; i++ {
		center := scene.Vec3{
			float32(rnd()*14 - 7),
			float32(rnd()*10 - 5),
			float32(rnd()*16 - 12),
		}
		var end scene.Vec3
		if i%7 == 0 {
			// Axis nearly parallel to the view direction exercises axial cap logic.
			end = center
			end[2] -= 4
		} else {
			end = scene.Vec3{
				center[0] + float32(rnd()*8-4),
				center[1] + float32(rnd()*8-4),
				center[2] + float32(rnd()*8-4),
			}
		}
		start := center
		radius := 0.2 + rnd()*1.5
		ox := (rnd() - 0.5) * basis.orthoW
		oy := (rnd() - 0.5) * basis.orthoH
		origin := addVec(basis.eye, addVec(scaleVec(basis.right, ox), scaleVec(basis.up, oy)))
		legacy := intersectCylinder(origin, basis.forward, toVec3(start), toVec3(end), radius, basis.near, basis.far)

		sx, sy, sz := cameraCoords(basis, toVec3(start))
		ex, ey, ez := cameraCoords(basis, toVec3(end))
		g, ok := newCylinderGeom(sx, sy, sz, ex, ey, ez, radius)
		if !ok {
			if legacy.ok {
				t.Fatalf("case %d: legacy hit degenerate newCylinderGeom", i)
			}
			continue
		}
		tGot, hGot, partGot, gotOK := g.intersect(ox, oy, basis.near, basis.far)
		if gotOK != legacy.ok {
			t.Fatalf("case %d: hit=%v, legacy=%v", i, gotOK, legacy.ok)
		}
		if !gotOK {
			continue
		}
		if math.Abs(tGot-legacy.t) > 1e-8 || math.Abs(hGot-legacy.axial) > 1e-7 || partGot != legacy.part {
			t.Fatalf("case %d: got (t=%v,h=%v,part=%v), legacy (t=%v,h=%v,part=%v)",
				i, tGot, hGot, partGot, legacy.t, legacy.axial, legacy.part)
		}
	}
}
