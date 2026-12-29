package viewer

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/raster"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func newPaletteStructure(elements []chem.Element, withCell bool) *chem.Structure {
	st := &chem.Structure{Epoch: 11}
	for i, el := range elements {
		st.Atoms = append(st.Atoms, chem.Atom{
			ID:       chem.BaseCellAtomID(i + 1),
			Element:  el,
			Position: chem.Vec3{float64(i) * 2.8, 0, 0},
		})
		if i > 0 {
			st.Bonds = append(st.Bonds, chem.PeriodicBond{
				ID:     chem.BondID(i),
				From:   chem.BaseCellAtomID(i),
				To:     chem.BaseCellAtomID(i + 1),
				Kind:   chem.BondKindCovalent,
				Source: chem.BondSourceFile,
			})
		}
	}
	if withCell {
		cell, _ := chem.NewLattice(30, 12, 12, 90, 90, 90)
		cell.Periodic = [3]bool{true, true, true}
		st.Cell = &cell
	}
	return st
}

func mustPaletteSession(t *testing.T, st *chem.Structure, style Style) *Session {
	t.Helper()
	s, err := NewSession(st, Camera{}, style)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func renderPaletteFrame(t *testing.T, s *Session, opts RenderOptions) ([]byte, Snapshot) {
	t.Helper()
	snap := s.Snapshot()
	dst := image.NewRGBA(image.Rect(0, 0, 160, 120))
	if err := NewRenderer().Render(context.Background(), dst, snap, opts); err != nil {
		t.Fatal(err)
	}
	return dst.Pix, snap
}

func closeColor(a, b Color) bool {
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-5 {
			return false
		}
	}
	return true
}

func TestScenePaletteDefaultAppearanceUnchanged(t *testing.T) {
	st := newPaletteStructure([]chem.Element{chem.ElementC, chem.ElementO, chem.ElementFe, chem.Element(0)}, false)
	s := mustPaletteSession(t, st, Style{})
	opts := RenderOptions{Scale: 1, Background: [4]float32{0.05, 0.06, 0.07, 1}}

	pix0, snap0 := renderPaletteFrame(t, s, opts)
	if got, want := snap0.scene.Spheres[0].Color, hexColorViewer(0x909090); !closeColor(got, want) {
		t.Fatalf("default C color = %v, want %v", got, want)
	}
	if got, want := snap0.scene.Spheres[2].Color, hexColorViewer(0xE06633); !closeColor(got, want) {
		t.Fatalf("default Fe color = %v, want %v", got, want)
	}
	if got, want := snap0.scene.Spheres[3].Color, hexColorViewer(0xFF1493); !closeColor(got, want) {
		t.Fatalf("default unknown color = %v, want pink %v", got, want)
	}
	if got, want := snap0.scene.Spheres[2].Radius, float32(1.70*0.30); math.Abs(float64(got-want)) > 1e-6 {
		t.Fatalf("default Fe radius = %v, want %v", got, want)
	}
	cyl := snap0.scene.Cylinders[0]
	if !closeColor(cyl.ColorA, hexColorViewer(0x909090)) || !closeColor(cyl.ColorB, hexColorViewer(0xFF0D0D)) {
		t.Fatalf("default bond not two-color: %v %v", cyl.ColorA, cyl.ColorB)
	}

	for _, p := range []ScenePalette{{}, DefaultScenePalette()} {
		if err := s.SetScenePalette(p); err != nil {
			t.Fatal(err)
		}
		pix, _ := renderPaletteFrame(t, s, opts)
		if !bytes.Equal(pix0, pix) {
			t.Fatalf("default palette %v changed rendered pixels", p)
		}
	}
}

func TestSetScenePaletteAtomicAndIfRevision(t *testing.T) {
	st, err := chem.ParseXYZ(context.Background(), strings.NewReader("3\nw\nO 0 0 0\nH 0.8 0.5 0\nH -0.8 0.5 0\n"), chem.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	s := mustPaletteSession(t, st, Style{})
	if err := s.SelectAtoms(SelectionReplace, []chem.AtomOccurrence{{BaseCellAtom: st.Atoms[0].ID}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: st.Atoms[1].ID, Vector: Vec3{0, 1, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCursorAtom(&chem.AtomOccurrence{BaseCellAtom: st.Atoms[2].ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSceneParams(SceneParams{MaxCellInstances: 500}); err != nil {
		t.Fatal(err)
	}
	cam := s.Snapshot().Camera
	cam.OrthoHeight *= 1.5
	s.SetCamera(cam)

	before := s.Snapshot()
	badPalettes := []ScenePalette{
		{ElementColors: ElementColorScheme(99)},
		{Radii: RadiusScheme(99)},
		{BondColors: BondColorScheme(99)},
		{Cursor: Color{-0.1, 0, 0, 1}},
		{Vibration: Color{0, float32(math.NaN()), 0, 1}},
		{CellLine: Color{0, 0, float32(math.Inf(1)), 1}},
	}
	for _, p := range badPalettes {
		if err := s.SetScenePalette(p); err == nil {
			t.Fatalf("expected error for %+v", p)
		}
		after := s.Snapshot()
		if after.Revision != before.Revision || after.scene != before.scene ||
			after.Camera != before.Camera || after.Style != before.Style ||
			!slices.Equal(after.Selection.Atoms, before.Selection.Atoms) ||
			s.ScenePalette() != (ScenePalette{}) {
			t.Fatalf("failed palette update mutated session for %+v", p)
		}
	}

	if err := s.SetScenePaletteIfRevision(before.Revision+1, HoukmolScenePalette()); !errors.Is(err, ErrStaleRevision) {
		t.Fatalf("stale IfRevision got %v", err)
	}
	if s.Snapshot().Revision != before.Revision {
		t.Fatal("stale IfRevision changed revision")
	}
	p := TokyoNightScenePalette()
	if err := s.SetScenePaletteIfRevision(before.Revision, p); err != nil {
		t.Fatal(err)
	}
	after := s.Snapshot()
	if after.Revision != before.Revision+1 {
		t.Fatalf("revision = %d, want %d", after.Revision, before.Revision+1)
	}
	if after.Camera != before.Camera || after.Style != before.Style ||
		!slices.Equal(after.Selection.Atoms, before.Selection.Atoms) ||
		!slices.Equal(s.displacements, []AtomDisplacement{{Atom: st.Atoms[1].ID, Vector: Vec3{0, 1, 0}}}) ||
		s.sceneParams.MaxCellInstances != 500 {
		t.Fatal("SetScenePalette did not preserve other session state")
	}
	if after.scene.Cursor == nil || !closeColor(Color(after.scene.Cursor.Color), p.Cursor) {
		t.Fatalf("cursor color not applied: %+v", after.scene.Cursor)
	}
}

func TestScenePalettePersistsAcrossRecompilesAndFrames(t *testing.T) {
	st := newPaletteStructure([]chem.Element{chem.ElementC, chem.ElementO, chem.ElementH}, true)
	s := mustPaletteSession(t, st, Style{})
	p := HoukmolScenePalette()
	if err := s.SetScenePalette(p); err != nil {
		t.Fatal(err)
	}
	checkPaletteColors := func(label string) {
		t.Helper()
		snap := s.Snapshot()
		if snap.scene == nil {
			t.Fatalf("%s: nil scene", label)
		}
		if !closeColor(Color(snap.scene.Spheres[0].Color), hexFloat(0.75, 0.75, 0.75)) {
			t.Fatalf("%s: C color = %v, palette lost", label, snap.scene.Spheres[0].Color)
		}
		if len(snap.scene.Cylinders) == 0 || !closeColor(Color(snap.scene.Cylinders[0].ColorA), Color{0, 0, 0, 1}) ||
			!closeColor(Color(snap.scene.Cylinders[0].ColorB), Color{0, 0, 0, 1}) {
			t.Fatalf("%s: black bond palette lost", label)
		}
	}
	checkPaletteColors("initial")

	s.SetStyle(Style{Representation: RepresentationBallAndStick, AtomRadiusScale: 1.1, BondRadius: 0.1})
	checkPaletteColors("SetStyle")
	s.SetSelection(Selection{Atoms: []chem.AtomOccurrence{{BaseCellAtom: 1}, {BaseCellAtom: 2}}})
	checkPaletteColors("SetSelection")
	if err := s.SetSceneParams(SceneParams{Supercell: [3]int{2, 1, 1}}); err != nil {
		t.Fatal(err)
	}
	checkPaletteColors("SetSceneParams")
	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: 1, Vector: Vec3{0, 1, 0}}}); err != nil {
		t.Fatal(err)
	}
	checkPaletteColors("SetVibrationVectors")
	vibColor := hexColorViewer(0x333333)
	foundVib := false
	for _, ln := range s.Snapshot().scene.Lines {
		if ln.WidthPx == 3 && closeColor(Color(ln.Color), vibColor) {
			foundVib = true
		}
	}
	if !foundVib {
		t.Fatal("vibration overlay color from palette missing")
	}
	if err := s.SetCursorAtom(&chem.AtomOccurrence{BaseCellAtom: 1}); err != nil {
		t.Fatal(err)
	}
	checkPaletteColors("SetCursorAtom")

	frame := *st
	frame.Atoms = slices.Clone(st.Atoms)
	frame.Atoms[0].Position[1] += 0.25
	if err := s.SetTrajectoryFrame(&frame); err != nil {
		t.Fatal(err)
	}
	checkPaletteColors("SetTrajectoryFrame")
	if s.Snapshot().scene.Cursor == nil || !closeColor(Color(s.Snapshot().scene.Cursor.Color), p.Cursor) {
		t.Fatal("cursor palette color lost after trajectory frame")
	}

	if err := s.SetStructure(newPaletteStructure([]chem.Element{chem.ElementC, chem.ElementO}, true)); err != nil {
		t.Fatal(err)
	}
	if s.ScenePalette() != p {
		t.Fatal("SetStructure dropped palette")
	}
	if !closeColor(Color(s.Snapshot().scene.Spheres[0].Color), hexFloat(0.75, 0.75, 0.75)) {
		t.Fatal("palette colors not applied after SetStructure")
	}
}

func hexFloat(r, g, b float32) Color {
	return Color{r, g, b, 1}
}

func TestElementColorSchemes(t *testing.T) {
	els := []chem.Element{chem.ElementH, chem.ElementC, chem.ElementN, chem.ElementO, chem.ElementF, chem.ElementCl, chem.ElementFe, chem.Element(0)}
	st := newPaletteStructure(els, false)
	s := mustPaletteSession(t, st, Style{})

	for _, el := range []ElementColorScheme{ElementColorJmol, ElementColorRasMol, ElementColorPyMOL, ElementColorCYLview} {
		p := DefaultScenePalette()
		p.ElementColors = el
		if err := s.SetScenePalette(p); err != nil {
			t.Fatal(err)
		}
		spheres := s.Snapshot().scene.Spheres
		c := Color(spheres[1].Color)
		switch el {
		case ElementColorJmol:
			if !closeColor(c, hexColorViewer(0x909090)) || !closeColor(Color(spheres[7].Color), hexColorViewer(0xFF1493)) {
				t.Fatalf("Jmol colors wrong: %v %v", c, spheres[7].Color)
			}
		case ElementColorRasMol:
			if !closeColor(c, hexColorViewer(0xC8C8C8)) ||
				!closeColor(Color(spheres[2].Color), hexColorViewer(0x8F8FFF)) ||
				!closeColor(Color(spheres[7].Color), hexColorViewer(0xFF1493)) {
				t.Fatalf("RasMol colors wrong: %v", spheres)
			}
		case ElementColorPyMOL:
			if !closeColor(c, Color{0.2, 1, 0.2, 1}) ||
				!closeColor(Color(spheres[0].Color), Color{0.9, 0.9, 0.9, 1}) ||
				!closeColor(Color(spheres[3].Color), Color{1, 0.3, 0.3, 1}) ||
				!closeColor(Color(spheres[7].Color), Color{1, 1, 1, 1}) {
				t.Fatalf("PyMOL colors wrong: C=%v H=%v O=%v unknown=%v", c, spheres[0].Color, spheres[3].Color, spheres[7].Color)
			}
		case ElementColorCYLview:
			if !closeColor(c, Color{0.75, 0.75, 0.75, 1}) ||
				!closeColor(Color(spheres[2].Color), Color{0.4, 0.4, 1, 1}) ||
				!closeColor(Color(spheres[6].Color), Color{0, 0.8, 0.8, 1}) ||
				!closeColor(Color(spheres[7].Color), Color{1, 1, 0.5, 1}) {
				t.Fatalf("CYLview colors wrong: C=%v N=%v Fe=%v unknown=%v", c, spheres[2].Color, spheres[6].Color, spheres[7].Color)
			}
		}
	}
}

func TestBondColorSchemes(t *testing.T) {
	st := newPaletteStructure([]chem.Element{chem.ElementC, chem.ElementO}, false)
	s := mustPaletteSession(t, st, Style{})
	for _, bc := range []BondColorScheme{BondColorElements, BondColorBlack, BondColorWhite} {
		p := DefaultScenePalette()
		p.BondColors = bc
		if err := s.SetScenePalette(p); err != nil {
			t.Fatal(err)
		}
		cyl := s.Snapshot().scene.Cylinders[0]
		switch bc {
		case BondColorElements:
			if !closeColor(Color(cyl.ColorA), hexColorViewer(0x909090)) || !closeColor(Color(cyl.ColorB), hexColorViewer(0xFF0D0D)) {
				t.Fatalf("element bond colors = %v %v", cyl.ColorA, cyl.ColorB)
			}
		case BondColorBlack:
			if cyl.ColorA != (scene.Color{0, 0, 0, 1}) || cyl.ColorB != (scene.Color{0, 0, 0, 1}) {
				t.Fatalf("black bond = %v %v", cyl.ColorA, cyl.ColorB)
			}
		case BondColorWhite:
			if cyl.ColorA != (scene.Color{1, 1, 1, 1}) || cyl.ColorB != (scene.Color{1, 1, 1, 1}) {
				t.Fatalf("white bond = %v %v", cyl.ColorA, cyl.ColorB)
			}
		}

		wf := Style{Representation: RepresentationWireframe}
		if err := s.SetStyleIfRevision(s.Snapshot().Revision, wf); err != nil {
			t.Fatal(err)
		}
		ln := s.Snapshot().scene.Lines[0]
		if bc == BondColorElements {
			if !ln.TwoColor {
				t.Fatal("element wireframe should keep TwoColor")
			}
		} else if ln.TwoColor || ln.Color != ln.ColorB || ln.Color != cyl.ColorA {
			t.Fatalf("solid wireframe bond mismatch: %+v", ln)
		}
		s.SetStyle(Style{})
	}
}

func TestRadiusSchemesAlvarezAndCordero(t *testing.T) {
	els := make([]chem.Element, 96)
	for z := 1; z <= 96; z++ {
		els[z-1] = chem.Element(z)
	}
	st := newPaletteStructure(els, false)
	s := mustPaletteSession(t, st, Style{Representation: RepresentationSpaceFilling})

	p := DefaultScenePalette()
	p.Radii = RadiusAlvarez
	if err := s.SetScenePalette(p); err != nil {
		t.Fatal(err)
	}
	spheres := s.Snapshot().scene.Spheres
	if len(spheres) != 96 {
		t.Fatalf("spheres = %d", len(spheres))
	}
	fallbacks := map[chem.Element]bool{61: true, 84: true, 85: true, 86: true, 87: true, 88: true}
	seenRadii := map[float32]int{}
	for i := range spheres {
		z := chem.Element(i + 1)
		r := spheres[i].Radius
		if r <= 0 || math.IsNaN(float64(r)) || math.IsInf(float64(r), 0) {
			t.Fatalf("Z=%d invalid Alvarez radius %v", z, r)
		}
		if fallbacks[z] {
			if math.Abs(float64(r-2.80)) > 1e-6 {
				t.Fatalf("fallback Z=%d radius = %v, want 2.80", z, r)
			}
		}
		seenRadii[r]++
	}
	if got := spheres[25].Radius; math.Abs(float64(got-2.44)) > 1e-6 {
		t.Fatalf("Alvarez Fe vdW = %v, want 2.44", got)
	}
	for z, want := range map[int]float64{1: 1.20, 3: 2.12, 11: 2.50, 29: 2.38, 79: 2.32} {
		if got := float64(spheres[z-1].Radius); math.Abs(got-want) > 1e-5 {
			t.Fatalf("Alvarez Z=%d radius = %v, want %v", z, got, want)
		}
	}

	p.Radii = RadiusCordero
	if err := s.SetScenePalette(p); err != nil {
		t.Fatal(err)
	}
	cspheres := s.Snapshot().scene.Spheres
	for i := range cspheres {
		z := chem.Element(i + 1)
		want := float32(z.CovalentRadius())
		if got := cspheres[i].Radius; math.Abs(float64(got-want)) > 1e-6 {
			t.Fatalf("Cordero Z=%d radius = %v, want covalent %v", z, got, want)
		}
	}
	if math.Abs(float64(cspheres[0].Radius-1.20)) < 0.1 {
		t.Fatal("Cordero must not reuse Bondi vdW H radius")
	}

	// In ball-and-stick Cordero uses covalent base radius directly without vdW fraction.
	s.SetStyle(Style{Representation: RepresentationBallAndStick})
	cbs := s.Snapshot().scene.Spheres
	for i := range cbs {
		want := float32(els[i].CovalentRadius())
		if math.Abs(float64(cbs[i].Radius-want)) > 1e-6 {
			t.Fatalf("ball-and-stick Cordero radius = %v, want %v", cbs[i].Radius, want)
		}
	}
}

func TestBallAndStickPresetsAndHoukmolApproximation(t *testing.T) {
	pymol := PyMOLBallAndStickStyle()
	if pymol.Representation != RepresentationBallAndStick || pymol.BallAndStickVDWScale != 0.25 ||
		pymol.BondRadius != 0.14 || pymol.BondColors != BondColorWhite || pymol.AtomRadiusScale != 1 {
		t.Fatalf("PyMOL preset = %+v", pymol)
	}
	vesta := VESTABallAndStickStyle()
	if vesta.BallAndStickVDWScale != 0.40 || vesta.BondRadius != 0.12 || vesta.BondColors != BondColorElements {
		t.Fatalf("VESTA preset = %+v", vesta)
	}
	houk := HoukmolStyle()
	if houk.BallAndStickVDWScale != 0.20 || houk.BondRadius != 0.08 || houk.BondColors != BondColorBlack {
		t.Fatalf("Houkmol style = %+v", houk)
	}

	st := newPaletteStructure([]chem.Element{chem.ElementC, chem.ElementO}, false)
	s := mustPaletteSession(t, st, pymol)
	snap := s.Snapshot()
	if got := snap.scene.Spheres[0].Radius; math.Abs(float64(got-0.25*1.70)) > 1e-6 {
		t.Fatalf("PyMOL C sphere radius = %v, want %v", got, 0.25*1.70)
	}
	if cyl := snap.scene.Cylinders[0]; cyl.Radius != 0.14 || cyl.ColorA != (scene.Color{1, 1, 1, 1}) || cyl.ColorB != cyl.ColorA {
		t.Fatalf("PyMOL cylinder = %+v", cyl)
	}

	// Style white bonds override palette black bonds, proving decoupling.
	if err := s.SetScenePalette(HoukmolScenePalette()); err != nil {
		t.Fatal(err)
	}
	if cyl := s.Snapshot().scene.Cylinders[0]; cyl.ColorA != (scene.Color{1, 1, 1, 1}) {
		t.Fatal("PyMOL Style bond color did not override palette")
	}

	s.SetStyle(vesta)
	if err := s.SetScenePalette(DefaultScenePalette()); err != nil {
		t.Fatal(err)
	}
	snap = s.Snapshot()
	if got := snap.scene.Spheres[0].Radius; math.Abs(float64(got-0.40*1.70)) > 1e-6 {
		t.Fatalf("VESTA C sphere radius = %v, want %v", got, 0.40*1.70)
	}
	if cyl := snap.scene.Cylinders[0]; !closeColor(Color(cyl.ColorA), hexColorViewer(0x909090)) ||
		!closeColor(Color(cyl.ColorB), hexColorViewer(0xFF0D0D)) {
		t.Fatalf("VESTA element bond colors = %v %v", cyl.ColorA, cyl.ColorB)
	}

	// Pair HoukmolStyle with HoukmolScenePalette (or style alone): black bonds and CYLview colors.
	s.SetStyle(HoukmolStyle())
	if err := s.SetScenePalette(HoukmolScenePalette()); err != nil {
		t.Fatal(err)
	}
	snap = s.Snapshot()
	if len(snap.scene.Lines) != 0 {
		t.Fatalf("Houkmol approximation emitted unexpected quadrant/extra lines: %d", len(snap.scene.Lines))
	}
	if !closeColor(Color(snap.scene.Spheres[0].Color), Color{0.75, 0.75, 0.75, 1}) {
		t.Fatalf("Houkmol C color = %v", snap.scene.Spheres[0].Color)
	}
	if cyl := snap.scene.Cylinders[0]; cyl.Radius != 0.08 || cyl.ColorA != (scene.Color{0, 0, 0, 1}) {
		t.Fatalf("Houkmol bond = %+v", cyl)
	}
	if got := snap.scene.Spheres[0].Radius; got >= 0.30*1.70 || got <= 0.08 {
		t.Fatalf("Houkmol sphere radius = %v, want small positive ball", got)
	}

	// Pure default Style inherits palette bond colors instead of overriding them.
	s.SetStyle(Style{})
	if cyl := s.Snapshot().scene.Cylinders[0]; cyl.ColorA != (scene.Color{0, 0, 0, 1}) {
		t.Fatal("Style zero BondColors should inherit palette black bonds")
	}
}

func TestTokyoNightPaletteAndRenderSelectionColor(t *testing.T) {
	p := TokyoNightScenePalette()
	wantHex := func(c Color, hex uint32) bool { return closeColor(c, hexColorViewer(hex)) }
	if !wantHex(p.Background, 0x1A1B26) || !wantHex(p.Selection, 0xE0AF68) ||
		!wantHex(p.Cursor, 0x7DCFFF) || !wantHex(p.Vibration, 0xBB9AF7) || !wantHex(p.CellLine, 0x414868) {
		t.Fatalf("Tokyo Night palette colors = %+v", p)
	}

	s := newWaterSession(t)
	occ := chem.AtomOccurrence{BaseCellAtom: s.structure.Atoms[0].ID}
	s.SetSelection(Selection{Atoms: []chem.AtomOccurrence{occ}})

	goldOpts := RenderOptions{Scale: 1, Background: [4]float32{0.02, 0.03, 0.05, 1}}
	goldPix, before := renderPaletteFrame(t, s, goldOpts)

	cyanOpts := goldOpts
	cyanOpts.SelectionColor = Color{0.1, 0.9, 1, 1}
	cyanPix, after := renderPaletteFrame(t, s, cyanOpts)
	if bytes.Equal(goldPix, cyanPix) {
		t.Fatal("custom SelectionColor did not change rendered selection pixels")
	}
	if before.Revision != after.Revision || before.scene != after.scene {
		t.Fatal("changing SelectionColor recompiled the scene or advanced revision")
	}

	zeroSelPix, _ := renderPaletteFrame(t, s, goldOpts)
	if !bytes.Equal(goldPix, zeroSelPix) {
		t.Fatal("zero SelectionColor did not fall back to default gold")
	}

	tnOpts := RenderOptions{
		Scale:          1,
		Background:     [4]float32(p.Background),
		SelectionColor: p.Selection,
	}
	tnPix, afterTN := renderPaletteFrame(t, s, tnOpts)
	if before.Revision != afterTN.Revision || before.scene != afterTN.scene {
		t.Fatal("changing background/selection options recompiled the scene")
	}
	if got := tnPix[0:3]; got[0] < 20 || got[0] > 30 || got[1] < 22 || got[1] > 32 || got[2] < 33 || got[2] > 44 {
		t.Fatalf("Tokyo Night background pixel = %v, want near #1A1B26", got)
	}
	if bytes.Equal(goldPix, tnPix) {
		t.Fatal("Tokyo Night selection/background frame identical to gold frame")
	}

	// Pick geometry is unaffected by SelectionColor.
	r := NewRenderer()
	_, _, err := r.Pick(context.Background(), afterTN, 160, 120, 80, 60, tnOpts)
	if err != nil {
		t.Fatal(err)
	}
	bad := goldOpts
	bad.SelectionColor = Color{0, 0, -1, 1}
	if err := NewRenderer().Render(context.Background(), image.NewRGBA(image.Rect(0, 0, 32, 32)), afterTN, bad); !errors.Is(err, raster.ErrInvalidOptions) {
		t.Fatalf("invalid SelectionColor error = %v, want ErrInvalidOptions", err)
	}
}

func TestScenePaletteConcurrentRace(t *testing.T) {
	s := newWaterSession(t)
	palettes := []ScenePalette{DefaultScenePalette(), TokyoNightScenePalette(), HoukmolScenePalette(), {}}
	var wg sync.WaitGroup
	errCh := make(chan error, 16)

	for w := 0; w < 3; w++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				if err := s.SetScenePalette(palettes[(i+offset)%len(palettes)]); err != nil {
					errCh <- err
					return
				}
			}
		}(w)
	}
	for rIdx := 0; rIdx < 4; rIdx++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			r := NewRenderer()
			dst := image.NewRGBA(image.Rect(0, 0, 64, 48))
			for i := 0; i < 40; i++ {
				snap := s.Snapshot()
				_ = s.ScenePalette()
				opts := RenderOptions{
					Scale:          1,
					Background:     [4]float32{0.05, 0.05, 0.05, 1},
					SelectionColor: Color{float32(id+1) * 0.2, 0.4, 0.6, 1},
				}
				if err := r.Render(context.Background(), dst, snap, opts); err != nil {
					errCh <- err
					return
				}
				if _, _, err := r.Pick(context.Background(), snap, 64, 48, 32, 24, opts); err != nil {
					errCh <- err
					return
				}
			}
		}(rIdx)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
