package raster

import (
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

type vec3 [3]float64

func toVec3(v scene.Vec3) vec3 {
	return vec3{float64(v[0]), float64(v[1]), float64(v[2])}
}

func addVec(a, b vec3) vec3 {
	return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func subVec(a, b vec3) vec3 {
	return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func scaleVec(a vec3, s float64) vec3 {
	return vec3{a[0] * s, a[1] * s, a[2] * s}
}

func dotVec(a, b vec3) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crossVec(a, b vec3) vec3 {
	return vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func lengthVec(a vec3) float64 {
	return math.Sqrt(dotVec(a, a))
}

func normalizeVec(a vec3) vec3 {
	n := lengthVec(a)
	if n == 0 {
		return vec3{}
	}
	return scaleVec(a, 1/n)
}

func finiteVec(a vec3) bool {
	return finiteFloat(a[0]) && finiteFloat(a[1]) && finiteFloat(a[2])
}

func finiteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// Vec3 is an alias of scene.Vec3 used for camera positions and directions.
type Vec3 = scene.Vec3

// Camera defines an orthographic camera in scene coordinates. Near and Far are
// positive view-space distances along the normalized Target-Eye direction, and
// OrthoHeight is the full visible vertical extent in Angstroms. Up need not be
// perfectly orthogonal to Target-Eye; it is orthogonalized during view setup.
type Camera struct {
	Eye         Vec3
	Target      Vec3
	Up          Vec3
	OrthoHeight float32
	Near        float32
	Far         float32
}

type viewBasis struct {
	eye     vec3
	right   vec3
	up      vec3
	forward vec3
	light   vec3
	orthoW  float64
	orthoH  float64
	near    float64
	far     float64
	physW   int
	physH   int
}

func newViewBasis(camera Camera, physW, physH int) (viewBasis, error) {
	if physW <= 0 || physH <= 0 {
		return viewBasis{}, ErrInvalidOptions
	}
	eye := toVec3(camera.Eye)
	target := toVec3(camera.Target)
	upHint := toVec3(camera.Up)
	orthoH := float64(camera.OrthoHeight)
	near := float64(camera.Near)
	far := float64(camera.Far)
	if !finiteVec(eye) || !finiteVec(target) || !finiteVec(upHint) ||
		!finiteFloat(orthoH) || orthoH <= 0 ||
		!finiteFloat(near) || near <= 0 || !finiteFloat(far) || !(near < far) {
		return viewBasis{}, ErrInvalidCamera
	}
	forward := normalizeVec(subVec(target, eye))
	if lengthVec(forward) < 0.5 {
		return viewBasis{}, ErrInvalidCamera
	}
	right := crossVec(forward, upHint)
	rightLen := lengthVec(right)
	if rightLen < 1e-9 {
		return viewBasis{}, ErrInvalidCamera
	}
	right = scaleVec(right, 1/rightLen)
	up := crossVec(right, forward)
	basis := viewBasis{
		eye:     eye,
		right:   right,
		up:      up,
		forward: forward,
		orthoW:  orthoH * float64(physW) / float64(physH),
		orthoH:  orthoH,
		near:    near,
		far:     far,
		physW:   physW,
		physH:   physH,
	}
	basis.light = normalizeVec(addVec(
		addVec(scaleVec(right, -0.35), scaleVec(up, 0.45)),
		scaleVec(forward, -0.82),
	))
	return basis, nil
}

// ray returns an orthographic ray for a pixel center in a grid of iw by ih pixels.
// The ray origin lies in the plane through Eye perpendicular to forward, so t is
// linear view-space depth from the Eye plane.
func (b viewBasis) ray(px, py float64, iw, ih int) (origin, dir vec3) {
	u := (px/float64(iw) - 0.5) * b.orthoW
	v := (0.5 - py/float64(ih)) * b.orthoH
	origin = addVec(b.eye, addVec(scaleVec(b.right, u), scaleVec(b.up, v)))
	return origin, b.forward
}

func (b viewBasis) project(p vec3, iw, ih int) (sx, sy, depth float64) {
	rel := subVec(p, b.eye)
	depth = dotVec(rel, b.forward)
	sx = (dotVec(rel, b.right)/b.orthoW + 0.5) * float64(iw)
	sy = (0.5 - dotVec(rel, b.up)/b.orthoH) * float64(ih)
	return sx, sy, depth
}
