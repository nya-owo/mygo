package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// Scene paints s, a frame of the window's size another engine of this
// module built, where the painter paints: over what was painted before it
// and under what is painted after it. It copies what s holds, which its
// owner may then build anew; the canvases s draws are drawn with the
// window's. s takes no pose, clip or opacity of the element, which fills
// the window. A frame of another size is not painted.
func (p *Painter) Scene(s *scene.Scene) {
	if s == nil || s.Width != p.s.Width || s.Height != p.s.Height {
		return
	}
	to := p.s
	from := len(to.Ops)
	glyphs, stops := int32(len(to.Glyphs)), int32(len(to.Stops))
	effects, wide := int32(len(to.Effects)), len(to.Wide)
	to.Ops = append(to.Ops, s.Ops...)
	to.Glyphs = append(to.Glyphs, s.Glyphs...)
	to.Stops = append(to.Stops, s.Stops...)
	to.Canvases = append(to.Canvases, s.Canvases...)
	if len(s.Wide) > 0 && wide+len(s.Wide) <= math.MaxUint16 {
		if wideOn.Load() == nil {
			// Its colors were not made with package style's.
			wideHook{}.EnableWide()
		}
		to.Wide = append(to.Wide, s.Wide...)
	} else {
		wide = -1 // the nearest sRGB colors
	}
	if len(s.Effects) > 0 {
		enableEffects()
		for _, fx := range s.Effects {
			fx.Uniforms, fx.WideUniforms, fx.Instances = p.keepWords(fx.Uniforms), p.keepWords(fx.WideUniforms), p.keepWords(fx.Instances)
			if fx.Glyphs != ([2]int32{}) {
				fx.Glyphs[0] += glyphs
				fx.Glyphs[1] += glyphs
			}
			to.Effects = append(to.Effects, fx)
		}
	}
	moveWide := func(w uint16) uint16 {
		if w == 0 || wide < 0 {
			return 0
		}
		return w + uint16(wide)
	}
	for i := from; i < len(to.Ops); i++ {
		op := &to.Ops[i]
		switch op.Kind {
		case scene.OpGlyphs:
			op.Start += glyphs
			op.End += glyphs
		case scene.OpEffect:
			op.Start += effects
		}
		if op.Stops != ([2]int32{}) {
			op.Stops[0] += stops
			op.Stops[1] += stops
		}
		op.Wide = moveWide(op.Wide)
	}
	for i := int(glyphs); i < len(to.Glyphs); i++ {
		to.Glyphs[i].Wide = moveWide(to.Glyphs[i].Wide)
	}
	p.copiedHoles(int32(from))
	if from == 0 {
		// The first thing the window paints is its background.
		to.Background = s.Background
	}
	if s.Zoom != 0 {
		to.Scale, to.Zoom = s.Scale, s.Zoom
	}
}
