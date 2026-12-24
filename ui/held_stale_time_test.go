package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// hiddenSurface is a paced surface that, as Windows', draws nothing on
// FrameNow while it is hidden.
type hiddenSurface struct{ pacedSurface }

func (s *hiddenSurface) FrameNow() {
	if !s.hidden {
		s.pacedSurface.FrameNow()
	}
}

// TestFrameNotDrawnLeavesNoTime checks that a frame that waited for the
// display as the window hid, which FrameNow then did not draw, leaves the
// time it was asked for to no later frame: the first one after the window
// shows again would go back to it, and what started meanwhile, waiting for
// late frames as it starts (await), would stand still for as long as the
// window was hidden.
func TestFrameNotDrawnLeavesNoTime(t *testing.T) {
	g := &waitingGPU{ready: true}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &hiddenSurface{}
	h, frame, paced := pacedHost(t, s, nil)
	t.Setenv("MYGO_GPU", "")
	s.h = h
	var posted []func()
	h.conn.Post = func(fn func()) { posted = append(posted, fn) }
	frame()
	g.ready = false
	paced()
	if g.wake == nil {
		t.Fatal("the paced frame did not wait for the display")
	}
	s.hidden = true
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	g.wake()
	for _, fn := range posted {
		fn()
	}
	time.Sleep(20 * time.Millisecond)
	shown := time.Now()
	s.hidden = false
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	g.ready = true
	frame()
	if h.e.now.Before(shown) {
		t.Errorf("the first frame after showing was laid out %v before the window showed", shown.Sub(h.e.now))
	}
}
