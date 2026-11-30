# Box API

Implemented in `boxeq` and `polyn`, 2026-11-27. See
[POLYN_OVERVIEW.md](POLYN_OVERVIEW.md) for the earlier solver inventory and
[example_test.go](../boxeq/example_test.go) for a runnable usage example.

## Scope and ownership

A box is an axis-aligned rectangle represented by four points and therefore
eight scalar variables. Creating a box also introduces its four alignment
equations into a particular `polyn.LinEqSolver`.

There is no global model, box registry, variable registry, or index allocator.
Each solver has its own variable namespace and lifetime. Many independent
systems can coexist and be discarded after their geometry has been extracted.

The ownership is:

```text
LinEqSolver
  owns equations, solved values, and solver-local index tracking

Box
  references one solver and its own eight scalar variable IDs

SolvedBox
  contains four numeric points and no solver reference
```

`boxeq` is the layer above `polyn`. There is only one box kind: an aligned
rectangle. No general quadrilateral mode or explicit
`AxisAligned` call is needed.

## Solver-local index tracking

`polyn` does not require variables to be declared before they appear in
equations. The four alignment equations mention all eight scalar IDs, so
submitting those equations already introduces the box's variables.

`ReserveVariables` is therefore not required for box construction. The remaining
requirement is choosing unused IDs.

Each `LinEqSolver` tracks a high-water mark:

- Initially it is zero. ID zero remains reserved for the constant term.
- Every incoming equation advances it to the greatest positive term ID seen.
- `ReserveVariables(n)` also advances it, allowing standalone points to obtain
  IDs before submitting equations. Boxes still rely on their alignment equations.
- IDs must be inspected before `Zap`, substitution, or elimination can remove
  terms. Ordinary `AddEq` and `AddEqs` calls participate, not just box creation.
- The mark never decreases, even if a variable is solved or removed through
  capsule cleanup. Gaps are not reused during that solver's lifetime.
- The next available ID is the high-water mark plus one.

The solver exposes:

```go
// In package polyn.
func (s *LinEqSolver) NextVariableID() int
```

This returns zero when the positive `int` range is exhausted. Otherwise it is
a query, not a reservation. `NewBox` reads it, chooses eight consecutive
IDs, and immediately adds its alignment equations. Those submissions advance
the mark. No separate registration step occurs.

The failure policy is conservative: IDs observed during submission remain
consumed even if submission fails. `AddEqs` inspects all supplied equations
before processing the batch, including equations after one that may fail.
This keeps allocation independent of subsequent simplification and avoids
reusing IDs from a failed batch.

Index selection and insertion assume sequential access to a given solver. A
read of `NextVariableID` followed by insertion is not a concurrent allocation
protocol. Separate solvers have independent counters and may reuse the same
numeric IDs. IDs in expressions that have not yet been submitted are not known
to the solver; clients mixing manually assigned IDs and boxes must respect this
boundary. Construction detects integer-range exhaustion before computing the
eight IDs and returns `ErrVariableIDsExhausted` if fewer than eight remain.

## Box construction and automatic alignment

For an independent trial of existing boxes, use `LinEqSolver.Clone()` followed
by `Box.Rebind(trial)`. Rebinding obtains the same coordinates in an eligible
direct clone without adding IDs or alignment equations. `NewBox` instead creates
another rectangle. See the [clone/rebind example and restrictions](../boxeq/README.md#clone-a-system-and-rebind-its-boxes).

```go
s := polyn.NewLinEqSolver()

figure, err := boxeq.NewBox(s)
if err != nil {
    return err
}
caption, err := boxeq.NewBox(s)
if err != nil {
    return err
}
```

`NewBox` performs four steps:

1. Obtain the solver's next available ID.
2. Assign eight IDs to four point handles.
3. Submit four alignment equations through `AddEqs`.
4. Return a box handle if submission succeeds.

The local corner order is row-major. With `k` the first scalar ID:

| Local corner | Meaning | X variable ID | Y variable ID |
| --- | --- | ---: | ---: |
| 0 | Top-left | `k` | `k+1` |
| 1 | Top-right | `k+2` | `k+3` |
| 2 | Bottom-left | `k+4` | `k+5` |
| 3 | Bottom-right | `k+6` | `k+7` |

Corner indices are local positions within a box, not polynomial variable IDs.
`X` and `Y` always have distinct IDs in the same scalar namespace. A low-level
accessor such as `box.Point(0)` can expose a point handle with `X` and `Y`
expressions without requiring callers to calculate IDs themselves.

Using local corner notation, construction inserts:

```text
0 = x₀ - x₂       left edge
0 = x₁ - x₃       right edge
0 = y₀ - y₁       top edge
0 = y₂ - y₃       bottom edge
```

These equations introduce all eight variables while leaving four degrees of
freedom. The solver may represent four variables as dependents of the other
four; it need not retain eight separate variable records.

The coordinate convention is X increasing to the right and Y increasing
downward. Accordingly:

```text
left    = x₀          right   = x₁
top     = y₀          bottom  = y₂
width   = right - left
height  = bottom - top
centerX = (left + right) / 2
centerY = (top + bottom) / 2
```

Alignment alone does not enforce positive width or height. Without additional
bounds, the system can admit collapsed or inverted rectangles. This API does
not include an inequality solver.

## Fluent constraints

Box accessors produce symbolic linear expressions. `Constrain()` returns an
exported `*boxeq.Constraints` with private fields holding the box and this
chain's first error. Each fluent operation immediately introduces its equations
if the chain has no error. `Err()` only reads the error; it performs no solving.

```go
err = figure.Constrain().
    At(36, 48).
    Size(240, 160).
    Err()
if err != nil {
    return err
}

err = caption.Constrain().
    Left(figure.Left()).
    Right(figure.Right()).
    Top(figure.Bottom().Plus(8)).
    Height(24).
    Err()
if err != nil {
    return err
}
```

Separating the chain from the box avoids Go method-overloading problems:
`figure.Left()` gets an expression, while `constraints.Left(expr)` adds an
equality. `Constrain` itself neither submits equations nor allocates coordinate
IDs. Its exported return type can also be named in application helper signatures.

There is no pending equation batch, consumed-chain state, or separate model-wide
`Solve` step. Each operation submits to the existing solver before returning.
Automatic alignment has already been submitted by `NewBox`.

Convenience methods lower to ordinary equalities:

| Chain method | Equations |
| --- | --- |
| `At(x, y)` | `left = x`, `top = y` |
| `Size(w, h)` | `right - left = w`, `bottom - top = h` |
| `Width(w)` | `right - left = w` |
| `Height(h)` | `bottom - top = h` |
| `Left(expr)`, `Right(expr)` | Corresponding horizontal edge equals `expr` |
| `Top(expr)`, `Bottom(expr)` | Corresponding vertical edge equals `expr` |
| `Equal(lhs, rhs)` | `0 = lhs - rhs` |

`At`, `Size`, `Width`, and `Height` take numeric constants;
edge setters and `Equal` take expressions. General relationships use `Equal`:

```go
err = caption.Constrain().
    Equal(caption.Width(), figure.Width().Times(0.8)).
    Equal(caption.CenterX(), figure.CenterX()).
    Err()
```

This is an alternative to constraining both caption edges to the figure edges,
not an additional requirement on that earlier example.

`Const(v)` constructs a solver-independent expression. `Add` and `Subtract`
combine expressions; `Plus` and `Minus` add and subtract numeric constants.
The zero value of `Expr` is invalid; use `Const(0)` for a constant zero.
Expression operations return new expressions without modifying the solver.
Multiplication is by a numeric constant. Constraint operations create fresh
polynomials for submission, accounting for `polyn`'s input mutation behavior.

Expressions retain their solver identity. Relationships involving boxes from
different solvers are rejected, even when their numeric variable IDs happen to
match. Constants are solver-independent. Invalid corner indices, uninitialized
expressions, and nonfinite numeric inputs or expression results also produce
validation errors. Expression arithmetic propagates such errors until an
operation uses the expression and records the error on its chain.

### Stacked boxes with initially unknown heights

The page-layout relationships below are linear equalities:

```text
top(B1) = bottom(B2) + 5
height(B1) + height(B2) + 5 = 600
```

They place B1 below B2 with a gap of 5 and constrain their combined height,
including the gap, to 600. The numeric constants here establish no unit
convention; units are a separate design decision.

For two boxes `b1` and `b2` belonging to the same solver, introduce both
relationships before assigning either individual height:

```go
err = b1.Constrain().
    Top(b2.Bottom().Plus(5)).
    Equal(b1.Height().Add(b2.Height()).Plus(5), boxeq.Const(600)).
    Err()
if err != nil {
    return err
}
```

Both calls take effect immediately, but the system remains underdetermined.
The solver retains the relationships symbolically rather than choosing heights
arbitrarily. Even after fixing B2's top-left corner at `(10, 20)`, aligning the
left edges, and setting both widths to 100, neither individual height is known
and neither box has complete geometry.

A later height requirement resolves the remaining freedom:

```go
err = b2.Constrain().Height(200).Err()
if err != nil {
    return err
}
```

With the position and width constraints above, B2 spans from Y=20 to Y=220.
B1 starts at Y=225, has height 395, and ends at Y=620. Both boxes can now be
extracted with `Geometry()`. The two original equalities hold:
`225 = 220 + 5` and `395 + 200 + 5 = 600`.

`TestStackedBoxesBeforeHeightsAreKnown` in
[box_test.go](../boxeq/box_test.go) verifies the intermediate unknown heights,
incomplete geometry, and the eventual solved coordinates and relationships.

### Error and update semantics

The first validation or solver error is retained on the `Constraints` object.
All later fluent operations on that chain return without validation or solver
submission, preserving the original error. Go still evaluates call arguments
before invoking a method; the chain does not suppress argument evaluation.

`Err()` is read-only and may be called repeatedly. It neither consumes the chain
nor clears its error. A successful chain may continue after inspection:

```go
c := figure.Constrain().At(36, 48) // position is already submitted
if err := c.Err(); err != nil {
    return err
}
c.Size(240, 160) // submitted immediately, using the same chain
if err := c.Err(); err != nil {
    return err
}
geometry, err := figure.Geometry()
```

Starting a new chain on the same box starts with no inherited error. It does
not reset or repair the solver. Nil boxes and uninitialized boxes produce a
chain reporting `ErrInvalidBox`; nil or zero-value `Constraints` also report
that error. A fresh chain with no operations reports nil for a valid box and
has no effect on the system.

Fluent calls add constraints; they do not assign replaceable properties:

```go
err = figure.Constrain().Width(100).Width(120).Height(24).Err()
```

The second width requirement conflicts with the first. The chain retains the
solver error, identifiable with `errors.Is(err, polyn.ErrInconsistentEquation)`,
and skips `Height(24)`. The first width requirement has already taken effect.

Validation is performed for one complete operation before any of its equations
are submitted. In particular, `At(x, y)` validates both coordinates and `Size(w,
h)` validates both dimensions, then each submits its two equations together via
`AddEqs`. Thus `At(10, NaN)` submits neither equation. This does not provide
chain-wide validation: in `At(10, 20).Left(foreignBox.Left())`, the position is
already submitted when the foreign-solver error is detected.

Neither operations nor chains promise transactional rollback. A solver error
inside `At` or `Size` may occur after the first equation has taken effect, and
a failure later in a chain does not undo preceding calls. These are the same
solver limitations as `AddEqs`. Box construction likewise offers no rollback
if its alignment submission fails.

Solved-value callbacks and capsule harvesting now run during each operation's
submission, rather than after a whole chain. `Err()` triggers neither. Box
coordinates must remain non-capsules while they are needed for extraction.

Always inspect `Err()`: omitting it can leave an unnoticed failure after a
successful prefix of constraints. Constraint replacement, removal, and
speculative rollback are outside this API. When layout choices change or a
failure requires abandoning the system, the caller can reconstruct a new
short-lived system from its equations.

## Extraction of solved boxes

A box handle remains symbolic and references its solver. Extraction produces a
detached numeric value:

```go
geometry, err := figure.Geometry()
if err != nil {
    return err
}
```

The result type is:

```go
type SolvedBox struct {
    Corners [4]arithm.Pair // same row-major corner order as Box
}
```

To avoid installing a resolver or maintaining a box registry, a read-only
lookup is available on `polyn.LinEqSolver`:

```go
// In package polyn.
func (s *LinEqSolver) Value(id int) (float64, bool)
```

The boolean reports whether the variable has a numeric solution. An unknown
variable is distinct from a solved value of zero. Lookup does not assign a
default or choose a value for a free variable.

`Geometry` queries all eight IDs and succeeds only when every coordinate is
known. Otherwise it returns an error wrapping `ErrIncompleteBox` that identifies
the unresolved corners, coordinates, and variable IDs. The result is zero on
error, rather than partially filled geometry. The system itself may still be
consistent; additional equations can be submitted before retrying extraction. Low-level
value lookup supports callers interested in partially solved coordinates.
`box.Point(i).X.Value()` and the corresponding Y expression return `(value, known)`
without exposing scalar IDs. `Expr.Evaluate()` reduces symbolic dependencies as
well as solved terms, so a fixed width or height can be known before its endpoint
coordinates. It returns `(value, true, nil)`, `(0, false, nil)` for remaining
freedom, or `(0, false, err)` for invalid/nonfinite results. `Value()` performs
the same query with error suppression. Neither query changes the equations or
assigns variables; full box extraction still requires every corner coordinate.

The existing `VariableResolver` callback mechanism can continue to coexist with
this accessor. Box coordinates must not be designated capsules while callers
still need to extract them, since capsule harvesting can discard their state.

An extracted `SolvedBox` is a snapshot: it contains numeric points, no variable
IDs or solver pointer, and does not change as more equations are added. After
extracting the required geometry, callers can release the solver and all box,
expression, and constraint-chain handles that reference it. Only the numeric boxes need
survive for subsequent page-layout or rendering work.

## Implementation boundary

`polyn` provides solver-local high-water tracking, `NextVariableID`,
`ReserveVariables`, and `Value`, plus the shared `Expr` and `Point` types.
`boxeq.Expr` and `boxeq.Point` are aliases; corner arithmetic and standalone
points interoperate without conversion or extra variables. Boxes use the shared
`Variable`, `InvalidExpr`, and `AddEqualities` adapter interface. Box construction,
alignment, box-specific chains, and `SolvedBox` extraction remain in `boxeq`.
See [POINTS.md](POINTS.md) for the point API and shared-expression contracts.

Implementation tests also exposed an existing dependency-propagation defect:
linking symbolic coordinates before assigning numeric values could lose an
equality. The solver now reduces an incoming equation against existing
dependencies before choosing its final pivot, and substitutes that pivot back
into every dependency. Each dependent RHS contains only free variables. This
preserves relationships regardless of whether box relationships or dimensions
are submitted first.

The regression tests cover all 24 insertion orders of a four-equation linked
coordinate system. Box tests cover both relationship/dimension orders, automatic
alignment, proportional dimensions and centers, solver-local allocation and
exhaustion, per-operation validation before submission, unresolved and zero
coordinates, resolver callbacks, and detached output. Chain tests check immediate
effects, first-error retention, skipped operations after failure, independent
chains, and repeated read-only `Err` inspection.

Box construction requires no separate reservation or global modeling context.
Standalone points use the solver-local reservation API. Constraints remain
linear equalities; the API does not provide inequality solving or rollback.
