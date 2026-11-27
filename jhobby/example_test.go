package jhobby_test

import (
	"fmt"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/jhobby"
)

func ExampleFindHobbyControls() {
	path := jhobby.Nullpath().
		Knot(arithm.P(0, 0)).Curve().
		Knot(arithm.P(3, 0)).End()
	controls, err := jhobby.FindHobbyControls(path, nil)
	if err != nil {
		panic(err)
	}
	// Cubic order: start, outgoing control, incoming control, end.
	fmt.Println(path.Z(0), controls.PostControl(0).Zap(),
		controls.PreControl(1).Zap(), path.Z(1))
	// Output: (0,0) (1,0) (2,0) (3,0)
}
