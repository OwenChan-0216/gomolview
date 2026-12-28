package mygoview

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/trajectory"
)

const (
	optimizationChartHeight   float32 = 96
	gradientLogRatioThreshold float64 = 50.0
)

type optimizationSeries struct {
	values     []float64
	present    []bool
	count      int
	rawMin     float64
	rawMax     float64
	domainLo   float64
	domainHi   float64
	logScale   bool
	isGradient bool
}

func newOptimizationSeries(frames []trajectory.Frame, maxGradient bool) optimizationSeries {
	s := optimizationSeries{
		values:     make([]float64, len(frames)),
		present:    make([]bool, len(frames)),
		isGradient: maxGradient,
	}
	for i, f := range frames {
		if maxGradient {
			if !f.HasMaxGradient || !finiteChartValue(f.MaxGradient) || f.MaxGradient < 0 {
				continue
			}
			s.values[i] = f.MaxGradient
		} else {
			if (!f.HasEnergy && f.Energy == 0) || !finiteChartValue(f.Energy) {
				continue
			}
			s.values[i] = f.Energy
		}
		s.present[i] = true
		if s.count == 0 || s.values[i] < s.rawMin {
			s.rawMin = s.values[i]
		}
		if s.count == 0 || s.values[i] > s.rawMax {
			s.rawMax = s.values[i]
		}
		s.count++
	}
	if s.count == 0 {
		return s
	}
	if maxGradient && s.rawMin > 0 && s.rawMax/s.rawMin >= gradientLogRatioThreshold && finiteChartValue(s.rawMax/s.rawMin) {
		s.logScale = true
	}
	tMin := s.scaleValue(s.rawMin)
	tMax := s.scaleValue(s.rawMax)
	pad := (tMax - tMin) * 0.08
	if pad <= 0 || !finiteChartValue(pad) {
		base := math.Abs(tMin)
		if base < 1 {
			base = 1
		}
		pad = base * 0.02
		if maxGradient && !s.logScale {
			pad = math.Max(math.Abs(tMin)*0.2, 1e-6)
		}
	}
	s.domainLo = tMin - pad
	s.domainHi = tMax + pad
	if maxGradient && !s.logScale {
		s.domainLo = math.Max(0, tMin-pad)
	}
	if !finiteChartValue(s.domainLo) || !finiteChartValue(s.domainHi) || s.domainHi <= s.domainLo {
		s.domainLo = tMin - 0.5
		s.domainHi = tMax + 0.5
	}
	return s
}

func finiteChartValue(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (s optimizationSeries) scaleValue(v float64) float64 {
	if s.logScale {
		return math.Log10(v)
	}
	return v
}

func (s optimizationSeries) yFraction(v float64) float64 {
	span := s.domainHi - s.domainLo
	if span <= 0 || !finiteChartValue(span) {
		return 0.5
	}
	f := (s.scaleValue(v) - s.domainLo) / span
	if !finiteChartValue(f) {
		return 0.5
	}
	return min(max(f, 0), 1)
}

func (s optimizationSeries) pointY(v float64, top, height float32) float32 {
	return top + height*(1-float32(s.yFraction(v)))
}

func chartFrameX(frameIdx, frameCount int, left, width float32) float32 {
	if frameCount <= 1 || width <= 0 {
		return left + width/2
	}
	idx := min(max(frameIdx, 0), frameCount-1)
	return left + width*float32(idx)/float32(frameCount-1)
}

func formatChartValue(v float64, isGradient bool) string {
	if isGradient {
		return strconv.FormatFloat(v, 'e', 2, 64)
	}
	return strconv.FormatFloat(v, 'f', 6, 64)
}

func (s optimizationSeries) currentSummary(idx int) string {
	if idx >= 0 && idx < len(s.present) && s.present[idx] {
		cur := formatChartValue(s.values[idx], s.isGradient)
		return fmt.Sprintf("Now %s [%s, %s]", cur,
			formatChartValue(s.rawMin, s.isGradient), formatChartValue(s.rawMax, s.isGradient))
	}
	return fmt.Sprintf("Now n/a [%s, %s]",
		formatChartValue(s.rawMin, s.isGradient), formatChartValue(s.rawMax, s.isGradient))
}

func (c *TimelineControls) optimizationCharts() {
	frames := c.doc.Frames
	energy := newOptimizationSeries(frames, false)
	if energy.count > 0 {
		c.optimizationChartView(energy, "Energy (Eh)", "Energy", "optimization-energy-chart")
	}
	grad := newOptimizationSeries(frames, true)
	if grad.count > 0 {
		scaleName := "linear"
		if grad.logScale {
			scaleName = "log"
		}
		c.optimizationChartView(grad, "Max gradient (Eh/bohr, "+scaleName+")", "Max gradient", "optimization-max-gradient-chart")
	}
}

func (c *TimelineControls) optimizationChartView(s optimizationSeries, title, shortName, key string) {
	ui.Text(title).Style(style.FontSize(12), style.FontWeight(style.Semibold), style.Shrink(0))
	ui.Text(func() string {
		return s.currentSummary(c.frameIndexTracked())
	}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))

	n := len(c.doc.Frames)
	plot := ui.Box().Style(
		style.Width(style.Fill),
		style.Height(optimizationChartHeight),
		style.Shrink(0),
	).Key(key).Role(ui.RoleImage).Label(func() string {
		idx := c.frameIndexTracked()
		return fmt.Sprintf("%s chart, frame %d of %d, %s", shortName, idx+1, n, s.currentSummary(idx))
	})

	ui.Effect(func() {
		c.framePos.Get()
		plot.Repaint()
	})

	plot.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Border(r, style.Palette.Border, 1, 4)
		const padL, padR, padT, padB float32 = 8, 8, 8, 8
		innerW := r.W - padL - padR
		innerH := r.H - padT - padB
		if innerW <= 1 || innerH <= 1 || n == 0 {
			return
		}
		left, top := r.X+padL, r.Y+padT
		bottom := top + innerH
		for _, frac := range []float32{0, 0.5, 1} {
			y := top + innerH*frac
			p.Line(left, y, left+innerW, y, 1, style.Palette.Border)
		}

		pts := make([][2]float32, 0, s.count)
		for i := range s.values {
			if !s.present[i] {
				continue
			}
			pts = append(pts, [2]float32{chartFrameX(i, n, left, innerW), s.pointY(s.values[i], top, innerH)})
		}
		if len(pts) > 1 {
			p.StrokePolyline(pts, 1.5, style.Palette.Accent)
		}
		if s.count <= 120 {
			for _, pt := range pts {
				p.Fill(ui.Rect{X: pt[0] - 1.75, Y: pt[1] - 1.75, W: 3.5, H: 3.5}, style.Palette.Accent, 1.75)
			}
		}

		cur := c.clampFrame(int(math.Round(c.framePos.Peek())))
		cx := chartFrameX(cur, n, left, innerW)
		p.Line(cx, top, cx, bottom, 1.5, style.Palette.Warning)
		if cur < len(s.present) && s.present[cur] {
			cy := s.pointY(s.values[cur], top, innerH)
			p.Fill(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, style.Palette.Warning, 4)
		}
	})
}
