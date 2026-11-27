package boxeq

import (
	"math"

	"github.com/npillmayer/arithm/polyn"
)

var (
	// ErrInvalidExpression indicates the uninitialized zero value of Expr.
	ErrInvalidExpression = polyn.ErrInvalidExpression
	// ErrDifferentSolvers indicates an attempt to relate independent namespaces.
	ErrDifferentSolvers = polyn.ErrDifferentSolvers
	// ErrNonFinite indicates NaN or infinity in an input or arithmetic result.
	ErrNonFinite = polyn.ErrNonFinite
)

// Expr is the shared immutable scalar expression type. Its zero value is invalid;
// use Const or obtain expressions from a box or point. Arithmetic does not submit
// equations. Constraint chains retain expression errors and expose them via Err.
type Expr = polyn.Expr

// Const constructs a solver-independent numeric expression. NaN and infinity
// produce an invalid expression whose error is reported when used in a chain.
func Const(v float64) Expr { return polyn.Const(v) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
