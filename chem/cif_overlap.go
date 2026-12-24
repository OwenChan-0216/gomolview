package chem

import (
	"context"
	"fmt"
	"math"
)

const (
	maxDetailedOverlapDiagnostics = 100
	maxOverlapPairChecks          = 2_000_000
)

func appendSiteOverlapDiagnostics(ctx context.Context, diags []Diagnostic, atoms []Atom, lat Lattice) ([]Diagnostic, error) {
	if len(atoms) < 2 {
		return diags, nil
	}
	periodic := lat.Periodic
	pts := make([][3]float64, len(atoms))
	for i, a := range atoms {
		if a.HasFractional {
			pts[i] = a.Fractional
		} else {
			f, err := lat.CartesianToFractional(a.Position)
			if err != nil {
				return nil, fmt.Errorf("chem: cannot compute fractional position for overlap diagnostic: %w", err)
			}
			pts[i] = f
		}
	}
	g, err := newFracGrid(&lat, periodic, siteOverlapTolAng)
	if err != nil {
		return nil, err
	}

	tolSq := siteOverlapTolAng * siteOverlapTolAng
	const summaryKind = DiagnosticSiteOverlap
	detailed := 0
	total := 0
	pairChecks := 0
	scanTruncated := false

scanLoop:
	for i := 0; i < len(atoms); i++ {
		if i%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		for _, j := range g.neighbors(pts[i]) {
			pairChecks++
			if pairChecks > maxOverlapPairChecks {
				scanTruncated = true
				break scanLoop
			}
			if atoms[i].SourceSite == atoms[j].SourceSite || !conformersCompatible(atoms[i], atoms[j]) {
				continue
			}
			d2 := g.distanceSq(pts[i], pts[j])
			if d2 > tolSq {
				continue
			}
			total++
			if detailed < maxDetailedOverlapDiagnostics {
				dist := fmt.Sprintf("%.6g", math.Sqrt(math.Max(0, d2)))
				diags = append(diags, Diagnostic{
					Kind: summaryKind,
					Message: fmt.Sprintf("distinct source sites %d (%s) and %d (%s) have expanded positions within %.6g A (separation %s A) and are not merged; check duplicate sites or missing disorder labels",
						atoms[j].SourceSite, atoms[j].Label, atoms[i].SourceSite, atoms[i].Label, siteOverlapTolAng, dist),
				})
				detailed++
			}
		}
		g.add(pts[i], i)
	}
	if total > detailed {
		diags = append(diags, Diagnostic{
			Kind:    summaryKind,
			Message: fmt.Sprintf("site overlap diagnostics truncated: %d distinct-site close pairs found, showing %d", total, detailed),
		})
	}
	if scanTruncated {
		diags = append(diags, Diagnostic{
			Kind:    summaryKind,
			Message: fmt.Sprintf("site overlap scan truncated after %d neighbor checks for bounded parse time; overlaps are underreported", maxOverlapPairChecks),
		})
	}
	return diags, nil
}
