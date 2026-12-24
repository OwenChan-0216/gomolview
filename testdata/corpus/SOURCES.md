# Real-world corpus sources and benchmarks

This directory contains the retained legacy control `water.xyz` plus **8 real-world
visualization benchmark samples** (2 MOFs, 2 molecular-dynamics frames, 2 proteins,
and 2 complex metal–organic complexes). Three synthetic toy CIFs
(`p1-simple-cubic.cif`, `p21c-explicit-ops.cif`, `triclinic-p1.cif`) were removed.

All eight new samples come from public primary databases/repositories with
explicitly verified open licenses (CC0 1.0 public-domain dedication or CC BY 4.0).
No coordinates were synthesized, relaxed, re-centered, or edited to pass parsing.
Source atom-site rows selected for each file are recorded below; partial or
full occupancies are reported verbatim from the source files.

## Supported formats and bond provenance

- Current parser and CLI `loadStructure` support **XYZ (`.xyz`)**, **ExtXYZ
  (`.extxyz`)**, and **CIF 1.1 subset (`.cif`)**, optionally gzipped. **PDB is not
  supported** (`TestRunRejectsUnsupportedExtension` in `cmd/gomolview/main_test.go`
  explicitly asserts that `.pdb` fails). Therefore PDB/mmCIF-derived protein and
  complex coordinates were converted to ExtXYZ, and MOF crystal structures remain
  CIF. All three of XYZ, ExtXYZ, and CIF parser paths are represented in the corpus.
- Raw CIF failures observed before cleaning (reasons for the conversions below):
  - COD CIFs carry `_atom_site_aniso_*` loops. The parser's `isAtomSiteTag` uses the
    prefix `_atom_site_`, so these separate anisotropic-ADP loops trigger
    `atom_site columns must belong to a single loop`.
  - COD `_geom_bond_` loops frequently provide only `_geom_bond_site_symmetry_2`
    (or non-unique labels), which the parser rejects (`incomplete
    _geom_bond_site_symmetry_1/2 columns`).
  - RCSB mmCIF uses dot-separated tags (`_atom_site.type_symbol`, `_cell.length_a`)
    rather than the underscore tags required by `ParseCIF`, and contains `save_`
    frames or multiple `data_` blocks in some entries. `ParseCIF` supports CIF 1.1
    underscore tags only.
- **Bond provenance:** every corpus file has **0 file-provided bonds**
  (`ParseXYZ`/`ParseExtXYZ` return empty `Bonds`; cleaned MOF CIFs omit `_geom_bond_`).
  `viewer.NewSession` does **not** infer bonds on its own; it uses `structure.Bonds`.
  The CLI `loadStructure` (and the verification harness below) explicitly calls
  `chem.InferBonds`, producing distance-based `BondSourceInferred` bonds. Inferred
  bond counts below are therefore approximate distance-based connectivity, not
  guaranteed covalent bond orders or coordination chemistry.
- **ExtXYZ metadata mapping:** `ParseExtXYZ` sets `Atom.Label` to the species token
  and leaves `OccupancyKnown=false` (`Atom.Occupancy=0`), even when extra columns
  (`label`, `resname`, `resid`, `occ`) are declared in `Properties` and syntax-checked.
  Extra columns are preserved in the files for downstream users and provenance, and
  the parser accepts them, but those fields are not read into `chem.Atom`.

## Summary of corpus files

Counts below come from actual runs with `chem.DefaultLimits()` followed by
`chem.InferBonds(..., chem.BondInferenceOptions{})` and `internal/scene.Compile`
(ball-and-stick default). For periodic structures, "instances" is atom occurrences
in a 1×1×1 / 2×2×2 supercell (`len(base atoms) × numCells`); non-periodic structures
ignore supercell multipliers, so their 2×2×2 instances equal 1×1×1 instances.

| File | Category | Format / size | Source sites / selected rows | Parsed base atoms (distinct SourceSite) | File bonds | Inferred bonds | Scene instances (1x1x1 / 2x2x2) | Periodic |
|---|---|---|---|---|---|---|---|---|
| `mof-mof5-1516287.cif` | MOF | CIF / 4,581 B | 7 source sites × 192 symops | 424 (7 SourceSites) | 0 | 512 | 424 / 3,392 | true |
| `mof-utsa74-4130301.cif` | MOF | CIF / 1,538 B | 10 source sites × 36 symops | 360 (10 SourceSites) | 0 | 648 | 360 / 2,880 | true |
| `md-water-rvv10-frame10.extxyz` | MD frame | ExtXYZ / 3,888 B | 96 frame atoms (row 0..95) | 96 | 0 | 64 | 96 / 768 | true |
| `md-tio2-water-frame100.xyz` | MD frame | XYZ / 31,270 B | 480 frame atoms (rows 0..479) | 480 | 0 | 851 | 480 / 480 | false |
| `protein-lysozyme-1lyz.extxyz` | Protein | ExtXYZ / 34,828 B | 1,001 polymer rows (of 1,102 model-1 rows) | 1,001 | 0 | 1,025 | 1,001 / 1,001 | false |
| `protein-ubiquitin-1ubq.extxyz` | Protein | ExtXYZ / 20,925 B | 602 polymer rows (of 660 model-1 rows) | 602 | 0 | 608 | 602 / 602 | false |
| `complex-cobalamin-2313075.extxyz` | Complex metal–organic | ExtXYZ / 4,937 B | 103 ASU atom-site rows (occ all 1) | 103 | 0 | 104 | 103 / 103 | false |
| `complex-ni-porphyrin-1502956.extxyz` | Complex metal–organic | ExtXYZ / 9,272 B | 221 ASU atom-site rows (occ all 1.0000) | 221 | 0 | 244 | 221 / 221 | false |

Retained control: `water.xyz` (XYZ, 132 B, 3 atoms, 0 file bonds, 2 inferred bonds,
3 instances, non-periodic; SHA-256 `a7e886049bd943144d5f665d3d6cb299a1b16a9db9f4090db91727c0fa99817c`).

---

## 1. MOF samples (2)

### `mof-mof5-1516287.cif` — MOF-5 (IRMOF-1)

- **Database:** Crystallography Open Database (COD), entry `1516287`
- **Original URLs:**
  - Entry card: https://www.crystallography.net/cod/1516287.html
  - Raw CIF download: https://www.crystallography.net/cod/1516287.cif
  - Raw CIF SHA-256: `91ff7ebdc5f48131e8b5de8b8de1069c38103f936c4e1e9a14bf812638aa8231` (11,952 B)
- **Authors / publication:** Lock, Nina; Wu, Yue; Christensen, Mogens; Cameron, Lisa J.;
  Peterson, Vanessa K.; Bridgeman, Adam J.; Kepert, Cameron J.; Iversen, Bo B. (2010).
  *Elucidating Negative Thermal Expansion in MOF-5.* Journal of Physical Chemistry C,
  114, p. 16181 (start page in CIF). DOI: `10.1021/jp103212z`.
- **License:** CC0 1.0 Universal (public domain dedication), declared by COD:
  https://www.crystallography.net/cod/ ("All data in the COD and the database itself
  are dedicated to the public domain and licensed under the CC0 License"),
  https://creativecommons.org/publicdomain/zero/1.0/.
- **Structure / selection:** `C24 H12 O13 Zn4`, space group `F m -3 m` (IT 225),
  cell `a=b=c=25.8247` Å (source `25.8247(4)`), angles `90`°, Z=8. All 7 asymmetric-unit
  `_atom_site` rows have occupancy `1` (labels `Zn1, O1, O2, C1, C2, C3, H3`). No
  disorder and no filtering of atom sites.
- **Conversion:** extracted a single minimal CIF 1.1 block containing the six
  `_cell_*` tags, `_space_group_name_H-M_alt`, all **192** explicit symmetry operations
  from `_symmetry_equiv_pos_as_xyz` (in original file order, numbered 1..192 in
  `_space_group_symop_id`), and an `_atom_site_` loop with
  `label, type_symbol, fract_x, fract_y, fract_z, occupancy`. Standard-uncertainty
  suffixes like `(4)` were removed from numeric strings (decimal values unchanged).
  Omitted `_atom_site_aniso_*`, `_geom_*`, powder/refinement metadata loops and
  scalar metadata to satisfy the CIF parser subset; atom positions, occupancies,
  and symmetry operations are unchanged. ParseCIF expands the 7 source sites via the
  192 operations with special-position deduplication to 424 base-cell atoms.
- **Output SHA-256:** `9014b40ad0145c9de3765495827d2b9bed12d4cac4c52b0e73e960dc5f52a05d`

### `mof-utsa74-4130301.cif` — UTSA-74 (MOF-74 isomer)

- **Database:** Crystallography Open Database (COD), entry `4130301`
- **Original URLs:**
  - Entry card: https://www.crystallography.net/cod/4130301.html
  - Raw CIF download: https://www.crystallography.net/cod/4130301.cif
  - Raw CIF SHA-256: `f738faec912e7297fd1e428a2798936294d4d63a089ef9c2523733372f9036cd` (12,129 B)
- **Authors / publication:** Luo, Feng; Yan, Changsheng; Dang, Lilong; Krishna, Rajamani;
  Zhou, Wei; Wu, Hui; Dong, Xinglong; Han, Yu; Hu, Tong-Liang; O'Keeffe, Michael;
  Wang, Lingling; Luo, Mingbiao; Lin, Rui-Biao; Chen, Banglin (2016). *UTSA-74: A MOF-74
  Isomer with Two Accessible Binding Sites per Metal Center for Highly Selective Gas
  Separation.* J. Am. Chem. Soc. 138, 5678–5684. DOI: `10.1021/jacs.6b02030`.
- **License:** CC0 1.0 Universal (public domain dedication) from COD, same official
  COD license statement and deed URLs as above.
- **Structure / selection:** `_chemical_formula_sum 'C24 H6 O18 Zn6'`, space group
  `R -3 c :H`, cell `a=b=22.9556` Å (source `22.9556(13)`), `c=15.883` Å (`15.883(2)`),
  angles `90, 90, 120`°. All 10 asymmetric-unit `_atom_site` rows have occupancy `1`;
  no atom rows dropped or edited.
- **Conversion:** identical minimal CIF 1.1 extraction as MOF-5 above, keeping all
  **36** explicit symmetry operations from the source file and standard uncertainties
  removed. ParseCIF expands 10 source sites to 360 base-cell atoms.
- **Output SHA-256:** `91f9edcbda9e31bc64a6811ca9e25602f86df6671f0c3ba0a28986dae674b61a`

---

## 2. Molecular-dynamics frames (2)

Both MD samples come from Materials Cloud Archive records whose machine-readable
metadata explicitly specifies `rights` = `cc-by-4.0` (Creative Commons Attribution
4.0 International, https://creativecommons.org/licenses/by/4.0/). No MD frames were
synthesized, interpolated, or inferred; each file is one real saved trajectory frame.

### `md-water-rvv10-frame10.extxyz` — liquid water rVV10 AIMD snapshot, 0-based frame 10

- **Repository / record:** Materials Cloud Archive, record `vactg-v2r97`, DOI
  `10.24435/materialscloud:2018.0023/v1` (published 2018-12-10). Database title:
  *Ab initio electronic structure of liquid water: Molecular dynamics snapshots*.
- **Authors:** Chen, Wei; Ambrosio, Francesco; Miceli, Giacomo; Pasquarello, Alfredo.
- **Original URLs:**
  - Record landing page: https://archive.materialscloud.org/records/vactg-v2r97
  - Exact downloaded file: https://archive.materialscloud.org/api/records/vactg-v2r97/files/water_cls.tar.gz/content
    (`water_cls.tar.gz`, 28,908 B, SHA-256 `d1919a55c86b05e1b26cf71b6b0b518eb57cef418bd9bb50060fd04f38c1179b`)
  - Inner trajectory: `cls/water_rvv10_cls_300K_b0.xyz` (95,180 B, 20 frames × 96 atoms,
    SHA-256 `eccbe7811e073e3eb6d977c5831d853c7973e9aed36224efae73168ed4fed35a`)
  - License metadata URL: `https://creativecommons.org/licenses/by/4.0/legalcode` (`rights[0].id = cc-by-4.0`)
  - Related publication (`related_identifiers`, `issupplementto`): DOI `10.1103/PhysRevLett.117.186401`,
    *Ab initio Electronic Structure of Liquid Water*, Physical Review Letters 117, 186401 (2016).
- **License:** CC BY 4.0 International.
- **Simulation and selected frame:**
  - Per `files_description.md` and `cls/README.md`: 32 water molecules in a periodic
    cubic box, generated at **300 K** by rVV10 DFT (`b = 8.9`) molecular dynamics with
    path-integral MD using **1 bead** (explicitly described by authors as classical water).
    Nominal interval between the 20 saved snapshots is **0.4 ps**.
  - Selected **0-based frame index 10** (11th frame) of `cls/water_rvv10_cls_300K_b0.xyz`.
    Its source comment is verbatim:
    `# CELL(abcABC):    9.81490     9.81490     9.81490    90.00000    90.00000    90.00000  Traj: positions{angstrom} Step:        6790  Bead:       0`
  - Exact source `Step` is **6790** (MD step counter as written by CP2K; `Bead: 0`).
    Note: source Steps for frames 0..19 are `2800, 3600, 390, 1190, 1990, 2790, 3590, 4390, 5190, 5990, 6790, 7590, 8390, 9190, 9990, 10790, 11590, 12390, 13190, 13990`
    (the file concatenates snapshots with non-monotonic Step numbering between frame 1 and 2;
    frame 10 sits in the monotonic 800-step-spaced segment of frames 2..19, and 800 steps
    correspond to the documented 0.4 ps snapshot spacing). Because of this restart/concatenation
    offset, no absolute physical time-since-t0 is claimed beyond the recorded `Step` field.
- **Conversion:** Cartesian coordinate tokens copied verbatim for all 96 rows; source
  CP2K `CELL(abcABC)` (`9.81490` Å cube, 90° angles) converted to ExtXYZ column-major
  `Lattice="9.81490 0 0 0 9.81490 0 0 0 9.81490"`, `Properties=species:S:1:pos:R:3`,
  `pbc="T T T"`. Source positions are unwrapped (some coordinates negative or > 9.8149 Å)
  and are kept unwrapped; ExtXYZ parser computes fractional coordinates from `Lattice`.
  Inferred bonds = 64 (32 water molecules × 2 O–H bonds under periodic minimum image).
- **Output SHA-256:** `a460c5495c983622f54211bb5bdcb8584cd97f1fefe688026829788ab09bb1ff`

### `md-tio2-water-frame100.xyz` — rutile TiO2(110)–water interface AIMD frame `i=100`

- **Repository / record:** Materials Cloud Archive, record `j4v22-z2c33`, DOI
  `10.24435/materialscloud:2019.0029/v1` (published 2019-06-02). Database title:
  *MD trajectories of semiconductor-water interfaces and relaxed atomic structures of
  semiconductor surfaces*.
- **Authors:** Guo, Zhendong; Ambrosio, Francesco; Chen, Wei; Gono, Patrick; Pasquarello, Alfredo.
- **Original URLs:**
  - Record landing page: https://archive.materialscloud.org/records/j4v22-z2c33
  - Exact source archive URL: https://archive.materialscloud.org/api/records/j4v22-z2c33/files/rutile_TiO2_H2O_trajectory_molecular.zip/content
    (`rutile_TiO2_H2O_trajectory_molecular.zip`, compressed size 191,060,593 B; inner single file
    `rutile_TiO2_H2O_trajectory_molecular.xyz` uncompressed size 571,584,330 B). Only the central
    directory and leading compressed blocks covering the first 191 frames were fetched over
    HTTP Range (`206 Partial Content`) and decompressed locally.
  - License metadata URL: `https://creativecommons.org/licenses/by/4.0/legalcode` (`rights[0].id = cc-by-4.0`)
  - Related publication (`related_identifiers`, `issupplementto`, also cited in record README):
    Guo/Ambrosio et al., DOI `10.1021/acs.chemmater.7b02619`, *Alignment of Redox Levels at
    Semiconductor–Water Interfaces*, Chemistry of Materials 30, 94–111 (2018 volume; online 2017-12-21).
- **License:** CC BY 4.0 International.
- **Simulation and selected frame:**
  - Per record description and README: **rutile TiO2–water interface with molecular adsorption
    mode of water**, ab initio MD with the **rVV10** functional at **350 K**. Record metadata
    does not give the rVV10 `b` parameter or MD step size in a frame-level field, so none is invented.
  - Inner XYZ trajectory frame with 0-based index **`i = 100`** (frame counter `i` in comment),
    source comment verbatim:
    ` i =      100, time =       48.000, E =     -8632.2704977506`
    (`i=0` has `time = 0.000` and `i=1` has `time = 0.480`, so saved frame spacing is 0.48 ps;
    `time` is the simulation time recorded in the source frame in ps).
- **Conversion:** none to coordinates — output is the **verbatim 482-line XYZ block**
  (atom-count line `480`, original comment line, and the 480 original atom lines) from the
  inner trajectory. The frame record itself contains no lattice parameters and no lattice
  was guessed or imported from elsewhere, so the file is plain XYZ with `periodic: false`
  (`Cell = nil`) and original Cartesian positions.
- **Output SHA-256:** `fc2be320ec28626faa8bdcfd420f119572cca64eae6a9d3661c733ba0c017f5a`

---

## 3. Protein samples (2)

Both come from the Protein Data Bank archive via RCSB PDB mmCIF files. PDB archive
data files are distributed under **CC0 1.0 Universal Public Domain Dedication** per
official wwPDB/RCSB policies:
- https://www.wwpdb.org/about/usage-policies
- https://www.rcsb.org/pages/usage-policy (also https://www.rcsb.org/pages/policies)
- https://creativecommons.org/publicdomain/zero/1.0/

Common conversion (identical rule for both proteins): parse the RCSB mmCIF block
using a CIF 1.1/2-style tokenizer in Python; keep `_atom_site` rows with
`pdbx_PDB_model_num == 1`, `group_PDB == ATOM` (protein polymer atoms; water/ion/other
`HETATM` rows excluded), and `label_alt_id` in {`.`, `A`}. Both entries have only model
1 and every selected polymer row has `label_alt_id == '.'`, so **no protein polymer
row and no alternate conformation was dropped**. Cartesian coordinates
(`_atom_site.Cartn_x/y/z` strings) are copied **verbatim** without transformation or
wrapping. Written as non-periodic ExtXYZ with `pbc="F F F"` and **no `Lattice`** so the
single protein model remains non-periodic and coordinates are not wrapped or expanded
by crystal symmetry; `resname` (`label_comp_id`), `resid` (`label_seq_id`), and `occ`
(`_atom_site.occupancy`) are retained as extra ExtXYZ columns (accepted and syntax-checked
by `ParseExtXYZ`). Verified against mmCIF source positions with max error `0.00` Å.

### `protein-lysozyme-1lyz.extxyz` — hen egg-white lysozyme

- **Database / structure:** PDB `1LYZ` (wwPDB / RCSB PDB), space group `P 43 21 2`,
  crystal cell `79.100 × 79.100 × 37.900` Å, angles `90`° (cell intentionally not attached;
  see conversion). Deposition citation: Diamond, R. (1974). *Real-space refinement of the
  structure of hen egg-white lysozyme.* J. Mol. Biol. 82, 371–391. DOI:
  `10.1016/0022-2836(74)90598-1`. Resolution 2.0 Å.
- **Original URLs:**
  - Entry page: https://www.rcsb.org/structure/1LYZ
  - Raw mmCIF: https://files.rcsb.org/download/1LYZ.cif
  - Raw mmCIF SHA-256: `7d4eeceaeee0adf6946dd07903907066c3923e103797caee2d40318a1af3cad6` (245,475 B)
- **License:** CC0 1.0 Universal (wwPDB PDB archive policy above).
- **Selection / counts:** source `_atom_site` has 1,102 rows, all model 1: 1,001 `ATOM`
  polymer rows (all `label_alt_id='.'`, occupancy `1.00`) and 101 `HETATM` (water) rows.
  Kept the 1,001 protein polymer rows; excluded only the 101 water `HETATM` rows.
  Output has 1,001 atoms, `periodic=false`, 0 file bonds, 1,025 distance-inferred bonds.
- **Output SHA-256:** `00990e9e1663cb45b33f34731433f2661fc3c8c964c45ea4df124e7ba9f6d86d`

### `protein-ubiquitin-1ubq.extxyz` — human ubiquitin

- **Database / structure:** PDB `1UBQ` (wwPDB / RCSB PDB), space group `P 21 21 21`,
  crystal cell `50.840 × 42.770 × 28.950` Å, angles `90`° (cell not attached in output).
  Deposition citation: Vijay-Kumar, S.; Bugg, C. E.; Cook, W. J. (1987). *Structure of
  ubiquitin refined at 1.8 A resolution.* J. Mol. Biol. 194, 531–544. DOI:
  `10.1016/0022-2836(87)90679-6`. Resolution 1.8 Å.
- **Original URLs:**
  - Entry page: https://www.rcsb.org/structure/1UBQ
  - Raw mmCIF: https://files.rcsb.org/download/1UBQ.cif
  - Raw mmCIF SHA-256: `056f98710cb2b36f633c45e41902a02eb446e82871da21ff2dd44f74a56ca0f6` (103,220 B)
- **License:** CC0 1.0 Universal (wwPDB PDB archive policy above).
- **Selection / counts:** source `_atom_site` has 660 rows, all model 1: 602 `ATOM`
  polymer rows (all `label_alt_id='.'`) and 58 `HETATM` (water) rows. Kept the 602 protein
  polymer rows with their exact positions and source occupancies (retained in the 7th
  `occ` ExtXYZ column): **574** atoms with `1.00`, **19** with `0.45`, **9** with `0.25`.
  No duplicate positions exist because only one `altloc='.'` row exists per atom;
  partial occupancies reflect disordered side-chain refinement in the source model.
  Note that `ParseExtXYZ` itself reports `OccupancyKnown=false` for all atoms. Output has
  602 atoms, `periodic=false`, 0 file bonds, 608 distance-inferred bonds.
- **Output SHA-256:** `4a5af6c197af74fa5deeb757bb60379a8d33b516cfc097e6d0deb4a06b8bf44e`

---

## 4. Complex metal–organic complexes (2)

Both are single-crystal structures from COD under **CC0 1.0** (same official COD
license statement and URLs as in section 1). Conversion is identical for both:
extract the **asymmetric-unit `_atom_site` rows only** (every row has source occupancy
1; no symmetry mates generated — source space-group symmetry operations are recorded
below for provenance but not applied), convert **unwrapped** source fractional
coordinates (`_atom_site_fract_*`, standard uncertainties removed from numeric strings)
to Cartesian Angstroms with the standard crystallographic cell matrix from `_cell_*`
(lengths/angles with uncertainties stripped), and write non-periodic ExtXYZ
(`Properties=species:S:1:pos:R:3:label:S:1 pbc="F F F"`, no `Lattice`). Using unwrapped
fractional coordinates preserves molecular connectivity across cell boundaries without
splitting the complex molecule. Coordinates are rounded to 8 decimal places (max
position difference vs. `chem.Lattice.FractionalToCartesian` ≤ `5e-9` Å, verified with Go).

### `complex-cobalamin-2313075.extxyz` — cobalamin Co complex with lattice water O

- **Database:** COD entry `2313075`
- **Original URLs:**
  - Entry card: https://www.crystallography.net/cod/2313075.html
  - Raw CIF: https://www.crystallography.net/cod/2313075.cif
  - Raw CIF SHA-256: `bd52a679e6054d643a015e1446cc6f490d1e7584799b0c39861199afb7d0c816` (173,066 B)
- **Authors / publication:** Sukumar, Narayanasami; Alpers, David H.; Sterbinsky, George E.;
  Sukumar, Sahana L. (2026). *Single-crystal X-ray and in crystallo XANES studies resolve
  cobalt coordination in cobalamin and rule out radiation-induced ligand loss in human
  intrinsic factor.* Acta Crystallographica Section D: Structural Biology, 82. DOI:
  `10.1107/S2059798326007539`.
- **License:** CC0 1.0 Universal (COD).
- **Structure / selection:** `_chemical_formula_moiety 'C63 Co N14 O14 P, 10(O)'`
  (`_chemical_formula_sum 'C63 Co N14 O24 P'`), space group `P 21 21 21` (4 symmetry
  operations in source; Z=4), cell `16.062 × 21.72 × 25.01` Å (source `16.062(16)`,
  `21.72(2)`, `25.01(3)`), angles `90`°. Source ASU `_atom_site` has 103 rows, all
  occupancy `1`, unique labels. All 103 rows are kept: **one cobalamin corrin molecule
  (Co center + nucleotide/phosphate group, 93 non-water-O atoms) plus the 10 source
  full-occupancy water oxygen sites**. **Important source limitation:** the deposited
  CIF models **no hydrogen atoms at all** (`_chemical_formula_moiety` has no H); this is
  faithful to the source model, not stripped by us. Output: 103 atoms, `periodic=false`,
  0 file bonds, 104 distance-inferred bonds.
- **Output SHA-256:** `b6229b5d53ff9c98ac7146a199086a4bae24064ea7b40bcecdb8a54a88a90b99`

### `complex-ni-porphyrin-1502956.extxyz` — Ni(II) bis-anthracene fused porphyrin

- **Database:** COD entry `1502956`
- **Original URLs:**
  - Entry card: https://www.crystallography.net/cod/1502956.html
  - Raw CIF: https://www.crystallography.net/cod/1502956.cif
  - Raw CIF SHA-256: `c76565107f1361bc38e513495557940d4d10ee0d6955d3929fa416bfd018523f` (46,139 B)
- **Authors / publication:** Davis, Nicola K. S.; Thompson, Amber L.; Anderson, Harry L.
  (2010). *Bis-anthracene fused porphyrins: synthesis, crystal structure, and near-IR
  absorption.* Organic Letters, 12, 2124–2127. DOI: `10.1021/ol100619p`.
- **License:** CC0 1.0 Universal (COD).
- **Structure / selection:** `_chemical_formula_moiety 'C112 H100 N4 Ni1 O4'`, space group
  `P 1 21 1` (2 symmetry operations in source; Z=2), cell `15.55 × 25.46 × 20.00` Å
  (source `15.55(6)`, `25.46(9)`, `20.00(8)`), angles `90, 112.81(3), 90`°. One ASU
  molecule comprises 221 atoms (112 C, 100 H, 4 N, 1 Ni, 4 O), all occupancy `1.0000`,
  all unique labels, full hydrogen model present. Output: 221 atoms, `periodic=false`,
  0 file bonds, 244 distance-inferred bonds.
- **Output SHA-256:** `a3c73801b12e019382d648721cfa2adc59edb0357efc38de8341a8417bd347ec`

---

## Verification performed (worktree `task/real-corpus`)

Environment: Linux amd64, Go `1.27.5` at `/usr/local/go/bin/go` (`go.mod` requires
`go 1.27.3`, `GOTOOLCHAIN=auto`).

1. **Parser + bond inference + viewer + scene compile + PNG smoke** (temporary Go harness
   importing `chem`, `viewer`, `internal/scene`, then deleted): for all 8 new files plus
   `water.xyz`, `chem.ParseCIF`/`ParseExtXYZ`/`ParseXYZ` with `chem.DefaultLimits()`
   succeeded; `chem.InferBonds` succeeded (counts in table); `internal/scene.Compile`
   with default params (and `[3]int{2,2,2}` for all periodic samples) succeeded within
   `DefaultMaxCellInstances` (10,000); `viewer.NewSession` + `session.FitCamera()` +
   `viewer.NewRenderer().Render` at **640×480** with `QualityFinal` succeeded, wrote valid
   PNGs, and produced non-blank images (10,741–77,981 non-background pixels; visually
   inspected via image reads: MOF-5 cubic pore/cluster lattice, UTSA-74 hexagonal pores,
   TiO2–water interface slab, folded lysozyme/ubiquitin chains, single complex molecules).
2. **Coordinate fidelity check:** complex ExtXYZ positions match
   `chem.Lattice.FractionalToCartesian` on source unwrapped fractional rows to ≤`5e-9` Å;
   protein ExtXYZ positions match source `_atom_site.Cartn_*` with `0.00` Å difference.
3. **Real CLI binary end-to-end:** built `cmd/gomolview` and ran `-input <file> -out <png>
   -width 640 -height 480 -summary -json` on all 8 new files and `water.xyz`; all exited 0
   and emitted valid PNGs and expected JSON summaries.
4. **CLI tests:** `TestRunCorpusSamplesPNG` added in `cmd/gomolview/cli_test.go` covers all
   8 new corpus files (320×240 PNG decode, atom count, periodicity). `crystalPath()` now
   points to `mof-mof5-1516287.cif` (424 base atoms; `-cells 2` = 3,392 instances < 10,000).
   All `cli_test.go` tests and all `cmd/gomolview` tests except unowned
   `TestRunP1SupercellPNG` pass (`-skip 'TestRunP1SupercellPNG'` -> ok). All `chem` tests
   except the two unowned tests below pass.
5. **AGENTS.md required checks:**
   - `go tool golangci-lint config verify` — **PASS**
   - `CGO_ENABLED=1 go tool golangci-lint run ./...` — **PASS** (`0 issues`)
   - `CGO_ENABLED=0 go build -tags=mygo_nowebview -mod=readonly ./...` — **PASS**
   - `CGO_ENABLED=1 go list -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./...` — **PASS** (empty output)
   - `CGO_ENABLED=0 go test ./...` — **FAILS ONLY in three unowned tests** that still
     hardcode the deleted toy CIF paths:
     - `chem`: `TestParseCIFCorpus` (`chem/cif_test.go:47,54,63`) opens the three deleted CIFs.
     - `chem`: `TestInferBondsTriclinicBeatsNaiveRound` (`chem/bonds_test.go:192`) opens
       `triclinic-p1.cif` and checks its specific Si–Si geometry (`~1.3084` Å).
     - `cmd/gomolview`: `TestRunP1SupercellPNG` (`cmd/gomolview/main_test.go:44`) opens
       `p1-simple-cubic.cif`.
     All other packages and tests pass (`go test ./chem -skip 'TestInferBondsTriclinicBeatsNaiveRound|TestParseCIFCorpus'`
     -> ok; `go test ./cmd/gomolview -skip 'TestRunP1SupercellPNG'` -> ok). These three files
     were outside the delegated write scope (`chem/cif_test.go`, `chem/bonds_test.go`,
     `cmd/gomolview/main_test.go`) and were intentionally not edited. Follow-up for the
     coordinating owner: move the three tiny synthetic fixtures from git history into
     `chem/testdata/` and point those two `chem` tests at them, and point
     `TestRunP1SupercellPNG` (or its `-cells` expectations) at `mof-mof5-1516287.cif`.

## Known limitations / unsupported items not worked around

- **PDB format remains unsupported** by parser and CLI. No PDB reader was added and no
  dependency was introduced; PDB/mmCIF sources were converted to CIF/ExtXYZ as allowed.
- **Inferred bonds are approximate.** With 0 file bonds in all samples, visualization
  connectivity depends on `InferBonds` radii/scale defaults and can miss long coordination
  bonds or link close nonbonded contacts (especially metal–ligand and protein cross-links).
- **CIF bonds/symmetry:** `_geom_bond_` provenance from COD was not preserved because
  source symmetry columns were incomplete for this parser; cleaned MOF CIFs exercise
  real symmetry expansion, cell lengths, and inferred periodic bonding.
- **Cobalamin H omission and solvent O:** `complex-cobalamin-2313075.extxyz` has no H and
  includes 10 lattice water O atoms exactly as deposited; other full-H complexes checked
  (e.g. COD `4100088`, `2103828`, `1501885`, `1501670`) had disordered partial-occupancy
  solvent sites, whereas `2313075` has no partial-occupancy sites at all.
- **ExtXYZ custom columns** (`label`, `resname`, `resid`, `occ`) are preserved textually
  and validated by `ParseExtXYZ`, but only `species` and `pos` populate `chem.Atom`.
