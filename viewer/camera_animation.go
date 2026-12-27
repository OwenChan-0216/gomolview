package viewer

import "math"

// InterpolateCamera interpolates between from and to along the shortest
// rotational path. It returns from for t <= 0 (or NaN) and to for t >= 1
// exactly. Interior frames translate Target linearly, log-interpolate positive
// scales (eye-target distance and OrthoHeight), slerp the orientation
// quaternion with hemisphere correction, and keep Up orthogonal to Eye-Target
// with finite, separated Near and Far planes.
func InterpolateCamera(from, to Camera, t float64) Camera {
	if math.IsNaN(t) || t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}

	p0 := sanitizeInterpCamera(from)
	p1 := sanitizeInterpCamera(to)
	q0 := quatFromBasis(p0.right, p0.up, p0.forward.scale(-1))
	q1 := quatFromBasis(p1.right, p1.up, p1.forward.scale(-1))
	q := quatSlerp(q0, q1, t)
	_, up, back := quatBasis(q)
	forward := back.scale(-1)

	target := p0.target.scale(1 - t).add(p1.target.scale(t))
	dist := math.Exp(lerpFloat(math.Log(p0.dist), math.Log(p1.dist), t))
	dist = max(dist, minFitEyeTargetDist)

	targetV := fitVecToViewer(target)
	eyeVec := target.add(forward.scale(-dist))
	eyeV := fitVecToViewer(eyeVec)
	if fitVecFromViewer(eyeV).sub(fitVecFromViewer(targetV)).length() < minFitEyeTargetDist {
		span := maxAbsComponent(targetV) * 1e-5
		dist = max(dist, span, minFitEyeTargetDist*4)
		eyeV = fitVecToViewer(fitVecFromViewer(targetV).add(forward.scale(-dist)))
	}
	eyeF := fitVecFromViewer(eyeV)
	targetF := fitVecFromViewer(targetV)
	actualForward := targetF.sub(eyeF).norm()
	if actualForward == (fitVec{}) {
		actualForward = forward
		eyeF = targetF.sub(actualForward.scale(max(dist, 1)))
		eyeV = fitVecToViewer(eyeF)
		eyeF = fitVecFromViewer(eyeV)
		actualForward = targetF.sub(eyeF).norm()
	}

	upOrtho := up.sub(actualForward.scale(up.dot(actualForward))).norm()
	if upOrtho == (fitVec{}) {
		upOrtho = fallbackUpForForward(actualForward)
	}
	orthoH := math.Exp(lerpFloat(math.Log(p0.orthoH), math.Log(p1.orthoH), t))
	orthoH = min(max(orthoH, minFitOrthoHeight), maxFitOrthoHeight)

	near := math.Exp(lerpFloat(math.Log(p0.near), math.Log(p1.near), t))
	far := math.Exp(lerpFloat(math.Log(p0.far), math.Log(p1.far), t))
	near = min(max(near, minFitNear), maxFitClip*1e-3)
	if !(far > near*1.0001) || math.IsInf(far, 0) || math.IsNaN(far) {
		far = min(near*2+10, maxFitClip)
	}
	far = min(max(far, near*1.001+0.01), maxFitClip)
	if far <= near {
		near = far * 0.5
	}

	projection := p0.projection
	if t >= 0.5 {
		projection = p1.projection
	}
	fov := lerpFloat(p0.fovY, p1.fovY, t)

	return Camera{
		Projection:  projection,
		Eye:         fitVecToViewer(eyeF),
		Target:      fitVecToViewer(targetF),
		Up:          fitVecToViewer(upOrtho),
		OrthoHeight: float32(orthoH),
		FovY:        float32(min(max(fov, 1e-3), math.Pi-1e-3)),
		Near:        float32(near),
		Far:         float32(far),
	}
}

type interpPose struct {
	projection    Projection
	target, right fitVec
	forward, up   fitVec
	dist, orthoH  float64
	near, far     float64
	fovY          float64
}

func sanitizeInterpCamera(cam Camera) interpPose {
	eye := finiteFitVec(fitVecFromViewer(cam.Eye), fitVec{0, 0, 20})
	target := finiteFitVec(fitVecFromViewer(cam.Target), fitVec{})
	forward := target.sub(eye).norm()
	if forward == (fitVec{}) {
		forward = fitVec{0, 0, -1}
	}
	upHint := finiteFitVec(fitVecFromViewer(cam.Up), fitVec{0, 1, 0}).norm()
	if upHint == (fitVec{}) {
		upHint = fitVec{0, 1, 0}
	}
	right := forward.cross(upHint).norm()
	if right == (fitVec{}) {
		right = forward.cross(fallbackSideForForward(forward)).norm()
	}
	up := right.cross(forward).norm()
	dist := eye.sub(target).length()
	if !isFiniteFloat(dist) || dist < minFitEyeTargetDist {
		dist = 20
	}
	orthoH := float64(cam.OrthoHeight)
	if !isFiniteFloat(orthoH) || orthoH <= 0 {
		orthoH = 10
	}
	orthoH = min(max(orthoH, minFitOrthoHeight), maxFitOrthoHeight)

	near := float64(cam.Near)
	if !isFiniteFloat(near) || near <= 0 {
		near = max(minFitNear, min(dist*0.05, maxFitClip*1e-4))
	}
	near = min(max(near, minFitNear), maxFitClip*1e-3)
	far := float64(cam.Far)
	if !isFiniteFloat(far) || far <= near*1.0001 {
		far = min(max(near*4, near+100), maxFitClip)
	}
	far = min(max(far, near*1.001+0.01), maxFitClip)

	fovY := float64(cam.FovY)
	if !isFiniteFloat(fovY) || fovY <= 0 || fovY >= math.Pi {
		fovY = math.Pi / 4
	}
	return interpPose{
		projection: cam.Projection,
		target:     target,
		right:      right,
		forward:    forward,
		up:         up,
		dist:       dist,
		orthoH:     orthoH,
		near:       near,
		far:        far,
		fovY:       fovY,
	}
}

func fitVecFromViewer(v Vec3) fitVec {
	return fitVec{float64(v[0]), float64(v[1]), float64(v[2])}
}

func finiteFitVec(v, fallback fitVec) fitVec {
	if !v.finite() {
		return fallback
	}
	return v
}

func isFiniteFloat(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func maxAbsComponent(v Vec3) float64 {
	m := 0.0
	for _, x := range v {
		m = math.Max(m, math.Abs(float64(x)))
	}
	return m
}

func fallbackSideForForward(forward fitVec) fitVec {
	fallback := fitVec{1, 0, 0}
	if math.Abs(forward[0]) > 0.9 {
		fallback = fitVec{0, 0, 1}
	}
	return fallback
}

func fallbackUpForForward(forward fitVec) fitVec {
	right := forward.cross(fallbackSideForForward(forward)).norm()
	return right.cross(forward).norm()
}

func lerpFloat(a, b, t float64) float64 { return a*(1-t) + b*t }

type cameraQuat struct{ x, y, z, w float64 }

func (q cameraQuat) norm() cameraQuat {
	l := math.Sqrt(q.x*q.x + q.y*q.y + q.z*q.z + q.w*q.w)
	if l < 1e-15 || !isFiniteFloat(l) {
		return cameraQuat{w: 1}
	}
	return cameraQuat{q.x / l, q.y / l, q.z / l, q.w / l}
}

func (q cameraQuat) dot(o cameraQuat) float64 {
	return q.x*o.x + q.y*o.y + q.z*o.z + q.w*o.w
}

func (q cameraQuat) negate() cameraQuat {
	return cameraQuat{-q.x, -q.y, -q.z, -q.w}
}

func quatFromBasis(right, up, back fitVec) cameraQuat {
	m00, m01, m02 := right[0], up[0], back[0]
	m10, m11, m12 := right[1], up[1], back[1]
	m20, m21, m22 := right[2], up[2], back[2]
	trace := m00 + m11 + m22
	var q cameraQuat
	switch {
	case trace > 0:
		s := math.Sqrt(trace+1) * 2
		q = cameraQuat{(m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s, 0.25 * s}
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1+m00-m11-m22) * 2
		q = cameraQuat{0.25 * s, (m01 + m10) / s, (m02 + m20) / s, (m21 - m12) / s}
	case m11 > m22:
		s := math.Sqrt(1+m11-m00-m22) * 2
		q = cameraQuat{(m01 + m10) / s, 0.25 * s, (m12 + m21) / s, (m02 - m20) / s}
	default:
		s := math.Sqrt(1+m22-m00-m11) * 2
		q = cameraQuat{(m02 + m20) / s, (m12 + m21) / s, 0.25 * s, (m10 - m01) / s}
	}
	return q.norm()
}

func quatBasis(q cameraQuat) (right, up, back fitVec) {
	q = q.norm()
	xx, yy, zz := q.x*q.x, q.y*q.y, q.z*q.z
	xy, xz, yz := q.x*q.y, q.x*q.z, q.y*q.z
	xw, yw, zw := q.x*q.w, q.y*q.w, q.z*q.w
	right = fitVec{1 - 2*(yy+zz), 2 * (xy + zw), 2 * (xz - yw)}
	up = fitVec{2 * (xy - zw), 1 - 2*(xx+zz), 2 * (yz + xw)}
	back = fitVec{2 * (xz + yw), 2 * (yz - xw), 1 - 2*(xx+yy)}
	return right.norm(), up.norm(), back.norm()
}

func quatSlerp(q0, q1 cameraQuat, t float64) cameraQuat {
	q0, q1 = q0.norm(), q1.norm()
	dot := q0.dot(q1)
	if dot < 0 {
		q1 = q1.negate()
		dot = -dot
	}
	dot = min(max(dot, -1), 1)
	if dot > 0.9995 {
		q := cameraQuat{
			lerpFloat(q0.x, q1.x, t),
			lerpFloat(q0.y, q1.y, t),
			lerpFloat(q0.z, q1.z, t),
			lerpFloat(q0.w, q1.w, t),
		}
		return q.norm()
	}
	theta0 := math.Acos(dot)
	sin0 := math.Sin(theta0)
	if sin0 < 1e-12 {
		return q0
	}
	a := math.Sin((1-t)*theta0) / sin0
	b := math.Sin(t*theta0) / sin0
	return cameraQuat{
		q0.x*a + q1.x*b,
		q0.y*a + q1.y*b,
		q0.z*a + q1.z*b,
		q0.w*a + q1.w*b,
	}.norm()
}
