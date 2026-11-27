package boxeq

import (
	"errors"
	"math"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/polyn"
)

var (
	// ErrInvalidExpression indicates the uninitialized zero value of Expr.
	ErrInvalidExpression = errors.New("boxeq: uninitialized expression")
	// ErrDifferentSolvers indicates an attempt to relate independent namespaces.
	ErrDifferentSolvers = errors.New("boxeq: expressions belong to different solvers")
	// ErrNonFinite indicates NaN or infinity in an input or arithmetic result.
	ErrNonFinite = errors.New("boxeq: nonfinite coordinate or coefficient")
)

// Expr is an immutable linear expression. Methods construct expressions without
// submitting equations. When an invalid expression is used in a Constraints
// operation, its error is retained on that chain and exposed through Err.
// The zero value is invalid; use Const(0) for a solver-independent zero.
type Expr struct {
	solver *polyn.LinEqSolver
	poly   polyn.Polynomial
	err    error
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Const constructs a solver-independent numeric expression. NaN and infinity
// produce an invalid expression whose error is reported when used in a chain.
func Const(v float64) Expr {
	if !finite(v) {
		return Expr{err: ErrNonFinite}
	}
	return Expr{poly: polyn.NewConstantPolynomial(v)}
}

func variable(s *polyn.LinEqSolver, id int) Expr {
	p := polyn.NewConstantPolynomial(0)
	p.SetTerm(id, 1)
	return Expr{solver: s, poly: p}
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
	var p polyn.Polynomial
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
	p, err := e.poly.Multiply(polyn.NewConstantPolynomial(v), false)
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
	if e.validate() != nil {
		return 0, false
	}
	v := e.poly.GetConstantValue()
	for _, id := range e.poly.Exponents() {
		c := e.poly.GetCoeffForTerm(id)
		if id == 0 || arithm.Is0(c) {
			continue
		}
		value, ok := e.solver.Value(id)
		if !ok {
			return 0, false
		}
		v += c * value
	}
	if !finite(v) {
		return 0, false
	}
	return v, true
}
