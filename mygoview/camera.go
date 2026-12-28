package mygoview

import (
	"math"

	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	radiansPerDIP        = 0.01
	wheelZoomRate        = 0.002
	minZoomSpan          = 1e-3
	maxZoomSpan          = 1e6
	zoomButtonScrollStep = 120
)

type vec3 [3]float64

func toF64(v viewer.Vec3) vec3 { return vec3{float64(v[0]), float64(v[1]), float64(v[2])} }

func toViewVec(v vec3) viewer.Vec3 { return viewer.Vec3{float32(v[0]), float32(v[1]), float32(v[2])} }

func (a vec3) add(b vec3) vec3 { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a vec3) sub(b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a vec3) scale(s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }

func (a vec3) dot(b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a vec3) cross(b vec3) vec3 {
	return vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func (a vec3) length() float64 { return math.Sqrt(a.dot(a)) }

func (a vec3) norm() vec3 {
	l := a.length()
	if l < 1e-12 {
		return vec3{}
	}
	return a.scale(1 / l)
}

func rotateAround(v, axis vec3, angle float64) vec3 {
	k := axis.norm()
	if k.dot(k) == 0 {
		return v
	}
	c, s := math.Cos(angle), math.Sin(angle)
	return v.scale(c).add(k.cross(v).scale(s)).add(k.scale(k.dot(v) * (1 - c)))
}

func cameraBasis(cam viewer.Camera) (right, up, forward vec3) {
	up = toF64(cam.Up).norm()
	if up.dot(up) == 0 {
		up = vec3{0, 1, 0}
	}
	forward = toF64(cam.Target).sub(toF64(cam.Eye)).norm()
	if forward.dot(forward) == 0 {
		forward = vec3{0, 0, -1}
	}
	right = forward.cross(up).norm()
	if right.dot(right) == 0 {
		fallback := vec3{1, 0, 0}
		if math.Abs(forward[0]) > 0.9 {
			fallback = vec3{0, 0, 1}
		}
		right = forward.cross(fallback).norm()
	}
	up = right.cross(forward).norm()
	return right, up, forward
}

func orbitCamera(cam viewer.Camera, dx, dy float32) viewer.Camera {
	if dx == 0 && dy == 0 {
		return cam
	}
	right, up0, _ := cameraBasis(cam)
	target := toF64(cam.Target)
	offset := toF64(cam.Eye).sub(target)
	if offset.dot(offset) == 0 {
		return cam
	}
	yaw := float64(dx) * radiansPerDIP
	pitch := float64(dy) * radiansPerDIP

	offset = rotateAround(offset, up0, yaw)
	newRight := rotateAround(right, up0, yaw).norm()
	offset = rotateAround(offset, newRight, pitch)
	newUp := rotateAround(up0, newRight, pitch).norm()

	forward := offset.scale(-1).norm()
	newUp = newUp.sub(forward.scale(newUp.dot(forward))).norm()
	cam.Eye = toViewVec(target.add(offset))
	cam.Up = toViewVec(newUp)
	return cam
}

func panCamera(cam viewer.Camera, dx, dy float32, boxHeightDIP float32) viewer.Camera {
	if (dx == 0 && dy == 0) || boxHeightDIP <= 0 {
		return cam
	}
	right, up, _ := cameraBasis(cam)
	worldPerDIP := worldHeight(cam) / float64(boxHeightDIP)
	shift := right.scale(-float64(dx) * worldPerDIP).add(up.scale(float64(dy) * worldPerDIP))
	cam.Eye = toViewVec(toF64(cam.Eye).add(shift))
	cam.Target = toViewVec(toF64(cam.Target).add(shift))
	return cam
}

func worldHeight(cam viewer.Camera) float64 {
	if cam.Projection == viewer.ProjectionOrthographic && cam.OrthoHeight > 0 {
		return float64(cam.OrthoHeight)
	}
	fov := float64(cam.FovY)
	if fov <= 0 || fov >= math.Pi {
		fov = math.Pi / 4
	}
	dist := toF64(cam.Eye).sub(toF64(cam.Target)).length()
	if dist <= 0 {
		dist = 1
	}
	return 2 * dist * math.Tan(fov/2)
}

func zoomCamera(cam viewer.Camera, scrollDY float32) viewer.Camera {
	if scrollDY == 0 {
		return cam
	}
	factor := math.Exp(float64(scrollDY) * wheelZoomRate)
	factor = min(max(factor, 0.25), 4)
	if cam.Projection == viewer.ProjectionOrthographic {
		h := float64(cam.OrthoHeight)
		if h <= 0 {
			h = 10
		}
		cam.OrthoHeight = float32(min(max(h*factor, minZoomSpan), maxZoomSpan))
		return cam
	}
	target := toF64(cam.Target)
	offset := toF64(cam.Eye).sub(target)
	dist := offset.length()
	if dist <= 0 {
		dist = 1
		offset = vec3{0, 0, dist}
	}
	newDist := min(max(dist*factor, minZoomSpan), maxZoomSpan)
	cam.Eye = toViewVec(target.add(offset.scale(newDist / dist)))
	return cam
}
