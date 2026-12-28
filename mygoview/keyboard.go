package mygoview

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

const (
	keyPanStepDIP   = 48
	keyOrbitStepDIP = 24
	roamHintText    = "Tab/Shift+Tab roam · Enter toggle · Esc exit & clear"
)

// roamCursorState tracks the keyboard atom cursor separately from the session
// selection. Moving the cursor never changes selected atoms; Enter toggles
// the cursor atom in the selection with SelectionToggle.
type roamCursorState struct {
	active bool
	index  int
	id     chem.BaseCellAtomID
	epoch  chem.ModelEpoch
}

func roamAtomIndex(atoms []chem.Atom, st roamCursorState) (int, bool) {
	if !st.active || len(atoms) == 0 {
		return -1, false
	}
	if st.index >= 0 && st.index < len(atoms) && atoms[st.index].ID == st.id {
		return st.index, true
	}
	for i := range atoms {
		if atoms[i].ID == st.id {
			return i, true
		}
	}
	return -1, false
}

// onKey handles viewport keyboard shortcuts while focus is on the viewport or
// an overlay inside it (MyGo bubbles keys from the focused element to its
// ancestors). All keys are ignored during a camera animation or after
// unmount/Close without moving keyboard focus.
//
// Tab captures focus traversal only while the viewport box itself is focused:
// the first Tab (Shift+Tab) enters atom roaming at the first (last) atom in
// stable structure order and wraps around; further Tab presses cycle atoms
// without changing selection. Esc exits roaming, clears the whole selection,
// and releases the next Tab to normal focus traversal. Once released, that next
// Tab returns focus navigation to MyGo; Tab pressed while an overlay button is
// focused also follows standard focus traversal. Mouse presses on the canvas
// exit roaming.
func (p *presenter) onKey(ev ui.KeyEvent) bool {
	if p.owner.isAnimating() || p.stopped() {
		return false
	}
	if ev.Key != ui.KeyTab {
		p.tabReleased = false
	}

	switch ev.Key {
	case ui.KeyTab:
		if ev.Mods&^ui.Shift != 0 || !p.el.Focused() {
			return false
		}
		if p.tabReleased {
			p.tabReleased = false
			return false
		}
		return p.roamStep(ev.Mods&ui.Shift != 0)
	case ui.KeyEnter:
		if ev.Mods != 0 || !p.el.Focused() || !p.roam.Peek().active {
			return false
		}
		if ev.Repeat {
			return true
		}
		return p.toggleRoamAtom()
	case ui.KeyEscape:
		if ev.Mods != 0 {
			return false
		}
		return p.escapeRoamAndSelection()
	}

	if ev.Mods&^ui.Shift == ui.Ctrl {
		switch ev.Code {
		case ui.CodeNumpadAdd:
			p.zoomBy(-zoomButtonScrollStep)
			return true
		case ui.CodeNumpadSubtract:
			p.zoomBy(zoomButtonScrollStep)
			return true
		}
		switch ev.Key {
		case ui.KeyEqual:
			p.zoomBy(-zoomButtonScrollStep)
			return true
		case ui.KeyMinus:
			p.zoomBy(zoomButtonScrollStep)
			return true
		case ui.KeyF:
			p.fitView()
			return true
		}
		return false
	}

	if ev.Mods == 0 {
		switch ev.Key {
		case ui.KeyF5:
			p.resetView()
			return true
		case ui.KeyF11:
			p.toggleFullScreen()
			return true
		}
	}

	if ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
		return false
	}
	var panX, panY, orbitX, orbitY float32
	switch ev.Key {
	case ui.KeyLeft, ui.KeyA:
		panX = keyPanStepDIP
	case ui.KeyRight, ui.KeyD:
		panX = -keyPanStepDIP
	case ui.KeyUp, ui.KeyW:
		panY = keyPanStepDIP
	case ui.KeyDown, ui.KeyS:
		panY = -keyPanStepDIP
	case ui.KeyJ:
		orbitX = -keyOrbitStepDIP
	case ui.KeyL:
		orbitX = keyOrbitStepDIP
	case ui.KeyI:
		orbitY = -keyOrbitStepDIP
	case ui.KeyK:
		orbitY = keyOrbitStepDIP
	default:
		return false
	}
	cam := p.session.Snapshot().Camera
	if orbitX != 0 || orbitY != 0 {
		cam = orbitCamera(cam, orbitX, orbitY)
	} else {
		cam = panCamera(cam, panX, panY, p.vp.h)
	}
	p.session.SetCamera(cam)
	p.requestFrame()
	return true
}

func (p *presenter) roamStep(backward bool) bool {
	atoms := p.session.Structure().Atoms
	if len(atoms) == 0 {
		if p.roam.Peek().active {
			p.roam.Set(roamCursorState{})
		}
		return false
	}
	st := p.roam.Peek()
	epoch := p.session.Snapshot().ModelEpoch
	idx, ok := -1, false
	if st.epoch == epoch {
		idx, ok = roamAtomIndex(atoms, st)
	}
	if ok {
		if backward {
			idx = (idx - 1 + len(atoms)) % len(atoms)
		} else {
			idx = (idx + 1) % len(atoms)
		}
	} else if backward {
		idx = len(atoms) - 1
	} else {
		idx = 0
	}
	p.roam.Set(roamCursorState{active: true, index: idx, id: atoms[idx].ID, epoch: epoch})
	return true
}

func (p *presenter) toggleRoamAtom() bool {
	st := p.roam.Peek()
	if !st.active {
		return false
	}
	epoch := p.session.Snapshot().ModelEpoch
	atoms := p.session.Structure().Atoms
	if st.epoch != epoch {
		p.roam.Set(roamCursorState{})
		return false
	}
	idx, ok := roamAtomIndex(atoms, st)
	if !ok {
		p.roam.Set(roamCursorState{})
		return false
	}
	occ := chem.AtomOccurrence{BaseCellAtom: atoms[idx].ID}
	if err := p.session.SelectAtoms(viewer.SelectionToggle, []chem.AtomOccurrence{occ}); err != nil {
		return false
	}
	p.requestFramesAndNotify()
	return true
}

func (p *presenter) escapeRoamAndSelection() bool {
	st := p.roam.Peek()
	sel := p.session.Snapshot().Selection
	if !st.active && len(sel.Atoms) == 0 && !sel.HasActive {
		return false
	}
	if st.active {
		p.roam.Set(roamCursorState{})
		p.tabReleased = true
	}
	p.session.ClearSelection()
	p.requestFramesAndNotify()
	return true
}

func (p *presenter) requestFramesAndNotify() {
	for _, m := range p.owner.mountsSnapshot() {
		m.requestFrame()
	}
	p.owner.notifyChangedMain()
}

// roamText returns the top-left roam HUD line, or "" when roaming is inactive
// or the cursor atom no longer belongs to the current model epoch/structure.
// It is pure and safe to call from reactive bindings.
func (p *presenter) roamText() string {
	p.owner.changes.Get()
	st := p.roam.Get()
	if !st.active || p.stopped() {
		return ""
	}
	snap := p.session.Snapshot()
	if snap.ModelEpoch != st.epoch {
		return ""
	}
	atoms := p.session.Structure().Atoms
	idx, ok := roamAtomIndex(atoms, st)
	if !ok {
		return ""
	}
	atom := atoms[idx]
	occ := chem.AtomOccurrence{BaseCellAtom: atom.ID}
	selected := false
	for _, s := range snap.Selection.Atoms {
		if s == occ {
			selected = true
			break
		}
	}
	selWord := "not selected"
	if selected {
		selWord = "selected"
	}
	symbol := atom.Element.Symbol()
	if symbol == "" {
		symbol = "Unknown"
	}
	return fmt.Sprintf("Atom %d/%d · ID %d · %s · %s", idx+1, len(atoms), atom.ID, symbol, selWord)
}
