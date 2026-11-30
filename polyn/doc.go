// Package polyn provides sparse affine linear expressions, symbolic points, and
// incremental solving of systems of linear equalities.
//
// # Expressions and equations
//
// A Polynomial stores a constant plus terms indexed by positive variable IDs.
// For example, New(-10, X{I: 1, C: 1}, X{I: 2, C: 1}) represents x.1+x.2-10.
// Submitting it to LinEqSolver.AddEq imposes x.1+x.2=10. IDs represent independent
// variables, not exponents of one variable. Index 0 is reserved for the constant.
// Multiplication requires a constant operand, and division a nonzero constant.
//
// # Incremental solving
//
// Create a solver with NewLinEqSolver and submit equations with AddEq or AddEqs.
// Each submission propagates dependencies immediately; there is no separate
// Solve call. A consistent partial system is allowed. Value distinguishes an
// unresolved variable from a solved zero. An optional VariableResolver receives
// solved values, provides diagnostic names, and identifies disposable variables.
//
// NextVariableID queries a solver-local high-water mark; it does not reserve an
// ID. ReserveVariables allocates consecutive IDs without equations; raw equation
// submission also advances the mark. Operations on each mutable solver require
// sequential access. There are no inequalities, priorities, or optimization
// objectives.
//
// # Symbolic points and shared expressions
//
// NewPoint reserves two unknown coordinates. Point arithmetic returns new
// expressions without allocating variables. Point.Constrain starts an exported
// PointConstraints chain; At, Equal, X, and Y submit equations immediately, and
// Err reports the chain's first error. Subsequent operations skip their work
// after failure. Geometry returns a detached arithm.Pair when both coordinates
// can be evaluated, or an error such as ErrIncompletePoint.
//
// Expr is the immutable scalar layer shared with boxeq. Const creates independent
// constants, Variable references solver-local IDs, and AddEqualities submits
// validated expression pairs. Unlike Polynomial, Expr does not expose mutating
// coefficient operations. Points and expressions from different solvers cannot
// be combined. Expr.Evaluate reduces solved values and symbolic dependencies,
// returning a value, a known flag, and an error. A fixed difference or midpoint
// can be known before its constituent coordinates. Expr.Value performs the same
// evaluation while suppressing errors. Neither query assigns free variables or
// invokes resolver callbacks; concurrent evaluation may read an unchanged solver.
//
// # Independent trials
//
// LinEqSolver.Clone deep-copies equations, solved values, and allocation state,
// without copying the VariableResolver or invoking callbacks. Keep a reusable
// base partially solved and add trial-specific requirements only to its clones.
// Expr.Rebind and Point.Rebind obtain corresponding handles without adding IDs
// or equations. They accept the same solver or a direct clone containing every
// referenced ID at the time of copying. An unrelated solver, sibling, ancestor,
// or indirect descendant returns ErrDifferentSolvers; a later source allocation
// returns ErrVariableNotInClone even if the target now uses the same number.
// Rebind returns a new handle and an error; it leaves the original unchanged.
//
// Concurrent Clone calls and rebinding for independent trials may read an
// unchanged source. Neither operation freezes or synchronizes the source, and
// neither may race mutations of an involved solver or handle. Independent
// clones can run concurrently; each mutable trial still needs sequential use.
//
// # Ownership and numeric behavior
//
// Polynomial assignment shares a coefficient map. SetTerm, Zap, and solver
// submission may change that map; use CopyPolynomial to retain an independent
// expression. Always keep arithmetic return values, even when passing true for
// the legacy destructive flag. Submission is not transactional.
//
// Coefficients should be finite and sensibly scaled. Near-zero tests use the
// absolute tolerance arithm.Epsilon; this is floating-point arithmetic, not exact
// symbolic algebra. The package does not prescribe coordinate units.
package polyn
