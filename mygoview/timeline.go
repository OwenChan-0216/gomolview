package mygoview

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/icons"
	"github.com/OwenChan-0216/gomolview/trajectory"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	timelineFrameInterval = 150 * time.Millisecond
	vibrationTickInterval = time.Second / 30
	vibrationCyclePeriod  = 600 * time.Millisecond
	vibrationPhaseStep    = 2 * math.Pi * float64(vibrationTickInterval) / float64(vibrationCyclePeriod)

	// vibrationVisualAmplitude is the maximum atom excursion in Angstroms of the
	// visual sinusoidal preview. It is a pure display scale on normalized mode
	// direction vectors, NOT a physical vibrational amplitude (which would depend
	// on temperature, quantum state, or mode energy).
	vibrationVisualAmplitude = 0.25

	// modeArrowLength is the longest displacement arrow in Angstroms shown on the
	// equilibrium geometry for a selected mode.
	modeArrowLength = 0.35

	modeNoneValue = "none"
)

// ErrNilDocument reports TimelineOptions without a trajectory Document.
var ErrNilDocument = errors.New("mygoview: nil trajectory document")

// ErrEmptyTrajectory reports a trajectory document with no frames.
var ErrEmptyTrajectory = errors.New("mygoview: trajectory document has no frames")

// TimelineOptions configures a TimelineControls panel. Document provides the
// trajectory frames and optional harmonic modes; Session is the shared viewer
// session updated on frame or vibration changes; Component is invalidated after
// each update so mounted viewports render the new geometry.
type TimelineOptions struct {
	// Document is the parsed trajectory document. It must be non-nil and have at
	// least one frame.
	Document *trajectory.Document
	// Session is the viewer session. It must be non-nil and created from one of
	// the document's frame structures so model epochs match.
	Session *viewer.Session
	// Component is the viewport invalidated after session changes. It must be
	// non-nil.
	Component *Component
}

type timelineMode struct {
	label       string
	displaceArg int // zero-based index into Vibrations.Modes
	vectors     []viewer.AtomDisplacement
	invMaxNorm  float64
	irText      string
}

// TimelineControls is a MyGo panel outside the viewport with trajectory frame
// navigation/playback and harmonic vibration mode preview. All handlers and
// timers run on the main thread. Frame switches preserve the session's camera,
// style, selection, and model epoch.
type TimelineControls struct {
	doc       *trajectory.Document
	session   *viewer.Session
	component *Component

	bonds         []chem.PeriodicBond
	modes         []timelineMode
	refFrame      int
	modeValues    []string
	modeLabels    map[string]string
	modeByOption  map[string]int
	irSpectrum    vibrationSpectrum
	ramanSpectrum vibrationSpectrum

	framePos  *ui.Signal[float64]
	playing   *ui.Signal[bool]
	vibrating *ui.Signal[bool]
	modeValue *ui.Signal[string]
	errText   *ui.Signal[string]

	// Main-thread-only timer and lifecycle state.
	ctx        *ui.Context
	playCancel func()
	vibCancel  func()
	phase      float64
	displaced  bool
	closed     bool
}

// NewTimelineControls creates a TimelineControls from opts. Inferred bonds from
// frame 0 are computed once and shared read-only across displayed frames; bond
// inference failures are reported in the panel without blocking navigation.
func NewTimelineControls(opts TimelineOptions) (*TimelineControls, error) {
	if opts.Document == nil {
		return nil, ErrNilDocument
	}
	if opts.Session == nil {
		return nil, ErrNilSession
	}
	if opts.Component == nil {
		return nil, ErrNilComponent
	}
	n := len(opts.Document.Frames)
	if n == 0 {
		return nil, ErrEmptyTrajectory
	}

	st0, err := opts.Document.Structure(0)
	if err != nil {
		return nil, fmt.Errorf("timeline frame 0 structure: %w", err)
	}
	atomIDs := make([]chem.BaseCellAtomID, len(st0.Atoms))
	for i, a := range st0.Atoms {
		atomIDs[i] = a.ID
	}

	bonds, bondErr := chem.InferBonds(context.Background(), st0, chem.DefaultLimits(), chem.BondInferenceOptions{})

	c := &TimelineControls{
		doc:          opts.Document,
		session:      opts.Session,
		component:    opts.Component,
		bonds:        bonds,
		framePos:     ui.NewSignal(0.0),
		playing:      ui.NewSignal(false),
		vibrating:    ui.NewSignal(false),
		modeValue:    ui.NewSignal(modeNoneValue),
		errText:      ui.NewSignal(""),
		modeLabels:   map[string]string{modeNoneValue: "None"},
		modeByOption: make(map[string]int),
		modeValues:   []string{modeNoneValue},
	}

	if vib := opts.Document.Vibrations; vib != nil {
		c.refFrame = min(max(vib.FrameIndex, 0), n-1)
		for sliceIdx, m := range vib.Modes {
			if m.Kind != trajectory.KindVibration && m.Kind != "" {
				continue
			}
			var maxNorm float64
			for _, d := range m.Displacement {
				maxNorm = math.Max(maxNorm, vec3Norm(d))
			}
			invMaxNorm := 0.0
			if maxNorm > 1e-12 {
				invMaxNorm = 1 / maxNorm
			}
			vectors := make([]viewer.AtomDisplacement, 0, len(m.Displacement))
			for i, d := range m.Displacement {
				if i >= len(atomIDs) || invMaxNorm == 0 {
					continue
				}
				scale := modeArrowLength * invMaxNorm
				x, y, z := float64(d[0])*scale, float64(d[1])*scale, float64(d[2])*scale
				if math.Sqrt(x*x+y*y+z*z) < 1e-4 {
					continue
				}
				vectors = append(vectors, viewer.AtomDisplacement{
					Atom:   atomIDs[i],
					Vector: viewer.Vec3{float32(x), float32(y), float32(z)},
				})
			}

			option := timelineModeOption(len(c.modes))
			label := formatModeLabel(m.Index, m.Frequency)
			irText := formatModeDetails(m)
			c.modeByOption[option] = len(c.modes)
			c.modeLabels[option] = label
			c.modeValues = append(c.modeValues, option)
			c.modes = append(c.modes, timelineMode{
				label:       label,
				displaceArg: sliceIdx,
				vectors:     vectors,
				invMaxNorm:  invMaxNorm,
				irText:      irText,
			})
		}
		c.irSpectrum = newVibrationSpectrum(c.modes, vib.Modes, spectrumIR)
		c.ramanSpectrum = newVibrationSpectrum(c.modes, vib.Modes, spectrumRaman)
	}

	if bondErr != nil {
		c.errText.Set(bondErr.Error())
	}
	return c, nil
}

func formatModeDetails(m trajectory.VibrationMode) string {
	parts := []string{}
	if m.HasIRIntensity || m.IRIntensity != 0 {
		parts = append(parts, fmt.Sprintf("IR intensity: %.1f km/mol", m.IRIntensity))
	}
	if m.HasRamanActivity || m.RamanActivity != 0 {
		parts = append(parts, fmt.Sprintf("Raman: %.2f Å⁴/amu", m.RamanActivity))
	}
	if m.HasReducedMass || m.ReducedMass != 0 {
		parts = append(parts, fmt.Sprintf("Reduced mass: %.3f amu", m.ReducedMass))
	}
	return strings.Join(parts, " · ")
}

func formatModeLabel(index int, frequency float64) string {
	if frequency < 0 {
		return fmt.Sprintf("Mode %d — %.1fi cm^-1", index, math.Abs(frequency))
	}
	return fmt.Sprintf("Mode %d — %.1f cm^-1", index, frequency)
}

func vec3Norm(v chem.Vec3) float64 {
	return math.Sqrt(float64(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]))
}

// View builds the timeline, optimization curve, and vibration controls element
// tree in the current MyGo view context. It is meant to be mounted outside the
// viewport, in the side panel. Cleanup cancels all pending timers, clears
// vibration arrows, and restores equilibrium geometry if a displaced preview
// was active.
func (c *TimelineControls) View() ui.Element {
	c.ctx = ui.Current()
	c.closed = false
	n := len(c.doc.Frames)
	hasModes := len(c.modes) > 0

	root := ui.Column().Style(
		style.Width(style.Fill),
		style.Shrink(0),
		style.Gap(6),
		style.Padding(8),
		style.Background(style.Palette.Surface),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border),
		style.Radius(6),
	)
	ui.OnCleanup(func() {
		c.cleanupState()
	})

	ui.Watch(func() bool {
		return c.component.Animating()
	}, func(anim, _ bool) {
		if !anim {
			return
		}
		c.stopPlaybackTimer()
		c.stopVibrationTimerOnly()
		c.restoreEquilibriumIfNeeded()
	})

	root.Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Button("").Label("Prev").Tooltip("Previous frame").Key("timeline-prev").Style(toolbarIconButtonStyle()).Disabled(func() bool {
				return c.component.Animating() || c.vibrating.Get() || n <= 1 || c.frameIndexTracked() <= 0
			}).OnClick(func() {
				c.stepFrame(-1)
			}).Children(func() {
				toolbarIcon(icons.ChevronLeft)
			})

			ui.StepSlider(c.framePos, 0, float64(n-1), 1).
				Label("Frame").
				Key("timeline-frame-slider").
				Style(style.Grow(1), style.Basis(80), style.MinWidth(40), style.Shrink(1)).
				Disabled(func() bool {
					return c.component.Animating() || c.vibrating.Get() || n <= 1
				}).
				OnChange(func() {
					c.onSliderInput()
				})

			ui.Button("").Label("Next").Tooltip("Next frame").Key("timeline-next").Style(toolbarIconButtonStyle()).Disabled(func() bool {
				return c.component.Animating() || c.vibrating.Get() || n <= 1 || c.frameIndexTracked() >= n-1
			}).OnClick(func() {
				c.stepFrame(1)
			}).Children(func() {
				toolbarIcon(icons.ChevronRight)
			})

			ui.Button("").Label(func() string {
				if c.playing.Get() {
					return "Pause"
				}
				return "Play"
			}).Tooltip(func() string {
				if c.playing.Get() {
					return "Pause playback"
				}
				return "Play frames"
			}).Key("timeline-play").Style(toolbarIconButtonStyle()).Disabled(func() bool {
				return c.component.Animating() || c.vibrating.Get() || n <= 1
			}).OnClick(func() {
				c.togglePlay()
			}).Children(func() {
				ui.Icon(func() *ui.SVG {
					if c.playing.Get() {
						return icons.Pause
					}
					return icons.Play
				}).Style(style.Width(16), style.Height(16))
			})
		})

		ui.Text(func() string {
			idx := c.frameIndexTracked()
			return fmt.Sprintf("Frame %d / %d", idx+1, n)
		}).Style(style.FontSize(12), style.Shrink(0))
		ui.Text(func() string {
			return c.frameMetaText(c.frameIndexTracked())
		}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))

		c.optimizationCharts()

		if !c.doc.Complete {
			ui.Text("Incomplete trajectory (partial data)").Style(
				style.FontSize(12),
				style.TextColor(style.Palette.TextMuted),
			)
		}

		if hasModes {
			c.vibrationSpectra()

			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text("Vibration mode").Style(style.Shrink(0))
				ui.SelectNamed(c.modeValue, c.modeValues, func(v string) string {
					if label, ok := c.modeLabels[v]; ok {
						return label
					}
					return v
				}).
					Label("Mode").
					Key("vibration-mode").
					Style(style.MinWidth(0), style.Grow(1), style.Shrink(1)).
					Disabled(func() bool { return c.component.Animating() }).
					OnChange(func() {
						c.onModeInput()
					})
			})

			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Button("").Label("Vibrate").Tooltip("Start vibration preview").Key("timeline-vibrate").Style(toolbarIconButtonStyle()).Disabled(func() bool {
					return c.component.Animating() || c.vibrating.Get() || c.modeValue.Get() == modeNoneValue
				}).OnClick(func() {
					c.startVibration()
				}).Children(func() {
					toolbarIcon(icons.AudioLines)
				})

				ui.Button("").Label("Stop").Tooltip("Stop vibration preview").Key("timeline-vibrate-stop").Style(toolbarIconButtonStyle()).Disabled(func() bool {
					return c.component.Animating() || !c.vibrating.Get()
				}).OnClick(func() {
					c.stopVibrationByUser()
				}).Children(func() {
					toolbarIcon(icons.Square)
				})
			})

			ui.Show(func() bool {
				return c.modeValue.Get() != modeNoneValue && c.modeDetailsText(c.modeValue.Get()) != ""
			}, func() {
				ui.Text(func() string {
					return c.modeDetailsText(c.modeValue.Get())
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		}

		ui.Show(func() bool { return c.errText.Get() != "" }, func() {
			ui.Text(func() string { return "Error: " + c.errText.Get() }).Style(
				style.FontSize(12),
				style.TextColor(style.Palette.TextMuted),
			)
		})
	})
	return root
}

// Close cancels playback and vibration timers and clears any vibration overlay
// or displaced preview from the session. It is idempotent and safe to call after
// the window closes.
func (c *TimelineControls) Close() {
	if c.closed {
		return
	}
	c.closed = true
	c.cleanupState()
}

func (c *TimelineControls) cleanupState() {
	c.stopPlaybackTimer()
	c.stopVibrationTimerOnly()
	c.restoreEquilibriumIfNeeded()
	if err := c.session.SetVibrationVectors(nil); err != nil && !c.closed {
		c.reportError(err)
	}
	if c.modeValue.Peek() != modeNoneValue {
		c.modeValue.Set(modeNoneValue)
	}
	c.component.Invalidate()
}

func (c *TimelineControls) uiContext() *ui.Context {
	if c.ctx != nil {
		return c.ctx
	}
	return ui.Current()
}

func (c *TimelineControls) isLocked() bool {
	return c.closed || c.component.Animating()
}

func (c *TimelineControls) frameIndexTracked() int {
	return c.clampFrame(int(math.Round(c.framePos.Get())))
}

func (c *TimelineControls) currentFrame() int {
	return c.clampFrame(int(math.Round(c.framePos.Peek())))
}

func (c *TimelineControls) clampFrame(idx int) int {
	n := len(c.doc.Frames)
	if n == 0 {
		return 0
	}
	return min(max(idx, 0), n-1)
}

func (c *TimelineControls) reportError(err error) {
	if err != nil {
		c.errText.Set(err.Error())
		return
	}
	if c.errText.Peek() != "" {
		c.errText.Set("")
	}
}

func (c *TimelineControls) frameStructure(idx int) (*chem.Structure, error) {
	st, err := c.doc.Structure(c.clampFrame(idx))
	if err != nil {
		return nil, err
	}
	st.Bonds = c.bonds
	return st, nil
}

func (c *TimelineControls) applyFrameGeometry(idx int) bool {
	st, err := c.frameStructure(idx)
	if err != nil {
		c.reportError(err)
		return false
	}
	if err := c.session.SetTrajectoryFrame(st); err != nil {
		c.reportError(err)
		return false
	}
	c.displaced = false
	c.framePos.Set(float64(c.clampFrame(idx)))
	c.reportError(nil)
	c.component.Invalidate()
	return true
}

func (c *TimelineControls) restoreEquilibriumIfNeeded() {
	if !c.displaced {
		return
	}
	st, err := c.frameStructure(c.currentFrame())
	if err == nil {
		err = c.session.SetTrajectoryFrame(st)
	}
	if err != nil && !c.closed {
		c.reportError(err)
		return
	}
	c.displaced = false
	c.component.Invalidate()
}

func (c *TimelineControls) stepFrame(delta int) {
	if c.isLocked() || c.vibrating.Peek() {
		return
	}
	c.stopPlaybackTimer()
	c.leaveModePreview()
	c.applyFrameGeometry(c.currentFrame() + delta)
}

func (c *TimelineControls) onSliderInput() {
	if c.isLocked() || c.vibrating.Peek() {
		return
	}
	c.stopPlaybackTimer()
	target := c.clampFrame(int(math.Round(c.framePos.Peek())))
	c.leaveModePreview()
	c.applyFrameGeometry(target)
}

// leaveModePreview resets the mode selector to None and clears arrows without
// touching frame geometry. Programmatic modeValue.Set does not fire Select's
// OnChange, so the clear is performed explicitly here.
func (c *TimelineControls) leaveModePreview() {
	if c.modeValue.Peek() == modeNoneValue {
		return
	}
	c.modeValue.Set(modeNoneValue)
	if err := c.session.SetVibrationVectors(nil); err != nil {
		c.reportError(err)
	}
}

func (c *TimelineControls) onModeInput() {
	if c.isLocked() {
		return
	}
	c.stopPlaybackTimer()
	c.stopVibrationTimerOnly()
	c.phase = 0

	option := c.modeValue.Peek()
	if option == modeNoneValue {
		if !c.applyFrameGeometry(c.currentFrame()) {
			return
		}
		if err := c.session.SetVibrationVectors(nil); err != nil {
			c.reportError(err)
			return
		}
		c.reportError(nil)
		c.component.Invalidate()
		return
	}

	pos, ok := c.modeByOption[option]
	if !ok || pos < 0 || pos >= len(c.modes) {
		return
	}
	m := c.modes[pos]
	if !c.applyFrameGeometry(c.refFrame) {
		return
	}
	if err := c.session.SetVibrationVectors(m.vectors); err != nil {
		c.reportError(err)
		return
	}
	c.reportError(nil)
	c.component.Invalidate()
}

func (c *TimelineControls) lookupSelectedMode() (timelineMode, bool) {
	pos, ok := c.modeByOption[c.modeValue.Peek()]
	if !ok || pos < 0 || pos >= len(c.modes) {
		return timelineMode{}, false
	}
	return c.modes[pos], true
}

func (c *TimelineControls) modeDetailsText(option string) string {
	pos, ok := c.modeByOption[option]
	if !ok || pos < 0 || pos >= len(c.modes) {
		return ""
	}
	return c.modes[pos].irText
}

func (c *TimelineControls) togglePlay() {
	if c.playing.Peek() {
		c.stopPlaybackTimer()
		return
	}
	if c.isLocked() || c.vibrating.Peek() || len(c.doc.Frames) <= 1 {
		return
	}
	c.startPlayback()
}

func (c *TimelineControls) startPlayback() {
	n := len(c.doc.Frames)
	c.leaveModePreview()
	c.restoreEquilibriumIfNeeded()
	if c.currentFrame() >= n-1 {
		if !c.applyFrameGeometry(0) {
			return
		}
	}
	c.playing.Set(true)
	c.scheduleFrameTick()
}

func (c *TimelineControls) scheduleFrameTick() {
	if c.closed || !c.playing.Peek() {
		return
	}
	ctx := c.uiContext()
	if ctx == nil {
		c.stopPlaybackTimer()
		return
	}
	n := len(c.doc.Frames)
	c.playCancel = ctx.After(timelineFrameInterval, func() {
		c.playCancel = nil
		if c.closed || !c.playing.Peek() || c.component.Animating() {
			c.stopPlaybackTimer()
			return
		}
		next := c.currentFrame() + 1
		if next >= n {
			c.stopPlaybackTimer()
			return
		}
		if !c.applyFrameGeometry(next) || next >= n-1 {
			c.stopPlaybackTimer()
			return
		}
		c.scheduleFrameTick()
	})
}

func (c *TimelineControls) stopPlaybackTimer() {
	if c.playCancel != nil {
		c.playCancel()
		c.playCancel = nil
	}
	if c.playing.Peek() {
		c.playing.Set(false)
	}
}

func (c *TimelineControls) startVibration() {
	if c.isLocked() || c.vibrating.Peek() {
		return
	}
	m, ok := c.lookupSelectedMode()
	if !ok {
		return
	}
	c.stopPlaybackTimer()
	if !c.applyFrameGeometry(c.refFrame) {
		return
	}
	// Arrows stay shown on the equilibrium positions while the atoms oscillate.
	if err := c.session.SetVibrationVectors(m.vectors); err != nil {
		c.reportError(err)
		return
	}
	c.phase = 0
	c.vibrating.Set(true)
	c.scheduleVibrationTick()
}

func (c *TimelineControls) scheduleVibrationTick() {
	if c.closed || !c.vibrating.Peek() {
		return
	}
	ctx := c.uiContext()
	if ctx == nil {
		c.stopVibrationTimerOnly()
		return
	}
	c.vibCancel = ctx.After(vibrationTickInterval, func() {
		c.vibCancel = nil
		if c.closed || !c.vibrating.Peek() || c.component.Animating() {
			c.stopVibrationByUser()
			return
		}
		m, ok := c.lookupSelectedMode()
		if !ok {
			c.stopVibrationByUser()
			return
		}
		c.phase += vibrationPhaseStep
		if c.phase >= 2*math.Pi {
			c.phase -= 2 * math.Pi
		}
		// Visual preview only: scale the mode's direction field so its largest
		// atom excursion is vibrationVisualAmplitude (about 0.25 Angstrom) times
		// sin(phase). This is not a physical vibrational amplitude in Angstroms.
		amplitude := vibrationVisualAmplitude * math.Sin(c.phase) * m.invMaxNorm
		st, err := c.doc.DisplacedStructure(m.displaceArg, amplitude)
		if err != nil {
			c.reportError(err)
			c.stopVibrationByUser()
			return
		}
		st.Bonds = c.bonds
		if err := c.session.SetTrajectoryFrame(st); err != nil {
			c.reportError(err)
			c.stopVibrationByUser()
			return
		}
		c.displaced = true
		c.reportError(nil)
		c.component.Invalidate()
		c.scheduleVibrationTick()
	})
}

func (c *TimelineControls) stopVibrationByUser() {
	c.stopVibrationTimerOnly()
	c.restoreEquilibriumIfNeeded()
}

func (c *TimelineControls) stopVibrationTimerOnly() {
	if c.vibCancel != nil {
		c.vibCancel()
		c.vibCancel = nil
	}
	if c.vibrating.Peek() {
		c.vibrating.Set(false)
	}
	c.phase = 0
}

func (c *TimelineControls) frameMetaText(idx int) string {
	idx = c.clampFrame(idx)
	f := c.doc.Frames[idx]
	parts := make([]string, 0, 3)
	if f.HasStep {
		parts = append(parts, fmt.Sprintf("Step %d", f.Step))
	}
	if f.HasEnergy {
		parts = append(parts, fmt.Sprintf("Energy %.6f Eh", f.Energy))
	}
	parts = append(parts, fmt.Sprintf("Converged: %t", f.Converged))
	return strings.Join(parts, " · ")
}
