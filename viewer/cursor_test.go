package viewer

import (
	"context"
	"errors"
	"image"
	"math"
	"reflect"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

func cursorExpectedScenePos(t *testing.T, st *chem.Structure, occ chem.AtomOccurrence, origin chem.Vec3) scene.Vec3 {
	t.Helper()
	for _, a := range st.Atoms {
		if a.ID == occ.BaseCellAtom {
			cart := shiftedPosition(t, st.Cell, a.Position, occ.CellOffset)
			return scene.Vec3{
				float32(cart[0] - origin[0]),
				float32(cart[1] - origin[1]),
				float32(cart[2] - origin[2]),
			}
		}
	}
	t.Fatalf("atom %d not found", occ.BaseCellAtom)
	return scene.Vec3{}
}

func TestSetCursorAtomLifecycleAndAtomicValidation(t *testing.T) {
	s, _ := trajectorySession(t)
	snap0 := s.Snapshot()
	if err := s.SetCursorAtom(nil); err != nil {
		t.Fatal(err)
	}
	if after := s.Snapshot(); after.Revision != snap0.Revision || after.scene != snap0.scene {
		t.Fatal("clearing inactive cursor changed revision or scene")
	}

	occ := chem.AtomOccurrence{BaseCellAtom: 5}
	if err := s.SetCursorAtom(&occ); err != nil {
		t.Fatal(err)
	}
	snap1 := s.Snapshot()
	if snap1.Revision != snap0.Revision+1 || snap1.scene == snap0.scene || snap1.scene.Cursor == nil {
		t.Fatalf("setting cursor did not compile a new scene: rev %d -> %d", snap0.Revision, snap1.Revision)
	}
	if snap1.ModelEpoch != snap0.ModelEpoch || snap1.Camera != snap0.Camera || snap1.Style != snap0.Style ||
		!reflect.DeepEqual(snap1.Selection, snap0.Selection) || snap1.Selection.HasActive {
		t.Fatal("setting cursor changed camera, style, selection, or epoch")
	}

	occ.BaseCellAtom = 999
	if err := s.SetCursorAtom(&chem.AtomOccurrence{BaseCellAtom: 5}); err != nil {
		t.Fatal(err)
	}
	if after := s.Snapshot(); after.Revision != snap1.Revision || after.scene != snap1.scene {
		t.Fatal("same cursor was not idempotent")
	}

	if err := s.SetCursorAtom(nil); err != nil {
		t.Fatal(err)
	}
	snapCleared := s.Snapshot()
	if snapCleared.Revision != snap1.Revision+1 || snapCleared.scene.Cursor != nil {
		t.Fatal("clearing active cursor did not recompile and advance revision")
	}
	if err := s.SetCursorAtom(nil); err != nil {
		t.Fatal(err)
	}
	if after := s.Snapshot(); after.Revision != snapCleared.Revision {
		t.Fatal("second clear advanced revision")
	}

	nonPeriodicCell := chem.Lattice{
		A: chem.Vec3{8, 0, 0}, B: chem.Vec3{0, 8, 0}, C: chem.Vec3{0, 0, 8},
		Periodic: [3]bool{true, false, true},
	}
	nonPeriodicSt := &chem.Structure{
		Epoch: 3,
		Atoms: []chem.Atom{{ID: 5, Element: 6, Position: chem.Vec3{1, 1, 1}}},
		Cell:  &nonPeriodicCell,
	}
	sCell, err := NewSession(nonPeriodicSt, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	badCases := []struct {
		name string
		s    *Session
		occ  chem.AtomOccurrence
		atom bool
	}{
		{"unknown atom", s, chem.AtomOccurrence{BaseCellAtom: 999}, true},
		{"offset without lattice", s, chem.AtomOccurrence{BaseCellAtom: 5, CellOffset: chem.CellOffset{0, 1, 0}}, false},
		{"offset on non-periodic axis", sCell, chem.AtomOccurrence{BaseCellAtom: 5, CellOffset: chem.CellOffset{0, 1, 0}}, false},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.s.SetCursorAtom(&chem.AtomOccurrence{BaseCellAtom: 5}); err != nil {
				t.Fatal(err)
			}
			before := tc.s.Snapshot()
			occBefore := *tc.s.cursor
			err := tc.s.SetCursorAtom(&tc.occ)
			if err == nil || !errors.Is(err, ErrInvalidCursorAtom) {
				t.Fatalf("SetCursorAtom error = %v, want ErrInvalidCursorAtom", err)
			}
			if tc.atom && !errors.Is(err, ErrAtomNotFound) {
				t.Fatalf("unknown ID error = %v, want ErrAtomNotFound", err)
			}
			after := tc.s.Snapshot()
			if after.Revision != before.Revision || after.scene != before.scene || after.ModelEpoch != before.ModelEpoch ||
				*tc.s.cursor != occBefore {
				t.Fatal("failed cursor update mutated session state")
			}
		})
	}
}

func TestCursorPreservedAcrossRecompilesTrajectoryAndSelection(t *testing.T) {
	s, first := trajectorySession(t)
	cam := s.Snapshot().Camera
	cam.OrthoHeight *= 0.85
	cam.Eye[0] += 0.25
	s.SetCamera(cam)
	style := Style{Representation: RepresentationWireframe, AtomRadiusScale: 1.2, BondRadius: 0.11}
	s.SetStyle(style)
	if err := s.SetSceneParams(SceneParams{MaxCellInstances: 500}); err != nil {
		t.Fatal(err)
	}
	selection := Selection{
		Atoms:     []chem.AtomOccurrence{{BaseCellAtom: 3}, {BaseCellAtom: 9}},
		Active:    chem.AtomOccurrence{BaseCellAtom: 9},
		HasActive: true,
	}
	s.SetSelection(selection)
	epoch := s.Snapshot().ModelEpoch
	cursorOcc := chem.AtomOccurrence{BaseCellAtom: 5}
	if err := s.SetCursorAtom(&cursorOcc); err != nil {
		t.Fatal(err)
	}

	requireState := func(label string) {
		t.Helper()
		snap := s.Snapshot()
		if snap.scene == nil || snap.scene.Cursor == nil {
			t.Fatalf("%s: cursor missing from compiled scene", label)
		}
		wantPos := cursorExpectedScenePos(t, s.Structure(), cursorOcc, snap.scene.Origin)
		if snap.scene.Cursor.Center != wantPos {
			t.Fatalf("%s: cursor center %v, want %v", label, snap.scene.Cursor.Center, wantPos)
		}
		if snap.Camera != cam || snap.Style != style || !selectionEqual(snap.Selection, selection) ||
			snap.ModelEpoch != epoch || s.sceneParams.MaxCellInstances != 500 {
			t.Fatalf("%s: cursor update/recompile lost session state", label)
		}
	}
	requireState("initial")

	if err := s.SetStyleIfRevision(s.Snapshot().Revision, style); err != nil {
		t.Fatal(err)
	}
	s.SetStyle(style)
	if err := s.SetSceneParamsIfRevision(s.Snapshot().Revision, SceneParams{MaxCellInstances: 500}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSelectionIfRevision(s.Snapshot().Revision, selection); err != nil {
		t.Fatal(err)
	}
	requireState("idempotent setters")

	if err := s.SelectAtoms(SelectionAdd, []chem.AtomOccurrence{{BaseCellAtom: 5}}); err != nil {
		t.Fatal(err)
	}
	selection = s.Snapshot().Selection
	requireState("SelectAtoms")

	if err := s.SetVibrationVectors([]AtomDisplacement{{Atom: 5, Vector: Vec3{0.3, 0, 0}}}); err != nil {
		t.Fatal(err)
	}
	requireState("SetVibrationVectors")

	moved := cloneForFrame(t, first)
	moved.Atoms[1].Position = chem.Vec3{1.35, 0.2, -0.15}
	preFrameSnap := s.Snapshot()
	preFrameCenter := preFrameSnap.scene.Cursor.Center
	if err := s.SetTrajectoryFrame(moved); err != nil {
		t.Fatal(err)
	}
	requireState("SetTrajectoryFrame")
	if preFrameSnap.scene.Cursor.Center != preFrameCenter || s.Snapshot().scene == preFrameSnap.scene {
		t.Fatal("SetTrajectoryFrame mutated the previously published scene snapshot")
	}

	s.ClearSelection()
	selection = s.Snapshot().Selection
	requireState("ClearSelection (cursor preserved)")
	if len(s.Snapshot().Selection.Atoms) != 0 {
		t.Fatal("ClearSelection did not clear selection")
	}

	beforeBadStruct := s.Snapshot()
	if err := s.SetStructure(nil); !errors.Is(err, ErrNilStructure) {
		t.Fatalf("SetStructure(nil) error = %v", err)
	}
	if after := s.Snapshot(); after.scene != beforeBadStruct.scene || after.Revision != beforeBadStruct.Revision || after.scene.Cursor == nil {
		t.Fatal("failed SetStructure changed cursor")
	}

	replacement := cloneForFrame(t, moved)
	replacement.Epoch = epoch + 10
	if err := s.SetStructureIfEpoch(epoch, replacement); err != nil {
		t.Fatal(err)
	}
	if after := s.Snapshot(); after.scene.Cursor != nil || s.cursor != nil || after.ModelEpoch == epoch {
		t.Fatal("SetStructureIfEpoch did not clear cursor and advance epoch")
	}

	if err := s.SetCursorAtom(&cursorOcc); err != nil {
		t.Fatal(err)
	}
	nextEpoch := s.Snapshot().ModelEpoch
	if err := s.SetStructure(replacement); err != nil {
		t.Fatal(err)
	}
	if after := s.Snapshot(); after.scene.Cursor != nil || s.cursor != nil || after.ModelEpoch == nextEpoch {
		t.Fatal("SetStructure did not clear cursor")
	}
}

func TestCursorHiddenSupercellAndSelectionCoexist(t *testing.T) {
	s, st := newCrystalSession(t)
	params := SceneParams{Supercell: [3]int{2, 2, 1}}
	if err := s.SetSceneParams(params); err != nil {
		t.Fatal(err)
	}
	occ := chem.AtomOccurrence{BaseCellAtom: 9, CellOffset: chem.CellOffset{1, 1, 0}}
	if err := s.SetCursorAtom(&occ); err != nil {
		t.Fatal(err)
	}
	snap := s.Snapshot()
	wantCenter := cursorExpectedScenePos(t, st, occ, snap.scene.Origin)
	if snap.scene.Cursor == nil || snap.scene.Cursor.Center != wantCenter {
		t.Fatalf("supercell cursor center = %+v, want %v", snap.scene.Cursor, wantCenter)
	}
	baseCenter := cursorExpectedScenePos(t, st, chem.AtomOccurrence{BaseCellAtom: 9}, snap.scene.Origin)
	if wantCenter == baseCenter {
		t.Fatal("supercell cursor offset was ignored")
	}

	hiddenParams := params
	hiddenParams.HiddenAtoms = []chem.AtomOccurrence{occ}
	if err := s.SetSceneParams(hiddenParams); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().scene.Cursor != nil {
		t.Fatal("hidden supercell cursor rendered")
	}
	if err := s.SetSceneParams(params); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().scene.Cursor == nil {
		t.Fatal("unhiding atom did not restore retained cursor")
	}

	selected := Selection{Atoms: []chem.AtomOccurrence{occ}, Active: occ, HasActive: true}
	s.SetSelection(selected)
	if err := s.SetCursorAtom(&occ); err != nil {
		t.Fatal(err)
	}
	snap = s.Snapshot()
	if !selectionEqual(snap.Selection, selected) || snap.scene.Cursor == nil {
		t.Fatal("cursor and selection are not independent")
	}
	foundSelected := false
	for _, sp := range snap.scene.Spheres {
		if sp.Flags&scene.FlagSelected != 0 {
			foundSelected = true
		}
	}
	if !foundSelected {
		t.Fatal("selection FlagSelected missing with cursor set")
	}
}

type cursorColorStats struct {
	count int
	meanX float64
	meanY float64
	meanR float64
}

func isCursorCyanPixel(p [4]uint8) bool {
	r, g, b := int(p[0]), int(p[1]), int(p[2])
	return b > 140 && g > 120 && b-r > 70 && g-r > 60
}

func cursorStats(img *image.RGBA) cursorColorStats {
	bounds := img.Bounds()
	var st cursorColorStats
	var sumX, sumY float64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if isCursorCyanPixel([4]uint8{c.R, c.G, c.B, c.A}) {
				st.count++
				sumX += float64(x) + 0.5
				sumY += float64(y) + 0.5
			}
		}
	}
	if st.count > 0 {
		st.meanX = sumX / float64(st.count)
		st.meanY = sumY / float64(st.count)
		var sumR float64
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				c := img.RGBAAt(x, y)
				if isCursorCyanPixel([4]uint8{c.R, c.G, c.B, c.A}) {
					dx := float64(x) + 0.5 - st.meanX
					dy := float64(y) + 0.5 - st.meanY
					sumR += math.Hypot(dx, dy)
				}
			}
		}
		st.meanR = sumR / float64(st.count)
	}
	return st
}

func projectScenePoint(cam Camera, p scene.Vec3, w, h int) (float64, float64) {
	f := [3]float64{float64(cam.Target[0] - cam.Eye[0]), float64(cam.Target[1] - cam.Eye[1]), float64(cam.Target[2] - cam.Eye[2])}
	fl := math.Hypot(math.Hypot(f[0], f[1]), f[2])
	f = [3]float64{f[0] / fl, f[1] / fl, f[2] / fl}
	u := [3]float64{float64(cam.Up[0]), float64(cam.Up[1]), float64(cam.Up[2])}
	r := [3]float64{f[1]*u[2] - f[2]*u[1], f[2]*u[0] - f[0]*u[2], f[0]*u[1] - f[1]*u[0]}
	rl := math.Hypot(math.Hypot(r[0], r[1]), r[2])
	r = [3]float64{r[0] / rl, r[1] / rl, r[2] / rl}
	up := [3]float64{r[1]*f[2] - r[2]*f[1], r[2]*f[0] - r[0]*f[2], r[0]*f[1] - r[1]*f[0]}
	rel := [3]float64{float64(p[0]) - float64(cam.Eye[0]), float64(p[1]) - float64(cam.Eye[1]), float64(p[2]) - float64(cam.Eye[2])}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	orthoH := float64(cam.OrthoHeight)
	orthoW := orthoH * float64(w) / float64(h)
	x := (dot(rel, r)/orthoW + 0.5) * float64(w)
	y := (0.5 - dot(rel, up)/orthoH) * float64(h)
	return x, y
}

func TestCursorPixelsAcrossRepresentationsScaleDPRAndPick(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		rep  Representation
	}{
		{"ball-and-stick", RepresentationBallAndStick},
		{"wireframe", RepresentationWireframe},
		{"space-filling", RepresentationSpaceFilling},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rep := tc.rep
			s := newWaterSession(t)
			s.SetStyle(Style{Representation: rep, AtomRadiusScale: 1, BondRadius: 0.12})
			atoms := s.Structure().Atoms
			occA := chem.AtomOccurrence{BaseCellAtom: atoms[0].ID}
			occB := chem.AtomOccurrence{BaseCellAtom: atoms[1].ID}
			if err := s.SelectAtoms(SelectionReplace, []chem.AtomOccurrence{occA, occB}); err != nil {
				t.Fatal(err)
			}
			beforeCursor := s.Snapshot()
			distBefore, err := s.MeasureDistance(occA, occB)
			if err != nil {
				t.Fatal(err)
			}

			renderer := NewRenderer()
			opts := RenderOptions{Scale: 1, Background: [4]float32{0.04, 0.05, 0.08, 1}}
			baseImg := image.NewRGBA(image.Rect(0, 0, 160, 140))
			if err := renderer.Render(ctx, baseImg, beforeCursor, opts); err != nil {
				t.Fatal(err)
			}
			if got := cursorStats(baseImg).count; got != 0 {
				t.Fatalf("baseline without cursor has %d cyan pixels", got)
			}

			if err := s.SetCursorAtom(&occA); err != nil {
				t.Fatal(err)
			}
			snapA := s.Snapshot()
			if rep == RepresentationWireframe && len(snapA.scene.Spheres) != 0 {
				t.Fatal("wireframe has spheres")
			}
			imgA := image.NewRGBA(image.Rect(0, 0, 160, 140))
			if err := renderer.Render(ctx, imgA, snapA, opts); err != nil {
				t.Fatal(err)
			}
			statsA := cursorStats(imgA)
			if statsA.count < 40 {
				t.Fatalf("representation %d cyan pixel count = %d, want >= 40", rep, statsA.count)
			}
			wantX, wantY := projectScenePoint(snapA.Camera, snapA.scene.Cursor.Center, 160, 140)
			if math.Hypot(statsA.meanX-wantX, statsA.meanY-wantY) > 1.5 {
				t.Fatalf("cyan centroid (%.2f, %.2f, r=%.2f, n=%d), want projected cursor (%.2f, %.2f); center=%v radius=%v cam=%+v", statsA.meanX, statsA.meanY, statsA.meanR, statsA.count, wantX, wantY, snapA.scene.Cursor.Center, snapA.scene.Cursor.Radius, snapA.Camera)
			}
			goldCount := 0
			for i := 0; i < len(imgA.Pix); i += 4 {
				r, g, b := int(imgA.Pix[i]), int(imgA.Pix[i+1]), int(imgA.Pix[i+2])
				if r > 150 && r-g > 15 && g-b > 50 {
					goldCount++
				}
			}
			if goldCount < 20 {
				t.Fatalf("selection gold pixels = %d, want gold and cyan coexist", goldCount)
			}

			for y := 0; y < 140; y++ {
				for x := 0; x < 160; x++ {
					c := imgA.RGBAAt(x, y)
					if !isCursorCyanPixel([4]uint8{c.R, c.G, c.B, c.A}) && (x%7 != 0 || y%7 != 0) {
						continue
					}
					beforePick, beforeFound, err := renderer.Pick(ctx, beforeCursor, 160, 140, x, y, opts)
					if err != nil {
						t.Fatal(err)
					}
					afterPick, afterFound, err := renderer.Pick(ctx, snapA, 160, 140, x, y, opts)
					if err != nil {
						t.Fatal(err)
					}
					if beforeFound != afterFound || beforePick != afterPick {
						t.Fatalf("Pick(%d,%d) changed by cursor: (%+v,%v) -> (%+v,%v)", x, y, beforePick, beforeFound, afterPick, afterFound)
					}
				}
			}
			distAfter, err := s.MeasureDistance(occA, occB)
			if err != nil || math.Abs(distAfter-distBefore) > 1e-12 {
				t.Fatalf("cursor changed measured geometry: %v -> %v (%v)", distBefore, distAfter, err)
			}

			if err := s.SetCursorAtom(&occB); err != nil {
				t.Fatal(err)
			}
			snapB := s.Snapshot()
			imgB := image.NewRGBA(image.Rect(0, 0, 160, 140))
			if err := renderer.Render(ctx, imgB, snapB, opts); err != nil {
				t.Fatal(err)
			}
			statsB := cursorStats(imgB)
			wantBX, wantBY := projectScenePoint(snapB.Camera, snapB.scene.Cursor.Center, 160, 140)
			if statsB.count < 40 || math.Hypot(statsB.meanX-wantBX, statsB.meanY-wantBY) > 1.5 {
				t.Fatalf("moved cursor cyan stats %+v, want around (%.2f, %.2f)", statsB, wantBX, wantBY)
			}
			if math.Hypot(statsB.meanX-statsA.meanX, statsB.meanY-statsA.meanY) < 4 {
				t.Fatal("cursor pixels did not move with cursor atom")
			}

			if err := s.SetCursorAtom(&occA); err != nil {
				t.Fatal(err)
			}
			scaledSnap := s.Snapshot()
			imgScale := image.NewRGBA(image.Rect(0, 0, 160, 140))
			if err := renderer.Render(ctx, imgScale, scaledSnap, RenderOptions{Scale: 0.5, Background: opts.Background}); err != nil {
				t.Fatal(err)
			}
			statsScale := cursorStats(imgScale)
			if statsScale.count < 20 || math.Abs(statsScale.meanX-statsA.meanX) > 2 || math.Abs(statsScale.meanY-statsA.meanY) > 2 {
				t.Fatalf("Scale 0.5 cursor stats %+v vs %+v", statsScale, statsA)
			}

			imgDPR2 := image.NewRGBA(image.Rect(0, 0, 320, 280))
			if err := renderer.Render(ctx, imgDPR2, scaledSnap, opts); err != nil {
				t.Fatal(err)
			}
			statsDPR2 := cursorStats(imgDPR2)
			if statsDPR2.count < statsA.count*3 {
				t.Fatalf("DPR 2 cyan count = %d, want roughly 4x %d", statsDPR2.count, statsA.count)
			}
			if math.Abs(statsDPR2.meanX/2-statsA.meanX) > 1.5 || math.Abs(statsDPR2.meanY/2-statsA.meanY) > 1.5 {
				t.Fatalf("DPR 2 normalized centroid mismatch: %+v vs %+v", statsDPR2, statsA)
			}
			ratio := statsDPR2.meanR / statsA.meanR
			if ratio < 1.8 || ratio > 2.2 {
				t.Fatalf("DPR 2 ring radius ratio = %.3f, want ~2", ratio)
			}

			rotatedCam := scaledSnap.Camera
			dx := float64(rotatedCam.Eye[0] - rotatedCam.Target[0])
			dz := float64(rotatedCam.Eye[2] - rotatedCam.Target[2])
			const angle = 0.55
			rotatedCam.Eye[0] = rotatedCam.Target[0] + float32(dx*math.Cos(angle)+dz*math.Sin(angle))
			rotatedCam.Eye[2] = rotatedCam.Target[2] + float32(-dx*math.Sin(angle)+dz*math.Cos(angle))
			s.SetCamera(rotatedCam)
			rotSnap := s.Snapshot()
			if rotSnap.scene != scaledSnap.scene {
				t.Fatal("camera rotation recompiled cursor scene")
			}
			rotImg := image.NewRGBA(image.Rect(0, 0, 160, 140))
			if err := renderer.Render(ctx, rotImg, rotSnap, opts); err != nil {
				t.Fatal(err)
			}
			rotStats := cursorStats(rotImg)
			rx, ry := projectScenePoint(rotSnap.Camera, rotSnap.scene.Cursor.Center, 160, 140)
			if rotStats.count < 40 || math.Hypot(rotStats.meanX-rx, rotStats.meanY-ry) > 1.5 {
				t.Fatalf("rotated camera cursor center mismatch: %+v want (%.2f, %.2f)", rotStats, rx, ry)
			}
		})
	}
}
