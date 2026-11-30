# Overview of `arithm/polyn`

Inventory date: 2026-11-27. Updated after implementation of the point and box APIs,
dependency-propagation fix, clone/rebind support (2026-11-29), and dependency-aware
expression evaluation (2026-11-30).

`polyn` provides sparse expressions and an incremental solver for systems of
linear equalities. It preserves symbolic dependencies when a system does not
yet determine numeric values. This is a useful foundation for typographic
layout relationships, but bounds, preferences, and discrete layout choices
require additional machinery.

This document records a source and test inventory and subsequent implementation
findings, not a complete correctness or numerical-stability audit. No changes
accompanied the initial scan; the later box implementation and solver fix are
described below and in [BOXES.md](BOXES.md). Shared scalar expressions, symbolic
points, and variable reservation are documented in [POINTS.md](POINTS.md).

## Module inventory

The module is `github.com/npillmayer/arithm` and requires Go 1.27.4. Its direct
dependencies are `schuko` for tracing and `testify` for testing.

| Package | Purpose | Main sources |
| --- | --- | --- |
| `arithm` | Numeric tolerance helpers, 2D points, affine transformations | [arithm.go](../arithm.go) |
| `polyn` | Shared expressions, symbolic points, and incremental linear-equation solving | [polyn.go](../polyn/polyn.go), [lineq.go](../polyn/lineq.go), [expr.go](../polyn/expr.go), [point.go](../polyn/point.go) |
| `boxeq` | Axis-aligned boxes, fluent linear constraints, and numeric geometry extraction | [box.go](../boxeq/box.go), [constraints.go](../boxeq/constraints.go) |
| `jhobby` | Hobby spline interpolation and path construction | [doc.go](../jhobby/doc.go), [solver.go](../jhobby/solver.go) |

`jhobby` uses its own specialized solver; it does not use `polyn` to solve its
spline equations.

`boxeq` introduces constraints immediately through an exported `Constraints`
chain. The chain retains its first error, skips further operations after that
error, and exposes it through a read-only `Err()` method. Successful earlier
operations remain effective. See [BOXES.md](BOXES.md#fluent-constraints) for
per-operation validation, partial-success behavior, and examples.

## Expression representation and arithmetic

A `Polynomial` contains a sparse `map[int]float64`. Key `0` holds the constant
term. In linear-equation usage, positive keys identify independent unknowns:

```text
p = c + a₁·x₁ + a₂·x₂ + …
```

The historical accessor name `Exponents` refers to these stored keys. Key `2`
identifies variable `x₂`, not the square of variable `x₁`.

The main expression operations are:

| API | Role |
| --- | --- |
| `New(c, X{I, C}, ...)` | Construct an expression from a constant and indexed coefficients |
| `NewConstantPolynomial(c)` | Construct a constant expression |
| `SetTerm`, `GetCoeffForTerm`, `GetConstantValue` | Write or inspect coefficients |
| `Exponents`, `TermCount` | Inspect stored keys and term count, including the constant |
| `Add`, `Subtract` | Combine expressions |
| `Multiply` | Multiply expressions when at least one operand is constant |
| `Divide` | Divide by a nonzero constant expression |
| `CopyPolynomial` | Deep-copy the coefficient map |
| `Zap` | Remove coefficients considered zero and retain a constant entry |
| `IsConstant`, `IsVariable`, `IsValid` | Inspect expression form and initialization |
| `String`, `TraceString` | Format expressions with generic or resolved variable names |

Multiplication of two nonconstant expressions returns `ErrNonConstantProduct`.
Division by zero or a nonconstant expression returns `ErrIllegalDivisor`.

Construction through `New` rejects term IDs below one by returning an error
and skipping those terms. `SetTerm` does not enforce the same restriction.
Form checks such as `IsConstant` depend on stored terms, so normalization with
`Zap` matters when zero coefficients have been explicitly stored.

## Solver API and behavior

`NewLinEqSolver` creates a solver. `AddEq` adds one equation and `AddEqs` adds
a sequence of equations. Every supplied expression means `0 = p`.

For example, the relationship `a + b = 6` is represented as:

```go
p, err := polyn.New(6, polyn.X{I: 1, C: -1}, polyn.X{I: 2, C: -1})
```

Adding `2 + 3a - b = 0` then determines `a = 1` and `b = 5`, as covered by
the existing tests.

The solver is inspired by MetaFont, MetaPost, and John D. Ramsdell's Lua
linear-equation solver. It works through substitution and maintains two
internal maps:

- **Dependents:** variables expressed symbolically in terms of other variables.
- **Solved:** variables assigned numeric constants.

When an equation arrives, the solver substitutes known values, selects an
initial pivot, reduces the equation against existing dependencies, propagates
the resulting pivot back through those dependencies, and extracts newly
determined constants. Initial pivot selection prefers a free variable with the
largest absolute coefficient. The initial pivot is retained if it survives
reduction; otherwise another remaining variable is selected. Ascending key
iteration makes coefficient ties favor the lowest variable ID.

An underdetermined system may remain symbolic without an error. A contradiction
that reduces to a nonzero constant equation produces `ErrInconsistentEquation`.
An empty call to `AddEqs` produces `ErrEmptyEquationList`.

### Integration through `VariableResolver`

Clients can install a resolver with `SetVariableResolver`:

```go
type VariableResolver interface {
    GetVariableName(int) string
    SetVariableSolved(int, float64)
    IsCapsule(int) bool
}
```

The resolver provides readable names, receives numeric solution callbacks, and
identifies variables that have gone out of scope. Clients can retain callback
results or query individual solved variables through `Value(id) (float64, bool)`.
The boolean distinguishes an unknown variable from a solved zero.

`NextVariableID()` reports the next ID above all IDs reserved or submitted to that solver,
or zero when the positive `int` range is exhausted. It is a query, not a
reservation. `ReserveVariables(n)` advances the mark without submitting equations;
`NewPoint` uses it to reserve two independent unknown coordinates. Boxes still
introduce their IDs through alignment equations. Index tracking is solver-local and observes raw input
before simplification, including all equations in a failing batch. See
[BOXES.md](BOXES.md#solver-local-index-tracking) for the allocation contract.

`Expr.Evaluate() (float64, bool, error)` reduces an expression against solved
values and dependencies without modifying the solver. For example, if
`y = x + 55`, evaluating `y - x` returns `(55, true, nil)` while both individual
coordinates can remain unknown. Remaining free terms return `(0, false, nil)`;
invalid expressions/associations or nonfinite arithmetic return `(0, false, err)`.
`Expr.Value()` delegates to this query and suppresses errors. `Point.Geometry()`
uses the checked evaluator, including for derived points.

The dependency invariant below permits one expansion per referenced dependent.
Reduction accumulates private coefficients in deterministic variable-ID order,
checks intermediate products and sums, and invokes no resolver methods or
equation-submission paths. It uses the existing absolute tolerance for variable
coefficients and introduces no additional rounding of constants. Concurrent
evaluations may read an unchanged solver; neither solver mutation nor changes to
the shared tolerance may overlap them. No variable IDs are allocated.

The solution collector `getSolvedVars` is private. There is still no exported
structured query for the complete solution, remaining symbolic dependencies,
free variables, or rank. `Dump` prints solver state for debugging.

### Capsule lifecycle

A capsule is a MetaFont-style variable that is no longer directly accessible
to the client but may still participate in dependencies. Capsule harvesting
counts references and removes capsules that occur only once, together with
affected equations. Capsules with multiple references remain relevant.

`AddEqs` delays harvesting until its final equation. This matters when a
temporary variable connects several equations submitted together. Capsule
cleanup is not a general constraint-removal or rollback mechanism.

## Dependency-propagation defect and fix

Box integration tests exposed a loss-of-information defect in the previous
dependency-update routine. Adding a constraint on an already dependent variable
could discard an existing equality and leave a fully determined system
apparently underdetermined. The result depended on equation insertion order.

### Four-variable example

Consider these equations, submitted in order:

```text
a = b
c = d
a = c
a = 10
```

All four variables must equal 10. The old implementation left `d` unresolved
in seven of the 24 insertion orders tested by the regression case.

For the order shown above, after the first three equations the old dependency
representation could be:

```text
a = c
b = a
c = d
```

The old routine built a replacement dependency map while processing equations.
When two expressions competed for the same dependent variable,
`updateDependency` preferred the expression with fewer terms.

Adding `a = 10` derives `c = 10`. Later in the same update, the routine encounters
the existing `c = d`. Since `c = 10` has a shorter right-hand side, the routine
keeps it and drops `c = d`. The remaining dependency map no longer relates `d`
to the solved variables.

Both requirements must survive: `c = 10` together with `c = d` implies `d = 10`.
Choosing either expression instead of combining them loses a constraint.
Changing which expression wins, or accepting equal-length replacements, does
not address that underlying problem.

### New dependency invariant

The replacement `updateDependentVariables` routine in
[lineq.go](../polyn/lineq.go) maintains this invariant:

> Every dependent variable is expressed only in terms of free variables.

Each equation addition propagates information in two directions:

1. **Reduce the incoming equation using existing dependencies.** Substitute
   dependent variables out of the equation, leaving only free variables and
   a constant. Preserve the initially selected pivot if it remains present;
   otherwise choose a remaining variable and isolate it.
2. **Substitute the new pivot back into every existing dependency.** Update
   those right-hand sides and insert the new dependency. Extract numeric
   constants as solved variables through the existing solution-notification
   path.

For the example, the first three equations now produce:

```text
a = d
b = d
c = d
```

Here `d` is free. Substituting `a = d` into the arriving equation `a = 10`
reduces it to `d = 10`. Substituting this back determines all four variables.
There is no competition between two definitions of an existing dependent:
their relationship is accounted for during reduction.

Reduction also explicitly handles constant equations. `0 = 0` is redundant
and preserves the existing dependencies; `0 = nonzero` produces
`ErrInconsistentEquation`, subject to the existing numerical tolerance.

### Impact on incremental solving

| Aspect | Effect of the fix |
| --- | --- |
| Immediate solving | Preserved: each `AddEq` advances the solution immediately. |
| Underdetermined systems | Remain symbolic; free variables receive no arbitrary values. |
| Dependency representation | Can change: right-hand sides refer directly to free variables rather than chains of dependents. |
| Solved-value callbacks | Preserved: variables previously missed by propagation can now produce callbacks when determined. |
| Pivot selection | The initial preferred pivot is retained if it survives reduction; otherwise a remaining variable is selected. |
| Batch submission | `AddEqs` still processes equations sequentially. |
| Rollback | No transactional guarantee was added; a failing batch may already have changed the system. |

The solver remains incremental. It updates the current reduced system without
replaying all original equations. The replacement routine copies dependency
expressions while constructing the updated map and systematically substitutes
through them. Its performance has not been benchmarked.

[dependencies_test.go](../polyn/dependencies_test.go) checks all 24 insertion
orders of the four-variable example, plus a contradiction between symbolic
equalities. All now pass. [box_test.go](../boxeq/box_test.go) also checks that
box relationships can precede numeric dimensions, including proportional
dimensions and centered placement. The existing test suite continues to pass.

These tests establish the repaired propagation cases, not general numerical
order-independence. Coefficients still use `float64`, small terms are removed
using epsilon, and solved values are rounded. Different elimination orders
can still differ numerically, particularly in poorly conditioned systems.

## Implementation considerations

### Ownership and mutation

Copying a `Polynomial` value shares its underlying map. `SetTerm`, `Zap`, and
solver substitution paths can mutate shared storage. In particular, `AddEq`
can change the expression supplied by its caller. Preserve reusable input
expressions with `CopyPolynomial` before submission.

The legacy destructive arithmetic flag does not replace the caller's map. Methods
such as `Add` and `Multiply` use value receivers and assign a replacement map
to the receiver copy. That assignment does not replace the caller's map.
Callers should retain the returned expression rather than assume that the
`destructive` flag updates the original value. The public comments and package
README describe this current behavior.

### Incremental updates and errors

The public API supports adding equations and independently cloning solver state,
but not editing or removing named constraints or rolling back tentative additions.
`AddEqs` is not transactional: equations accepted before an error remain
processed. Internal mutation also means callers should not assume that a
failed addition leaves all previous state untouched. For speculative layout
search, keep an unchanged base and use a new `Clone()` for each trial. Cloning a
failed trial preserves its current state rather than restoring an earlier one.

`Clone()` deep-copies dependencies, solved values, and variable allocation without
inheriting resolver callbacks. `Expr.Rebind`, `Point.Rebind`, and `Box.Rebind`
obtain corresponding handles in the same solver or a direct clone containing the
referenced IDs at snapshot time. Rebinding changes no equations or IDs. Concurrent
cloning and rebinding may read an unchanged source; each mutable trial requires
sequential access. See the [usage example](../polyn/README.md#independent-trials-with-clone-and-rebind)
and the [clone/rebind contract](FRAME_CONSTRAINTS_PLAN.md#cloning-and-corresponding-handles).

### Numerical policy

Coefficients and solutions use `float64`. The module-wide mutable
`arithm.Epsilon` defaults to `1e-7` and supplies an absolute zero tolerance.
Small coefficients are discarded, and solved values are rounded to multiples
of epsilon.

There is no per-solver tolerance configuration, relative-error policy,
conditioning estimate, or residual report. Layout units and coefficient
scaling therefore matter. The inventory did not establish behavior for badly
conditioned systems or nonfinite coefficients.

### Scale and observability

The implementation repeatedly scans equation maps and sorts keys for
deterministic traversal. Capsule cleanup includes a comment acknowledging its
inefficiency and the original expectation of small simultaneous systems.
There are no benchmarks establishing practical size limits.

Errors identify a reduced inconsistent equation, but the API does not retain
named source constraints or provide conflict explanations tied to layout
objects.

## Implications for typographic page layout

Relationships directly expressible with the current solver include fixed
alignments, dimensions, offsets, proportions with known coefficients, and sums
of widths or heights. For example:

```text
left margin + column width + gutter + column width + right margin = page width
bottom = top + height
caption left = figure left
```

The following capabilities are absent:

- Inequalities and variable bounds, such as minimum spacing or maximum width.
- Soft constraints, priorities, preferred values, and objective functions.
- Automatic selection of a preferred solution for an underdetermined system.
- Discrete decisions such as line breaks, page breaks, or alternative placements.
- Nonlinear relationships involving products of unknowns.
- Public constraint editing, removal, and speculative rollback.

The next design discussion should distinguish mandatory equalities, bounds,
preferences, and discrete choices in the intended layout problem. That will
determine which work belongs in `polyn` and which requires an additional
constraint or search layer. This inventory does not select an extension
algorithm.

## Verification baseline

The following commands passed during the initial inventory, after the box
implementation and dependency-propagation fix, and after the switch to
immediate fluent operations with chain-local errors:

```sh
go test ./... -count=1 -cover
go vet ./...
```

| Package | Initial inventory coverage | Latest measured coverage |
| --- | ---: | ---: |
| `arithm` | 65.9% | 65.9% |
| `polyn` | 88.4% | 91.2% |
| `jhobby` | 89.4% | 89.4% |
| `boxeq` | Not yet present | 94.4% |

The 38 tests in [lineq_test.go](../polyn/lineq_test.go) cover expression
arithmetic, substitution, partial and complete solving, contradictions,
deterministic ordering, and capsule cleanup. Some tests check only selected
values or variable presence. Passing tests and statement coverage do not
establish correctness for arbitrary equation systems.

Additional tests in [variables_test.go](../polyn/variables_test.go) cover index
tracking and value lookup; the dependency and box regressions are described
above. No benchmark or fuzz functions were found. Broader numerical behavior,
equation-order robustness beyond the tested cases, mutation after failure, and
speculative reuse remain areas for targeted validation if required by the
forthcoming layout problem.
