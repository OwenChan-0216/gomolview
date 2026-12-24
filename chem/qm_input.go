package chem

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const qmBohrToAngstrom = 0.529177210903

type qmLineReader struct {
	reader   *xyzLineReader
	maxBytes int64
	lastLn   int
}

func newQMLineReader(format string, r io.Reader, lim Limits) *qmLineReader {
	return &qmLineReader{
		reader: &xyzLineReader{
			r:       bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096),
			maxLine: minInt64(maxLineBytes, lim.MaxBytes),
			format:  format,
		},
		maxBytes: lim.MaxBytes,
	}
}

func (l *qmLineReader) next(ctx context.Context) (string, int, error) {
	if err := ctx.Err(); err != nil {
		return "", l.lastLn + 1, err
	}
	raw, line, err := l.reader.next()
	l.lastLn = line
	if err != nil {
		return "", line, xyzLineError(err, l.maxBytes, line)
	}
	if err := ctx.Err(); err != nil {
		return "", line, err
	}
	return raw, line, nil
}

func parseQMChargeMult(chargeStr, multStr string) error {
	if _, err := parseQMInt32(chargeStr); err != nil {
		return fmt.Errorf("invalid charge %q: must be a decimal integer in int32 range", chargeStr)
	}
	mult, err := parseQMInt32(multStr)
	if err != nil || mult < 1 {
		return fmt.Errorf("invalid multiplicity %q: must be a positive decimal integer", multStr)
	}
	return nil
}

func parseQMInt32(s string) (int32, error) {
	if s == "" || strings.Contains(s, "_") {
		return 0, fmt.Errorf("invalid integer %q", s)
	}
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(n), nil
}

func parseQMUnit(s string) (float64, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ang", "angs", "angstrom", "angstroms":
		return 1, true
	case "bohr", "bohrs", "au", "a.u.":
		return qmBohrToAngstrom, true
	default:
		return 0, false
	}
}

func checkQMAtomLimit(lim Limits, count int) error {
	if int64(count) >= int64(lim.MaxAtoms) {
		return limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(count)+1)
	}
	maxID := int64(^uint32(0))
	if int64(count) >= maxID {
		return limitErr("MaxAtoms", maxID, int64(count)+1)
	}
	return nil
}

func makeQMAtom(format, lineText string, line int, fields []string, label string, elem Element, coordIdx int, scale float64, index int) (Atom, error) {
	var pos Vec3
	for k := 0; k < 3; k++ {
		token := fields[coordIdx+k]
		v, err := parseFiniteFloat(token)
		if err != nil {
			return Atom{}, parseErr(format, line, fieldColumn(lineText, coordIdx+k),
				"invalid Cartesian coordinate %q (finite decimal number required; parameterized coordinates are not supported)", token)
		}
		scaled := v * scale
		if !isFinite(scaled) {
			return Atom{}, parseErr(format, line, fieldColumn(lineText, coordIdx+k), "coordinate %q overflows after unit conversion", token)
		}
		pos[k] = scaled
	}
	return Atom{
		ID:            BaseCellAtomID(index),
		SourceSite:    SourceSiteID(index),
		Element:       elem,
		Label:         label,
		Position:      pos,
		HasFractional: false,
	}, nil
}

func qmTokenColumn(raw string, token string) int {
	if token == "" {
		return 1
	}
	idx := strings.Index(strings.ToLower(raw), strings.ToLower(token))
	if idx < 0 {
		return 1
	}
	return idx + 1
}
