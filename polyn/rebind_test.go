package polyn

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/npillmayer/arithm"
)

func TestRebindDirectCloneRestrictions(t *testing.T) {
	base := NewLinEqSolver()
	p := cloneTestPoint(t, base)
	child, sibling := cloneForTest(t, base), cloneForTest(t, base)
	cp, err := p.Rebind(child)
	if err != nil {
		t.Fatal(err)
	}
	grandchild := cloneForTest(t, child)
	unrelated := NewLinEqSolver()
	cloneTestPoint(t, unrelated) // The same numeric IDs do not establish identity.
	for _, tc := range []struct {
		name   string
		point  Point
		target *LinEqSolver
		want   error
	}{
		{"same", p, base, nil},
		{"direct", p, child, nil},
		{"unrelated", p, unrelated, ErrDifferentSolvers},
		{"sibling", cp, sibling, ErrDifferentSolvers},
		{"ancestor", cp, base, ErrDifferentSolvers},
		{"indirect", p, grandchild, ErrDifferentSolvers},
		{"next generation", cp, grandchild, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := tc.point.X.Plus(2).Rebind(tc.target)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expression: %v, want %v", err, tc.want)
			}
			q, err := tc.point.Rebind(tc.target)
			if !errors.Is(err, tc.want) {
				t.Fatalf("point: %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if !reflect.DeepEqual(e, Expr{}) || !reflect.DeepEqual(q, Point{}) {
					t.Fatal("failed rebind returned a nonzero handle")
				}
			} else {
				if e.solver != tc.target || q.X.solver != tc.target || q.Y.solver != tc.target {
					t.Fatal("handle still refers to source")
				}
				// Rebinding does not permit mixing original and cloned handles.
				if tc.point.X.solver != tc.target {
					if err := e.Add(tc.point.X).validate(); !errors.Is(err, ErrDifferentSolvers) {
						t.Fatalf("cross-solver arithmetic accepted: %v", err)
					}
				}
			}
			if tc.target.NextVariableID() != 3 || len(tc.target.solved) != 0 || len(tc.target.dependents) != 0 {
				t.Fatal("rebinding changed target state")
			}
		})
	}
}

func TestRebindPreservesExpressionsRatherThanSourceValues(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	cloneTestEqual(t, s, [2]Expr{p.Y, Const(3)})
	c := cloneForTest(t, s)
	// Construct the handle after cloning, and even after solving its source.
	cloneTestEqual(t, s, [2]Expr{p.X, Const(100)})
	expression := p.X.Times(2).Add(p.Y).Plus(5)
	bound, err := expression.Rebind(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, known := bound.Value(); known {
		t.Fatal("rebind substituted a later source value")
	}
	cloneTestEqual(t, c, [2]Expr{c.Variable(1), Const(4)})
	if v, known := bound.Value(); !known || v != 16 {
		t.Fatalf("cloned expression = %g, %t", v, known)
	}
	if v, known := expression.Value(); !known || v != 208 {
		t.Fatalf("original expression changed = %g, %t", v, known)
	}
	derived, err := p.Shifted(arithm.P(1, 2)).Rebind(c)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := derived.Geometry(); err != nil || v != arithm.P(5, 5) {
		t.Fatalf("derived point = %v, %v", v, err)
	}
}

func TestRebindSnapshotBoundaryDespiteMatchingLaterIDs(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	c := cloneForTest(t, s)
	late, independent := cloneTestPoint(t, s), cloneTestPoint(t, c)
	if err := independent.Constrain().At(arithm.P(88, 99)).Err(); err != nil {
		t.Fatal(err)
	}
	for _, expression := range []Expr{late.X, late.Y, p.X.Add(late.Y)} {
		got, err := expression.Rebind(c)
		if !errors.Is(err, ErrVariableNotInClone) || !reflect.DeepEqual(got, Expr{}) {
			t.Fatalf("late expression: %+v, %v", got, err)
		}
	}
	// A failure in Y must not return the successfully rebound X coordinate.
	for _, point := range []Point{late, {X: p.X, Y: late.Y}} {
		got, err := point.Rebind(c)
		if !errors.Is(err, ErrVariableNotInClone) || !reflect.DeepEqual(got, Point{}) {
			t.Fatalf("late point: %+v, %v", got, err)
		}
	}
	if _, err := s.Variable(1).Rebind(c); err != nil {
		t.Fatal("later handle to an included ID rejected", err)
	}
	if v, err := independent.Geometry(); err != nil || v != arithm.P(88, 99) {
		t.Fatal("failed rebind altered target variables", v, err)
	}
	if c.NextVariableID() != 5 || s.NextVariableID() != 5 {
		t.Fatal("failed rebind changed allocations")
	}
}

func TestRebindValidationAndConstants(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	c := cloneForTest(t, s)
	other := NewLinEqSolver()
	q := cloneTestPoint(t, other)
	cause := errors.New("source validation failed")
	for _, tc := range []struct {
		name string
		e    Expr
		want error
	}{
		{"zero", Expr{}, ErrInvalidExpression},
		{"carried", InvalidExpr(fmt.Errorf("adapter: %w", cause)), cause},
		{"nonfinite", Const(math.Inf(1)), ErrNonFinite},
		{"mixed", p.X.Add(q.X), ErrDifferentSolvers},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.e.Rebind(c)
			if !errors.Is(err, tc.want) || !reflect.DeepEqual(got, Expr{}) {
				t.Fatalf("expression failure: %+v, %v", got, err)
			}
		})
	}
	for _, tc := range []struct {
		p    Point
		want error
	}{
		{Point{}, ErrInvalidPoint},
		{Point{X: Const(1)}, ErrInvalidPoint},
		{Point{X: p.X, Y: q.Y}, ErrDifferentSolvers},
		{Point{X: Const(1), Y: InvalidExpr(cause)}, cause},
	} {
		got, err := tc.p.Rebind(c)
		if !errors.Is(err, tc.want) || !reflect.DeepEqual(got, Point{}) {
			t.Fatalf("point failure: %+v, %v", got, err)
		}
	}
	constant := Point{X: Const(7), Y: Const(9)}
	for _, tc := range []struct {
		target *LinEqSolver
		want   error
	}{{nil, ErrNilSolver}, {new(LinEqSolver), ErrInvalidSolver}} {
		for _, e := range []Expr{p.X, Const(7)} {
			got, err := e.Rebind(tc.target)
			if !errors.Is(err, tc.want) || !reflect.DeepEqual(got, Expr{}) {
				t.Fatalf("invalid expression target: %+v, %v", got, err)
			}
		}
		for _, p := range []Point{p, constant} {
			got, err := p.Rebind(tc.target)
			if !errors.Is(err, tc.want) || !reflect.DeepEqual(got, Point{}) {
				t.Fatalf("invalid point target: %+v, %v", got, err)
			}
		}
	}
	bound, err := constant.Rebind(other)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := bound.Geometry(); err != nil || v != arithm.P(7, 9) {
		t.Fatal(v, err)
	}
	if !errors.Is(bound.Constrain().Err(), ErrUnboundPoint) {
		t.Fatal("rebinding bound a constant point to its target")
	}
	if bound.X.solver != nil || bound.Y.solver != nil {
		t.Fatal("constant coordinates lost independence")
	}
	mixed, err := (Point{X: p.X, Y: Const(9)}).Rebind(c)
	if err != nil || mixed.X.solver != c || mixed.Y.solver != nil {
		t.Fatalf("mixed constant/variable point: %+v, %v", mixed, err)
	}
	for _, zero := range []Expr{p.X.Times(0), p.X.Subtract(p.X)} {
		if _, err := zero.Rebind(other); !errors.Is(err, ErrDifferentSolvers) {
			t.Fatal("cancellation discarded source identity", err)
		}
		rebound, err := zero.Rebind(c)
		if err != nil || rebound.solver != c {
			t.Fatal("bound zero did not rebind", err)
		}
	}
}
