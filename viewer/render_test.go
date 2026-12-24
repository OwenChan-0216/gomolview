package viewer

import (
	"context"
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func newWaterSession(t *testing.T) *Session {
	t.Helper()
	structure, err := chem.ParseXYZ(context.Background(), strings.NewReader("3\nwater\nO 0 0 0\nH 0.75 0.58 0\nH -0.75 0.58 0\n"), chem.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	structure.Bonds, err = chem.InferBonds(context.Background(), structure, chem.DefaultLimits(), chem.BondInferenceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSession(structure, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestRendererRenderAndPick(t *testing.T) {
	session := newWaterSession(t)
	renderer := NewRenderer()
	dst := image.NewRGBA(image.Rect(0, 0, 96, 64))
	opts := RenderOptions{Scale: 1, Background: [4]float32{0, 0, 0, 1}}
	if err := renderer.Render(context.Background(), dst, session.Snapshot(), opts); err != nil {
		t.Fatal(err)
	}
	var found bool
	for y := 0; y < 64 && !found; y += 2 {
		for x := 0; x < 96 && !found; x += 2 {
			result, hit, err := renderer.Pick(context.Background(), session.Snapshot(), 96, 64, x, y, opts)
			if err != nil {
				t.Fatal(err)
			}
			if hit {
				found = true
				if result.Kind != PickAtom && result.Kind != PickBond {
					t.Fatalf("unexpected pick kind %v", result.Kind)
				}
			}
		}
	}
	if !found {
		t.Fatal("no pickable object found in rendered water scene")
	}
}

func TestCameraChangePreservesCompiledScene(t *testing.T) {
	session := newWaterSession(t)
	before := session.Snapshot()
	camera := before.Camera
	camera.Eye[0] += 1
	session.SetCamera(camera)
	after := session.Snapshot()
	if after.Revision <= before.Revision {
		t.Fatalf("revision did not advance: %d -> %d", before.Revision, after.Revision)
	}
	if before.scene != after.scene {
		t.Fatal("camera-only change recompiled the scene")
	}
}

func TestSetSceneParamsIsAtomicOnError(t *testing.T) {
	session := newWaterSession(t)
	before := session.Snapshot()
	err := session.SetSceneParams(SceneParams{Supercell: [3]int{-1, 1, 1}})
	if err == nil {
		t.Fatal("expected invalid supercell error")
	}
	after := session.Snapshot()
	if before.Revision != after.Revision || before.scene != after.scene {
		t.Fatal("failed scene parameter update changed the session")
	}
}

func TestNewSessionRejectsNilStructure(t *testing.T) {
	_, err := NewSession(nil, Camera{}, Style{})
	if !errors.Is(err, ErrNilStructure) {
		t.Fatalf("got %v, want ErrNilStructure", err)
	}
}

func TestFitCameraUsesCurrentRepresentation(t *testing.T) {
	session := newWaterSession(t)
	before := session.Snapshot()
	session.SetStyle(Style{Representation: RepresentationSpaceFilling})
	styled := session.Snapshot()
	session.FitCamera()
	after := session.Snapshot()
	if after.Camera.OrthoHeight <= before.Camera.OrthoHeight {
		t.Fatalf("CPK camera height = %v, want greater than ball-and-stick height %v", after.Camera.OrthoHeight, before.Camera.OrthoHeight)
	}
	if styled.scene != after.scene {
		t.Fatal("FitCamera rebuilt the scene")
	}
	if after.Revision <= before.Revision {
		t.Fatal("FitCamera did not advance the revision")
	}
}
