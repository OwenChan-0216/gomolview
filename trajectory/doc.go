// Package trajectory parses and converts gomolview.trajectory/v1 JSON Lines
// streams and derives immutable chem.Structure snapshots from them. It is pure
// Go and does not depend on viewer or MyGo.
package trajectory

// SchemaV1 is the v1 trajectory JSONL schema identifier.
const SchemaV1 = "gomolview.trajectory/v1"

// Vibration mode kinds defined by the v1 protocol.
const (
	// KindVibration identifies an ordinary vibrational normal mode.
	KindVibration = "vibration"
	// KindRigid identifies a projected translational or rotational rigid mode.
	KindRigid = "rigid"
)
