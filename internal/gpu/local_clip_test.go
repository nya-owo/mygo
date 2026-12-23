package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// A sheet turning in perspective, as a calendar's page, cuts what it holds
// without a mask, which each frame of the animation would rasterize and
// upload anew: what lies inside takes no cutting, what fills the sheet or
// sticks out of it is cut in its coordinates, and only what is turned in it
// and sticks out needs a mask.
func TestTurningSheetTakesNoMask(t *testing.T) {
	turn := scene.Affine{A: 0.99847, C: -0.0096749, D: 0.996425, X: 2.211, Y: 0.4675, H: -6.69e-06, Set: true}
	sheet := scene.Rect{X: 40, Y: 20, W: 400, H: 200}
	radii := [4]float32{24, 24, 24, 24}
	fill := func(r scene.Rect, m scene.Affine) scene.Op {
		return scene.Op{Kind: scene.OpFill, Rect: r, Color: scene.Color{R: 255, A: 255}, Transform: m}
	}
	tilt := turn.Mul(scene.Translation(300, 100)).Mul(scene.Rotation(9)).Mul(scene.Translation(-300, -100))
	for _, tc := range []struct {
		name  string
		inner []scene.Op // clips within the sheet's
		op    scene.Op
		mode  float32
		masks int
	}{
		{"sheet", nil, fill(sheet, turn), 4, 0},
		{"inside", nil, fill(scene.Rect{X: 100, Y: 60, W: 80, H: 40}, turn), 0, 0},
		{"tilted inside", nil, fill(scene.Rect{X: 260, Y: 60, W: 80, H: 80}, tilt), 0, 0},
		{"not turned, inside", nil, fill(scene.Rect{X: 100, Y: 60, W: 80, H: 40}, scene.Affine{}), 0, 0},
		{"button", []scene.Op{{Kind: scene.OpPushClip, Rect: scene.Rect{X: 100, Y: 60, W: 40, H: 40}, Radii: [4]float32{20, 20, 20, 20}, Transform: turn}},
			fill(scene.Rect{X: 100, Y: 60, W: 40, H: 40}, turn), 4, 0},
		{"scaled out", nil, fill(scene.Rect{X: 380, Y: 60, W: 80, H: 200}, turn.Mul(scene.Scaling(0.9, 0.9))), 4, 0},
		{"tilted out", nil, fill(scene.Rect{X: 380, Y: 60, W: 80, H: 80}, tilt), 1, 1},
		{"strip", []scene.Op{{Kind: scene.OpPushClip, Rect: scene.Rect{X: 40, Y: 190, W: 400, H: 30}, Transform: turn}}, fill(sheet, turn), 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ops := []scene.Op{{Kind: scene.OpPushClip, Rect: sheet, Radii: radii, Transform: turn}}
			ops = append(append(ops, tc.inner...), tc.op)
			for range 1 + len(tc.inner) {
				ops = append(ops, scene.Op{Kind: scene.OpPopClip})
			}
			b := Builder{NoCull: true, NoFold: true, LocalClips: true}
			defer b.Release()
			b.Build(&scene.Scene{Width: 480, Height: 260, Ops: ops}, func(img *scene.Image) uintptr { return uintptr(img.ID()) })
			if len(b.Instances) != 1 || len(b.maskSlots) != tc.masks {
				t.Fatalf("%d instances, %d masks, want 1 and %d", len(b.Instances), len(b.maskSlots), tc.masks)
			}
			in := b.Instances[0]
			if in.Transform1[3] != tc.mode {
				t.Errorf("the clip applies as %v, want %v", in.Transform1[3], tc.mode)
			}
			if tc.mode == 4 && (b.Batches[0].ClipMask != 0 || in.ClipRadii == [4]float32{}) {
				t.Errorf("mask %v, radii %v", b.Batches[0].ClipMask, in.ClipRadii)
			}
		})
	}
}
