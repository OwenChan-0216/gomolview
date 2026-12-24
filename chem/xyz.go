package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseXYZ parses a bounded Cartesian XYZ file from r. It honors ctx cancellation
// and applies limits before allocating atom storage; zero fields in limits select
// DefaultLimits, while negative fields return an error. MaxBytes bounds total
// bytes read and individual lines are bounded by 1 MiB (or MaxBytes when smaller).
//
// Supported subset: a non-negative integer atom count on line 1, a required
// comment line on line 2 (may be empty and is ignored), then exactly count atom
// records of the form "El x y z". Blank lines between atom records are skipped
// and non-blank lines after count atoms are rejected. Each atom record requires at
// least four whitespace-separated fields; fields after x, y, z are ignored. El
// is a case-insensitive element symbol or an atomic number from 1 to 118 (D maps
// to H). Coordinates must be finite decimal floats: NaN and Inf are rejected.
//
// Returned atoms are numbered 0..count-1 for both ID and SourceSite, have
// HasFractional=false, OccupancyKnown=false, and SymmetryOperation=0. XYZ has no
// cell and no standard bond table, so Cell is nil and Bonds is empty. Call
// InferBonds to derive distance-based bonds.
func ParseXYZ(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
	if ctx == nil {
		return nil, errors.New("chem: nil context")
	}
	if r == nil {
		return nil, errors.New("chem: nil reader")
	}
	lim, err := resolveLimits(limits)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	maxLine := minInt64(maxLineBytes, lim.MaxBytes)
	lr := &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: "XYZ"}

	countLine, lineNum, err := lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("XYZ", lineNum, 1, "missing atom count line")
		}
		return nil, xyzLineError(err, lim.MaxBytes, lineNum)
	}
	countFields := strings.Fields(countLine)
	if len(countFields) != 1 {
		return nil, parseErr("XYZ", lineNum, 1, "atom count line must contain one integer, got %q", strings.TrimSpace(countLine))
	}
	count64, err := strconv.ParseInt(countFields[0], 10, 64)
	if err != nil || count64 < 0 {
		return nil, parseErr("XYZ", lineNum, 1, "invalid non-negative atom count %q", countFields[0])
	}
	if count64 > int64(lim.MaxAtoms) {
		return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), count64)
	}
	if count64 > int64(^uint32(0)) {
		return nil, limitErr("MaxAtoms", int64(^uint32(0)), count64)
	}

	_, lineNum, err = lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, parseErr("XYZ", lineNum, 1, "missing comment line after atom count %d", count64)
		}
		return nil, xyzLineError(err, lim.MaxBytes, lineNum)
	}

	count := int(count64)
	atoms := make([]Atom, 0, count)
	for len(atoms) < count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, parseErr("XYZ", ln, 1, "expected %d atom records, found %d before EOF", count, len(atoms))
			}
			return nil, xyzLineError(err, lim.MaxBytes, ln)
		}
		fields := strings.Fields(raw)
		if len(fields) == 0 {
			continue
		}
		elem, ok := parseXYZElement(fields[0])
		if !ok {
			return nil, parseErr("XYZ", ln, fieldColumn(raw, 0), "unknown element %q", fields[0])
		}
		if len(fields) < 4 {
			return nil, parseErr("XYZ", ln, 1, "atom record requires element and three coordinates, got %d fields", len(fields))
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			v, err := parseFiniteFloat(fields[k+1])
			if err != nil {
				return nil, parseErr("XYZ", ln, fieldColumn(raw, k+1), "invalid coordinate %q (NaN and Inf are not allowed)", fields[k+1])
			}
			pos[k] = v
		}
		idx := len(atoms)
		atoms = append(atoms, Atom{
			ID:                BaseCellAtomID(idx),
			SourceSite:        SourceSiteID(idx),
			SymmetryOperation: 0,
			Element:           elem,
			Label:             fields[0],
			Position:          pos,
			Fractional:        Fractional{},
			HasFractional:     false,
			Occupancy:         0,
			OccupancyKnown:    false,
			AlternateLocation: "",
			DisorderGroup:     "",
		})
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, xyzLineError(err, lim.MaxBytes, ln)
		}
		if strings.TrimSpace(raw) != "" {
			return nil, parseErr("XYZ", ln, 1, "unexpected extra atom data after declared %d atoms", count)
		}
	}

	return &Structure{
		Epoch: 0,
		Atoms: atoms,
		Bonds: nil,
		Cell:  nil,
	}, nil
}

type xyzLineReader struct {
	r       *bufio.Reader
	maxLine int64
	line    int
	buf     []byte
	format  string
}

func (l *xyzLineReader) next() (string, int, error) {
	format := l.format
	if format == "" {
		format = "XYZ"
	}
	l.buf = l.buf[:0]
	for {
		chunk, err := l.r.ReadSlice('\n')
		if int64(len(l.buf)+len(chunk)) > l.maxLine {
			return "", l.line + 1, parseErr(format, l.line+1, 1, "line exceeds maximum length of %d bytes", l.maxLine)
		}
		l.buf = append(l.buf, chunk...)
		if err == nil {
			l.line++
			return trimLineEnding(l.buf), l.line, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(l.buf) > 0 {
				l.line++
				return trimLineEnding(l.buf), l.line, nil
			}
			return "", l.line + 1, io.EOF
		}
		return "", l.line + 1, err
	}
}

func xyzLineError(err error, maxBytes int64, line int) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", maxBytes, maxBytes+1)
	}
	return err
}

func trimLineEnding(b []byte) string {
	s := strings.TrimSuffix(string(b), "\n")
	return strings.TrimSuffix(s, "\r")
}

func fieldColumn(line string, target int) int {
	inField := false
	fieldIdx := 0
	for i := 0; i < len(line); i++ {
		isSpace := line[i] == ' ' || line[i] == '\t' || line[i] == '\r' || line[i] == '\n'
		if isSpace {
			inField = false
			continue
		}
		if !inField {
			if fieldIdx == target {
				return i + 1
			}
			inField = true
			fieldIdx++
		}
	}
	return 1
}

func parseXYZElement(s string) (Element, bool) {
	if e, ok := ElementFromSymbol(s); ok {
		return e, true
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) == -1 {
		n, err := strconv.ParseUint(s, 10, 8)
		if err == nil && n >= 1 && n <= 118 {
			return Element(n), true
		}
	}
	return ElementUnknown, false
}

func parseDecimalUint(s string, bits int) (uint64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty unsigned decimal integer")
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("invalid unsigned decimal integer %q", s)
		}
	}
	return strconv.ParseUint(s, 10, bits)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
