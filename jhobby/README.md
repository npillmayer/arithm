# jhobby

`github.com/npillmayer/arithm/jhobby` constructs paths and calculates cubic Bézier
control points using John Hobby's spline interpolation algorithm. Build a path
through your knots, optionally specify tangent, curl, or tension parameters,
then pass the resulting cubic segments to your renderer.

## Build, solve, and extract a segment

This two-knot open path produces a straight cubic segment with default curls
and tensions; no explicit endpoint tangents are needed:

```go
package main

import (
	"fmt"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/jhobby"
)

func main() {
	path := jhobby.Nullpath().
		Knot(arithm.P(0, 0)).Curve().
		Knot(arithm.P(3, 0)).End()
	controls, err := jhobby.FindHobbyControls(path, nil)
	if err != nil {
		panic(err)
	}
	// Cubic order: start, outgoing control, incoming control, end.
	fmt.Println(path.Z(0), controls.PostControl(0).Zap(),
		controls.PreControl(1).Zap(), path.Z(1))
	// (0,0) (1,0) (2,0) (3,0)
}
```

`Nullpath` creates an empty mutable `*Path` and an empty `path.Controls` container.
Builder methods return that same path. Neither `End` nor `Cycle` calculates
controls. `End` simply returns the path; `Cycle` marks it as closed.

`FindHobbyControls(path, nil)` allocates and returns a separate control container.
It does **not** assign `path.Controls`. To populate the path's existing container,
pass it explicitly:

```go
controls, err := jhobby.FindHobbyControls(path, path.Controls)
```

Check `err` before using results. `MustFindHobbyControls` is a convenience wrapper
that panics on error. Recompute controls after changing the path or its parameters;
builder calls do not invalidate or refresh previously calculated control points.

A two-knot open segment without explicit endpoint directions is straight.
With unit tensions, its controls lie one-third and two-thirds along the chord.
For outgoing tension `t0` and incoming tension `t1`, the control points are
`start + (end-start)/(3*t0)` and `end - (end-start)/(3*t1)`. Explicit endpoint
directions still use the general interpolation calculation and can produce a
curved segment.

## Build curves and closed paths

Alternate knots and join specifications. For example, this closed path has four
knots and four joins:

```go
path := jhobby.Nullpath().
	Knot(arithm.P(1, 1)).Curve().
	Knot(arithm.P(2, 2)).Curve().
	Knot(arithm.P(3, 1)).Curve().
	Knot(arithm.P(2, 0)).Curve().Cycle()
```

Do not repeat the initial knot at the end of a cycle. The closing segment joins
the last stored knot to knot 0.

| Builder API | Meaning |
| --- | --- |
| `Knot(p)`, `SmoothKnot(p)` | Append a knot without explicit tangent or curl constraints |
| `DirKnot(p, dir)` | Append a knot with the given incoming and outgoing tangent direction |
| `CurlKnot(p, pre, post)` | Append a knot with incoming and outgoing curl parameters |
| `Curve()` | Declare a join with default tensions |
| `TensionCurve(out, in)` | Set outgoing tension at the previous knot and incoming tension at the next |
| `Line()` | Set unit curl on either side of a join; see the limitation below |
| `End()`, `Cycle()` | Finish the builder expression as an open or closed path |

Directions are vectors: their angle matters, not their magnitude. Supply finite,
nonzero vectors. `SetPreDir` and `SetPostDir` allow different incoming and outgoing
directions at a knot. Use `SetPreCurl`/`SetPostCurl` and
`SetPreTension`/`SetPostTension` for the corresponding indexed parameters. These
setters can precede the knot they describe; they do not append knots.

The default tension is 1. Higher tension generally pulls controls closer to their
knots. Tension setters clamp finite values to `[0.75, 4]`. `TensionCurve` skips
arguments equal to 1, so it does not reset an earlier nondefault setting; use the
indexed setters to reset explicitly. Negative tension is clamped to 0.75 and does
not implement MetaPost's “at least” convention. Curl defaults to 1 and controls
the behavior at the ends of smooth segments; nondefault curl can split a path
into segments.

`Line` sets curl parameters but does not enforce an independent straight-segment
constraint between arbitrary neighboring curves. It also leaves existing tangent
directions intact. If you require an exact straight segment in a rendered mixed
path, represent that segment explicitly in your renderer. `AppendSubpath` is
currently a placeholder that logs an error and returns the receiver unchanged.

## Consume the cubic controls

For a segment from knot `i` to knot `j`, the four cubic points are:

1. `path.Z(i)` — start point.
2. `controls.PostControl(i)` — control leaving the start.
3. `controls.PreControl(j)` — control approaching the end.
4. `path.Z(j)` — end point.

An open path has `path.N()-1` segments, and a closed path has `path.N()`.
After a successful solve, a renderer can collect them as follows:

```go
count := path.N() - 1
if path.IsCycle() {
	count = path.N()
}
cubics := make([][4]arithm.Pair, 0, count)
for i := 0; i < count; i++ {
	j := (i + 1) % path.N()
	cubics = append(cubics, [4]arithm.Pair{
		path.Z(i), controls.PostControl(i),
		controls.PreControl(j), path.Z(j),
	})
}
```

Indices are zero-based and must be nonnegative. `Z` wraps by the knot count even
for open paths; parameter and control accessors do not wrap. Missing directions
and control points return complex NaN. Default curl and tension accessors return
1. For an open path, the incoming control at the first knot and outgoing control
at the final knot are not needed.

The zero value of `Controls` is usable. Its `SetPreControl` and `SetPostControl`
methods let clients store or adjust control points, but these values are not
constraints passed to the Hobby algorithm; a subsequent solve overwrites
calculated entries. Paths and controls are mutable, share storage when copied,
and require sequential access.

`AsString(path, nil)` formats the knots. `AsString(path, controls)` includes
control points, using `(<unknown>)` for missing entries. This is diagnostic
MetaPost-like text, not a renderer or a guaranteed interchange format.

## Validation and accuracy

`ValidateForSolve` checks geometry without solving. `FindHobbyControls` performs
that check and validates the resulting smooth segments. Use `errors.Is` to
recognize:

| Error | Cause |
| --- | --- |
| `ErrNilPath` | A nil path |
| `ErrTooFewKnots` | Fewer than two knots for an open path or three for a cycle |
| `ErrInvalidKnot` | A knot coordinate is NaN or infinite |
| `ErrDegenerateSegment` | Adjacent knots are at most `1e-7` apart, including the closing join |
| `ErrCycleHasDuplicateTerminalKnot` | A cycle repeats its first knot as the last |

Validation does not check all optional direction, curl, and tension parameters.
Supply finite values. Join methods called before the first knot panic rather
than returning an error. A supplied controls container may be partly filled if
solving fails after processing an earlier segment.

Validation does not check the finiteness of calculated controls; clients that
require finite rendering coordinates should check the controls they consume.

Results can differ slightly from MetaFont's calculations; do not depend on
bit-for-bit agreement. The algorithm follows John D. Hobby's *Smooth, Easy to
Compute Interpolating Splines* (Stanford report STAN-CS-85-1047, 1985) and the
MetaFont treatment in Donald E. Knuth's *Computers & Typesetting*, volumes B and D.
The implementation uses its own spline solver, independent of `polyn`.
