package viewer

import (
	"errors"
	"sync"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// ErrNilStructure reports an attempt to create a session without a structure.
var ErrNilStructure = errors.New("viewer: nil structure")

// Session owns the mutable state of one viewer document. Its methods are safe
// for concurrent use. The structure passed to NewSession must remain immutable.
type Session struct {
	mu          sync.RWMutex
	revision    uint64
	epoch       chem.ModelEpoch
	structure   *chem.Structure
	camera      Camera
	style       Style
	selection   Selection
	sceneParams SceneParams
	scene       *scene.Scene
	sceneErr    error
}

// NewSession creates a session at Revision 1 and compiles its initial scene.
// A zero Camera selects an orthographic camera fitted to the initial scene.
func NewSession(structure *chem.Structure, camera Camera, style Style) (*Session, error) {
	if structure == nil {
		return nil, ErrNilStructure
	}
	s := &Session{
		revision:  1,
		epoch:     structure.Epoch,
		structure: structure,
		camera:    camera,
		style:     style,
	}
	if err := s.recompileLocked(); err != nil {
		return nil, err
	}
	if s.camera == (Camera{}) {
		s.camera = fitSceneCamera(s.scene)
	}
	return s, nil
}

// Structure returns the immutable structure owned by the session.
func (s *Session) Structure() *chem.Structure {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.structure
}

// Snapshot returns a consistent, immutable view of the current state.
// The returned Selection owns its slice and may be modified by the caller.
func (s *Session) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Snapshot{
		Revision:   s.revision,
		ModelEpoch: s.epoch,
		Camera:     s.camera,
		Style:      s.style,
		Selection:  s.selection.clone(),
		scene:      s.scene,
		sceneErr:   s.sceneErr,
	}
}

// SetCamera replaces the camera and increments the revision when it changes.
func (s *Session) SetCamera(camera Camera) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.camera == camera {
		return
	}
	s.camera = camera
	s.revision++
}

// SetStyle replaces the scene style and increments the revision when it changes.
func (s *Session) SetStyle(style Style) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.style == style {
		return
	}
	s.style = style
	s.revision++
	s.sceneErr = s.recompileLocked()
}

// SetSelection replaces the selection and increments the revision.
// The session takes its own copy of the selection slice.
func (s *Session) SetSelection(selection Selection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.selection = selection.clone()
	s.revision++
	s.sceneErr = s.recompileLocked()
}
