package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func writeFormatFixture(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadStructureFormats(t *testing.T) {
	mol := "water\n\n\n  3  2  0  0  0  0  0  0  0  0  0  0  0  0 V2000\n" +
		fmt.Sprintf("%10.4f%10.4f%10.4f %-3s\n", 0.0, 0.0, 0.0, "O") +
		fmt.Sprintf("%10.4f%10.4f%10.4f %-3s\n", 0.757, 0.586, 0.0, "H") +
		fmt.Sprintf("%10.4f%10.4f%10.4f %-3s\n", -0.757, 0.586, 0.0, "H") +
		"  1  2  1\n  1  3  1\nM  END\n"
	mol2 := "@<TRIPOS>MOLECULE\nwater\n 3 2 0 0 0\nSMALL\nNO_CHARGES\n\n" +
		"@<TRIPOS>ATOM\n1 O 0 0 0 O.co2\n2 H1 0.757 0.586 0 H\n3 H2 -0.757 0.586 0 H\n" +
		"@<TRIPOS>BOND\n1 1 2 1\n2 1 3 1\n"
	pdb := pdbAtom("ATOM", 1, " O  ", "", [3]float64{0, 0, 0}, "1.00", "O") + "\n" +
		pdbAtom("ATOM", 2, " H1 ", "", [3]float64{0.757, 0.586, 0}, "1.00", "H") + "\n" +
		pdbAtom("ATOM", 3, " H2 ", "", [3]float64{-0.757, 0.586, 0}, "1.00", "H") + "\n" +
		"CONECT    1    2\nCONECT    1    3\n"
	mmcif := "data_test\nloop_\n_atom_site.group_PDB\n_atom_site.id\n_atom_site.type_symbol\n" +
		"_atom_site.label_atom_id\n_atom_site.Cartn_x\n_atom_site.Cartn_y\n_atom_site.Cartn_z\n" +
		"ATOM 1 O O1 0 0 0\nATOM 2 H H1 0.757 0.586 0\nATOM 3 H H2 -0.757 0.586 0\n"
	cif2 := "##CIF_2.0\ndata_test\n_cell_length_a 5\n_cell_length_b 5\n_cell_length_c 5\n" +
		"_cell_angle_alpha 90\n_cell_angle_beta 90\n_cell_angle_gamma 90\n" +
		"loop_\n_atom_site_label\n_atom_site_type_symbol\n_atom_site_fract_x\n_atom_site_fract_y\n_atom_site_fract_z\n" +
		"Si1 Si 0 0 0\n"
	cp2k := "&FORCE_EVAL\n  &SUBSYS\n    &CELL\n      ABC 10 10 10\n    &END CELL\n" +
		"    &COORD\n      O 0 0 0\n      H 0.757 0.586 0\n      H -0.757 0.586 0\n    &END COORD\n" +
		"  &END SUBSYS\n&END FORCE_EVAL\n"
	qe := "&SYSTEM\n  ibrav = 1, A = 4.0, nat = 1, ntyp = 1,\n/\n" +
		"ATOMIC_SPECIES\n Si 28.0 Si.UPF\nATOMIC_POSITIONS alat\n Si 0 0 0\n"
	qeout := "     lattice parameter (alat)  =       7.5000  a.u.\n" +
		"     number of atoms/cell      =             1\n" +
		"     crystal axes: (cart. coord. in units of alat)\n" +
		"               a(1) = (   1.000000,   0.000000,   0.000000 )\n" +
		"               a(2) = (   0.000000,   1.000000,   0.000000 )\n" +
		"               a(3) = (   0.000000,   0.000000,   1.000000 )\n" +
		"Begin final coordinates\n" +
		"ATOMIC_POSITIONS (angstrom)\n Si 0 0 0\nEnd final coordinates\n"
	lammps := "ITEM: TIMESTEP\n0\nITEM: NUMBER OF ATOMS\n1\n" +
		"ITEM: BOX BOUNDS pp pp pp\n0 5\n0 5\n0 5\nITEM: ATOMS id element x y z\n1 Si 0 0 0\n"

	tests := []struct {
		name    string
		file    string
		content string
		format  string
	}{
		{"mol", "water.mol", mol, "auto"},
		{"sdf", "water.sdf", mol, "auto"},
		{"mol2", "water.mol2", mol2, "auto"},
		{"pdb", "water.pdb", pdb, "auto"},
		{"mmcif", "water.cif", mmcif, "auto"},
		{"cif2", "water.cif", cif2, "auto"},
		{"gjf", "water.gjf", "%mem=1GB\n#p hf/6-31g(d)\n\nwater\n\n-1 2\nO 0 0 0\nH 0.757 0.586 0\nH -0.757 0.586 0\n", "auto"},
		{"orca", "water.inp", "! B3LYP def2-SVP\n* xyz -1 2\nO 0 0 0\nH 0.757 0.586 0\nH -0.757 0.586 0\n*\n", "auto"},
		{"cp2k", "water.inp", cp2k, "auto"},
		{"qe", "water.in", qe, "auto"},
		{"qeout", "water.out", qeout, "auto"},
		{"lammps-dump", "water.lammpstrj", lammps, "auto"},
		{"xsf", "water.xsf", "ATOMS\n8 0 0 0\n1 0.757 0.586 0\n1 -0.757 0.586 0\n", "auto"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFormatFixture(t, tc.file, tc.content)
			structure, err := loadStructureWithFormat(context.Background(), path, tc.format)
			if err != nil {
				t.Fatal(err)
			}
			if len(structure.Atoms) == 0 {
				t.Fatal("no atoms parsed")
			}
			if structure.Epoch != 1 {
				t.Fatalf("epoch = %d, want 1", structure.Epoch)
			}
		})
	}
}

func TestLoadStructureSimpleFixtures(t *testing.T) {
	for _, path := range []string{
		filepath.Join("..", "..", "chem", "testdata", "poscar-bn-sd.vasp"),
		filepath.Join("..", "..", "chem", "testdata", "gro-water-triclinic.gro"),
		filepath.Join("..", "..", "chem", "testdata", "gen-fractional.gen"),
	} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if _, err := loadStructure(context.Background(), path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestORCAExternalXYZResolver(t *testing.T) {
	dir := t.TempDir()
	external := filepath.Join(dir, "external.xyz")
	if err := os.WriteFile(external, []byte("1\ncomment\nC 0 0 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "input.inp")
	if err := os.WriteFile(input, []byte("* xyzfile 0 1 \"external.xyz\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	structure, err := loadStructureWithFormat(context.Background(), input, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(structure.Atoms) != 1 || structure.Atoms[0].Element != chem.ElementC {
		t.Fatalf("unexpected external XYZ structure: %+v", structure)
	}
}

func TestMOL2NotConnectedIsNotInferred(t *testing.T) {
	path := writeFormatFixture(t, "nc.mol2", "@<TRIPOS>MOLECULE\nclose pair\n 2 1 0 0 0\nSMALL\nNO_CHARGES\n\n"+
		"@<TRIPOS>ATOM\n1 C1 0 0 0 C.3\n2 C2 0.5 0 0 C.3\n@<TRIPOS>BOND\n1 1 2 nc\n")
	structure, err := loadStructureWithFormat(context.Background(), path, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(structure.Bonds) != 0 {
		t.Fatalf("MOL2 nc was incorrectly inferred as a bond: %+v", structure.Bonds)
	}
}

func TestAmbiguousINPRequiresFormat(t *testing.T) {
	path := writeFormatFixture(t, "ambiguous.inp", "* xyz 0 1\nC 0 0 0\n*\n&FORCE_EVAL\n&system\n")
	if _, err := loadStructureWithFormat(context.Background(), path, "auto"); err == nil || !strings.Contains(err.Error(), "cannot determine") {
		t.Fatalf("expected ambiguous format error, got %v", err)
	}
	if _, err := loadStructureWithFormat(context.Background(), path, "not-a-format"); err == nil || !strings.Contains(err.Error(), "unsupported -format") {
		t.Fatalf("expected unsupported format error, got %v", err)
	}
}

func pdbAtom(record string, serial int, nameField, alt string, pos [3]float64, occ, elem string) string {
	b := []byte(strings.Repeat(" ", 80))
	copy(b[0:6], fmt.Sprintf("%-6s", record))
	copy(b[6:11], fmt.Sprintf("%5d", serial))
	copy(b[12:16], nameField)
	if alt != "" {
		b[16] = alt[0]
	}
	copy(b[17:20], "ALA")
	b[21] = 'A'
	copy(b[22:26], "   1")
	copy(b[30:38], fmt.Sprintf("%8.3f", pos[0]))
	copy(b[38:46], fmt.Sprintf("%8.3f", pos[1]))
	copy(b[46:54], fmt.Sprintf("%8.3f", pos[2]))
	copy(b[54:60], fmt.Sprintf("%6s", occ))
	copy(b[76:78], fmt.Sprintf("%2s", elem))
	return string(b)
}
