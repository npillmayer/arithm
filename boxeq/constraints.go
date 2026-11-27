package boxeq

import (
	"fmt"

	"github.com/npillmayer/arithm/polyn"
)

// Constraints introduces equations immediately into a box's solver and retains
// the first error on this chain. After an error, further operations are no-ops.
// Use Box.Constrain to construct it and Err to inspect the result. Successful
// operations are not rolled back when a later operation fails.
// Equations are added, never assigned or replaced. The zero value is invalid.
// Constraint methods skip their work after an error, but Go still evaluates
// their arguments before the call.
type Constraints struct {
	box *Box
	err error
}

// Constrain starts an independent error chain without changing the solver or
// allocating variable IDs. An error on another chain does not poison this one.
func (b *Box) Constrain() *Constraints {
	c := &Constraints{box: b}
	if !b.valid() {
		c.err = ErrInvalidBox
	}
	return c
}

// Err returns this chain's first error, or nil. It does not submit equations,
// consume the chain, or clear an error. A successful chain may be continued after
// inspecting Err. Nil and uninitialized chains report ErrInvalidBox.
func (c *Constraints) Err() error {
	if c == nil {
		return ErrInvalidBox
	}
	if c.err != nil {
		return c.err
	}
	if !c.box.valid() {
		return ErrInvalidBox
	}
	return nil
}

// Equal immediately adds lhs = rhs, unless this chain has already failed. Both
// expressions must belong to this chain's solver or be independent constants.
func (c *Constraints) Equal(lhs, rhs Expr) *Constraints {
	return c.equalities([2]Expr{lhs, rhs})
}

// Validate all equations of one operation before submitting any of them. Each
// operation uses a separate AddEqs call; neither the operation nor the chain
// promises rollback if solving fails partway through submission.
func (c *Constraints) equalities(pairs ...[2]Expr) *Constraints {
	if c.Err() != nil {
		return c
	}
	eqs := make([]polyn.Polynomial, 0, len(pairs))
	for _, pair := range pairs {
		for _, e := range pair {
			if err := e.validate(); err != nil {
				c.err = err
				return c
			}
			if e.solver != nil && e.solver != c.box.solver {
				c.err = ErrDifferentSolvers
				return c
			}
		}
		// Subtract creates a fresh polynomial for destructive solver submission.
		eq := pair[0].Subtract(pair[1])
		if err := eq.validate(); err != nil {
			c.err = err
			return c
		}
		eqs = append(eqs, eq.poly)
	}
	if _, err := c.box.solver.AddEqs(eqs); err != nil {
		c.err = fmt.Errorf("boxeq: constraints: %w", err)
	}
	return c
}

// At immediately constrains the top-left corner to numeric coordinates. Both
// coordinates are validated before either equation is submitted.
func (c *Constraints) At(x, y float64) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.equalities([2]Expr{c.box.Left(), Const(x)}, [2]Expr{c.box.Top(), Const(y)})
}

// Size immediately constrains width and height. Both dimensions are validated
// before either equation is submitted.
// Neither Size nor the individual dimension methods require positive dimensions.
func (c *Constraints) Size(w, h float64) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.equalities([2]Expr{c.box.Width(), Const(w)}, [2]Expr{c.box.Height(), Const(h)})
}

// Width immediately adds a width requirement; it does not replace earlier ones.
func (c *Constraints) Width(w float64) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Width(), Const(w))
}

// Height immediately adds a height requirement.
func (c *Constraints) Height(h float64) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Height(), Const(h))
}

// Left immediately constrains the left edge to an expression.
func (c *Constraints) Left(e Expr) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Left(), e)
}

// Right immediately constrains the right edge to an expression.
func (c *Constraints) Right(e Expr) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Right(), e)
}

// Top immediately constrains the top edge to an expression.
func (c *Constraints) Top(e Expr) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Top(), e)
}

// Bottom immediately constrains the bottom edge to an expression.
func (c *Constraints) Bottom(e Expr) *Constraints {
	if c.Err() != nil {
		return c
	}
	return c.Equal(c.box.Bottom(), e)
}
