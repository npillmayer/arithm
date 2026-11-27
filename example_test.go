package arithm_test

import (
	"fmt"
	"math"

	"github.com/npillmayer/arithm"
)

func ExampleAT_Combine() {
	p := arithm.P(2, 1)
	fmt.Println(p.Shifted(arithm.P(3, -1)))
	fmt.Println(p.Scaled(2))

	// Translate first, then rotate around the origin.
	m := arithm.Translation(arithm.P(3, 0)).
		Combine(arithm.Rotation(math.Pi / 2))
	q := m.Transform(p)
	fmt.Printf("(%.0f,%.0f)\n", q.X(), q.Y())
	// Output:
	// (5,0)
	// (4,2)
	// (-1,5)
}
