package trajectory_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/trajectory"
)

func linesOf(s string) []string { return strings.Split(s, "\n") }

func joinLines(lines []string) string { return strings.Join(lines, "\n") }

func TestParseCompleteFalseAndMissingEndAndTruncated(t *testing.T) {
	lines := linesOf(shortExample)

	cancelled := strings.Replace(lines[4], `"complete":true`, `"complete":false,"reason":"cancelled"`, 1)
	doc, err := parseString(t, joinLines(lines[:4])+"\n"+cancelled, trajectory.ParseOptions{})
	if err != nil || doc.Complete || doc.End.Reason != "cancelled" || doc.End.Complete {
		t.Fatalf("complete=false document mishandled: doc=%+v err=%v", doc, err)
	}

	// Clean EOF without end returns frame prefix and ErrMissingEnd.
	for _, suffix := range []string{"", "\n"} {
		input := joinLines(lines[:3]) + suffix
		doc, err := parseString(t, input, trajectory.ParseOptions{})
		if !errors.Is(err, trajectory.ErrMissingEnd) {
			t.Fatalf("expected ErrMissingEnd, got %v", err)
		}
		if doc == nil || len(doc.Frames) != 2 || doc.Complete || doc.Truncated {
			t.Fatalf("clean EOF prefix doc wrong: %+v", doc)
		}
	}

	// Truncated final frame with and without final newline discards partial line.
	trunc := joinLines(lines[:3]) + "\n" + `{"type":"frame","index":2,"positions":[[0.0,0.0,0.0],[1.0`
	for _, suffix := range []string{"", "\n"} {
		doc, err := parseString(t, trunc+suffix, trajectory.ParseOptions{})
		if !errors.Is(err, trajectory.ErrTruncated) {
			t.Fatalf("expected ErrTruncated, got %v", err)
		}
		if doc == nil || len(doc.Frames) != 2 || doc.Complete || !doc.Truncated {
			t.Fatalf("truncated prefix doc wrong: %+v", doc)
		}
	}

	// Truncated line not at EOF is a hard protocol error rather than tail truncation.
	midTrunc := joinLines([]string{lines[0], `{"type":"frame","index":1`, lines[1], lines[4]})
	doc, err = parseString(t, midTrunc, trajectory.ParseOptions{})
	if err == nil || errors.Is(err, trajectory.ErrTruncated) || doc == nil || doc.Complete {
		t.Fatalf("mid-stream broken JSON mishandled: doc=%+v err=%v", doc, err)
	}

	// Missing end after vibrations still preserves frames and Vibrations.
	doc, err = parseString(t, joinLines(lines[:4]), trajectory.ParseOptions{})
	if !errors.Is(err, trajectory.ErrMissingEnd) || doc == nil || doc.Vibrations == nil || len(doc.Frames) != 2 || doc.Complete {
		t.Fatalf("missing end after vibrations: doc=%+v err=%v", doc, err)
	}

	// Non-blank content after end is always a protocol error and clears Complete.
	for _, tail := range []string{"x", lines[1], lines[0], `{"type":"future"}`} {
		doc, err := parseString(t, shortExample+"\n"+tail+"\n", trajectory.ParseOptions{})
		if err == nil || !errors.Is(err, trajectory.ErrProtocol) || doc == nil || doc.Complete {
			t.Fatalf("trailing content %q mishandled: err=%v", tail, err)
		}
	}

	// end frameCount mismatch and missing complete field are protocol errors.
	for _, endLine := range []string{
		`{"type":"end","frameCount":3,"complete":true}`,
		`{"type":"end","frameCount":0,"complete":true}`,
		`{"type":"end","frameCount":2}`,
		`{"type":"end","frameCount":2,"complete":"true"}`,
	} {
		doc, err := parseString(t, joinLines(append(append([]string{}, lines[:4]...), endLine)), trajectory.ParseOptions{})
		if err == nil || doc == nil || doc.Complete {
			t.Fatalf("invalid end %s not rejected cleanly", endLine)
		}
	}
}

func TestParseAdversarialTable(t *testing.T) {
	lines := linesOf(shortExample)
	header := lines[0]
	frame0 := lines[1]
	end := lines[4]

	replaceHeader := func(old, repl string) string {
		return strings.Replace(header, old, repl, 1) + "\n" + frame0 + "\n" + strings.Replace(end, `"frameCount":2`, `"frameCount":1`, 1)
	}

	cases := []struct {
		name  string
		input string
		opts  trajectory.ParseOptions
		want  error
	}{
		{"empty stream", "", trajectory.ParseOptions{}, trajectory.ErrMissingHeader},
		{"only blank lines", "  \n\t\n", trajectory.ParseOptions{}, trajectory.ErrMissingHeader},
		{"BOM prefix", "\xef\xbb\xbf" + shortExample, trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"first record frame", frame0 + "\n" + end, trajectory.ParseOptions{}, trajectory.ErrMissingHeader},
		{"first record array", "[1,2]\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrMissingHeader},
		{"header missing schema", strings.Replace(header, `"schema":"gomolview.trajectory/v1",`, ``, 1) + "\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrMissingHeader},
		{"header unknown schema", strings.Replace(header, trajectory.SchemaV1, "gomolview.trajectory/v2", 1) + "\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrUnsupportedSchema},
		{"empty docId", replaceHeader(`"docId":"demo-co-001"`, `"docId":""`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"missing source version", replaceHeader(`"version":"6.8.0"`, `"version":null`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"unsupported unit", replaceHeader(`"energy":"hartree"`, `"energy":"eV"`), trajectory.ParseOptions{}, trajectory.ErrInvalidUnit},
		{"missing unit", replaceHeader(`"energy":"hartree",`, ``), trajectory.ParseOptions{}, trajectory.ErrInvalidUnit},
		{"bad optional unit", replaceHeader(`"frequency":"cm^-1"`, `"frequency":"cm^-1","gradient":"kcal/mol"`), trajectory.ParseOptions{}, trajectory.ErrInvalidUnit},
		{"unknown element", replaceHeader(`"element":"C"`, `"element":"Xx"`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"duplicate atom id", replaceHeader(`{"id":1,"element":"O","label":"O1"}`, `{"id":0,"element":"O","label":"O1"}`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"negative atom id", replaceHeader(`"id":0`, `"id":-1`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"overflow atom id", replaceHeader(`"id":0`, `"id":4294967296`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"fractional atom id", replaceHeader(`"id":0`, `"id":0.5`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"atomCount zero", replaceHeader(`"atomCount":2`, `"atomCount":0`), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"negative unpaired electrons", replaceHeader(`"atomCount":2`, `"atomCount":2,"unpairedElectrons":-1`), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{
			"duplicate root key",
			strings.Replace(header, `"docId":"demo-co-001"`, `"docId":"demo-co-001","docId":"other"`, 1) + "\n" + frame0,
			trajectory.ParseOptions{}, trajectory.ErrDuplicateKey,
		},
		{
			"duplicate escaped key",
			strings.Replace(header, `"docId":"demo-co-001"`, `"docId":"demo-co-001","do\u0063Id":"other"`, 1) + "\n" + frame0,
			trajectory.ParseOptions{}, trajectory.ErrDuplicateKey,
		},
		{
			"duplicate nested source key",
			strings.Replace(header, `"program":"xtb"`, `"program":"xtb","program":"orca"`, 1) + "\n" + frame0,
			trajectory.ParseOptions{}, trajectory.ErrDuplicateKey,
		},
		{
			"duplicate atom key",
			strings.Replace(header, `"id":0`, `"id":0,"id":0`, 1) + "\n" + frame0,
			trajectory.ParseOptions{}, trajectory.ErrDuplicateKey,
		},
		{
			"duplicate keys still rejected in lenient mode",
			strings.Replace(header, `"docId":"demo-co-001"`, `"docId":"demo-co-001","docId":"other"`, 1) + "\n" + frame0,
			trajectory.ParseOptions{AllowUnknownFields: true}, trajectory.ErrDuplicateKey,
		},
		{"unknown header field strict", replaceHeader(`"atomCount":2`, `"extraField":1,"atomCount":2`), trajectory.ParseOptions{}, trajectory.ErrUnknownField},
		{"unknown source field strict", replaceHeader(`"program":"xtb"`, `"program":"xtb","extra":1`), trajectory.ParseOptions{}, trajectory.ErrUnknownField},
		{"unknown frame field strict", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":0,"extra":1`, 1) + "\n" + endReplace(end), trajectory.ParseOptions{}, trajectory.ErrUnknownField},
		{"frame before header after header", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":1`, 1) + "\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"skipped frame index", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":1`, 1), trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"negative frame index", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":-1`, 1), trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"float frame index", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":0.0`, 1), trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"exponent frame index", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":0e0`, 1), trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"string frame index", header + "\n" + strings.Replace(frame0, `"index":0`, `"index":"0"`, 1), trajectory.ParseOptions{}, trajectory.ErrNonContiguousFrame},
		{"positions wrong count", header + "\n" + strings.Replace(frame0, `[[0.0,0.0,0.0],[1.18,0.0,0.0]]`, `[[0,0,0]]`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"positions tuple too short", header + "\n" + strings.Replace(frame0, `[1.18,0.0,0.0]`, `[1.18,0.0]`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"positions tuple too long", header + "\n" + strings.Replace(frame0, `[1.18,0.0,0.0]`, `[1.18,0.0,0.0,4.0]`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"positions null", header + "\n" + strings.Replace(frame0, `[[0.0,0.0,0.0],[1.18,0.0,0.0]]`, `null`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"coordinate 1e999 overflow", header + "\n" + strings.Replace(frame0, `1.18`, `1e999`, 1), trajectory.ParseOptions{}, trajectory.ErrNonFiniteNumber},
		{"coordinate string NaN", header + "\n" + strings.Replace(frame0, `1.18`, `"NaN"`, 1), trajectory.ParseOptions{}, trajectory.ErrNonFiniteNumber},
		{"coordinate Infinity literal", header + "\n" + strings.Replace(frame0, `1.18`, `Infinity`, 1), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"negative gradientNorm", header + "\n" + strings.Replace(frame0, `"converged":false`, `"gradientNorm":-0.1`, 1), trajectory.ParseOptions{}, trajectory.ErrNonFiniteNumber},
		{"negative step", header + "\n" + strings.Replace(frame0, `"step":0`, `"step":-1`, 1), trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"second header midstream", header + "\n" + header + "\n", trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"vibrations frameIndex too high", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"frameIndex":1`, `"frameIndex":9`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"vibrations negative frameIndex", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"frameIndex":1`, `"frameIndex":-1`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"vibrations empty modes", joinLines(lines[:3]) + "\n" + `{"type":"vibrations","frameIndex":1,"modes":[]}` + "\n", trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"mode index zero", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"index":1`, `"index":0`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"mode unknown kind", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"kind":"vibration"`, `"kind":"phonon"`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"mode negative reducedMass", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"reducedMass":6.8584`, `"reducedMass":-1`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"mode negative irIntensity", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `"irIntensity":48.2`, `"irIntensity":-2`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidVibration},
		{"mode wrong displacement rows", joinLines(lines[:3]) + "\n" + strings.Replace(lines[3], `[[0.0,0.0,0.0],[-1.0,0.0,0.0]]`, `[[0,0,0]]`, 1), trajectory.ParseOptions{}, trajectory.ErrInvalidShape},
		{"frame after vibrations", shortExample + "\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrProtocol},
		{"unknown record type", header + "\n" + `{"type":"bonds"}` + "\n" + frame0, trajectory.ParseOptions{}, trajectory.ErrUnknownRecordType},
		{"non-UTF8 line", header + "\n{\"type\":\"frame\",\"x\":\"\xff\"}\n", trajectory.ParseOptions{}, trajectory.ErrProtocol},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := parseString(t, tc.input, tc.opts)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want errors.Is(%v)", err, tc.want)
			}
			if doc != nil && doc.Complete {
				t.Fatal("error return reported Complete=true")
			}
		})
	}

	// Vibrations with duplicate or descending mode indices.
	vibTwo := `{"type":"vibrations","frameIndex":0,"modes":[{"index":2,"frequency":10,"displacement":[[1,0,0],[0,1,0]]},{"index":1,"frequency":20,"displacement":[[1,0,0],[0,1,0]]}]}`
	if _, err := parseString(t, header+"\n"+frame0+"\n"+vibTwo+"\n", trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrInvalidVibration) {
		t.Fatalf("descending mode indices err = %v", err)
	}
	vibDup := strings.Replace(vibTwo, `{"index":1,"frequency":20`, `{"index":2,"frequency":20`, 1)
	if _, err := parseString(t, header+"\n"+frame0+"\n"+vibDup+"\n", trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrInvalidVibration) {
		t.Fatalf("duplicate mode indices err = %v", err)
	}
	vibTooMany := `{"type":"vibrations","frameIndex":0,"modes":[{"index":1,"frequency":10,"displacement":[[1,0,0],[0,1,0]]},{"index":2,"frequency":20,"displacement":[[1,0,0],[0,1,0]]},{"index":3,"frequency":30,"displacement":[[1,0,0],[0,1,0]]},{"index":4,"frequency":40,"displacement":[[1,0,0],[0,1,0]]},{"index":5,"frequency":50,"displacement":[[1,0,0],[0,1,0]]},{"index":6,"frequency":60,"displacement":[[1,0,0],[0,1,0]]},{"index":7,"frequency":70,"displacement":[[1,0,0],[0,1,0]]}]}`
	if _, err := parseString(t, header+"\n"+frame0+"\n"+vibTooMany+"\n", trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrInvalidVibration) {
		t.Fatalf("modes > 3N err = %v", err)
	}

	// Lenient option allows unknown fields but never unknown record types.
	lenientDoc, err := parseString(t, strings.Replace(header, `"atomCount":2`, `"atomCount":2,"futureOption":{"a":1}`, 1)+"\n"+frame0+"\n"+endReplace(end), trajectory.ParseOptions{AllowUnknownFields: true})
	if err != nil || lenientDoc == nil || !lenientDoc.Complete {
		t.Fatalf("lenient unknown fields failed: doc=%+v err=%v", lenientDoc, err)
	}
	_ = lenientDoc

	// A second vibrations record or a second end record is rejected.
	vib1 := lines[3]
	if _, err := parseString(t, joinLines([]string{header, frame0, vib1, vib1, end})+"\n", trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrProtocol) {
		t.Fatalf("duplicate vibrations err = %v", err)
	}
	if _, err := parseString(t, shortExample+"\n"+end+"\n", trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrProtocol) {
		t.Fatalf("duplicate end err = %v", err)
	}

	// Unknown fields are rejected in nested atom objects and mode objects.
	badAtom := strings.Replace(header, `"id":0`, `"id":0,"foo":1`, 1) + "\n" + frame0 + "\n" + endReplace(end)
	if _, err := parseString(t, badAtom, trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrUnknownField) {
		t.Fatalf("unknown atom field err = %v", err)
	}
	badMode := strings.Replace(shortExample, `"index":1,"frequency"`, `"index":1,"modeExtra":0,"frequency"`, 1)
	if _, err := parseString(t, badMode, trajectory.ParseOptions{}); !errors.Is(err, trajectory.ErrUnknownField) {
		t.Fatalf("unknown mode field err = %v", err)
	}
}

func endReplace(s string) string {
	return strings.Replace(s, `"frameCount":2`, `"frameCount":1`, 1)
}
