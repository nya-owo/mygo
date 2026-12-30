package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// trimmingGPU is a GPU renderer that gives back what its frames took
// once its window is idle, as Direct3D 11's does.
type trimmingGPU struct {
	deferringGPU
	trims int
}

func (g *trimmingGPU) TrimIdle() { g.trims++ }

// idleSurface is a surface of a size that hears when the window is idle.
type idleSurface struct {
	sizedSurface
	idles int
}

func (s *idleSurface) Idle() { s.idles++ }

// TestIdleTrims checks that a window whose frames stopped for frameIdle
// has its GPU renderer give back what its frames took and its surface
// give back memory, as it did before 1.0 (#3628): Direct3D 11 frees them
// nowhere else while no frame comes.
func TestIdleTrims(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	g := &trimmingGPU{}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &idleSurface{}
	var posted int
	h := &windowHost{conn: &surface.Conn{Surface: s, Post: func(func()) { posted++ }}, shown: true, gpuAsked: true}
	h.e = newEngine(h)
	t.Cleanup(h.detach)
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if len(g.rendered) != 1 {
		t.Fatalf("rendered %d frames, want 1", len(g.rendered))
	}
	if !h.idleArmed {
		t.Fatal("a frame presented arms no idle timer")
	}
	// The timer fired frameIdle after the frame.
	h.lastPresent = h.lastPresent.Add(-frameIdle)
	h.idle()
	if g.trims != 1 || s.idles != 1 {
		t.Errorf("idle: renderer trimmed %d times, surface told %d times; want 1 each", g.trims, s.idles)
	}
	if h.idleArmed {
		t.Error("idle rearmed with no frame since")
	}
}

// hiddenGPU gives back more once its window is out of sight for long.
type hiddenGPU struct {
	trimmingGPU
	hidden int
}

func (g *hiddenGPU) TrimHidden() { g.hidden++ }

// occludedSurface is an idleSurface out of sight.
type occludedSurface struct{ idleSurface }

func (s *occludedSurface) Occluded() bool { return true }

// TestHiddenTrims checks that a window out of sight has its GPU renderer give
// back the rest too, hiddenIdle after its last frame and not before.
func TestHiddenTrims(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	g := &hiddenGPU{}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	h := &windowHost{conn: &surface.Conn{Surface: &occludedSurface{}, Post: func(func()) {}}, shown: true, gpu: g, gpuAsked: true}
	h.e = newEngine(h)
	t.Cleanup(h.detach)
	h.lastPresent = time.Now().Add(-frameIdle)
	h.idle()
	if g.trims != 1 || g.hidden != 0 || !h.idleArmed {
		t.Fatalf("idle: trimmed %d times, hidden %d, armed again %v", g.trims, g.hidden, h.idleArmed)
	}
	h.lastPresent = time.Now().Add(-hiddenIdle)
	h.idle()
	if g.trims != 2 || g.hidden != 1 || h.idleArmed {
		t.Errorf("hidden for long: trimmed %d times, hidden %d, armed again %v", g.trims, g.hidden, h.idleArmed)
	}
}
