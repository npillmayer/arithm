package polyn

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sync"
	"testing"

	"github.com/npillmayer/arithm"
)

func evaluationVariables(t *testing.T, s *LinEqSolver, n int) []Expr {
	t.Helper()
	first, err := s.ReserveVariables(n)
	if err != nil {
		t.Fatal(err)
	}
	variables := make([]Expr, n)
	for i := range variables {
		variables[i] = s.Variable(first + i)
	}
	return variables
}

func evaluationEqualities(t *testing.T, s *LinEqSolver, pairs ...[2]Expr) {
	t.Helper()
	if err := s.AddEqualities(pairs...); err != nil {
		t.Fatal(err)
	}
}

func TestEvaluateDeterminedExpressions(t *testing.T) {
	s := NewLinEqSolver()
	v := evaluationVariables(t, s, 4)
	x, y, z, w := v[0], v[1], v[2], v[3]
	evaluationEqualities(t, s, [2]Expr{x, y.Plus(55)},
		[2]Expr{z, y.Times(2).Plus(7)}, [2]Expr{w, Const(3)})
	for _, tc := range []struct {
		name  string
		e     Expr
		value float64
		known bool
	}{
		{"difference", x.Subtract(y), 55, true},
		{"weighted cancellation", z.Subtract(x.Times(2)), -103, true},
		{"mixed numeric and dependent", x.Subtract(y).Add(w), 58, true},
		{"zero", x.Subtract(x), 0, true},
		{"bound zero", x.Times(0), 0, true},
		{"constant", Const(4), 4, true},
		{"constant is not rounded", Const(1.123456789), 1.123456789, true},
		{"small resulting constant", Const(2.00000004).Subtract(Const(2)), 0.00000004, true},
		{"solved", w, 3, true},
		{"free", y, 0, false},
		{"dependent", x, 0, false},
		{"partial constant is not returned", x.Subtract(y).Add(z), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, known, err := tc.e.Evaluate()
			if err != nil || known != tc.known || math.Abs(got-tc.value) > 1e-12 {
				t.Fatalf("Evaluate = %g, %t, %v; want %g, %t", got, known, err, tc.value, tc.known)
			}
			if simple, ok := tc.e.Value(); simple != got || ok != known {
				t.Fatalf("Value disagrees: %g, %t", simple, ok)
			}
		})
	}
	for id := 1; id <= 3; id++ {
		if _, known := s.Value(id); known {
			t.Fatalf("evaluation assigned variable %d", id)
		}
	}
	// The same expression observes later equations without caching a result.
	evaluationEqualities(t, s, [2]Expr{y, Const(5)})
	if got, known, err := x.Evaluate(); got != 60 || !known || err != nil {
		t.Fatalf("incremental result: %g, %t, %v", got, known, err)
	}
}

func TestEvaluateTransitiveRelationshipsInDifferentOrders(t *testing.T) {
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			s := NewLinEqSolver()
			v := evaluationVariables(t, s, 4)
			eqs := [][2]Expr{{v[0], v[1].Plus(55)}, {v[1], v[2].Plus(12)}, {v[2], v[3].Plus(8)}}
			for _, i := range order {
				evaluationEqualities(t, s, eqs[i])
			}
			if got, known, err := v[0].Subtract(v[3]).Evaluate(); got != 75 || !known || err != nil {
				t.Fatalf("difference: %g, %t, %v", got, known, err)
			}
			for _, e := range v {
				if got, known, err := e.Evaluate(); got != 0 || known || err != nil {
					t.Fatalf("individual coordinate: %g, %t, %v", got, known, err)
				}
			}
		})
	}
}

func TestEvaluateResidualTolerance(t *testing.T) {
	s := NewLinEqSolver()
	v := evaluationVariables(t, s, 2)
	evaluationEqualities(t, s, [2]Expr{v[0], v[1].Plus(55)})
	for _, factor := range []float64{0.5, 2} {
		e := v[0].Subtract(v[1].Times(1 + factor*arithm.Epsilon))
		got, known, err := e.Evaluate()
		want := 0.0
		if factor < 1 {
			want = 55
		}
		if err != nil || known != (factor < 1) || got != want {
			t.Fatalf("residual factor %g: %g, %t, %v", factor, got, known, err)
		}
	}
}

func TestEvaluateFreeCoefficientOverflow(t *testing.T) {
	s := NewLinEqSolver()
	v := evaluationVariables(t, s, 3)
	evaluationEqualities(t, s, [2]Expr{v[0], v[2]}, [2]Expr{v[1], v[2]})
	e := v[0].Times(math.MaxFloat64).Add(v[1].Times(math.MaxFloat64))
	if got, known, err := e.Evaluate(); got != 0 || known || !errors.Is(err, ErrNonFinite) {
		t.Fatalf("overflow of a residual coefficient: %g, %t, %v", got, known, err)
	}
}

func TestEvaluateErrors(t *testing.T) {
	s := NewLinEqSolver()
	v := evaluationVariables(t, s, 3)
	foreign := evaluationVariables(t, NewLinEqSolver(), 1)[0]
	evaluationEqualities(t, s, [2]Expr{v[1], Const(2)}, [2]Expr{v[2], v[0].Plus(4)})
	marker := errors.New("adapter error")
	for _, tc := range []struct {
		name string
		e    Expr
		err  error
	}{
		{"zero expression", Expr{}, ErrInvalidExpression},
		{"carried error", InvalidExpr(marker), marker},
		{"NaN", Const(math.NaN()), ErrNonFinite},
		{"infinity", Const(math.Inf(1)), ErrNonFinite},
		{"invalid ID", s.Variable(4), ErrInvalidVariableID},
		{"nil solver", (*LinEqSolver)(nil).Variable(1), ErrNilSolver},
		{"uninitialized solver", new(LinEqSolver).Variable(1), ErrInvalidSolver},
		{"mixed solvers", v[0].Add(foreign), ErrDifferentSolvers},
		{"mixed bound zeros", v[0].Times(0).Add(foreign.Times(0)), ErrDifferentSolvers},
		{"product overflow after free term", v[0].Add(v[1].Times(math.MaxFloat64)), ErrNonFinite},
		{"sum overflow", v[1].Times(math.MaxFloat64 / 2).Plus(math.MaxFloat64), ErrNonFinite},
		{"dependency constant overflow", v[0].Times(math.MaxFloat64), ErrNonFinite},
		// Invalid internal associations must fail even after cancellation.
		{"invalid bound constant", Expr{solver: new(LinEqSolver), poly: NewConstantPolynomial(0)}, ErrInvalidSolver},
		{"unbound variable", Expr{poly: NewConstantPolynomial(0).SetTerm(1, 1)}, ErrNilSolver},
		{"out of range zero term", Expr{solver: s, poly: NewConstantPolynomial(0).SetTerm(4, 0)}, ErrInvalidVariableID},
		{"negative ID", Expr{solver: s, poly: NewConstantPolynomial(0).SetTerm(-1, 1)}, ErrInvalidVariableID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, known, err := tc.e.Evaluate(); got != 0 || known || !errors.Is(err, tc.err) {
				t.Fatalf("Evaluate = %g, %t, %v; want %v", got, known, err, tc.err)
			}
			if got, known := tc.e.Value(); got != 0 || known {
				t.Fatalf("Value = %g, %t", got, known)
			}
		})
	}
}

func TestEvaluateChecksStoredRows(t *testing.T) {
	for _, tc := range []struct {
		name   string
		row    Polynomial
		solved bool
		err    error
	}{
		{"uninitialized row", Polynomial{}, false, ErrInvalidSolver},
		{"nonfinite constant", NewConstantPolynomial(math.Inf(1)), false, ErrNonFinite},
		{"nonfinite coefficient", NewConstantPolynomial(0).SetTerm(1, math.NaN()), false, ErrNonFinite},
		{"cyclic row", NewConstantPolynomial(0).SetTerm(2, 1), false, ErrInvalidSolver},
		{"out of range dependency", NewConstantPolynomial(0).SetTerm(3, 1), false, ErrInvalidVariableID},
		{"nonconstant solved row", NewConstantPolynomial(0).SetTerm(1, 1), true, ErrInvalidSolver},
		{"solved nonfinite", NewConstantPolynomial(math.Inf(1)), true, ErrNonFinite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewLinEqSolver()
			v := evaluationVariables(t, s, 2)
			if tc.solved {
				s.solved[2] = tc.row
			} else {
				s.dependents[2] = tc.row
			}
			// The first term is free; it must not hide an error in the second.
			if got, known, err := v[0].Add(v[1]).Evaluate(); got != 0 || known || !errors.Is(err, tc.err) {
				t.Fatalf("Evaluate = %g, %t, %v; want %v", got, known, err, tc.err)
			}
		})
	}
}

type evaluationNoCallbacks struct{}

func (evaluationNoCallbacks) GetVariableName(int) string     { panic("query requested a name") }
func (evaluationNoCallbacks) SetVariableSolved(int, float64) { panic("query solved a variable") }
func (evaluationNoCallbacks) IsCapsule(int) bool             { panic("query harvested a capsule") }

func TestEvaluateReadOnlyAndConcurrent(t *testing.T) {
	s := NewLinEqSolver()
	v := evaluationVariables(t, s, 3)
	evaluationEqualities(t, s, [2]Expr{v[0], v[1].Plus(55)}, [2]Expr{v[2], Const(2)})
	s.SetVariableResolver(evaluationNoCallbacks{})
	before := *s
	before.dependents, before.solved = cloneEquations(s.dependents), cloneEquations(s.solved)
	known := v[0].Subtract(v[1])
	unknown := v[0].Add(v[1])
	overflow := v[2].Times(math.MaxFloat64)
	polyBefore := known.poly.CopyPolynomial()
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			for range 20 {
				if got, ok, err := known.Evaluate(); got != 55 || !ok || err != nil {
					t.Errorf("known = %g, %t, %v", got, ok, err)
				}
				if got, ok, err := unknown.Evaluate(); got != 0 || ok || err != nil {
					t.Errorf("unknown = %g, %t, %v", got, ok, err)
				}
				if _, _, err := overflow.Evaluate(); !errors.Is(err, ErrNonFinite) {
					t.Errorf("overflow = %v", err)
				}
			}
		})
	}
	wg.Wait()
	if !reflect.DeepEqual(before, *s) || !reflect.DeepEqual(polyBefore, known.poly) {
		t.Fatal("evaluation changed source state or expression")
	}
}

func TestEvaluateReboundExpression(t *testing.T) {
	base := NewLinEqSolver()
	v := evaluationVariables(t, base, 2)
	difference := v[1].Subtract(v[0])
	trial, err := base.Clone()
	if err != nil {
		t.Fatal(err)
	}
	rebound, err := difference.Rebind(trial)
	if err != nil {
		t.Fatal(err)
	}
	evaluationEqualities(t, trial, [2]Expr{rebound, Const(55)})
	if got, known, err := rebound.Evaluate(); got != 55 || !known || err != nil {
		t.Fatalf("trial = %g, %t, %v", got, known, err)
	}
	if got, known, err := difference.Evaluate(); got != 0 || known || err != nil {
		t.Fatalf("base = %g, %t, %v", got, known, err)
	}
	if _, _, err := rebound.Subtract(difference).Evaluate(); !errors.Is(err, ErrDifferentSolvers) {
		t.Fatal(err)
	}
}
