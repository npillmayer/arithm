package boxeq_test

import (
	"fmt"

	"github.com/npillmayer/arithm/boxeq"
	"github.com/npillmayer/arithm/polyn"
)

func ExampleBox() {
	s := polyn.NewLinEqSolver()
	figure, err := boxeq.NewBox(s)
	if err != nil {
		panic(err)
	}
	caption, err := boxeq.NewBox(s)
	if err != nil {
		panic(err)
	}
	// The relationship can precede the numeric figure dimensions.
	err = caption.Constrain().
		Left(figure.Left()).Right(figure.Right()).
		Top(figure.Bottom().Plus(8)).Height(24).Err()
	if err != nil {
		panic(err)
	}
	if err = figure.Constrain().At(36, 48).Size(240, 160).Err(); err != nil {
		panic(err)
	}
	geometry, err := caption.Geometry()
	if err != nil {
		panic(err)
	}
	fmt.Println(geometry.Corners)
	// Output: [(36,216) (276,216) (36,240) (276,240)]
}
