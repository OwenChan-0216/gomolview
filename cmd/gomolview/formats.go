package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/OwenChan-0216/gomolview/chem"
	"github.com/OwenChan-0216/gomolview/trajectory"
)

const formatSniffBytes = 64 * 1024

func loadStructure(ctx context.Context, path string) (*chem.Structure, error) {
	return loadStructureWithFormat(ctx, path, "auto")
}

func loadStructureWithFormat(ctx context.Context, path, format string) (*chem.Structure, error) {
	structure, _, err := loadInputWithFormat(ctx, path, format)
	return structure, err
}

// loadInputWithFormat loads a structure file or, for the jsonl format, a
// trajectory document. For trajectories it returns the document's frame 0
// structure together with the document so the window can keep navigating all
// frames; for single-structure formats the document result is nil.
func loadInputWithFormat(ctx context.Context, path, format string) (*chem.Structure, *trajectory.Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open structure: %w", err)
	}
	defer func() { _ = file.Close() }()

	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, err := gzip.NewReader(file)
		if err != nil {
			return nil, nil, fmt.Errorf("open gzip stream: %w", err)
		}
		defer func() { _ = gz.Close() }()
		reader = gz
	}
	buffered := bufio.NewReader(reader)
	sniff, _ := buffered.Peek(formatSniffBytes)

	innerName := strings.TrimSuffix(strings.ToLower(path), ".gz")
	ext := filepath.Ext(innerName)
	base := filepath.Base(innerName)
	kind, err := selectStructureFormat(format, ext, base, sniff)
	if err != nil {
		return nil, nil, err
	}
	if kind == "jsonl" {
		doc, err := trajectory.Parse(ctx, buffered, trajectory.ParseOptions{})
		if err != nil {
			return nil, nil, fmt.Errorf("parse trajectory as jsonl: %w", err)
		}
		if len(doc.Frames) == 0 {
			return nil, nil, fmt.Errorf("parse trajectory as jsonl: document has no frames")
		}
		structure, err := doc.Structure(0)
		if err != nil {
			return nil, nil, fmt.Errorf("trajectory frame 0 structure: %w", err)
		}
		bonds, err := chem.InferBonds(ctx, structure, chem.DefaultLimits(), chem.BondInferenceOptions{})
		if err != nil {
			return nil, nil, fmt.Errorf("infer trajectory bonds: %w", err)
		}
		structure.Bonds = bonds
		return structure, doc, nil
	}

	limits := chem.DefaultLimits()
	var structure *chem.Structure
	switch kind {
	case "xyz":
		structure, err = chem.ParseXYZ(ctx, buffered, limits)
	case "extxyz":
		structure, err = chem.ParseExtXYZ(ctx, buffered, limits)
	case "cif":
		structure, err = chem.ParseCIF(ctx, buffered, limits)
	case "cif2":
		structure, err = chem.ParseCIF2(ctx, buffered, limits)
	case "mmcif":
		structure, err = chem.ParseMMCIF(ctx, buffered, limits)
	case "poscar":
		structure, err = chem.ParsePOSCAR(ctx, buffered, limits)
	case "gro":
		structure, err = chem.ParseGRO(ctx, buffered, limits)
	case "gen":
		structure, err = chem.ParseGEN(ctx, buffered, limits)
	case "mol":
		structure, err = chem.ParseMOL(ctx, buffered, limits)
	case "sdf":
		structure, err = chem.ParseSDF(ctx, buffered, limits)
	case "mol2":
		structure, err = chem.ParseMOL2(ctx, buffered, limits)
	case "pdb":
		structure, err = chem.ParsePDB(ctx, buffered, limits)
	case "gjf":
		structure, err = chem.ParseGJF(ctx, buffered, limits)
	case "orca":
		structure, err = chem.ParseORCA(ctx, buffered, limits, chem.ORCAOptions{
			ResolveXYZ: func(name string) (io.Reader, io.Closer, error) {
				return openORCAExternalXYZ(path, name)
			},
		})
	case "cp2k":
		structure, err = chem.ParseCP2K(ctx, buffered, limits)
	case "qe":
		structure, err = chem.ParseQE(ctx, buffered, limits)
	case "qeout":
		structure, err = chem.ParseQEOutput(ctx, buffered, limits)
	case "lammps-dump":
		structure, err = chem.ParseLAMMPSDump(ctx, buffered, limits)
	case "xsf":
		structure, err = chem.ParseXSF(ctx, buffered, limits)
	default:
		return nil, nil, fmt.Errorf("unsupported structure format %q", kind)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("parse structure as %s: %w", kind, err)
	}

	if kind == "pdb" || kind == "mmcif" {
		structure, err = chem.SelectMainConformer(structure)
		if err != nil {
			return nil, nil, fmt.Errorf("select main conformer: %w", err)
		}
	}
	if shouldInferBonds(kind) {
		structure.Bonds, err = chem.InferBonds(ctx, structure, limits, chem.BondInferenceOptions{})
		if err != nil {
			return nil, nil, fmt.Errorf("infer bonds: %w", err)
		}
	}
	structure.Epoch = 1
	return structure, nil, nil
}

func selectStructureFormat(explicit, ext, base string, sniff []byte) (string, error) {
	if explicit != "" && !strings.EqualFold(explicit, "auto") {
		return normalizeFormatName(explicit)
	}
	text := string(sniff)
	lower := strings.ToLower(text)
	if hasCIF2Magic(text) {
		return "cif2", nil
	}
	switch strings.ToLower(ext) {
	case ".jsonl":
		return "jsonl", nil
	case ".xyz":
		return "xyz", nil
	case ".extxyz":
		return "extxyz", nil
	case ".cif":
		if strings.Contains(lower, "_atom_site.") {
			return "mmcif", nil
		}
		return "cif", nil
	case ".cif2":
		return "cif2", nil
	case ".mmcif":
		return "mmcif", nil
	case ".poscar", ".contcar", ".vasp":
		return "poscar", nil
	case ".gro":
		return "gro", nil
	case ".gen":
		return "gen", nil
	case ".mol":
		return "mol", nil
	case ".sdf":
		return "sdf", nil
	case ".mol2":
		return "mol2", nil
	case ".pdb":
		return "pdb", nil
	case ".gjf", ".com":
		return "gjf", nil
	case ".out":
		return "qeout", nil
	case ".lammpstrj", ".dump":
		return "lammps-dump", nil
	case ".xsf":
		return "xsf", nil
	case ".inp", ".in":
		_, hasORCA := findAny(lower, "* xyz", "*xyz", "* xyzfile", "*xyzfile")
		_, hasCP2K := findAny(lower, "&force_eval")
		_, hasQE := findAny(lower, "&system", "atomic_positions")
		count := 0
		for _, present := range []bool{hasORCA, hasCP2K, hasQE} {
			if present {
				count++
			}
		}
		if count != 1 {
			return "", fmt.Errorf("cannot determine .inp structure format; pass -format orca, cp2k, or qe")
		}
		if hasORCA {
			return "orca", nil
		}
		if hasCP2K {
			return "cp2k", nil
		}
		return "qe", nil
	}
	if strings.HasPrefix(base, "poscar") || strings.HasPrefix(base, "contcar") {
		return "poscar", nil
	}
	return "", fmt.Errorf("unsupported structure extension %q; pass -format explicitly", ext)
}

func normalizeFormatName(name string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	aliases := map[string]string{
		"poscar": "poscar", "contcar": "poscar", "vasp": "poscar",
		"gro": "gro", "gromacs": "gro",
		"gen": "gen", "dftb": "gen", "dftb+": "gen",
		"mol": "mol", "sdf": "sdf", "mol2": "mol2",
		"pdb": "pdb", "mmcif": "mmcif", "pdbx": "mmcif",
		"gjf": "gjf", "gaussian": "gjf",
		"orca": "orca", "cp2k": "cp2k", "qe": "qe", "pw.in": "qe", "pw": "qe",
		"qeout": "qeout", "pw.out": "qeout",
		"lammps-dump": "lammps-dump", "dump": "lammps-dump", "lammpstrj": "lammps-dump",
		"xsf": "xsf", "xyz": "xyz", "extxyz": "extxyz", "cif": "cif", "cif2": "cif2",
		"jsonl": "jsonl",
	}
	kind, ok := aliases[normalized]
	if !ok {
		return "", fmt.Errorf("unsupported -format %q", name)
	}
	return kind, nil
}

func hasCIF2Magic(text string) bool {
	trimmed := strings.TrimPrefix(text, "\uFEFF")
	for _, magic := range []string{"##CIF_2.0", `#\#CIF_2.0`} {
		if strings.HasPrefix(trimmed, magic) {
			return true
		}
	}
	return false
}

func findAny(text string, values ...string) (int, bool) {
	best := -1
	found := false
	for _, value := range values {
		if index := strings.Index(text, value); index >= 0 && (!found || index < best) {
			best = index
			found = true
		}
	}
	return best, found
}

func shouldInferBonds(kind string) bool {
	switch kind {
	case "mol", "sdf", "mol2":
		return false
	default:
		return true
	}
}

func openORCAExternalXYZ(inputPath, name string) (io.Reader, io.Closer, error) {
	if name == "" || filepath.IsAbs(name) {
		return nil, nil, fmt.Errorf("ORCA xyzfile must be a relative path inside the input directory")
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(inputPath))
	if err != nil {
		return nil, nil, fmt.Errorf("resolve ORCA input directory: %w", err)
	}
	candidate := filepath.Join(root, name)
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve ORCA xyzfile %q: %w", name, err)
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, nil, fmt.Errorf("ORCA xyzfile %q escapes the input directory", name)
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, nil, fmt.Errorf("open ORCA xyzfile %q: %w", name, err)
	}
	return file, file, nil
}
