package polyn

import "github.com/npillmayer/arithm"

// PointConstraints introduces equations immediately and retains its chain's
// first error. Subsequent operations are no-ops after an error; Go still
// evaluates their arguments. Use Point.Constrain and inspect Err. Successful
// equations are not rolled back on a later failure. The zero value is invalid.
type PointConstraints struct {
	point  Point
	solver *LinEqSolver
	err    error
}

// Constrain starts a new error chain targeting a copy of p. Derived points are
// valid targets, but a constant-only point reports ErrUnboundPoint. No variables
// or equations are introduced until a constraint operation is called.
func (p Point) Constrain() *PointConstraints {
	s, err := p.validate()
	if err == nil && s == nil {
		err = ErrUnboundPoint
	}
	return &PointConstraints{point: p, solver: s, err: err}
}

// Err returns the first error without submitting equations or clearing state.
// A successful chain can be continued after inspection. Nil and zero-value
// chains report ErrInvalidPoint.
func (c *PointConstraints) Err() error {
	if c == nil {
		return ErrInvalidPoint
	}
	if c.err != nil {
		return c.err
	}
	if c.solver == nil {
		return ErrInvalidPoint
	}
	return nil
}

func (c *PointConstraints) equalities(pairs ...[2]Expr) *PointConstraints {
	if c.Err() == nil {
		c.err = c.solver.AddEqualities(pairs...)
	}
	return c
}

// At immediately constrains both coordinates to v. Both numeric inputs are
// validated before submission. A solver error can leave the first equation in
// effect; this operation does not promise rollback.
func (c *PointConstraints) At(v arithm.Pair) *PointConstraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(Point{X: Const(v.X()), Y: Const(v.Y())})
}

// Equal immediately constrains this chain's point to equal q coordinatewise.
// All coordinates and solver identities are validated before either equation
// is submitted. q may be constant-only. Equations add requirements; they do not
// replace earlier constraints or assign mutable properties.
func (c *PointConstraints) Equal(q Point) *PointConstraints {
	if c.Err() != nil {
		return c
	}
	if _, err := q.validate(); err != nil {
		c.err = err
		return c
	}
	return c.equalities([2]Expr{c.point.X, q.X}, [2]Expr{c.point.Y, q.Y})
}

// X immediately constrains the target's X coordinate to e.
func (c *PointConstraints) X(e Expr) *PointConstraints {
	if c.Err() != nil {
		return c
	}
	return c.equalities([2]Expr{c.point.X, e})
}

// Y immediately constrains the target's Y coordinate to e.
func (c *PointConstraints) Y(e Expr) *PointConstraints {
	if c.Err() != nil {
		return c
	}
	return c.equalities([2]Expr{c.point.Y, e})
}
