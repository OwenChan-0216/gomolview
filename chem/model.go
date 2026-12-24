package chem

// ModelEpoch identifies one loaded structure generation. Asynchronous results
// from an older epoch must not be applied to the current session.
type ModelEpoch uint64

// SourceSiteID identifies an atom site in the source file before symmetry expansion.
type SourceSiteID uint32

// BaseCellAtomID identifies an atom in the complete base cell after symmetry
// expansion and special-position deduplication.
type BaseCellAtomID uint32

// BondID identifies a bond template in the complete base cell.
type BondID uint32

// SymmetryOperationID identifies the source symmetry operation used to derive
// an atom. Zero means that no symmetry operation was applied.
type SymmetryOperationID uint32

// Vec3 is a three-dimensional vector in Cartesian Angstroms.
type Vec3 [3]float64

// Fractional is a dimensionless position expressed in lattice coordinates.
type Fractional [3]float64

// CellOffset is an integer lattice translation. For a periodic bond, From is
// in cell zero and To is in the cell identified by Shift.
type CellOffset [3]int32

// AtomOccurrence identifies one displayed periodic instance of a base-cell atom.
type AtomOccurrence struct {
	BaseCellAtom BaseCellAtomID
	CellOffset   CellOffset
}

// Lattice contains the three Cartesian lattice vectors in Angstroms.
// Fractional coordinates f map to Cartesian coordinates as f[0]*A + f[1]*B + f[2]*C.
// Periodic controls translations independently for each lattice direction.
type Lattice struct {
	A        Vec3
	B        Vec3
	C        Vec3
	Periodic [3]bool
}

// Element is an atomic number. ElementUnknown identifies an unknown or pseudo atom.
type Element uint8

const (
	// ElementUnknown identifies an unknown or pseudo atom.
	ElementUnknown Element = iota
)

// Atom is an atom in the complete base cell. Position is always present in
// Cartesian Angstroms. Fractional is valid only when HasFractional is true.
// Occupancy is in [0, 1] when OccupancyKnown is true.
type Atom struct {
	ID                BaseCellAtomID
	SourceSite        SourceSiteID
	SymmetryOperation SymmetryOperationID
	Element           Element
	Label             string
	Position          Vec3
	Fractional        Fractional
	HasFractional     bool
	Occupancy         float64
	OccupancyKnown    bool
	AlternateLocation string
	DisorderGroup     string
}

// BondKind describes the chemical or display role of a connection.
type BondKind uint8

const (
	// BondKindUnspecified leaves the connection role unspecified.
	BondKindUnspecified BondKind = iota
	// BondKindCovalent identifies a covalent or covalent-like connection.
	BondKindCovalent
	// BondKindCoordination identifies a coordination connection.
	BondKindCoordination
	// BondKindHydrogen identifies a hydrogen bond or related noncovalent contact.
	BondKindHydrogen
	// BondKindQuery identifies a query or otherwise ambiguous connection.
	BondKindQuery
)

// BondSource records how a connection was obtained.
type BondSource uint8

const (
	// BondSourceUnspecified leaves the connection origin unspecified.
	BondSourceUnspecified BondSource = iota
	// BondSourceFile identifies a connection explicitly provided by the input file.
	BondSourceFile
	// BondSourceInferred identifies a connection inferred by a configurable rule.
	BondSourceInferred
	// BondSourceManual identifies a connection explicitly created by a user or agent.
	BondSourceManual
)

// PeriodicBond is a bond template in the base-cell quotient graph. Different
// Shift values represent different bonds even when From and To are equal.
// A zero Shift self-bond is invalid; a nonzero Shift self-bond is valid.
// Order is meaningful only when OrderKnown is true.
type PeriodicBond struct {
	ID         BondID
	From       BaseCellAtomID
	To         BaseCellAtomID
	Shift      CellOffset
	Kind       BondKind
	Source     BondSource
	Order      float32
	OrderKnown bool
}

// Structure is the source of truth for one loaded model. A nil Lattice means
// that the structure has no crystallographic cell. Diagnostics records non-fatal
// assumptions and geometry findings from derivation. Treat Structure and its
// slices as immutable after parsing or construction.
type Structure struct {
	Epoch       ModelEpoch
	Atoms       []Atom
	Bonds       []PeriodicBond
	Cell        *Lattice
	Diagnostics []Diagnostic
}

// Limits bounds work and allocation when parsing or deriving structures.
// Limits are checked before the corresponding allocation or expansion.
// A zero field selects the consumer's documented default; negative values are invalid.
type Limits struct {
	MaxBytes              int64
	MaxAtoms              int
	MaxBonds              int
	MaxSymmetryOperations int
	MaxCellInstances      int
}
