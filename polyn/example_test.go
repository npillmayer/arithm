package polyn_test

import (
	"fmt"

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
