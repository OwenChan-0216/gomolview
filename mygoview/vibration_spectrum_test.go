package mygoview

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/trajectory"
)

func spectrumAccessInfo(tt *ui.Tester, titlePrefix string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleImage && strings.HasPrefix(info.Name, titlePrefix) {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func spectrumPeakWindowPoint(info ui.AccessInfo, s vibrationSpectrum, peakIdx int) ui.Point {
	left, innerW := spectrumPlotInner(info.Bounds.W)
	pk := s.peaks[peakIdx]
	x := spectrumX(pk.freq, s.minFreq, s.maxFreq, left, innerW)
	return ui.Point{X: info.Bounds.X + x, Y: info.Bounds.Y + info.Bounds.H/2}
}

func cloneWaterDocWithModes(t *testing.T, mutate func(*trajectory.Document)) *trajectory.Document {
	t.Helper()
	doc := loadWaterTrajectoryDoc(t)
	cp := *doc
	cp.Vibrations = &trajectory.Vibrations{
		Type:       doc.Vibrations.Type,
		FrameIndex: doc.Vibrations.FrameIndex,
		Modes:      append([]trajectory.VibrationMode(nil), doc.Vibrations.Modes...),
	}
	if mutate != nil {
		mutate(&cp)
	}
	return &cp
}

func TestVibrationSpectrumModelAndNormalization(t *testing.T) {
	doc := loadWaterTrajectoryDoc(t)
	tl, _ := mountTimelineForChartTest(t, doc, 264, 1300)
	defer tl.Close()

	ir, raman := tl.irSpectrum, tl.ramanSpectrum
	if len(ir.peaks) != 3 || len(raman.peaks) != 3 {
		t.Fatalf("water spectrum peak counts: IR=%d Raman=%d, want 3 each", len(ir.peaks), len(raman.peaks))
	}
	wantFreqs := []float64{1539.63917987, 3642.60456397, 3650.93892813}
	wantIR := []float64{133.2425611, 6.82657611, 16.44594222}
	maxIR := wantIR[0]
	for i := range ir.peaks {
		p := ir.peaks[i]
		if math.Abs(p.freq-wantFreqs[i]) > 1e-6 || math.Abs(p.value-wantIR[i]) > 1e-6 {
			t.Errorf("IR peak %d = %+v, want freq=%v value=%v", i, p, wantFreqs[i], wantIR[i])
		}
		if math.Abs(p.height-wantIR[i]/maxIR) > 1e-12 {
			t.Errorf("IR normalized height %d = %v, want %v", i, p.height, wantIR[i]/maxIR)
		}
		rp := raman.peaks[i]
		raw := doc.Vibrations.Modes[6+i]
		if math.Abs(rp.freq-wantFreqs[i]) > 1e-6 || math.Abs(rp.value-raw.RamanActivity) > 1e-9 || rp.value <= 0 {
			t.Errorf("Raman peak %d = %+v, want real QC ramanActivity %v", i, rp, raw.RamanActivity)
		}
	}
	if math.Abs(raman.peaks[1].height-1) > 1e-12 {
		t.Fatalf("Raman max peak height = %v, want peak 1 normalized to 1", raman.peaks[1].height)
	}
	wantRaman := []float64{3.16224008, 36.68887077, 13.96112734}
	maxRaman := 36.68887077
	for i := range wantRaman {
		if math.Abs(raman.peaks[i].value-wantRaman[i]) > 1e-9 || math.Abs(raman.peaks[i].height-wantRaman[i]/maxRaman) > 1e-12 {
			t.Errorf("real Raman peak %d = value %v height %v, want %v", i, raman.peaks[i].value, raman.peaks[i].height, wantRaman[i])
		}
	}
	topY := spectrumPeakY(1, 10, 60)
	baseY := spectrumPeakY(0, 10, 60)
	midY := spectrumPeakY(0.5, 10, 60)
	if topY != 10 || baseY != 70 || math.Abs(float64(midY-40)) > 1e-6 {
		t.Fatalf("spectrumPeakY mapping = (%v, %v, %v)", topY, midY, baseY)
	}

	// Rigid modes and negative-frequency (imaginary) vibration modes never enter spectra.
	doc2 := cloneWaterDocWithModes(t, func(d *trajectory.Document) {
		d.Vibrations.Modes[0].IRIntensity = 999
		d.Vibrations.Modes[0].HasIRIntensity = true
		d.Vibrations.Modes[0].RamanActivity = 888
		d.Vibrations.Modes[0].HasRamanActivity = true
		imag := d.Vibrations.Modes[6]
		imag.Index = 10
		imag.Frequency = -412.5
		imag.Kind = trajectory.KindVibration
		imag.IRIntensity = 50
		imag.HasIRIntensity = true
		imag.RamanActivity = 20
		imag.HasRamanActivity = true
		d.Vibrations.Modes = append(d.Vibrations.Modes, imag)
	})
	tl2, _ := mountTimelineForChartTest(t, doc2, 264, 1300)
	defer tl2.Close()
	if len(tl2.modes) != 4 || len(tl2.irSpectrum.peaks) != 3 || len(tl2.ramanSpectrum.peaks) != 3 {
		t.Fatalf("rigid/imaginary filtering failed: modes=%d ir=%d raman=%d",
			len(tl2.modes), len(tl2.irSpectrum.peaks), len(tl2.ramanSpectrum.peaks))
	}
}

func TestVibrationSpectrumUIOrderVisibilityAndSync(t *testing.T) {
	f := newTimelineFixture(t, loadWaterTrajectoryDoc(t))
	tt := f.tester
	tl := f.timeline

	// Resize to a tall narrow panel so all side-panel controls are on screen.
	tt.Resize(264, 1500)
	tt.Frame()

	irInfo, okIR := spectrumAccessInfo(tt, "IR spectrum")
	ramInfo, okRaman := spectrumAccessInfo(tt, "Raman spectrum")
	if !okIR || !okRaman {
		t.Fatalf("IR/Raman spectra missing: ir=%v raman=%v texts=%v", okIR, okRaman, tt.Texts())
	}
	if !strings.HasPrefix(irInfo.Name, "IR spectrum, km/mol, normalized sticks 0–1") ||
		!strings.Contains(ramInfo.Name, "angstrom^4/amu") {
		t.Fatalf("spectrum accessible labels lack unit/normalization: %q / %q", irInfo.Name, ramInfo.Name)
	}
	if !tt.HasText("max=1") || !tt.HasText("cm^-1") || !tt.HasText("Å⁴/amu") {
		t.Fatalf("spectrum captions/units/axis missing: %v", tt.Texts())
	}
	modeInfo, okMode := tt.AccessByRole(ui.RolePopUpButton, "Mode")
	if !okMode {
		t.Fatal("Mode dropdown missing")
	}
	if irInfo.Bounds.W < 236 || irInfo.Bounds.W > 272 || math.Abs(float64(irInfo.Bounds.H-spectrumChartHeight)) > 2 {
		t.Fatalf("IR plot DIP size = %+v, want width ~240-270 and height %v", irInfo.Bounds, spectrumChartHeight)
	}
	if irInfo.Bounds.Y >= modeInfo.Bounds.Y || ramInfo.Bounds.Y >= modeInfo.Bounds.Y {
		t.Fatalf("spectra must be above Mode dropdown: irY=%v ramanY=%v modeY=%v",
			irInfo.Bounds.Y, ramInfo.Bounds.Y, modeInfo.Bounds.Y)
	}
	if tl.irSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != -1 || tl.ramanSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != -1 {
		t.Fatal("initial selection should highlight nothing in spectra")
	}

	// Clicking IR peak 0 selects mode 7, jumps to reference frame, sets arrows and details.
	irInfo, _ = spectrumAccessInfo(tt, "IR spectrum")
	tt.ClickAt(spectrumPeakWindowPoint(irInfo, tl.irSpectrum, 0))
	if tl.modeValue.Peek() != timelineModeOption(0) || tl.currentFrame() != tl.refFrame || tl.refFrame != 5 {
		t.Fatalf("click IR peak 0: option=%q frame=%d", tl.modeValue.Peek(), tl.currentFrame())
	}
	assertSessionVectorsMatch(t, f.session, tl.modes[0].vectors)
	if !tt.HasText("Raman: ") {
		t.Fatalf("Raman detail text missing after spectrum click: %v", tt.Texts())
	}
	if !tt.HasText("IR intensity: 133.2 km/mol") {
		t.Fatalf("mode details after spectrum click missing: %v", tt.Texts())
	}
	if tl.irSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != 0 || tl.ramanSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != 0 {
		t.Fatal("both spectra must highlight the selected mode")
	}
	irInfo, _ = spectrumAccessInfo(tt, "IR spectrum")
	ramInfo, _ = spectrumAccessInfo(tt, "Raman spectrum")
	if !strings.Contains(irInfo.Name, "selected mode 7") || !strings.Contains(ramInfo.Name, "selected mode 7") {
		t.Fatalf("spectrum labels did not sync after IR click: %q / %q", irInfo.Name, ramInfo.Name)
	}

	// Switching dropdown to mode 9 highlights peak 2 on both graphs and repaints them.
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Frame()
	irBefore, ramBefore := tt.Image(), tt.Image()
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mode 9 — 3650.9 cm^-1"); err != nil {
		t.Fatal(err)
	}
	if tl.irSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != 2 || tl.ramanSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != 2 {
		t.Fatal("dropdown mode 9 did not sync to peak 2 on both spectra")
	}
	irInfo, _ = spectrumAccessInfo(tt, "IR spectrum")
	ramInfo, _ = spectrumAccessInfo(tt, "Raman spectrum")
	if diff := countRectPixelDiff(irBefore, tt.Image(), irInfo.Bounds); diff == 0 {
		t.Fatal("IR spectrum canvas did not redraw highlight on dropdown change")
	}
	if diff := countRectPixelDiff(ramBefore, tt.Image(), ramInfo.Bounds); diff == 0 {
		t.Fatal("Raman spectrum canvas did not redraw highlight on dropdown change")
	}

	// Close pair at 3642.6046 and 3650.9389 cm^-1 are individually clickable on both charts.
	leftIR, innerWIR := spectrumPlotInner(irInfo.Bounds.W)
	x8 := spectrumX(tl.irSpectrum.peaks[1].freq, tl.irSpectrum.minFreq, tl.irSpectrum.maxFreq, leftIR, innerWIR)
	x9 := spectrumX(tl.irSpectrum.peaks[2].freq, tl.irSpectrum.minFreq, tl.irSpectrum.maxFreq, leftIR, innerWIR)
	if x9-x8 <= 0.5 {
		t.Fatalf("close peaks should map to distinct DIP positions, got dx=%v", x9-x8)
	}
	tt.ClickAt(ui.Point{X: irInfo.Bounds.X + x8, Y: irInfo.Bounds.Y + irInfo.Bounds.H/2})
	if tl.modeValue.Peek() != timelineModeOption(1) {
		t.Fatalf("click 3642.6 peak selected %q, want mode pos 1", tl.modeValue.Peek())
	}
	tt.ClickAt(ui.Point{X: irInfo.Bounds.X + x9, Y: irInfo.Bounds.Y + irInfo.Bounds.H/2})
	if tl.modeValue.Peek() != timelineModeOption(2) {
		t.Fatalf("click 3650.9 peak selected %q, want mode pos 2", tl.modeValue.Peek())
	}
	ramInfo, _ = spectrumAccessInfo(tt, "Raman spectrum")
	tt.ClickAt(spectrumPeakWindowPoint(ramInfo, tl.ramanSpectrum, 1))
	if tl.modeValue.Peek() != timelineModeOption(1) {
		t.Fatalf("click Raman 3642.6 peak selected %q, want mode pos 1", tl.modeValue.Peek())
	}

	// None clears highlight on both graphs and erases the drawn highlight marker.
	irBeforeNone, ramBeforeNone := tt.Image(), tt.Image()
	if err := tt.Click("Mode"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("None"); err != nil {
		t.Fatal(err)
	}
	if tl.modeValue.Peek() != modeNoneValue || tl.irSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != -1 || tl.ramanSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != -1 {
		t.Fatalf("None did not clear spectrum highlight: %q", tl.modeValue.Peek())
	}
	irInfo, _ = spectrumAccessInfo(tt, "IR spectrum")
	ramInfo, _ = spectrumAccessInfo(tt, "Raman spectrum")
	if countRectPixelDiff(irBeforeNone, tt.Image(), irInfo.Bounds) == 0 || countRectPixelDiff(ramBeforeNone, tt.Image(), ramInfo.Bounds) == 0 {
		t.Fatal("None did not repaint spectrum highlight markers")
	}
	assertTimelineCleanSignals(t, tt)
}

func TestVibrationSpectrumVibrateAndDPR(t *testing.T) {
	doc := loadWaterTrajectoryDoc(t)
	tl, tt := mountTimelineForChartTest(t, doc, 264, 1300)
	defer tl.Close()

	ramInfo, _ := spectrumAccessInfo(tt, "Raman spectrum")
	tt.ClickAt(spectrumPeakWindowPoint(ramInfo, tl.ramanSpectrum, 2))
	if tl.currentFrame() != tl.refFrame || tl.modeValue.Peek() != timelineModeOption(2) {
		t.Fatal("Raman click did not select mode 9 at reference frame")
	}
	if err := tt.Click("Vibrate"); err != nil {
		t.Fatal(err)
	}
	if !tl.vibrating.Peek() {
		t.Fatal("Vibrate after spectrum click did not start")
	}
	tt.Advance(2 * vibrationTickInterval)
	if !tl.displaced {
		t.Fatal("vibration did not displace geometry")
	}
	irInfo, _ := spectrumAccessInfo(tt, "IR spectrum")
	tt.ClickAt(spectrumPeakWindowPoint(irInfo, tl.irSpectrum, 0))
	if tl.vibrating.Peek() || tl.vibCancel != nil || tl.modeValue.Peek() != timelineModeOption(0) {
		t.Fatalf("spectrum click during vibration did not switch mode cleanly: vibrating=%v", tl.vibrating.Peek())
	}
	assertSessionVectorsMatch(t, tl.session, tl.modes[0].vectors)

	for _, dpr := range []float32{1.5, 2} {
		tt.SetScale(dpr)
		tt.Frame()
		info, ok := spectrumAccessInfo(tt, "IR spectrum")
		if !ok || math.Abs(float64(info.Bounds.H-spectrumChartHeight)) > 2 {
			t.Fatalf("DPR %v changed spectrum DIP bounds: %+v", dpr, info.Bounds)
		}
		tt.ClickAt(spectrumPeakWindowPoint(info, tl.irSpectrum, 2))
		if tl.modeValue.Peek() != timelineModeOption(2) {
			t.Fatalf("DPR %v click selected %q, want mode pos 2", dpr, tl.modeValue.Peek())
		}
		tt.ClickAt(spectrumPeakWindowPoint(info, tl.irSpectrum, 1))
		if tl.modeValue.Peek() != timelineModeOption(1) {
			t.Fatalf("DPR %v close-peak click selected %q, want mode pos 1", dpr, tl.modeValue.Peek())
		}
	}
	tt.SetScale(1)
	tt.Frame()
	assertTimelineCleanSignals(t, tt)
}

func TestVibrationSpectrumMissingAndZeroValues(t *testing.T) {
	t.Run("missing raman hides only raman", func(t *testing.T) {
		doc := cloneWaterDocWithModes(t, func(d *trajectory.Document) {
			for i := range d.Vibrations.Modes {
				d.Vibrations.Modes[i].HasRamanActivity = false
				d.Vibrations.Modes[i].RamanActivity = 0
			}
		})
		tl, tt := mountTimelineForChartTest(t, doc, 264, 1300)
		defer tl.Close()
		if _, ok := spectrumAccessInfo(tt, "IR spectrum"); !ok {
			t.Fatal("IR spectrum should remain")
		}
		if _, ok := spectrumAccessInfo(tt, "Raman spectrum"); ok || tt.HasText("Raman spectrum · max=1") {
			t.Fatal("Raman spectrum should hide without Raman data")
		}
		assertTimelineCleanSignals(t, tt)
	})

	t.Run("missing IR hides only IR and explicit zero included", func(t *testing.T) {
		doc := cloneWaterDocWithModes(t, func(d *trajectory.Document) {
			for i := range d.Vibrations.Modes {
				d.Vibrations.Modes[i].HasIRIntensity = false
				d.Vibrations.Modes[i].IRIntensity = 0
			}
			// Two explicit zero-IR modes and one missing-IR mode.
			d.Vibrations.Modes[6].HasIRIntensity = true
			d.Vibrations.Modes[6].IRIntensity = 0
			d.Vibrations.Modes[8].HasIRIntensity = true
			d.Vibrations.Modes[8].IRIntensity = 0
		})
		tl, tt := mountTimelineForChartTest(t, doc, 264, 1300)
		defer tl.Close()
		if _, ok := spectrumAccessInfo(tt, "IR spectrum"); !ok {
			t.Fatal("IR spectrum should exist for explicit zero values")
		}
		if _, ok := spectrumAccessInfo(tt, "Raman spectrum"); !ok {
			t.Fatal("Raman spectrum should remain")
		}
		ir := tl.irSpectrum
		if len(ir.peaks) != 2 || ir.peaks[0].height != 0 || ir.peaks[1].height != 0 {
			t.Fatalf("zero IR peaks = %+v", ir.peaks)
		}
		info, _ := spectrumAccessInfo(tt, "IR spectrum")
		tt.ClickAt(spectrumPeakWindowPoint(info, ir, 1))
		if tl.modeValue.Peek() != timelineModeOption(2) {
			t.Fatalf("clicking zero-height IR peak selected %q, want modePos 2", tl.modeValue.Peek())
		}
		assertTimelineCleanSignals(t, tt)
	})

	t.Run("neither spectrum present", func(t *testing.T) {
		doc := cloneWaterDocWithModes(t, func(d *trajectory.Document) {
			for i := range d.Vibrations.Modes {
				d.Vibrations.Modes[i].HasIRIntensity = false
				d.Vibrations.Modes[i].IRIntensity = 0
				d.Vibrations.Modes[i].HasRamanActivity = false
				d.Vibrations.Modes[i].RamanActivity = 0
			}
		})
		_, tt := mountTimelineForChartTest(t, doc, 264, 1000)
		if _, ok := spectrumAccessInfo(tt, "IR spectrum"); ok {
			t.Fatal("IR spectrum rendered without IR fields")
		}
		if _, ok := spectrumAccessInfo(tt, "Raman spectrum"); ok {
			t.Fatal("Raman spectrum rendered without Raman fields")
		}
		if err := tt.Click("Mode"); err != nil {
			t.Fatal(err)
		}
		assertTimelineCleanSignals(t, tt)
	})

	t.Run("partial raman highlights only matching graph peak", func(t *testing.T) {
		doc := cloneWaterDocWithModes(t, func(d *trajectory.Document) {
			d.Vibrations.Modes[6].RamanActivity = 2.5
			d.Vibrations.Modes[6].HasRamanActivity = true
			for _, i := range []int{7, 8} {
				d.Vibrations.Modes[i].HasRamanActivity = false
				d.Vibrations.Modes[i].RamanActivity = 0
			}
		})
		tl, tt := mountTimelineForChartTest(t, doc, 264, 1300)
		defer tl.Close()
		if len(tl.ramanSpectrum.peaks) != 1 || len(tl.irSpectrum.peaks) != 3 {
			t.Fatalf("partial Raman peaks = %d, want 1", len(tl.ramanSpectrum.peaks))
		}
		if err := tt.Click("Mode"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Mode 8 — 3642.6 cm^-1"); err != nil {
			t.Fatal(err)
		}
		if tl.irSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != 1 {
			t.Fatal("mode 8 should highlight IR peak 1")
		}
		if tl.ramanSpectrum.selectedPeakIndexForOption(tl.modeValue.Peek(), tl.modeByOption) != -1 {
			t.Fatal("mode 8 has no Raman peak, so Raman chart must not highlight a wrong peak")
		}
		assertTimelineCleanSignals(t, tt)
	})
}
