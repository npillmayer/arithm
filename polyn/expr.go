package polyn

import (
	"errors"
	"fmt"
	"maps"
	"math"

	"github.com/npillmayer/arithm"
)

var (
	// ErrInvalidExpression indicates the uninitialized zero value of Expr.
	ErrInvalidExpression = errors.New("polyn: uninitialized expression")
	// ErrDifferentSolvers indicates an attempt to relate independent namespaces.
	ErrDifferentSolvers = errors.New("polyn: expressions belong to different solvers")
	// ErrNonFinite indicates NaN or infinity in an input or arithmetic result.
	ErrNonFinite = errors.New("polyn: nonfinite coordinate or coefficient")
	// ErrInvalidVariableID indicates a nonpositive ID or an ID above the solver's
	// reserved/observed high-water mark.
	ErrInvalidVariableID = errors.New("polyn: variable ID outside allocated range")
	// ErrVariableNotInClone indicates that a referenced ID entered the source
	// namespace after the target solver was cloned. Later target allocations
	// with the same numeric ID do not make the variables correspond.
	ErrVariableNotInClone = errors.New("polyn: variable was not included in clone")
)

// Expr is an immutable linear expression. Methods construct expressions without
// submitting equations. When an invalid expression is used in a PointConstraints
// operation, its error is retained on that chain and exposed through Err.
// The zero value is invalid; use Const(0) for a solver-independent zero.
type Expr struct {
	solver *LinEqSolver
	poly   Polynomial
	err    error
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Const constructs a solver-independent numeric expression. NaN and infinity
// produce an invalid expression whose error is reported when used in a chain.
func Const(v float64) Expr {
	if !finite(v) {
		return Expr{err: ErrNonFinite}
	}
	return Expr{poly: NewConstantPolynomial(v)}
}

// InvalidExpr creates an expression carrying err, for adapters that defer errors
// until constraint submission. A nil err becomes ErrInvalidExpression.
func InvalidExpr(err error) Expr {
	if err == nil {
		err = ErrInvalidExpression
	}
	return Expr{err: err}
}

// Variable references a positive scalar ID within the solver's reserved or
// observed range. It allocates nothing and adds no equations. Reserve IDs before
// referencing fresh variables, or reference IDs already submitted through AddEq.
// Invalid IDs or solvers produce an error-carrying expression.
func (s *LinEqSolver) Variable(id int) Expr {
	if err := s.validate(); err != nil {
		return InvalidExpr(err)
	}
	if id <= 0 || id > s.highestVariableID {
		return InvalidExpr(ErrInvalidVariableID)
	}
	p := NewConstantPolynomial(0)
	p.SetTerm(id, 1)
	return Expr{solver: s, poly: p}
}

// Rebind returns an expression with the same symbolic coefficients in target,
// without submitting equations, allocating IDs, or changing e or either solver.
// Constants remain solver-independent, but target must still be initialized.
// Source values are not substituted and later source equations are not copied.
//
// A solver-bound expression can target its own solver or a direct clone whose
// snapshot includes every referenced ID. Unrelated solvers, siblings, ancestors,
// and indirect descendants return ErrDifferentSolvers. IDs beyond the clone's
// captured high-water mark return ErrVariableNotInClone, even if target has since
// allocated matching numbers. Solver association is checked after cancellation
// too. For a clone of a clone, rebind the immediate source's expression.
//
// Failure returns a zero Expr and an error, including ErrNilSolver or
// ErrInvalidSolver for target, or the expression's existing validation error.
// Rebinding may read an unchanged source for independent trials, but must not
// race mutations of either solver. Use each destination solver sequentially.
func (e Expr) Rebind(target *LinEqSolver) (Expr, error) {
	if err := target.validate(); err != nil {
		return Expr{}, err
	}
	if err := e.validate(); err != nil {
		return Expr{}, err
	}
	var solver *LinEqSolver
	if e.solver != nil {
		if err := e.solver.validate(); err != nil {
			return Expr{}, err
		}
		if e.solver != target {
			if target.cloneSource != e.solver.identity {
				return Expr{}, ErrDifferentSolvers
			}
			for _, id := range e.poly.Exponents() {
				if id > target.cloneLimit {
					return Expr{}, fmt.Errorf("%w: variable %d", ErrVariableNotInClone, id)
				}
			}
		}
		solver = target
	}
	return Expr{solver: solver, poly: Polynomial{terms: maps.Clone(e.poly.terms)}}, nil
}

func (e Expr) validate() error {
	if e.err != nil {
		return e.err
	}
	if !e.poly.IsValid() {
		return ErrInvalidExpression
	}
	for _, id := range e.poly.Exponents() {
		if !finite(e.poly.GetCoeffForTerm(id)) {
			return ErrNonFinite
		}
	}
	return nil
}

func (e Expr) combine(other Expr, subtract bool) Expr {
	if err := e.validate(); err != nil {
		return Expr{err: err}
	}
	if err := other.validate(); err != nil {
		return Expr{err: err}
	}
	if e.solver != nil && other.solver != nil && e.solver != other.solver {
		return Expr{err: ErrDifferentSolvers}
	}
	s := e.solver
	if s == nil {
		s = other.solver
	}
	var p Polynomial
	if subtract {
		p = e.poly.Subtract(other.poly, false)
	} else {
		p = e.poly.Add(other.poly, false)
	}
	result := Expr{solver: s, poly: p}
	result.err = result.validate()
	return result
}

// Add adds another linear expression from the same solver or a constant.
func (e Expr) Add(other Expr) Expr { return e.combine(other, false) }

// Subtract subtracts an expression from the same solver or an independent constant.
func (e Expr) Subtract(other Expr) Expr { return e.combine(other, true) }

// Plus adds a numeric constant.
func (e Expr) Plus(v float64) Expr { return e.Add(Const(v)) }

// Minus subtracts a numeric constant.
func (e Expr) Minus(v float64) Expr { return e.Subtract(Const(v)) }

// Times multiplies by a numeric constant, retaining the solver identity even
// when the expression simplifies to zero.
func (e Expr) Times(v float64) Expr {
	if err := e.validate(); err != nil {
		return Expr{err: err}
	}
	if !finite(v) {
		return Expr{err: ErrNonFinite}
	}
	p, err := e.poly.Multiply(NewConstantPolynomial(v), false)
	result := Expr{solver: e.solver, poly: p, err: err}
	result.err = result.validate()
	return result
}

// Value evaluates the expression using currently solved coordinates. It returns
// false if the expression is invalid, nonfinite, or has an unresolved term.
// It does not assign values to free variables or solve additional equations.
// In particular, a constrained width can still report false if its endpoint
// coordinates remain unresolved; this method does not reduce solver dependencies.
func (e Expr) Value() (float64, bool) {
	v, known, err := e.evaluate()
	return v, known && err == nil
}

// Keep unknown terms distinct from invalid/nonfinite results for point extraction.
func (e Expr) evaluate() (float64, bool, error) {
	if err := e.validate(); err != nil {
		return 0, false, err
	}
	v := e.poly.GetConstantValue()
	for _, id := range e.poly.Exponents() {
		c := e.poly.GetCoeffForTerm(id)
		if id == 0 || arithm.Is0(c) {
			continue
		}
		value, ok := e.solver.Value(id)
		if !ok {
			return 0, false, nil
		}
		if !finite(value) {
			return 0, false, ErrNonFinite
		}
		v += c * value
	}
	if !finite(v) {
		return 0, false, ErrNonFinite
	}
	return v, true, nil
}

// AddEqualities immediately submits lhs=rhs for each pair. Every expression,
// solver identity, and resulting equation is validated before any submission.
// Expressions must belong to s or be solver-independent constants. An empty
// list returns ErrEmptyEquationList. Fresh polynomials protect the input
// expressions from solver mutation. Solver failures do not roll back previously
// accepted equations; input validation failures submit nothing.
func (s *LinEqSolver) AddEqualities(pairs ...[2]Expr) error {
	if err := s.validate(); err != nil {
		return err
	}
	eqs := make([]Polynomial, 0, len(pairs))
	for _, pair := range pairs {
		for _, e := range pair {
			if err := e.validate(); err != nil {
				return err
			}
			if e.solver != nil && e.solver != s {
				return ErrDifferentSolvers
			}
		}
		eq := pair[0].Subtract(pair[1])
		if err := eq.validate(); err != nil {
			return err
		}
		eqs = append(eqs, eq.poly)
	}
	if _, err := s.AddEqs(eqs); err != nil {
		return fmt.Errorf("polyn: equalities: %w", err)
	}
	return nil
}
