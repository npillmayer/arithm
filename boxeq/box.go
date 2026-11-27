// Package boxeq adds axis-aligned boxes and fluent linear constraints to polyn.
// Each box belongs to one solver. Construct boxes with NewBox, introduce
// constraints immediately through Box.Constrain(), inspect the chain's Err(),
// and extract detached numeric points with Geometry.
// Solvers and their associated handles require sequential access.
package boxeq

import (
	"errors"
	"fmt"
	"strings"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/polyn"
)

var (
	// ErrNilSolver indicates that NewBox was given no solver.
	ErrNilSolver = errors.New("boxeq: nil solver")
	// ErrVariableIDsExhausted indicates fewer than eight available positive IDs.
	ErrVariableIDsExhausted = errors.New("boxeq: insufficient variable IDs for a box")
	// ErrInvalidBox indicates a nil box or a box not created by NewBox.
	ErrInvalidBox = errors.New("boxeq: uninitialized box")
	// ErrInvalidPoint indicates an out-of-range local corner index.
	ErrInvalidPoint = errors.New("boxeq: corner index must be between 0 and 3")
	// ErrIncompleteBox indicates that Geometry cannot yet determine all corners.
	ErrIncompleteBox = errors.New("boxeq: box has unresolved coordinates")
)

// Box references eight scalar variables in one solver. Its zero value is invalid;
// use NewBox. Coordinates increase rightward and downward. Alignment does not
// impose positivity of dimensions or prevent collapsed rectangles.
type Box struct {
	solver  *polyn.LinEqSolver
	firstID int
}

// Point holds symbolic coordinates. Corner order is top-left, top-right,
// bottom-left, bottom-right (row-major, not perimeter order).
type Point struct {
	X, Y Expr
}

// SolvedBox is a detached snapshot with no references to a solver or variables.
// Corners are ordered top-left, top-right, bottom-left, bottom-right.
type SolvedBox struct {
	Corners [4]arithm.Pair
}

// NewBox introduces eight fresh IDs and immediately submits four alignment
// equations to s. Use a solver created by polyn.NewLinEqSolver. Construction is
// not transactional if equation submission fails. No global allocation occurs.
func NewBox(s *polyn.LinEqSolver) (*Box, error) {
	if s == nil {
		return nil, ErrNilSolver
	}
	k := s.NextVariableID()
	if k <= 0 || k > int(^uint(0)>>1)-7 {
		return nil, ErrVariableIDsExhausted
	}
	b := &Box{solver: s, firstID: k}
	// x0=x2, x1=x3, y0=y1, y2=y3. Every allocated ID occurs here.
	eqs := make([]polyn.Polynomial, 0, 4)
	for _, pair := range [][2]int{{0, 4}, {2, 6}, {1, 3}, {5, 7}} {
		p := polyn.NewConstantPolynomial(0)
		p.SetTerm(k+pair[0], 1)
		p.SetTerm(k+pair[1], -1)
		eqs = append(eqs, p)
	}
	if _, err := s.AddEqs(eqs); err != nil {
		return nil, fmt.Errorf("boxeq: alignment: %w", err)
	}
	return b, nil
}

func (b *Box) valid() bool {
	return b != nil && b.solver != nil && b.firstID > 0
}

// Point returns a symbolic corner, indexed locally from zero to three.
// Invalid indices produce expressions whose error is retained by a Constraints
// chain when used, and can be inspected through Err.
func (b *Box) Point(i int) Point {
	var err error
	if !b.valid() {
		err = ErrInvalidBox
	} else if i < 0 || i > 3 {
		err = ErrInvalidPoint
	}
	if err != nil {
		return Point{X: Expr{err: err}, Y: Expr{err: err}}
	}
	return Point{X: variable(b.solver, b.firstID+2*i), Y: variable(b.solver, b.firstID+2*i+1)}
}

// Left returns the left edge's X coordinate.
func (b *Box) Left() Expr { return b.Point(0).X }

// Right returns the right edge's X coordinate.
func (b *Box) Right() Expr { return b.Point(1).X }

// Top returns the top edge's Y coordinate.
func (b *Box) Top() Expr { return b.Point(0).Y }

// Bottom returns the bottom edge's Y coordinate.
func (b *Box) Bottom() Expr { return b.Point(2).Y }

// Width returns right minus left.
func (b *Box) Width() Expr { return b.Right().Subtract(b.Left()) }

// Height returns bottom minus top.
func (b *Box) Height() Expr { return b.Bottom().Subtract(b.Top()) }

// CenterX returns the horizontal center.
func (b *Box) CenterX() Expr { return b.Left().Add(b.Right()).Times(0.5) }

// CenterY returns the vertical center.
func (b *Box) CenterY() Expr { return b.Top().Add(b.Bottom()).Times(0.5) }

// Geometry extracts all coordinates. If any are unresolved, it returns a zero
// result and an error wrapping ErrIncompleteBox that identifies the coordinates.
// A consistent partial system can be constrained further and extraction retried.
func (b *Box) Geometry() (SolvedBox, error) {
	if !b.valid() {
		return SolvedBox{}, ErrInvalidBox
	}
	var result SolvedBox
	var missing []string
	for i := range result.Corners {
		var coords [2]float64
		for axis := range coords {
			id := b.firstID + 2*i + axis
			v, known := b.solver.Value(id)
			if !known {
				missing = append(missing, fmt.Sprintf("corner %d %s (variable %d)", i, []string{"X", "Y"}[axis], id))
			} else if !finite(v) {
				return SolvedBox{}, fmt.Errorf("%w: variable %d", ErrNonFinite, id)
			}
			coords[axis] = v
		}
		result.Corners[i] = arithm.P(coords[0], coords[1])
	}
	if len(missing) != 0 {
		return SolvedBox{}, fmt.Errorf("%w: %s", ErrIncompleteBox, strings.Join(missing, ", "))
	}
	return result, nil
}
