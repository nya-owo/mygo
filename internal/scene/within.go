package scene

import "math"

// Within returns the scale k and the translation (x, y) that take the
// coordinates m maps to those outer does, where m is outer after no more
// than these: a point p of m's is k*p + (x, y) of outer's. ok is false for
// any other m, as one turned within outer.
func (m Affine) Within(outer Affine) (k, x, y float32, ok bool) {
	if m == outer {
		return 1, 0, 0, true
	}
	q, n := outer.matrix(), m.matrix()
	// The adjugate, the inverse but for a factor.
	var adj, p [3][3]float64
	for i := range 3 {
		for j := range 3 {
			r0, r1, c0, c1 := (j+1)%3, (j+2)%3, (i+1)%3, (i+2)%3
			adj[i][j] = q[r0][c0]*q[r1][c1] - q[r0][c1]*q[r1][c0]
		}
	}
	for i := range 3 {
		for j := range 3 {
			p[i][j] = adj[i][0]*n[0][j] + adj[i][1]*n[1][j] + adj[i][2]*n[2][j]
		}
	}
	// The determinant of outer, whose sign the last entry shares where m
	// shows the same side of the plane.
	det := q[0][0]*adj[0][0] + q[0][1]*adj[1][0] + q[0][2]*adj[2][0]
	w := p[2][2]
	if math.Abs(det) < 1e-9 || !(w*det > 0) {
		return 0, 0, 0, false
	}
	s := p[0][0] / w
	// Far less than a pixel over the size of a frame.
	if !(s > 1e-3) || math.Abs(p[1][1]/w-s) > 1e-5*s || math.Abs(p[0][1]/w) > 1e-5*s || math.Abs(p[1][0]/w) > 1e-5*s ||
		math.Abs(p[2][0]/w) > 1e-8 || math.Abs(p[2][1]/w) > 1e-8 {
		return 0, 0, 0, false
	}
	return float32(s), float32(p[0][2] / w), float32(p[1][2] / w), true
}
