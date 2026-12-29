package raster

import (
	"context"
	"math"

	"github.com/OwenChan-0216/gomolview/internal/scene"
)

const (
	selectionInteriorWeight    uint32 = 41
	selectionRimWeight         uint32 = 215
	selectionSphereRimRatio           = 0.24
	selectionCylinderRimFacing        = 0.42
	selectionLineWeight        uint32 = 87
	selectionLineRimInnerRatio        = 0.45
	selectionLineRimWeight     uint32 = 230
)

var selectionGoldTable = func() [256]pixel {
	var table [256]pixel
	for i := range table {
		a := uint32(i)
		table[i] = pixel{
			r: uint8(a),
			g: uint8((a*199 + 127) / 255),
			b: uint8((a*41 + 127) / 255),
			a: uint8(a),
		}
	}
	return table
}()

func selectionSurfaceWeight(rim float64) uint32 {
	rim = min(1, max(0, rim))
	return selectionInteriorWeight + uint32(float64(selectionRimWeight-selectionInteriorWeight)*rim+0.5)
}

func makeSelectionColorTable(base pixel) [256]pixel {
	var table [256]pixel
	for i := range table {
		a := uint32(i)
		table[i] = pixel{
			r: uint8((a*uint32(base.r) + 127) / 255),
			g: uint8((a*uint32(base.g) + 127) / 255),
			b: uint8((a*uint32(base.b) + 127) / 255),
			a: uint8(a),
		}
	}
	return table
}

func mixSelectionGold(c pixel, weight uint32) pixel {
	return mixSelectionColor(c, weight, &selectionGoldTable)
}

func mixSelectionColor(c pixel, weight uint32, table *[256]pixel) pixel {
	gold := table[c.a]
	inv := 256 - weight
	return pixel{
		r: uint8((uint32(c.r)*inv + uint32(gold.r)*weight + 128) >> 8),
		g: uint8((uint32(c.g)*inv + uint32(gold.g)*weight + 128) >> 8),
		b: uint8((uint32(c.b)*inv + uint32(gold.b)*weight + 128) >> 8),
		a: c.a,
	}
}

func (r *Renderer) renderSelectedSphereRows(ctx context.Context, sp *scene.Sphere, basis viewBasis, iw, outerXMin, outerXMax, ymin, ymax int, lx, ly, lz float64, selTable *[256]pixel) error {
	cx, cy, cz := cameraCoords(basis, toVec3(sp.Center))
	radius := float64(sp.Radius)
	invOrthoW := 1 / basis.orthoW
	widthF := float64(iw)
	r2 := radius * radius
	invR := 1 / radius
	rimChord2 := r2 * selectionSphereRimRatio
	invRimChord2 := 1 / rimChord2
	baseCol := makeBaseShadeColor(sp.Color)
	near, far := basis.near, basis.far

	for y := ymin; y <= ymax; y++ {
		if (y-ymin)&7 == 7 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		oy := r.rowY[y]
		dy := oy - cy
		rem := r2 - dy*dy
		if rem < 0 {
			continue
		}
		halfX := math.Sqrt(rem)
		leftF := ((cx-halfX)*invOrthoW+0.5)*widthF - 0.5
		rightF := ((cx+halfX)*invOrthoW+0.5)*widthF - 0.5
		xmin := max(outerXMin, int(math.Ceil(leftF))-1)
		xmax := min(outerXMax, int(math.Floor(rightF))+1)
		if xmin > xmax {
			continue
		}
		xs := r.colX[xmin : xmax+1]
		depths := r.depth[y*iw+xmin : y*iw+xmax+1]
		colors := r.pixels[y*iw+xmin : y*iw+xmax+1]
		for j, ox := range xs {
			dx := ox - cx
			chord2 := rem - dx*dx
			if chord2 < 0 {
				continue
			}
			root := math.Sqrt(chord2)
			t0 := cz - root
			t1 := cz + root
			t := t0
			nearSlice := false
			if t < near {
				t = near
				nearSlice = true
			}
			if t > t1 || t > far {
				continue
			}
			tf := float32(t)
			if tf >= depths[j] {
				continue
			}
			dz := t - cz
			invN := invR
			if nearSlice {
				invN = 1 / math.Sqrt(dx*dx+dy*dy+dz*dz)
			}
			dotL := (dx*lx + dy*ly + dz*lz) * invN
			col := baseCol.shade(shadeFromDot(dotL))
			weight := selectionInteriorWeight
			if chord2 < rimChord2 {
				weight = selectionSurfaceWeight(1 - chord2*invRimChord2)
			}
			colors[j] = mixSelectionColor(col, weight, selTable)
			depths[j] = tf
		}
	}
	return ctx.Err()
}

func (r *Renderer) renderSelectedCylinderRows(ctx context.Context, cy *scene.Cylinder, g cylinderGeom, basis viewBasis, iw, outerXMin, outerXMax, ymin, ymax int, lx, ly, lz float64, selTable *[256]pixel) error {
	sx, sy, _ := cameraCoords(basis, toVec3(cy.Start))
	ex, ey, _ := cameraCoords(basis, toVec3(cy.End))
	radius := float64(cy.Radius)
	invOrthoW := 1 / basis.orthoW
	widthF := float64(iw)
	colA := makeBaseShadeColor(cy.ColorA)
	colB := makeBaseShadeColor(cy.ColorB)
	axisDotL := g.ux*lx + g.uy*ly + g.uz*lz
	shadeStartCap := shadeFromDot(-axisDotL)
	shadeEndCap := shadeFromDot(axisDotL)
	shadeNear := shadeFromDot(-lz)
	dxLat := ex - sx
	dyLat := ey - sy
	segLatLen := math.Sqrt(dxLat*dxLat + dyLat*dyLat)
	invRadius := 1 / radius
	near, far := basis.near, basis.far

	for y := ymin; y <= ymax; y++ {
		if (y-ymin)&7 == 7 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		oy := r.rowY[y]
		rowLoW, rowHiW, rowOK := capsuleRowRange(oy, sx, sy, ex, ey, radius, segLatLen)
		if !rowOK {
			continue
		}
		leftF := (rowLoW*invOrthoW+0.5)*widthF - 0.5
		rightF := (rowHiW*invOrthoW+0.5)*widthF - 0.5
		xmin := max(outerXMin, int(math.Ceil(leftF))-1)
		xmax := min(outerXMax, int(math.Floor(rightF))+1)
		if xmin > xmax {
			continue
		}
		xs := r.colX[xmin : xmax+1]
		depths := r.depth[y*iw+xmin : y*iw+xmax+1]
		colors := r.pixels[y*iw+xmin : y*iw+xmax+1]
		for j, ox := range xs {
			t, h, part, hitOK := g.intersect(ox, oy, near, far)
			if !hitOK {
				continue
			}
			tf := float32(t)
			if tf >= depths[j] {
				continue
			}
			var col baseShadeColor
			var shade float64
			rim := 0.0
			if h < g.halfLength {
				col = colA
			} else {
				col = colB
			}
			switch part {
			case hitStartCap:
				shade = shadeStartCap
			case hitEndCap:
				shade = shadeEndCap
			case hitNearClip:
				shade = shadeNear
			default:
				nx := ox - (g.sx + h*g.ux)
				ny := oy - (g.sy + h*g.uy)
				nz := t - (g.sz + h*g.uz)
				n2 := nx*nx + ny*ny + nz*nz
				if n2 > 1e-24 {
					dotL := (nx*lx + ny*ly + nz*lz) / math.Sqrt(n2)
					shade = shadeFromDot(dotL)
				} else {
					shade = shadeNear
				}
				facing := -nz * invRadius
				rim = max(0, (selectionCylinderRimFacing-facing)/selectionCylinderRimFacing)
			}
			weight := selectionInteriorWeight
			if rim > 0 {
				weight = selectionSurfaceWeight(rim)
			}
			colors[j] = mixSelectionColor(col.shade(shade), weight, selTable)
			depths[j] = tf
		}
	}
	return ctx.Err()
}

type linePaint struct {
	colA, colB pixel
	midX, midY float64
	twoColor   bool
}

func (p linePaint) colorAt(px, py, dx, dy float64) pixel {
	if p.twoColor && (px-p.midX)*dx+(py-p.midY)*dy >= 0 {
		return p.colB
	}
	return p.colA
}

func (r *Renderer) renderSelectedLineRows(ctx context.Context, widthPx float32, paint linePaint, iw, physW, xmin, xmax, ymin, ymax int, ax, ay, ad, bx, by, bd float64, selTable *[256]pixel) error {
	dx, dy := bx-ax, by-ay
	segLen2 := dx*dx + dy*dy
	halfW := 0.5 * float64(widthPx) * (float64(iw) / float64(physW))
	halfW2 := halfW * halfW
	rimInner2 := halfW2 * selectionLineRimInnerRatio
	segLen := math.Sqrt(segLen2)
	invSegLen2 := 0.0
	if segLen2 > 1e-12 {
		invSegLen2 = 1 / segLen2
	}
	for y := ymin; y <= ymax; y++ {
		if (y-ymin)&15 == 15 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		py := float64(y) + 0.5
		rowLo, rowHi, rowOK := capsuleRowRange(py, ax, ay, bx, by, halfW, segLen)
		if !rowOK {
			continue
		}
		xStart := max(xmin, int(math.Ceil(rowLo-0.5))-1)
		xEnd := min(xmax, int(math.Floor(rowHi-0.5))+1)
		if xStart > xEnd {
			continue
		}
		depths := r.depth[y*iw+xStart : y*iw+xEnd+1]
		colors := r.pixels[y*iw+xStart : y*iw+xEnd+1]
		for j := range depths {
			px := float64(xStart+j) + 0.5
			t := 0.0
			if segLen2 > 1e-12 {
				t = min(1, max(0, ((px-ax)*dx+(py-ay)*dy)*invSegLen2))
			}
			cx, cy := ax+t*dx, ay+t*dy
			distX, distY := px-cx, py-cy
			dist2 := distX*distX + distY*distY
			if dist2 > halfW2 {
				continue
			}
			depth := ad + t*(bd-ad)
			if float32(depth) < depths[j] {
				weight := selectionLineWeight
				if dist2 > rimInner2 {
					weight = selectionLineRimWeight
				}
				colors[j] = mixSelectionColor(paint.colorAt(px, py, dx, dy), weight, selTable)
				depths[j] = float32(depth)
			}
		}
	}
	return ctx.Err()
}
