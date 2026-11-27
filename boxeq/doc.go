// Package boxeq adds symbolic axis-aligned rectangles and fluent linear
// equalities to github.com/npillmayer/arithm/polyn.
//
// # Boxes in
//
// Create a polyn.LinEqSolver, then call NewBox for each rectangle. A Box belongs
// to that solver and introduces eight scalar coordinates plus four alignment
// equations immediately. Variable IDs are tracked by the solver; there is no
// global registry. Local corners 0, 1, 2, 3 are top-left, top-right, bottom-left,
// bottom-right. Coordinates increase rightward and downward, with no prescribed
// unit or border/content interpretation.
//
// # Constraining boxes
//
// Edge, dimension, center, and point accessors return immutable Expr values.
// Combine them with Add, Subtract, Plus, Minus, and Times. Expressions can refer
// to other boxes in the same solver before numeric coordinates are known.
// Const creates a solver-independent constant.
// Expr and Point alias the shared polyn types. Standalone points created with
// polyn.NewPoint can be related directly to box corners; obtaining a corner
// introduces no variables. A corner also supports point arithmetic and its own
// PointConstraints chain without changing the box's alignment equations.
//
// Box.Constrain starts an exported Constraints chain. Each operation submits its
// equations immediately. Err reports the chain's first error; subsequent
// operations on that chain do nothing. A new chain has independent error state,
// and previously submitted equations remain in effect. There is no Apply step
// or rollback. These are equalities, not inequalities or assignments.
//
// # Boxes out
//
// Box.Geometry returns a detached SolvedBox once all coordinates are known.
// ErrIncompleteBox means more independent equations are needed; use errors.Is
// to recognize it. Expr.Value evaluates only numerically known coordinate terms.
// Neither operation chooses values for free variables. Extracted geometry may
// have zero or negative dimensions; application-specific validity checks belong
// to the caller. Solvers and their associated handles require sequential access.
package boxeq
