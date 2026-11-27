package jhobby

import (
	"math/cmplx"

	"github.com/npillmayer/arithm"
)

func newSkeletonPath(points []arithm.Pair) *Path {
	path := &Path{}
	path.points = make([]arithm.Pair, len(points), len(points)*2)
	path.predirs = make([]arithm.Pair, len(points), len(points)*2)
	path.postdirs = make([]arithm.Pair, len(points), len(points)*2)
	path.curls = make([]arithm.Pair, len(points), len(points)*2)
	path.tensions = make([]arithm.Pair, len(points), len(points)*2)
	for i, pt := range points {
		path.points[i] = pt // TODO: initialize all arrays
	}
	path.Controls = &Controls{}
	return path
}

// Nullpath creates an empty mutable path with an empty Controls container.
// Extend it by alternating knots and joins, then call End or Cycle:
//
//	path := jhobby.Nullpath().
//		Knot(arithm.P(0, 0)).Curve().
//		Knot(arithm.P(3, 2)).Line().
//		Knot(arithm.P(5, 2.5)).Curve().Cycle()
//
// Neither End nor Cycle computes control points. Call FindHobbyControls
// separately, passing path.Controls to fill the path's container or nil to
// allocate a separate one.
func Nullpath() *Path {
	return newSkeletonPath(nil)
}

// End returns path unchanged as a convenient end to an open-path builder chain.
// It does not validate, solve, or reopen a path previously closed with Cycle.
func (path *Path) End() *Path {
	return path
}

// Cycle marks path as closed and returns it. The closing join runs from the last
// knot to the first; do not append a duplicate of the first knot. Control points
// are computed separately with FindHobbyControls.
func (path *Path) Cycle() *Path {
	path.cycle = true
	return path
}

// Knot appends a smooth knot at pr and returns path. It is equivalent to SmoothKnot.
func (path *Path) Knot(pr arithm.Pair) *Path {
	return path.SmoothKnot(pr)
}

// SmoothKnot appends a knot at p without explicit direction or curl constraints.
func (path *Path) SmoothKnot(p arithm.Pair) *Path {
	path.points = append(path.points, p)
	return path
}

// CurlKnot appends a knot at p with incoming and outgoing curl parameters.
// The default curl is 1. Curl controls boundary behavior when a smooth segment
// ends at the knot; nondefault curl can split a path into separate segments.
func (path *Path) CurlKnot(p arithm.Pair, precurl, postcurl float64) *Path {
	path.points = append(path.points, p)
	path.SetPreCurl(path.N()-1, precurl)
	path.SetPostCurl(path.N()-1, postcurl)
	return path
}

// DirKnot appends a knot at p with incoming and outgoing tangent direction dir.
// Supply a finite nonzero vector; its angle, not its magnitude, sets the direction.
func (path *Path) DirKnot(p arithm.Pair, dir arithm.Pair) *Path {
	path.points = append(path.points, p)
	path.SetPreDir(path.N()-1, dir)
	path.SetPostDir(path.N()-1, dir)
	return path
}

// Line sets unit outgoing curl at the last knot and incoming curl at the next
// knot, expressing a straight join in the builder. Call it between knots.
// It panics if path has no knots. It does not clear explicit tangent directions
// or guarantee a straight segment between arbitrary neighboring curves.
func (path *Path) Line() *Path {
	if path.N() == 0 {
		panic("cannot add line to empty path")
	}
	path.SetPostCurl(path.N()-1, 1.0)
	path.SetPreCurl(path.N(), 1.0)
	return path
}

// Curve declares a smooth join to the next knot, with default tensions of 1.
// It is equivalent to TensionCurve(1, 1) and panics if path has no knots.
// It does not reset previously stored join parameters.
func (path *Path) Curve() *Path {
	if path.N() == 0 {
		panic("cannot add curve to empty path")
	}
	path.TensionCurve(1.0, 1.0)
	return path
}

// TensionCurve sets the outgoing tension t1 at the last knot and the incoming
// tension t2 at the next knot. Values other than 1 are stored after clamping to
// [0.75, 4]; a value of 1 leaves any existing setting unchanged. It panics if path
// has no knots. Negative values are clamped to 0.75; MetaPost's negative
// "at least" tension convention is not supported.
func (path *Path) TensionCurve(t1, t2 float64) *Path {
	if path.N() == 0 {
		panic("cannot add curve to empty path")
	}
	if t1 != 1.0 {
		path.SetPostTension(path.N()-1, t1)
	}
	if t2 != 1.0 {
		path.SetPreTension(path.N(), t2)
	}
	return path
}

// AppendSubpath is a placeholder for concatenating paths at an overlapping knot.
// It currently logs an error and returns path unchanged; sp is not appended.
func (path *Path) AppendSubpath(sp *Path) *Path {
	tracer().Errorf("AppendSubpath not yet implemented")
	return path
}

// SetPreDir sets the incoming tangent direction at knot i and returns path.
// Use a nonnegative index and a finite nonzero vector. The setter can precede
// appending the knot; it does not add a knot itself.
func (path *Path) SetPreDir(i int, dir arithm.Pair) *Path {
	path.predirs = extendC(path.predirs, i, arithm.Pair(cmplx.NaN()))
	path.predirs[i] = dir
	return path
}

// SetPostDir sets the outgoing tangent direction at knot i and returns path.
// Index and direction requirements are the same as for SetPreDir.
func (path *Path) SetPostDir(i int, dir arithm.Pair) *Path {
	path.postdirs = extendC(path.postdirs, i, arithm.Pair(cmplx.NaN()))
	path.postdirs[i] = dir
	return path
}

// SetPreCurl sets the incoming curl at nonnegative knot index i and returns path.
// The default curl is 1. It does not add a knot.
func (path *Path) SetPreCurl(i int, curl float64) *Path {
	path.curls = extendC(path.curls, i, 1+1i)
	c := path.curls[i]
	post := imag(c)
	path.curls[i] = arithm.P(curl, post)
	return path
}

// SetPostCurl sets the outgoing curl at nonnegative knot index i and returns path.
// The default curl is 1. It does not add a knot.
func (path *Path) SetPostCurl(i int, curl float64) *Path {
	path.curls = extendC(path.curls, i, 1+1i)
	c := path.curls[i]
	pre := real(c)
	path.curls[i] = arithm.P(pre, curl)
	return path
}

// SetPreTension sets the incoming tension at nonnegative knot index i, clamping
// finite values to [0.75, 4]. Negative values become 0.75, not an "at least"
// constraint. The default is 1. This method does not add a knot.
func (path *Path) SetPreTension(i int, tension float64) *Path {
	path.tensions = extendC(path.tensions, i, 1+1i)
	t := path.tensions[i]
	post := imag(t)
	pretension := tension
	if pretension < 0.75 {
		pretension = 0.75
	} else if pretension > 4.0 {
		pretension = 4.0
	}
	path.tensions[i] = arithm.P(pretension, post)
	return path
}

// SetPostTension sets the outgoing tension at nonnegative knot index i, clamping
// finite values to [0.75, 4]. Negative values become 0.75, not an "at least"
// constraint. The default is 1. This method does not add a knot.
func (path *Path) SetPostTension(i int, tension float64) *Path {
	path.tensions = extendC(path.tensions, i, 1+1i)
	t := path.tensions[i]
	pre := real(t)
	posttension := tension
	if posttension < 0.75 {
		posttension = 0.75
	} else if posttension > 4.0 {
		posttension = 4.0
	}
	path.tensions[i] = arithm.P(pre, posttension)
	return path
}

// IsCycle reports whether Cycle has marked path as closed.
func (path *Path) IsCycle() bool {
	return path.cycle
}

// N returns the number of stored knots. A closed path stores each knot once;
// the closing connection does not add a knot.
func (path *Path) N() int {
	return len(path.points)
}

// Z returns the knot at index i modulo N, even for an open path.
// Callers must supply a nonnegative index and a nonempty path.
func (path *Path) Z(i int) arithm.Pair {
	if i < 0 || i >= path.N() {
		i = i % path.N()
	}
	z := path.points[i]
	return z
}

// PreDir returns the incoming direction at nonnegative knot index i, or a
// complex NaN if no direction has been set. Property access does not wrap indices.
func (path *Path) PreDir(i int) arithm.Pair {
	return getC(path.predirs, i, arithm.Pair(cmplx.NaN()))
}

// PostDir returns the outgoing direction at nonnegative knot index i, or a
// complex NaN if no direction has been set. Property access does not wrap indices.
func (path *Path) PostDir(i int) arithm.Pair {
	return getC(path.postdirs, i, arithm.Pair(cmplx.NaN()))
}

// PreCurl returns the incoming curl at nonnegative knot index i, defaulting to 1.
func (path *Path) PreCurl(i int) float64 {
	c := getC(path.curls, i, 1+1i)
	return real(c)
}

// PostCurl returns the outgoing curl at nonnegative knot index i, defaulting to 1.
func (path *Path) PostCurl(i int) float64 {
	c := getC(path.curls, i, 1+1i)
	return imag(c)
}

// PreTension returns the incoming tension at nonnegative knot index i, defaulting to 1.
func (path *Path) PreTension(i int) float64 {
	t := getC(path.tensions, i, 1+1i)
	return real(t)
}

// PostTension returns the outgoing tension at nonnegative knot index i, defaulting to 1.
func (path *Path) PostTension(i int) float64 {
	t := getC(path.tensions, i, 1+1i)
	return imag(t)
}
