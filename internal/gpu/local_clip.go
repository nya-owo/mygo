package gpu

import (
	"image"
	"math"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// localClip has the shader cut in, drawn under m, to the transformed clips
// of the stack without a mask of them, and reports whether it can. A clip
// that covers all of the pixels in shows at takes no cutting, as the sheet
// of a calendar around its text; one that is left is evaluated in the
// frame, or, where in shares its transform but for a scale, in
// in's coordinates (Transform1.w 4). A mask of a clip that an animation turns is rasterized
// and uploaded anew on each frame.
func (b *Builder) localClip(in *Instance, m scene.Affine, c *clip) bool {
	if !b.LocalClips || !c.moved || c.masks {
		return false
	}
	r := scene.Rect{X: in.Rect[0], Y: in.Rect[1], W: in.Rect[2], H: in.Rect[3]}
	if b.extent != (scene.Rect{}) {
		r = b.extent
	}
	// What the shader draws beyond the rectangle.
	e := float32(1)
	if in.Params[0] == 1 {
		e = 3*in.Params[2] + 1
	}
	r = scene.Rect{X: r.X - e, Y: r.Y - e, W: r.W + 2*e, H: r.H + 2*e}
	var left *clip
	for i := range b.stack {
		k := &b.stack[i]
		if continuous(k.radii) {
			return false
		}
		if !k.shape.Transform.Set && k.radii == [4]float32{} && integerClip(k.rect) {
			continue // the batch scissor implements these edges exactly
		}
		if !b.anywhere && b.clipHolds(k, r, m, c.scissor) {
			continue
		}
		if left != nil {
			return false
		}
		left = k
	}
	switch {
	case left == nil:
		s := c.scissor
		in.Clip, in.ClipRadii = [4]float32{float32(s.Left), float32(s.Top), float32(s.Right - s.Left), float32(s.Bottom - s.Top)}, [4]float32{}
	case !left.shape.Transform.Set:
		in.Clip, in.ClipRadii = rect(left.rect), left.radii
	default:
		// As the number of a calendar's page, scaled within the page.
		if !m.Set {
			return false // drawn in the frame, not in coordinates of its own
		}
		k, x, y, ok := m.Within(left.shape.Transform)
		if !ok {
			return false
		}
		r, radii := left.rect, left.radii
		in.Clip = [4]float32{(r.X - x) / k, (r.Y - y) / k, r.W / k, r.H / k}
		in.ClipRadii = [4]float32{radii[0] / k, radii[1] / k, radii[2] / k, radii[3] / k}
		in.Transform1[3] = 4
	}
	return true
}

// clipHolds proves that k covers by 1 each pixel of scissor that what m
// maps the rectangle r to reaches.
func (b *Builder) clipHolds(k *clip, r scene.Rect, m scene.Affine, scissor Scissor) bool {
	if !k.shape.Transform.Set {
		q := m.Bounds(r)
		x0, y0 := max(float32(math.Floor(float64(q.X)))-1, float32(scissor.Left)), max(float32(math.Floor(float64(q.Y)))-1, float32(scissor.Top))
		x1, y1 := min(float32(math.Ceil(float64(q.X+q.W)))+1, float32(scissor.Right)), min(float32(math.Ceil(float64(q.Y+q.H)))+1, float32(scissor.Bottom))
		return x0 >= x1 || y0 >= y1 || clipOpaqueWithin(k, scene.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
	}
	if k.spans == 0 {
		area := image.Rect(int(k.scissor.Left), int(k.scissor.Top), int(k.scissor.Right), int(k.scissor.Bottom))
		b.spans = append(b.spans, raster.NewClipSpans(&k.shape, area))
		k.spans = int32(len(b.spans))
	}
	s := &b.spans[k.spans-1]
	corners := [4][2]float32{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X + r.W, r.Y + r.H}, {r.X, r.Y + r.H}}
	if k.shape.Transform == m {
		return s.Holds(corners)
	}
	for i, p := range corners {
		if m.W(p[0], p[1]) < 1e-3 {
			return false
		}
		x, y := m.Point(p[0], p[1])
		var ok bool
		if corners[i][0], corners[i][1], ok = s.Local(x, y); !ok {
			return false
		}
	}
	return s.Holds(corners)
}
