package viewer

import (
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/internal/scene"
)

// ErrNilStructure reports an attempt to create a session without a structure.
var ErrNilStructure = errors.New("viewer: nil structure")

// ErrStaleRevision reports a conditional update whose expected revision does
// not match the session's current revision.
var ErrStaleRevision = errors.New("viewer: stale revision")

// ErrStaleEpoch reports a structure update whose expected model epoch does not
// match the session's current model epoch.
var ErrStaleEpoch = errors.New("viewer: stale model epoch")

// ErrInvalidCursorAtom reports a cursor occurrence with an invalid periodic
// offset. Unknown atom IDs also match ErrAtomNotFound.
var ErrInvalidCursorAtom = errors.New("viewer: invalid cursor atom")

// StaleRevisionError describes a failed conditional update. It matches
// ErrStaleRevision through errors.Is.
type StaleRevisionError struct {
	Expected uint64 `json:"expected"`
	Current  uint64 `json:"current"`
}

// Error returns a description containing the expected and current revisions.
func (e *StaleRevisionError) Error() string {
	return fmt.Sprintf("%v: expected revision %d, current revision %d", ErrStaleRevision, e.Expected, e.Current)
}

// Unwrap returns ErrStaleRevision.
func (e *StaleRevisionError) Unwrap() error { return ErrStaleRevision }

// Session owns the mutable state of one viewer document. Its methods are safe
// for concurrent use. The structure passed to NewSession must remain immutable.
type Session struct {
	mu            sync.RWMutex
	revision      uint64
	epoch         chem.ModelEpoch
	structure     *chem.Structure
	camera        Camera
	style         Style
	palette       ScenePalette
	selection     Selection
	sceneParams   SceneParams
	displacements []AtomDisplacement
	cursor        *chem.AtomOccurrence
	scene         *scene.Scene
	sceneErr      error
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
	s.sceneErr = nil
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
// If scene compilation fails, Snapshot reports the compilation error through
// rendering and picking until a subsequent update compiles successfully.
func (s *Session) SetStyle(style Style) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.style == style && s.scene != nil && s.sceneErr == nil {
		return
	}
	s.style = style
	s.revision++
	s.sceneErr = s.recompileLocked()
}

// SetStyleIfRevision replaces the scene style only when the current revision
// equals expected. A stale revision returns an error matching ErrStaleRevision.
// Invalid styles and compile failures leave all state unchanged.
func (s *Session) SetStyleIfRevision(expected uint64, style Style) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revision != expected {
		return &StaleRevisionError{Expected: expected, Current: s.revision}
	}
	if s.style == style && s.scene != nil && s.sceneErr == nil {
		return nil
	}
	compiled, err := compileScene(s.structure, style, s.selection, s.sceneParams, s.displacements, s.cursor, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.style = style
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

// SetSelection replaces the selection and increments the revision when it
// changes. The session takes its own copy of the selection slice.
func (s *Session) SetSelection(selection Selection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := selection.clone()
	if selectionEqual(s.selection, next) {
		return
	}
	if err := s.applySelectionLocked(next); err != nil {
		s.selection = next
		s.revision++
		s.sceneErr = s.recompileLocked()
	}
}

// SetSelectionIfRevision replaces the selection only when the current revision
// equals expected. A stale revision returns an error matching ErrStaleRevision.
// The session copies the selection slice, and compile errors leave state unchanged.
func (s *Session) SetSelectionIfRevision(expected uint64, selection Selection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revision != expected {
		return &StaleRevisionError{Expected: expected, Current: s.revision}
	}
	return s.applySelectionLocked(selection.clone())
}

// SetStructure loads a replacement structure atomically. It preserves the
// camera, style, and scene parameters, resets the selection, vibration
// displacement overlay, and cursor, and increments the revision and model
// epoch. If structure.Epoch already equals the current model
// epoch, the session advances the model epoch by one so stale asynchronous
// results from the previous structure can still be detected. Compile errors
// leave the session unchanged.
func (s *Session) SetStructure(structure *chem.Structure) error {
	return s.setStructure(0, structure, false)
}

// SetStructureIfEpoch loads a replacement structure only when the current model
// epoch equals expected. A mismatched epoch returns an error wrapping
// ErrStaleEpoch that includes the current model epoch.
func (s *Session) SetStructureIfEpoch(expected chem.ModelEpoch, structure *chem.Structure) error {
	return s.setStructure(expected, structure, true)
}

func (s *Session) setStructure(expected chem.ModelEpoch, structure *chem.Structure, checkEpoch bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if checkEpoch && s.epoch != expected {
		return fmt.Errorf("%w: expected epoch %d, current model epoch %d", ErrStaleEpoch, expected, s.epoch)
	}
	if structure == nil {
		return ErrNilStructure
	}
	nextEpoch := structure.Epoch
	if nextEpoch == s.epoch {
		nextEpoch++
	}
	nextSelection := Selection{}
	compiled, err := compileScene(structure, s.style, nextSelection, s.sceneParams, nil, nil, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.structure = structure
	s.epoch = nextEpoch
	s.selection = nextSelection
	s.displacements = nil
	s.cursor = nil
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}

func (s *Session) applySelectionLocked(next Selection) error {
	if selectionEqual(s.selection, next) {
		return nil
	}
	if s.scene != nil && s.sceneErr == nil && slices.Equal(s.selection.Atoms, next.Atoms) {
		s.selection = next.clone()
		s.revision++
		return nil
	}
	compiled, err := compileScene(s.structure, s.style, next, s.sceneParams, s.displacements, s.cursor, s.palette, s.revision+1)
	if err != nil {
		return err
	}
	s.selection = next.clone()
	s.scene = compiled
	s.sceneErr = nil
	s.revision++
	return nil
}
