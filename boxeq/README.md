# boxeq

`github.com/npillmayer/arithm/boxeq` adds symbolic axis-aligned rectangles to a
`polyn.LinEqSolver`. Create boxes, express relationships before their coordinates
are known, and extract detached numeric geometry when the system determines it.

## Boxes in, constraints, boxes out

```go
package main

import (
	"fmt"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func main() {
	s := polyn.NewLinEqSolver()
	figure, err := boxeq.NewBox(s)
	if err != nil {
		panic(err)
	}
	caption, err := boxeq.NewBox(s)
	if err != nil {
		panic(err)
	}
	// The relationship precedes the figure's numeric dimensions.
	err = caption.Constrain().
		Left(figure.Left()).Right(figure.Right()).
		Top(figure.Bottom().Plus(8)).Height(24).Err()
	if err != nil {
		panic(err)
	}
	if err = figure.Constrain().At(36, 48).Size(240, 160).Err(); err != nil {
		panic(err)
	}
	geometry, err := caption.Geometry()
	if err != nil {
		panic(err)
	}
	fmt.Println(geometry.Corners)
	// [(36,216) (276,216) (36,240) (276,240)]
}
```

Each `NewBox` takes the next eight scalar IDs from its solver and immediately
introduces four alignment equations. There is no global box or variable
registry, and no separate reservation is needed: the alignment equations
mention all eight IDs.

Local corners use **row-major order**, which differs from perimeter order:

| Local index | Corner | Scalar IDs if the first ID is `k` |
| --- | --- | --- |
| 0 | Top-left | `k`, `k+1` |
| 1 | Top-right | `k+2`, `k+3` |
| 2 | Bottom-left | `k+4`, `k+5` |
| 3 | Bottom-right | `k+6`, `k+7` |

The equations are `x0=x2`, `x1=x3`, `y0=y1`, and `y2=y3`. Coordinates increase
rightward and downward. The package prescribes neither units nor border/content
semantics. Alignment alone allows zero or negative width and height; application
rules such as strictly positive frame heights belong to the client adapter.

## Expressions and fluent operations

Box accessors return immutable `Expr` values without submitting equations:

| API | Expression |
| --- | --- |
| `b.Point(i).X`, `b.Point(i).Y` | A corner's scalar coordinates, for `i` from 0 to 3 |
| `b.Left()`, `b.Right()`, `b.Top()`, `b.Bottom()` | Edge coordinates |
| `b.Width()`, `b.Height()` | Right minus left; bottom minus top |
| `b.CenterX()`, `b.CenterY()` | Averages of opposite edges |
| `boxeq.Const(v)` | A solver-independent constant |

Use `Add` and `Subtract` to combine expressions, `Plus` and `Minus` to add or
subtract constants, and `Times` to multiply by a constant. Expressions involving
boxes must belong to the same solver. Even `expr.Times(0)` retains its solver
identity. Multiplication of two variable expressions is outside this linear API.

`b.Constrain()` starts a `*Constraints` chain:

| Operation | Equation(s) submitted immediately |
| --- | --- |
| `At(x, y)` | Left = x; top = y |
| `Size(w, h)` | Width = w; height = h |
| `Width(w)`, `Height(h)` | A numeric dimension |
| `Left(e)`, `Right(e)`, `Top(e)`, `Bottom(e)` | An edge equals expression e |
| `Equal(lhs, rhs)` | Any equality between compatible expressions |
| `Err()` | No equation; returns the chain's first error |

For relationships involving unknown heights, use `Equal`. Given `b1` and `b2`
in the same solver, these calls express `top(b1)=bottom(b2)+5` and
`height(b1)+height(b2)+5=600` without fixing either height first:

```go
err := b1.Constrain().
	Top(b2.Bottom().Plus(5)).
	Equal(b1.Height().Add(b2.Height()).Plus(5), boxeq.Const(600)).Err()
```

After checking `err`, supplying `b2.Constrain().Height(200).Err()` determines the
height relationship `height(b1)=395`. Positions and widths still need enough
independent equations before complete geometry can be extracted. The
[box API document](../doc/BOXES.md) and tests include this staged-solving case.

## Shared points

`Expr` and `Point` alias `polyn.Expr` and `polyn.Point`. Standalone points from
`polyn.NewPoint(s)` share the solver's ID namespace with boxes. For a point `p`
and box `b` in the same solver, a relationship can be introduced directly:

```go
err := p.Constrain().Equal(b.Point(2).Shifted(arithm.P(0, 5))).Err()
```

Corner access reserves no new variables. A corner also supports its own point
chain, for example `b.Point(0).Constrain().At(arithm.P(10, 20)).Err()`.
Box methods and rectangle alignment are unchanged. The point chain's `At`
takes a `Pair`; the box chain's `At(x, y)` still takes two numbers. See
[POINTS.md](../doc/POINTS.md) for the shared API.

## Clone a system and rebind its boxes

Use `base.Clone()` for an independent trial, then `box.Rebind(trial)` for each
box you need. Rebinding returns a new handle to the existing cloned coordinates;
it does not add variables or alignment equations. Calling `NewBox(trial)` would
introduce another rectangle.

This example keeps both heights unknown in the base and tries two notes heights:

```go
base := polyn.NewLinEqSolver()
main, err := boxeq.NewBox(base)
if err != nil {
    panic(err)
}
notes, err := boxeq.NewBox(base)
if err != nil {
    panic(err)
}
if err := main.Constrain().At(10, 40).Width(100).Err(); err != nil {
    panic(err)
}
err = notes.Constrain().Left(main.Left()).Right(main.Right()).
    Bottom(boxeq.Const(640)).Top(main.Bottom().Plus(5)).Err()
if err != nil {
    panic(err)
}
for _, height := range []float64{85, 145} {
    trial, err := base.Clone()
    if err != nil {
        panic(err)
    }
    trialMain, err := main.Rebind(trial)
    if err != nil {
        panic(err)
    }
    trialNotes, err := notes.Rebind(trial)
    if err != nil {
        panic(err)
    }
    if err := trialNotes.Constrain().Height(height).Err(); err != nil {
        panic(err)
    }
    geometry, err := trialMain.Geometry()
    if err != nil {
        panic(err)
    }
    mainHeight := geometry.Corners[2].Y() - geometry.Corners[0].Y()
    fmt.Printf("notes %.0f -> main %.0f\n", height, mainHeight)
}
// notes 85 -> main 510
// notes 145 -> main 450
```

The base and its original boxes remain partially solved. A new `Constrain()`
chain on a rebound box has its own error state. Cloning preserves all equations
already in the base, so do not fix preferred heights there if trials need to
choose different ones.

Rebinding accepts the same solver or a **direct clone** containing all eight box
IDs at the time of copying. Unrelated solvers, sibling clones, ancestors, and
indirect descendants return `polyn.ErrDifferentSolvers`. To clone a trial again,
rebind that trial's box handles to the new branch. A box introduced after the
snapshot returns `polyn.ErrVariableNotInClone`, even if the clone has since
allocated those numeric IDs for another box.

`Rebind` returns nil and an error on failure. A nil/invalid box reports
`boxeq.ErrInvalidBox`; a nil/uninitialized target reports `polyn.ErrNilSolver` or
`polyn.ErrInvalidSolver`. Failure changes neither solver nor the original handle.
Expressions and corner points also support `Rebind`; the shared rules are in the
[polyn README](../polyn/README.md#independent-trials-with-clone-and-rebind).

## Error and lifetime semantics

Operations execute when called. `Err()` only inspects the chain; there is no
`Apply` step. Each chain retains its first error and skips subsequent operations.
Go still evaluates method arguments. A successful chain can be continued after
checking `Err`, and another `Constrain()` call starts an independent error chain.

Constraints add equations; they do not assign or replace values. For example,
adding `Height(20)` after `Height(10)` is a contradiction. Successful earlier
operations are not rolled back. `At` and `Size` validate both inputs before
submitting either equation, but a solver error during submission can still leave
a partial result. Discard a failed trial and clone an unchanged base for another
attempt; cloning the failed trial itself does not undo its equations.

Use `errors.Is` to recognize errors such as `ErrDifferentSolvers`,
`ErrInvalidPoint`, `ErrNonFinite`, or a wrapped `polyn.ErrInconsistentEquation`.
Invalid expressions retain their error until used in a constraint chain. Zero
values of `Box`, `Expr`, and `Constraints` are invalid; construct them with
`NewBox`, expression accessors or `Const`, and `Constrain` respectively.

`Geometry()` returns all four corners or a zero result with an error. An error
wrapping `ErrIncompleteBox` identifies unresolved coordinates; add more equations
and retry. Nonfinite solved coordinates are also rejected. A returned `SolvedBox`
contains only numeric points and remains usable after solver and box handles
are discarded.

`Expr.Evaluate()` reduces dependencies as well as solved values. For example:

```go
if err := b.Constrain().Height(55).Err(); err != nil {
    return err
}
height, known, err := b.Height().Evaluate() // 55, true, nil
```

This can determine the height while both `b.Top()` and `b.Bottom()` remain
unknown. `Geometry()` still requires all corner coordinates. Evaluation returns
`(0, false, nil)` for remaining freedom and `(0, false, err)` for invalid or
nonfinite results. `Value()` delegates to it and suppresses errors. Both queries
are read-only and use the solver's existing numerical tolerance; see
[implied-value inspection](../polyn/README.md#inspecting-implied-values).

Operations on one mutable solver and its handles must be sequential. Concurrent
cloning and rebinding for independent trials may read an unchanged base; neither
operation may race mutations of an involved solver. Independent clones can run
concurrently. Clones do not inherit resolver callbacks. For the underlying ID,
tolerance, and submission behavior, see the [polyn README](../polyn/README.md).
