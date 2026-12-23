package scene

import (
	"math"
	"testing"
)

func TestWithinFindsScaleAndTranslation(t *testing.T) {
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }
	for _, outer := range []Affine{
		{},
		Translation(40, 9),
		Rotation(20),
		Projective(0.84, 0, -0.05, 0.77, 60, 35, 0, -9.5e-5),
		Projective(0.9, 0.1, 0.04, 0.12, 60, 200, 2e-5, -1e-4),
	} {
		m := outer.Mul(Translation(300, 120)).Mul(Scaling(0.9, 0.9)).Mul(Translation(-30, 10))
		k, x, y, ok := m.Within(outer)
		if !ok || !near(k, 0.9) || !near(x, 273) || !near(y, 129) {
			t.Errorf("within %+v: %v %v %v %v, want 0.9 273 129", outer, k, x, y, ok)
		}
		for name, other := range map[string]Affine{
			"turned":    outer.Mul(Rotation(2)),
			"stretched": outer.Mul(Scaling(1, 1.1)),
			"mirrored":  outer.Mul(Scaling(-1, -1)),
			"tilted":    outer.Mul(Projective(1, 0, 0, 1, 0, 0, 1e-4, 0)),
		} {
			if _, _, _, ok := other.Within(outer); ok {
				t.Errorf("%s within %+v: found a scale", name, outer)
			}
		}
	}
	if _, _, _, ok := Scaling(2, 2).Within(Scaling(0, 1)); ok {
		t.Error("found a scale within a map that shows nothing")
	}
}
