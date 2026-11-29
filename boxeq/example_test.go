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

func ExampleBox_Rebind() {
	base := polyn.NewLinEqSolver()
	main, err := boxeq.NewBox(base)
	if err != nil {
		panic(err)
	}
	notes, err := boxeq.NewBox(base)
	if err != nil {
		panic(err)
	}
	if err := main.Constrain().At(10, 40).Width(100).Err(); err != nil {
		panic(err)
	}
	err = notes.Constrain().Left(main.Left()).Right(main.Right()).
		Bottom(boxeq.Const(640)).Top(main.Bottom().Plus(5)).Err()
	if err != nil {
		panic(err)
	}
	// The base deliberately leaves both heights unresolved.
	for _, height := range []float64{85, 145} {
		trial, err := base.Clone()
		if err != nil {
			panic(err)
		}
		trialMain, err := main.Rebind(trial)
		if err != nil {
			panic(err)
		}
		trialNotes, err := notes.Rebind(trial)
		if err != nil {
			panic(err)
		}
		if err := trialNotes.Constrain().Height(height).Err(); err != nil {
			panic(err)
		}
		geometry, err := trialMain.Geometry()
		if err != nil {
			panic(err)
		}
		mainHeight := geometry.Corners[2].Y() - geometry.Corners[0].Y()
		fmt.Printf("notes %.0f -> main %.0f\n", height, mainHeight)
	}
	_, known := main.Height().Value()
	fmt.Println("base height known:", known)
	// Output:
	// notes 85 -> main 510
	// notes 145 -> main 450
	// base height known: false
}
