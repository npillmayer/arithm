package polyn

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

// These are the two pairs of aligned X coordinates of two boxes, followed by
// a shared left edge and its numeric position. All insertion orders must retain
// every equality, including when a previously dependent variable is constrained.
func TestLinkedCoordinatesAllInsertionOrders(t *testing.T) {
	for a := 0; a < 4; a++ {
		for b := 0; b < 4; b++ {
			for c := 0; c < 4; c++ {
				for d := 0; d < 4; d++ {
					if a == b || a == c || a == d || b == c || b == d || c == d {
						continue
					}
					order := []int{a, b, c, d}
					t.Run(fmt.Sprint(order), func(t *testing.T) {
						s := NewLinEqSolver()
						eqs := []Polynomial{
							NewConstantPolynomial(0).SetTerm(1, 1).SetTerm(2, -1),
							NewConstantPolynomial(0).SetTerm(3, 1).SetTerm(4, -1),
							NewConstantPolynomial(0).SetTerm(1, 1).SetTerm(3, -1),
							NewConstantPolynomial(-10).SetTerm(1, 1),
						}
						for _, i := range order {
							if _, err := s.AddEq(eqs[i]); err != nil {
								t.Fatal(err)
							}
						}
						for id := 1; id <= 4; id++ {
							if v, ok := s.Value(id); !ok || math.Abs(v-10) > 1e-6 {
								t.Errorf("x%d = %g (%t), want 10", id, v, ok)
							}
						}
					})
				}
			}
		}
	}
}

func TestDependentEquationContradiction(t *testing.T) {
	s := NewLinEqSolver()
	p, _ := New(0, X{I: 1, C: 1}, X{I: 2, C: -1})
	q, _ := New(1, X{I: 1, C: 1}, X{I: 2, C: -1})
	if _, err := s.AddEq(p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddEq(q); !errors.Is(err, ErrInconsistentEquation) {
		t.Fatalf("contradictory symbolic equalities accepted: %v", err)
	}
}
