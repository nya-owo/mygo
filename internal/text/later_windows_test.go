//go:build windows && (amd64 || arm64)

package text

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// Glyphs left for FinishGlyphs (LaterGlyphs) come out as those rasterized
// as the text is painted: the same places, sizes and pixels, those shown
// more than once and by several scenes too, and nothing left to do after.
func TestLaterGlyphsDrawTheSame(t *testing.T) {
	const w, h = 700, 160
	texts := []string{"Hamburgefonstiv, iiii", "春眠不觉晓，处处闻啼鸟", "a👋b  c", ""}
	paint := func(later bool) (*System, []*scene.Scene) {
		s := newSystem()
		s.BeginFrame()
		if later {
			s.LaterGlyphs()
		}
		scenes := []*scene.Scene{{}, {}}
		for i, text := range texts {
			for j, scale := range []float32{1, 1.5, 1.38} {
				l := s.Layout(Params{Text: text, Style: Style{Size: 16}})
				for _, into := range scenes {
					s.AppendGlyphs(into, l, 3.3+float32(200*j), 5+float32(24*i), scale, 0.25, 0, 0, h*4, Shade(0), false, j != 2, scene.Color{R: 255, G: 255, B: 255, A: 255}, 0)
				}
			}
		}
		if later {
			if len(s.later.jobs) == 0 {
				t.Fatal("no glyph was left for later")
			}
			s.FinishGlyphs()
			if len(s.later.jobs) != 0 || len(s.later.shows) != 0 || s.later.on {
				t.Fatalf("left after FinishGlyphs: %d glyphs, shown %d times, on %v", len(s.later.jobs), len(s.later.shows), s.later.on)
			}
		}
		return s, scenes
	}
	// ink is what g shows: its place and its pixels.
	type ink struct {
		x, y, w, h float32
		pix        string
	}
	inks := func(s *System, sc *scene.Scene) (all []ink) {
		for _, g := range sc.Glyphs {
			if g.W == 0 || g.H == 0 {
				continue
			}
			if g.W < 0 {
				t.Fatalf("a glyph is still blank: %+v", g)
			}
			a := s.MaskAtlas
			if g.Colored || g.Subpixel {
				a = s.ColorAtlas
			}
			var pix []byte
			for y := range int(g.VH) {
				at := ((int(g.V)+y)*a.W + int(g.U)) * a.BPP
				pix = append(pix, a.Pix[at:at+int(g.UW)*a.BPP]...)
			}
			all = append(all, ink{g.X, g.Y, g.W, g.H, string(pix)})
		}
		return all
	}
	s0, now := paint(false)
	s1, after := paint(true)
	for i := range now {
		a, b := inks(s0, now[i]), inks(s1, after[i])
		if len(a) < 40 {
			t.Fatalf("scene %d shows %d glyphs", i, len(a))
		}
		if !slices.Equal(a, b) {
			t.Errorf("scene %d: %d glyphs painted at once, %d left for later, and they differ", i, len(a), len(b))
		}
	}
}
