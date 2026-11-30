package polyn

import "github.com/npillmayer/arithm"

// Evaluate reduces e against its solver's current solved values and dependencies.
// It returns (value, true, nil) when the result is constant, (0, false, nil) when
// free variables remain, and (0, false, err) for invalid expressions, solver
// associations/state, or nonfinite inputs or intermediate arithmetic. Constants
// can be evaluated without a solver. Existing expression errors are preserved.
//
// Terms are accumulated in ascending variable-ID order. Variable coefficients
// satisfying arithm.Is0 are treated as zero, including residual coefficients
// after cancellation. Constants are not additionally rounded. Thus "known" uses
// the solver's floating-point tolerance, not exact symbolic arithmetic.
//
// Evaluation changes neither the expression nor the solver: it assigns no values,
// submits no equations, allocates no variable IDs, and invokes no resolver methods.
// Temporary coefficient storage is private. Concurrent evaluations may read an
// unchanged solver; no solver mutation or change to arithm.Epsilon may overlap
// those reads. Rebind explicitly to evaluate against a clone's state.
func (e Expr) Evaluate() (float64, bool, error) {
	if err := e.validate(); err != nil {
		return 0, false, err
	}
	if e.solver != nil {
		if err := e.solver.validate(); err != nil {
			return 0, false, err
		}
	}
	// Every dependent RHS contains only free variables, so one expansion per
	// referenced dependent suffices. Never use the mutating substitution helpers.
	reduced := make(map[int]float64)
	for _, id := range e.poly.Exponents() {
		c := e.poly.GetCoeffForTerm(id)
		if id == 0 {
			reduced[0] = c
			continue
		}
		if e.solver == nil {
			return 0, false, ErrNilSolver
		}
		if id < 0 || id > e.solver.highestVariableID {
			return 0, false, ErrInvalidVariableID
		}
		if arithm.Is0(c) {
			continue
		}
		var err error
		if row, ok := e.solver.solved[id]; ok {
			err = e.solver.accumulateEvaluationRow(reduced, row, c, true)
		} else if row, ok := e.solver.dependents[id]; ok {
			err = e.solver.accumulateEvaluationRow(reduced, row, c, false)
		} else {
			err = accumulateEvaluationTerm(reduced, id, c, 1)
		}
		if err != nil {
			return 0, false, err
		}
	}
	// Do not return early on an unknown input: another term may cancel it or
	// reveal an arithmetic error. All relevant rows have now been checked.
	for id, c := range reduced {
		if id != 0 && !arithm.Is0(c) {
			return 0, false, nil
		}
	}
	return reduced[0], true, nil
}

func (s *LinEqSolver) accumulateEvaluationRow(dst map[int]float64, row Polynomial, scale float64, solved bool) error {
	if !row.IsValid() {
		return ErrInvalidSolver
	}
	for _, id := range row.Exponents() {
		c := row.GetCoeffForTerm(id)
		if !finite(c) {
			return ErrNonFinite
		}
		if id != 0 {
			if id < 0 || id > s.highestVariableID {
				return ErrInvalidVariableID
			}
			if arithm.Is0(c) {
				continue
			}
			// Refuse a broken dependency invariant rather than silently treating
			// a dependent as free (or recursing through a possible cycle).
			_, dependent := s.dependents[id]
			_, numeric := s.solved[id]
			if solved || dependent || numeric {
				return ErrInvalidSolver
			}
		}
		if err := accumulateEvaluationTerm(dst, id, c, scale); err != nil {
			return err
		}
	}
	return nil
}

func accumulateEvaluationTerm(dst map[int]float64, id int, coefficient, scale float64) error {
	product := coefficient * scale
	if !finite(product) {
		return ErrNonFinite
	}
	sum := dst[id] + product
	if !finite(sum) {
		return ErrNonFinite
	}
	dst[id] = sum
	return nil
}
