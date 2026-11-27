/*
BSD License

Copyright (c) Norbert Pillmayer

All rights reserved.

Please refer to the license file for more information.
*/

package arithm

import (
	"fmt"
	"math"
	"math/cmplx"

	"github.com/npillmayer/schuko/tracing"
)

// tracer writes to trace with key 'arithm'
func tracer() tracing.Trace {
	return tracing.Select("arithm")
}

// === Numeric Data Type =====================================================

// Deg2Rad is the factor for converting degrees to radians.
var Deg2Rad float64 = 0.01745329251

// Epsilon is the absolute tolerance used by Is0, Is1, Zap, and Round.
// Its default is 1e-7. It is shared by clients of this package, including polyn;
// changing it affects subsequent calculations and requires synchronization.
var Epsilon float64 = 0.0000001

// Is0 reports whether the absolute value of n is at most Epsilon.
func Is0(n float64) bool {
	return math.Abs(n) <= Epsilon
}

// Is1 reports whether n differs from 1 by at most Epsilon.
func Is1(n float64) bool {
	return math.Abs(1-n) <= Epsilon
}

// Zap returns zero if Is0(n), and otherwise returns n unchanged.
func Zap(n float64) float64 {
	if Is0(n) {
		n = 0
	}
	return n
}

// Round rounds n to the nearest multiple of Epsilon, with ties away from zero.
func Round(n float64) float64 {
	return math.Round(n/Epsilon) * Epsilon
}

// === Pair Data Type ========================================================

// Pair is a two-dimensional point or vector backed by a complex128.
// Its real and imaginary parts are X and Y. The zero value is (0,0).
// Methods return new values; ordinary addition and subtraction also work.
type Pair complex128

// Origin is the point (0,0).
var Origin = P(float64(0), float64(0))

// String formats p as (x,y).
func (p Pair) String() string {
	return fmt.Sprintf("(%g,%g)", real(p), imag(p))
}

// C returns a Pair as a complex number.
func (p Pair) C() complex128 {
	return complex128(p)
}

// C2P converts a complex number to a Pair. If c contains NaN or infinity,
// it logs an error and returns (0,0).
func C2P(c complex128) Pair {
	if cmplx.IsNaN(c) || cmplx.IsInf(c) {
		tracer().Errorf("created pair for complex.NaN")
		return P(0, 0)
	}
	return P(real(c), imag(c))
}

// P constructs a point or vector from x and y without validating the coordinates.
func P(x, y float64) Pair {
	return Pair(complex(x, y))
}

// F returns the x and y coordinates of p.
func (p Pair) F() (float64, float64) {
	px := real(p.C())
	py := imag(p.C())
	return px, py
}

// X returns the x coordinate of p.
func (p Pair) X() float64 {
	return real(p.C())
}

// Y returns the y coordinate of p.
func (p Pair) Y() float64 {
	return imag(p.C())
}

// Zap returns a copy of p with near-zero coordinates replaced by zero.
func (p Pair) Zap() Pair {
	p = P(Zap(p.X()), Zap(p.Y()))
	return p
}

// IsOrigin reports whether p equals Origin within the tolerance used by Equal.
func (p Pair) IsOrigin() bool {
	return p.Equal(Origin)
}

// Equal reports whether the coordinates of p and p2.Zap() differ by at most
// Epsilon. This is an approximate comparison, not exact complex equality.
func (p Pair) Equal(p2 Pair) bool {
	p2 = p2.Zap()
	return Is0(p.X()-p2.X()) && Is0(p.Y()-p2.Y())
}

// Scaled returns a new pair scaled by factor a.
func (p Pair) Scaled(a float64) Pair {
	return P(p.X()*a, p.Y()*a).Zap()
}

// XScaled returns a new pair x-scaled by factor a.
func (p Pair) XScaled(a float64) Pair {
	return P(p.X()*a, p.Y()).Zap()
}

// YScaled returns a new pair y-scaled by factor a.
func (p Pair) YScaled(a float64) Pair {
	return P(p.X(), p.Y()*a).Zap()
}

// Shifted returns a new pair translated by v.
func (p Pair) Shifted(v Pair) Pair {
	T := Translation(v)
	return T.Transform(p).Zap()
}

// Rotated returns p rotated around the origin by theta radians counterclockwise
// in a coordinate system with Y increasing upward.
func (p Pair) Rotated(theta float64) Pair {
	T := Rotation(theta)
	return T.Transform(p).Zap()
}

// Rotatedaround returns p rotated around v by theta radians, with the same
// orientation as Rotated.
func (p Pair) Rotatedaround(v Pair, theta float64) Pair {
	return p.Shifted(-v).Rotated(theta).Shifted(v).Zap()
}

// === Affine Transformations ================================================

// AT is a 3×3 affine transformation matrix stored as nine row-major values.
// Use Identity, Translation, or Rotation to construct one; the zero value is
// not a usable matrix. Assignment shares the underlying slice, whereas Combine
// returns a new matrix. Transform treats its argument as a point with homogeneous
// coordinate 1, so translation affects it.
type AT []float64 // a 3x3 matrix, flattened by rows

// Internal constructor. Clients implicitely use this as a starting point for
// transform combinations.
func newAT() AT {
	m := make([]float64, 9)
	return m
}

func (m AT) get(row, col int) float64 {
	return m[row*3+col]
}

func (m AT) set(row, col int, value float64) {
	m[row*3+col] = value
}

func (m AT) row(row int) []float64 {
	return m[row*3 : (row+1)*3]
}

func (m AT) col(col int) []float64 {
	c := make([]float64, 3)
	c[0] = m[col]
	c[1] = m[3+col]
	c[2] = m[6+col]
	return c
}

// Identity returns a new identity transformation.
func Identity() AT {
	m := newAT()
	m.set(0, 0, 1.0)
	m.set(1, 1, 1.0)
	m.set(2, 2, 1.0)
	return m
}

// Translation returns a transformation that adds p to a point.
func Translation(p Pair) AT {
	m := Identity()
	m.set(0, 2, p.X())
	m.set(1, 2, p.Y())
	return m
}

// Rotation returns a transformation that rotates a point around the origin by
// theta radians counterclockwise in a coordinate system with Y increasing upward.
func Rotation(theta float64) AT {
	m := newAT()
	sin := math.Sin(theta)
	cos := math.Cos(theta)
	m.set(0, 0, cos)
	m.set(0, 1, -sin)
	m.set(1, 0, sin)
	m.set(1, 1, cos)
	m.set(2, 2, 1.0)
	return m
}

// String formats the matrix as three rows separated by vertical bars.
func (m AT) String() string {
	s := fmt.Sprintf("[%g,%g,%g|%g,%g,%g|%g,%g,%g]",
		m[0], m[1], m[2], m[3], m[4], m[5], m[6], m[7], m[8])
	return s
}

// v1 × v2, v.n = [a,b,c]
func dotProd(vec1, vec2 []float64) float64 {
	p1 := vec1[0] * vec2[0]
	p2 := vec1[1] * vec2[1]
	p3 := vec1[2] * vec2[2]
	return p1 + p2 + p3
}

// Combine returns the transformation that applies m first and n second.
// The result is the matrix product n*m; neither input is changed.
func (m AT) Combine(n AT) AT {
	o := newAT()
	for row := range 3 {
		for col := range 3 {
			o.set(row, col, dotProd(n.row(row), m.col(col)))
		}
	}
	return o
}

func (m *AT) multiplyVector(v []float64) []float64 {
	c := make([]float64, 3)
	c[0] = dotProd(m.row(0), v)
	c[1] = dotProd(m.row(1), v)
	c[2] = dotProd(m.row(2), v)
	return c
}

// Transform returns m applied to p. Neither m nor p is changed, and the result
// is not rounded or normalized with Zap.
func (m AT) Transform(p Pair) Pair {
	c := make([]float64, 3)
	c[0] = p.X()
	c[1] = p.Y()
	c[2] = 1.0
	c = m.multiplyVector(c)
	return P(c[0], c[1])
}
