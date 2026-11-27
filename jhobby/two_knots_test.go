package jhobby_test

import (
	"math"
	"testing"

	"github.com/npillmayer/arithm"
	"github.com/npillmayer/arithm/jhobby"
)

func assertControlPoint(t *testing.T, label string, got, want arithm.Pair) {
	t.Helper()
	if math.IsNaN(got.X()) || math.IsNaN(got.Y()) || math.IsInf(got.X(), 0) || math.IsInf(got.Y(), 0) {
		t.Fatalf("%s is not finite: %v", label, got)
	}
	if math.Abs(got.X()-want.X()) > 1e-7 || math.Abs(got.Y()-want.Y()) > 1e-7 {
		t.Errorf("%s = %v, want %v", label, got, want)
	}
}

func TestTwoKnotCurlControls(t *testing.T) {
	for _, tt := range []struct {
		name                  string
		start, end            arithm.Pair
		outTension, inTension float64
		startCurl, endCurl    float64
		wantPost, wantPre     arithm.Pair
	}{
		{
			name: "horizontal defaults", start: arithm.P(0, 0), end: arithm.P(3, 0),
			outTension: 1, inTension: 1, startCurl: 1, endCurl: 1,
			wantPost: arithm.P(1, 0), wantPre: arithm.P(2, 0),
		},
		{
			name: "vertical defaults", start: arithm.P(4, -2), end: arithm.P(4, 7),
			outTension: 1, inTension: 1, startCurl: 1, endCurl: 1,
			wantPost: arithm.P(4, 1), wantPre: arithm.P(4, 4),
		},
		{
			name: "reversed diagonal defaults", start: arithm.P(2, -3), end: arithm.P(-7, 9),
			outTension: 1, inTension: 1, startCurl: 1, endCurl: 1,
			wantPost: arithm.P(-1, 1), wantPre: arithm.P(-4, 5),
		},
		{
			name: "equal tensions", start: arithm.P(0, 0), end: arithm.P(6, 0),
			outTension: 2, inTension: 2, startCurl: 1, endCurl: 1,
			wantPost: arithm.P(1, 0), wantPre: arithm.P(5, 0),
		},
		{
			name: "unequal tensions", start: arithm.P(-2, 1), end: arithm.P(10, 7),
			outTension: 2, inTension: 4, startCurl: 1, endCurl: 1,
			wantPost: arithm.P(0, 2), wantPre: arithm.P(9, 6.5),
		},
		{
			name: "reciprocal curls", start: arithm.P(0, 0), end: arithm.P(3, 0),
			outTension: 1, inTension: 1, startCurl: 0.5, endCurl: 2,
			wantPost: arithm.P(1, 0), wantPre: arithm.P(2, 0),
		},
		{
			name: "other curls", start: arithm.P(0, 0), end: arithm.P(3, 0),
			outTension: 1, inTension: 1, startCurl: 2, endCurl: 3,
			wantPost: arithm.P(1, 0), wantPre: arithm.P(2, 0),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, reuse := range []bool{false, true} {
				name := "allocated controls"
				if reuse {
					name = "supplied controls"
				}
				t.Run(name, func(t *testing.T) {
					path := jhobby.Nullpath().Knot(tt.start).
						TensionCurve(tt.outTension, tt.inTension).Knot(tt.end).End()
					// Leave the default curls implicit to exercise ordinary Knot usage.
					if tt.startCurl != 1 {
						path.SetPostCurl(0, tt.startCurl)
					}
					if tt.endCurl != 1 {
						path.SetPreCurl(1, tt.endCurl)
					}
					var supplied *jhobby.Controls
					if reuse {
						supplied = path.Controls
					}
					controls, err := jhobby.FindHobbyControls(path, supplied)
					if err != nil {
						t.Fatal(err)
					}
					if controls == nil {
						t.Fatal("no controls returned")
					}
					if reuse && controls != supplied {
						t.Fatal("supplied control container was replaced")
					}
					assertControlPoint(t, "outgoing control", controls.PostControl(0), tt.wantPost)
					assertControlPoint(t, "incoming control", controls.PreControl(1), tt.wantPre)
				})
			}
		})
	}
}

func TestTwoKnotEndpointDirections(t *testing.T) {
	for _, tt := range []struct {
		name       string
		start, end bool
	}{
		{name: "start direction", start: true},
		{name: "end direction", end: true},
		{name: "both directions", start: true, end: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := jhobby.Nullpath().Knot(arithm.P(0, 0)).Curve().Knot(arithm.P(6, 0)).End()
			if tt.start {
				path.SetPostDir(0, arithm.P(1, 1))
			}
			if tt.end {
				path.SetPreDir(1, arithm.P(1, -1))
			}
			controls, err := jhobby.FindHobbyControls(path, nil)
			if err != nil {
				t.Fatal(err)
			}
			// These tangents describe an arch, not the straight chord. With unit
			// curls, either explicit tangent also determines the opposite one.
			offset := 4 * (math.Sqrt2 - 1)
			assertControlPoint(t, "outgoing control", controls.PostControl(0), arithm.P(offset, offset))
			assertControlPoint(t, "incoming control", controls.PreControl(1), arithm.P(6-offset, offset))
		})
	}
}
