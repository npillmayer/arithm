// Package polyn provides sparse affine linear expressions and incremental
// solving of systems of linear equalities.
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
// ID. Submit the new variables before asking again. Each solver requires
// sequential access. There are no inequalities, priorities, or optimization
// objectives.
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
