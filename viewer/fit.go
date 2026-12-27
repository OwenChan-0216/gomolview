package viewer

import (
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

const (
	fitViewportMargin   = 1.2
	minFitOrthoHeight   = 0.05
	maxFitOrthoHeight   = 1e6
	minFitNear          = 0.001
	maxFitClip          = 1e30
	minFitEyeTargetDist = 0.5
)

type fitVec [3]float64

func fitVecFromScene(v scene.Vec3) fitVec {
	return fitVec{float64(v[0]), float64(v[1]), float64(v[2])}
}

func fitVecToViewer(v fitVec) Vec3 {
	clamp := func(x float64) float32 {
		if math.IsNaN(x) {
			return 0
		}
		const maxCoord = float64(math.MaxFloat32) * 0.5
		return float32(min(max(x, -maxCoord), maxCoord))
	}
	return Vec3{clamp(v[0]), clamp(v[1]), clamp(v[2])}
}

func (v fitVec) add(o fitVec) fitVec { return fitVec{v[0] + o[0], v[1] + o[1], v[2] + o[2]} }

func (v fitVec) sub(o fitVec) fitVec { return fitVec{v[0] - o[0], v[1] - o[1], v[2] - o[2]} }

func (v fitVec) scale(s float64) fitVec { return fitVec{v[0] * s, v[1] * s, v[2] * s} }

func (v fitVec) dot(o fitVec) float64 { return v[0]*o[0] + v[1]*o[1] + v[2]*o[2] }

func (v fitVec) length() float64 { return math.Sqrt(v.dot(v)) }

func (v fitVec) cross(o fitVec) fitVec {
	return fitVec{
		v[1]*o[2] - v[2]*o[1],
		v[2]*o[0] - v[0]*o[2],
		v[0]*o[1] - v[1]*o[0],
	}
}

func (v fitVec) finite() bool {
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

func (v fitVec) norm() fitVec {
	l := math.Sqrt(v.dot(v))
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fitVec{}
	}
	return v.scale(1 / l)
}

func fitAspect(width, height float32) float64 {
	w, h := float64(width), float64(height)
	if !(w > 0) || !(h > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) {
		return 1
	}
	a := w / h
	if math.IsNaN(a) || math.IsInf(a, 0) || a <= 0 {
		return 1
	}
	return min(max(a, 1e-4), 1e4)
}

// DefaultCamera returns the default hard-reset camera for the currently
// compiled scene without mutating the session. It is the exact camera that
// FitCamera would install.
func (s *Session) DefaultCamera() Camera {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.scene == nil {
		return fitSceneCamera(&scene.Scene{})
	}
	return fitSceneCamera(s.scene)
}

// FittedCamera returns the viewport-aware fit of the current camera direction
// to width and height (in DIPs) without mutating the session. It is the exact
// camera that FitCameraToViewport would install for the same inputs. Non-positive
// or non-finite dimensions use a 1:1 aspect ratio.
func (s *Session) FittedCamera(width, height float32) Camera {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fitSceneCameraViewport(s.scene, s.camera, width, height)
}

// FitCameraToViewport fits the currently compiled scene into the viewport
// aspect ratio given by width and height (in DIPs; only the ratio matters, so
// device pixel ratio does not affect the result) without rebuilding geometry.
// It keeps the camera's viewing direction (forward) and up orientation while
// translating Target and Eye to center the projected bounds, adjusting
// OrthoHeight with a 20% margin, and enclosing visible sphere, cylinder, and
// line geometry in Near and Far. Hidden primitives (FlagHidden) are skipped.
// Non-positive or non-finite width or height fall back to a 1:1 aspect ratio.
// Projection, style, and selection are left unchanged; on an empty scene the
// current OrthoHeight (or a safe default) and Target are kept.
func (s *Session) FitCameraToViewport(width, height float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	camera := fitSceneCameraViewport(s.scene, s.camera, width, height)
	if s.camera == camera {
		return
	}
	s.camera = camera
	s.revision++
}

func fitSceneCameraViewport(sc *scene.Scene, cam Camera, width, height float32) Camera {
	aspect := fitAspect(width, height)

	upHint := fitVec{float64(cam.Up[0]), float64(cam.Up[1]), float64(cam.Up[2])}.norm()
	if upHint == (fitVec{}) {
		upHint = fitVec{0, 1, 0}
	}
	target0 := fitVec{float64(cam.Target[0]), float64(cam.Target[1]), float64(cam.Target[2])}
	eye0 := fitVec{float64(cam.Eye[0]), float64(cam.Eye[1]), float64(cam.Eye[2])}
	forward := target0.sub(eye0).norm()
	if forward == (fitVec{}) || !forward.finite() {
		forward = fitVec{0, 0, -1}
	}
	right := forward.cross(upHint).norm()
	if right == (fitVec{}) {
		fallback := fitVec{1, 0, 0}
		if math.Abs(forward[0]) > 0.9 {
			fallback = fitVec{0, 0, 1}
		}
		right = forward.cross(fallback).norm()
	}
	up := right.cross(forward).norm()
	cam.Up = fitVecToViewer(up)

	// Scene coordinates are relative to the scene origin and stay small, so
	// projecting around (0,0,0) avoids cancellation even for distant cameras.
	ref := fitVec{}

	var minU, maxU, minV, maxV, minW, maxW float64
	found := false
	include := func(p scene.Vec3, radius float32) {
		pt := fitVecFromScene(p)
		r := max(0, float64(radius))
		if !pt.finite() || math.IsNaN(r) || math.IsInf(r, 0) {
			return
		}
		rel := pt.sub(ref)
		u, v, w := rel.dot(right), rel.dot(up), rel.dot(forward)
		if !found {
			minU, maxU = u-r, u+r
			minV, maxV = v-r, v+r
			minW, maxW = w-r, w+r
			found = true
			return
		}
		minU, maxU = min(minU, u-r), max(maxU, u+r)
		minV, maxV = min(minV, v-r), max(maxV, v+r)
		minW, maxW = min(minW, w-r), max(maxW, w+r)
	}
	if sc != nil {
		for _, sp := range sc.Spheres {
			if sp.Flags&scene.FlagHidden == 0 {
				include(sp.Center, sp.Radius)
			}
		}
		for _, cy := range sc.Cylinders {
			if cy.Flags&scene.FlagHidden == 0 {
				include(cy.Start, cy.Radius)
				include(cy.End, cy.Radius)
			}
		}
		for _, ln := range sc.Lines {
			if ln.Flags&scene.FlagHidden == 0 {
				include(ln.Start, 0)
				include(ln.End, 0)
			}
		}
	}

	offset := eye0.sub(target0)
	eyeDist := offset.length()
	if !offset.finite() || eyeDist < minFitEyeTargetDist || math.IsInf(eyeDist, 0) {
		eyeDist = 0
	}

	if !found {
		if eyeDist == 0 {
			eyeDist = 20
		}
		eyeDist = min(max(eyeDist, 1), 1000)
		newTarget := target0
		cam.Target = fitVecToViewer(newTarget)
		cam.Eye = fitVecToViewer(newTarget.add(forward.scale(-eyeDist)))
		if cam.OrthoHeight <= 0 || math.IsNaN(float64(cam.OrthoHeight)) || math.IsInf(float64(cam.OrthoHeight), 0) {
			cam.OrthoHeight = 10
		}
		near, far := float64(cam.Near), float64(cam.Far)
		if near <= 0 || math.IsNaN(near) || math.IsInf(near, 0) ||
			far <= near || math.IsNaN(far) || math.IsInf(far, 0) || far-near < near*1e-6 {
			n := max(minFitNear, eyeDist*0.1)
			nf := float32(n)
			ff := float32(max(n*4, n+100))
			if ff <= nf {
				ff = nf * 2
			}
			cam.Near, cam.Far = nf, ff
		}
		return cam
	}

	midU, midV, midW := (minU+maxU)/2, (minV+maxV)/2, (minW+maxW)/2
	spanU, spanV, spanW := max(0, maxU-minU), max(0, maxV-minV), max(0, maxW-minW)
	newTarget := ref.add(right.scale(midU)).add(up.scale(midV)).add(forward.scale(midW))

	orthoH := math.Max(spanV, spanU/aspect) * fitViewportMargin
	if math.IsNaN(orthoH) || math.IsInf(orthoH, 0) {
		orthoH = 10
	}
	orthoH = min(max(orthoH, minFitOrthoHeight), maxFitOrthoHeight)

	// Orthographic framing does not depend on eye distance, so keep the Eye
	// far enough behind the depth span for a positive Near plane while bounding
	// it to keep Near and Far well separated in float32.
	halfDepth := spanW / 2
	depthPad := math.Max(1, spanW*0.25)
	minEyeDist := halfDepth + depthPad + minFitNear
	maxEyeDist := math.Max(50, halfDepth*8+depthPad*16)
	eyeDist = min(max(eyeDist, minEyeDist), maxEyeDist)
	nf64 := min(max(minFitNear, eyeDist-halfDepth-depthPad), maxFitClip)
	if math.IsNaN(nf64) || nf64 < minFitNear {
		nf64 = minFitNear
	}
	ff64 := min(max(eyeDist+halfDepth+depthPad, nf64*1.5+10), maxFitClip)
	if math.IsNaN(ff64) || ff64 <= nf64 {
		ff64 = min(maxFitClip, nf64*4)
	}
	nf := float32(nf64)
	ff := float32(ff64)
	if ff <= nf {
		ff = nf * 2
	}

	cam.Target = fitVecToViewer(newTarget)
	cam.Eye = fitVecToViewer(newTarget.add(forward.scale(-eyeDist)))
	cam.OrthoHeight = float32(orthoH)
	cam.Near = nf
	cam.Far = ff
	return cam
}
