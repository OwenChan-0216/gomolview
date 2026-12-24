package chem

// DiagnosticKind classifies a non-fatal structure diagnostic produced by
// parsing or structure preparation.
type DiagnosticKind string

const (
	// DiagnosticSymmetrySource records where symmetry operations came from,
	// including an assumed space-group setting fallback or implicit P1 identity.
	DiagnosticSymmetrySource DiagnosticKind = "symmetry_source"
	// DiagnosticSpecialPosition records deduplicated special-position
	// multiplicity or near-coincident images outside the merge tolerance.
	DiagnosticSpecialPosition DiagnosticKind = "special_position"
	// DiagnosticSiteOverlap records distinct source sites whose expanded
	// positions nearly coincide in the same base cell.
	DiagnosticSiteOverlap DiagnosticKind = "site_overlap"
	// DiagnosticDataBlock records multi-block CIF selection choices.
	DiagnosticDataBlock DiagnosticKind = "data_block"
	// DiagnosticMainConformer records deterministic main-conformer selection
	// and the removal of alternative-conformer or ghost atoms and dangling bonds.
	DiagnosticMainConformer DiagnosticKind = "main_conformer"
)

// Diagnostic is a non-fatal observation about assumptions or geometry in a
// derived Structure. Line and Column are 1-based source coordinates when known
// and zero otherwise.
type Diagnostic struct {
	Kind    DiagnosticKind
	Message string
	Line    int
	Column  int
}
