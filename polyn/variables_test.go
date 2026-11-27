package polyn

import (
	"errors"
	"testing"

	"github.com/npillmayer/arithm"
)

func TestVariableIDsObservedBeforeSimplification(t *testing.T) {
	s := NewLinEqSolver()
	if s.NextVariableID() != 1 || s.NextVariableID() != 1 {
		t.Fatal("query must not reserve IDs")
	}
	p := NewConstantPolynomial(0).SetTerm(40, arithm.Epsilon/2).SetTerm(-100, 0)
	if _, err := s.AddEq(p); err != nil {
		t.Fatal(err)
	}
	if s.NextVariableID() != 41 {
		t.Fatal("normalization must not hide the highest input ID")
	}
	q, _ := New(-7, X{I: 3, C: 1})
	if _, err := s.AddEq(q); err != nil {
		t.Fatal(err)
	}
	if s.NextVariableID() != 41 || NewLinEqSolver().NextVariableID() != 1 {
		t.Fatal("index tracking must be monotonic and solver-local")
	}
}

func TestVariableIDsFromFailedSubmissions(t *testing.T) {
	s := NewLinEqSolver()
	p := NewConstantPolynomial(1).SetTerm(25, 0)
	if _, err := s.AddEq(p); !errors.Is(err, ErrInconsistentEquation) {
		t.Fatalf("expected contradiction, got %v", err)
	}
	if s.NextVariableID() != 26 {
		t.Fatal("failed equation must consume observed IDs")
	}
	late, _ := New(-5, X{I: 90, C: 1})
	if _, err := s.AddEqs([]Polynomial{NewConstantPolynomial(1), late}); !errors.Is(err, ErrInconsistentEquation) {
		t.Fatalf("expected batch contradiction, got %v", err)
	}
	if s.NextVariableID() != 91 {
		t.Fatal("batch must observe IDs after the failing equation")
	}
	if _, ok := s.Value(90); ok {
		t.Fatal("observing an ID must not solve its equation")
	}
	if _, err := s.AddEqs(nil); !errors.Is(err, ErrEmptyEquationList) || s.NextVariableID() != 91 {
		t.Fatal("empty batch changed allocation or error behavior")
	}
}

func TestVariableLookupAndCapsuleCleanup(t *testing.T) {
	s := NewLinEqSolver()
	r := newCapsuleResolver(80)
	s.SetVariableResolver(r)
	for _, id := range []int{-1, 0, 1, 80} {
		if _, ok := s.Value(id); ok {
			t.Fatalf("unexpected solution for %d", id)
		}
	}
	zero, _ := New(0, X{I: 1, C: 1})
	capsule, _ := New(-42, X{I: 80, C: 1})
	if _, err := s.AddEqs([]Polynomial{zero, capsule}); err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Value(1); !ok || v != 0 {
		t.Fatalf("solved zero missing: %g, %t", v, ok)
	}
	if _, ok := s.Value(80); ok {
		t.Fatal("harvested capsule should no longer be available")
	}
	if r.solved[80] != 42 || s.NextVariableID() != 81 {
		t.Fatal("callback or high-water tracking lost during cleanup")
	}
}

func TestNextVariableIDExhaustion(t *testing.T) {
	s := NewLinEqSolver()
	maxID := int(^uint(0) >> 1)
	p := NewConstantPolynomial(0).SetTerm(maxID, 0)
	if _, err := s.AddEq(p); err != nil {
		t.Fatal(err)
	}
	if s.NextVariableID() != 0 {
		t.Fatal("exhausted ID range must return zero rather than overflow")
	}
}
