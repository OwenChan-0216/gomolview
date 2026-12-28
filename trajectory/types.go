package trajectory

import (
	"errors"
	"fmt"

	"github.com/OwenChan-0216/gomolview/chem"
)

// RamanActivityUnit is the v1 Raman activity unit string (angstrom^4/amu).
const RamanActivityUnit = "angstrom^4/amu"

// Default parser resource budgets.
const (
	DefaultMaxBytes     int64 = 256 << 20
	DefaultMaxLineBytes       = 16 << 20
	DefaultMaxAtoms           = 100_000
	DefaultMaxFrames          = 100_000
	DefaultMaxModes           = 1_000_000
)

// Sentinel errors for errors.Is classification of Parse and document errors.
var (
	ErrProtocol           = errors.New("trajectory: protocol error")
	ErrInvalidOptions     = errors.New("trajectory: invalid parse options")
	ErrMissingHeader      = errors.New("trajectory: missing header")
	ErrUnsupportedSchema  = errors.New("trajectory: unsupported schema")
	ErrUnknownRecordType  = errors.New("trajectory: unknown record type")
	ErrNonContiguousFrame = errors.New("trajectory: non-contiguous frame index")
	ErrInvalidShape       = errors.New("trajectory: invalid array shape")
	ErrNonFiniteNumber    = errors.New("trajectory: non-finite or invalid number")
	ErrInvalidUnit        = errors.New("trajectory: unsupported or missing unit")
	ErrDuplicateKey       = errors.New("trajectory: duplicate JSON object key")
	ErrUnknownField       = errors.New("trajectory: unknown JSON field")
	ErrInvalidVibration   = errors.New("trajectory: invalid vibrations record")
	ErrMissingEnd         = errors.New("trajectory: missing end record")
	ErrTruncated          = errors.New("trajectory: truncated final record")
	ErrLimitExceeded      = errors.New("trajectory: resource limit exceeded")
	ErrInvalidFrameIndex  = errors.New("trajectory: frame or mode index out of range")
)

// ParseOptions configures Parse resource budgets and field strictness.
// Zero numeric fields select the Default* constants; negative numeric fields
// are rejected with ErrInvalidOptions. Duplicate JSON keys are always rejected.
// By default unknown object fields are rejected (strict mode); setting
// AllowUnknownFields to true ignores unknown fields for forward-compatible
// optional extensions, while unknown record types and schemas remain errors.
type ParseOptions struct {
	MaxBytes           int64
	MaxLineBytes       int
	MaxAtoms           int
	MaxFrames          int
	MaxModes           int
	AllowUnknownFields bool
}

// DefaultParseOptions returns the resolved default ParseOptions values.
func DefaultParseOptions() ParseOptions {
	return ParseOptions{
		MaxBytes:     DefaultMaxBytes,
		MaxLineBytes: DefaultMaxLineBytes,
		MaxAtoms:     DefaultMaxAtoms,
		MaxFrames:    DefaultMaxFrames,
		MaxModes:     DefaultMaxModes,
	}
}

// ParseError describes a trajectory parse failure. Line is the 1-based physical
// line number, or 0 for stream-level errors. Err supports errors.Is and errors.As.
type ParseError struct {
	Line int
	Err  error
	Msg  string
}

// Error implements the error interface.
func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("trajectory: parse error at line %d: %s", e.Line, e.Msg)
	}
	return fmt.Sprintf("trajectory: parse error: %s", e.Msg)
}

// Unwrap returns the classified underlying error.
func (e *ParseError) Unwrap() error { return e.Err }

// LimitError reports a resource budget exceeded during parsing.
type LimitError struct {
	Resource string
	Limit    int64
	Count    int64
}

// Error implements the error interface.
func (e *LimitError) Error() string {
	return fmt.Sprintf("resource %s limit %d exceeded (got %d)", e.Resource, e.Limit, e.Count)
}

// Unwrap matches ErrLimitExceeded with errors.Is.
func (e *LimitError) Unwrap() error { return ErrLimitExceeded }

// Source identifies the external producer named in the header record.
type Source struct {
	Program       string `json:"program"`
	Version       string `json:"version"`
	EngineVersion string `json:"engineVersion,omitempty"`
	Method        string `json:"method,omitempty"`
	Command       string `json:"command,omitempty"`
}

// Units declares explicit physical units for header and derived numeric fields.
type Units struct {
	Length        string `json:"length"`
	Energy        string `json:"energy"`
	Frequency     string `json:"frequency"`
	Gradient      string `json:"gradient,omitempty"`
	IRIntensity   string `json:"irIntensity,omitempty"`
	RamanActivity string `json:"ramanActivity,omitempty"`
}

// AtomSpec describes one atom's immutable identity across all frames.
type AtomSpec struct {
	ID      uint32 `json:"id"`
	Element string `json:"element"`
	Label   string `json:"label,omitempty"`
}

// Header is the single header record of a trajectory document.
type Header struct {
	Type              string     `json:"type"`
	Schema            string     `json:"schema"`
	DocID             string     `json:"docId"`
	Title             string     `json:"title,omitempty"`
	Source            Source     `json:"source"`
	Units             Units      `json:"units"`
	AtomCount         int        `json:"atomCount"`
	Atoms             []AtomSpec `json:"atoms"`
	Charge            int        `json:"charge,omitempty"`
	UnpairedElectrons int        `json:"unpairedElectrons,omitempty"`
	HasCharge         bool       `json:"-"`
}

// Frame is one geometry frame in stream order. Optional numeric fields set their
// corresponding Has* flag to true when present in the stream.
type Frame struct {
	Type            string      `json:"type"`
	Index           int         `json:"index"`
	Positions       []chem.Vec3 `json:"positions"`
	Energy          float64     `json:"energy,omitempty"`
	HasEnergy       bool        `json:"-"`
	Converged       bool        `json:"converged,omitempty"`
	Step            int         `json:"step,omitempty"`
	HasStep         bool        `json:"-"`
	GradientNorm    float64     `json:"gradientNorm,omitempty"`
	HasGradientNorm bool        `json:"-"`
	MaxGradient     float64     `json:"maxGradient,omitempty"`
	HasMaxGradient  bool        `json:"-"`
}

// Vibrations holds harmonic normal modes referenced to one already-emitted frame.
type Vibrations struct {
	Type       string          `json:"type"`
	FrameIndex int             `json:"frameIndex"`
	Modes      []VibrationMode `json:"modes"`
}

// VibrationMode is one normal-mode direction vector and its spectroscopic data.
// Displacement components are dimensionless display direction vectors, not
// equilibrium coordinates. Kind defaults to KindVibration when omitted.
type VibrationMode struct {
	Index            int         `json:"index"`
	Frequency        float64     `json:"frequency"`
	Kind             string      `json:"kind,omitempty"`
	Displacement     []chem.Vec3 `json:"displacement"`
	IRIntensity      float64     `json:"irIntensity,omitempty"`
	HasIRIntensity   bool        `json:"-"`
	RamanActivity    float64     `json:"ramanActivity,omitempty"`
	HasRamanActivity bool        `json:"-"`
	ReducedMass      float64     `json:"reducedMass,omitempty"`
	HasReducedMass   bool        `json:"-"`
}

// End is the terminal end record.
type End struct {
	Type       string `json:"type"`
	FrameCount int    `json:"frameCount"`
	Complete   bool   `json:"complete"`
	Reason     string `json:"reason,omitempty"`
}

// Document is one parsed trajectory document. Complete is true only when a valid
// end record with complete=true was followed by clean EOF (only blank lines).
// On clean EOF without end or a truncated final line, Parse returns the available
// frame prefix in Frames with Complete=false and a non-nil error matching
// ErrMissingEnd or ErrTruncated. Hard protocol errors may also return the prefix
// Document with Complete=false, but callers must reject the document by default.
type Document struct {
	Header     Header      `json:"header"`
	Frames     []Frame     `json:"frames"`
	Vibrations *Vibrations `json:"vibrations,omitempty"`
	End        End         `json:"end"`
	Complete   bool        `json:"complete"`
	Truncated  bool        `json:"truncated,omitempty"`
}

// ExportReport summarizes a WriteExtXYZ export.
type ExportReport struct {
	// DroppedVibrations is true when the document carried vibrations that could
	// not be represented in multi-ExtXYZ geometry frames.
	DroppedVibrations bool
	// FramesWritten counts complete ExtXYZ frames written before any error.
	FramesWritten int
}
