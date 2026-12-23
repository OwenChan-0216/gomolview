package chem

import (
	"errors"
	"math"
)

// NewLattice constructs a crystallographic lattice from cell lengths a, b, c in
// Angstroms and angles alpha, beta, gamma in degrees, with all three directions
// periodic. Lattice vector A lies along +x, B lies in the xy plane, and C has a
// positive z component (standard crystallographic orientation). Lengths must be
// positive and finite, angles must lie strictly between 0 and 180 degrees, and
// the resulting unit cell must have positive finite volume.
func NewLattice(a, b, c, alpha, beta, gamma float64) (Lattice, error) {
	vals := []float64{a, b, c, alpha, beta, gamma}
	for _, v := range vals {
		if !isFinite(v) {
			return Lattice{}, errors.New("chem: cell parameters must be finite")
		}
	}
	if a <= 0 || b <= 0 || c <= 0 {
		return Lattice{}, errors.New("chem: cell lengths must be positive")
	}
	if alpha <= 0 || alpha >= 180 || beta <= 0 || beta >= 180 || gamma <= 0 || gamma >= 180 {
		return Lattice{}, errors.New("chem: cell angles must be strictly between 0 and 180 degrees")
	}

	const degToRad = math.Pi / 180.0
	alphaR := alpha * degToRad
	betaR := beta * degToRad
	gammaR := gamma * degToRad
	sinGamma := math.Sin(gammaR)
	if math.Abs(sinGamma) < 1e-12 {
		return Lattice{}, errors.New("chem: gamma produces a degenerate cell")
	}

	avec := Vec3{a, 0, 0}
	bvec := Vec3{b * math.Cos(gammaR), b * sinGamma, 0}
	cx := c * math.Cos(betaR)
	cy := c * (math.Cos(alphaR) - math.Cos(betaR)*math.Cos(gammaR)) / sinGamma
	czSq := c*c - cx*cx - cy*cy
	if czSq <= 0 || !isFinite(czSq) {
		return Lattice{}, errors.New("chem: cell angles produce a degenerate or non-positive volume cell")
	}
	cvec := Vec3{cx, cy, math.Sqrt(czSq)}
	vol := dot3(avec, cross3(bvec, cvec))
	if math.Abs(vol) <= 1e-15*a*b*c {
		return Lattice{}, errors.New("chem: cell volume is too close to degenerate")
	}

	return Lattice{A: avec, B: bvec, C: cvec, Periodic: [3]bool{true, true, true}}, nil
}

// FractionalToCartesian converts lattice coordinates f to Cartesian Angstroms as
// f[0]*A + f[1]*B + f[2]*C. The result is finite for finite inputs of finite
// lattices.
func (l Lattice) FractionalToCartesian(f Fractional) Vec3 {
	return Vec3{
		f[0]*l.A[0] + f[1]*l.B[0] + f[2]*l.C[0],
		f[0]*l.A[1] + f[1]*l.B[1] + f[2]*l.C[1],
		f[0]*l.A[2] + f[1]*l.B[2] + f[2]*l.C[2],
	}
}

// CartesianToFractional converts a Cartesian vector in Angstroms to lattice
// coordinates. It returns an error if the three lattice vectors are collinear,
// coplanar, or singular to floating-point precision.
func (l Lattice) CartesianToFractional(p Vec3) (Fractional, error) {
	det := dot3(l.A, cross3(l.B, l.C))
	scale := norm3(l.A) * norm3(l.B) * norm3(l.C)
	if scale == 0 || !isFinite(det) || math.Abs(det) <= 1e-15*scale {
		return Fractional{}, errors.New("chem: lattice vectors are degenerate and cannot be inverted")
	}
	return Fractional{
		dot3(p, cross3(l.B, l.C)) / det,
		dot3(l.A, cross3(p, l.C)) / det,
		dot3(l.A, cross3(l.B, p)) / det,
	}, nil
}

// reciprocalMetrics holds 1/h_k for each lattice axis k, where h_k is the
// perpendicular spacing between lattice planes normal to reciprocal vector k.
// For a displacement v in Cartesian Angstroms with lattice coordinates f,
// f_k = dot(v, recip_k) so |f_k| <= |v| * (1/h_k) whenever |v| <= r.
type reciprocalMetrics struct {
	invPlaneHeight [3]float64
}

func computeReciprocalMetrics(l Lattice) (reciprocalMetrics, error) {
	vol := dot3(l.A, cross3(l.B, l.C))
	scale := norm3(l.A) * norm3(l.B) * norm3(l.C)
	if scale == 0 || !isFinite(vol) || math.Abs(vol) <= 1e-15*scale {
		return reciprocalMetrics{}, errors.New("chem: lattice is too close to degenerate for periodic neighbor search")
	}
	// Reciprocal vectors (no 2*pi factor) satisfy dot(a_j, a*_k) = delta_jk.
	// Their Cartesian norm is 1/h_k.
	invA := norm3(cross3(l.B, l.C)) / math.Abs(vol)
	invB := norm3(cross3(l.C, l.A)) / math.Abs(vol)
	invC := norm3(cross3(l.A, l.B)) / math.Abs(vol)
	return reciprocalMetrics{invPlaneHeight: [3]float64{invA, invB, invC}}, nil
}

func dot3(a, b Vec3) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cross3(a, b Vec3) Vec3 {
	return Vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func norm3(v Vec3) float64 {
	return math.Sqrt(dot3(v, v))
}

func wrapUnit(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 || w < 0 {
		return 0
	}
	return w
}
