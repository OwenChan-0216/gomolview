package chem

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const (
	defaultMaxBytes           = 32 << 20
	defaultMaxAtoms           = 100_000
	defaultMaxBonds           = 2_000_000
	defaultMaxSymOps          = 256
	defaultMaxInstances       = 10_000_000
	maxLineBytes              = 1 << 20
	symmetryMergeTolAng       = 1e-3
	specialPositionNearTolAng = 0.05
	siteOverlapTolAng         = 0.05
)

var errByteLimit = errors.New("chem: input exceeds MaxBytes")

// DefaultLimits returns the resource budgets used when a Limits field is zero.
// The defaults are 32 MiB input, 100,000 atoms, 2,000,000 bonds, 256 symmetry
// operations, and 10,000,000 symmetry-expansion instances. Explicit positive
// Limits values override individual defaults; negative values are rejected.
func DefaultLimits() Limits {
	return Limits{
		MaxBytes:              defaultMaxBytes,
		MaxAtoms:              defaultMaxAtoms,
		MaxBonds:              defaultMaxBonds,
		MaxSymmetryOperations: defaultMaxSymOps,
		MaxCellInstances:      defaultMaxInstances,
	}
}

// ParseError describes a malformed XYZ, extended XYZ, or CIF input at a 1-based
// line and byte column. Line and Column are zero when an error applies to the
// stream as a whole.
type ParseError struct {
	Format string
	Line   int
	Column int
	Msg    string
}

// Error implements the error interface.
func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("chem: %s parse error at line %d, column %d: %s", e.Format, e.Line, e.Column, e.Msg)
	}
	return fmt.Sprintf("chem: %s parse error: %s", e.Format, e.Msg)
}

// LimitError reports that a requested resource budget was exceeded. Limit is the
// enforced budget and Count is the first observed count exceeding it.
type LimitError struct {
	Resource string
	Limit    int64
	Count    int64
}

// Error implements the error interface.
func (e *LimitError) Error() string {
	return fmt.Sprintf("chem: resource limit %s exceeded: limit %d, got %d", e.Resource, e.Limit, e.Count)
}

func resolveLimits(l Limits) (Limits, error) {
	defaults := DefaultLimits()
	if l.MaxBytes < 0 || l.MaxAtoms < 0 || l.MaxBonds < 0 ||
		l.MaxSymmetryOperations < 0 || l.MaxCellInstances < 0 {
		return Limits{}, errors.New("chem: Limits fields must not be negative")
	}
	if l.MaxBytes == 0 {
		l.MaxBytes = defaults.MaxBytes
	}
	if l.MaxAtoms == 0 {
		l.MaxAtoms = defaults.MaxAtoms
	}
	if l.MaxBonds == 0 {
		l.MaxBonds = defaults.MaxBonds
	}
	if l.MaxSymmetryOperations == 0 {
		l.MaxSymmetryOperations = defaults.MaxSymmetryOperations
	}
	if l.MaxCellInstances == 0 {
		l.MaxCellInstances = defaults.MaxCellInstances
	}
	return l, nil
}

func limitErr(resource string, limit, count int64) error {
	return &LimitError{Resource: resource, Limit: limit, Count: count}
}

func parseErr(format string, line, col int, formatMsg string, args ...any) error {
	return &ParseError{
		Format: format,
		Line:   line,
		Column: col,
		Msg:    fmt.Sprintf(formatMsg, args...),
	}
}

// boundedReader passes through at most max bytes from the underlying reader. Once
// the underlying stream produces byte max+1, it reports errByteLimit. Returning
// (n, errByteLimit) together lets bufio.Reader drain valid buffered bytes first
// and then surface the limit error on the next read.
type boundedReader struct {
	r    io.Reader
	max  int64
	read int64
}

func (b *boundedReader) Read(p []byte) (int, error) {
	if b.read > b.max {
		return 0, errByteLimit
	}
	rem := b.max - b.read
	if int64(len(p)) > rem+1 {
		p = p[:rem+1]
	}
	n, err := b.r.Read(p)
	b.read += int64(n)
	if b.read > b.max {
		return n, errByteLimit
	}
	return n, err
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// parseFiniteFloat parses a decimal floating-point literal without NaN, Inf,
// hexadecimal floats, or Go numeric underscores.
func parseFiniteFloat(s string) (float64, error) {
	if s == "" || strings.Contains(s, "_") {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	unsigned := strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-")
	if strings.HasPrefix(unsigned, "0x") || strings.HasPrefix(unsigned, "0X") {
		return 0, fmt.Errorf("invalid decimal number %q", s)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !isFinite(v) {
		return 0, fmt.Errorf("invalid finite number %q", s)
	}
	return v, nil
}
