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
// # Independent trials
//
// Clone a partially solved base with polyn.LinEqSolver.Clone, then use Box.Rebind
// for each corresponding box. Rebinding returns a new handle to existing cloned
// variables; it adds no IDs or alignment equations. NewBox would create another
// rectangle instead. Rebind accepts the same solver or a direct clone containing
// the box's complete ID range at copying time. It rejects unrelated solvers and
// indirect descendants with polyn.ErrDifferentSolvers, and later allocations
// with polyn.ErrVariableNotInClone. Expressions and points also support Rebind.
//
// Start fresh Constraints chains on the rebound boxes. The base and original
// handles remain unchanged. Concurrent cloning and rebinding for independent
// trials may read an unchanged source; no involved solver may be mutated during
// those reads. Independent trials may run concurrently, while operations on
// each mutable solver require sequential access.
//
// # Boxes out
//
// Box.Geometry returns a detached SolvedBox once all coordinates are known.
// ErrIncompleteBox means more independent equations are needed; use errors.Is
// to recognize it. Expr.Evaluate reduces dependencies as well as solved values;
// a width or height may be known before its endpoints. It distinguishes remaining
// freedom from errors; Expr.Value performs the same query while suppressing errors.
// No query chooses values for free variables. Extracted geometry may
// have zero or negative dimensions; application-specific validity checks belong
// to the caller.
package boxeq
