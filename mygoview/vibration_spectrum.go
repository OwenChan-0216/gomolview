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
	spectrumChartHeight float32 = 46
	spectrumPadL        float32 = 10
	spectrumPadR        float32 = 8
	spectrumPadT        float32 = 8
	spectrumPadB        float32 = 6
)

type spectrumKind int

const (
	spectrumIR spectrumKind = iota
	spectrumRaman
)

type spectrumPeak struct {
	modePos   int
	modeIndex int
	freq      float64
	value     float64
	height    float64
}

type vibrationSpectrum struct {
	kind        spectrumKind
	peaks       []spectrumPeak
	minFreq     float64
	maxFreq     float64
	unitLabel   string
	title       string
	unitDisplay string
}

func timelineModeOption(modePos int) string {
	return "vibmode:" + strconv.Itoa(modePos)
}

func newVibrationSpectrum(modes []timelineMode, rawModes []trajectory.VibrationMode, kind spectrumKind) vibrationSpectrum {
	s := vibrationSpectrum{kind: kind}
	if kind == spectrumIR {
		s.title = "IR spectrum"
		s.unitLabel = "km/mol"
		s.unitDisplay = "km/mol"
	} else {
		s.title = "Raman spectrum"
		s.unitLabel = trajectory.RamanActivityUnit
		s.unitDisplay = "Å⁴/amu"
	}

	var maxValue float64
	rawLo, rawHi := 0.0, 0.0
	for modePos, tm := range modes {
		if tm.displaceArg < 0 || tm.displaceArg >= len(rawModes) {
			continue
		}
		m := rawModes[tm.displaceArg]
		if m.Kind != trajectory.KindVibration && m.Kind != "" {
			continue
		}
		if !finiteChartValue(m.Frequency) || m.Frequency <= 0 {
			continue
		}
		var val float64
		var present bool
		if kind == spectrumIR {
			val = m.IRIntensity
			present = m.HasIRIntensity || m.IRIntensity != 0
		} else {
			val = m.RamanActivity
			present = m.HasRamanActivity || m.RamanActivity != 0
		}
		if !present || !finiteChartValue(val) || val < 0 {
			continue
		}
		s.peaks = append(s.peaks, spectrumPeak{
			modePos:   modePos,
			modeIndex: m.Index,
			freq:      m.Frequency,
			value:     val,
		})
		if len(s.peaks) == 1 {
			rawLo, rawHi = m.Frequency, m.Frequency
		} else {
			rawLo = math.Min(rawLo, m.Frequency)
			rawHi = math.Max(rawHi, m.Frequency)
		}
		maxValue = math.Max(maxValue, val)
	}
	if len(s.peaks) == 0 {
		return s
	}
	for i := range s.peaks {
		if maxValue > 0 {
			s.peaks[i].height = s.peaks[i].value / maxValue
		}
	}
	span := rawHi - rawLo
	pad := math.Max(span*0.06, 15)
	s.minFreq = rawLo - pad
	s.maxFreq = rawHi + pad
	return s
}

func spectrumX(freq float64, lo, hi float64, left, width float32) float32 {
	if width <= 0 || hi <= lo || !finiteChartValue(freq) {
		return left + width/2
	}
	f := (freq - lo) / (hi - lo)
	f = min(max(f, 0), 1)
	return left + width*float32(f)
}

func spectrumPeakY(height float64, top, innerH float32) float32 {
	if !finiteChartValue(height) {
		height = 0
	}
	h := min(max(height, 0), 1)
	return top + innerH*(1-float32(h))
}

func spectrumPlotInner(width float32) (left, innerW float32) {
	left = spectrumPadL
	innerW = width - spectrumPadL - spectrumPadR
	if innerW < 0 {
		innerW = 0
	}
	return left, innerW
}

// nearestPeakIndex maps a click in element-local DIPs to the closest displayed
// peak's x position. It never interpolates a synthetic intermediate mode.
func (s vibrationSpectrum) nearestPeakIndex(x, left, width float32) int {
	if len(s.peaks) == 0 {
		return -1
	}
	best := 0
	bestDist := math.MaxFloat64
	for i, p := range s.peaks {
		px := spectrumX(p.freq, s.minFreq, s.maxFreq, left, width)
		d := math.Abs(float64(x - px))
		if d < bestDist {
			bestDist = d
			best = i
		}
	}
	return best
}

func (s vibrationSpectrum) selectedPeakIndexForOption(option string, byOption map[string]int) int {
	pos, ok := byOption[option]
	if !ok {
		return -1
	}
	for i, p := range s.peaks {
		if p.modePos == pos {
			return i
		}
	}
	return -1
}

func (c *TimelineControls) vibrationSpectra() {
	spectra := []vibrationSpectrum{c.irSpectrum, c.ramanSpectrum}
	keys := []string{"vibration-ir-spectrum", "vibration-raman-spectrum"}
	for i, s := range spectra {
		if len(s.peaks) == 0 {
			continue
		}
		c.vibrationSpectrumView(s, keys[i])
	}
}

func (c *TimelineControls) vibrationSpectrumView(s vibrationSpectrum, key string) {
	ui.Column().Style(style.Gap(2), style.Shrink(0)).Children(func() {
		ui.Text(fmt.Sprintf("%s · max=1 · %s", s.title, s.unitDisplay)).
			Style(style.FontSize(11), style.FontWeight(style.Semibold), style.Shrink(0))

		plot := ui.Box().Style(
			style.Width(style.Fill),
			style.Height(spectrumChartHeight),
			style.Shrink(0),
		).Key(key).Role(ui.RoleImage).Label(func() string {
			sel := s.selectedPeakIndexForOption(c.modeValue.Get(), c.modeByOption)
			if sel < 0 {
				return fmt.Sprintf("%s, %s, normalized sticks 0–1, no peak selected", s.title, s.unitLabel)
			}
			p := s.peaks[sel]
			return fmt.Sprintf("%s, %s, normalized sticks 0–1, selected mode %d at %.1f cm^-1 (%.2f %s)",
				s.title, s.unitLabel, p.modeIndex, p.freq, p.value, s.unitLabel)
		})

		sizeReader := plot.Size()
		ui.Effect(func() {
			c.modeValue.Get()
			plot.Repaint()
		})

		plot.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind != ui.PointerPress || ev.Button != 0 || c.isLocked() {
				return
			}
			w := sizeReader.Peek().Width
			left, innerW := spectrumPlotInner(w)
			idx := s.nearestPeakIndex(ev.X, left, innerW)
			if idx < 0 {
				return
			}
			modePos := s.peaks[idx].modePos
			c.modeValue.Set(timelineModeOption(modePos))
			c.onModeInput()
		})

		ui.Text(fmt.Sprintf("Freq %.0f–%.0f cm^-1 (sticks, UI)", s.minFreq, s.maxFreq)).
			Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Shrink(0))

		plot.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Border(r, style.Palette.Border, 1, 4)
			innerW := r.W - spectrumPadL - spectrumPadR
			innerH := r.H - spectrumPadT - spectrumPadB
			if innerW <= 1 || innerH <= 1 || len(s.peaks) == 0 {
				return
			}
			left := r.X + spectrumPadL
			top := r.Y + spectrumPadT
			bottom := top + innerH
			p.Line(left, top, left+innerW, top, 1, style.Palette.Border)
			p.Line(left, bottom, left+innerW, bottom, 1, style.Palette.Border)

			selIdx := s.selectedPeakIndexForOption(c.modeValue.Peek(), c.modeByOption)
			for i, pk := range s.peaks {
				if i == selIdx {
					continue
				}
				x := spectrumX(pk.freq, s.minFreq, s.maxFreq, left, innerW)
				y := spectrumPeakY(pk.height, top, innerH)
				p.Line(x, bottom, x, y, 1.2, style.Palette.Accent)
				dotY := y
				if pk.height <= 0 {
					dotY = bottom - 2
				}
				p.Fill(ui.Rect{X: x - 1.5, Y: dotY - 1.5, W: 3, H: 3}, style.Palette.Accent, 1.5)
			}
			if selIdx >= 0 && selIdx < len(s.peaks) {
				pk := s.peaks[selIdx]
				x := spectrumX(pk.freq, s.minFreq, s.maxFreq, left, innerW)
				y := spectrumPeakY(pk.height, top, innerH)
				p.Line(x, top, x, bottom, 1, style.Palette.Warning)
				p.Line(x, bottom, x, y, 2.4, style.Palette.Warning)
				p.Fill(ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}, style.Palette.Warning, 3)
			}
		})
	})
}
