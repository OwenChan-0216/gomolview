package trajectory

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/OwenChan-0216/gomolview/chem"
)

// WriteExtXYZ writes all geometry frames and scalar frame metadata of doc to w
// as multi-ExtXYZ. Vibrations cannot be represented in multi-ExtXYZ and are not
// written as extra frames; when doc.Vibrations is non-nil the reference frame
// comment line receives has_vibrations=T and the returned report has
// DroppedVibrations=true. Coordinates are in Angstroms and energy_unit="hartree"
// is written alongside every exported energy. Present maxGradient values are
// written as max_gradient in hartree/bohr. Each written frame can be parsed
// independently with chem.ParseExtXYZ.
func WriteExtXYZ(ctx context.Context, w io.Writer, doc *Document) (ExportReport, error) {
	var report ExportReport
	if ctx == nil {
		return report, errors.New("trajectory: nil context")
	}
	if w == nil {
		return report, errors.New("trajectory: nil writer")
	}
	if doc == nil {
		return report, errors.New("trajectory: nil document")
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	atoms := doc.Header.Atoms
	n := len(atoms)
	if n == 0 {
		return report, fmt.Errorf("%w: document has no atoms", ErrInvalidShape)
	}
	symbols := make([]string, n)
	seenIDs := make(map[uint32]struct{}, n)
	for i, a := range atoms {
		elem, ok := chem.ElementFromSymbol(a.Element)
		if !ok || elem.Symbol() == "" {
			return report, fmt.Errorf("%w: unknown element %q at atom %d", ErrProtocol, a.Element, i)
		}
		if _, dup := seenIDs[a.ID]; dup {
			return report, fmt.Errorf("%w: duplicate atom ID %d", ErrProtocol, a.ID)
		}
		seenIDs[a.ID] = struct{}{}
		symbols[i] = elem.Symbol()
	}

	bw := bufio.NewWriterSize(w, 64*1024)
	hasVib := doc.Vibrations != nil
	report.DroppedVibrations = hasVib

	for fi := range doc.Frames {
		if err := ctx.Err(); err != nil {
			_ = bw.Flush()
			return report, err
		}
		frame := &doc.Frames[fi]
		if len(frame.Positions) != n {
			_ = bw.Flush()
			return report, fmt.Errorf("%w: frame %d positions %d, atoms %d", ErrInvalidShape, fi, len(frame.Positions), n)
		}
		if err := writeExtXYZFrame(bw, doc.Header.DocID, symbols, atoms, frame, hasVib && doc.Vibrations.FrameIndex == frame.Index); err != nil {
			_ = bw.Flush()
			return report, err
		}
		if err := bw.Flush(); err != nil {
			return report, fmt.Errorf("trajectory: write ExtXYZ frame %d: %w", fi, err)
		}
		report.FramesWritten++
	}
	return report, nil
}

func writeExtXYZFrame(w *bufio.Writer, docID string, symbols []string, atoms []AtomSpec, f *Frame, hasVib bool) error {
	var meta strings.Builder
	meta.WriteString(strconv.Itoa(len(atoms)))
	meta.WriteByte('\n')
	meta.WriteString("Properties=species:S:1:pos:R:3:id:I:1")
	if f.HasEnergy || f.Energy != 0 {
		if !finite(f.Energy) {
			return fmt.Errorf("%w: frame energy", ErrNonFiniteNumber)
		}
		meta.WriteString(" energy=")
		meta.WriteString(formatFloat(f.Energy))
		meta.WriteString(` energy_unit="hartree"`)
	}
	meta.WriteString(" frame_index=")
	meta.WriteString(strconv.Itoa(f.Index))
	if f.HasStep || f.Step != 0 {
		if f.Step < 0 {
			return fmt.Errorf("%w: negative step %d", ErrProtocol, f.Step)
		}
		meta.WriteString(" step=")
		meta.WriteString(strconv.Itoa(f.Step))
	}
	if f.Converged {
		meta.WriteString(" converged=T")
	} else {
		meta.WriteString(" converged=F")
	}
	if f.HasGradientNorm || f.GradientNorm != 0 {
		if !finite(f.GradientNorm) || f.GradientNorm < 0 {
			return fmt.Errorf("%w: gradientNorm %v", ErrNonFiniteNumber, f.GradientNorm)
		}
		meta.WriteString(" gradient_norm=")
		meta.WriteString(formatFloat(f.GradientNorm))
	}
	if f.HasMaxGradient || f.MaxGradient != 0 {
		if !finite(f.MaxGradient) || f.MaxGradient < 0 {
			return fmt.Errorf("%w: maxGradient %v", ErrNonFiniteNumber, f.MaxGradient)
		}
		meta.WriteString(" max_gradient=")
		meta.WriteString(formatFloat(f.MaxGradient))
	}
	if docID != "" {
		meta.WriteString(" doc_id=")
		meta.WriteString(quoteExtXYZ(docID))
	}
	if hasVib {
		meta.WriteString(" has_vibrations=T")
	}
	meta.WriteByte('\n')
	if _, err := w.WriteString(meta.String()); err != nil {
		return fmt.Errorf("trajectory: write ExtXYZ metadata: %w", err)
	}
	for i, pos := range f.Positions {
		for _, v := range pos {
			if !finite(v) {
				return fmt.Errorf("%w: coordinate on atom %d", ErrNonFiniteNumber, i)
			}
		}
		var row strings.Builder
		row.WriteString(symbols[i])
		for _, v := range pos {
			row.WriteByte(' ')
			row.WriteString(formatFloat(v))
		}
		row.WriteByte(' ')
		row.WriteString(strconv.FormatUint(uint64(atoms[i].ID), 10))
		row.WriteByte('\n')
		if _, err := w.WriteString(row.String()); err != nil {
			return fmt.Errorf("trajectory: write ExtXYZ atom row: %w", err)
		}
	}
	return nil
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func quoteExtXYZ(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}
