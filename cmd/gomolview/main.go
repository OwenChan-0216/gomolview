// Command gomolview renders molecular and crystallographic structures as PNG images or in a native window.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "gomolview:", err)
		os.Exit(1)
	}
}

type cliOptions struct {
	input          string
	output         string
	width          int
	height         int
	cells          int
	scale          float64
	window         bool
	headless       bool
	controls       bool
	summary        bool
	representation viewer.Representation
	selectOccs     []chem.AtomOccurrence
	selectSet      bool
	selectArg      string
	measurePair    [2]chem.BaseCellAtomID
	measureSet     bool
	measureArg     string
	jsonOutput     bool
	expectedRev    uint64
}

type measurementJSON struct {
	ModelEpoch chem.ModelEpoch     `json:"model_epoch"`
	Revision   uint64              `json:"revision"`
	From       chem.BaseCellAtomID `json:"from"`
	To         chem.BaseCellAtomID `json:"to"`
	Distance   float64             `json:"distance"`
	Unit       string              `json:"unit"`
}

func run(args []string) error {
	return runWithWriter(args, os.Stdout)
}

func runWithWriter(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		writeUsage(stdout)
		return errors.New("input is required: pass -input <file>, -window, or -h for help")
	}
	opts, err := parseFlags(args)
	if errors.Is(err, flag.ErrHelp) {
		writeUsage(stdout)
		return nil
	}
	if err != nil {
		return err
	}

	ctx := context.Background()
	structure, err := loadStructure(ctx, opts.input)
	if err != nil {
		return err
	}
	if err := validateAtomIDs(structure, opts.selectOccs); err != nil {
		return fmt.Errorf("select: %w", err)
	}
	if opts.measureSet {
		ids := []chem.AtomOccurrence{
			{BaseCellAtom: opts.measurePair[0]},
			{BaseCellAtom: opts.measurePair[1]},
		}
		if err := validateAtomIDs(structure, ids); err != nil {
			return fmt.Errorf("measure: %w", err)
		}
	}

	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		return fmt.Errorf("create viewer session: %w", err)
	}

	expected := opts.expectedRev
	if expected == 0 {
		expected = session.Snapshot().Revision
	}
	if err := session.SetSceneParamsIfRevision(expected, viewer.SceneParams{
		Supercell: [3]int{opts.cells, opts.cells, opts.cells},
	}); err != nil {
		return mutationError("set scene parameters", err)
	}

	expected = session.Snapshot().Revision
	if err := session.SetStyleIfRevision(expected, viewer.Style{
		Representation: opts.representation,
	}); err != nil {
		return mutationError("set style", err)
	}

	if opts.selectSet {
		expected = session.Snapshot().Revision
		if err := session.SetSelectionIfRevision(expected, viewer.Selection{
			Atoms: opts.selectOccs,
		}); err != nil {
			return mutationError("set selection", err)
		}
	}
	session.FitCamera()

	emitSummary := opts.summary || (opts.jsonOutput && !opts.measureSet)
	summary := session.Summary()
	var distance float64
	if opts.measureSet {
		from := chem.AtomOccurrence{BaseCellAtom: opts.measurePair[0], CellOffset: chem.CellOffset{}}
		to := chem.AtomOccurrence{BaseCellAtom: opts.measurePair[1], CellOffset: chem.CellOffset{}}
		distance, err = session.MeasureDistance(from, to)
		if err != nil {
			return fmt.Errorf("measure distance between atoms %d and %d: %w", from.BaseCellAtom, to.BaseCellAtom, err)
		}
		if math.IsNaN(distance) || math.IsInf(distance, 0) {
			return fmt.Errorf("measure distance between atoms %d and %d returned non-finite value %v", from.BaseCellAtom, to.BaseCellAtom, distance)
		}
	}

	if emitSummary || opts.measureSet {
		if err := writeResults(stdout, emitSummary, summary, distance, opts); err != nil {
			return err
		}
	}

	if opts.window {
		return runWindow(session, filepath.Base(opts.input), opts.width, opts.height, float32(opts.scale), opts.controls)
	}
	if opts.output == "" {
		return nil
	}

	dst := image.NewRGBA(image.Rect(0, 0, opts.width, opts.height))
	renderer := viewer.NewRenderer()
	renderOpts := viewer.RenderOptions{
		Quality:    viewer.QualityFinal,
		Scale:      float32(opts.scale),
		Background: [4]float32{0.03, 0.04, 0.06, 1},
	}
	if err := renderer.Render(ctx, dst, session.Snapshot(), renderOpts); err != nil {
		return fmt.Errorf("render structure: %w", err)
	}
	if err := writePNG(opts.output, dst); err != nil {
		return err
	}
	return nil
}

func newCLIFlagSet(opts *cliOptions, repName *string) *flag.FlagSet {
	flags := flag.NewFlagSet("gomolview", flag.ContinueOnError)
	flags.StringVar(&opts.input, "input", "", "input XYZ, ExtXYZ, or CIF structure (optionally .gz)")
	flags.StringVar(&opts.output, "out", "", "output PNG path")
	flags.IntVar(&opts.width, "width", 1280, "output width in physical pixels")
	flags.IntVar(&opts.height, "height", 720, "output height in physical pixels")
	flags.IntVar(&opts.cells, "cells", 1, "uniform supercell multiplier")
	flags.Float64Var(&opts.scale, "scale", 1, "internal render scale in (0,1]")
	flags.BoolVar(&opts.window, "window", false, "open the native MyGo viewer window")
	flags.BoolVar(&opts.headless, "headless", false, "run without a native window (default when -window is not set; incompatible with -window)")
	flags.BoolVar(&opts.controls, "controls", true, "show the controls sidebar in the native window")
	flags.BoolVar(&opts.summary, "summary", false, "print the structure summary")
	flags.StringVar(repName, "representation", "ball-and-stick", "representation: ball-and-stick, wireframe, or cpk")
	flags.StringVar(&opts.selectArg, "select", "", "comma-separated base-cell atom IDs to select")
	flags.StringVar(&opts.measureArg, "measure", "", "measure distance in angstroms between two base-cell atom IDs (id1,id2)")
	flags.BoolVar(&opts.jsonOutput, "json", false, "emit summary or measurement as JSON (defaults to summary without -measure)")
	flags.Uint64Var(&opts.expectedRev, "expected-rev", 0, "expected session revision for optimistic updates (0 uses current revision)")
	return flags
}

func writeUsage(w io.Writer) {
	_, _ = io.WriteString(w, `GoMolView renders molecular and crystallographic structures as PNG images or in a native window.

Usage:
  gomolview -input <structure> (-out <image.png> | -window | -summary | -json | -measure id1,id2) [options]

Supported input formats: .xyz, .extxyz, .cif (optionally .gz).
Double-clicking the executable runs without arguments and exits after printing this help;
run from a terminal or shortcut with arguments, or pass -window to open the viewer window.

Examples:
  gomolview -input water.xyz -out water.png
  gomolview -input crystal.cif -window
  gomolview -input water.xyz -summary

Options:
`)
	var repName string
	flags := newCLIFlagSet(&cliOptions{}, &repName)
	flags.SetOutput(w)
	flags.PrintDefaults()
}

func parseFlags(args []string) (cliOptions, error) {
	var opts cliOptions
	var repName string
	flags := newCLIFlagSet(&opts, &repName)
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, flag.ErrHelp
		}
		return opts, fmt.Errorf("parse flags: %w", err)
	}
	if flags.NArg() != 0 {
		return opts, fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "select":
			opts.selectSet = true
		case "measure":
			opts.measureSet = true
		}
	})

	rep, err := parseRepresentation(repName)
	if err != nil {
		return opts, err
	}
	if opts.width <= 0 || opts.height <= 0 {
		return opts, fmt.Errorf("width and height must be positive")
	}
	if opts.cells <= 0 {
		return opts, fmt.Errorf("cells must be positive")
	}
	if opts.input == "" {
		return opts, fmt.Errorf("input is required: pass -input <file> (or -h for help)")
	}
	if opts.window && opts.headless {
		return opts, fmt.Errorf("-headless and -window cannot be combined")
	}
	if opts.selectSet {
		occurrences, err := parseSelection(opts.selectArg)
		if err != nil {
			return opts, err
		}
		opts.selectOccs = occurrences
	}
	if opts.measureSet {
		pair, err := parseMeasurePair(opts.measureArg)
		if err != nil {
			return opts, err
		}
		opts.measurePair = pair
	}
	if opts.output == "" && !opts.window && !opts.summary && !opts.measureSet && !opts.jsonOutput {
		return opts, fmt.Errorf("out is required without -window, -summary, -measure, or -json")
	}

	opts.representation = rep
	return opts, nil
}

func parseRepresentation(name string) (viewer.Representation, error) {
	switch name {
	case "ball-and-stick":
		return viewer.RepresentationBallAndStick, nil
	case "wireframe":
		return viewer.RepresentationWireframe, nil
	case "cpk":
		return viewer.RepresentationSpaceFilling, nil
	default:
		return 0, fmt.Errorf("unsupported -representation %q: must be ball-and-stick, wireframe, or cpk", name)
	}
}

func representationName(rep viewer.Representation) (string, error) {
	switch rep {
	case viewer.RepresentationBallAndStick:
		return "ball-and-stick", nil
	case viewer.RepresentationWireframe:
		return "wireframe", nil
	case viewer.RepresentationSpaceFilling:
		return "cpk", nil
	default:
		return "", fmt.Errorf("unsupported representation value %d", uint8(rep))
	}
}

func parseSelection(s string) ([]chem.AtomOccurrence, error) {
	parts := strings.Split(s, ",")
	seen := make(map[chem.BaseCellAtomID]struct{}, len(parts))
	out := make([]chem.AtomOccurrence, 0, len(parts))
	for _, part := range parts {
		id, err := parseAtomID(part)
		if err != nil {
			return nil, fmt.Errorf("invalid -select value: %w", err)
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, chem.AtomOccurrence{
			BaseCellAtom: id,
			CellOffset:   chem.CellOffset{},
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("-select requires at least one atom ID")
	}
	return out, nil
}

func parseMeasurePair(s string) ([2]chem.BaseCellAtomID, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return [2]chem.BaseCellAtomID{}, fmt.Errorf("invalid -measure value %q: expected id1,id2", s)
	}
	a, err := parseAtomID(parts[0])
	if err != nil {
		return [2]chem.BaseCellAtomID{}, fmt.Errorf("invalid -measure value: %w", err)
	}
	b, err := parseAtomID(parts[1])
	if err != nil {
		return [2]chem.BaseCellAtomID{}, fmt.Errorf("invalid -measure value: %w", err)
	}
	return [2]chem.BaseCellAtomID{a, b}, nil
}

func parseAtomID(s string) (chem.BaseCellAtomID, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, fmt.Errorf("atom ID must not be empty")
	}
	for _, r := range trimmed {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid atom ID %q: must be a non-negative decimal integer", s)
		}
	}
	v, err := strconv.ParseUint(trimmed, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid atom ID %q: %w", s, err)
	}
	return chem.BaseCellAtomID(v), nil
}

func validateAtomIDs(structure *chem.Structure, occurrences []chem.AtomOccurrence) error {
	known := make(map[chem.BaseCellAtomID]struct{}, len(structure.Atoms))
	for _, atom := range structure.Atoms {
		known[atom.ID] = struct{}{}
	}
	for _, occ := range occurrences {
		if _, ok := known[occ.BaseCellAtom]; !ok {
			return fmt.Errorf("unknown base-cell atom ID %d", occ.BaseCellAtom)
		}
	}
	return nil
}

func mutationError(op string, err error) error {
	if errors.Is(err, viewer.ErrStaleRevision) {
		return fmt.Errorf("stale revision during %s: %w", op, err)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func writeResults(stdout io.Writer, emitSummary bool, summary viewer.Summary, distance float64, opts cliOptions) error {
	if opts.jsonOutput {
		return writeJSONResults(stdout, emitSummary, summary, distance, opts)
	}
	if emitSummary {
		name, err := representationName(summary.Representation)
		if err != nil {
			return err
		}
		text := fmt.Sprintf(
			"model_epoch: %d\nrevision: %d\natoms: %d\nbonds: %d\nperiodic: %t\nrepresentation: %s\nsupercell: [%d, %d, %d]\nselected: %d\n",
			summary.ModelEpoch, summary.Revision, summary.Atoms, summary.Bonds, summary.Periodic,
			name, summary.Supercell[0], summary.Supercell[1], summary.Supercell[2], summary.Selected,
		)
		if _, err := io.WriteString(stdout, text); err != nil {
			return fmt.Errorf("write summary: %w", err)
		}
	}
	if opts.measureSet {
		if _, err := fmt.Fprintf(stdout, "distance: %.6f Å\n", distance); err != nil {
			return fmt.Errorf("write measurement: %w", err)
		}
	}
	return nil
}

func writeJSONResults(stdout io.Writer, emitSummary bool, summary viewer.Summary, distance float64, opts cliOptions) error {
	var summaryPayload *viewer.Summary
	if emitSummary {
		s := summary
		summaryPayload = &s
	}
	var measurePayload *measurementJSON
	if opts.measureSet {
		measurePayload = &measurementJSON{
			ModelEpoch: summary.ModelEpoch,
			Revision:   summary.Revision,
			From:       opts.measurePair[0],
			To:         opts.measurePair[1],
			Distance:   distance,
			Unit:       "angstrom",
		}
	}

	var payload any
	switch {
	case summaryPayload != nil && measurePayload != nil:
		payload = struct {
			Summary     *viewer.Summary  `json:"summary"`
			Measurement *measurementJSON `json:"measurement"`
		}{Summary: summaryPayload, Measurement: measurePayload}
	case summaryPayload != nil:
		payload = summaryPayload
	default:
		payload = measurePayload
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return fmt.Errorf("encode JSON output: %w", err)
	}
	return nil
}

func loadStructure(ctx context.Context, path string) (*chem.Structure, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open structure: %w", err)
	}
	defer func() { _ = file.Close() }()

	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return nil, fmt.Errorf("open gzip stream: %w", err)
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	}

	limits := chem.DefaultLimits()
	innerName := strings.TrimSuffix(strings.ToLower(path), ".gz")
	ext := filepath.Ext(innerName)
	var structure *chem.Structure
	switch ext {
	case ".xyz":
		structure, err = chem.ParseXYZ(ctx, reader, limits)
	case ".extxyz":
		structure, err = chem.ParseExtXYZ(ctx, reader, limits)
	case ".cif":
		structure, err = chem.ParseCIF(ctx, reader, limits)
	default:
		return nil, fmt.Errorf("unsupported structure extension %q", ext)
	}
	if err != nil {
		return nil, fmt.Errorf("parse structure: %w", err)
	}
	structure.Bonds, err = chem.InferBonds(ctx, structure, limits, chem.BondInferenceOptions{})
	if err != nil {
		return nil, fmt.Errorf("infer bonds: %w", err)
	}
	structure.Epoch = 1
	return structure, nil
}

func writePNG(path string, img image.Image) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create PNG: %w", err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode PNG: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close PNG: %w", err)
	}
	return nil
}
