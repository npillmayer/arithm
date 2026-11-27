package boxeq_test

import (
	"errors"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func TestPointBoxInterleavedAllocationAndRelationships(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, err := polyn.NewPoint(s)
	if err != nil {
		t.Fatal(err)
	}
	b := newBox(t, s)
	q, err := polyn.NewPoint(s)
	if err != nil {
		t.Fatal(err)
	}
	if s.NextVariableID() != 13 {
		t.Fatalf("next ID = %d, want 13", s.NextVariableID())
	}
	// Aliases allow assignment in both directions without conversion.
	var corner polyn.Point = b.Point(2)
	var compatible boxeq.Point = p
	var scalar polyn.Expr = b.Left()
	var back boxeq.Expr = q.X
	if err := compatible.Constrain().Equal(corner.Shifted(arithm.P(0, 5))).Err(); err != nil {
		t.Fatal(err)
	}
	if err := q.Constrain().X(scalar.Plus(7)).Y(p.Y.Plus(3)).Err(); err != nil {
		t.Fatal(err)
	}
	requireNoError(t, b.Constrain().Equal(back, b.Left().Plus(7)))
	if _, err := p.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
		t.Fatal(err)
	}
	// Constrain one corner through the new point API, the size through the old API.
	if err := b.Point(0).Constrain().At(arithm.P(10, 20)).Err(); err != nil {
		t.Fatal(err)
	}
	requireNoError(t, b.Constrain().Size(30, 40))
	checkRect(t, b, 10, 20, 30, 40)
	for _, tc := range []struct {
		p    polyn.Point
		want arithm.Pair
	}{
		{p, arithm.P(10, 65)}, {q, arithm.P(17, 68)}, {corner, arithm.P(10, 60)},
	} {
		if got, err := tc.p.Geometry(); err != nil || got != tc.want {
			t.Fatalf("point = %v, %v; want %v", got, err, tc.want)
		}
	}
	if s.NextVariableID() != 13 {
		t.Fatal("corner access or constraints allocated IDs")
	}
	for id, want := range map[int]float64{1: 10, 2: 65, 3: 10, 4: 20, 11: 17, 12: 68} {
		if v, known := s.Value(id); !known || v != want {
			t.Fatalf("ID %d: %g (%t)", id, v, known)
		}
	}
}

func TestSharedPointBoxErrorCompatibility(t *testing.T) {
	if boxeq.ErrInvalidExpression != polyn.ErrInvalidExpression ||
		boxeq.ErrDifferentSolvers != polyn.ErrDifferentSolvers || boxeq.ErrNonFinite != polyn.ErrNonFinite {
		t.Fatal("shared error aliases differ")
	}
	b := newBox(t, polyn.NewLinEqSolver())
	if err := b.Constrain().Left(boxeq.Expr{}).Err(); err != boxeq.ErrInvalidExpression {
		t.Fatalf("validation sentinel identity changed: %v", err)
	}
	for _, corner := range []boxeq.Point{b.Point(-1), b.Point(4)} {
		if _, err := corner.Geometry(); !errors.Is(err, boxeq.ErrInvalidPoint) || errors.Is(err, polyn.ErrInvalidPoint) {
			t.Fatal(err)
		}
		if err := corner.Constrain().At(0).Err(); !errors.Is(err, boxeq.ErrInvalidPoint) {
			t.Fatal(err)
		}
		rejected := b.Constrain().Left(corner.X)
		if !errors.Is(rejected.Err(), boxeq.ErrInvalidPoint) {
			t.Fatal(rejected.Err())
		}
	}
	var missing *boxeq.Box
	if err := missing.Point(0).Constrain().At(0).Err(); !errors.Is(err, boxeq.ErrInvalidBox) {
		t.Fatal(err)
	}
	foreign, err := polyn.NewPoint(polyn.NewLinEqSolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Point(0).Constrain().Equal(foreign.Scaled(0)).Err(); !errors.Is(err, boxeq.ErrDifferentSolvers) {
		t.Fatal(err)
	}
	if err := b.Constrain().Left(foreign.X.Times(0)).Err(); !errors.Is(err, polyn.ErrDifferentSolvers) {
		t.Fatal(err)
	}
	requireNoError(t, b.Constrain().At(0, 0).Size(3, 4))
	checkRect(t, b, 0, 0, 3, 4)
}
