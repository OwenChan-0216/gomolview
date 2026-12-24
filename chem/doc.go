// Package chem defines molecular and crystallographic domain models, bounded
// XYZ, extended XYZ, and CIF 1.1 subset parsers, lattice coordinate conversions,
// and explicit-preserving periodic bond inference. Parsers and bond derivation honor
// context.Context cancellation and resource limits and never panic on malformed
// input.
package chem
