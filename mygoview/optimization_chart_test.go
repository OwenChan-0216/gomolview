package mygoview

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func chartAccessInfo(tt *ui.Tester, prefix string) (ui.AccessInfo, bool) {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleImage && strings.HasPrefix(info.Name, prefix) {
			return info, true
		}
	}
	return ui.AccessInfo{}, false
}

func mountTimelineForChartTest(t *testing.T, doc *trajectory.Document, width, height float32) (*TimelineControls, *ui.Tester) {
	t.Helper()
	st, err := doc.Structure(0)
	if err != nil {
		t.Fatal(err)
	}
	s, err := viewer.NewSession(st, viewer.Camera{}, viewer.Style{})
	if err != nil {
		t.Fatal(err)
	}
	comp, err := New(Options{Session: s, Renderer: newFakeRenderer(false, true)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(comp.Close)
	tl, err := NewTimelineControls(TimelineOptions{Document: doc, Session: s, Component: comp})
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(width), style.Height(style.Fill)).Children(func() {
			tl.View()
		})
	}, width, height)
	t.Cleanup(tt.Close)
	return tl, tt
}

func TestOptimizationSeriesEdgeCases(t *testing.T) {
	t.Run("real water uses gmax not gradientNorm and log scale", func(t *testing.T) {
		doc := loadWaterTrajectoryDoc(t)
		es := newOptimizationSeries(doc.Frames, false)
		if es.count != 6 || es.logScale || es.rawMin >= es.rawMax {
			t.Fatalf("energy series = %+v, want 6 points linear", es)
		}
		gs := newOptimizationSeries(doc.Frames, true)
		if gs.count != 5 || !gs.logScale || gs.present[0] || !gs.present[1] || !gs.present[5] {
			t.Fatalf("maxGradient series presence/log = %+v, want 5 points with log scale and frame 0 absent", gs)
		}
		if gs.rawMin != 6.382351e-05 || gs.rawMax != 4.394769e-03 {
			t.Fatalf("maxGradient range = [%v, %v], want gmax values rather than gradientNorm", gs.rawMin, gs.rawMax)
		}
		for _, v := range []float64{gs.rawMin, gs.rawMax, 0.001, -1, math.NaN(), math.Inf(1)} {
			y := gs.pointY(v, 10, 80)
			if math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) || y < 10-1e-4 || y > 90+1e-4 {
				t.Fatalf("pointY(%v) = %v outside finite plot bounds", v, y)
			}
		}
	})

	t.Run("single point constant negative and zero values stay finite", func(t *testing.T) {
		frames := []trajectory.Frame{
			{Energy: -10.25, HasEnergy: true, MaxGradient: 0.5, HasMaxGradient: true},
			{Energy: -10.25, HasEnergy: true, MaxGradient: 0.5, HasMaxGradient: true},
		}
		es := newOptimizationSeries(frames, false)
		gs := newOptimizationSeries(frames, true)
		if es.logScale || gs.logScale {
			t.Fatal("constant series should use linear scale")
		}
		for _, y := range []float32{es.pointY(-10.25, 0, 100), gs.pointY(0.5, 0, 100)} {
			if math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) || y < 0 || y > 100 {
				t.Fatalf("constant pointY = %v", y)
			}
		}

		single := newOptimizationSeries([]trajectory.Frame{{MaxGradient: 0, HasMaxGradient: true}}, true)
		if single.count != 1 || single.domainHi <= single.domainLo {
			t.Fatalf("single zero-gradient point domain = (%v, %v)", single.domainLo, single.domainHi)
		}
		y := single.pointY(0, 0, 96)
		if math.IsNaN(float64(y)) || y < 0 || y > 96 {
			t.Fatalf("single point Y = %v", y)
		}

		zeroMin := newOptimizationSeries([]trajectory.Frame{
			{MaxGradient: 0, HasMaxGradient: true},
			{MaxGradient: 1e-6, HasMaxGradient: true},
		}, true)
		if zeroMin.logScale {
			t.Fatal("series containing zero must use linear scale")
		}
	})

	t.Run("missing energy nonfinite and gradientNorm excluded", func(t *testing.T) {
		frames := []trajectory.Frame{
			{Positions: []chem.Vec3{{0, 0, 0}}, Energy: -1, HasEnergy: true, GradientNorm: 0.9, HasGradientNorm: true},
			{Positions: []chem.Vec3{{0, 0, 0}}, Energy: math.NaN(), HasEnergy: true, GradientNorm: 0.8, HasGradientNorm: true},
			{Positions: []chem.Vec3{{0, 0, 0}}, Energy: math.Inf(1), HasEnergy: true},
		}
		es := newOptimizationSeries(frames, false)
		gs := newOptimizationSeries(frames, true)
		if es.count != 1 {
			t.Fatalf("energy count = %d, want only finite frame counted", es.count)
		}
		if gs.count != 0 {
			t.Fatalf("gradientNorm leaked into maxGradient series: count=%d", gs.count)
		}
	})

	t.Run("x projection clamps and handles small frame counts", func(t *testing.T) {
		for _, tc := range [][3]int{{0, 0, 0}, {0, 1, 0}, {-3, 4, -1}, {10, 4, 4}} {
			x := chartFrameX(tc[0], tc[1], 10, 100)
			if math.IsNaN(float64(x)) || x < 10 || x > 110 {
				t.Fatalf("chartFrameX(%d, %d) = %v", tc[0], tc[1], x)
			}
		}
	})
}

func TestOptimizationChartsUIAndCurrentFrameUpdates(t *testing.T) {
	tl, tt := mountTimelineForChartTest(t, loadWaterTrajectoryDoc(t), 300, 1200)
	defer tl.Close()

	if !tt.HasExactText("Energy (Eh)") || !tt.HasExactText("Max gradient (Eh/bohr, log)") {
		t.Fatalf("chart titles or scale annotation missing: %v", tt.Texts())
	}
	esInfo, ok := chartAccessInfo(tt, "Energy chart")
	if !ok {
		t.Fatal("Energy chart RoleImage missing")
	}
	gsInfo, ok := chartAccessInfo(tt, "Max gradient chart")
	if !ok {
		t.Fatal("Max gradient chart RoleImage missing")
	}
	if esInfo.Bounds.H < 80 || esInfo.Bounds.H > 120 {
		t.Fatalf("energy plot height = %v, want 80..120 DIP", esInfo.Bounds.H)
	}
	if esInfo.Bounds.W < 240 || esInfo.Bounds.W > 290 {
		t.Fatalf("energy plot width = %v, want roughly 240..290 DIP in 300-wide panel", esInfo.Bounds.W)
	}
	if !strings.Contains(esInfo.Name, "frame 1 of 6") || !strings.Contains(gsInfo.Name, "Now n/a") {
		t.Fatalf("initial chart accessible state wrong: %q / %q", esInfo.Name, gsInfo.Name)
	}

	tt.MoveTo(ui.Point{X: 1, Y: 1})
	tt.Frame()
	beforeImg := tt.Image()
	plotRect := esInfo.Bounds

	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	esInfo, _ = chartAccessInfo(tt, "Energy chart")
	gsInfo, _ = chartAccessInfo(tt, "Max gradient chart")
	if !strings.Contains(esInfo.Name, "frame 2 of 6") || !strings.Contains(gsInfo.Name, "frame 2 of 6") {
		t.Fatalf("chart labels did not follow slider/Next frame: %q / %q", esInfo.Name, gsInfo.Name)
	}
	if !strings.Contains(gsInfo.Name, "Now 4.39e-03") {
		t.Fatalf("maxGradient current value after Next = %q, want 4.39e-03", gsInfo.Name)
	}
	afterImg := tt.Image()
	if diff := countRectPixelDiff(beforeImg, afterImg, plotRect); diff < 20 {
		t.Fatalf("energy chart canvas did not redraw current marker on frame change (changed %d px)", diff)
	}

	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(timelineFrameInterval)
	esInfo, _ = chartAccessInfo(tt, "Energy chart")
	if !strings.Contains(esInfo.Name, "frame 3 of 6") {
		t.Fatalf("playback tick did not advance chart current frame: %q", esInfo.Name)
	}
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}

	tt.SetScale(2)
	tt.Frame()
	esInfo, _ = chartAccessInfo(tt, "Energy chart")
	if math.Abs(float64(esInfo.UnclippedBounds.H-96)) > 1 {
		t.Fatalf("DPR=2 changed DIP chart height: %+v", esInfo.UnclippedBounds)
	}
	tt.SetScale(1)
	tt.Frame()
	assertTimelineCleanSignals(t, tt)
}

func TestOptimizationChartsHiddenWhenDataMissing(t *testing.T) {
	makeDoc := func(frames []trajectory.Frame) *trajectory.Document {
		return &trajectory.Document{
			Header:   trajectory.Header{AtomCount: 1, Atoms: []trajectory.AtomSpec{{ID: 0, Element: "He"}}},
			Frames:   frames,
			Complete: true,
		}
	}
	pos := []chem.Vec3{{0, 0, 0}}

	t.Run("gradientNorm alone does not render maxGradient chart", func(t *testing.T) {
		doc := makeDoc([]trajectory.Frame{
			{Type: "frame", Index: 0, Positions: pos, Energy: -1, HasEnergy: true, GradientNorm: 0.2, HasGradientNorm: true},
			{Type: "frame", Index: 1, Positions: pos, Energy: -2, HasEnergy: true, GradientNorm: 0.1, HasGradientNorm: true},
		})
		tl, tt := mountTimelineForChartTest(t, doc, 300, 900)
		defer tl.Close()
		if _, ok := chartAccessInfo(tt, "Energy chart"); !ok {
			t.Fatal("energy chart missing when energies exist")
		}
		if _, ok := chartAccessInfo(tt, "Max gradient chart"); ok || tt.HasText("Max gradient (Eh/bohr") {
			t.Fatal("maxGradient chart rendered from gradientNorm-only data")
		}
		assertTimelineCleanSignals(t, tt)
	})

	t.Run("energy absent and maxGradient present or constant", func(t *testing.T) {
		doc := makeDoc([]trajectory.Frame{
			{Type: "frame", Index: 0, Positions: pos, MaxGradient: 0.5, HasMaxGradient: true},
			{Type: "frame", Index: 1, Positions: pos, MaxGradient: 0.5, HasMaxGradient: true},
			{Type: "frame", Index: 2, Positions: pos},
		})
		tl, tt := mountTimelineForChartTest(t, doc, 300, 900)
		defer tl.Close()
		if _, ok := chartAccessInfo(tt, "Energy chart"); ok {
			t.Fatal("energy chart rendered without energy data")
		}
		_, ok := chartAccessInfo(tt, "Max gradient chart")
		if !ok {
			t.Fatal("maxGradient chart missing when HasMaxGradient points exist")
		}
		if !tt.HasExactText("Max gradient (Eh/bohr, linear)") {
			t.Fatalf("constant maxGradient scale annotation missing: %v", tt.Texts())
		}
		assertTimelineCleanSignals(t, tt)
	})

	t.Run("single frame negative energy and explicit zero maxGradient", func(t *testing.T) {
		doc := makeDoc([]trajectory.Frame{{
			Type: "frame", Index: 0, Positions: pos,
			Energy: -0.125, HasEnergy: true, MaxGradient: 0, HasMaxGradient: true,
		}})
		tl, tt := mountTimelineForChartTest(t, doc, 300, 900)
		defer tl.Close()
		es, okE := chartAccessInfo(tt, "Energy chart")
		gs, okG := chartAccessInfo(tt, "Max gradient chart")
		if !okE || !okG {
			t.Fatalf("single-frame charts missing: energy=%v grad=%v", okE, okG)
		}
		if !strings.Contains(es.Name, "Now -0.125000") || !strings.Contains(gs.Name, "Now 0.00e+00") {
			t.Fatalf("single-frame summaries wrong: %q / %q", es.Name, gs.Name)
		}
		assertTimelineCleanSignals(t, tt)
	})
}
