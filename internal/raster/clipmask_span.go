package raster

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// ClipSpans tells, a row of the frame at a time, which pixels of a clip
// that a transform maps transformedCoverage finds covered whole or not at
// all, so that only those near its edges take it: a card turning over in
// perspective took it at each of its pixels, tens of milliseconds a frame.
//
// A row of the frame is a line in the clip's coordinates, along which they
// are linear over linear: that a point is in a rectangle there are four
// linear inequalities.
type ClipSpans struct {
	inv [3][3]float64
	// whole are rectangles of the clip's coordinates, one between the
	// corners of its left and right sides and one between those of its top
	// and bottom, further in than a pixel reaches; some is one past which
	// no pixel reaches into the clip.
	whole [2]rectEdges
	some  rectEdges
	// reach is how far into the clip's coordinates a pixel does, at most.
	reach float64
	// x0 and x1 are the centers of the row's first and last pixels.
	x0, x1 float64
	ok     bool
}

type rectEdges struct{ x0, y0, x1, y1 float64 }

// NewClipSpans returns the spans of a clip that a transform maps, for the
// pixels of area. It has none where a part of area is behind the viewer or
// close to its horizon, nor for one with continuous corners.
func NewClipSpans(s *scene.ClipShape, area image.Rectangle) ClipSpans {
	inv, ok := s.Transform.Inverse()
	if !ok {
		return ClipSpans{}
	}
	return newClipSpans(s, scene.Corners(s.Rect, s.Radii, s.Continuous), inv, area)
}

func newClipSpans(s *scene.ClipShape, radii [4]float32, inv scene.Affine, area image.Rectangle) ClipSpans {
	var c ClipSpans
	m := s.Transform
	if !m.Set || !inv.Set || area.Empty() || radii[0] < 0 || radii[1] < 0 || radii[2] < 0 || radii[3] < 0 {
		return c
	}
	k := 1.0
	if inv.Behind {
		k = -1
	}
	c.inv = [3][3]float64{
		{float64(inv.A), float64(inv.C), float64(inv.X)},
		{float64(inv.B), float64(inv.D), float64(inv.Y)},
		{float64(inv.G), float64(inv.H), k},
	}
	// How far into the clip's coordinates half a pixel reaches, at most:
	// their numerators and divisor are linear, so that each is largest and
	// smallest at a corner of area, and so are the coordinates.
	least, farX, farY := math.Inf(1), 0.0, 0.0
	for _, p := range [4][2]float64{
		{float64(area.Min.X) - 1, float64(area.Min.Y) - 1}, {float64(area.Max.X) + 1, float64(area.Min.Y) - 1},
		{float64(area.Min.X) - 1, float64(area.Max.Y) + 1}, {float64(area.Max.X) + 1, float64(area.Max.Y) + 1},
	} {
		w := c.inv[2][0]*p[0] + c.inv[2][1]*p[1] + c.inv[2][2]
		if !(w > 1e-3) {
			return c
		}
		x := (c.inv[0][0]*p[0] + c.inv[0][1]*p[1] + c.inv[0][2]) / w
		y := (c.inv[1][0]*p[0] + c.inv[1][1]*p[1] + c.inv[1][2]) / w
		if m.Perspective() && !(m.W(float32(x), float32(y)) > 1e-3) {
			return c
		}
		least, farX, farY = min(least, w), max(farX, math.Abs(x)), max(farY, math.Abs(y))
	}
	var reach float64
	for _, d := range [2][2]float64{{0.5, 0.5}, {0.5, -0.5}} {
		w := math.Abs(c.inv[2][0]*d[0] + c.inv[2][1]*d[1])
		x := math.Abs(c.inv[0][0]*d[0]+c.inv[0][1]*d[1]) + farX*w
		y := math.Abs(c.inv[1][0]*d[0]+c.inv[1][1]*d[1]) + farY*w
		reach = max(reach, (x+y)/least)
	}
	// Twice that, as transformedCoverage has it, and some more, for what it
	// rounds: it works in float32.
	reach = 2.02*reach + 0.02 + 1e-5*(farX+farY)
	if !(reach < 1e6) {
		return c
	}
	r := rectEdges{float64(s.Rect.X), float64(s.Rect.Y), float64(s.Rect.X) + float64(s.Rect.W), float64(s.Rect.Y) + float64(s.Rect.H)}
	corner := reach
	for _, v := range radii {
		corner = max(corner, float64(v)+reach)
	}
	c.whole = [2]rectEdges{
		{r.x0 + reach, r.y0 + corner, r.x1 - reach, r.y1 - corner},
		{r.x0 + corner, r.y0 + reach, r.x1 - corner, r.y1 - reach},
	}
	c.some = rectEdges{r.x0 - reach, r.y0 - reach, r.x1 + reach, r.y1 + reach}
	c.x0, c.x1 = float64(area.Min.X)+0.5, float64(area.Max.X)-0.5
	c.reach, c.ok = reach, true
	return c
}

// Holds reports whether the clip covers whole each pixel that reaches into
// the quadrilateral of these corners, in the clip's coordinates.
func (c *ClipSpans) Holds(corners [4][2]float32) bool {
	if !c.ok {
		return false
	}
	for i := range c.whole {
		w, in := &c.whole[i], true
		for _, p := range corners {
			x, y := float64(p[0]), float64(p[1])
			in = in && x-c.reach >= w.x0 && x+c.reach <= w.x1 && y-c.reach >= w.y0 && y+c.reach <= w.y1
		}
		if in {
			return true
		}
	}
	return false
}

// Local returns where the point (x, y) of the frame is in the clip's
// coordinates, and whether it is anywhere in front of the viewer.
func (c *ClipSpans) Local(x, y float32) (lx, ly float32, ok bool) {
	fx, fy := float64(x), float64(y)
	w := c.inv[2][0]*fx + c.inv[2][1]*fy + c.inv[2][2]
	if !c.ok || !(w > 1e-3) {
		return 0, 0, false
	}
	return float32((c.inv[0][0]*fx + c.inv[0][1]*fy + c.inv[0][2]) / w), float32((c.inv[1][0]*fx + c.inv[1][1]*fy + c.inv[1][2]) / w), true
}

// row returns the pixels [lo, hi) of row y out of which the clip covers
// nothing, and [slo, shi) that it covers whole.
func (c *ClipSpans) row(y int) (lo, hi, slo, shi int) {
	fy := float64(y) + 0.5
	if a, b := c.within(&c.some, fy); a <= b {
		lo, hi = int(math.Floor(a-0.5)), int(math.Ceil(b-0.5))+1
	}
	a, b := c.within(&c.whole[0], fy)
	a1, b1 := c.within(&c.whole[1], fy)
	switch {
	case a > b:
		a, b = a1, b1
	case a1 > b1:
	case a1 <= b && a <= b1: // they overlap
		a, b = min(a, a1), max(b, b1)
	case b1-a1 > b-a:
		a, b = a1, b1
	}
	if a <= b {
		slo, shi = int(math.Ceil(a-0.5)), int(math.Floor(b-0.5))+1
	}
	return lo, hi, slo, shi
}

// within returns from where to where along the row at y the points lie in
// r, from > to when none does.
func (c *ClipSpans) within(r *rectEdges, y float64) (from, to float64) {
	from, to = c.x0, c.x1
	if r.x0 > r.x1 || r.y0 > r.y1 {
		return 1, 0
	}
	q := c.inv[2][1]*y + c.inv[2][2]
	for axis, at := range [2][2]float64{{r.x0, r.x1}, {r.y0, r.y1}} {
		a, p := c.inv[axis][0], c.inv[axis][1]*y+c.inv[axis][2]
		for side, edge := range at {
			// (a x + p) / (g x + q) is past edge, the divisor positive.
			k, n := a-edge*c.inv[2][0], p-edge*q
			if side == 1 {
				k, n = -k, -n
			}
			switch {
			case k > 0:
				from = max(from, -n/k)
			case k < 0:
				to = min(to, -n/k)
			case n < 0:
				return 1, 0
			}
		}
	}
	return from, to
}
