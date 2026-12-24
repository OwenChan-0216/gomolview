package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRunWaterPNG(t *testing.T) {
	output := filepath.Join(t.TempDir(), "water.png")
	err := run([]string{
		"-input", filepath.Join("..", "..", "testdata", "corpus", "water.xyz"),
		"-out", output,
		"-width", "320",
		"-height", "240",
	})
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(file)
	if err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if got, want := image.Bounds().Dx(), 320; got != want {
		t.Fatalf("width = %d, want %d", got, want)
	}
	if got, want := image.Bounds().Dy(), 240; got != want {
		t.Fatalf("height = %d, want %d", got, want)
	}
}

func TestRunMOFSupercellPNG(t *testing.T) {
	output := filepath.Join(t.TempDir(), "crystal.png")
	err := run([]string{
		"-input", filepath.Join("..", "..", "testdata", "corpus", "mof-mof5-1516287.cif"),
		"-out", output,
		"-width", "128",
		"-height", "128",
		"-cells", "2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatal(err)
	}
}

func TestRunRejectsUnsupportedExtension(t *testing.T) {
	if err := run([]string{"-input", "structure.pdb", "-out", "out.png"}); err == nil {
		t.Fatal("expected unsupported extension error")
	}
}
