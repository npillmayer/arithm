package boxeq_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func boxClone(t *testing.T, s *polyn.LinEqSolver) *polyn.LinEqSolver {
	t.Helper()
	c, err := s.Clone()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func reboundBox(t *testing.T, b *boxeq.Box, s *polyn.LinEqSolver) *boxeq.Box {
	t.Helper()
	c, err := b.Rebind(s)
	if err != nil {
		t.Fatal(err)
	}
	if c == b {
		t.Fatal("Rebind must return a new handle")
	}
	return c
}

func stackedFrameBase(t *testing.T) (*polyn.LinEqSolver, *boxeq.Box, *boxeq.Box) {
	t.Helper()
	s := polyn.NewLinEqSolver()
	main, notes := newBox(t, s), newBox(t, s)
	requireNoError(t, main.Constrain().At(10, 40).Width(100))
	requireNoError(t, notes.Constrain().Left(main.Left()).Right(main.Right()).
		Bottom(boxeq.Const(640)).Top(main.Bottom().Plus(5)))
	return s, main, notes
}

func TestBoxCloneIndependentTrialGeometry(t *testing.T) {
	base, main, notes := stackedFrameBase(t)
	for _, height := range []float64{85, 145} {
		trial := boxClone(t, base)
		tm, tn := reboundBox(t, main, trial), reboundBox(t, notes, trial)
		if trial.NextVariableID() != base.NextVariableID() {
			t.Fatal("rebind allocated IDs")
		}
		if _, err := tm.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
			t.Fatal("rebind prematurely completed geometry", err)
		}
		requireNoError(t, tn.Constrain().Height(height))
		checkRect(t, tm, 10, 40, 100, 595-height)
		checkRect(t, tn, 10, 640-height, 100, height)
		// Point aliases also obtain corresponding corners without allocating.
		corner, err := notes.Point(2).Rebind(trial)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := corner.Geometry(); err != nil || got != arithm.P(10, 640) {
			t.Fatal(got, err)
		}
		if err := tn.Constrain().Height(height + 1).Err(); !errors.Is(err, polyn.ErrInconsistentEquation) {
			t.Fatal("expected a failed trial requirement", err)
		}
		if _, err := notes.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
			t.Fatal("trial changed base", err)
		}
	}
	requireNoError(t, notes.Constrain().Height(200))
	checkRect(t, main, 10, 40, 100, 395)
}

func TestBoxRebindCompatibilityAndErrors(t *testing.T) {
	base := polyn.NewLinEqSolver()
	b := newBox(t, base)
	child, sibling := boxClone(t, base), boxClone(t, base)
	cb := reboundBox(t, b, child)
	grandchild := boxClone(t, child)
	unrelated := polyn.NewLinEqSolver()
	newBox(t, unrelated)
	for _, tc := range []struct {
		name   string
		b      *boxeq.Box
		target *polyn.LinEqSolver
		want   error
	}{
		{"same", b, base, nil},
		{"direct", b, child, nil},
		{"unrelated", b, unrelated, polyn.ErrDifferentSolvers},
		{"sibling", cb, sibling, polyn.ErrDifferentSolvers},
		{"ancestor", cb, base, polyn.ErrDifferentSolvers},
		{"indirect", b, grandchild, polyn.ErrDifferentSolvers},
		{"next generation", cb, grandchild, nil},
		{"nil target", b, nil, polyn.ErrNilSolver},
		{"zero target", b, new(polyn.LinEqSolver), polyn.ErrInvalidSolver},
		{"nil box", nil, child, boxeq.ErrInvalidBox},
		{"zero box", new(boxeq.Box), child, boxeq.ErrInvalidBox},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.b.Rebind(tc.target)
			if !errors.Is(err, tc.want) || (got == nil) != (tc.want != nil) {
				t.Fatalf("rebind = %v, %v; want %v", got, err, tc.want)
			}
			if err == nil {
				if got == tc.b || tc.target.NextVariableID() != 9 {
					t.Fatal("rebind reused handle or allocated IDs")
				}
			}
		})
	}
	// Every corner must still follow the alignment equations copied to the clone.
	requireNoError(t, cb.Constrain().At(3, 4).Size(20, 30))
	checkRect(t, cb, 3, 4, 20, 30)
	if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal("original handle changed solver", err)
	}
}

func TestBoxRebindRejectsPostSnapshotIDs(t *testing.T) {
	base := polyn.NewLinEqSolver()
	newBox(t, base)
	trial := boxClone(t, base)
	late, independent := newBox(t, base), newBox(t, trial)
	requireNoError(t, independent.Constrain().At(1, 2).Size(3, 4))
	if got, err := late.Rebind(trial); got != nil || !errors.Is(err, polyn.ErrVariableNotInClone) {
		t.Fatalf("late box rebound to matching numeric IDs: %v, %v", got, err)
	}
	checkRect(t, independent, 1, 2, 3, 4)
	if trial.NextVariableID() != 17 || base.NextVariableID() != 17 {
		t.Fatal("failed rebind changed allocation")
	}
}

func TestBoxCloneConcurrentTrials(t *testing.T) {
	base, main, notes := stackedFrameBase(t)
	const workers = 24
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
				tm, err := main.Rebind(trial)
				if err != nil {
					return err
				}
				tn, err := notes.Rebind(trial)
				if err != nil {
					return err
				}
				height := float64(80 + i)
				if err := tn.Constrain().Height(height).Err(); err != nil {
					return err
				}
				g, err := tm.Geometry()
				if err != nil || g.Corners[0] != arithm.P(10, 40) || g.Corners[3] != arithm.P(110, 635-height) {
					return fmt.Errorf("trial main: %+v, %v", g, err)
				}
				if trial.NextVariableID() != 17 {
					return fmt.Errorf("trial allocated extra variables")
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
	if _, err := main.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal("concurrent trials changed source", err)
	}
	if base.NextVariableID() != 17 {
		t.Fatal("concurrent trials changed source IDs")
	}
}
