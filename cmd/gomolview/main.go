// Command gomolview renders molecular and crystallographic structures as PNG images or in a native window.
package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gomolview:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("gomolview", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	input := flags.String("input", "", "input XYZ or CIF structure")
	output := flags.String("out", "", "output PNG path")
	width := flags.Int("width", 1280, "output width in physical pixels")
	height := flags.Int("height", 720, "output height in physical pixels")
	cells := flags.Int("cells", 1, "uniform supercell multiplier")
	scale := flags.Float64("scale", 1, "internal render scale in (0,1]")
	window := flags.Bool("window", false, "open the native MyGo viewer window")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" {
		return fmt.Errorf("input is required")
	}
	if *output == "" && !*window {
		return fmt.Errorf("out is required without -window")
	}
	if *width <= 0 || *height <= 0 {
		return fmt.Errorf("width and height must be positive")
	}
	if *cells <= 0 {
		return fmt.Errorf("cells must be positive")
	}

	ctx := context.Background()
	structure, err := loadStructure(ctx, *input)
	if err != nil {
		return err
	}
	session, err := viewer.NewSession(structure, viewer.Camera{}, viewer.Style{})
	if err != nil {
		return fmt.Errorf("create viewer session: %w", err)
	}
	if err := session.SetSceneParams(viewer.SceneParams{
		Supercell: [3]int{*cells, *cells, *cells},
	}); err != nil {
		return fmt.Errorf("compile scene: %w", err)
	}

	if *window {
		return runWindow(session, filepath.Base(*input), *width, *height, float32(*scale))
	}

	dst := image.NewRGBA(image.Rect(0, 0, *width, *height))
	renderer := viewer.NewRenderer()
	opts := viewer.RenderOptions{
		Quality:    viewer.QualityFinal,
		Scale:      float32(*scale),
		Background: [4]float32{0.03, 0.04, 0.06, 1},
	}
	if err := renderer.Render(ctx, dst, session.Snapshot(), opts); err != nil {
		return fmt.Errorf("render structure: %w", err)
	}
	if err := writePNG(*output, dst); err != nil {
		return err
	}
	return nil
}

func loadStructure(ctx context.Context, path string) (*chem.Structure, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open structure: %w", err)
	}
	limits := chem.DefaultLimits()
	var structure *chem.Structure
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xyz":
		structure, err = chem.ParseXYZ(ctx, file, limits)
	case ".cif":
		structure, err = chem.ParseCIF(ctx, file, limits)
	default:
		err = fmt.Errorf("unsupported structure extension %q", filepath.Ext(path))
	}
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("parse structure: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close structure: %w", err)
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
