package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"strings"
)

// ParseMOL2 parses one bounded Tripos MOL2 molecule from r, including its
// MOLECULE header, ATOM section, and BOND section. It honors ctx cancellation and
// enforces Limits before allocating atom or bond storage; zero fields in limits
// select DefaultLimits and negative fields are errors. MaxBytes bounds total
// bytes read, and individual physical lines are bounded by 1 MiB (or MaxBytes
// when smaller). Malformed syntax or values return a *ParseError with 1-based
// line and byte column; exceeded budgets return a *LimitError.
//
// Atom IDs from column 0 may be non-contiguous and out of order; duplicate atom
// IDs, unknown bond endpoints, and zero-shift self-bonds are rejected. Returned
// Atom.ID and BondID are dense 0-based indices and SourceSite is the 0-based atom
// row index, while file atom IDs are used only to resolve bond endpoints. The
// element is derived from the atom type before '.' (such as C.3, N.am, O.co2, or
// Cl.1); pseudo atom types without a periodic-table element (for example Du, LP,
// or R) are retained with Element=ElementUnknown. Atom.Label is the atom name
// from column 1.
//
// Bond records require at least four whitespace-separated fields of the form
// bond_id origin target bond_type. Types 1, 2, 3 produce covalent bonds with
// known orders 1, 2, 3; ar
// produces a covalent bond with order 1.5 and OrderKnown=true. am produces a
// covalent bond with OrderKnown=false. du and un produce bonds with Kind
// BondKindUnspecified and OrderKnown=false. hb produces BondKindHydrogen with
// OrderKnown=false. nc rows are validated but do not create bonds. All created
// bonds have Source=BondSourceFile and zero Shift. Additional sections such as
// SUBSTRUCTURE are not expanded; remaining input is consumed under MaxBytes and
// ctx. Cell is nil, HasFractional is false, and OccupancyKnown is false.
func ParseMOL2(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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
	p := &mol2Parser{
		ctx:      ctx,
		lr:       &xyzLineReader{r: bufio.NewReaderSize(&boundedReader{r: r, max: lim.MaxBytes}, 4096), maxLine: maxLine, format: "MOL2"},
		maxBytes: lim.MaxBytes,
		lim:      lim,
	}
	s, err := p.parse()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s, nil
}

type mol2Parser struct {
	ctx      context.Context
	lr       *xyzLineReader
	maxBytes int64
	lim      Limits
}

func (p *mol2Parser) nextLine() (string, int, error) {
	if err := p.ctx.Err(); err != nil {
		return "", 0, err
	}
	raw, ln, err := p.lr.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return "", ln, io.EOF
		}
		if errors.Is(err, errByteLimit) {
			return "", ln, limitErr("MaxBytes", p.maxBytes, p.maxBytes+1)
		}
		return "", ln, err
	}
	if err := p.ctx.Err(); err != nil {
		return "", ln, err
	}
	return raw, ln, nil
}

func (p *mol2Parser) drainRaw() error {
	buf := make([]byte, 32*1024)
	for {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		_, err := p.lr.r.Read(buf)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if errors.Is(err, errByteLimit) {
				return limitErr("MaxBytes", p.maxBytes, p.maxBytes+1)
			}
			return err
		}
	}
}

func mol2IsSectionLine(trimmed string) bool {
	return strings.HasPrefix(strings.ToUpper(trimmed), "@<TRIPOS>")
}

func mol2IsDirective(trimmed, name string) bool {
	return strings.EqualFold(trimmed, "@<TRIPOS>"+name)
}

func mol2SkippableLine(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	return trimmed == "" || strings.HasPrefix(trimmed, "#")
}

func (p *mol2Parser) parse() (*Structure, error) {
	var firstRaw string
	var firstLn int
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr("MOL2", ln, 1, "missing @<TRIPOS>MOLECULE header")
		}
		if err != nil {
			return nil, err
		}
		if mol2SkippableLine(raw) {
			continue
		}
		firstRaw, firstLn = raw, ln
		break
	}
	if !mol2IsDirective(strings.TrimSpace(firstRaw), "MOLECULE") {
		return nil, parseErr("MOL2", firstLn, fieldColumn(firstRaw, 0), "expected @<TRIPOS>MOLECULE header, got %q", strings.TrimSpace(firstRaw))
	}

	// Four required header lines follow MOLECULE: name, counts, molecule type,
	// and charge type. The molecule name itself may be empty.
	headerLines := make([]string, 4)
	headerNums := make([]int, 4)
	for i := 0; i < 4; i++ {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return nil, parseErr("MOL2", ln, 1, "incomplete MOL2 MOLECULE header (expected 4 lines after @<TRIPOS>MOLECULE)")
		}
		if err != nil {
			return nil, err
		}
		if i > 0 && mol2IsSectionLine(strings.TrimSpace(raw)) {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "unexpected section header before complete MOLECULE header")
		}
		headerLines[i] = raw
		headerNums[i] = ln
	}

	countsFields := strings.Fields(headerLines[1])
	if len(countsFields) < 2 {
		return nil, parseErr("MOL2", headerNums[1], 1, "MOL2 counts line requires at least atom and bond counts, got %q", strings.TrimSpace(headerLines[1]))
	}
	for i, f := range countsFields {
		if _, err := parseDecimalUint(f, 63); err != nil {
			return nil, parseErr("MOL2", headerNums[1], fieldColumn(headerLines[1], i), "invalid non-negative integer %q in MOL2 counts line", f)
		}
	}
	na64, err := parseDecimalUint(countsFields[0], 63)
	if err != nil {
		return nil, parseErr("MOL2", headerNums[1], fieldColumn(headerLines[1], 0), "invalid atom count %q", countsFields[0])
	}
	nb64, err := parseDecimalUint(countsFields[1], 63)
	if err != nil {
		return nil, parseErr("MOL2", headerNums[1], fieldColumn(headerLines[1], 1), "invalid bond count %q", countsFields[1])
	}
	na, err := mol2CountToInt(na64, p.lim.MaxAtoms, "MaxAtoms", math.MaxUint32)
	if err != nil {
		return nil, err
	}
	nb, err := mol2CountToInt(nb64, p.lim.MaxBonds, "MaxBonds", math.MaxUint32)
	if err != nil {
		return nil, err
	}

	pendingRaw, pendingLn, err := p.findAtomSection()
	if err != nil {
		return nil, err
	}

	atoms := make([]Atom, 0, min(na, 4096))
	atomMap := make(map[int64]BaseCellAtomID, min(na, 4096))
	sectionClosed := false
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(raw)
		if mol2SkippableLine(raw) {
			continue
		}
		if mol2IsSectionLine(trimmed) {
			pendingRaw, pendingLn = raw, ln
			sectionClosed = true
			break
		}
		if len(atoms) >= na {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "MOL2 ATOM section contains more than declared %d atom records", na)
		}
		fields := strings.Fields(raw)
		if len(fields) < 6 {
			return nil, parseErr("MOL2", ln, 1, "MOL2 atom record requires atom_id atom_name x y z atom_type, got %d fields", len(fields))
		}
		extID, err := parseDecimalUint(fields[0], 63)
		if err != nil {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "invalid MOL2 atom_id %q (must be a non-negative integer)", fields[0])
		}
		if _, dup := atomMap[int64(extID)]; dup {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "duplicate MOL2 atom_id %d", extID)
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			v, err := parseFiniteFloat(fields[2+k])
			if err != nil {
				return nil, parseErr("MOL2", ln, fieldColumn(raw, 2+k), "invalid MOL2 atom coordinate %q", fields[2+k])
			}
			pos[k] = v
		}
		elem := mol2ElementFromType(fields[5])
		idx := len(atoms)
		atomMap[int64(extID)] = BaseCellAtomID(idx)
		atoms = append(atoms, Atom{
			ID:         BaseCellAtomID(idx),
			SourceSite: SourceSiteID(idx),
			Element:    elem,
			Label:      fields[1],
			Position:   pos,
		})
	}
	if len(atoms) != na {
		return nil, parseErr("MOL2", pendingLn, 1, "MOL2 ATOM section has %d atom records, MOLECULE counts declares %d", len(atoms), na)
	}

	if !sectionClosed {
		if nb != 0 {
			return nil, parseErr("MOL2", pendingLn, 1, "MOL2 file ends before BOND section (declared %d bonds)", nb)
		}
		if err := p.drainRaw(); err != nil {
			return nil, err
		}
		return &Structure{Atoms: atoms}, nil
	}

	if !mol2IsDirective(strings.TrimSpace(pendingRaw), "BOND") {
		// Find BOND past optional intervening comments/directives only when a
		// non-BOND @<TRIPOS> marker follows ATOM; other sections mean no BOND block.
		if nb != 0 {
			return nil, parseErr("MOL2", pendingLn, fieldColumn(pendingRaw, 0), "expected @<TRIPOS>BOND section, got %q", strings.TrimSpace(pendingRaw))
		}
		if err := p.drainRaw(); err != nil {
			return nil, err
		}
		return &Structure{Atoms: atoms}, nil
	}

	bonds := make([]PeriodicBond, 0, min(nb, 4096))
	rows := 0
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(raw)
		if mol2SkippableLine(raw) {
			continue
		}
		if mol2IsSectionLine(trimmed) {
			break
		}
		if rows >= nb {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "MOL2 BOND section contains more than declared %d bond records", nb)
		}
		fields := strings.Fields(raw)
		if len(fields) < 4 {
			return nil, parseErr("MOL2", ln, 1, "MOL2 bond record requires bond_id origin target bond_type, got %d fields", len(fields))
		}
		if _, err := parseDecimalUint(fields[0], 63); err != nil {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 0), "invalid MOL2 bond_id %q (must be a non-negative integer)", fields[0])
		}
		var endpointIDs [2]BaseCellAtomID
		for side := 0; side < 2; side++ {
			fidx := 1 + side
			ext, err := parseDecimalUint(fields[fidx], 63)
			if err != nil {
				return nil, parseErr("MOL2", ln, fieldColumn(raw, fidx), "invalid MOL2 bond atom_id %q", fields[fidx])
			}
			id, ok := atomMap[int64(ext)]
			if !ok {
				return nil, parseErr("MOL2", ln, fieldColumn(raw, fidx), "MOL2 bond references unknown atom_id %d", ext)
			}
			endpointIDs[side] = id
		}
		rows++
		bondType := strings.ToLower(fields[3])
		if bondType == "nc" {
			continue
		}
		if endpointIDs[0] == endpointIDs[1] {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 2), "zero-shift self-bond is invalid")
		}
		kind, order, known, ok := mol2BondSpec(bondType)
		if !ok {
			return nil, parseErr("MOL2", ln, fieldColumn(raw, 3), "unsupported MOL2 bond type %q", fields[3])
		}
		if int64(len(bonds)) >= int64(p.lim.MaxBonds) {
			return nil, limitErr("MaxBonds", int64(p.lim.MaxBonds), int64(len(bonds))+1)
		}
		bonds = append(bonds, PeriodicBond{
			ID:         BondID(len(bonds)),
			From:       endpointIDs[0],
			To:         endpointIDs[1],
			Kind:       kind,
			Source:     BondSourceFile,
			Order:      order,
			OrderKnown: known,
		})
	}
	if rows != nb {
		return nil, parseErr("MOL2", pendingLn, fieldColumn(pendingRaw, 0), "MOL2 BOND section has %d bond records, MOLECULE counts declares %d", rows, nb)
	}
	if err := p.drainRaw(); err != nil {
		return nil, err
	}
	return &Structure{Atoms: atoms, Bonds: bonds}, nil
}

func mol2CountToInt(v uint64, max int, resource string, idMax uint64) (int, error) {
	if v > uint64(max) {
		return 0, limitErr(resource, int64(max), int64(v))
	}
	if v > uint64(^uint(0)>>1) {
		return 0, limitErr(resource, int64(^uint(0)>>1), int64(v))
	}
	if v > idMax {
		return 0, limitErr(resource+" uint32 ID range", int64(idMax), int64(v))
	}
	return int(v), nil
}

func (p *mol2Parser) findAtomSection() (string, int, error) {
	for {
		raw, ln, err := p.nextLine()
		if errors.Is(err, io.EOF) {
			return "", ln, parseErr("MOL2", ln, 1, "missing @<TRIPOS>ATOM section")
		}
		if err != nil {
			return "", ln, err
		}
		trimmed := strings.TrimSpace(raw)
		if mol2SkippableLine(raw) {
			continue
		}
		if mol2IsDirective(trimmed, "ATOM") {
			return raw, ln, nil
		}
		if mol2IsSectionLine(trimmed) {
			return "", ln, parseErr("MOL2", ln, fieldColumn(raw, 0), "expected @<TRIPOS>ATOM section before %q", trimmed)
		}
		// Optional status_bits or other non-section header text is ignored.
	}
}

func mol2ElementFromType(atomType string) Element {
	base, _, _ := strings.Cut(atomType, ".")
	if e, ok := parseXYZElement(base); ok {
		return e
	}
	return ElementUnknown
}

func mol2BondSpec(bondType string) (BondKind, float32, bool, bool) {
	switch bondType {
	case "1":
		return BondKindCovalent, 1, true, true
	case "2":
		return BondKindCovalent, 2, true, true
	case "3":
		return BondKindCovalent, 3, true, true
	case "ar":
		return BondKindCovalent, 1.5, true, true
	case "am":
		return BondKindCovalent, 0, false, true
	case "du":
		return BondKindUnspecified, 0, false, true
	case "un":
		return BondKindUnspecified, 0, false, true
	case "hb":
		return BondKindHydrogen, 0, false, true
	default:
		return BondKindUnspecified, 0, false, false
	}
}
