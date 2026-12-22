package shader_test

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Shapes a shader fills fade with the element: painted flat, as a group is
// whose pieces do not overlap, they showed at full strength.
func TestFillFadesWithTheElement(t *testing.T) {
	white := shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(1)
}
`)
	brightest := func(opacity float32) (most uint8) {
		tt := ui.NewTester(func() {
			ui.Current().Root().Style(style.Background(style.RGB(0, 0, 0)))
			ui.Box().Style(style.Width(200), style.Height(100), style.Opacity(opacity)).Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					l := p.ShapeText("MMM", style.Of(style.FontSize(60), style.FontWeight(800)), 0)
					white.Fill(p, r, shader.Options{}, func() { p.Text(l, r.X, r.Y, style.RGB(255, 255, 255)) })
				})
			})
		}, 200, 100)
		img := tt.Image()
		for i := 0; i < len(img.Pix); i += 4 {
			most = max(most, img.Pix[i])
		}
		return most
	}
	if full, half := brightest(1), brightest(0.5); full < 250 || half < 120 || half > 136 {
		t.Errorf("filled, text shows at %d, and at half its opacity at %d", full, half)
	}
}
