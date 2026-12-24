package chem

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

const pdbDiagnosticConnectivity DiagnosticKind = "connectivity"

type pdbConectRef struct {
	from uint64
	to   uint64
	line int
	col  int
}

// ParsePDB parses a bounded Protein Data Bank (PDB) atom and CONECT subset from r.
// It honors ctx cancellation and enforces limits before allocating retained
// storage; zero fields in limits select DefaultLimits and negative fields are
// errors. MaxBytes bounds bytes read, individual lines are bounded by 1 MiB,
// MaxAtoms bounds retained first-model atoms, and MaxBonds bounds both CONECT
// target references read and unique bonds emitted. Malformed records return a
// *ParseError with 1-based Line and byte Column; exceeded budgets return a
// *LimitError.
//
// Supported subset:
//   - ATOM and HETATM records use fixed PDB columns: serial 7-11, atom name
//     12-16, alternate location 17, x/y/z 31-38, 39-46, 47-54, occupancy 55-60,
//     and element 76-78 (charge 79-80 is ignored). Coordinates must be finite
//     decimal floats. Occupancy may be blank; a present occupancy must be in
//     [0, 1]. Blank occupancy sets OccupancyKnown=false.
//   - Only the first model is retained. When MODEL records exist, atoms in the
//     first MODEL ... ENDMDL section are selected and later models are ignored.
//     Without MODEL records, all ATOM/HETATM records form one implicit model.
//     ATOM and HETATM records are both retained; residue and chain identifiers
//     are not expanded.
//   - Atom.Label is the trimmed atom name, AlternateLocation is the trimmed
//     column 17 character ("." becomes empty), and Cell, Fractional, and
//     HasFractional remain unset because positions are Cartesian Angstroms.
//     Atom.ID and SourceSite are dense zero-based indices. SymmetryOperation is 0.
//   - Element comes from columns 76-78 when a recognized symbol is present.
//     When the element column is blank, a conservative guess is made from the
//     atom name: leading digits (as in 1HB) are skipped, and a two-letter symbol
//     is used first only when its second letter is lowercase (such as Zn or Fe)
//     or the leading letter is not itself an element (such as Z in ZN). Otherwise
//     a one-letter element is preferred, so " CA " and "CA  " map to carbon rather
//     than calcium. Unrecognized explicit element columns yield ElementUnknown
//     rather than guessing from a possibly ambiguous name.
//   - CONECT source serials occupy 7-11 and up to four target serials occupy
//     12-16, 17-21, 22-26, and 27-31. Serials are matched only to atoms in the
//     selected first model. Undirected duplicate bonds (including reversed
//     duplicates across records) are merged; returned bonds are oriented with
//     From <= To, have Shift=(0,0,0), Source=BondSourceFile,
//     Kind=BondKindUnspecified, OrderKnown=false, and dense IDs. Self-bonds,
//     missing or ambiguous serial references are skipped and reported as
//     non-fatal Diagnostics with Kind="connectivity" and source positions; at
//     most 256 detailed diagnostics are emitted, followed by a summary.
//
// ParsePDB does not infer bonds, parse CRYST1 into a periodic cell, or apply
// crystal symmetry or biological assemblies. Call InferBonds on the returned
// structure to supplement explicit CONECT bonds with distance-based candidates;
// InferBonds preserves file-provided bonds.
func ParsePDB(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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

	br := bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096)
	lr := &xyzLineReader{r: br, maxLine: maxLineBytes, format: "PDB"}

	initAtomCap := lim.MaxAtoms
	if initAtomCap > 256 {
		initAtomCap = 256
	}
	initRefCap := lim.MaxBonds
	if initRefCap > 256 {
		initRefCap = 256
	}
	atoms := make([]Atom, 0, initAtomCap)
	serials := make([]uint64, 0, initAtomCap)
	refs := make([]pdbConectRef, 0, initRefCap)

	const (
		pdbStateImplicit = iota
		pdbStateFirstModel
		pdbStateAfterFirstModel
		pdbStateLaterModel
	)
	state := pdbStateImplicit
	sawModel := false
	lastLine := 0

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ln, err := lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, pdbLineReadError(err, lim.MaxBytes, ln)
		}
		lastLine = ln
		record := strings.TrimSpace(pdbField(raw, 0, 6))
		switch record {
		case "MODEL":
			if state == pdbStateImplicit && !sawModel {
				if len(atoms) > 0 || len(refs) > 0 {
					atoms = atoms[:0]
					serials = serials[:0]
					refs = refs[:0]
				}
				state = pdbStateFirstModel
			} else {
				state = pdbStateLaterModel
			}
			sawModel = true
		case "ENDMDL":
			if state == pdbStateFirstModel || state == pdbStateLaterModel {
				state = pdbStateAfterFirstModel
			}
		case "ATOM", "HETATM":
			if state != pdbStateImplicit && state != pdbStateFirstModel {
				continue
			}
			if len(atoms) >= lim.MaxAtoms {
				return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(len(atoms)+1))
			}
			if uint64(len(atoms)) >= 1<<32-1 {
				return nil, limitErr("MaxAtoms", 1<<32-1, int64(len(atoms))+1)
			}
			atom, serial, err := parsePDBAtomRecord(raw, ln)
			if err != nil {
				return nil, err
			}
			atom.ID = BaseCellAtomID(len(atoms))
			atom.SourceSite = SourceSiteID(len(atoms))
			atoms = append(atoms, atom)
			serials = append(serials, serial)
		case "CONECT":
			if state == pdbStateLaterModel {
				continue
			}
			rows, err := parsePDBConectRecord(raw, ln)
			if err != nil {
				return nil, err
			}
			if len(rows) > lim.MaxBonds-len(refs) {
				return nil, limitErr("MaxBonds", int64(lim.MaxBonds), int64(len(refs)+len(rows)))
			}
			refs = append(refs, rows...)
		}
	}

	if len(atoms) == 0 {
		line := lastLine
		if line < 1 {
			line = 1
		}
		return nil, parseErr("PDB", line, 1, "no ATOM or HETATM records found in the first model")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	bonds, diags, err := resolvePDBConectBonds(ctx, atoms, serials, refs, lim.MaxBonds)
	if err != nil {
		return nil, err
	}
	return &Structure{
		Epoch:       0,
		Atoms:       atoms,
		Bonds:       bonds,
		Cell:        nil,
		Diagnostics: diags,
	}, nil
}

func pdbField(line string, start, end int) string {
	if start >= len(line) {
		return ""
	}
	if end > len(line) {
		end = len(line)
	}
	return line[start:end]
}

func pdbRequiredField(line string, start, end int, name string, lineNum int) (string, error) {
	if len(line) < end {
		return "", parseErr("PDB", lineNum, start+1, "truncated record: missing %s in columns %d-%d", name, start+1, end)
	}
	return strings.TrimSpace(line[start:end]), nil
}

func pdbLineReadError(err error, maxBytes int64, line int) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", maxBytes, maxBytes+1)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return parseErr("PDB", line, 1, "read error: %v", err)
}

func parsePDBSerial(raw string, line, col int) (uint64, error) {
	n, err := parseDecimalUint(strings.TrimSpace(raw), 63)
	if err != nil {
		return 0, parseErr("PDB", line, col, "invalid non-negative serial %q", strings.TrimSpace(raw))
	}
	return n, nil
}

func parsePDBAtomRecord(line string, lineNum int) (Atom, uint64, error) {
	serialText, err := pdbRequiredField(line, 6, 11, "serial", lineNum)
	if err != nil {
		return Atom{}, 0, err
	}
	serial, err := parsePDBSerial(serialText, lineNum, 7)
	if err != nil {
		return Atom{}, 0, err
	}

	nameField := pdbField(line, 12, 16)
	label := strings.TrimSpace(nameField)
	if label == "" {
		return Atom{}, 0, parseErr("PDB", lineNum, 13, "missing atom name in columns 13-16")
	}

	var pos Vec3
	coordRanges := [3][2]int{{30, 38}, {38, 46}, {46, 54}}
	for k, rg := range coordRanges {
		text, err := pdbRequiredField(line, rg[0], rg[1], "coordinate", lineNum)
		if err != nil {
			return Atom{}, 0, err
		}
		v, err := parseFiniteFloat(text)
		if err != nil {
			return Atom{}, 0, parseErr("PDB", lineNum, rg[0]+1, "invalid coordinate %q (NaN and Inf are not allowed)", text)
		}
		pos[k] = v
	}

	elemField := strings.TrimSpace(pdbField(line, 76, 78))
	var elem Element
	if elemField != "" {
		elem = elementFromTypeSymbol(elemField)
	} else {
		elem = inferPDBElement(nameField)
	}

	occ := 0.0
	occKnown := false
	occText := strings.TrimSpace(pdbField(line, 54, 60))
	if occText != "" && occText != "." {
		f, err := parseFiniteFloat(occText)
		if err != nil || f < 0 || f > 1 {
			return Atom{}, 0, parseErr("PDB", lineNum, 55, "occupancy %q must be a finite number in [0,1]", occText)
		}
		occ, occKnown = f, true
	}

	alt := strings.TrimSpace(pdbField(line, 16, 17))
	if alt == "." {
		alt = ""
	}
	return Atom{
		Element:           elem,
		Label:             label,
		Position:          pos,
		HasFractional:     false,
		Occupancy:         occ,
		OccupancyKnown:    occKnown,
		AlternateLocation: alt,
		DisorderGroup:     "",
	}, serial, nil
}

func pdbASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func inferPDBElement(rawName string) Element {
	trimmed := strings.TrimSpace(rawName)
	for len(trimmed) > 0 && trimmed[0] >= '0' && trimmed[0] <= '9' {
		trimmed = trimmed[1:]
	}
	if trimmed == "" || !pdbASCIILetter(trimmed[0]) {
		return ElementUnknown
	}

	hasTwoLetterCase := len(trimmed) >= 2 && pdbASCIILetter(trimmed[1]) && trimmed[1] >= 'a' && trimmed[1] <= 'z'
	if hasTwoLetterCase {
		if e, ok := ElementFromSymbol(trimmed[:2]); ok {
			return e
		}
	}
	if e, ok := ElementFromSymbol(trimmed[:1]); ok {
		return e
	}
	if len(trimmed) >= 2 && pdbASCIILetter(trimmed[1]) {
		if e, ok := ElementFromSymbol(trimmed[:2]); ok {
			return e
		}
	}
	return ElementUnknown
}

func parsePDBConectRecord(line string, lineNum int) ([]pdbConectRef, error) {
	fromText, err := pdbRequiredField(line, 6, 11, "source serial", lineNum)
	if err != nil {
		return nil, err
	}
	from, err := parsePDBSerial(fromText, lineNum, 7)
	if err != nil {
		return nil, err
	}

	refs := make([]pdbConectRef, 0, 4)
	for _, start := range [4]int{11, 16, 21, 26} {
		targetText := strings.TrimSpace(pdbField(line, start, start+5))
		if targetText == "" {
			continue
		}
		to, err := parsePDBSerial(targetText, lineNum, start+1)
		if err != nil {
			return nil, err
		}
		refs = append(refs, pdbConectRef{from: from, to: to, line: lineNum, col: start + 1})
	}
	return refs, nil
}

func resolvePDBConectBonds(ctx context.Context, atoms []Atom, serials []uint64, refs []pdbConectRef, maxBonds int) ([]PeriodicBond, []Diagnostic, error) {
	serialIndex := make(map[uint64]int, len(atoms))
	for i, serial := range serials {
		if _, exists := serialIndex[serial]; exists {
			serialIndex[serial] = -1
		} else {
			serialIndex[serial] = i
		}
	}

	bonds := make([]PeriodicBond, 0)
	seen := make(map[bondKey]struct{})
	diags := make([]Diagnostic, 0)
	skipped := 0
	const maxDetailed = maxDetailedGeometryDiagnostics

	addDiagnostic := func(d Diagnostic) {
		skipped++
		if len(diags) < maxDetailed {
			diags = append(diags, d)
		}
	}

	for i, ref := range refs {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
		}
		fromIdx, okFrom := serialIndex[ref.from]
		if !okFrom || fromIdx < 0 {
			reason := "missing from the first model"
			if okFrom {
				reason = "ambiguous (duplicate serial in first model)"
			}
			addDiagnostic(Diagnostic{
				Kind:    pdbDiagnosticConnectivity,
				Message: fmt.Sprintf("CONECT source serial %d is %s; skipped bond reference to serial %d", ref.from, reason, ref.to),
				Line:    ref.line,
				Column:  7,
			})
			continue
		}
		toIdx, okTo := serialIndex[ref.to]
		if !okTo || toIdx < 0 {
			reason := "missing from the first model"
			if okTo {
				reason = "ambiguous (duplicate serial in first model)"
			}
			addDiagnostic(Diagnostic{
				Kind:    pdbDiagnosticConnectivity,
				Message: fmt.Sprintf("CONECT target serial %d is %s for source serial %d", ref.to, reason, ref.from),
				Line:    ref.line,
				Column:  ref.col,
			})
			continue
		}

		fromID, toID := atoms[fromIdx].ID, atoms[toIdx].ID
		if fromID == toID {
			addDiagnostic(Diagnostic{
				Kind:    pdbDiagnosticConnectivity,
				Message: fmt.Sprintf("CONECT serial %d references itself; skipped zero-shift self-bond", ref.from),
				Line:    ref.line,
				Column:  7,
			})
			continue
		}
		key := canonicalBondKey(fromID, toID, CellOffset{})
		if _, dup := seen[key]; dup {
			continue
		}
		if len(bonds) >= maxBonds {
			return nil, nil, limitErr("MaxBonds", int64(maxBonds), int64(len(bonds)+1))
		}
		seen[key] = struct{}{}
		bonds = append(bonds, PeriodicBond{
			ID:         BondID(len(bonds)),
			From:       key.from,
			To:         key.to,
			Shift:      CellOffset{},
			Kind:       BondKindUnspecified,
			Source:     BondSourceFile,
			Order:      0,
			OrderKnown: false,
		})
	}

	if skipped > len(diags) {
		diags = append(diags, Diagnostic{
			Kind:    pdbDiagnosticConnectivity,
			Message: fmt.Sprintf("CONECT connectivity diagnostics truncated: showing %d of %d skipped bond references", len(diags), skipped),
		})
	}
	return bonds, diags, nil
}
