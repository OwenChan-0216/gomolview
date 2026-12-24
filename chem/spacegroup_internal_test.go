package chem

import (
	"bufio"
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

var expectedStandardOrders = [231]int{
	0,
	1, 2, 2, 2, 4, 2, 2, 4, 4, 4, 4, 8, 4, 4, 8,
	4, 4, 4, 4, 8, 8, 16, 8, 8, 4, 4, 4, 4, 4, 4,
	4, 4, 4, 4, 8, 8, 8, 8, 8, 8, 8, 16, 16, 8, 8,
	8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8,
	8, 8, 16, 16, 16, 16, 16, 16, 32, 32, 16, 16, 16, 16, 4,
	4, 4, 4, 8, 8, 4, 8, 8, 8, 8, 8, 16, 16, 8, 8,
	8, 8, 8, 8, 8, 8, 16, 16, 8, 8, 8, 8, 8, 8, 8,
	8, 16, 16, 16, 16, 8, 8, 8, 8, 8, 8, 8, 8, 16, 16,
	16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16,
	16, 16, 16, 32, 32, 32, 32, 3, 3, 3, 9, 6, 18, 6, 6,
	6, 6, 6, 6, 18, 6, 6, 6, 6, 18, 18, 12, 12, 12, 12,
	36, 36, 6, 6, 6, 6, 6, 6, 6, 12, 12, 12, 12, 12, 12,
	12, 12, 12, 12, 12, 12, 12, 12, 12, 12, 24, 24, 24, 24, 12,
	48, 24, 12, 24, 24, 24, 96, 96, 48, 24, 48, 24, 24, 96, 96,
	48, 24, 24, 48, 24, 96, 48, 24, 96, 48, 48, 48, 48, 48, 192,
	192, 192, 192, 96, 96,
}

func TestStandardSpaceGroupTablesCompleteAndClosed(t *testing.T) {
	if len(standardSpaceGroups) != 230 {
		t.Fatalf("len(standardSpaceGroups) = %d, want 230", len(standardSpaceGroups))
	}
	if len(spaceGroupIndex.byHall) != 230 {
		t.Fatalf("unique standard Hall symbols = %d, want 230", len(spaceGroupIndex.byHall))
	}
	for key := range spaceGroupIndex.nonStandardByHall {
		if _, overlap := spaceGroupIndex.byHall[key]; overlap {
			t.Fatalf("non-standard Hall symbol %q overlaps a standard setting", key)
		}
	}

	seenHall := make(map[int]bool, 230)
	for i := range standardSpaceGroups {
		rec := &standardSpaceGroups[i]
		it := i + 1
		if rec.itNumber != it {
			t.Fatalf("record %d has IT number %d", i, rec.itNumber)
		}
		if seenHall[rec.hallNumber] {
			t.Fatalf("duplicate Hall number %d", rec.hallNumber)
		}
		seenHall[rec.hallNumber] = true
		if spaceGroupIndex.byIT[it] != rec {
			t.Fatalf("byIT lookup mismatch for IT %d", it)
		}
		if got := spaceGroupIndex.byHM[normalizeSpaceGroupHMSymbol(rec.shortHM)]; got != rec {
			t.Fatalf("short HM %q did not resolve to IT %d", rec.shortHM, it)
		}
		if got := spaceGroupIndex.byHM[normalizeSpaceGroupHMSymbol(rec.fullHM)]; got != rec {
			t.Fatalf("full HM %q did not resolve to IT %d", rec.fullHM, it)
		}
		if got := spaceGroupIndex.byHall[rec.hallSymbol]; got != rec {
			t.Fatalf("Hall symbol %q did not resolve to IT %d", rec.hallSymbol, it)
		}

		exprs := strings.Split(rec.ops, ";")
		wantOrder := expectedStandardOrders[it]
		if len(exprs) != wantOrder {
			t.Fatalf("IT %d (%s): got %d ops, want order %d", it, rec.shortHM, len(exprs), wantOrder)
		}
		ops := make([]symOp, len(exprs))
		keySet := make(map[[12]int]bool, len(exprs))
		for j, expr := range exprs {
			op, err := parseSymmetryOperation(expr, 1, 1)
			if err != nil {
				t.Fatalf("IT %d op %d %q parse failed: %v", it, j, expr, err)
			}
			if math.Abs(math.Abs(op.det())-1) > 1e-9 {
				t.Fatalf("IT %d op %d determinant %g, want +-1", it, j, op.det())
			}
			ops[j] = op
			keySet[opKey24(op)] = true
		}
		id := identitySymOp()
		if opKey24(ops[0]) != opKey24(id) {
			t.Fatalf("IT %d first op is not identity", it)
		}
		// Verify full group closure for every pair of operations.
		for a := range ops {
			for b := range ops {
				prod := composeSymOps(ops[a], ops[b])
				if !keySet[opKey24(prod)] {
					t.Fatalf("IT %d (%s) group not closed: op %d composed with op %d missing", it, rec.shortHM, a, b)
				}
			}
		}
	}
}

func composeSymOps(a, b symOp) symOp {
	var out symOp
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			out.m[i][j] = a.m[i][0]*b.m[0][j] + a.m[i][1]*b.m[1][j] + a.m[i][2]*b.m[2][j]
		}
		out.t[i] = a.t[i] + a.m[i][0]*b.t[0] + a.m[i][1]*b.t[1] + a.m[i][2]*b.t[2]
	}
	return out
}

func opKey24(op symOp) [12]int {
	var key [12]int
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			key[3*i+j] = int(math.Round(op.m[i][j]))
		}
		t := op.t[i] - math.Floor(op.t[i])
		v := int(math.Round(t*24)) % 24
		key[9+i] = v
	}
	return key
}

func TestParseCIFLoopCrossBlockRetainedBudget(t *testing.T) {
	lim, err := resolveLimits(Limits{})
	if err != nil {
		t.Fatal(err)
	}
	lex := newCIFLexer(context.Background(), bufio.NewReader(strings.NewReader("_atom_site_label _atom_site_fract_x\nC1 0.1\nC2 0.2\n")))
	p := &cifStreamParser{lex: lex, retainedValues: maxRetainedLoopValues - 2}
	_, err = parseCIFLoop(context.Background(), p, cifToken{kind: cifTokenLoop, line: 1, col: 1}, map[string]int{}, lim)
	var le *LimitError
	if !errors.As(err, &le) {
		t.Fatalf("expected cross-block retained-values LimitError, got %v", err)
	}
	if p.retainedValues > maxRetainedLoopValues {
		t.Fatalf("retainedValues counter exceeded budget: %d", p.retainedValues)
	}
}
