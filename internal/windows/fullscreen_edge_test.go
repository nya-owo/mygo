//go:build windows && (amd64 || arm64)

package windows

import "testing"

// TestOffSharedEdges checks which edges of its monitor a full-screen window
// with Acrylic keeps a pixel off: those another monitor lies along.
func TestOffSharedEdges(t *testing.T) {
	mon := rect{0, 0, 2560, 1440}
	for _, test := range []struct {
		name  string
		other []rect
		want  rect
	}{
		{"alone", nil, mon},
		{"right", []rect{{2560, 200, 4480, 1280}}, rect{0, 0, 2559, 1440}},
		{"left", []rect{{-1920, -300, 0, 780}}, rect{1, 0, 2560, 1440}},
		{"below", []rect{{300, 1440, 2220, 2520}}, rect{0, 0, 2560, 1439}},
		{"above", []rect{{300, -1080, 2220, 0}}, rect{0, 1, 2560, 1440}},
		{"both sides", []rect{{-1920, 0, 0, 1080}, {2560, 0, 4480, 1080}}, rect{1, 0, 2559, 1440}},
		{"corner to corner", []rect{{2560, 1440, 4480, 2520}}, mon},
		{"apart", []rect{{2600, 0, 4520, 1080}}, mon},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := offSharedEdges(mon, append([]rect{mon}, test.other...)); got != test.want {
				t.Errorf("offSharedEdges = %v, want %v", got, test.want)
			}
		})
	}
}
