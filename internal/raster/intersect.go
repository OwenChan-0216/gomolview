package raster

import (
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

const (
	hitSide uint8 = iota
	hitStartCap
	hitEndCap
	hitNearClip
)

type cylinderHit struct {
	t     float64
	axial float64
	part  uint8
	ok    bool
}

// intersectSphere returns the first intersection depth in [near, far] for an
// orthographic ray with unit direction d. If Near slices through the sphere, t is
// Near and the hit lies on the near cross-section of the sphere.
func intersectSphere(origin, d, center vec3, radius, near, far float64) (float64, bool) {
	if radius <= 0 || !(near < far) {
		return 0, false
	}
	oc := subVec(origin, center)
	b := dotVec(oc, d)
	c := dotVec(oc, oc) - radius*radius
	disc := b*b - c
	if disc < 0 {
		return 0, false
	}
	root := math.Sqrt(disc)
	t0 := -b - root
	t1 := -b + root
	lo := math.Max(t0, near)
	hi := math.Min(t1, far)
	if lo > hi {
		return 0, false
	}
	return lo, true
}

// intersectCylinder intersects a capped finite cylinder from start to end with
// positive radius. Lateral hits and caps carry axial position in [0, L].
func intersectCylinder(origin, d, start, end vec3, radius, near, far float64) cylinderHit {
	if radius <= 0 || !(near < far) {
		return cylinderHit{}
	}
	axis := subVec(end, start)
	length := lengthVec(axis)
	if length <= 1e-9 || !finiteFloat(length) {
		return cylinderHit{}
	}
	u := scaleVec(axis, 1/length)
	w := subVec(origin, start)
	du := dotVec(d, u)
	wu := dotVec(w, u)

	axialLo, axialHi := math.Inf(-1), math.Inf(1)
	if math.Abs(du) < 1e-12 {
		if wu < 0 || wu > length {
			return cylinderHit{}
		}
	} else {
		t0 := -wu / du
		t1 := (length - wu) / du
		axialLo, axialHi = math.Min(t0, t1), math.Max(t0, t1)
	}

	wp := subVec(w, scaleVec(u, wu))
	dp := subVec(d, scaleVec(u, du))
	a := dotVec(dp, dp)
	b := dotVec(dp, wp)
	c := dotVec(wp, wp) - radius*radius
	latLo, latHi := math.Inf(-1), math.Inf(1)
	if a < 1e-14 {
		if c > 0 {
			return cylinderHit{}
		}
	} else {
		disc := b*b - a*c
		if disc < 0 {
			return cylinderHit{}
		}
		root := math.Sqrt(disc)
		t0 := (-b - root) / a
		t1 := (-b + root) / a
		latLo, latHi = t0, t1
	}

	lo := math.Max(near, math.Max(axialLo, latLo))
	hi := math.Min(far, math.Min(axialHi, latHi))
	if lo > hi || math.IsInf(lo, 0) {
		return cylinderHit{}
	}

	h := math.Max(0, math.Min(length, wu+lo*du))
	part := hitSide
	if lo == near && (near > axialLo && near > latLo) {
		part = hitNearClip
	} else if lo == axialLo {
		if du > 0 {
			part = hitStartCap
			h = 0
		} else {
			part = hitEndCap
			h = length
		}
	} else if lo == axialHi {
		if du > 0 {
			part = hitEndCap
			h = length
		} else {
			part = hitStartCap
			h = 0
		}
	}
	return cylinderHit{t: lo, axial: h, part: part, ok: true}
}

func (h cylinderHit) normal(origin, d, start, axisUnit vec3) vec3 {
	p := addVec(origin, scaleVec(d, h.t))
	switch h.part {
	case hitStartCap:
		return scaleVec(axisUnit, -1)
	case hitEndCap:
		return axisUnit
	case hitNearClip:
		return scaleVec(d, -1)
	default:
		axisPoint := addVec(start, scaleVec(axisUnit, h.axial))
		radial := subVec(p, axisPoint)
		n := normalizeVec(radial)
		if lengthVec(n) < 0.5 {
			return scaleVec(d, -1)
		}
		return n
	}
}

// lineWidthWorld converts a physical-pixel line width to scene units.
func (b viewBasis) lineWidthWorld(widthPx float32) float64 {
	return float64(widthPx) * (b.orthoH / float64(b.physH))
}

func clipSegmentDepth(a, c vec3, basis viewBasis) (vec3, vec3, bool) {
	da := dotVec(subVec(a, basis.eye), basis.forward)
	dc := dotVec(subVec(c, basis.eye), basis.forward)
	lo, hi := 0.0, 1.0
	if math.Abs(dc-da) < 1e-12 {
		if da < basis.near || da > basis.far {
			return vec3{}, vec3{}, false
		}
	} else {
		s0 := (basis.near - da) / (dc - da)
		s1 := (basis.far - da) / (dc - da)
		lo = math.Max(lo, math.Min(s0, s1))
		hi = math.Min(hi, math.Max(s0, s1))
	}
	if lo > hi {
		return vec3{}, vec3{}, false
	}
	p0 := addVec(a, scaleVec(subVec(c, a), lo))
	p1 := addVec(a, scaleVec(subVec(c, a), hi))
	return p0, p1, true
}

// closestRaySegment computes the squared lateral (screen-plane) distance from a
// ray to a segment and the linear ray depth of the closest segment point.
func closestRaySegment(origin, d, start, end vec3, near, far float64) (depth, dist2 float64, ok bool) {
	seg := subVec(end, start)
	w := subVec(start, origin)
	wp := subVec(w, scaleVec(d, dotVec(w, d)))
	sp := subVec(seg, scaleVec(d, dotVec(seg, d)))
	denom := dotVec(sp, sp)
	s := 0.0
	if denom > 1e-20 {
		s = math.Max(0, math.Min(1, -dotVec(wp, sp)/denom))
	}
	diff := addVec(wp, scaleVec(sp, s))
	dist2 = dotVec(diff, diff)
	q := addVec(start, scaleVec(seg, s))
	depth = dotVec(subVec(q, origin), d)
	return depth, dist2, depth >= near && depth <= far
}

func hidden(flags uint32) bool {
	return flags&scene.FlagHidden != 0
}
