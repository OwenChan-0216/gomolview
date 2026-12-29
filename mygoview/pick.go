package mygoview

import (
	"context"
	"math"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/viewer"
)

func (p *presenter) startPick(localX, localY float32, mode viewer.SelectionMode) {
	if p.picker == nil {
		return
	}
	w, h := p.physicalSize()
	if w <= 0 || h <= 0 || p.vp.dpr <= 0 {
		return
	}
	px := int(math.Floor(float64(localX * p.vp.dpr)))
	py := int(math.Floor(float64(localY * p.vp.dpr)))
	px = min(max(px, 0), w-1)
	py = min(max(py, 0), h-1)

	snap := p.session.Snapshot()
	renderOpts := p.renderOptions()
	ctx, cancel := context.WithCancel(p.baseCtx)
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		cancel()
		return
	}
	p.pickSeq++
	seq := p.pickSeq
	if p.pickCancel != nil {
		p.pickCancel()
	}
	p.pickCancel = cancel
	done := make(chan struct{})
	p.pickDone = done
	p.mu.Unlock()

	go func() {
		result, found, err := p.picker.Pick(ctx, snap, w, h, px, py, renderOpts)
		p.ctxUI.Post(func() {
			defer close(done)
			p.applyPick(ctx, seq, result, found, err, mode)
		})
	}()
}

func (p *presenter) applyPick(ctx context.Context, seq uint64, result viewer.PickResult, found bool, err error, mode viewer.SelectionMode) {
	if ctx.Err() != nil {
		return
	}
	p.mu.Lock()
	if p.closed || seq != p.pickSeq {
		p.mu.Unlock()
		return
	}
	p.pickErr = err
	p.mu.Unlock()
	if err != nil {
		return
	}
	if !found {
		if p.onPick != nil {
			p.onPick(result, false)
		}
		return
	}

	var atoms []chem.AtomOccurrence
	switch result.Kind {
	case viewer.PickAtom:
		atoms = []chem.AtomOccurrence{result.Atom}
	case viewer.PickBond:
		atoms = []chem.AtomOccurrence{result.From, result.To}
	default:
		return
	}
	if selErr := p.session.SelectAtoms(mode, atoms); selErr != nil {
		p.mu.Lock()
		p.pickErr = selErr
		p.mu.Unlock()
		return
	}
	if p.onPick != nil {
		p.onPick(result, true)
	}
	p.owner.changes.Update(func(v uint64) uint64 { return v + 1 })
	p.owner.Invalidate()
}
