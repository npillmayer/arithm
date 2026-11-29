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
// It aliases polyn.Point, including its arithmetic, constraint, and extraction methods.
type Point = polyn.Point

// SolvedBox is a detached snapshot with no references to a solver or variables.
// Corners are ordered top-left, top-right, bottom-left, bottom-right.
type SolvedBox struct {
	Corners [4]arithm.Pair
}

// NewBox introduces eight fresh IDs and immediately submits four alignment
// equations to s. Use a solver created by polyn.NewLinEqSolver. Construction is
// not transactional if equation submission fails. No global allocation occurs.
// For local corners 0, 1, 2, 3 the equations are x0=x2, x1=x3, y0=y1, y2=y3.
// All eight IDs enter s through these equations; no separate reservation is needed.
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

// Rebind returns a new handle to the corresponding eight coordinates in target.
// The original box is unchanged. No IDs or alignment equations are introduced;
// use this method, rather than NewBox, after cloning a solver.
//
// Target must be this box's solver or its direct clone containing all eight IDs
// at cloning time. An unrelated solver, sibling, ancestor, or indirect descendant
// returns polyn.ErrDifferentSolvers; IDs allocated after the snapshot return
// polyn.ErrVariableNotInClone. Failure returns nil, including ErrInvalidBox for
// a nil/invalid box and polyn.ErrNilSolver or polyn.ErrInvalidSolver for target.
// Start fresh Constraints chains on the returned box.
//
// Rebinding may read an unchanged source for independent trials, but must not
// race mutations of either solver. Use each destination solver sequentially.
func (b *Box) Rebind(target *polyn.LinEqSolver) (*Box, error) {
	if !b.valid() {
		return nil, ErrInvalidBox
	}
	// The eight IDs form a contiguous range. Checking the last coordinate
	// verifies the source identity and that the entire box is in the snapshot.
	if _, err := b.Point(3).Y.Rebind(target); err != nil {
		return nil, err
	}
	return &Box{solver: target, firstID: b.firstID}, nil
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
		return Point{X: polyn.InvalidExpr(err), Y: polyn.InvalidExpr(err)}
	}
	return Point{X: b.solver.Variable(b.firstID + 2*i), Y: b.solver.Variable(b.firstID + 2*i + 1)}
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
// Nonfinite solved coordinates return an error wrapping ErrNonFinite. Successful
// extraction does not check dimension signs or change the solver.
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
