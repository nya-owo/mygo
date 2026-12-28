package ui

import (
	"slices"
	"time"
)

// FrameTiming is how long a frame of a window took on the main thread, and
// its parts. The GPU's own work, which goes on after, is not in it.
type FrameTiming struct {
	// Start is when the frame began.
	Start time.Time
	// Animate is what frame loops, transitions and drawings painted again
	// took, Layout and Paint the elements, and Present drawing the frame
	// and handing it to the display, for which it may wait for a refresh.
	Animate, Layout, Paint, Present time.Duration
	// Total is the whole frame, with what is in none of the parts.
	Total time.Duration
}

// frameWatch is a function WatchFrames calls.
type frameWatch struct{ fn func(FrameTiming) }

// WatchFrames calls fn on the main thread as each frame the window lays out and
// paints ends, until stop, for a view of how the app performs. A window
// where nothing changes draws none, so that no call comes. fn's own time is
// not in the frame's. What fn changes draws another frame: write what it
// gathers to signals now and then, not in every call, or the window never
// idles.
//
// Frames are timed only while something watches. Call it and stop on
// the main thread.
func (c *Context) WatchFrames(fn func(FrameTiming)) (stop func()) {
	e := c.e
	if e.fstats == nil {
		e.fstats = &frameStats{}
	}
	f, w := e.fstats, &frameWatch{fn}
	// A new slice: a frame may be going through the last one.
	f.watches = append(slices.Clip(f.watches), w)
	return func() {
		f.watches = slices.DeleteFunc(slices.Clone(f.watches), func(o *frameWatch) bool { return o == w })
		if len(f.watches) == 0 && !f.logs && e.fstats == f {
			e.fstats = nil
		}
	}
}

// RefreshRate returns how many times a second the display showing the
// window refreshes, 0 where it does not tell. It asks the system: keep it
// for a while rather than ask in every frame. Call it on the main thread.
func (c *Context) RefreshRate() float32 {
	if h, ok := c.e.host.(refreshHost); ok {
		return h.refreshRate()
	}
	return 0
}

// GraphicsMemory is the memory drawing takes, in bytes. Where the window
// draws on the CPU, or the system does not tell, it is 0.
type GraphicsMemory struct {
	// Images is what the window's textures of pictures take, those kept
	// for pictures out of view for a while too, and Drawings what those of
	// canvases, blurs and backdrops do.
	Images, Drawings int64
	// Process is the video memory the system counts for the whole process,
	// all its windows' and the driver's: Images and Drawings are part of
	// it. A GPU without memory of its own takes it of the system's, where
	// it may count as the process's memory too. Windows and macOS tell it.
	Process int64
}

// GraphicsMemory returns the memory drawing takes now. It goes through the
// window's textures and asks the system: for once a second, not every
// frame. Call it on the main thread.
func (c *Context) GraphicsMemory() GraphicsMemory {
	if h, ok := c.e.host.(interface{ graphicsMemory() GraphicsMemory }); ok {
		return h.graphicsMemory()
	}
	return GraphicsMemory{}
}

func (h *windowHost) graphicsMemory() (m GraphicsMemory) {
	if g, ok := h.gpu.(interface {
		TextureMemory() (images, drawings int64)
	}); ok {
		m.Images, m.Drawings = g.TextureMemory()
	}
	if g, ok := h.gpu.(interface{ VideoMemory() int64 }); ok {
		m.Process = g.VideoMemory()
	}
	return m
}
