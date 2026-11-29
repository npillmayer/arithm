package polyn

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/npillmayer/arithm"
)

func cloneForTest(t *testing.T, s *LinEqSolver) *LinEqSolver {
	t.Helper()
	c, err := s.Clone()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cloneTestPoint(t *testing.T, s *LinEqSolver) Point {
	t.Helper()
	p, err := NewPoint(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func cloneTestEqual(t *testing.T, s *LinEqSolver, pairs ...[2]Expr) {
	t.Helper()
	if err := s.AddEqualities(pairs...); err != nil {
		t.Fatal(err)
	}
}

func TestClonePreservesStateAndOwnsStorage(t *testing.T) {
	s := NewLinEqSolver()
	p, q := cloneTestPoint(t, s), cloneTestPoint(t, s)
	cloneTestEqual(t, s, [2]Expr{p.X.Add(p.Y), Const(10)}, [2]Expr{q.X, Const(7)})
	// Include IDs seen only in raw, zero-coefficient terms.
	if _, err := s.AddEq(NewConstantPolynomial(0).SetTerm(40, 0)); err != nil {
		t.Fatal(err)
	}
	c := cloneForTest(t, s)
	if !reflect.DeepEqual(s.dependents, c.dependents) || !reflect.DeepEqual(s.solved, c.solved) {
		t.Fatal("clone changed the mathematical state")
	}
	if c.NextVariableID() != 41 {
		t.Fatalf("next clone ID = %d", c.NextVariableID())
	}
	for _, id := range []int{1, 2, 4, 40} {
		if _, known := c.Value(id); known {
			t.Fatalf("cloning solved free variable %d", id)
		}
	}
	// Mutating stored polynomials exercises the deep-copy requirement even
	// when a later solving operation would replace an entire equation map.
	for id, p := range c.dependents {
		before := s.dependents[id].GetConstantValue()
		p.SetTerm(0, before+99)
		if s.dependents[id].GetConstantValue() != before {
			t.Fatal("dependent coefficient map shared with source")
		}
		delete(c.dependents, id)
		if _, ok := s.dependents[id]; !ok {
			t.Fatal("dependent equation map shared with source")
		}
	}
	c.solved[3].SetTerm(0, 99)
	if v, known := s.Value(3); !known || v != 7 {
		t.Fatal("solved polynomial shared with source")
	}
	delete(c.solved, 3)
	if _, known := s.Value(3); !known {
		t.Fatal("solved map shared with source")
	}
	if first, err := c.ReserveVariables(2); err != nil || first != 41 || s.NextVariableID() != 41 {
		t.Fatalf("clone reservation changed source: %d, %v", first, err)
	}
	if first, err := s.ReserveVariables(1); err != nil || first != 41 || c.NextVariableID() != 43 {
		t.Fatalf("source reservation changed clone: %d, %v", first, err)
	}
}

func TestCloneIncrementalBranches(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	cloneTestEqual(t, s, [2]Expr{p.X.Add(p.Y), Const(10)})
	var results []Point
	for _, y := range []float64{4, 7} {
		c := cloneForTest(t, s)
		cp, err := p.Rebind(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := cp.Constrain().Y(Const(y)).Err(); err != nil {
			t.Fatal(err)
		}
		g, err := cp.Geometry()
		if err != nil || g != arithm.P(10-y, y) {
			t.Fatalf("trial y=%g: %v, %v", y, g, err)
		}
		results = append(results, cp)
	}
	if _, err := p.Geometry(); !errors.Is(err, ErrIncompletePoint) {
		t.Fatal("clones resolved source point", err)
	}
	if err := p.Constrain().Y(Const(2)).Err(); err != nil {
		t.Fatal(err)
	}
	for i, want := range []arithm.Pair{arithm.P(6, 4), arithm.P(3, 7)} {
		if got, err := results[i].Geometry(); err != nil || got != want {
			t.Fatalf("source mutation changed trial: %v, %v", got, err)
		}
	}
	// A fully solved clone preserves values too.
	c := cloneForTest(t, s)
	cp, err := p.Rebind(c)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cp.Geometry(); err != nil || got != arithm.P(8, 2) {
		t.Fatalf("fully solved clone: %v, %v", got, err)
	}
}

type cloneResolver struct {
	calls   int
	solved  map[int]float64
	capsule bool
}

func (r *cloneResolver) GetVariableName(int) string { r.calls++; return "variable" }
func (r *cloneResolver) IsCapsule(int) bool         { r.calls++; return r.capsule }
func (r *cloneResolver) SetVariableSolved(id int, v float64) {
	r.calls++
	r.solved[id] = v
}

func TestCloneDoesNotInvokeOrInheritResolver(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	cloneTestEqual(t, s, [2]Expr{p.X, Const(7)})
	r := &cloneResolver{solved: make(map[int]float64), capsule: true}
	s.SetVariableResolver(r)
	c := cloneForTest(t, s)
	if r.calls != 0 || c.varresolver != nil {
		t.Fatal("clone invoked or inherited resolver")
	}
	cloneTestEqual(t, c, [2]Expr{c.Variable(2), Const(9)})
	if r.calls != 0 {
		t.Fatal("trial notified source resolver")
	}
	for _, solver := range []*LinEqSolver{s, c} {
		if v, known := solver.Value(1); !known || v != 7 {
			t.Fatal("cloning harvested an existing capsule")
		}
	}
	r2 := &cloneResolver{solved: make(map[int]float64)}
	c.SetVariableResolver(r2)
	if r2.calls != 0 {
		t.Fatal("installing resolver replayed known values")
	}
	q := cloneTestPoint(t, c)
	cloneTestEqual(t, c, [2]Expr{q.X, Const(11)})
	if len(r2.solved) != 1 || r2.solved[3] != 11 {
		t.Fatalf("new resolver notifications: %v", r2.solved)
	}
}

func TestCloneInvalidEmptyAndExhaustedSolvers(t *testing.T) {
	for _, tc := range []struct {
		s    *LinEqSolver
		want error
	}{{nil, ErrNilSolver}, {new(LinEqSolver), ErrInvalidSolver}} {
		if c, err := tc.s.Clone(); c != nil || !errors.Is(err, tc.want) {
			t.Fatalf("invalid clone: %v, %v", c, err)
		}
	}
	s := NewLinEqSolver()
	c := cloneForTest(t, s)
	if c.NextVariableID() != 1 {
		t.Fatal("empty clone allocated variables")
	}
	maxID := int(^uint(0) >> 1)
	if _, err := s.ReserveVariables(maxID); err != nil {
		t.Fatal(err)
	}
	c = cloneForTest(t, s)
	if c.NextVariableID() != 0 {
		t.Fatal("clone lost ID exhaustion")
	}
	if _, err := s.Variable(maxID).Rebind(c); err != nil {
		t.Fatal("last reserved ID not included", err)
	}
	if _, err := c.ReserveVariables(1); !errors.Is(err, ErrVariableIDsExhausted) {
		t.Fatal(err)
	}
}

func TestCloneAfterFailedSubmissionPreservesAcceptedState(t *testing.T) {
	s := NewLinEqSolver()
	p := cloneTestPoint(t, s)
	c := p.Constrain().X(Const(7)).X(Const(8))
	if !errors.Is(c.Err(), ErrInconsistentEquation) {
		t.Fatal(c.Err())
	}
	clone := cloneForTest(t, s)
	cp, err := p.Rebind(clone)
	if err != nil {
		t.Fatal(err)
	}
	if err := cp.Constrain().Y(Const(3)).Err(); err != nil {
		t.Fatal("chain error leaked to clone", err)
	}
	if got, err := cp.Geometry(); err != nil || got != arithm.P(7, 3) {
		t.Fatalf("accepted prefix missing: %v, %v", got, err)
	}
}

func TestCloneConcurrentIndependentTrials(t *testing.T) {
	base := NewLinEqSolver()
	p, q := cloneTestPoint(t, base), cloneTestPoint(t, base)
	cloneTestEqual(t, base, [2]Expr{p.X.Add(p.Y), Const(100)}, [2]Expr{q.X, Const(7)})
	const workers = 32
	errs := make(chan error, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := func() error {
				trial, err := base.Clone()
				if err != nil {
					return err
				}
				cp, err := p.Rebind(trial)
				if err != nil {
					return err
				}
				if err := cp.Constrain().Y(Const(float64(i))).Err(); err != nil {
					return err
				}
				if g, err := cp.Geometry(); err != nil || g != arithm.P(100-float64(i), float64(i)) {
					return fmt.Errorf("trial geometry %v: %v", g, err)
				}
				if id, err := trial.ReserveVariables(i + 1); err != nil || id != 5 {
					return fmt.Errorf("trial allocation %d: %v", id, err)
				}
				if v, known := trial.Value(3); !known || v != 7 {
					return fmt.Errorf("hard value changed: %g, %t", v, known)
				}
				return nil
			}()
			if err != nil {
				errs <- fmt.Errorf("worker %d: %w", i, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if base.NextVariableID() != 5 {
		t.Fatal("concurrent clones changed base allocation")
	}
	if _, err := p.Geometry(); !errors.Is(err, ErrIncompletePoint) {
		t.Fatal("concurrent clones changed base equations", err)
	}
}
