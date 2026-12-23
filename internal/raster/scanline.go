package raster

import (
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

type baseShadeColor struct {
	r float64
	g float64
	b float64
	a uint8
}

func makeBaseShadeColor(c scene.Color) baseShadeColor {
	a := clampUnit(float64(c[3]))
	return baseShadeColor{
		r: clampUnit(float64(c[0])) * a * 255,
		g: clampUnit(float64(c[1])) * a * 255,
		b: clampUnit(float64(c[2])) * a * 255,
		a: toByte(a),
	}
}

func (c baseShadeColor) shade(intensity float64) pixel {
	intensity = min(1, max(0, intensity))
	return pixel{
		r: uint8(c.r*intensity + 0.5),
		g: uint8(c.g*intensity + 0.5),
		b: uint8(c.b*intensity + 0.5),
		a: c.a,
	}
}

func cameraCoords(b viewBasis, p vec3) (x, y, z float64) {
	relX := p[0] - b.eye[0]
	relY := p[1] - b.eye[1]
	relZ := p[2] - b.eye[2]
	return relX*b.right[0] + relY*b.right[1] + relZ*b.right[2],
		relX*b.up[0] + relY*b.up[1] + relZ*b.up[2],
		relX*b.forward[0] + relY*b.forward[1] + relZ*b.forward[2]
}

func lightCameraCoords(b viewBasis) (x, y, z float64) {
	return dotVec(b.light, b.right), dotVec(b.light, b.up), dotVec(b.light, b.forward)
}

func shadeFromDot(dotL float64) float64 {
	return 0.28 + 0.72*max(0, dotL)
}

type cylinderGeom struct {
	sx, sy, sz      float64
	ux, uy, uz      float64
	length          float64
	halfLength      float64
	radius2         float64
	du, a           float64
	invA, invDu     float64
	dpx, dpy, dpz   float64
	axialParallel   bool
	lateralParallel bool
}

func newCylinderGeom(sx, sy, sz, ex, ey, ez, radius float64) (cylinderGeom, bool) {
	ax, ay, az := ex-sx, ey-sy, ez-sz
	length := math.Sqrt(ax*ax + ay*ay + az*az)
	if length <= 1e-9 || !finiteFloat(length) || radius <= 0 {
		return cylinderGeom{}, false
	}
	invLen := 1 / length
	ux, uy, uz := ax*invLen, ay*invLen, az*invLen
	g := cylinderGeom{
		sx:            sx,
		sy:            sy,
		sz:            sz,
		ux:            ux,
		uy:            uy,
		uz:            uz,
		length:        length,
		halfLength:    0.5 * length,
		radius2:       radius * radius,
		du:            uz,
		axialParallel: math.Abs(uz) < 1e-12,
	}
	// dp = viewDir - u*(u·viewDir), where viewDir in camera coordinates is (0,0,1).
	dpx, dpy, dpz := -ux*uz, -uy*uz, 1-uz*uz
	g.dpx, g.dpy, g.dpz = dpx, dpy, dpz
	g.a = dpx*dpx + dpy*dpy + dpz*dpz
	g.lateralParallel = g.a < 1e-14
	if !g.lateralParallel {
		g.invA = 1 / g.a
	}
	if !g.axialParallel {
		g.invDu = 1 / g.du
	}
	return g, true
}

func (g *cylinderGeom) intersect(ox, oy, near, far float64) (float64, float64, uint8, bool) {
	wx, wy, wz := ox-g.sx, oy-g.sy, -g.sz
	wu := wx*g.ux + wy*g.uy + wz*g.uz

	axialLo, axialHi := math.Inf(-1), math.Inf(1)
	if g.axialParallel {
		if wu < 0 || wu > g.length {
			return 0, 0, 0, false
		}
	} else {
		t0 := -wu * g.invDu
		t1 := (g.length - wu) * g.invDu
		axialLo, axialHi = min(t0, t1), max(t0, t1)
	}

	wpx := wx - g.ux*wu
	wpy := wy - g.uy*wu
	wpz := wz - g.uz*wu
	b := g.dpx*wpx + g.dpy*wpy + g.dpz*wpz
	c := wpx*wpx + wpy*wpy + wpz*wpz - g.radius2

	latLo, latHi := math.Inf(-1), math.Inf(1)
	if g.lateralParallel {
		if c > 0 {
			return 0, 0, 0, false
		}
	} else {
		disc := b*b - g.a*c
		if disc < 0 {
			return 0, 0, 0, false
		}
		root := math.Sqrt(disc)
		latLo = (-b - root) * g.invA
		latHi = (-b + root) * g.invA
	}

	lo := max(near, max(axialLo, latLo))
	hi := min(far, min(axialHi, latHi))
	if lo > hi {
		return 0, 0, 0, false
	}

	h := min(g.length, max(0, wu+lo*g.du))
	part := hitSide
	if lo == near && near > axialLo && near > latLo {
		part = hitNearClip
	} else if lo == axialLo {
		if g.du > 0 {
			part = hitStartCap
			h = 0
		} else {
			part = hitEndCap
			h = g.length
		}
	} else if lo == axialHi {
		if g.du > 0 {
			part = hitEndCap
			h = g.length
		} else {
			part = hitStartCap
			h = 0
		}
	}
	return lo, h, part, true
}

// capsuleRowRange computes the exact horizontal slice [lo, hi] in world lateral
// coordinates of the capsule around segment (ax,ay)-(bx,by) with radius r.
// Callers widen the pixel bounds slightly and still run exact ray tests per pixel.
func capsuleRowRange(rayY, ax, ay, bx, by, r, segL float64) (float64, float64, bool) {
	dx, dy := bx-ax, by-ay
	segL2 := segL * segL
	rMag := r * segL

	bLo, bHi := math.Inf(-1), math.Inf(1)
	bOK := true
	if math.Abs(dx) > 1e-15 {
		yTerm := (rayY - ay) * dy
		t0 := ax + (0-yTerm)/dx
		t1 := ax + (segL2-yTerm)/dx
		bLo, bHi = min(t0, t1), max(t0, t1)
	} else {
		pj := (rayY - ay) * dy
		if pj < 0 || pj > segL2 {
			bOK = false
		}
	}
	if bOK {
		crossY := (rayY - ay) * dx
		if math.Abs(dy) > 1e-15 {
			s0 := ax + (crossY-rMag)/dy
			s1 := ax + (crossY+rMag)/dy
			bLo, bHi = max(bLo, min(s0, s1)), min(bHi, max(s0, s1))
		} else if math.Abs(crossY) > rMag {
			bOK = false
		}
		if bLo > bHi {
			bOK = false
		}
	}

	lo, hi := math.Inf(1), math.Inf(-1)
	has := false
	if bOK {
		lo, hi, has = bLo, bHi, true
	}
	r2 := r * r
	dy0 := rayY - ay
	if rem0 := r2 - dy0*dy0; rem0 >= 0 {
		w := math.Sqrt(rem0)
		if !has {
			lo, hi, has = ax-w, ax+w, true
		} else {
			lo, hi = min(lo, ax-w), max(hi, ax+w)
		}
	}
	dy1 := rayY - by
	if rem1 := r2 - dy1*dy1; rem1 >= 0 {
		w := math.Sqrt(rem1)
		if !has {
			lo, hi, has = bx-w, bx+w, true
		} else {
			lo, hi = min(lo, bx-w), max(hi, bx+w)
		}
	}
	return lo, hi, has
}
