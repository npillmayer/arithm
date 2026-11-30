package polyn_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/polyn"
)

func newPoint(t *testing.T, s *polyn.LinEqSolver) polyn.Point {
	t.Helper()
	p, err := polyn.NewPoint(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func pointOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func pointGeometry(t *testing.T, p polyn.Point, want arithm.Pair) arithm.Pair {
	t.Helper()
	got, err := p.Geometry()
	if err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(got.X()) || math.IsNaN(got.Y()) || math.IsInf(got.X(), 0) || math.IsInf(got.Y(), 0) ||
		math.Abs(got.X()-want.X()) > 1e-6 || math.Abs(got.Y()-want.Y()) > 1e-6 {
		t.Fatalf("geometry = %v, want %v", got, want)
	}
	return got
}

func TestPointsAllocateIndependentUnknownCoordinates(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, q := newPoint(t, s), newPoint(t, s)
	if s.NextVariableID() != 5 {
		t.Fatal("expected four reserved IDs")
	}
	for id := 1; id < 5; id++ {
		if _, known := s.Value(id); known {
			t.Fatalf("coordinate %d already known", id)
		}
	}
	for _, p := range []polyn.Point{p, q} {
		if v, err := p.Geometry(); v != 0 || !errors.Is(err, polyn.ErrIncompletePoint) {
			t.Fatalf("unconstrained geometry = %v, %v", v, err)
		}
	}
	pointOK(t, p.Constrain().At(arithm.P(1, 2)).Err())
	if _, err := q.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
		t.Fatal(err)
	}
	pointOK(t, q.Constrain().At(arithm.P(3, 4)).Err())
	for id, want := range []float64{1, 2, 3, 4} {
		if v, known := s.Value(id + 1); !known || v != want {
			t.Fatalf("ID %d: %g, %t", id+1, v, known)
		}
	}
}

func TestPointRelationshipsInBothOrders(t *testing.T) {
	for _, first := range []bool{true, false} {
		s := polyn.NewLinEqSolver()
		p, q := newPoint(t, s), newPoint(t, s)
		relate := func() { pointOK(t, p.Constrain().Equal(q.Shifted(arithm.P(12, 5))).Err()) }
		fix := func() { pointOK(t, q.Constrain().At(arithm.P(88, 30)).Err()) }
		if first {
			relate()
			if _, err := p.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
				t.Fatal(err)
			}
			fix()
		} else {
			fix()
			relate()
		}
		pointGeometry(t, p, arithm.P(100, 35))
		pointGeometry(t, q, arithm.P(88, 30))
	}
}

func TestPointArithmeticIsImmutableAndAllocationFree(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, q := newPoint(t, s), newPoint(t, s)
	m := arithm.AT{2, 3, 5, -1, 4, 7, 0, 0, 1}
	results := []struct {
		p    polyn.Point
		want arithm.Pair
	}{
		{p.Shifted(arithm.P(3, -1)), arithm.P(5, 3)},
		{p.Add(q), arithm.P(12, 12)},
		{p.Subtract(q), arithm.P(-8, -4)},
		{p.Scaled(3), arithm.P(6, 12)},
		{p.Add(q).Scaled(0.5), arithm.P(6, 6)},
		{p.Transformed(m), arithm.P(21, 21)},
		{p.Transformed(arithm.Rotation(math.Pi / 2)), arithm.P(-4, 2)},
		{p.Scaled(0), arithm.P(0, 0)},
	}
	m[0], m[2] = 999, 999 // coefficients must already be captured
	if s.NextVariableID() != 5 {
		t.Fatal("arithmetic allocated IDs")
	}
	if _, err := p.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
		t.Fatal("arithmetic submitted equations")
	}
	pointOK(t, p.Constrain().At(arithm.P(2, 4)).Err())
	pointOK(t, q.Constrain().At(arithm.P(10, 8)).Err())
	for _, result := range results {
		pointGeometry(t, result.p, result.want)
	}
	pointGeometry(t, p, arithm.P(2, 4))
	pointGeometry(t, q, arithm.P(10, 8))
}

func TestDerivedPointTargetAndEvaluation(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, q := newPoint(t, s), newPoint(t, s)
	midpoint := p.Add(q).Scaled(0.5)
	pointOK(t, midpoint.Constrain().At(arithm.P(5, 10)).Err())
	// The midpoint is fixed even though neither constituent point is known.
	if v, known := midpoint.X.Value(); !known || v != 5 {
		t.Fatalf("midpoint X = %g, %t", v, known)
	}
	pointGeometry(t, midpoint, arithm.P(5, 10))
	for _, original := range []polyn.Point{p, q} {
		if _, err := original.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
			t.Fatal(err)
		}
	}
	pointOK(t, p.Constrain().At(arithm.P(2, 4)).Err())
	pointGeometry(t, q, arithm.P(8, 16))
	pointGeometry(t, midpoint, arithm.P(5, 10))
}

type pointResolver map[int]float64

func (r pointResolver) GetVariableName(int) string          { return "point" }
func (r pointResolver) SetVariableSolved(id int, v float64) { r[id] = v }
func (r pointResolver) IsCapsule(int) bool                  { return false }

func TestPointPartialGeometryCallbacksAndDetachedOutput(t *testing.T) {
	s := polyn.NewLinEqSolver()
	r := make(pointResolver)
	s.SetVariableResolver(r)
	p := newPoint(t, s)
	c := p.Constrain()
	pointOK(t, c.Err())
	if len(r) != 0 {
		t.Fatal("construction invoked solved callbacks")
	}
	c.X(polyn.Const(0)) // immediate, before Err
	if v, known := p.X.Value(); !known || v != 0 || len(r) != 1 {
		t.Fatal("missing immediate solved zero")
	}
	if g, err := p.Geometry(); g != 0 || !errors.Is(err, polyn.ErrIncompletePoint) || !strings.Contains(err.Error(), "Y") {
		t.Fatalf("partial result: %v, %v", g, err)
	}
	pointOK(t, c.Err())
	pointOK(t, c.Err())
	c.Y(polyn.Const(0))
	snapshot := pointGeometry(t, p, 0)
	pointOK(t, c.Err())
	if len(r) != 2 || s.NextVariableID() != 3 {
		t.Fatal("unexpected callbacks/allocation")
	}
	q := newPoint(t, s)
	pointOK(t, q.Constrain().At(arithm.P(8, 9)).Err())
	if snapshot != 0 {
		t.Fatal("detached output changed")
	}
	pointGeometry(t, p, 0)
}

func TestPointChainCopiesItsTarget(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, q := newPoint(t, s), newPoint(t, s)
	copy := p
	c := copy.Constrain()
	copy.X, copy.Y = q.X, q.Y
	pointOK(t, c.At(arithm.P(1, 2)).Err())
	pointGeometry(t, p, arithm.P(1, 2))
	if _, err := q.Geometry(); !errors.Is(err, polyn.ErrIncompletePoint) {
		t.Fatal(err)
	}
}

func TestPointCompoundValidationSubmitsNothing(t *testing.T) {
	for _, kind := range []string{"nan X", "infinite Y", "invalid Y", "foreign Y", "mixed RHS", "overflow Y"} {
		t.Run(kind, func(t *testing.T) {
			s := polyn.NewLinEqSolver()
			p, q := newPoint(t, s), newPoint(t, polyn.NewLinEqSolver())
			c := p.Constrain()
			var want error
			switch kind {
			case "nan X":
				c.At(arithm.P(math.NaN(), 3))
				want = polyn.ErrNonFinite
			case "infinite Y":
				c.At(arithm.P(2, math.Inf(1)))
				want = polyn.ErrNonFinite
			case "invalid Y":
				c.Equal(polyn.Point{X: polyn.Const(2)})
				want = polyn.ErrInvalidPoint
			case "foreign Y":
				c.Equal(polyn.Point{X: polyn.Const(2), Y: q.Y})
				want = polyn.ErrDifferentSolvers
			case "mixed RHS":
				c.Equal(polyn.Point{X: p.X, Y: q.Y})
				want = polyn.ErrDifferentSolvers
			case "overflow Y":
				c.Equal(polyn.Point{X: polyn.Const(2), Y: polyn.Const(math.MaxFloat64).Times(2)})
				want = polyn.ErrNonFinite
			}
			if !errors.Is(c.Err(), want) {
				t.Fatalf("got %v, want %v", c.Err(), want)
			}
			for id := 1; id <= 2; id++ {
				if _, known := s.Value(id); known {
					t.Fatal("invalid operation submitted a coordinate")
				}
			}
			pointOK(t, p.Constrain().At(arithm.P(7, 8)).Err())
			pointGeometry(t, p, arithm.P(7, 8))
		})
	}
}

func TestPointFirstErrorAndPartialSolverFailure(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p := newPoint(t, s)
	pointOK(t, p.Constrain().Y(polyn.Const(20)).Err())
	c := p.Constrain().At(arithm.P(10, 21))
	first := c.Err()
	if !errors.Is(first, polyn.ErrInconsistentEquation) {
		t.Fatal(first)
	}
	pointGeometry(t, p, arithm.P(10, 20)) // first coordinate survived
	c.X(polyn.Const(99)).Y(polyn.Const(99)).Equal(polyn.Point{}).At(arithm.P(math.NaN(), 0))
	for range 2 {
		if c.Err() != first {
			t.Fatal("first error was replaced")
		}
	}
	pointGeometry(t, p, arithm.P(10, 20))
	pointOK(t, p.Constrain().At(arithm.P(10, 20)).Err())
}

func TestPointOwnershipCheckedBeforeArithmetic(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, q := newPoint(t, s), newPoint(t, polyn.NewLinEqSolver())
	mixed := polyn.Point{X: p.X, Y: q.Y}
	for _, bad := range []polyn.Point{mixed, mixed.Scaled(0), mixed.Transformed(arithm.Identity()),
		mixed.Shifted(0), p.Add(q), p.Subtract(q), q.Scaled(0).Add(p),
		polyn.Point{X: p.X, Y: polyn.Const(0)}.Add(polyn.Point{X: polyn.Const(0), Y: q.Y}),
	} {
		if _, err := bad.Geometry(); !errors.Is(err, polyn.ErrDifferentSolvers) {
			t.Fatalf("geometry: %v", err)
		}
		if err := bad.Constrain().X(polyn.Const(1)).Err(); !errors.Is(err, polyn.ErrDifferentSolvers) {
			t.Fatal(err)
		}
	}
	if err := p.Constrain().Equal(q.Scaled(0)).Err(); !errors.Is(err, polyn.ErrDifferentSolvers) {
		t.Fatal(err)
	}
	if _, known := p.X.Value(); known {
		t.Fatal("rejected operations changed the solver")
	}
}

func TestPointValidationErrorRetainsSuccessfulPrefix(t *testing.T) {
	p := newPoint(t, polyn.NewLinEqSolver())
	c := p.Constrain().X(polyn.Const(7)).Y(polyn.Expr{})
	first := c.Err()
	if !errors.Is(first, polyn.ErrInvalidExpression) {
		t.Fatal(first)
	}
	c.At(arithm.P(99, 99)).Equal(polyn.Point{}).X(polyn.Const(99)).Y(polyn.Const(99))
	if c.Err() != first {
		t.Fatal("validation error was replaced")
	}
	if x, known := p.X.Value(); !known || x != 7 {
		t.Fatal("successful X equation was lost")
	}
	if _, known := p.Y.Value(); known {
		t.Fatal("failed chain submitted Y")
	}
	pointOK(t, p.Constrain().Y(polyn.Const(8)).Err())
	pointGeometry(t, p, arithm.P(7, 8))
}

func TestPointInvalidAndConstantValues(t *testing.T) {
	var p polyn.Point
	if _, err := p.Geometry(); !errors.Is(err, polyn.ErrInvalidPoint) {
		t.Fatal(err)
	}
	if err := p.Constrain().At(0).Err(); !errors.Is(err, polyn.ErrInvalidPoint) {
		t.Fatal(err)
	}
	for _, c := range []*polyn.PointConstraints{nil, new(polyn.PointConstraints)} {
		if err := c.At(0).Equal(p).X(polyn.Const(0)).Y(polyn.Const(0)).Err(); !errors.Is(err, polyn.ErrInvalidPoint) {
			t.Fatal(err)
		}
	}
	constant := polyn.Point{X: polyn.Const(3), Y: polyn.Const(4)}
	pointGeometry(t, constant, arithm.P(3, 4))
	if err := constant.Constrain().At(0).Err(); !errors.Is(err, polyn.ErrUnboundPoint) {
		t.Fatal(err)
	}
	s := polyn.NewLinEqSolver()
	p = newPoint(t, s)
	pointOK(t, p.Constrain().Equal(constant).Err())
	pointGeometry(t, p, arithm.P(3, 4))
}

func TestPointTransformsAndNonfiniteResults(t *testing.T) {
	p := newPoint(t, polyn.NewLinEqSolver())
	pointOK(t, p.Constrain().At(arithm.P(2, 1)).Err())
	for _, m := range []arithm.AT{nil, {1}, {1, 0, 0, 0, 1, 0, 0, 0, 0}, {1, 0, 0, 0, 1, 0, 0.01, 0, 1}} {
		if _, err := p.Transformed(m).Geometry(); !errors.Is(err, polyn.ErrInvalidTransform) {
			t.Fatal(err)
		}
	}
	m := arithm.Identity()
	m[2] = math.Inf(1)
	for _, bad := range []polyn.Point{p.Transformed(m), p.Scaled(math.NaN()), p.Scaled(math.MaxFloat64), p.Shifted(arithm.P(0, math.Inf(1)))} {
		if g, err := bad.Geometry(); g != 0 || !errors.Is(err, polyn.ErrNonFinite) {
			t.Fatalf("nonfinite geometry: %v, %v", g, err)
		}
	}
	if _, known := p.X.Times(math.MaxFloat64).Value(); known {
		t.Fatal("overflow considered known")
	}
}

func TestPointEvaluationErrorTakesPrecedenceOverUnknown(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p := newPoint(t, s)
	pointOK(t, p.Constrain().Y(polyn.Const(2)).Err())
	derived := polyn.Point{X: p.X, Y: p.Y.Times(math.MaxFloat64)}
	if got, err := derived.Geometry(); got != 0 || !errors.Is(err, polyn.ErrNonFinite) {
		t.Fatalf("unknown X hid overflowing Y: %v, %v", got, err)
	}
}

func TestSharedExpressionSubmission(t *testing.T) {
	s := polyn.NewLinEqSolver()
	first, err := s.ReserveVariables(2)
	pointOK(t, err)
	x, y := s.Variable(first), s.Variable(first+1)
	for _, id := range []int{-1, 0, 3} {
		if err := s.AddEqualities([2]polyn.Expr{s.Variable(id), polyn.Const(0)}); !errors.Is(err, polyn.ErrInvalidVariableID) {
			t.Fatal(err)
		}
	}
	marker := errors.New("adapter validation")
	// Both operands are finite, but subtraction overflows in the second equation.
	if err := s.AddEqualities([2]polyn.Expr{x, polyn.Const(1)},
		[2]polyn.Expr{y.Times(math.MaxFloat64), y.Times(-math.MaxFloat64)}); !errors.Is(err, polyn.ErrNonFinite) {
		t.Fatal(err)
	}
	if _, known := x.Value(); known {
		t.Fatal("overflow validation submitted an earlier equation")
	}
	if err := s.AddEqualities([2]polyn.Expr{x, polyn.Const(1)}, [2]polyn.Expr{y, polyn.InvalidExpr(marker)}); !errors.Is(err, marker) {
		t.Fatal(err)
	}
	if _, known := x.Value(); known {
		t.Fatal("batch validation submitted an earlier equation")
	}
	if err := s.AddEqualities([2]polyn.Expr{polyn.InvalidExpr(nil), polyn.Const(0)}); !errors.Is(err, polyn.ErrInvalidExpression) {
		t.Fatal(err)
	}
	if err := s.AddEqualities(); !errors.Is(err, polyn.ErrEmptyEquationList) {
		t.Fatal(err)
	}
	sum := x.Add(y)
	pointOK(t, s.AddEqualities([2]polyn.Expr{sum, polyn.Const(10)}))
	pointOK(t, s.AddEqualities([2]polyn.Expr{x, polyn.Const(4)}))
	for _, tc := range []struct {
		e    polyn.Expr
		want float64
	}{{x, 4}, {y, 6}, {sum, 10}, {x.Minus(1).Plus(2), 5}} {
		if v, known := tc.e.Value(); !known || v != tc.want {
			t.Fatalf("expression = %g (%t), want %g", v, known, tc.want)
		}
	}
	if s.NextVariableID() != 3 {
		t.Fatal("expressions changed allocation")
	}
}
