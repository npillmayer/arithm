package boxeq_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func newBox(t *testing.T, s *polyn.LinEqSolver) *boxeq.Box {
	t.Helper()
	b, err := boxeq.NewBox(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestEvaluateDimensionsBeforePosition(t *testing.T) {
	s := polyn.NewLinEqSolver()
	b := newBox(t, s)
	requireNoError(t, b.Constrain().Size(80, 55))
	for _, tc := range []struct {
		e    polyn.Expr
		want float64
	}{{b.Width(), 80}, {b.Height(), 55}} {
		if v, known, err := tc.e.Evaluate(); v != tc.want || !known || err != nil {
			t.Fatalf("dimension = %g, %t, %v", v, known, err)
		}
	}
	for i := range 4 {
		for _, e := range []polyn.Expr{b.Point(i).X, b.Point(i).Y} {
			if v, known, err := e.Evaluate(); v != 0 || known || err != nil {
				t.Fatalf("position = %g, %t, %v", v, known, err)
			}
		}
	}
	if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatal(err)
	}
	requireNoError(t, b.Constrain().At(10, 20))
	checkRect(t, b, 10, 20, 80, 55)
}

func requireNoError(t *testing.T, c *boxeq.Constraints) {
	t.Helper()
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}
}

func checkRect(t *testing.T, b *boxeq.Box, left, top, width, height float64) boxeq.SolvedBox {
	t.Helper()
	g, err := b.Geometry()
	if err != nil {
		t.Fatal(err)
	}
	want := [4]arithm.Pair{
		arithm.P(left, top), arithm.P(left+width, top),
		arithm.P(left, top+height), arithm.P(left+width, top+height),
	}
	for i, p := range want {
		if math.Abs(g.Corners[i].X()-p.X()) > 1e-6 || math.Abs(g.Corners[i].Y()-p.Y()) > 1e-6 {
			t.Errorf("corner %d: got %v, want %v", i, g.Corners[i], p)
		}
	}
	return g
}

func TestAutomaticAlignmentAndAllocation(t *testing.T) {
	s := polyn.NewLinEqSolver()
	p, _ := polyn.New(-12, polyn.X{I: 37, C: 1})
	if _, err := s.AddEq(p); err != nil {
		t.Fatal(err)
	}
	a := newBox(t, s)
	b := newBox(t, s)
	if s.NextVariableID() != 54 {
		t.Fatalf("boxes must use eight IDs each, next ID = %d", s.NextVariableID())
	}
	for id := 38; id < 54; id++ {
		if _, known := s.Value(id); known {
			t.Fatalf("alignment alone unexpectedly solved variable %d", id)
		}
	}
	// Use different corners to determine the four independent edges. All other
	// coordinates must follow from the equations inserted by NewBox.
	requireNoError(t, a.Constrain().
		Equal(a.Point(2).X, boxeq.Const(10)).
		Equal(a.Point(3).X, boxeq.Const(40)).
		Equal(a.Point(1).Y, boxeq.Const(20)).
		Equal(a.Point(3).Y, boxeq.Const(60)))
	g := checkRect(t, a, 10, 20, 30, 40)
	for i, point := range g.Corners {
		for axis, want := range []float64{point.X(), point.Y()} {
			if v, ok := s.Value(38 + 2*i + axis); !ok || math.Abs(v-want) > 1e-6 {
				t.Errorf("scalar ID %d: got %g (%t), want %g", 38+2*i+axis, v, ok, want)
			}
		}
	}
	if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
		t.Fatalf("second box must remain independent: %v", err)
	}
	if v, ok := s.Value(37); !ok || v != 12 {
		t.Fatal("box construction changed an existing variable")
	}
}

func TestFigureCaptionBothConstraintOrders(t *testing.T) {
	for _, relationsFirst := range []bool{false, true} {
		name := "figure first"
		if relationsFirst {
			name = "relations first"
		}
		t.Run(name, func(t *testing.T) {
			s := polyn.NewLinEqSolver()
			figure, caption := newBox(t, s), newBox(t, s)
			constrainFigure := func() {
				requireNoError(t, figure.Constrain().At(36, 48).Size(240, 160))
			}
			constrainCaption := func() {
				requireNoError(t, caption.Constrain().Left(figure.Left()).Right(figure.Right()).Top(figure.Bottom().Plus(8)).Height(24))
			}
			if relationsFirst {
				constrainCaption()
				if _, err := caption.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
					t.Fatalf("caption must remain symbolic before figure dimensions: %v", err)
				}
				constrainFigure()
			} else {
				constrainFigure()
				constrainCaption()
			}
			checkRect(t, figure, 36, 48, 240, 160)
			checkRect(t, caption, 36, 216, 240, 24)
		})
	}
}

func TestProportionsAndCenters(t *testing.T) {
	s := polyn.NewLinEqSolver()
	outer, inner := newBox(t, s), newBox(t, s)
	// Constrain symbolic boxes before either has numeric coordinates.
	requireNoError(t, inner.Constrain().
		Equal(inner.Width(), outer.Width().Times(0.8)).
		Equal(inner.Height(), outer.Height().Times(0.5)).
		Equal(inner.CenterX(), outer.CenterX()).
		Equal(inner.CenterY(), outer.CenterY()))
	requireNoError(t, outer.Constrain().At(36, 48).Size(240, 160))
	checkRect(t, inner, 60, 88, 192, 80)
}

func TestStackedBoxesBeforeHeightsAreKnown(t *testing.T) {
	s := polyn.NewLinEqSolver()
	b1, b2 := newBox(t, s), newBox(t, s)
	// Introduce both relationships before assigning either box's height.
	requireNoError(t, b1.Constrain().
		Top(b2.Bottom().Plus(5)).
		Equal(b1.Height().Add(b2.Height()).Plus(5), boxeq.Const(600)))

	// Anchor the upper box and determine horizontal geometry. The heights
	// must still remain free individually, despite their constrained sum.
	requireNoError(t, b2.Constrain().At(10, 20).Width(100))
	requireNoError(t, b1.Constrain().Left(b2.Left()).Width(100))
	for i, b := range []*boxeq.Box{b1, b2} {
		if v, known := b.Height().Value(); known {
			t.Fatalf("B%d height prematurely resolved to %g", i+1, v)
		}
		if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) {
			t.Fatalf("B%d should remain incomplete, got %v", i+1, err)
		}
	}

	// One later height determines the other height and all vertical positions.
	requireNoError(t, b2.Constrain().Height(200))
	checkRect(t, b2, 10, 20, 100, 200)
	checkRect(t, b1, 10, 225, 100, 395)
	for _, tc := range []struct {
		name string
		expr boxeq.Expr
		want float64
	}{
		{"gap", b1.Top().Subtract(b2.Bottom()), 5},
		{"combined height with gap", b1.Height().Add(b2.Height()).Plus(5), 600},
	} {
		if v, known := tc.expr.Value(); !known || math.Abs(v-tc.want) > 1e-6 {
			t.Errorf("%s: got %g (%t), want %g", tc.name, v, known, tc.want)
		}
	}
}

func TestPartialAndDetachedGeometry(t *testing.T) {
	s := polyn.NewLinEqSolver()
	b := newBox(t, s)
	if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) || !strings.Contains(err.Error(), "corner 3 Y") {
		t.Fatalf("expected identified unresolved coordinates, got %v", err)
	}
	c := b.Constrain()
	if _, known := b.Left().Value(); known {
		t.Fatal("starting a chain must not submit equations")
	}
	c.At(0, 0)
	if v, known := b.Point(2).X.Value(); !known || v != 0 {
		t.Fatal("At must immediately solve coordinates, including zero, before Err is called")
	}
	requireNoError(t, c)
	if _, known := b.Right().Value(); known {
		t.Fatal("right edge should remain unknown")
	}
	if g, err := b.Geometry(); !errors.Is(err, boxeq.ErrIncompleteBox) || g != (boxeq.SolvedBox{}) {
		t.Fatal("incomplete geometry must return an error and zero result")
	}
	requireNoError(t, b.Constrain().Size(30, 20))
	snapshot := checkRect(t, b, 0, 0, 30, 20)
	snapshot.Corners[0] = arithm.P(999, 999)
	checkRect(t, b, 0, 0, 30, 20) // modifying extracted geometry cannot alter the solver
	other := newBox(t, s)
	requireNoError(t, other.Constrain().At(50, 60).Size(7, 8))
	if snapshot.Corners[3] != arithm.P(30, 20) {
		t.Fatal("additional solving changed a detached snapshot")
	}
}

func TestImmutableExpressionsAndBottomConstraint(t *testing.T) {
	s := polyn.NewLinEqSolver()
	a, b := newBox(t, s), newBox(t, s)
	left := a.Left()
	offset := left.Plus(7)
	scaled := left.Times(2)
	requireNoError(t, a.Constrain().At(3, 4).Size(10, 20))
	requireNoError(t, b.Constrain().Left(offset).Bottom(a.Bottom().Minus(2)).Width(8).Height(5))
	checkRect(t, a, 3, 4, 10, 20)
	checkRect(t, b, 10, 17, 8, 5)
	for _, tc := range []struct {
		e    boxeq.Expr
		want float64
	}{
		{left, 3}, {offset, 10}, {scaled, 6},
		{boxeq.Const(4).Add(left).Subtract(boxeq.Const(2)), 5},
		{a.CenterY(), 14},
	} {
		if v, ok := tc.e.Value(); !ok || math.Abs(v-tc.want) > 1e-6 {
			t.Errorf("expression got %g (%t), want %g", v, ok, tc.want)
		}
	}
}

func TestValidationPreservesSuccessfulPrefix(t *testing.T) {
	for _, kind := range []string{"foreign", "foreign zero", "mixed expression", "zero expression", "negative corner", "large corner", "nan", "infinity", "overflow", "invalid box"} {
		t.Run(kind, func(t *testing.T) {
			s := polyn.NewLinEqSolver()
			a := newBox(t, s)
			b := newBox(t, polyn.NewLinEqSolver())
			var e boxeq.Expr
			var want error
			switch kind {
			case "foreign":
				e, want = b.Left(), boxeq.ErrDifferentSolvers
			case "foreign zero":
				e, want = b.Left().Times(0), boxeq.ErrDifferentSolvers
			case "mixed expression":
				e, want = a.Left().Add(b.Left()), boxeq.ErrDifferentSolvers
			case "zero expression":
				want = boxeq.ErrInvalidExpression
			case "negative corner":
				e, want = a.Point(-1).X, boxeq.ErrInvalidPoint
			case "large corner":
				e, want = a.Point(4).Y, boxeq.ErrInvalidPoint
			case "nan":
				e, want = boxeq.Const(math.NaN()), boxeq.ErrNonFinite
			case "infinity":
				e, want = a.Left().Times(math.Inf(1)), boxeq.ErrNonFinite
			case "overflow":
				e, want = boxeq.Const(math.MaxFloat64).Times(2), boxeq.ErrNonFinite
			case "invalid box":
				e, want = new(boxeq.Box).Left(), boxeq.ErrInvalidBox
			}
			c := a.Constrain().At(10, 20).Right(e)
			if err := c.Err(); !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
			first := c.Err()
			c.Size(30, 40).Equal(a.Right(), boxeq.Const(50))
			if c.Err() != first {
				t.Fatal("later calls must retain the first error")
			}
			for id := 1; id <= 8; id++ {
				v, known := s.Value(id)
				switch id {
				case 1, 5:
					if !known || v != 10 {
						t.Fatalf("successful left constraint lost: %g (%t)", v, known)
					}
				case 2, 4:
					if !known || v != 20 {
						t.Fatalf("successful top constraint lost: %g (%t)", v, known)
					}
				default:
					if known {
						t.Fatalf("failed or subsequent operation solved variable %d", id)
					}
				}
			}
			if s.NextVariableID() != 9 {
				t.Fatal("chain allocated variables")
			}
		})
	}
}

func TestContradictionAndChainLocalFirstError(t *testing.T) {
	b := newBox(t, polyn.NewLinEqSolver())
	c := b.Constrain().Width(100).Width(120)
	first := c.Err()
	if !errors.Is(first, polyn.ErrInconsistentEquation) {
		t.Fatalf("solver error must remain identifiable: %v", first)
	}
	c.At(1, 2).Size(3, 4).Width(math.NaN()).Height(5).
		Left(boxeq.Const(6)).Right(boxeq.Const(7)).
		Top(boxeq.Const(8)).Bottom(boxeq.Const(9)).
		Equal(b.Left(), boxeq.Expr{})
	for range 2 {
		if c.Err() != first {
			t.Fatal("Err must repeatedly return the first solver error without clearing it")
		}
	}
	for _, e := range []boxeq.Expr{b.Left(), b.Right(), b.Top(), b.Bottom()} {
		if _, known := e.Value(); known {
			t.Fatal("failed chain submitted subsequent equations")
		}
	}
	// Starting another chain does not retain the earlier error. This particular
	// contradiction left the accepted width usable; recovery is not guaranteed
	// for arbitrary solver failures.
	next := b.Constrain()
	requireNoError(t, next)
	requireNoError(t, next.At(1, 2).Height(5))
	checkRect(t, b, 1, 2, 100, 5)
	if c.Err() != first {
		t.Fatal("another chain changed the original error")
	}
}

func TestCompoundOperationsValidateBeforeSubmission(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*boxeq.Constraints) *boxeq.Constraints
	}{
		{"At invalid x", func(c *boxeq.Constraints) *boxeq.Constraints { return c.At(math.NaN(), 2) }},
		{"At invalid y", func(c *boxeq.Constraints) *boxeq.Constraints { return c.At(1, math.Inf(1)) }},
		{"Size invalid width", func(c *boxeq.Constraints) *boxeq.Constraints { return c.Size(math.Inf(-1), 4) }},
		{"Size invalid height", func(c *boxeq.Constraints) *boxeq.Constraints { return c.Size(3, math.NaN()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := polyn.NewLinEqSolver()
			b := newBox(t, s)
			c := tc.run(b.Constrain())
			if !errors.Is(c.Err(), boxeq.ErrNonFinite) {
				t.Fatalf("expected nonfinite input error, got %v", c.Err())
			}
			for id := 1; id <= 8; id++ {
				if _, known := s.Value(id); known {
					t.Fatalf("invalid operation solved variable %d", id)
				}
			}
			// Different values must still be accepted: the valid half of the
			// failed operation must not have left even a symbolic constraint.
			requireNoError(t, b.Constrain().At(10, 20).Size(30, 40))
			checkRect(t, b, 10, 20, 30, 40)
		})
	}
}

func TestCompoundSolverErrorPreservesSubmittedPrefix(t *testing.T) {
	b := newBox(t, polyn.NewLinEqSolver())
	requireNoError(t, b.Constrain().Top(boxeq.Const(20)))
	c := b.Constrain().At(10, 21).Size(30, 40)
	if !errors.Is(c.Err(), polyn.ErrInconsistentEquation) {
		t.Fatalf("expected conflicting top coordinate, got %v", c.Err())
	}
	// Both inputs passed validation, but solving the second equation failed.
	// The first equation is already effective; the following Size is skipped.
	if x, known := b.Left().Value(); !known || x != 10 {
		t.Fatalf("accepted left coordinate missing: %g (%t)", x, known)
	}
	if y, known := b.Top().Value(); !known || y != 20 {
		t.Fatalf("existing top coordinate changed: %g (%t)", y, known)
	}
	if _, known := b.Right().Value(); known {
		t.Fatal("Size was not skipped")
	}
	if _, known := b.Bottom().Value(); known {
		t.Fatal("Size was not skipped")
	}
}

func TestErrDoesNotConsumeSuccessfulChain(t *testing.T) {
	s := polyn.NewLinEqSolver()
	r := make(recordingResolver)
	s.SetVariableResolver(r)
	b := newBox(t, s)
	c := b.Constrain()
	requireNoError(t, c)
	requireNoError(t, c)
	c.At(1, 2)
	if len(r) != 4 {
		t.Fatalf("At callbacks must occur before Err, got %d", len(r))
	}
	requireNoError(t, c)
	requireNoError(t, c)
	c.Size(0, -3)
	// Geometry is already available even though Err has not been called since
	// Size. Zero and negative dimensions remain permitted.
	checkRect(t, b, 1, 2, 0, -3)
	requireNoError(t, c)
	if len(r) != 8 || s.NextVariableID() != 9 {
		t.Fatal("unexpected callbacks or allocation")
	}
}

func TestUninitializedConstraints(t *testing.T) {
	for _, c := range []*boxeq.Constraints{nil, new(boxeq.Constraints)} {
		if !errors.Is(c.Err(), boxeq.ErrInvalidBox) {
			t.Fatal("uninitialized chain must report invalid box")
		}
		if err := c.At(1, 2).Size(3, 4).Equal(boxeq.Const(0), boxeq.Const(0)).Err(); !errors.Is(err, boxeq.ErrInvalidBox) {
			t.Fatalf("invalid chain failed to retain its error: %v", err)
		}
	}
}

func TestInvalidBoxAndIDExhaustion(t *testing.T) {
	if _, err := boxeq.NewBox(nil); !errors.Is(err, boxeq.ErrNilSolver) {
		t.Fatal(err)
	}
	for _, b := range []*boxeq.Box{nil, new(boxeq.Box)} {
		if _, err := b.Geometry(); !errors.Is(err, boxeq.ErrInvalidBox) {
			t.Fatal(err)
		}
		if err := b.Constrain().At(1, 2).Err(); !errors.Is(err, boxeq.ErrInvalidBox) {
			t.Fatal(err)
		}
	}
	maxID := int(^uint(0) >> 1)
	for _, used := range []int{maxID - 8, maxID - 7, maxID} {
		s := polyn.NewLinEqSolver()
		if _, err := s.AddEq(polyn.NewConstantPolynomial(0).SetTerm(used, 0)); err != nil {
			t.Fatal(err)
		}
		b, err := boxeq.NewBox(s)
		if used == maxID-8 {
			if err != nil {
				t.Fatal(err)
			}
			requireNoError(t, b.Constrain().At(1, 2).Size(3, 4))
			checkRect(t, b, 1, 2, 3, 4)
			if s.NextVariableID() != 0 {
				t.Fatal("expected exhausted range")
			}
			if _, err := boxeq.NewBox(s); !errors.Is(err, boxeq.ErrVariableIDsExhausted) {
				t.Fatal(err)
			}
		} else if !errors.Is(err, boxeq.ErrVariableIDsExhausted) {
			t.Fatalf("expected exhaustion for highest ID %d, got %v", used, err)
		}
	}
}

type recordingResolver map[int]float64

func (r recordingResolver) GetVariableName(id int) string       { return "coordinate" }
func (r recordingResolver) SetVariableSolved(id int, v float64) { r[id] = v }
func (r recordingResolver) IsCapsule(id int) bool               { return false }

func TestBoxPreservesResolverCallbacks(t *testing.T) {
	s := polyn.NewLinEqSolver()
	r := make(recordingResolver)
	s.SetVariableResolver(r)
	b := newBox(t, s)
	requireNoError(t, b.Constrain().At(0, 2).Size(3, 4))
	g := checkRect(t, b, 0, 2, 3, 4)
	if len(r) != 8 {
		t.Fatalf("got %d solved callbacks, want 8", len(r))
	}
	for i, point := range g.Corners {
		for axis, want := range []float64{point.X(), point.Y()} {
			id := 1 + 2*i + axis
			if v, ok := r[id]; !ok || math.Abs(v-want) > 1e-6 {
				t.Errorf("callback %d: got %g (%t), want %g", id, v, ok, want)
			}
		}
	}
}
