/*
BSD License

Copyright (c) Norbert Pillmayer
All rights reserved. Please refer to the license file for more information.
*/

// Package jhobby constructs paths and computes cubic Bézier control points using
// John Hobby's spline interpolation algorithm, as used in MetaFont and MetaPost.
//
// # Building and solving a path
//
// Start with Nullpath, alternate knots and join specifications, and finish with
// End for an open path or Cycle for a closed path. Knots are arithm.Pair values.
// Builder methods mutate and return the same Path; they do not compute controls.
//
// Call FindHobbyControls to validate the geometry and calculate control points.
// Pass nil to obtain a separate Controls container, or path.Controls to fill the
// container created by Nullpath. Solving with nil does not assign path.Controls.
// Recompute controls after changing knots or join parameters.
//
// # Using the result
//
// The cubic segment from knot i to knot j consists of path.Z(i),
// controls.PostControl(i), controls.PreControl(j), and path.Z(j), in that order.
// Open paths have N()-1 segments; closed paths have N() segments, with the last
// joining knot N()-1 to knot 0. Store each closed-path knot once. AsString formats
// a path and optional controls for diagnostics; it is not a renderer.
//
// # Parameters and limits
//
// DirKnot sets a tangent vector; CurlKnot sets boundary curl; TensionCurve adjusts
// the outgoing and incoming tensions of a join. The default tension and curl are
// 1. Tension setters clamp finite inputs to [0.75, 4]; negative values do not
// implement MetaPost's "at least" convention. AppendSubpath is a placeholder.
// Line sets curl parameters but does not enforce an independent straight-segment
// constraint. Controls setters store results, not constraints for the solver.
//
// Open paths need at least two knots; closed paths need at least three. Knots
// must be finite and adjacent knots more than 1e-7 apart. Validation does not
// check all optional parameters; callers should supply finite values and nonzero
// direction vectors. Results can differ slightly from MetaFont's calculations.
// A two-knot open segment without explicit endpoint directions is straight,
// with control distances determined by its tensions. Calculated controls are
// not checked for finiteness.
// Paths and control containers are mutable and require sequential access.
package jhobby

import "fmt"

// AsString formats a non-nil path and optional control points for diagnostics.
// Pass nil for contr to print only knots on one line. Supplying controls adds
// line breaks and displays missing controls as (<unknown>).
//
// Example, a circle of radius 1 around (2,1):
//
//	(1,1) .. controls (1.0000,1.5523) and (1.4477,2.0000)
//	  .. (2,2) .. controls (2.5523,2.0000) and (3.0000,1.5523)
//	  .. (3,1) .. controls (3.0000,0.4477) and (2.5523,0.0000)
//	  .. (2,0) .. controls (1.4477,0.0000) and (1.0000,0.4477)
//	  .. cycle
//
// The format is not fully equivalent to MetaFont's, but close.
func AsString(path *Path, contr *Controls) string {
	var s string
	for i := 0; i < path.N(); i++ {
		pt := path.Z(i)
		if i > 0 {
			if contr != nil {
				s += fmt.Sprintf(" and %s\n  .. ", ptstring(contr.PreControl(i), true))
			} else {
				s += " .. "
			}
		}
		s += fmt.Sprintf("%s", ptstring(pt, false))
		if contr != nil && (i < path.N()-1 || path.IsCycle()) {
			s += fmt.Sprintf(" .. controls %s", ptstring(contr.PostControl(i), true))
		}
	}
	if path.IsCycle() {
		if contr != nil {
			s += fmt.Sprintf(" and %s\n ", ptstring(contr.PreControl(0), true))
		}
		s += " .. cycle"
	}
	return s
}
