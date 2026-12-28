package raster

import (
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// This file contains a deliberately simple brute-force reference ray tracer.
// It shares no intersection, bounding-box, basis, or color code with production
// code so that discrepancies expose implementation defects.

type refBasis struct {
	eye, right, up, forward, light [3]float64
	orthoW, orthoH, near, far      float64
	physW, physH                   int
}

type refHit struct {
	col    pixel
	depth  float64
	pickID uint32
}

func refAdd(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func refSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func refMul(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func refDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func refCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func refUnit(a [3]float64) [3]float64 {
	l := math.Sqrt(refDot(a, a))
	return refMul(a, 1/l)
}
func refFromScene(v scene.Vec3) [3]float64 {
	return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
}

func newRefBasis(cam Camera, w, h int) refBasis {
	eye := refFromScene(cam.Eye)
	forward := refUnit(refSub(refFromScene(cam.Target), eye))
	right := refUnit(refCross(forward, refFromScene(cam.Up)))
	up := refCross(right, forward)
	orthoH := float64(cam.OrthoHeight)
	light := refUnit(refAdd(refAdd(refMul(right, -0.35), refMul(up, 0.45)), refMul(forward, -0.82)))
	return refBasis{
		eye: eye, right: right, up: up, forward: forward, light: light,
		orthoW: orthoH * float64(w) / float64(h), orthoH: orthoH,
		near: float64(cam.Near), far: float64(cam.Far), physW: w, physH: h,
	}
}

func (b refBasis) pixelRay(px, py float64, iw, ih int) ([3]float64, [3]float64) {
	u := ((px+0.5)/float64(iw) - 0.5) * b.orthoW
	v := (0.5 - (py+0.5)/float64(ih)) * b.orthoH
	o := refAdd(b.eye, refAdd(refMul(b.right, u), refMul(b.up, v)))
	return o, b.forward
}

func refPack(c scene.Color, shade float64) pixel {
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	q := func(v float64) uint8 { return uint8(math.Floor(clamp(v)*255 + 0.5)) }
	a := clamp(float64(c[3]))
	return pixel{
		r: q(clamp(float64(c[0])) * a * clamp(shade)),
		g: q(clamp(float64(c[1])) * a * clamp(shade)),
		b: q(clamp(float64(c[2])) * a * clamp(shade)),
		a: q(a),
	}
}

func refShade(n, light [3]float64) float64 {
	return 0.28 + 0.72*math.Max(0, refDot(n, light))
}

func referenceRay(b refBasis, screenX, screenY float64, o, d [3]float64, iw, ih int, s *scene.Scene, bg pixel) refHit {
	best := refHit{col: bg, depth: math.Inf(1)}
	consider := func(t float64, id uint32, col pixel) {
		if t >= b.near && t <= b.far && t < best.depth {
			best = refHit{col: col, depth: t, pickID: id}
		}
	}

	for i := range s.Spheres {
		sp := &s.Spheres[i]
		if sp.Flags&scene.FlagHidden != 0 {
			continue
		}
		c := refFromScene(sp.Center)
		r := float64(sp.Radius)
		oc := refSub(o, c)
		bq := refDot(oc, d)
		cq := refDot(oc, oc) - r*r
		disc := bq*bq - cq
		if disc < 0 {
			continue
		}
		sq := math.Sqrt(disc)
		roots := [2]float64{-bq - sq, -bq + sq}
		for _, t := range roots {
			p := refSub(refAdd(o, refMul(d, t)), c)
			consider(t, sp.PickID, refPack(sp.Color, refShade(refUnit(p), b.light)))
		}
		pn := refSub(refAdd(o, refMul(d, b.near)), c)
		if refDot(pn, pn) <= r*r && b.near < best.depth {
			best = refHit{
				col:    refPack(sp.Color, refShade(refUnit(pn), b.light)),
				depth:  b.near,
				pickID: sp.PickID,
			}
		}
	}

	for i := range s.Cylinders {
		cy := &s.Cylinders[i]
		if cy.Flags&scene.FlagHidden != 0 {
			continue
		}
		start, end := refFromScene(cy.Start), refFromScene(cy.End)
		axisVec := refSub(end, start)
		length := math.Sqrt(refDot(axisVec, axisVec))
		if length == 0 {
			continue
		}
		u := refMul(axisVec, 1/length)
		w := refSub(o, start)
		du := refDot(d, u)
		wu := refDot(w, u)
		r := float64(cy.Radius)
		half := 0.5 * length

		considerCylPoint := func(t float64, part uint8) {
			if t < b.near || t > b.far {
				return
			}
			h := wu + t*du
			if h < -1e-9 || h > length+1e-9 {
				return
			}
			h = math.Max(0, math.Min(length, h))
			p := refAdd(o, refMul(d, t))
			axisPoint := refAdd(start, refMul(u, h))
			radial := refSub(p, axisPoint)
			if refDot(radial, radial) > (r+1e-9)*(r+1e-9) {
				return
			}
			var n [3]float64
			switch part {
			case 1:
				n = refMul(u, -1)
			case 2:
				n = u
			case 3:
				n = refMul(d, -1)
			default:
				n = refUnit(radial)
			}
			color := cy.ColorA
			if h >= half {
				color = cy.ColorB
			}
			consider(t, cy.PickID, refPack(color, refShade(n, b.light)))
		}

		if math.Abs(du) > 1e-12 {
			considerCylPoint(-wu/du, 1)
			considerCylPoint((length-wu)/du, 2)
		}
		wp := refSub(w, refMul(u, wu))
		dp := refSub(d, refMul(u, du))
		aq := refDot(dp, dp)
		bq := refDot(dp, wp)
		cq := refDot(wp, wp) - r*r
		if aq > 1e-14 {
			disc := bq*bq - aq*cq
			if disc >= 0 {
				sq := math.Sqrt(disc)
				considerCylPoint((-bq-sq)/aq, 0)
				considerCylPoint((-bq+sq)/aq, 0)
			}
		}
		pn := refSub(refAdd(o, refMul(d, b.near)), start)
		hn := refDot(pn, u)
		rn := refSub(pn, refMul(u, hn))
		if hn > 0 && hn < length && refDot(rn, rn) < r*r {
			considerCylPoint(b.near, 3)
		}
	}

	for i := range s.Lines {
		ln := &s.Lines[i]
		if ln.Flags&scene.FlagHidden != 0 || ln.WidthPx <= 0 {
			continue
		}
		a, c := refFromScene(ln.Start), refFromScene(ln.End)
		da := refDot(refSub(a, b.eye), b.forward)
		dc := refDot(refSub(c, b.eye), b.forward)
		lo, hi := 0.0, 1.0
		if math.Abs(dc-da) < 1e-12 {
			if da < b.near || da > b.far {
				continue
			}
		} else {
			s0 := (b.near - da) / (dc - da)
			s1 := (b.far - da) / (dc - da)
			lo = math.Max(lo, math.Min(s0, s1))
			hi = math.Min(hi, math.Max(s0, s1))
		}
		if lo > hi {
			continue
		}
		p0 := refAdd(a, refMul(refSub(c, a), lo))
		p1 := refAdd(a, refMul(refSub(c, a), hi))
		project := func(p [3]float64) (float64, float64, float64) {
			rel := refSub(p, b.eye)
			return (refDot(rel, b.right)/b.orthoW + 0.5) * float64(iw),
				(0.5 - refDot(rel, b.up)/b.orthoH) * float64(ih),
				refDot(rel, b.forward)
		}
		ax, ay, ad := project(p0)
		bx, by, bd := project(p1)
		dx, dy := bx-ax, by-ay
		segLen2 := dx*dx + dy*dy
		t := 0.0
		if segLen2 > 1e-12 {
			t = math.Max(0, math.Min(1, ((screenX-ax)*dx+(screenY-ay)*dy)/segLen2))
		}
		cx, cy := ax+t*dx, ay+t*dy
		distX, distY := screenX-cx, screenY-cy
		halfW := 0.5 * float64(ln.WidthPx) * (float64(iw) / float64(b.physW))
		if distX*distX+distY*distY <= halfW*halfW {
			depth := ad + t*(bd-ad)
			col := ln.Color
			if ln.TwoColor {
				mid := refMul(refAdd(a, c), 0.5)
				mx, my, _ := project(mid)
				if (screenX-mx)*dx+(screenY-my)*dy >= 0 {
					col = ln.ColorB
				}
			}
			consider(depth, ln.PickID, refPack(col, 1))
		}
	}
	return best
}
