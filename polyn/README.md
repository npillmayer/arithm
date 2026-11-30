# polyn

`github.com/npillmayer/arithm/polyn` represents sparse affine linear expressions
and solves systems of linear equalities incrementally. Submit relationships as
they become available, then query variables that have become numerically known.
An incomplete but consistent system is a valid intermediate state.
For coordinate pairs, `NewPoint` and fluent point constraints connect this
solver directly to numeric `arithm.Pair` values and `boxeq` corners.

## Solve a system incrementally

Every submitted polynomial means **`0 = polynomial`**. To express `x+y=10`,
construct `-10+x+y`. Positive integer IDs identify independent variables; index
zero stores the constant. The solver does not interpret ID 2 as a square of ID 1.

```go
package main

import (
	"fmt"

	"github.com/npillmayer/arithm/polyn"
)

func main() {
	s := polyn.NewLinEqSolver()
	const x, y = 1, 2
	relationship, err := polyn.New(-10,
		polyn.X{I: x, C: 1}, polyn.X{I: y, C: 1})
	if err != nil {
		panic(err)
	}
	if _, err = s.AddEq(relationship); err != nil {
		panic(err)
	}
	_, known := s.Value(x)
	fmt.Println("x known:", known) // false

	// A later equation supplies y=4 and immediately determines x=6.
	fixY, err := polyn.New(-4, polyn.X{I: y, C: 1})
	if err != nil {
		panic(err)
	}
	if _, err = s.AddEq(fixY); err != nil {
		panic(err)
	}
	xv, xKnown := s.Value(x)
	yv, yKnown := s.Value(y)
	fmt.Println("x:", xv, xKnown) // 6 true
	fmt.Println("y:", yv, yKnown) // 4 true
}
```

There is no separate `Solve` call. `AddEq` propagates each equation immediately;
`AddEqs([]Polynomial)` submits a sequence. Both return the same solver and an
error. `Value(id)` returns `(value, true)` only for a numerically solved variable,
so a solved zero is distinguishable from an unknown. Free variables are not
assigned arbitrary values. The solver exposes no equation deletion, reset,
inequality, or optimization API. Use a new instance for different constraints,
or `Clone()` to extend an independent copy of an existing system.

## Construct and combine expressions

`New(constant, terms...)` accepts terms as `X{I: id, C: coefficient}`. Repeated IDs
overwrite earlier coefficients. Nonpositive IDs are skipped and cause an error;
check the error before using the partially constructed result.

| API | Purpose |
| --- | --- |
| `NewConstantPolynomial(c)` | Construct a constant, including a valid zero |
| `p.SetTerm(id, coefficient)` | Set a variable coefficient, or the constant at ID 0 |
| `p.Add(q, false)`, `p.Subtract(q, false)` | Construct a sum or difference |
| `p.Multiply(q, false)` | Multiply when at least one operand is constant |
| `p.Divide(q, false)` | Divide by a nonzero constant |
| `p.CopyPolynomial()` | Make an independent copy of the coefficient map |
| `p.Zap()` | Remove near-zero variable terms and normalize the constant |
| `p.GetConstantValue()`, `p.GetCoeffForTerm(id)` | Inspect coefficients; absent terms yield zero |
| `p.Exponents()`, `p.TermCount()` | Inspect stored keys and count, including the constant |
| `p.IsConstant()`, `p.IsVariable()` | Recognize a constant or a unit-coefficient variable |

For example, if `left` and `right` are polynomials representing two sides of a
relationship, submit `left.Subtract(right, false).Zap()` to impose their equality.
Multiplying two variable expressions returns `ErrNonConstantProduct`; division
by a nonconstant or near-zero expression returns `ErrIllegalDivisor`.

The zero value of `Polynomial` is uninitialized. Use the constructors.
`IsValid()` checks map initialization, not coefficient finiteness or term IDs.
`TermCount` and `Exponents` include explicitly stored zero coefficients until
`Zap` removes them; normalize before relying on `IsConstant` or `IsVariable`.

## Ownership and errors

Polynomial assignment shares the underlying coefficient map. `SetTerm`, `Zap`,
and solver submission can mutate it. Copy a polynomial before submitting it if
you need to retain its original form:

```go
_, err := s.AddEq(expression.CopyPolynomial())
```

Always retain arithmetic return values. The legacy `destructive` parameter does
not replace the caller's receiver map in the current implementation. Prefer
`false` and write `p = p.Add(q, false)` explicitly.

An inconsistent equation returns an error wrapping `ErrInconsistentEquation`;
recognize it with `errors.Is`. An empty `AddEqs` slice returns
`ErrEmptyEquationList`. Submission is not transactional: earlier equations in a
batch remain effective when a later equation fails. A failed submission also
does not rewind variable-ID tracking. If an entire candidate system must be
discarded after failure, discard that solver and create another trial from an
unchanged base. Cloning a failed trial copies its current state; it is not rollback.

Use finite, sensibly scaled coefficients. `polyn` does not comprehensively
validate NaN or infinity. Near-zero tests use the absolute tolerance
`arithm.Epsilon`, initially `1e-7`; small coefficients can therefore disappear.
This is floating-point solving, not exact algebra.

## Variable IDs and solver lifetime

`NewLinEqSolver` initializes an independent solver with its own ID namespace;
the zero value is not ready for use. `NextVariableID()` returns the first ID above
the largest positive key reserved or submitted so far, initially 1. It is a query,
not a reservation: repeated calls return the same ID until the mark advances.
`ReserveVariables(n)` reserves a consecutive range without adding equations;
it returns the first ID. Nonpositive counts or insufficient remaining IDs fail
without changing the mark. Successful reservations are never reclaimed.
`NewPoint` uses this facility to introduce two independent unknown coordinates.

Raw IDs count even when their coefficients are zero or their equations fail.
`AddEqs` observes IDs in the whole batch before processing its first equation.
IDs are never reused after cleanup; exhaustion of the positive `int` range is
reported as zero. Operations on one mutable solver must be sequential. Concurrent
cloning and rebinding may read an unchanged base, as described below.

## Symbolic points

`NewPoint(s)` returns a `Point` value with X and Y expressions. Relationships can
precede numeric positions, using the same solver for all related points:

```go
p, err := polyn.NewPoint(s)
if err != nil {
    return err
}
q, err := polyn.NewPoint(s)
if err != nil {
    return err
}
if err := p.Constrain().Equal(q.Shifted(arithm.P(12, 5))).Err(); err != nil {
    return err
}
if err := q.Constrain().At(arithm.P(88, 30)).Err(); err != nil {
    return err
}
position, err := p.Geometry() // arithm.Pair (100,35), when err is nil
```

`Shifted`, `Add`, `Subtract`, `Scaled`, and `Transformed` construct new point
expressions without allocating IDs or submitting equations. `Transformed`
accepts nine finite row-major matrix entries with last row exactly `[0,0,1]`
and captures their values immediately. `p.Add(q).Scaled(0.5)` is a midpoint;
derived points can also start constraint chains.

`PointConstraints` is exported. `At(arithm.Pair)` and `Equal(Point)` submit two
equalities; `X(Expr)` and `Y(Expr)` constrain individual coordinates. Every
operation validates all its inputs before submission and executes immediately.
`Err()` retains the first error, and subsequent operations are skipped. Earlier
equations are not rolled back. A fresh chain has independent error state.

`Geometry()` returns a detached numeric pair, or a zero result and an error.
Use `errors.Is(err, polyn.ErrIncompletePoint)` for unresolved coordinates.
`p.X.Evaluate()` and `p.Y.Evaluate()` support partial inspection with error
reporting; `Value()` suppresses the error. Evaluation reduces dependencies, so a
derived midpoint can be extracted even while its constituent points remain
unresolved. Constant points can be constructed as
`polyn.Point{X: polyn.Const(x), Y: polyn.Const(y)}` and extracted without a solver,
but cannot start a chain themselves (`ErrUnboundPoint`).

The scalar `Expr` layer supplies `Const`, `Add`, `Subtract`, `Plus`, `Minus`,
`Times`, `Evaluate`, and `Value`. Unlike `Polynomial`, it exposes no mutating map operations.
`s.Variable(id)` references an ID within the reserved/observed range without
claiming new IDs. `s.AddEqualities([2]polyn.Expr{lhs, rhs}, ...)` validates a whole
operation and submits fresh polynomials. `InvalidExpr(err)` lets adapters retain
their own validation errors. Cross-solver expressions are rejected even after
scaling to zero. NaN and infinity are rejected by this layer.

`boxeq.Expr` and `boxeq.Point` alias these shared types, so a box corner can be
used directly in a point relationship. See [POINTS.md](../doc/POINTS.md) for
ownership, reservation, errors, and integration details.

## Inspecting implied values

`Expr.Evaluate() (float64, bool, error)` asks whether the current equations
determine an expression's value. It substitutes solved values and symbolic
dependencies, collecting and cancelling the remaining free-variable terms.

```go
s := polyn.NewLinEqSolver()
p, err := polyn.NewPoint(s)
if err != nil {
    panic(err)
}
if err := p.Constrain().Y(p.X.Plus(55)).Err(); err != nil {
    panic(err)
}
value, known, err := p.Y.Subtract(p.X).Evaluate() // 55, true, nil
_, xKnown := p.X.Value()                        // false
_, yKnown := p.Y.Value()                        // false
```

| Result | Meaning |
| --- | --- |
| `value, true, nil` | The equations determine a finite value. |
| `0, false, nil` | Free variables remain after reduction. |
| `0, false, err` | Invalid expression/solver association or nonfinite arithmetic. |

`Value()` delegates to `Evaluate()` and suppresses errors. It now recognizes
implied values too; an unknown result is no longer forced merely by unresolved
constituent variables. `Point.Geometry()` uses the same checked evaluator.
`LinEqSolver.Value(id)` remains a lookup of an individual solved variable.

Evaluation changes no expression or solver state, allocates no variable IDs,
and calls no resolver methods. Temporary coefficient storage is private.
Concurrent evaluations may read an unchanged solver; mutations and changes to
`arithm.Epsilon` must not overlap those reads. Rebind an expression explicitly to
query a clone's state. A query inspects retained equations; it does not undo or
certify earlier failed submissions, or restore harvested capsules.

Arithmetic proceeds in ascending variable-ID order, checking intermediate
products and sums for NaN/infinity even when another term remains unresolved.
Variable coefficients within `arithm.Epsilon` are treated as zero, including
residuals after cancellation. Evaluation does not additionally round constants;
expression construction and solving retain their existing normalization rules.
"Known" therefore describes the solver's floating-point model, not exact algebra
or a guarantee for poorly conditioned systems. No new tolerance is introduced.

## Independent trials with Clone and Rebind

`Clone()` copies equations, solved values, and allocation state into a new solver.
Keep permanent relationships in the base and add trial-specific values only to
its clones:

```go
base := polyn.NewLinEqSolver()
p, err := polyn.NewPoint(base)
if err != nil {
    panic(err)
}
if err := base.AddEqualities([2]polyn.Expr{p.X.Add(p.Y), polyn.Const(10)}); err != nil {
    panic(err)
}
trial, err := base.Clone()
if err != nil {
    panic(err)
}
trialPoint, err := p.Rebind(trial)
if err != nil {
    panic(err)
}
if err := trialPoint.Constrain().Y(polyn.Const(4)).Err(); err != nil {
    panic(err)
}
position, err := trialPoint.Geometry()
if err != nil {
    panic(err)
}
fmt.Println("trial:", position) // trial: (6,4)
_, known := p.X.Value()
fmt.Println("base x known:", known) // base x known: false
```

`Expr.Rebind(target)` and `Point.Rebind(target)` return new handles without
submitting equations or allocating IDs. For example, a stored expression
`p.X.Times(2).Plus(3)` can be rebound and evaluated against a clone's values.
The original handles keep their source solver. Constants remain independent;
rebinding a constant-only point does not make it a constraint target.

| Destination | Result for a solver-bound handle |
| --- | --- |
| The same solver | An equivalent new handle |
| A direct clone containing every referenced ID at copying time | A handle into that clone |
| Unrelated solver, sibling, ancestor, or indirect descendant | `ErrDifferentSolvers` |
| Direct clone taken before a referenced ID was reserved/observed | `ErrVariableNotInClone` |

The snapshot's ID limit is fixed: allocating the same number later in two branches
does not make those variables correspond. To branch a trial, clone the trial and
rebind its handles, rather than the original base handles, to that direct clone.
Ordinary arithmetic still rejects mixed solver instances.

`Clone()` returns nil with `ErrNilSolver` or `ErrInvalidSolver` for an invalid
receiver. `Rebind()` requires a valid target even for constants and preserves
source validation errors. A failed expression/point rebind returns its zero value
and an error recognizable with `errors.Is`, without changing either solver.

The clone has no `VariableResolver`; cloning invokes no callbacks or capsule
cleanup. Use `SetVariableResolver` explicitly if needed. Already solved values
remain accessible through `Value` and are not replayed to a newly installed
resolver. Cloning does not introduce numeric choices for unresolved variables.

Multiple `Clone()` calls, and rebinding for independent trials, may read an
unchanged source concurrently. Neither operation freezes the source or
synchronizes writers: do not mutate either involved solver or handle during
these reads. Independent trials can run concurrently; operations on each mutable
solver, including ordinary queries, must remain sequential.

## Optional names and notifications

Implement `VariableResolver` and install it with `SetVariableResolver` to:

- Give IDs readable names through `GetVariableName(int) string`.
- Receive numeric results through `SetVariableSolved(int, float64)`.
- Mark disposable, out-of-scope variables through `IsCapsule(int) bool`.

Return `false` from `IsCapsule` when you only need naming or notifications.
Marking a variable as a capsule permits cleanup of its value and associated
equations when it is no longer shared. Do not mark variables whose relationships
or results you still need. Cleanup occurs after a successful `AddEq`, or at the
end of a successful `AddEqs` batch.

Callbacks run synchronously; do not mutate or reenter the solver from them.
Installing a resolver does not replay existing solved values. `Value` remains
available for direct lookup. `VarString`, `PolynString`, and
`Polynomial.TraceString` produce diagnostics; `Dump` writes the current system
to standard output. These strings are not a serialization format.

See the [solver overview](../doc/POLYN_OVERVIEW.md) for the dependency invariant
and the [boxeq README](../boxeq/README.md) for a rectangle-oriented client API.
