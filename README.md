# arithm

`github.com/npillmayer/arithm` provides geometry and linear arithmetic for
typesetting and graphics. The module requires Go 1.27.4.

| Package | Use it for |
| --- | --- |
| [`arithm`](#points-and-transformations) | Points, vectors, affine transforms, and numeric tolerance helpers |
| [`polyn`](polyn/README.md) | Shared expressions, symbolic points, incremental linear equations, and independent solver clones |
| [`boxeq`](boxeq/README.md) | Symbolic rectangles, fluent equalities, and solved rectangle extraction |
| [`jhobby`](jhobby/README.md) | Paths and cubic Bézier controls calculated by Hobby interpolation |

Install the module with `go get github.com/npillmayer/arithm`. Import only the
packages needed by your application. Each package's README explains its public
API; `go doc` provides the reference documentation.

For independent constraint trials, use `LinEqSolver.Clone()` and rebind the
expressions, points, or boxes you need with `Rebind(trial)`. See the
[solver trial example](polyn/README.md#independent-trials-with-clone-and-rebind)
and [box trial example](boxeq/README.md#clone-a-system-and-rebind-its-boxes).

`Expr.Evaluate()` inspects values implied by the current equations, including
fixed differences between unknown coordinates. It distinguishes a known value,
remaining freedom, and errors without changing the solver. `Value()` performs
the same query with error suppression. See [implied-value inspection](polyn/README.md#inspecting-implied-values).

## Points and transformations

The root package represents points and vectors as `Pair`, a `complex128`-based
value. `P(x, y)` constructs one; `X()`, `Y()`, and `F()` extract its coordinates.
The zero value is `(0,0)`. Coordinate units are chosen by the caller.

```go
package main

import (
	"fmt"
	"math"

	"github.com/npillmayer/arithm"
)

func main() {
	p := arithm.P(2, 1)
	fmt.Println(p.Shifted(arithm.P(3, -1))) // (5,0)
	fmt.Println(p.Scaled(2))               // (4,2)

	// Combine applies the receiver first, then its argument.
	m := arithm.Translation(arithm.P(3, 0)).
		Combine(arithm.Rotation(math.Pi / 2))
	q := m.Transform(p)
	fmt.Printf("(%.0f,%.0f)\n", q.X(), q.Y()) // (-1,5), rounded for display
}
```

Point operations return new values. Addition and subtraction also work directly
on `Pair` values. Use `Scaled`, `XScaled`, and `YScaled` for coordinate scaling;
multiplying two `Pair` values performs complex multiplication, not componentwise
scaling. `Rotated(theta)` rotates about the origin; `Rotatedaround(center, theta)`
rotates about another point. Angles are radians and positive rotation is
counterclockwise when Y increases upward. `Deg2Rad` is a conversion factor for
degrees.

`AT` stores a 3×3 affine matrix as nine row-major values. Construct it with
`Identity`, `Translation`, or `Rotation`; its zero value is not a usable matrix.
`m.Combine(n)` computes `n*m`, applying `m` before `n`, and allocates a new matrix.
`Transform` treats its input as a point, so translation affects it. Assignment of
an `AT` shares its underlying slice; use an explicit slice copy if you intend to
edit matrix entries independently.

## Floating-point behavior

| API | Behavior |
| --- | --- |
| `Is0(n)` | Tests `abs(n) <= Epsilon` |
| `Is1(n)` | Tests `abs(1-n) <= Epsilon` |
| `Zap(n)` | Replaces near-zero values with zero |
| `Round(n)` | Rounds to a multiple of `Epsilon` |
| `p.Zap()` | Applies `Zap` to both coordinates |
| `p.Equal(q)` | Compares coordinates with tolerance after normalizing `q` with `Zap` |

`Epsilon` defaults to `1e-7` and is an absolute tolerance. It is a mutable
package-wide setting also used by `polyn` and `boxeq`; avoid changing it during
active calculations. It is not a per-solver option.

The `Pair` transformation methods normalize near-zero coordinates. `AT.Transform`
does not, so call `.Zap()` explicitly when needed. `P` accepts coordinates without
validation. `C2P` logs an error and returns `(0,0)` for a complex NaN or infinity;
it does not return an error value.

## Tracing

Tracing uses the `schuko/tracing` facade. The application installs a
`tracing.TraceSelector`; without one, tracing is silent. Package calls select
their tracer dynamically, so configuration can be installed after package
initialization.

| Package | Selector key |
| --- | --- |
| `arithm` | `arithm` |
| `polyn` (also used by `boxeq`) | `equations` |
| `jhobby` | `graphics` |

For tests, install the testing adapter and clean it up afterward:

```go
teardown := gotestingadapter.QuickConfig(t, "equations")
defer teardown()
```

Import `github.com/npillmayer/schuko/tracing/gotestingadapter` for this helper.
It installs the selector and enables debug tracing. The deprecated
`RedirectTracing` helper does not install a selector. Configuration and teardown
are global: tests using this setup must not run in parallel, and logging
goroutines must finish before teardown.

The module pins its `schuko` dependency in `go.mod`. To test changes in the sibling
checkout, use a Go workspace containing both modules; ordinary module-mode tests
use the pinned version. The workspace toolchain must satisfy both modules' Go
requirements.

## Further reading

- [Linear solver overview and dependency propagation](doc/POLYN_OVERVIEW.md)
- [Box API and relationship examples](doc/BOXES.md)
- [Point API and shared expression contracts](doc/POINTS.md)
- [Page-layout frame decisions](doc/FRAME_CONSTRAINTS.md)
- [Proposed page-layout integration plan](doc/FRAME_CONSTRAINTS_PLAN.md)

The frame documents describe a separate integration; border/content semantics
are handled by the page-layout adapter, not by this module's box API.

From the module directory, run `go test ./...` to check the packages and executable
documentation examples, and `go vet ./...` for static checks.
