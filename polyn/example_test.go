package polyn_test

import (
	"fmt"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/polyn"
)

func ExampleLinEqSolver() {
	s := polyn.NewLinEqSolver()
	const x, y = 1, 2
	relationship, err := polyn.New(-10,
		polyn.X{I: x, C: 1}, polyn.X{I: y, C: 1})
	if err != nil {
		panic(err)
	}
	if _, err = s.AddEq(relationship); err != nil {
		panic(err)
	}
	_, known := s.Value(x)
	fmt.Println("x known:", known)

	// A later equation supplies y=4 and immediately determines x=6.
	fixY, err := polyn.New(-4, polyn.X{I: y, C: 1})
	if err != nil {
		panic(err)
	}
	if _, err = s.AddEq(fixY); err != nil {
		panic(err)
	}
	xv, xKnown := s.Value(x)
	yv, yKnown := s.Value(y)
	fmt.Println("x:", xv, xKnown)
	fmt.Println("y:", yv, yKnown)
	// Output:
	// x known: false
	// x: 6 true
	// y: 4 true
}

func ExamplePoint() {
	s := polyn.NewLinEqSolver()
	p, err := polyn.NewPoint(s)
	if err != nil {
		panic(err)
	}
	q, err := polyn.NewPoint(s)
	if err != nil {
		panic(err)
	}
	// Relationships can precede numeric coordinates.
	if err := p.Constrain().Equal(q.Shifted(arithm.P(12, 5))).Err(); err != nil {
		panic(err)
	}
	if err := q.Constrain().At(arithm.P(88, 30)).Err(); err != nil {
		panic(err)
	}
	position, err := p.Geometry()
	if err != nil {
		panic(err)
	}
	fmt.Println(position)
	// Output: (100,35)
}

func ExampleLinEqSolver_Clone() {
	base := polyn.NewLinEqSolver()
	p, err := polyn.NewPoint(base)
	if err != nil {
		panic(err)
	}
	if err := base.AddEqualities([2]polyn.Expr{p.X.Add(p.Y), polyn.Const(10)}); err != nil {
		panic(err)
	}
	trial, err := base.Clone()
	if err != nil {
		panic(err)
	}
	trialPoint, err := p.Rebind(trial)
	if err != nil {
		panic(err)
	}
	if err := trialPoint.Constrain().Y(polyn.Const(4)).Err(); err != nil {
		panic(err)
	}
	position, err := trialPoint.Geometry()
	if err != nil {
		panic(err)
	}
	fmt.Println("trial:", position)
	_, known := p.X.Value()
	fmt.Println("base x known:", known)
	// Output:
	// trial: (6,4)
	// base x known: false
}

func ExampleExpr_Rebind() {
	base := polyn.NewLinEqSolver()
	id, err := base.ReserveVariables(1)
	if err != nil {
		panic(err)
	}
	expression := base.Variable(id).Times(2).Plus(3)
	trial, err := base.Clone()
	if err != nil {
		panic(err)
	}
	trialExpression, err := expression.Rebind(trial)
	if err != nil {
		panic(err)
	}
	if err := trial.AddEqualities([2]polyn.Expr{trial.Variable(id), polyn.Const(4)}); err != nil {
		panic(err)
	}
	fmt.Println(trialExpression.Value())
	_, known := expression.Value()
	fmt.Println("base expression known:", known)
	// Output:
	// 11 true
	// base expression known: false
}

func ExampleExpr_Evaluate() {
	s := polyn.NewLinEqSolver()
	p, err := polyn.NewPoint(s)
	if err != nil {
		panic(err)
	}
	if err := p.Constrain().Y(p.X.Plus(55)).Err(); err != nil {
		panic(err)
	}
	difference := p.Y.Subtract(p.X)
	value, known, err := difference.Evaluate()
	if err != nil {
		panic(err)
	}
	fmt.Println("difference:", value, known)
	_, xKnown := p.X.Value()
	_, yKnown := p.Y.Value()
	fmt.Println("coordinates:", xKnown, yKnown)
	// Output:
	// difference: 55 true
	// coordinates: false false
}
