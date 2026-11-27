// Package arithm provides two-dimensional points, affine transformations, and
// floating-point tolerance helpers.
//
// Construct a point with P, transform it using Pair methods, or combine matrices
// returned by Identity, Translation, and Rotation. Angles are in radians.
// AT.Combine applies transformations in call order: m.Combine(n) applies m,
// followed by n.
//
// Is0, Is1, Zap, and Round use the package-wide Epsilon. Pair transformations
// normalize near-zero coordinates; AT.Transform leaves its result unnormalized.
// Coordinates have no prescribed unit.
//
// Related packages in this module provide linear expressions and incremental
// equation solving (github.com/npillmayer/arithm/polyn), symbolic rectangles
// (github.com/npillmayer/arithm/boxeq), and Hobby spline interpolation
// (github.com/npillmayer/arithm/jhobby).
package arithm
