package chem

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// ParseXSF parses a bounded XCrySDen Structure File (XSF) from r in Angstroms.
// It honors ctx cancellation and enforces limits before allocating atom
// storage; zero fields in limits select DefaultLimits and negative fields
// return an error. MaxBytes bounds total bytes read and individual lines are
// bounded by 1 MiB (or MaxBytes when smaller).
//
// Supported XSF subset:
//   - Comment lines starting with '#' and blank lines are skipped. All lengths
//     (PRIMVEC vectors and atom coordinates) are in Angstroms; no unit scaling
//     is applied. Numbers may use Fortran d/D exponents; NaN, Inf, hex floats,
//     and underscores are rejected.
//   - Molecular ATOMS (exact keyword line, no animation index) is followed by
//     atom rows until the next section keyword or EOF. Each row is
//     "AtNum X Y Z" with optional "Fx Fy Fz" trailing forces; forces are
//     syntax-checked and ignored. AtNum is an atomic number 1..118 or an
//     element symbol (D maps to H). Cell is nil and HasFractional is false.
//   - CRYSTAL requires PRIMVEC (three 3-component Cartesian lattice vector
//     lines A, B, C in Angstroms) and PRIMCOORD (a header "nat 1" where the
//     second integer must be 1, followed by nat atom rows in the same format
//     as ATOMS). PRIMCOORD rows have Cartesian Angstrom coordinates; Position
//     is not wrapped, and Fractional plus HasFractional are computed from the
//     primitive lattice. CONVVEC, when present, is syntax-checked and ignored
//     in favor of PRIMVEC. CONVCOORD, ANIMSTEPS, MOLECULE, POLYMER, and SLAB
//     are rejected.
//   - Datagrid blocks (BEGIN_BLOCK_DATAGRID_2D/3D ... END_BLOCK_DATAGRID_2D/3D,
//     and standalone BEGIN_DATAGRID_2D*/3D* ... END_DATAGRID_2D/3D sections)
//     are skipped without reading grid values, bounded by MaxBytes and ctx.
//     Unterminated datagrids are errors. Only one structure section is
//     accepted per file; an optional final END keyword terminates structure
//     content and remaining bytes are drained only to enforce MaxBytes.
//
// Returned atoms have dense sequential ID and SourceSite values, OccupancyKnown
// false, and SymmetryOperation 0. Bonds is nil; use InferBonds to derive bonds.
func ParseXSF(ctx context.Context, r io.Reader, limits Limits) (*Structure, error) {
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
	lr := &xyzLineReader{r: br, maxLine: minInt64(maxLineBytes, lim.MaxBytes), format: "XSF"}
	src := &xsfSource{lr: lr, lim: lim}

	var (
		atoms         []Atom
		primVec       Lattice
		havePrimVec   bool
		havePrimCoord bool
		haveAtoms     bool
		haveCrystal   bool
		endLine       int
	)

topLoop:
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line, ln, err := src.peekCode()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		fields := strings.Fields(line)
		keyword := fields[0]

		if isXSFDatagridBegin(keyword) {
			if _, _, err := src.nextCode(); err != nil {
				return nil, err
			}
			if err := skipXSFDatagrid(ctx, src, keyword, ln); err != nil {
				return nil, err
			}
			continue
		}

		switch keyword {
		case "ATOMS":
			if len(fields) != 1 {
				return nil, parseErr("XSF", ln, 1, "ATOMS does not take an animation index in non-animated XSF")
			}
			if haveAtoms || haveCrystal {
				return nil, parseErr("XSF", ln, 1, "multiple or conflicting structure sections are not supported")
			}
			_, _, _ = src.nextCode()
			haveAtoms = true
			atoms, err = readXSFAtomRows(ctx, src, -1)
			if err != nil {
				return nil, err
			}
		case "CRYSTAL":
			if len(fields) != 1 {
				return nil, parseErr("XSF", ln, 1, "unexpected arguments on CRYSTAL line")
			}
			if haveAtoms || haveCrystal {
				return nil, parseErr("XSF", ln, 1, "multiple or conflicting structure sections are not supported")
			}
			_, _, _ = src.nextCode()
			haveCrystal = true
		crystalLoop:
			for {
				cLine, cLn, err := src.peekCode()
				if err != nil {
					if errors.Is(err, io.EOF) {
						break
					}
					return nil, err
				}
				cf := strings.Fields(cLine)
				ckw := cf[0]
				if isXSFDatagridBegin(ckw) {
					_, _, _ = src.nextCode()
					if err := skipXSFDatagrid(ctx, src, ckw, cLn); err != nil {
						return nil, err
					}
					continue
				}
				switch ckw {
				case "PRIMVEC":
					if len(cf) != 1 {
						return nil, parseErr("XSF", cLn, 1, "PRIMVEC does not take an animation index in non-animated XSF")
					}
					if havePrimVec {
						return nil, parseErr("XSF", cLn, 1, "duplicate PRIMVEC section")
					}
					_, _, _ = src.nextCode()
					vecs, err := readXSFVectors(ctx, src, "PRIMVEC")
					if err != nil {
						return nil, err
					}
					primVec = Lattice{A: vecs[0], B: vecs[1], C: vecs[2], Periodic: [3]bool{true, true, true}}
					if _, err := computeReciprocalMetrics(primVec); err != nil {
						return nil, parseErr("XSF", cLn, 1, "degenerate PRIMVEC lattice: %v", err)
					}
					havePrimVec = true
				case "CONVVEC":
					if len(cf) != 1 {
						return nil, parseErr("XSF", cLn, 1, "unexpected arguments on CONVVEC line")
					}
					_, _, _ = src.nextCode()
					if _, err := readXSFVectors(ctx, src, "CONVVEC"); err != nil {
						return nil, err
					}
				case "PRIMCOORD":
					if len(cf) != 1 {
						return nil, parseErr("XSF", cLn, 1, "PRIMCOORD does not take an animation index in non-animated XSF")
					}
					if havePrimCoord {
						return nil, parseErr("XSF", cLn, 1, "duplicate PRIMCOORD section")
					}
					_, _, _ = src.nextCode()
					hLine, hLn, err := src.nextCode()
					if err != nil {
						if errors.Is(err, io.EOF) {
							return nil, parseErr("XSF", hLn, 1, "missing PRIMCOORD count header before EOF")
						}
						return nil, err
					}
					hf := strings.Fields(hLine)
					if len(hf) != 2 {
						return nil, parseErr("XSF", hLn, 1, "PRIMCOORD header must be 'nat 1', got %q", strings.TrimSpace(hLine))
					}
					nat64, err := parseDecimalUint(hf[0], 63)
					if err != nil {
						return nil, parseErr("XSF", hLn, fieldColumn(hLine, 0), "invalid PRIMCOORD atom count %q", hf[0])
					}
					mode, err := strconv.ParseInt(hf[1], 10, 64)
					if err != nil || mode != 1 {
						return nil, parseErr("XSF", hLn, fieldColumn(hLine, 1), "PRIMCOORD coordinate flag must be 1, got %q", hf[1])
					}
					if nat64 > uint64(lim.MaxAtoms) {
						return nil, limitErr("MaxAtoms", int64(lim.MaxAtoms), int64(nat64))
					}
					if nat64 > math.MaxUint32 {
						return nil, limitErr("MaxAtoms", math.MaxUint32, int64(nat64))
					}
					rows, err := readXSFAtomRows(ctx, src, int(nat64))
					if err != nil {
						return nil, err
					}
					atoms = rows
					havePrimCoord = true
				case "CONVCOORD":
					return nil, parseErr("XSF", cLn, 1, "CONVCOORD is not supported; provide PRIMCOORD")
				case "ANIMSTEPS":
					return nil, parseErr("XSF", cLn, 1, "animated XSF (ANIMSTEPS) is not supported")
				default:
					if isXSFKnownSectionStart(ckw) || ckw == "END" {
						break crystalLoop
					}
					return nil, parseErr("XSF", cLn, 1, "unexpected line in CRYSTAL section: %q", strings.TrimSpace(cLine))
				}
			}
			if !havePrimVec || !havePrimCoord {
				return nil, parseErr("XSF", ln, 1, "CRYSTAL requires both PRIMVEC and PRIMCOORD")
			}
			for i := range atoms {
				frac, err := primVec.CartesianToFractional(atoms[i].Position)
				if err != nil {
					return nil, parseErr("XSF", ln, 1, "cannot compute fractional coordinates: %v", err)
				}
				for _, v := range frac {
					if !isFinite(v) {
						return nil, parseErr("XSF", ln, 1, "non-finite fractional coordinate")
					}
				}
				atoms[i].Fractional = frac
				atoms[i].HasFractional = true
			}
		case "CONVVEC", "PRIMVEC", "PRIMCOORD":
			return nil, parseErr("XSF", ln, 1, "%s outside CRYSTAL is not supported", keyword)
		case "CONVCOORD", "ANIMSTEPS", "MOLECULE", "POLYMER", "SLAB":
			return nil, parseErr("XSF", ln, 1, "unsupported XSF keyword %s", keyword)
		case "END":
			endLine = ln
			_, _, _ = src.nextCode()
			break topLoop
		default:
			return nil, parseErr("XSF", ln, 1, "unknown or unsupported XSF keyword %q", keyword)
		}
	}

	if !haveAtoms && !haveCrystal {
		ln := endLine
		if ln <= 0 {
			_, ln, _ = src.nextCode()
		}
		return nil, parseErr("XSF", ln, 1, "no ATOMS or CRYSTAL atom section found")
	}

	if endLine > 0 {
		if _, err := io.Copy(io.Discard, br); err != nil {
			if errors.Is(err, errByteLimit) {
				return nil, limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
			}
			return nil, parseErr("XSF", lr.line+1, 1, "read error: %v", err)
		}
	}

	if atoms == nil {
		atoms = []Atom{}
	}
	var cell *Lattice
	if haveCrystal {
		c := primVec
		cell = &c
	}
	return &Structure{
		Epoch: 0,
		Atoms: atoms,
		Bonds: nil,
		Cell:  cell,
	}, nil
}

type xsfSource struct {
	lr       *xyzLineReader
	lim      Limits
	hasPeek  bool
	peekLine string
	peekNum  int
}

func (s *xsfSource) nextCode() (string, int, error) {
	if s.hasPeek {
		s.hasPeek = false
		return s.peekLine, s.peekNum, nil
	}
	for {
		raw, ln, err := s.lr.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", ln, io.EOF
			}
			return "", ln, xsfReadErr(err, s.lim, ln)
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		return raw, ln, nil
	}
}

func (s *xsfSource) peekCode() (string, int, error) {
	if s.hasPeek {
		return s.peekLine, s.peekNum, nil
	}
	line, ln, err := s.nextCode()
	if err != nil {
		return "", ln, err
	}
	s.hasPeek = true
	s.peekLine = line
	s.peekNum = ln
	return line, ln, nil
}

func xsfReadErr(err error, lim Limits, line int) error {
	if errors.Is(err, errByteLimit) {
		return limitErr("MaxBytes", lim.MaxBytes, lim.MaxBytes+1)
	}
	var pe *ParseError
	if errors.As(err, &pe) {
		return err
	}
	return parseErr("XSF", line, 1, "read error: %v", err)
}

func isXSFKnownSectionStart(keyword string) bool {
	switch keyword {
	case "ATOMS", "CRYSTAL", "PRIMVEC", "CONVVEC", "PRIMCOORD", "CONVCOORD",
		"ANIMSTEPS", "MOLECULE", "POLYMER", "SLAB":
		return true
	}
	return false
}

func isXSFDatagridBegin(keyword string) bool {
	return keyword == "BEGIN_BLOCK_DATAGRID_2D" || keyword == "BEGIN_BLOCK_DATAGRID_3D" ||
		keyword == "BEGIN_DATAGRID_2D" || strings.HasPrefix(keyword, "BEGIN_DATAGRID_2D_") ||
		keyword == "BEGIN_DATAGRID_3D" || strings.HasPrefix(keyword, "BEGIN_DATAGRID_3D_")
}

func skipXSFDatagrid(ctx context.Context, src *xsfSource, beginKeyword string, beginLineNum int) error {
	var endKeyword string
	switch {
	case beginKeyword == "BEGIN_BLOCK_DATAGRID_2D":
		endKeyword = "END_BLOCK_DATAGRID_2D"
	case beginKeyword == "BEGIN_BLOCK_DATAGRID_3D":
		endKeyword = "END_BLOCK_DATAGRID_3D"
	case beginKeyword == "BEGIN_DATAGRID_2D" || strings.HasPrefix(beginKeyword, "BEGIN_DATAGRID_2D_"):
		endKeyword = "END_DATAGRID_2D"
	default:
		endKeyword = "END_DATAGRID_3D"
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, ln, err := src.nextCode()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return parseErr("XSF", beginLineNum, 1, "unterminated datagrid section (expected %s before EOF)", endKeyword)
			}
			return err
		}
		f := strings.Fields(line)
		if len(f) == 1 && f[0] == endKeyword {
			return nil
		}
		isBlockEnd := f[0] == "END_BLOCK_DATAGRID_2D" || f[0] == "END_BLOCK_DATAGRID_3D"
		isGridEnd := f[0] == "END_DATAGRID_2D" || f[0] == "END_DATAGRID_3D"
		if strings.HasPrefix(endKeyword, "END_BLOCK_") {
			if isBlockEnd {
				return parseErr("XSF", ln, 1, "mismatched datagrid terminator %s (expected %s)", f[0], endKeyword)
			}
		} else if isBlockEnd || isGridEnd {
			return parseErr("XSF", ln, 1, "mismatched datagrid terminator %s (expected %s)", f[0], endKeyword)
		}
	}
}

func readXSFVectors(ctx context.Context, src *xsfSource, section string) ([3]Vec3, error) {
	var out [3]Vec3
	for i := 0; i < 3; i++ {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		line, ln, err := src.nextCode()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out, parseErr("XSF", ln, 1, "expected 3 vector rows in %s, found %d before EOF", section, i)
			}
			return out, err
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return out, parseErr("XSF", ln, 1, "%s vector row requires 3 numbers, got %d", section, len(fields))
		}
		for j, f := range fields {
			v, err := parseExtXYZReal(f)
			if err != nil {
				return out, parseErr("XSF", ln, fieldColumn(line, j), "invalid %s vector component %q", section, f)
			}
			out[i][j] = v
		}
	}
	return out, nil
}

func readXSFAtomRows(ctx context.Context, src *xsfSource, count int) ([]Atom, error) {
	var atoms []Atom
	if count >= 0 {
		atoms = make([]Atom, 0, count)
	}
	maxN := count
	for maxN < 0 || len(atoms) < maxN {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var line string
		var ln int
		if count < 0 {
			peek, _, err := src.peekCode()
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, err
			}
			kw := strings.Fields(peek)[0]
			if isXSFKnownSectionStart(kw) || kw == "END" || isXSFDatagridBegin(kw) {
				break
			}
			line, ln, err = src.nextCode()
			if err != nil {
				return nil, err
			}
		} else {
			var err error
			line, ln, err = src.nextCode()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil, parseErr("XSF", ln, 1, "expected %d atom rows, found %d before EOF", count, len(atoms))
				}
				return nil, err
			}
		}
		fields := strings.Fields(line)
		if len(fields) != 4 && len(fields) != 7 {
			return nil, parseErr("XSF", ln, 1, "atom row requires 4 fields (or 7 with forces), got %d", len(fields))
		}
		elem, ok := parseXYZElement(fields[0])
		if !ok {
			return nil, parseErr("XSF", ln, fieldColumn(line, 0), "invalid atomic number or element symbol %q", fields[0])
		}
		var pos Vec3
		for k := 0; k < 3; k++ {
			v, err := parseExtXYZReal(fields[k+1])
			if err != nil {
				return nil, parseErr("XSF", ln, fieldColumn(line, k+1), "invalid atom coordinate %q", fields[k+1])
			}
			pos[k] = v
		}
		for k := 4; k < len(fields); k++ {
			if _, err := parseExtXYZReal(fields[k]); err != nil {
				return nil, parseErr("XSF", ln, fieldColumn(line, k), "invalid force component %q", fields[k])
			}
		}
		if len(atoms) >= src.lim.MaxAtoms {
			return nil, limitErr("MaxAtoms", int64(src.lim.MaxAtoms), int64(len(atoms)+1))
		}
		idx := len(atoms)
		if uint64(idx) > math.MaxUint32 {
			return nil, limitErr("MaxAtoms", math.MaxUint32, int64(idx)+1)
		}
		atoms = append(atoms, Atom{
			ID:            BaseCellAtomID(idx),
			SourceSite:    SourceSiteID(idx),
			Element:       elem,
			Label:         fields[0],
			Position:      pos,
			HasFractional: false,
		})
	}
	return atoms, nil
}
