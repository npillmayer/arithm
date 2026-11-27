package jhobby

import (
	"math/cmplx"

	"github.com/npillmayer/arithm"
)

// SetPreControl stores the incoming control point for nonnegative knot index i,
// extending the container if necessary. It does not constrain FindHobbyControls.
func (ctrls *Controls) SetPreControl(i int, c arithm.Pair) {
	ctrls.prec = extendC(ctrls.prec, i, arithm.Pair(cmplx.NaN()))
	ctrls.prec[i] = c
}

// SetPostControl stores the outgoing control point for nonnegative knot index i,
// extending the container if necessary. It does not constrain FindHobbyControls.
func (ctrls *Controls) SetPostControl(i int, c arithm.Pair) {
	ctrls.postc = extendC(ctrls.postc, i, arithm.Pair(cmplx.NaN()))
	ctrls.postc[i] = c
}

// PreControl returns the incoming control point for nonnegative knot index i,
// or a complex NaN if no entry is stored. Indices do not wrap on closed paths.
func (ctrls *Controls) PreControl(i int) arithm.Pair {
	return getC(ctrls.prec, i, arithm.Pair(cmplx.NaN()))
}

// PostControl returns the outgoing control point for nonnegative knot index i,
// or a complex NaN if no entry is stored. Indices do not wrap on closed paths.
func (ctrls *Controls) PostControl(i int) arithm.Pair {
	return getC(ctrls.postc, i, arithm.Pair(cmplx.NaN()))
}
