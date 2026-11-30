package polyn

import (
	"errors"
	"fmt"
	"strings"

	"github.com/npillmayer/arithm"
)

var (
	// ErrInvalidPoint indicates a point with uninitialized coordinate expressions.
	ErrInvalidPoint = errors.New("polyn: uninitialized point")
	// ErrUnboundPoint indicates a constant-only point used as a constraint target.
	ErrUnboundPoint = errors.New("polyn: point has no solver")
	// ErrIncompletePoint indicates unresolved coordinates during Geometry.
	ErrIncompletePoint = errors.New("polyn: point has unresolved coordinates")
	// ErrInvalidTransform indicates a matrix that is not a 3×3 affine transform.
	ErrInvalidTransform = errors.New("polyn: expected a 3x3 affine transform")
)

// Point holds two scalar expressions from one solver, optionally mixed with
// independent constants. Construct free coordinates with NewPoint, or combine
// existing expressions in a literal. Its zero value is invalid. Arithmetic
// returns new expressions without allocating variables or submitting equations.
// Assignment copies expression handles; reassigning X or Y changes only that
// Point value. Operations validate both fields, including their solver identities.
type Point struct {
	X, Y Expr
}

// NewPoint reserves two fresh IDs in s, for X and Y respectively. It imposes no
// relationship between them and leaves both coordinates unknown. Use a solver
// created by NewLinEqSolver. On failure it returns a zero Point and an error.
func NewPoint(s *LinEqSolver) (Point, error) {
	first, err := s.ReserveVariables(2)
	if err != nil {
		return Point{}, err
	}
	return Point{X: s.Variable(first), Y: s.Variable(first + 1)}, nil
}

// Rebind returns corresponding coordinate expressions in target under the
// same-solver and direct-clone rules of Expr.Rebind. It validates both coordinates
// before returning a point; a constant-only point remains solver-independent.
// No equations or IDs are introduced and the original point is unchanged.
//
// Failure returns a zero Point and the target or coordinate validation error,
// including ErrInvalidPoint for uninitialized coordinates, ErrDifferentSolvers,
// or ErrVariableNotInClone. Rebinding must not race mutations of p or either
// solver; independent trials may share an unchanged source.
func (p Point) Rebind(target *LinEqSolver) (Point, error) {
	if err := target.validate(); err != nil {
		return Point{}, err
	}
	if _, err := p.validate(); err != nil {
		return Point{}, err
	}
	x, err := p.X.Rebind(target)
	if err != nil {
		return Point{}, fmt.Errorf("polyn: rebind point X: %w", err)
	}
	y, err := p.Y.Rebind(target)
	if err != nil {
		return Point{}, fmt.Errorf("polyn: rebind point Y: %w", err)
	}
	return Point{X: x, Y: y}, nil
}

func (p Point) validate() (*LinEqSolver, error) {
	var s *LinEqSolver
	for i, e := range [2]Expr{p.X, p.Y} {
		if err := e.validate(); err != nil {
			axis := [2]string{"X", "Y"}[i]
			if errors.Is(err, ErrInvalidExpression) {
				return nil, fmt.Errorf("%w: %s: %w", ErrInvalidPoint, axis, err)
			}
			return nil, fmt.Errorf("polyn: point %s: %w", axis, err)
		}
		if e.solver != nil {
			if s != nil && s != e.solver {
				return nil, ErrDifferentSolvers
			}
			s = e.solver
		}
	}
	return s, nil
}

func invalidPoint(err error) Point {
	return Point{X: InvalidExpr(err), Y: InvalidExpr(err)}
}

func checkedPoint(x, y Expr) Point {
	p := Point{X: x, Y: y}
	if _, err := p.validate(); err != nil {
		return invalidPoint(err)
	}
	return p
}

func (p Point) combine(q Point, subtract bool) Point {
	s, err := p.validate()
	if err != nil {
		return invalidPoint(err)
	}
	t, err := q.validate()
	if err != nil {
		return invalidPoint(err)
	}
	if s != nil && t != nil && s != t {
		return invalidPoint(ErrDifferentSolvers)
	}
	if subtract {
		return checkedPoint(p.X.Subtract(q.X), p.Y.Subtract(q.Y))
	}
	return checkedPoint(p.X.Add(q.X), p.Y.Add(q.Y))
}

// Add returns the coordinatewise sum of p and q. Their solver identities must
// agree, except that constants are solver-independent.
func (p Point) Add(q Point) Point { return p.combine(q, false) }

// Subtract returns the coordinatewise difference p-q, with the same ownership
// requirements as Add.
func (p Point) Subtract(q Point) Point { return p.combine(q, true) }

// Shifted returns p translated by the finite numeric displacement v.
func (p Point) Shifted(v arithm.Pair) Point {
	return p.Add(Point{X: Const(v.X()), Y: Const(v.Y())})
}

// Scaled returns p multiplied by finite scalar k. Scaling by zero retains the
// original solver identity. It does not change p or allocate new variables.
func (p Point) Scaled(k float64) Point {
	if _, err := p.validate(); err != nil {
		return invalidPoint(err)
	}
	return checkedPoint(p.X.Times(k), p.Y.Times(k))
}

// Transformed applies a numeric affine matrix to p without submitting equations.
// The matrix must have exactly nine finite row-major entries and last row
// exactly [0,0,1]. Invalid shape or last row produces ErrInvalidTransform;
// nonfinite entries produce ErrNonFinite, retained in the result's expressions.
// Coefficients are captured now; later edits to m cannot change the result.
func (p Point) Transformed(m arithm.AT) Point {
	if _, err := p.validate(); err != nil {
		return invalidPoint(err)
	}
	if len(m) != 9 {
		return invalidPoint(ErrInvalidTransform)
	}
	for _, v := range m {
		if !finite(v) {
			return invalidPoint(ErrNonFinite)
		}
	}
	if m[6] != 0 || m[7] != 0 || m[8] != 1 {
		return invalidPoint(ErrInvalidTransform)
	}
	return checkedPoint(
		p.X.Times(m[0]).Add(p.Y.Times(m[1])).Plus(m[2]),
		p.X.Times(m[3]).Add(p.Y.Times(m[4])).Plus(m[5]),
	)
}

// Geometry evaluates both coordinates and returns a detached numeric pair.
// On failure it returns a zero pair and an error. Unresolved coordinates wrap
// ErrIncompletePoint; nonfinite inputs or results wrap ErrNonFinite. Evaluation
// uses Expr.Evaluate, including dependency reduction: a derived point may be
// known while its constituent points remain unresolved. No free variables are
// assigned. Constant-only points can be extracted without a solver.
func (p Point) Geometry() (arithm.Pair, error) {
	if _, err := p.validate(); err != nil {
		return 0, err
	}
	var values [2]float64
	var missing []string
	for i, e := range [2]Expr{p.X, p.Y} {
		v, known, err := e.Evaluate()
		axis := [2]string{"X", "Y"}[i]
		if err != nil {
			return 0, fmt.Errorf("polyn: point %s: %w", axis, err)
		}
		if !known {
			missing = append(missing, axis)
		}
		values[i] = v
	}
	if len(missing) != 0 {
		return 0, fmt.Errorf("%w: %s", ErrIncompletePoint, strings.Join(missing, ", "))
	}
	return arithm.P(values[0], values[1]), nil
}
