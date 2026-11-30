# Point API

Implemented in `polyn` and integrated with `boxeq`, 2026-11-27. This document
replaces the earlier proposal with the implemented contracts. See
[BOXES.md](BOXES.md) for the box API, [POLYN_OVERVIEW.md](POLYN_OVERVIEW.md) for the
solver, and [example_test.go](../polyn/example_test.go) for executable examples.

## Purpose and ownership

A symbolic point contains two scalar linear expressions. Its coordinates may
remain unknown while relationships are introduced; extraction returns an
ordinary numeric `arithm.Pair` once both coordinates can be evaluated.

| Type | Responsibility |
| --- | --- |
| `arithm.Pair` | Two numeric coordinates, independent of any solver |
| `polyn.Expr` | Immutable scalar expression with optional solver identity and retained errors |
| `polyn.Point` | Two compatible scalar expressions, X and Y |
| `polyn.PointConstraints` | A point target and one fluent chain's first error |
| `boxeq.Box` | Four symbolic corners and automatic rectangle alignment |

```go
type Point struct {
    X, Y Expr
}
```

`Point` is a value type. The same type represents newly reserved coordinate
variables, box corners, derived expressions such as midpoints, and constant-only
points. Arithmetic returns new expressions without changing operands, adding
equations, or allocating variable IDs. Reassigning an exported field changes
that point value; every point operation validates both fields and rejects mixed
solver identities. The zero value is invalid.

The dependency direction is `boxeq` importing `polyn`, and `polyn` importing
`arithm`. The numeric `Pair` type remains unchanged. There is no global model,
registry, or index allocator. Systems are local and disposable. No coordinate
unit, border/content interpretation, inequality solving, or page-layout policy
is introduced.

## Solver-local variable reservation

```go
func (s *LinEqSolver) ReserveVariables(n int) (firstID int, err error)
func (s *LinEqSolver) NextVariableID() int
func NewPoint(s *LinEqSolver) (Point, error)
```

`NewPoint` reserves two consecutive positive IDs: X receives the first, Y the
second. Both remain independent and unknown. It requires a solver constructed
with `NewLinEqSolver`; nil and uninitialized solvers return errors. Construction
failure returns a zero point.

Unlike a box, a free point has no intrinsic equations. Merely querying
`NextVariableID` would let successive unconstrained points select the same IDs.
`ReserveVariables` advances the solver's existing high-water mark immediately,
without submitting equations or creating solved values. It invokes neither
resolver callbacks nor capsule harvesting.

The reservation rules are:

- `n` must be positive. Nonpositive counts return `ErrInvalidVariableCount`.
- The complete range must fit within positive `int` IDs. Otherwise the call
  returns `ErrVariableIDsExhausted`, without integer overflow or partial reservation.
- Any failure returns ID zero and leaves the high-water mark unchanged.
- Successful reservations remain consumed for the solver's lifetime, even if
  their handles are discarded before any equation uses them.
- Reservation and equation submission use one counter. `NextVariableID` returns
  the first ID above both reserved and observed IDs, or zero at exhaustion.
- Operations on one mutable solver must be sequential. Concurrent cloning and
  rebinding may read an unchanged base. Independent solvers can run concurrently
  and reuse the same numeric IDs.

Existing submission rules remain: `AddEq` and `AddEqs` observe positive raw keys
before simplification, including zero-coefficient terms and rejected equations.
`AddEqs` observes the entire batch before processing it. A failed submission may
therefore advance the high-water mark, unlike a failed reservation. Manually
assigned IDs must respect ranges already in use; an unsubmitted polynomial is
not itself a reservation.

Boxes still introduce all eight IDs through their alignment equations and need
no separate reservation. Interleaved construction in a fresh solver gives:

| Construction | IDs | Following `NextVariableID()` |
| --- | --- | ---: |
| First point | 1–2, reserved | 3 |
| Box | 3–10, introduced by alignment equations | 11 |
| Second point | 11–12, reserved | 13 |

## Shared scalar expressions

`LinEqSolver.Clone()` now copies the equation system and allocation state for an
independent trial. `Expr.Rebind(target)` and `Point.Rebind(target)` return new
handles for the same solver or an eligible direct clone; they introduce no
equations or IDs. The source handles remain unchanged. See the
[clone/rebind usage and errors](../polyn/README.md#independent-trials-with-clone-and-rebind).

`polyn.Expr` contains private solver, polynomial, and error state. Its arithmetic
is the shared implementation used by both points and boxes:

| API | Meaning |
| --- | --- |
| `Const(v)` | Solver-independent finite numeric expression |
| `e.Add(f)`, `e.Subtract(f)` | Combine compatible expressions |
| `e.Plus(v)`, `e.Minus(v)` | Add or subtract a numeric constant |
| `e.Times(v)` | Multiply by a numeric constant |
| `e.Evaluate()` | Reduce solved values and dependencies; distinguish known, undetermined, and error |
| `e.Value()` | The same evaluation with error suppression |

The zero expression is invalid; use `Const(0)` for a numeric zero. Invalid
expressions carry errors until submitted or extracted. NaN, infinity, and
nonfinite arithmetic results are rejected. Expressions from different solvers
cannot be combined or submitted together, even if their variable IDs match.
Solver identity survives simplification to zero, including `Times(0)`.

The shared adapter interface is deliberately small:

```go
func (s *LinEqSolver) Variable(id int) Expr
func InvalidExpr(err error) Expr
func (s *LinEqSolver) AddEqualities(pairs ...[2]Expr) error
```

`Variable` references a positive ID within the solver's reserved/observed range.
It does not allocate, reserve, or submit anything. IDs outside that range produce
an expression carrying `ErrInvalidVariableID`. The high-water mark does not
record separate occupancy for gaps; callers remain responsible for manual ID
ownership. Reserve fresh IDs first or reference IDs from submitted equations.

`InvalidExpr` lets an adapter retain its own error without exposing polynomial
storage. A nil error becomes `ErrInvalidExpression`.

`AddEqualities` accepts pairs of left and right expressions. It validates every
input, solver identity, and resulting difference before submitting any equation.
It then submits fresh polynomials through `AddEqs`, protecting immutable
expressions from solver mutation. Invalid input submits nothing; a solver error
can leave a successful prefix effective. An empty list returns an error matching
`ErrEmptyEquationList`. Errors remain inspectable with `errors.Is`.

There is no arbitrary-polynomial wrapping API in this implementation. Low-level
clients can continue using `Polynomial` and `AddEq` directly.

## Point arithmetic

| Operation | Result |
| --- | --- |
| `p.Shifted(v arithm.Pair)` | Numeric translation of both coordinates |
| `p.Add(q Point)` | Coordinatewise sum |
| `p.Subtract(q Point)` | Coordinatewise difference |
| `p.Scaled(k float64)` | Both coordinates multiplied by known scalar k |
| `p.Transformed(m arithm.AT)` | A known affine transform applied to p |

For example, `p.Add(q).Scaled(0.5)` represents the midpoint without allocating
another coordinate pair. As with `arithm.Pair`, points and displacements share
one type; there is no separate point-versus-vector type system.

A numeric affine transformation preserves linearity in the unknown coordinates:

```text
x' = a*x + b*y + tx
y' = c*x + d*y + ty
```

`Transformed` requires exactly nine finite row-major entries and a last row
exactly equal to `[0,0,1]`. Invalid shape or last row carries
`ErrInvalidTransform`; nonfinite entries carry `ErrNonFinite`. The coefficients
are captured when the expression is constructed. Later changes to the `AT`
slice cannot alter the symbolic result. Its coordinate interpretation follows
the supplied matrix and introduces no new axis convention.

A fixed rotation is supported through `arithm.Rotation(angle)`. Unknown rotation
angles, products of unknown coordinates, and general distances between unknown
points exceed this linear model.

## Fluent constraints

```go
func (p Point) Constrain() *PointConstraints
func (c *PointConstraints) At(v arithm.Pair) *PointConstraints
func (c *PointConstraints) Equal(q Point) *PointConstraints
func (c *PointConstraints) X(e Expr) *PointConstraints
func (c *PointConstraints) Y(e Expr) *PointConstraints
func (c *PointConstraints) Err() error
```

`Constrain` retains a copy of the target point and starts an independent error
chain. It reserves no variables and submits no equations. Reassigning the
original point's fields afterward cannot retarget the chain. Derived points,
such as midpoints, are valid targets. A constant-only target returns
`ErrUnboundPoint`; constant-only points remain valid right-hand sides.

| Operation | Equations submitted immediately |
| --- | --- |
| `At(v)` | `p.X = v.X()`, `p.Y = v.Y()` |
| `Equal(q)` | `p.X = q.X`, `p.Y = q.Y` |
| `X(e)` | `p.X = e` |
| `Y(e)` | `p.Y = e` |
| `Err()` | None; inspect the first error |

Point `Equal(q)` targets its own point. The existing box chain's
`Equal(lhs, rhs)` continues to relate two scalar expressions. Point `At` accepts
an `arithm.Pair`, while `boxeq.Constraints.At(x, y)` keeps its original signature.

The error behavior matches box chains:

1. Validate the complete operation before any submission. `At` checks both
   numbers; `Equal` checks both points, coordinates, and solver identities.
2. Submit valid equations immediately. There is no `Apply()` or separate
   `Solve()` call.
3. Retain the first validation or solver error. Subsequent operations skip their
   work, although Go still evaluates method arguments.
4. `Err()` is read-only and repeatable. A successful chain may continue after
   inspection; a new chain has independent error state.
5. Equations add requirements. They do not replace earlier constraints.
6. There is no rollback. A contradiction on the second coordinate can leave the
   first coordinate's equation effective. Earlier successful chain operations
   also remain effective. A fresh chain does not reset or repair the solver.

Nil and zero-value chains report `ErrInvalidPoint` without panicking. Invalid
coordinate expressions, incompatible solvers, and nonfinite data retain their
specific errors. Contradictions remain identifiable with
`errors.Is(err, polyn.ErrInconsistentEquation)`.

### Relationships before coordinates are known

The following fragment assumes imports of `fmt`, `arithm`, and `polyn`:

```go
s := polyn.NewLinEqSolver()
p, err := polyn.NewPoint(s)
if err != nil {
    return err
}
q, err := polyn.NewPoint(s)
if err != nil {
    return err
}

// Neither point has numeric coordinates yet.
if err := p.Constrain().Equal(q.Shifted(arithm.P(12, 5))).Err(); err != nil {
    return err
}

// This later requirement determines both points.
if err := q.Constrain().At(arithm.P(88, 30)).Err(); err != nil {
    return err
}
position, err := p.Geometry()
if err != nil {
    return err
}
fmt.Println(position) // (100,35)
```

Before the numeric position arrives, the system retains both relationships
without selecting arbitrary coordinates. Individual requirements are also
possible, for example `p.Constrain().X(q.X.Plus(12)).Y(polyn.Const(35)).Err()`.
Always inspect the final error.

## Extraction and lifetime

```go
func (p Point) Geometry() (arithm.Pair, error)
```

`Geometry` validates and evaluates both coordinates. It returns a detached
numeric pair only when both are valid, finite, and numerically evaluable.
Otherwise it returns a zero pair and an error. `ErrIncompletePoint` identifies
unresolved X and/or Y coordinates; `ErrNonFinite` identifies nonfinite data or
results. A successful `(0,0)` is distinct from the zero result accompanying an
error. Partial information remains available through `p.X.Value()` and
`p.Y.Value()`. Constant-only points can be extracted without a solver.

Evaluation reduces the solver's symbolic dependencies as well as numeric values.
After imposing `p.X + q.X = 10`, `p.Add(q).Scaled(0.5).X.Evaluate()` returns
`(5, true, nil)` even when both original coordinates are unresolved. A derived
point can therefore be extracted independently of its constituent points.
`Expr.Value()` delegates to this checked query and suppresses its error.

`Evaluate()` returns `(0, false, nil)` when free variables remain, or
`(0, false, err)` for an invalid expression/solver association or nonfinite
arithmetic. It assigns no variables and invokes no resolver methods. Concurrent
queries may read an unchanged solver; solver mutations and changes to the shared
epsilon must not overlap them. Reduction uses the existing tolerance and checks
intermediate arithmetic; see the [evaluation contract](../polyn/README.md#inspecting-implied-values).

Numeric pairs contain no solver reference or variable IDs. They can outlive the
solver, points, boxes, and chains. To release a system, discard its symbolic
handles after extracting the geometry. Coordinates still needed for constraints
or extraction must not be marked as capsules through `VariableResolver`.

## Integration with `boxeq`

`boxeq` preserves its source-level API through shared types and a forwarding
constant constructor:

```go
type Expr = polyn.Expr
type Point = polyn.Point

func Const(v float64) Expr {
    return polyn.Const(v)
}
```

`Box.Point(i)` references the corner's existing variables, allocates no new IDs,
and now supports point arithmetic, `Constrain`, and `Geometry` directly. Box
edge, size, center, and scalar-constraint calls retain their signatures.
`boxeq.Constraints` remains the exported box-specific chain.

For `p` and `b` in the same solver:

```go
// Position p below the box's bottom-left corner.
err = p.Constrain().
    Equal(b.Point(2).Shifted(arithm.P(0, 5))).
    Err()
```

This establishes no unit convention. Corner order remains top-left, top-right,
bottom-left, bottom-right, with the box's existing rightward/downward axes.
The eight variables, four alignment equations, dimension-sign policy, and
`SolvedBox` output are unchanged. Border/content geometry and positive frame
heights remain page-layout adapter responsibilities, as described in
[FRAME_CONSTRAINTS.md](FRAME_CONSTRAINTS.md).

Internally, boxes use `Variable`, `InvalidExpr`, and `AddEqualities`; they no
longer access private expression fields. Shared `ErrInvalidExpression`,
`ErrDifferentSolvers`, and `ErrNonFinite` are aliases preserving `errors.Is`
matching across packages. Box-specific errors retain their meanings. In
particular, `boxeq.ErrInvalidPoint` means an invalid corner index and is distinct
from `polyn.ErrInvalidPoint`, which concerns an uninitialized symbolic point.
Diagnostics can be wrapped; use `errors.Is` rather than matching error strings.

## Verification and remaining extensions

[Reservation tests](../polyn/reservation_test.go) cover independent allocation,
raw-equation interaction, invalid counts, exhausted ranges, unchanged state on
reservation failure, and absence of resolver/cleanup activity. [Point tests](../polyn/point_test.go)
cover incremental solving, derived targets, immutable arithmetic, affine
transforms, coordinate validation, error chains, partial solver success, and
extraction. [Integration tests](../boxeq/point_test.go) cover interleaved IDs,
shared types, direct corner constraints, and error compatibility. Existing box
tests continue exercising the original public API.

There is no arbitrary-polynomial wrapper, named constant-point constructor,
separate rotation convenience, or implied-expression query. Constant points can
be written as `Point{X: Const(x), Y: Const(y)}`; rotation is available through
`Transformed`. These additional conveniences can be considered independently
without changing the implemented reservation and ownership contracts.
