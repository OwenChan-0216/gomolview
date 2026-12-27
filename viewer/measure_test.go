package viewer

import (
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/OwenChan-0216/gomolview/chem"
)

func occurrenceAt(id chem.BaseCellAtomID) chem.AtomOccurrence {
	return chem.AtomOccurrence{BaseCellAtom: id}
}

func newGeometrySession(t *testing.T, structure *chem.Structure) *Session {
	t.Helper()
	session, err := NewSession(structure, Camera{}, Style{})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestMeasureGeometryTable(t *testing.T) {
	waterCell, err := chem.NewLattice(8, 8, 8, 90, 90, 90)
	if err != nil {
		t.Fatal(err)
	}
	// Chain atoms 0,1,2,3 are built from idealized torsion coordinates below.
	// For torsion theta around b->c with b=(0,0,0), c=(1,0,0):
	// a=(0,1,0) and d=(1, cos(theta), sin(theta)) in screen axes where looking
	// along +x with up=+y has screen right=+z (right = cross(forward,up)=x cross y = z).
	// Then rotating b->a clockwise by theta moves it toward +z (3 o'clock).
	// Praxeolitic check for a=(0,1,0), d=(1,cos,sin): v=(0,1,0), w=(0,cos,sin),
	// cross(x,v)=(0,0,1), y=sin(theta) -> atan2(sin,cos)=theta.
	chainAt := func(thetaDeg float64) []chem.Atom {
		rad := thetaDeg * math.Pi / 180
		return []chem.Atom{
			{ID: 0, Element: 6, Position: chem.Vec3{0, 1, 0}},
			{ID: 1, Element: 6, Position: chem.Vec3{0, 0, 0}},
			{ID: 2, Element: 6, Position: chem.Vec3{1, 0, 0}},
			{ID: 3, Element: 6, Position: chem.Vec3{1, math.Cos(rad), math.Sin(rad)}},
		}
	}

	t.Run("distance", func(t *testing.T) {
		latSession := newGeometrySession(t, &chem.Structure{
			Cell: &waterCell,
			Atoms: []chem.Atom{
				{ID: 10, Position: chem.Vec3{0.5, 0.25, 0}},
				{ID: 11, Position: chem.Vec3{1.5, 0.25, 0}},
			},
		})
		plainSession := newWaterSession(t)
		cases := []struct {
			name    string
			session *Session
			a, b    chem.AtomOccurrence
			want    float64
			wantErr error
			anyErr  bool
		}{
			{
				name:    "water O-H without lattice",
				session: plainSession,
				a:       occurrenceAt(0),
				b:       occurrenceAt(1),
				want:    math.Hypot(0.75, 0.58),
			},
			{
				name:    "same occurrence is zero distance",
				session: plainSession,
				a:       occurrenceAt(0),
				b:       occurrenceAt(0),
				want:    0,
			},
			{
				name:    "lattice neighbor across boundary offset",
				session: latSession,
				a:       chem.AtomOccurrence{BaseCellAtom: 10, CellOffset: chem.CellOffset{0, 0, 0}},
				b:       chem.AtomOccurrence{BaseCellAtom: 11, CellOffset: chem.CellOffset{1, 0, 0}},
				want:    math.Hypot(8+1, 0), // (1.5+8) - 0.5 = 9 along x
			},
			{
				name:    "unknown first atom",
				session: plainSession,
				a:       occurrenceAt(99),
				b:       occurrenceAt(0),
				wantErr: ErrAtomNotFound,
			},
			{
				name:    "offset without lattice",
				session: plainSession,
				a:       occurrenceAt(0),
				b:       chem.AtomOccurrence{BaseCellAtom: 1, CellOffset: chem.CellOffset{0, 1, 0}},
				anyErr:  true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := tc.session.MeasureDistance(tc.a, tc.b)
				if tc.wantErr != nil {
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("error = %v, want %v", err, tc.wantErr)
					}
					return
				}
				if tc.anyErr {
					if err == nil {
						t.Fatal("expected error")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if math.IsNaN(got) || math.IsInf(got, 0) || !closeFloat(got, tc.want) {
					t.Fatalf("distance = %v, want %v", got, tc.want)
				}
			})
		}
	})

	t.Run("angle", func(t *testing.T) {
		// Water-like triangle: vertex b at origin, a and c placed for known angles.
		structure := &chem.Structure{
			Atoms: []chem.Atom{
				{ID: 0, Element: 1, Position: chem.Vec3{0.9572, 0, 0}}, // O-H ~0.9572
				{ID: 1, Element: 8, Position: chem.Vec3{0, 0, 0}},      // vertex O
				{ID: 2, Element: 1, Position: chem.Vec3{0.9572 * math.Cos(104.5*math.Pi/180), 0.9572 * math.Sin(104.5*math.Pi/180), 0}},
				{ID: 3, Element: 1, Position: chem.Vec3{0, 2, 0}},
				{ID: 4, Element: 1, Position: chem.Vec3{-3, 0, 0}},
			},
		}
		session := newGeometrySession(t, structure)
		cases := []struct {
			name    string
			a, b, c chem.AtomOccurrence
			want    float64
			wantErr error
			anyErr  bool
		}{
			{
				name: "water angle 104.5 degrees",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2),
				want: 104.5,
			},
			{
				name: "right angle 90 degrees",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(3),
				want: 90,
			},
			{
				name: "straight collinear angle 180 degrees",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(4),
				want: 180,
			},
			{
				name: "zero angle collinear same ray",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: chem.AtomOccurrence{BaseCellAtom: 0},
				want: 0,
			},
			{
				name: "vertex coincident with a is degenerate",
				a:    occurrenceAt(1), b: occurrenceAt(1), c: occurrenceAt(3),
				wantErr: ErrDegenerateGeometry,
			},
			{
				name: "vertex coincident with c is degenerate",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(1),
				wantErr: ErrDegenerateGeometry,
			},
			{
				name: "unknown vertex atom",
				a:    occurrenceAt(0), b: occurrenceAt(404), c: occurrenceAt(2),
				wantErr: ErrAtomNotFound,
			},
			{
				name: "unknown third atom",
				a:    occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(404),
				wantErr: ErrAtomNotFound,
			},
			{
				name: "nonzero offset without lattice",
				a:    chem.AtomOccurrence{BaseCellAtom: 0, CellOffset: chem.CellOffset{1, 0, 0}},
				b:    occurrenceAt(1), c: occurrenceAt(2),
				anyErr: true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				before := session.Snapshot()
				got, err := session.MeasureAngle(tc.a, tc.b, tc.c)
				if tc.wantErr != nil {
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("error = %v, want %v", err, tc.wantErr)
					}
					return
				}
				if tc.anyErr {
					if err == nil {
						t.Fatal("expected error")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-tc.want) > 1e-9 {
					t.Fatalf("angle = %v, want %v", got, tc.want)
				}
				after := session.Snapshot()
				if before.Revision != after.Revision {
					t.Fatal("MeasureAngle changed revision")
				}
			})
		}
	})

	t.Run("dihedral", func(t *testing.T) {
		newChainSession := func(theta float64) *Session {
			return newGeometrySession(t, &chem.Structure{Atoms: chainAt(theta)})
		}
		cases := []struct {
			name       string
			theta      float64 // geometry to construct
			a, b, c, d chem.AtomOccurrence
			want       float64
			wantAbs    bool // compare |angle| to want (for 180 wrap)
			wantErr    error
			anyErr     bool
		}{
			{name: "cis planar 0", theta: 0, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(3), want: 0},
			{name: "trans planar 180", theta: 180, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(3), want: 180, wantAbs: true},
			{name: "gauche plus 60", theta: 60, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(3), want: 60},
			{name: "gauche minus -60", theta: -60, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(3), want: -60},
			{name: "non-planar +123.4", theta: 123.4, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(3), want: 123.4},
			{name: "reversed chain invariant", theta: 60, a: occurrenceAt(3), b: occurrenceAt(2), c: occurrenceAt(1), d: occurrenceAt(0), want: 60},
			{
				name:  "coincident central b and c",
				theta: 60, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(1), d: occurrenceAt(3),
				wantErr: ErrDegenerateGeometry,
			},
			{
				name:  "unknown fourth atom",
				theta: 60, a: occurrenceAt(0), b: occurrenceAt(1), c: occurrenceAt(2), d: occurrenceAt(999),
				wantErr: ErrAtomNotFound,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				session := newChainSession(tc.theta)
				got, err := session.MeasureDihedral(tc.a, tc.b, tc.c, tc.d)
				if tc.wantErr != nil {
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("error = %v, want %v", err, tc.wantErr)
					}
					return
				}
				if tc.anyErr {
					if err == nil {
						t.Fatal("expected error")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if math.IsNaN(got) || math.IsInf(got, 0) {
					t.Fatalf("non-finite dihedral: %v", got)
				}
				compare := math.Abs(got)
				if !tc.wantAbs {
					compare = got
				}
				if math.Abs(compare-tc.want) > 1e-9 {
					t.Fatalf("dihedral = %v, want %v (abs=%v)", got, tc.want, tc.wantAbs)
				}
			})
		}

		// Collinearity and degenerate cases on explicit coordinates.
		degenSession := newGeometrySession(t, &chem.Structure{
			Atoms: []chem.Atom{
				{ID: 0, Position: chem.Vec3{-1, 0, 0}},
				{ID: 1, Position: chem.Vec3{0, 0, 0}},
				{ID: 2, Position: chem.Vec3{1, 0, 0}},
				{ID: 3, Position: chem.Vec3{2, 0, 0}},
				{ID: 4, Position: chem.Vec3{1, 1e-13, 0}}, // nearly collinear with axis b->c: sin ~ 1e-13 < 1e-12
			},
		})
		collinearCases := []struct {
			name       string
			a, b, c, d chem.AtomOccurrence
			wantErr    error
		}{
			{"collinear a-b-c", occurrenceAt(0), occurrenceAt(1), occurrenceAt(2), occurrenceAt(3), ErrDegenerateGeometry},
			{"folded collinear b-c-d", occurrenceAt(0), occurrenceAt(1), occurrenceAt(2), occurrenceAt(0), ErrDegenerateGeometry},
			{"nearly collinear a-b-c", occurrenceAt(4), occurrenceAt(1), occurrenceAt(2), occurrenceAt(3), ErrDegenerateGeometry},
		}
		for _, tc := range collinearCases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := degenSession.MeasureDihedral(tc.a, tc.b, tc.c, tc.d); !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
			})
		}
	})

	t.Run("periodic dihedral and angle", func(t *testing.T) {
		cell, err := chem.NewLattice(10, 11, 12, 75, 80, 85)
		if err != nil {
			t.Fatal(err)
		}
		atoms := chainAt(72)
		structure := &chem.Structure{
			Cell: &cell,
			Atoms: []chem.Atom{
				{ID: 10, Position: atoms[0].Position},
				{ID: 11, Position: atoms[1].Position},
				{ID: 12, Position: atoms[2].Position},
				{ID: 13, Position: atoms[3].Position},
			},
		}
		session := newGeometrySession(t, structure)
		offsets := []chem.CellOffset{
			{0, 0, 0},
			{1, -1, 0},
			{1, -2, 1},
			{-1, 0, 2},
		}
		baseOccs := []chem.AtomOccurrence{
			{BaseCellAtom: 10}, {BaseCellAtom: 11}, {BaseCellAtom: 12}, {BaseCellAtom: 13},
		}
		for i := range baseOccs {
			baseOccs[i].CellOffset = offsets[i]
		}
		pos := func(o chem.AtomOccurrence) chem.Vec3 {
			return shiftedPosition(t, &cell, atoms[o.BaseCellAtom-10].Position, o.CellOffset)
		}
		// Compute expected values directly from explicit translated coordinates.
		wantAngle, err := angleFromPositions(pos(baseOccs[0]), pos(baseOccs[1]), pos(baseOccs[2]))
		if err != nil {
			t.Fatal(err)
		}
		gotAngle, err := session.MeasureAngle(baseOccs[0], baseOccs[1], baseOccs[2])
		if err != nil || math.Abs(gotAngle-wantAngle) > 1e-9 {
			t.Fatalf("periodic angle = %v (err %v), want %v", gotAngle, err, wantAngle)
		}
		wantDihedral, err := dihedralFromPositions(pos(baseOccs[0]), pos(baseOccs[1]), pos(baseOccs[2]), pos(baseOccs[3]))
		if err != nil {
			t.Fatal(err)
		}
		gotDihedral, err := session.MeasureDihedral(baseOccs[0], baseOccs[1], baseOccs[2], baseOccs[3])
		if err != nil || math.Abs(gotDihedral-wantDihedral) > 1e-9 {
			t.Fatalf("periodic dihedral = %v (err %v), want %v", gotDihedral, err, wantDihedral)
		}

		// Unshifted image gives a different geometry.
		zeroOccs := []chem.AtomOccurrence{{BaseCellAtom: 10}, {BaseCellAtom: 11}, {BaseCellAtom: 12}, {BaseCellAtom: 13}}
		unshifted, err := session.MeasureDihedral(zeroOccs[0], zeroOccs[1], zeroOccs[2], zeroOccs[3])
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(unshifted-gotDihedral) < 1e-6 {
			t.Fatalf("periodic offsets did not affect dihedral: %v vs %v", gotDihedral, unshifted)
		}

		// Common lattice translation of all four occurrences is a rigid motion.
		shift := chem.CellOffset{-3, 2, 5}
		for i := range baseOccs {
			baseOccs[i].CellOffset = addOffset(baseOccs[i].CellOffset, shift)
		}
		shiftedDihedral, err := session.MeasureDihedral(baseOccs[0], baseOccs[1], baseOccs[2], baseOccs[3])
		if err != nil || math.Abs(shiftedDihedral-gotDihedral) > 1e-9 {
			t.Fatalf("dihedral changed under common shift: %v -> %v (err %v)", gotDihedral, shiftedDihedral, err)
		}
	})
}

func TestMeasureNonFiniteAndVeryLargePositionsNeverReturnNaNOrInf(t *testing.T) {
	cases := []struct {
		name string
		pos  [4]chem.Vec3
	}{
		{
			name: "NaN position",
			pos:  [4]chem.Vec3{{math.NaN(), 0, 0}, {0, 0, 0}, {1, 0, 0}, {1, 1, 1}},
		},
		{
			name: "Inf position",
			pos:  [4]chem.Vec3{{math.Inf(1), 0, 0}, {0, 0, 0}, {1, 0, 0}, {1, 1, 1}},
		},
		{
			name: "huge finite coordinates overflow difference to Inf",
			pos:  [4]chem.Vec3{{-math.MaxFloat64, 0, 0}, {math.MaxFloat64, 0, 0}, {0, 1, 0}, {0, 0, 1}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			structure := &chem.Structure{
				Atoms: []chem.Atom{
					{ID: 0, Position: tc.pos[0]},
					{ID: 1, Position: tc.pos[1]},
					{ID: 2, Position: tc.pos[2]},
					{ID: 3, Position: tc.pos[3]},
				},
			}
			// Build session directly so scene compilation does not reject NaN bounds.
			session := &Session{structure: structure}
			angle, errAngle := session.MeasureAngle(occurrenceAt(0), occurrenceAt(1), occurrenceAt(2))
			if math.IsNaN(angle) || math.IsInf(angle, 0) {
				t.Fatalf("angle returned non-finite value %v", angle)
			}
			if errAngle == nil {
				t.Fatal("expected angle error for non-finite geometry")
			}
			dihedral, errDihedral := session.MeasureDihedral(occurrenceAt(0), occurrenceAt(1), occurrenceAt(2), occurrenceAt(3))
			if math.IsNaN(dihedral) || math.IsInf(dihedral, 0) {
				t.Fatalf("dihedral returned non-finite value %v", dihedral)
			}
			if errDihedral == nil {
				t.Fatal("expected dihedral error for non-finite geometry")
			}
		})
	}
}

func TestSelectionMeasurementKindAndOrder(t *testing.T) {
	cases := []struct {
		count int
		want  SelectionMeasurementKind
	}{
		{0, SelectionMeasurementNone},
		{1, SelectionMeasurementNone},
		{2, SelectionMeasurementDistance},
		{3, SelectionMeasurementAngle},
		{4, SelectionMeasurementDihedral},
		{5, SelectionMeasurementNone},
	}
	for _, tc := range cases {
		sel := Selection{Atoms: make([]chem.AtomOccurrence, tc.count)}
		if got := sel.MeasurementKind(); got != tc.want {
			t.Fatalf("len %d: kind = %v, want %v", tc.count, got, tc.want)
		}
	}

	// Document Selection.Atoms insertion order vs Active behavior with SelectionAdd.
	structure := &chem.Structure{Atoms: []chem.Atom{
		{ID: 0, Position: chem.Vec3{0, 0, 0}},
		{ID: 1, Position: chem.Vec3{1, 0, 0}},
		{ID: 2, Position: chem.Vec3{0, 1, 0}},
		{ID: 3, Position: chem.Vec3{0, 0, 1}},
	}}
	session := newGeometrySession(t, structure)
	if err := session.SelectAtoms(SelectionAdd, []chem.AtomOccurrence{occurrenceAt(0), occurrenceAt(1), occurrenceAt(2), occurrenceAt(3)}); err != nil {
		t.Fatal(err)
	}
	// Re-adding atom 0 keeps it first in Atoms while Active moves to atom 0.
	if err := session.SelectAtoms(SelectionAdd, []chem.AtomOccurrence{occurrenceAt(0)}); err != nil {
		t.Fatal(err)
	}
	sel := session.Snapshot().Selection
	if sel.Atoms[0] != occurrenceAt(0) || sel.Active != occurrenceAt(0) || sel.MeasurementKind() != SelectionMeasurementDihedral {
		t.Fatalf("unexpected selection order/active: %+v", sel)
	}
	// Trailing 4 of 5 are a-b-c-d = 1,2,3,0; angle for trailing 3 of 4 uses Atoms[1] as vertex.
	if _, err := session.MeasureAngle(sel.Atoms[0], sel.Atoms[1], sel.Atoms[2]); err != nil {
		t.Fatal(err)
	}
}

func TestMeasurementConcurrentReadsAndSelectionUpdates(t *testing.T) {
	session, _ := newCrystalSession(t)
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				a := chem.AtomOccurrence{BaseCellAtom: 7, CellOffset: chem.CellOffset{int32(id % 2), 0, 0}}
				b := occurrenceAt(9)
				c := occurrenceAt(12)
				if _, err := session.MeasureDistance(a, b); err != nil {
					t.Errorf("distance: %v", err)
					return
				}
				angle, err := session.MeasureAngle(a, b, c)
				if err != nil || math.IsNaN(angle) || math.IsInf(angle, 0) {
					t.Errorf("angle: %v err=%v", angle, err)
					return
				}
				dihedral, err := session.MeasureDihedral(a, b, c, chem.AtomOccurrence{BaseCellAtom: 7, CellOffset: chem.CellOffset{0, 1, 0}})
				if err != nil || math.IsNaN(dihedral) || math.IsInf(dihedral, 0) {
					t.Errorf("dihedral: %v err=%v", dihedral, err)
					return
				}
				if i%10 == 0 {
					_ = session.SelectAtoms(SelectionToggle, []chem.AtomOccurrence{b})
				}
			}
		}(worker)
	}
	wg.Wait()
}

func angleFromPositions(pa, pb, pc chem.Vec3) (float64, error) {
	ux, uy, uz := pa[0]-pb[0], pa[1]-pb[1], pa[2]-pb[2]
	vx, vy, vz := pc[0]-pb[0], pc[1]-pb[1], pc[2]-pb[2]
	nu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	nv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if nu == 0 || nv == 0 {
		return 0, ErrDegenerateGeometry
	}
	c := (ux*vx + uy*vy + uz*vz) / (nu * nv)
	return math.Acos(math.Max(-1, math.Min(1, c))) * 180 / math.Pi, nil
}

func dihedralFromPositions(p0, p1, p2, p3 chem.Vec3) (float64, error) {
	b0 := [3]float64{p0[0] - p1[0], p0[1] - p1[1], p0[2] - p1[2]}
	b1 := [3]float64{p2[0] - p1[0], p2[1] - p1[1], p2[2] - p1[2]}
	b2 := [3]float64{p3[0] - p2[0], p3[1] - p2[1], p3[2] - p2[2]}
	n1 := math.Sqrt(b1[0]*b1[0] + b1[1]*b1[1] + b1[2]*b1[2])
	if n1 == 0 {
		return 0, ErrDegenerateGeometry
	}
	u := [3]float64{b1[0] / n1, b1[1] / n1, b1[2] / n1}
	d0 := b0[0]*u[0] + b0[1]*u[1] + b0[2]*u[2]
	d2 := b2[0]*u[0] + b2[1]*u[1] + b2[2]*u[2]
	v := [3]float64{b0[0] - d0*u[0], b0[1] - d0*u[1], b0[2] - d0*u[2]}
	w := [3]float64{b2[0] - d2*u[0], b2[1] - d2*u[1], b2[2] - d2*u[2]}
	x := v[0]*w[0] + v[1]*w[1] + v[2]*w[2]
	cx := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	y := cx[0]*w[0] + cx[1]*w[1] + cx[2]*w[2]
	return math.Atan2(y, x) * 180 / math.Pi, nil
}
