package scene

import (
	"math"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func TestCompilePaletteOverlaysAndRadiusFallbacks(t *testing.T) {
	cell, err := chem.NewLattice(8, 8, 8, 90, 90, 90)
	if err != nil {
		t.Fatal(err)
	}
	st := &chem.Structure{
		Atoms: []chem.Atom{
			{ID: 1, Element: chem.ElementC, Position: chem.Vec3{0, 0, 0}},
			{ID: 2, Element: chem.Element(200), Position: chem.Vec3{1.4, 0, 0}},
		},
		Bonds: []chem.PeriodicBond{{ID: 1, From: 1, To: 2}},
		Cell:  &cell,
	}
	pal := Palette{
		Cursor:     Color{0.1, 0.2, 0.3, 1},
		Vibration:  Color{0.4, 0.5, 0.6, 1},
		CellLine:   Color{0.2, 0.2, 0.2, 1},
		BondColors: BondColorWhite,
	}
	cursorOcc := chem.AtomOccurrence{BaseCellAtom: 1}
	out, err := Compile(st, Params{
		Palette:       pal,
		CursorAtom:    &cursorOcc,
		Displacements: []AtomDisplacement{{Atom: 1, Vector: chem.Vec3{1, 0, 0}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Cursor == nil || out.Cursor.Color != pal.Cursor {
		t.Fatalf("cursor color = %+v", out.Cursor)
	}
	if len(out.Lines) != 15 {
		t.Fatalf("lines = %d, want 12 cell + 3 vibration", len(out.Lines))
	}
	for i := 0; i < 12; i++ {
		if out.Lines[i].Color != pal.CellLine {
			t.Fatalf("cell line %d color = %v", i, out.Lines[i].Color)
		}
	}
	for i := 12; i < 15; i++ {
		if out.Lines[i].Color != pal.Vibration {
			t.Fatalf("vibration line %d color = %v", i, out.Lines[i].Color)
		}
	}
	if out.Cylinders[0].ColorA != (Color{1, 1, 1, 1}) || out.Cylinders[0].ColorB != (Color{1, 1, 1, 1}) {
		t.Fatalf("cylinder colors = %v %v", out.Cylinders[0].ColorA, out.Cylinders[0].ColorB)
	}

	// Unknown/out-of-range elements and negative/unset palette colors remain finite.
	for _, scheme := range []ElementColorScheme{ElementColorJmol, ElementColorRasMol, ElementColorPyMOL, ElementColorCYLview} {
		c := elementColorFor(scheme, chem.Element(255))
		if c[3] != 1 {
			t.Fatalf("scheme %v unknown color alpha = %v", scheme, c[3])
		}
	}
	for _, rs := range []RadiusScheme{RadiusBondi, RadiusAlvarez, RadiusCordero} {
		for z := 0; z <= 255; z++ {
			r := radiusBaseFor(rs, chem.Element(z), 0.3, false)
			if r <= 0 || math.IsNaN(float64(r)) || math.IsInf(float64(r), 0) {
				t.Fatalf("scheme %v Z=%d radius %v", rs, z, r)
			}
		}
	}

	if _, err := Compile(st, Params{Palette: Palette{Cursor: Color{2, 0, 0, 1}}}); err == nil {
		t.Fatal("expected invalid palette color error")
	}
	if _, err := Compile(st, Params{BallAndStickVDWScale: -0.2}); err == nil {
		t.Fatal("expected negative BallAndStickVDWScale error")
	}
	if _, err := Compile(st, Params{BallAndStickVDWScale: float32(math.NaN())}); err == nil {
		t.Fatal("expected NaN BallAndStickVDWScale error")
	}
}
