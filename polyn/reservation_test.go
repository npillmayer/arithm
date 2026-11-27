package polyn

import (
	"errors"
	"testing"
)

type reservationResolver struct{ calls int }

func (r *reservationResolver) GetVariableName(int) string     { r.calls++; return "variable" }
func (r *reservationResolver) SetVariableSolved(int, float64) { r.calls++ }
func (r *reservationResolver) IsCapsule(int) bool             { r.calls++; return true }

func TestReservationUsesSolverNamespaceWithoutSolving(t *testing.T) {
	s := NewLinEqSolver()
	if _, err := s.AddEq(NewConstantPolynomial(-7).SetTerm(30, 1)); err != nil {
		t.Fatal(err)
	}
	r := &reservationResolver{}
	s.SetVariableResolver(r)
	first, err := s.ReserveVariables(2)
	if err != nil || first != 31 || s.NextVariableID() != 33 {
		t.Fatalf("reservation = %d, %v; next = %d", first, err, s.NextVariableID())
	}
	if r.calls != 0 || len(s.dependents) != 0 || len(s.solved) != 1 {
		t.Fatal("reservation changed equations or invoked the resolver")
	}
	if v, known := s.Value(30); !known || v != 7 {
		t.Fatal("reservation harvested an existing capsule")
	}
	for _, id := range []int{31, 32} {
		if _, known := s.Value(id); known {
			t.Fatalf("reservation solved ID %d", id)
		}
	}
	s.SetVariableResolver(nil)
	// Failed raw submissions also advance the shared high-water mark.
	if _, err := s.AddEq(NewConstantPolynomial(1).SetTerm(50, 0)); !errors.Is(err, ErrInconsistentEquation) {
		t.Fatal(err)
	}
	if id, err := s.ReserveVariables(1); err != nil || id != 51 {
		t.Fatalf("reservation after raw equation = %d, %v", id, err)
	}
	if NewLinEqSolver().NextVariableID() != 1 {
		t.Fatal("reservation leaked to another solver")
	}
}

func TestReservationFailureAndExhaustion(t *testing.T) {
	s := NewLinEqSolver()
	for _, n := range []int{0, -1, -int(^uint(0) >> 1)} {
		if id, err := s.ReserveVariables(n); id != 0 || !errors.Is(err, ErrInvalidVariableCount) || s.NextVariableID() != 1 {
			t.Fatalf("invalid reservation %d: %d, %v", n, id, err)
		}
	}
	maxID := int(^uint(0) >> 1)
	if id, err := s.ReserveVariables(maxID - 1); err != nil || id != 1 {
		t.Fatalf("large reservation = %d, %v", id, err)
	}
	if _, err := NewPoint(s); !errors.Is(err, ErrVariableIDsExhausted) || s.NextVariableID() != maxID {
		t.Fatalf("failed point reservation changed state: %v", err)
	}
	if id, err := s.ReserveVariables(1); err != nil || id != maxID || s.NextVariableID() != 0 {
		t.Fatalf("final ID = %d, %v", id, err)
	}
	if id, err := s.ReserveVariables(1); id != 0 || !errors.Is(err, ErrVariableIDsExhausted) || s.NextVariableID() != 0 {
		t.Fatalf("exhausted reservation = %d, %v", id, err)
	}
	// A point may use exactly the final two IDs without overflowing.
	s = NewLinEqSolver()
	if _, err := s.ReserveVariables(maxID - 2); err != nil {
		t.Fatal(err)
	}
	p, err := NewPoint(s)
	if err != nil || s.NextVariableID() != 0 {
		t.Fatalf("last point: %v", err)
	}
	if err := p.Constrain().X(Const(1)).Y(Const(2)).Err(); err != nil {
		t.Fatal(err)
	}
}

func TestNewExpressionAPIsRejectInvalidSolvers(t *testing.T) {
	for _, tc := range []struct {
		s    *LinEqSolver
		want error
	}{
		{nil, ErrNilSolver}, {new(LinEqSolver), ErrInvalidSolver},
	} {
		if _, err := tc.s.ReserveVariables(2); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if _, err := NewPoint(tc.s); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if err := tc.s.AddEqualities([2]Expr{Const(0), Const(0)}); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
		if err := NewLinEqSolver().AddEqualities([2]Expr{tc.s.Variable(1), Const(0)}); !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
}
