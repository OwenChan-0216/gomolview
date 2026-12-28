package trajectory

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/OwenChan-0216/gomolview/chem"
)

const (
	readerBufferBytes = 64 * 1024
	maxJSONNesting    = 64
)

type parseLimits struct {
	maxBytes     int64
	maxLine      int
	maxAtoms     int
	maxFrames    int
	maxModes     int
	allowUnknown bool
}

func resolveOptions(opts ParseOptions) (parseLimits, error) {
	if opts.MaxBytes < 0 || opts.MaxLineBytes < 0 || opts.MaxAtoms < 0 || opts.MaxFrames < 0 || opts.MaxModes < 0 {
		return parseLimits{}, fmt.Errorf("%w: numeric limits must be non-negative", ErrInvalidOptions)
	}
	l := parseLimits{
		maxBytes:     opts.MaxBytes,
		maxLine:      opts.MaxLineBytes,
		maxAtoms:     opts.MaxAtoms,
		maxFrames:    opts.MaxFrames,
		maxModes:     opts.MaxModes,
		allowUnknown: opts.AllowUnknownFields,
	}
	defaults := DefaultParseOptions()
	if l.maxBytes == 0 {
		l.maxBytes = defaults.MaxBytes
	}
	if l.maxLine == 0 {
		l.maxLine = defaults.MaxLineBytes
	}
	if l.maxAtoms == 0 {
		l.maxAtoms = defaults.MaxAtoms
	}
	if l.maxFrames == 0 {
		l.maxFrames = defaults.MaxFrames
	}
	if l.maxModes == 0 {
		l.maxModes = defaults.MaxModes
	}
	if int64(l.maxLine) > l.maxBytes {
		l.maxLine = int(l.maxBytes)
	}
	return l, nil
}

// Parse reads one gomolview.trajectory/v1 document from r, bounded by opts and
// honoring ctx cancellation. Lines are read incrementally without bufio.Scanner's
// 64 KiB limit. By default unknown object fields and duplicate object keys at any
// nesting level are rejected; AllowUnknownFields relaxes only unknown fields.
// Complete=false is a valid producer-marked partial document and returns a nil
// error. Clean EOF without end and a truncated final JSON line return the parsed
// frame prefix with Complete=false and errors matching ErrMissingEnd or
// ErrTruncated. Hard protocol errors stop immediately and may return a partial
// Document with Complete=false; callers must reject the document when err != nil.
func Parse(ctx context.Context, r io.Reader, opts ParseOptions) (*Document, error) {
	if ctx == nil {
		return nil, errors.New("trajectory: nil context")
	}
	if r == nil {
		return nil, errors.New("trajectory: nil reader")
	}
	lim, err := resolveOptions(opts)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	stream := &boundedStream{r: r, max: lim.maxBytes}
	br := bufio.NewReaderSize(stream, readerBufferBytes)
	if head, _ := br.Peek(3); bytes.HasPrefix(head, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, &ParseError{Line: 1, Err: ErrProtocol, Msg: "UTF-8 BOM is not allowed"}
	}

	doc := &Document{}
	stage := stageWantHeader
	lineNum := 0

	partial := func() *Document {
		if stage == stageWantHeader {
			return nil
		}
		doc.Complete = false
		return doc
	}

	for {
		if err := ctx.Err(); err != nil {
			return partial(), err
		}
		rawLine, hadNL, readErr := readPhysicalLine(br, lim.maxLine)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				switch stage {
				case stageAfterEnd:
					doc.Complete = doc.End.Complete
					return doc, nil
				case stageWantHeader:
					return nil, &ParseError{Line: 0, Err: ErrMissingHeader, Msg: ErrMissingHeader.Error()}
				default:
					doc.Complete = false
					return doc, &ParseError{Line: 0, Err: ErrMissingEnd, Msg: "EOF before end record"}
				}
			}
			var limErr *LimitError
			if errors.As(readErr, &limErr) {
				return partial(), &ParseError{Line: lineNum + 1, Err: limErr, Msg: limErr.Error()}
			}
			if ctx.Err() != nil {
				return partial(), ctx.Err()
			}
			return partial(), &ParseError{Line: lineNum + 1, Err: readErr, Msg: readErr.Error()}
		}
		lineNum++
		line := trimJSONSpace(rawLine)
		if len(line) == 0 {
			continue
		}
		if stage == stageAfterEnd {
			return partial(), lineErr(lineNum, "non-blank content after end record")
		}
		if !utf8.Valid(line) {
			return partial(), lineErr(lineNum, "record is not valid UTF-8")
		}
		if bytes.HasPrefix(line, []byte{0xEF, 0xBB, 0xBF}) {
			return partial(), lineErr(lineNum, "UTF-8 BOM is not allowed")
		}

		var rawCheck json.RawMessage
		if syntaxErr := json.Unmarshal(line, &rawCheck); syntaxErr != nil {
			if isIncompleteSyntax(syntaxErr) && isLastLine(br, hadNL) {
				doc.Truncated = true
				doc.Complete = false
				return partial(), &ParseError{Line: lineNum, Err: ErrTruncated, Msg: "truncated final JSON record: " + syntaxErr.Error()}
			}
			return partial(), lineErr(lineNum, "invalid JSON object: "+syntaxErr.Error())
		}
		if err := validateJSONTokens(ctx, line); err != nil {
			if ctx.Err() != nil {
				return partial(), ctx.Err()
			}
			return partial(), &ParseError{Line: lineNum, Err: errors.Join(ErrProtocol, err), Msg: err.Error()}
		}
		if len(line) == 0 || line[0] != '{' {
			if stage == stageWantHeader {
				return nil, &ParseError{Line: lineNum, Err: ErrMissingHeader, Msg: "first record is not a JSON object header"}
			}
			return partial(), lineErr(lineNum, "record must be a JSON object")
		}

		var env envelopeWire
		if err := json.Unmarshal(line, &env); err != nil || env.Type == nil || *env.Type == "" {
			if stage == stageWantHeader {
				return nil, &ParseError{Line: lineNum, Err: errors.Join(ErrProtocol, ErrMissingHeader), Msg: "header record missing type"}
			}
			return partial(), lineErr(lineNum, "record missing string type", ErrUnknownRecordType)
		}
		recType := *env.Type

		switch recType {
		case "header":
			if stage != stageWantHeader {
				return partial(), lineErr(lineNum, "duplicate header or header after frames")
			}
			header, err := parseHeader(ctx, line, lineNum, lim)
			if err != nil {
				return partial(), err
			}
			doc.Header = header
			stage = stageFrames

		case "frame":
			if stage == stageWantHeader {
				return nil, &ParseError{Line: lineNum, Err: errors.Join(ErrProtocol, ErrMissingHeader), Msg: "frame before header"}
			}
			if stage != stageFrames {
				return partial(), lineErr(lineNum, "frame record after vibrations or end")
			}
			var idxProbe struct {
				Index *int `json:"index"`
			}
			if err := json.Unmarshal(line, &idxProbe); err != nil || idxProbe.Index == nil || *idxProbe.Index != len(doc.Frames) {
				return partial(), lineErr(lineNum, fmt.Sprintf("frame index must be contiguous integer %d", len(doc.Frames)), ErrNonContiguousFrame)
			}
			if len(doc.Frames) >= lim.maxFrames {
				le := &LimitError{Resource: "MaxFrames", Limit: int64(lim.maxFrames), Count: int64(len(doc.Frames) + 1)}
				return partial(), &ParseError{Line: lineNum, Err: le, Msg: le.Error()}
			}
			frame, err := parseFrame(ctx, line, lineNum, len(doc.Header.Atoms), lim.allowUnknown)
			if err != nil {
				return partial(), err
			}
			doc.Frames = append(doc.Frames, frame)

		case "vibrations":
			if stage != stageFrames {
				return partial(), lineErr(lineNum, "vibrations must appear once after frames and before end", ErrInvalidVibration)
			}
			vib, err := parseVibrations(ctx, line, lineNum, doc, lim)
			if err != nil {
				return partial(), err
			}
			doc.Vibrations = vib
			stage = stageAfterVib

		case "end":
			if stage != stageFrames && stage != stageAfterVib {
				return partial(), lineErr(lineNum, "end record before header")
			}
			if len(doc.Frames) == 0 {
				return partial(), lineErr(lineNum, "end record with zero frames")
			}
			end, err := parseEnd(line, lineNum, len(doc.Frames), lim.allowUnknown)
			if err != nil {
				return partial(), err
			}
			doc.End = end
			doc.Complete = end.Complete
			stage = stageAfterEnd

		default:
			return partial(), lineErr(lineNum, fmt.Sprintf("unknown record type %q", recType), ErrUnknownRecordType)
		}
	}
}

const (
	stageWantHeader = iota
	stageFrames
	stageAfterVib
	stageAfterEnd
)

func lineErr(line int, msg string, extra ...error) error {
	joined := make([]error, 0, len(extra)+1)
	joined = append(joined, ErrProtocol)
	joined = append(joined, extra...)
	return &ParseError{Line: line, Err: errors.Join(joined...), Msg: msg}
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func trimJSONSpace(b []byte) []byte {
	return bytes.Trim(b, " \t\r\n")
}

func isMissingRaw(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.Trim(raw, " \t\r\n"), []byte("null"))
}

func isIncompleteSyntax(err error) bool {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return strings.Contains(se.Error(), "unexpected end of JSON input")
	}
	return errors.Is(err, io.ErrUnexpectedEOF)
}

func isLastLine(br *bufio.Reader, hadNL bool) bool {
	if !hadNL {
		return true
	}
	_, err := br.Peek(1)
	return errors.Is(err, io.EOF)
}

type boundedStream struct {
	r   io.Reader
	max int64
	n   int64
}

func (b *boundedStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.n >= b.max {
		var probe [1]byte
		n, err := b.r.Read(probe[:])
		if n > 0 {
			b.n += int64(n)
			return 0, &LimitError{Resource: "MaxBytes", Limit: b.max, Count: b.n}
		}
		if err != nil {
			return 0, err
		}
		return 0, nil
	}
	rem := b.max - b.n
	if int64(len(p)) > rem {
		p = p[:rem]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	return n, err
}

func readPhysicalLine(br *bufio.Reader, maxLine int) ([]byte, bool, error) {
	var buf []byte
	hadNL := false
	for {
		frag, err := br.ReadSlice('\n')
		if int64(len(buf))+int64(len(frag)) > int64(maxLine)+2 {
			return nil, false, &LimitError{Resource: "MaxLineBytes", Limit: int64(maxLine), Count: int64(len(buf)) + int64(len(frag))}
		}
		buf = append(buf, frag...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(buf) == 0 {
				return nil, false, io.EOF
			}
			break
		}
		if err != nil {
			return nil, false, err
		}
		hadNL = true
		break
	}
	if hadNL && len(buf) > 0 && buf[len(buf)-1] == '\n' {
		buf = buf[:len(buf)-1]
		if len(buf) > 0 && buf[len(buf)-1] == '\r' {
			buf = buf[:len(buf)-1]
		}
	}
	if len(buf) > maxLine {
		return nil, false, &LimitError{Resource: "MaxLineBytes", Limit: int64(maxLine), Count: int64(len(buf))}
	}
	return buf, hadNL, nil
}

func validateJSONTokens(ctx context.Context, data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	counter := 0
	if err := walkTokenValue(ctx, dec, 0, &counter); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values on one line")
		}
		return err
	}
	return nil
}

func walkTokenValue(ctx context.Context, dec *json.Decoder, depth int, counter *int) error {
	*counter++
	if *counter%128 == 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if depth > maxJSONNesting {
		return errors.New("JSON nesting exceeds parser limit")
	}
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		if num, ok := tok.(json.Number); ok {
			v, err := strconv.ParseFloat(num.String(), 64)
			if err != nil || !finite(v) {
				return fmt.Errorf("%w: %s", ErrNonFiniteNumber, num.String())
			}
		}
		return nil
	}
	switch delim {
	case '{':
		keys := make(map[string]struct{})
		for dec.More() {
			ktok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := ktok.(string)
			if !ok {
				return errors.New("object key must be a string")
			}
			if _, dup := keys[key]; dup {
				return fmt.Errorf("%w: %q", ErrDuplicateKey, key)
			}
			keys[key] = struct{}{}
			if err := walkTokenValue(ctx, dec, depth+1, counter); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim('}') {
			return errors.New("unterminated JSON object")
		}
		return nil
	case '[':
		for dec.More() {
			if err := walkTokenValue(ctx, dec, depth+1, counter); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil || end != json.Delim(']') {
			return errors.New("unterminated JSON array")
		}
		return nil
	default:
		return errors.New("unexpected closing JSON delimiter")
	}
}

func decodeRecord(data []byte, v any, disallowUnknown bool) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if disallowUnknown {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON data after object")
	}
	return nil
}

func decodeFieldError(line int, err error) error {
	msg := err.Error()
	if strings.Contains(msg, "unknown field") {
		return lineErr(line, msg, ErrUnknownField)
	}
	if strings.Contains(msg, "cannot unmarshal number") {
		return lineErr(line, msg, ErrNonFiniteNumber)
	}
	return lineErr(line, msg)
}

type envelopeWire struct {
	Type *string `json:"type"`
}

type sourceWire struct {
	Program       *string `json:"program"`
	Version       *string `json:"version"`
	EngineVersion *string `json:"engineVersion"`
	Method        *string `json:"method"`
	Command       *string `json:"command"`
}

type unitsWire struct {
	Length        *string `json:"length"`
	Energy        *string `json:"energy"`
	Frequency     *string `json:"frequency"`
	Gradient      *string `json:"gradient"`
	IRIntensity   *string `json:"irIntensity"`
	RamanActivity *string `json:"ramanActivity"`
}

type atomWire struct {
	ID      *uint32 `json:"id"`
	Element *string `json:"element"`
	Label   *string `json:"label"`
}

type headerWire struct {
	Type              string          `json:"type"`
	Schema            *string         `json:"schema"`
	DocID             *string         `json:"docId"`
	Title             *string         `json:"title"`
	Source            *sourceWire     `json:"source"`
	Units             *unitsWire      `json:"units"`
	AtomCount         *int            `json:"atomCount"`
	Atoms             json.RawMessage `json:"atoms"`
	Charge            *int            `json:"charge"`
	UnpairedElectrons *int            `json:"unpairedElectrons"`
}

type frameWire struct {
	Type         string          `json:"type"`
	Index        *int            `json:"index"`
	Positions    json.RawMessage `json:"positions"`
	Energy       *float64        `json:"energy"`
	Converged    *bool           `json:"converged"`
	Step         *int            `json:"step"`
	GradientNorm *float64        `json:"gradientNorm"`
	MaxGradient  *float64        `json:"maxGradient"`
}

type vibrationWire struct {
	Type       string          `json:"type"`
	FrameIndex *int            `json:"frameIndex"`
	Modes      json.RawMessage `json:"modes"`
}

type modeWire struct {
	Index         *int            `json:"index"`
	Frequency     *float64        `json:"frequency"`
	Kind          *string         `json:"kind"`
	Displacement  json.RawMessage `json:"displacement"`
	IRIntensity   *float64        `json:"irIntensity"`
	RamanActivity *float64        `json:"ramanActivity"`
	ReducedMass   *float64        `json:"reducedMass"`
}

type endWire struct {
	Type       string  `json:"type"`
	FrameCount *int    `json:"frameCount"`
	Complete   *bool   `json:"complete"`
	Reason     *string `json:"reason"`
}

func parseHeader(ctx context.Context, line []byte, lineNum int, lim parseLimits) (Header, error) {
	var hw headerWire
	if err := decodeRecord(line, &hw, !lim.allowUnknown); err != nil {
		return Header{}, decodeFieldError(lineNum, err)
	}
	if hw.Schema == nil {
		return Header{}, lineErr(lineNum, "header missing schema", ErrMissingHeader)
	}
	if *hw.Schema != SchemaV1 {
		return Header{}, lineErr(lineNum, fmt.Sprintf("unsupported schema %q", *hw.Schema), ErrUnsupportedSchema)
	}
	if hw.DocID == nil || *hw.DocID == "" {
		return Header{}, lineErr(lineNum, "header docId must be a non-empty string")
	}
	if hw.Source == nil || hw.Source.Program == nil || *hw.Source.Program == "" || hw.Source.Version == nil {
		return Header{}, lineErr(lineNum, "header source requires non-empty program and version")
	}
	if hw.Units == nil {
		return Header{}, lineErr(lineNum, "header missing units", ErrInvalidUnit)
	}
	gradientUnit := "hartree/bohr"
	if hw.Units.Gradient != nil {
		gradientUnit = *hw.Units.Gradient
	}
	irUnit := "km/mol"
	if hw.Units.IRIntensity != nil {
		irUnit = *hw.Units.IRIntensity
	}
	ramanUnit := RamanActivityUnit
	if hw.Units.RamanActivity != nil {
		ramanUnit = *hw.Units.RamanActivity
	}
	if hw.Units.Length == nil || *hw.Units.Length != "angstrom" ||
		hw.Units.Energy == nil || *hw.Units.Energy != "hartree" ||
		hw.Units.Frequency == nil || *hw.Units.Frequency != "cm^-1" ||
		gradientUnit != "hartree/bohr" || irUnit != "km/mol" || ramanUnit != RamanActivityUnit {
		return Header{}, lineErr(lineNum, "header units must declare length=angstrom, energy=hartree, frequency=cm^-1 and v1 optional units", ErrInvalidUnit)
	}
	if hw.AtomCount == nil || *hw.AtomCount < 1 {
		return Header{}, lineErr(lineNum, "atomCount must be >= 1", ErrInvalidShape)
	}
	n := *hw.AtomCount
	if n > lim.maxAtoms {
		le := &LimitError{Resource: "MaxAtoms", Limit: int64(lim.maxAtoms), Count: int64(n)}
		return Header{}, &ParseError{Line: lineNum, Err: le, Msg: le.Error()}
	}
	if isMissingRaw(hw.Atoms) {
		return Header{}, lineErr(lineNum, "header atoms array is required", ErrInvalidShape)
	}
	var rawAtoms []json.RawMessage
	if err := json.Unmarshal(hw.Atoms, &rawAtoms); err != nil || rawAtoms == nil {
		return Header{}, lineErr(lineNum, "header atoms must be an array", ErrInvalidShape)
	}
	if len(rawAtoms) != n {
		return Header{}, lineErr(lineNum, fmt.Sprintf("len(atoms)=%d differs from atomCount=%d", len(rawAtoms), n), ErrInvalidShape)
	}
	if hw.UnpairedElectrons != nil && *hw.UnpairedElectrons < 0 {
		return Header{}, lineErr(lineNum, "unpairedElectrons must be >= 0")
	}

	source := Source{Program: *hw.Source.Program, Version: *hw.Source.Version}
	if hw.Source.EngineVersion != nil {
		source.EngineVersion = *hw.Source.EngineVersion
	}
	if hw.Source.Method != nil {
		source.Method = *hw.Source.Method
	}
	if hw.Source.Command != nil {
		source.Command = *hw.Source.Command
	}
	units := Units{
		Length:        *hw.Units.Length,
		Energy:        *hw.Units.Energy,
		Frequency:     *hw.Units.Frequency,
		Gradient:      gradientUnit,
		IRIntensity:   irUnit,
		RamanActivity: ramanUnit,
	}
	header := Header{
		Type:      "header",
		Schema:    *hw.Schema,
		DocID:     *hw.DocID,
		Source:    source,
		Units:     units,
		AtomCount: n,
		Atoms:     make([]AtomSpec, 0, n),
	}
	if hw.Title != nil {
		header.Title = *hw.Title
	}
	if hw.Charge != nil {
		header.Charge = *hw.Charge
		header.HasCharge = true
	}
	if hw.UnpairedElectrons != nil {
		header.UnpairedElectrons = *hw.UnpairedElectrons
	}

	seenIDs := make(map[uint32]struct{}, n)
	for i, raw := range rawAtoms {
		if i%64 == 0 {
			if err := ctx.Err(); err != nil {
				return Header{}, err
			}
		}
		var aw atomWire
		if err := decodeRecord(raw, &aw, !lim.allowUnknown); err != nil {
			return Header{}, decodeFieldError(lineNum, err)
		}
		if aw.ID == nil || aw.Element == nil {
			return Header{}, lineErr(lineNum, fmt.Sprintf("atom %d requires id and element", i))
		}
		elem, ok := chem.ElementFromSymbol(*aw.Element)
		if !ok {
			return Header{}, lineErr(lineNum, fmt.Sprintf("unknown element symbol %q at atom %d", *aw.Element, i))
		}
		if _, dup := seenIDs[*aw.ID]; dup {
			return Header{}, lineErr(lineNum, fmt.Sprintf("duplicate atom id %d", *aw.ID))
		}
		seenIDs[*aw.ID] = struct{}{}
		spec := AtomSpec{ID: *aw.ID, Element: elem.Symbol(), Label: elem.Symbol()}
		if aw.Label != nil {
			spec.Label = *aw.Label
		}
		header.Atoms = append(header.Atoms, spec)
	}
	return header, nil
}

func parseFrame(ctx context.Context, line []byte, lineNum int, atomCount int, allowUnknown bool) (Frame, error) {
	var fw frameWire
	if err := decodeRecord(line, &fw, !allowUnknown); err != nil {
		return Frame{}, decodeFieldError(lineNum, err)
	}
	if fw.Index == nil {
		return Frame{}, lineErr(lineNum, "frame missing index", ErrNonContiguousFrame)
	}
	positions, err := parseVectors(ctx, fw.Positions, atomCount, lineNum)
	if err != nil {
		return Frame{}, err
	}
	f := Frame{Type: "frame", Index: *fw.Index, Positions: positions}
	if fw.Energy != nil {
		if !finite(*fw.Energy) {
			return Frame{}, lineErr(lineNum, "frame energy must be finite", ErrNonFiniteNumber)
		}
		f.Energy = *fw.Energy
		f.HasEnergy = true
	}
	if fw.Converged != nil {
		f.Converged = *fw.Converged
	}
	if fw.Step != nil {
		if *fw.Step < 0 {
			return Frame{}, lineErr(lineNum, "frame step must be >= 0")
		}
		f.Step = *fw.Step
		f.HasStep = true
	}
	if fw.GradientNorm != nil {
		if !finite(*fw.GradientNorm) || *fw.GradientNorm < 0 {
			return Frame{}, lineErr(lineNum, "gradientNorm must be finite and >= 0", ErrNonFiniteNumber)
		}
		f.GradientNorm = *fw.GradientNorm
		f.HasGradientNorm = true
	}
	if fw.MaxGradient != nil {
		if !finite(*fw.MaxGradient) || *fw.MaxGradient < 0 {
			return Frame{}, lineErr(lineNum, "maxGradient must be finite and >= 0", ErrNonFiniteNumber)
		}
		f.MaxGradient = *fw.MaxGradient
		f.HasMaxGradient = true
	}
	return f, nil
}

func parseVectors(ctx context.Context, raw json.RawMessage, n int, lineNum int) ([]chem.Vec3, error) {
	if isMissingRaw(raw) {
		return nil, lineErr(lineNum, "required vector array is missing or null", ErrInvalidShape)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil || rows == nil {
		return nil, lineErr(lineNum, "positions/displacement must be an array", ErrInvalidShape)
	}
	if len(rows) != n {
		return nil, lineErr(lineNum, fmt.Sprintf("vector array length %d, want %d", len(rows), n), ErrInvalidShape)
	}
	out := make([]chem.Vec3, n)
	for i, rr := range rows {
		if i%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		var vals []float64
		if err := json.Unmarshal(rr, &vals); err != nil {
			return nil, lineErr(lineNum, fmt.Sprintf("vector element %d is not numeric: %v", i, err), ErrInvalidShape, ErrNonFiniteNumber)
		}
		if len(vals) != 3 {
			return nil, lineErr(lineNum, fmt.Sprintf("vector element %d has length %d, want 3", i, len(vals)), ErrInvalidShape)
		}
		for k, v := range vals {
			if !finite(v) {
				return nil, lineErr(lineNum, fmt.Sprintf("non-finite component at atom %d axis %d", i, k), ErrNonFiniteNumber)
			}
			out[i][k] = v
		}
	}
	return out, nil
}

func parseVibrations(ctx context.Context, line []byte, lineNum int, doc *Document, lim parseLimits) (*Vibrations, error) {
	var vw vibrationWire
	if err := decodeRecord(line, &vw, !lim.allowUnknown); err != nil {
		return nil, decodeFieldError(lineNum, err)
	}
	atomCount := len(doc.Header.Atoms)
	if vw.FrameIndex == nil || *vw.FrameIndex < 0 || *vw.FrameIndex >= len(doc.Frames) {
		return nil, lineErr(lineNum, "vibrations frameIndex must reference an emitted frame", ErrInvalidVibration)
	}
	if isMissingRaw(vw.Modes) {
		return nil, lineErr(lineNum, "vibrations modes array is required", ErrInvalidVibration)
	}
	var rawModes []json.RawMessage
	if err := json.Unmarshal(vw.Modes, &rawModes); err != nil || rawModes == nil {
		return nil, lineErr(lineNum, "vibrations modes must be an array", ErrInvalidVibration)
	}
	count := int64(len(rawModes))
	maxByShape := int64(3) * int64(atomCount)
	if count < 1 || count > maxByShape {
		return nil, lineErr(lineNum, fmt.Sprintf("mode count %d outside 1..%d", count, maxByShape), ErrInvalidVibration)
	}
	if count > int64(lim.maxModes) {
		le := &LimitError{Resource: "MaxModes", Limit: int64(lim.maxModes), Count: count}
		return nil, &ParseError{Line: lineNum, Err: le, Msg: le.Error()}
	}

	vib := &Vibrations{Type: "vibrations", FrameIndex: *vw.FrameIndex, Modes: make([]VibrationMode, 0, len(rawModes))}
	prevIndex := 0
	for i, raw := range rawModes {
		if i%32 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		var mw modeWire
		if err := decodeRecord(raw, &mw, !lim.allowUnknown); err != nil {
			return nil, decodeFieldError(lineNum, err)
		}
		if mw.Index == nil || *mw.Index < 1 || *mw.Index <= prevIndex {
			return nil, lineErr(lineNum, fmt.Sprintf("mode %d index must be unique and strictly ascending (>=1)", i), ErrInvalidVibration)
		}
		if mw.Frequency == nil || !finite(*mw.Frequency) {
			return nil, lineErr(lineNum, fmt.Sprintf("mode %d frequency must be a finite number", i), ErrInvalidVibration, ErrNonFiniteNumber)
		}
		kind := KindVibration
		if mw.Kind != nil {
			if *mw.Kind != KindVibration && *mw.Kind != KindRigid {
				return nil, lineErr(lineNum, fmt.Sprintf("mode %d has unsupported kind %q", i, *mw.Kind), ErrInvalidVibration)
			}
			kind = *mw.Kind
		}
		disp, err := parseVectors(ctx, mw.Displacement, atomCount, lineNum)
		if err != nil {
			return nil, err
		}
		mode := VibrationMode{
			Index:        *mw.Index,
			Frequency:    *mw.Frequency,
			Kind:         kind,
			Displacement: disp,
		}
		if mw.IRIntensity != nil {
			if !finite(*mw.IRIntensity) || *mw.IRIntensity < 0 {
				return nil, lineErr(lineNum, fmt.Sprintf("mode %d irIntensity must be finite and >= 0", i), ErrInvalidVibration, ErrNonFiniteNumber)
			}
			mode.IRIntensity = *mw.IRIntensity
			mode.HasIRIntensity = true
		}
		if mw.RamanActivity != nil {
			if !finite(*mw.RamanActivity) || *mw.RamanActivity < 0 {
				return nil, lineErr(lineNum, fmt.Sprintf("mode %d ramanActivity must be finite and >= 0", i), ErrInvalidVibration, ErrNonFiniteNumber)
			}
			mode.RamanActivity = *mw.RamanActivity
			mode.HasRamanActivity = true
		}
		if mw.ReducedMass != nil {
			if !finite(*mw.ReducedMass) || *mw.ReducedMass <= 0 {
				return nil, lineErr(lineNum, fmt.Sprintf("mode %d reducedMass must be finite and > 0", i), ErrInvalidVibration, ErrNonFiniteNumber)
			}
			mode.ReducedMass = *mw.ReducedMass
			mode.HasReducedMass = true
		}
		prevIndex = *mw.Index
		vib.Modes = append(vib.Modes, mode)
	}
	return vib, nil
}

func parseEnd(line []byte, lineNum int, frameCount int, allowUnknown bool) (End, error) {
	var ew endWire
	if err := decodeRecord(line, &ew, !allowUnknown); err != nil {
		return End{}, decodeFieldError(lineNum, err)
	}
	if ew.FrameCount == nil || ew.Complete == nil {
		return End{}, lineErr(lineNum, "end record requires frameCount and complete")
	}
	if *ew.FrameCount < 1 || *ew.FrameCount != frameCount {
		return End{}, lineErr(lineNum, fmt.Sprintf("end frameCount %d differs from parsed frame count %d", *ew.FrameCount, frameCount))
	}
	end := End{Type: "end", FrameCount: *ew.FrameCount, Complete: *ew.Complete}
	if ew.Reason != nil {
		end.Reason = *ew.Reason
	}
	return end, nil
}
