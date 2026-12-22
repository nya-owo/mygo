package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestPainterScene checks that a scene painted into a window's points at
// its own glyphs, stops and effects there, after those painted before it.
func TestPainterScene(t *testing.T) {
	fx := &scene.Effect{}
	var other scene.Scene
	other.Reset(100, 50, scene.Color{})
	other.Background = scene.Color{R: 9, A: 255}
	other.Glyphs = []scene.Glyph{{X: 1}, {X: 2}}
	other.Stops = []scene.Stop{{}, {}}
	other.Words = []uint32{7, 8}
	other.Effects = []scene.EffectOp{{Effect: fx, Uniforms: other.Words[:2], Glyphs: [2]int32{0, 1}}}
	other.Ops = []scene.Op{
		{Kind: scene.OpGlyphs, Start: 0, End: 2, Stops: [2]int32{0, 2}},
		{Kind: scene.OpEffect, Start: 0},
	}
	tt := NewTester(func() {
		Text("over")
		Box().Style(style.Position(style.Absolute), style.Width(100), style.Height(50)).Draw(func(p *Painter, r Rect) {
			from, glyphs := len(p.s.Ops), int32(len(p.s.Glyphs))
			p.Scene(&other)
			ops := p.s.Ops[from:]
			if len(ops) != 2 || glyphs == 0 {
				t.Fatalf("%d ops after %d glyphs", len(ops), glyphs)
			}
			if ops[0].Start != glyphs || ops[0].End != glyphs+2 || p.s.Glyphs[ops[0].Start].X != 1 {
				t.Errorf("glyphs %d to %d, want from %d", ops[0].Start, ops[0].End, glyphs)
			}
			e := p.s.Effects[ops[1].Start]
			if e.Effect != fx || !slices.Equal(e.Uniforms, []uint32{7, 8}) || e.Glyphs[0] != glyphs {
				t.Errorf("effect %+v", e)
			}
			other.Words[0] = 1 // the owner builds its next frame
			if e.Uniforms[0] != 7 {
				t.Error("the uniforms are the owner's")
			}
			other.Words[0] = 7
		})
	}, 100, 50)
	tt.Frame()
}
