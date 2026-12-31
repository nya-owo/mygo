//go:build darwin

package ui

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"testing"
	"time"
)

type motionDisplay struct {
	wideSurface
	hidden   bool
	requests int
}

func (m *motionDisplay) RequestFrame()  { m.requests++ }
func (m *motionDisplay) Occluded() bool { return m.hidden }

func TestMotionWide(t *testing.T) {
	display := &motionDisplay{wide: true}
	gpu := &wideGPU{can: true}
	e := &engine{}
	h := &windowHost{e: e, shown: true, gpu: gpu, conn: &surface.Conn{Surface: display}}
	plain := &scene.Scene{}
	color := &scene.Scene{Wide: []scene.WideColors{{Set: scene.WideColor}}}
	step := func(n int, s *scene.Scene, want bool) {
		t.Helper()
		h.last = s
		if got := useWide(h, s, time.Unix(int64(n), 0)); got != want || gpu.wide != want {
			t.Fatalf("t=%d got %v, want %v", n, got, want)
		}
	}
	e.again = []movingRef{{}}
	step(1, plain, false)
	step(2, color, true)
	for i := 3; i < 20; i++ {
		step(i, plain, true)
	}
	if len(gpu.set) != 1 || len(plain.Wide) != 0 {
		t.Fatal("format churn or fake colors")
	}
	e.again = nil
	step(20, plain, true)
	if h.retryStandardRange(time.Unix(21, 0)) != true || display.requests != 1 || !h.unshown {
		t.Fatal("no final presentation")
	}
	if h.retryStandardRange(time.Unix(21, 0)) {
		t.Fatal("duplicate request")
	}
	h.unshown = false
	step(21, plain, false)
	step(22, color, true)
	if h.retryStandardRange(time.Unix(30, 0)) {
		t.Fatal("wide content still visible")
	}
	e.again = []movingRef{{}}
	display.wide = false
	step(23, plain, false)
	display.wide = true
	step(29, plain, false)
	step(30, color, true)
	display.hidden = true
	h.last = plain
	if h.retryStandardRange(time.Unix(40, 0)) {
		t.Fatal("asked while hidden")
	}
	display.hidden = false
	step(41, plain, false)
}
