package chem

import (
	"math"
)

// fracGrid indexes points in fractional lattice coordinates (or Cartesian
// coordinates when cell is nil) so that metric neighbors within radius can be
// found from 27 adjacent buckets. Periodic bucket indices wrap modulo nb.
type fracGrid struct {
	cell    *Lattice
	nb      [3]int
	bwidth  [3]float64
	buckets map[[3]int][]int
	scratch []int
}

func newFracGrid(cell *Lattice, periodic [3]bool, radius float64) (fracGrid, error) {
	g := fracGrid{
		buckets: make(map[[3]int][]int),
	}
	for k := 0; k < 3; k++ {
		g.bwidth[k] = radius
	}
	if cell != nil {
		rec, err := computeReciprocalMetrics(*cell)
		if err != nil {
			return fracGrid{}, err
		}
		for k := 0; k < 3; k++ {
			w := radius * rec.invPlaneHeight[k]
			if !isFinite(w) || w <= 0 {
				w = radius
			}
			if periodic[k] {
				n := int(math.Floor(1 / w))
				if n < 3 {
					n = 3
				}
				if n > 1_000_000 {
					n = 1_000_000
				}
				g.nb[k] = n
				g.bwidth[k] = 1 / float64(n)
			} else {
				g.bwidth[k] = w
			}
		}
	}
	return g, nil
}

func (g *fracGrid) bucketKey(p [3]float64) [3]int {
	var key [3]int
	for k := 0; k < 3; k++ {
		v := int(math.Floor(p[k] / g.bwidth[k]))
		if g.nb[k] > 0 {
			v %= g.nb[k]
			if v < 0 {
				v += g.nb[k]
			}
		}
		key[k] = v
	}
	return key
}

func (g *fracGrid) neighbors(p [3]float64) []int {
	center := g.bucketKey(p)
	g.scratch = g.scratch[:0]
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				off := [3]int{dx, dy, dz}
				var key [3]int
				for k := 0; k < 3; k++ {
					q := center[k] + off[k]
					if g.nb[k] > 0 {
						q %= g.nb[k]
						if q < 0 {
							q += g.nb[k]
						}
					}
					key[k] = q
				}
				g.scratch = append(g.scratch, g.buckets[key]...)
			}
		}
	}
	return g.scratch
}

func (g *fracGrid) add(p [3]float64, idx int) {
	key := g.bucketKey(p)
	g.buckets[key] = append(g.buckets[key], idx)
}

func (g *fracGrid) distanceSq(p, q [3]float64) float64 {
	var d [3]float64
	for k := 0; k < 3; k++ {
		d[k] = p[k] - q[k]
		if g.nb[k] > 0 {
			d[k] -= math.Round(d[k])
		}
	}
	if g.cell != nil {
		v := g.cell.FractionalToCartesian(d)
		return dot3(v, v)
	}
	return d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
}
