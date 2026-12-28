package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// WatchFrames tells of each frame that lays out and paints, as
// MYGO_FRAME_STATS measures it, until it is stopped; nothing is measured
// while nothing watches.
func TestWatchFrames(t *testing.T) {
	count := NewSignal(0)
	tt := NewTester(func() { Text(func() string { return fmt.Sprint(count.Get()) }) }, 200, 100)
	c := tt.e.ctx
	if tt.e.fstats != nil {
		t.Fatal("frames are measured with nothing watching")
	}
	var got, second []FrameTiming
	stop := c.WatchFrames(func(f FrameTiming) { got = append(got, f) })
	stopSecond := c.WatchFrames(func(f FrameTiming) { second = append(second, f) })
	tt.Frame()
	if len(got) != 0 {
		t.Fatalf("a frame with nothing to do told %v", got)
	}
	count.Set(1)
	tt.Frame()
	if len(got) != 1 || len(second) != 1 {
		t.Fatalf("a frame told %d and %d times, want once each", len(got), len(second))
	}
	f := got[0]
	if sum := f.Animate + f.Layout + f.Paint + f.Present; f.Start.IsZero() || sum > f.Total {
		t.Errorf("parts of %v in a frame of %v from %v", sum, f.Total, f.Start)
	}

	stopSecond()
	stopSecond()
	count.Set(2)
	tt.Frame()
	if len(got) != 2 || len(second) != 1 {
		t.Errorf("after one stopped: told %d and %d times, want 2 and 1", len(got), len(second))
	}
	stop()
	count.Set(3)
	tt.Frame()
	if len(got) != 2 || tt.e.fstats != nil {
		t.Errorf("after both stopped: told %d times, measuring %v", len(got), tt.e.fstats != nil)
	}
}

// What watches is told the times MYGO_FRAME_STATS logs, and stopping it
// leaves the log on.
func TestWatchFramesMatchesLog(t *testing.T) {
	var logged []string
	defer func(f func(...any)) { frameLog = f }(frameLog)
	frameLog = func(v ...any) { logged = append(logged, v[0].(string)) }

	count := NewSignal(0)
	tt := NewTester(func() { Text(func() string { return fmt.Sprint(count.Get()) }) }, 200, 100)
	tt.e.fstats = newFrameStats(0)
	var f FrameTiming
	stop := tt.e.ctx.WatchFrames(func(got FrameTiming) { f = got })
	count.Set(1)
	tt.Frame()
	if len(logged) != 1 {
		t.Fatalf("logged %q, want one frame", logged)
	}
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f", d.Seconds()*1000) }
	for _, want := range []string{"took " + ms(f.Total) + " ms", "animation " + ms(f.Animate) + ",", "layout " + ms(f.Layout) + " (", "paint " + ms(f.Paint) + " (", "present " + ms(f.Present) + " ("} {
		if !strings.Contains(logged[0], want) {
			t.Errorf("%q lacks %q", logged[0], want)
		}
	}
	stop()
	count.Set(2)
	tt.Frame()
	if len(logged) != 2 {
		t.Errorf("logged %d frames once nothing watches, want 2", len(logged))
	}
}

// Watching may start and stop amid a frame: from what a binding runs, and
// from the call itself.
func TestWatchFramesAmidFrame(t *testing.T) {
	count, calls := NewSignal(0), 0
	var stop func()
	var tt *Tester
	tt = NewTester(func() {
		Text(func() string {
			if count.Get() == 1 && stop == nil {
				stop = tt.e.ctx.WatchFrames(func(FrameTiming) { calls++; stop() })
			}
			return fmt.Sprint(count.Get())
		})
	}, 200, 100)
	for i := 1; i <= 4; i++ {
		count.Set(i)
		tt.Frame()
	}
	if calls != 1 || tt.e.fstats != nil {
		t.Errorf("told %d times, want once; measuring %v", calls, tt.e.fstats != nil)
	}
}

type memoryGPU struct{ testGPU }

func (*memoryGPU) TextureMemory() (images, drawings int64) { return 3, 5 }
func (*memoryGPU) VideoMemory() int64                      { return 7 }

// GraphicsMemory is what the window's renderer tells, and zero where it
// draws on the CPU or its renderer tells nothing.
func TestGraphicsMemory(t *testing.T) {
	if m := NewTester(func() {}, 10, 10).e.ctx.GraphicsMemory(); m != (GraphicsMemory{}) {
		t.Errorf("without a window: %+v", m)
	}
	h := &windowHost{}
	if m := h.graphicsMemory(); m != (GraphicsMemory{}) {
		t.Errorf("on the CPU: %+v", m)
	}
	h.gpu = &testGPU{}
	if m := h.graphicsMemory(); m != (GraphicsMemory{}) {
		t.Errorf("a renderer that tells nothing: %+v", m)
	}
	h.gpu = &memoryGPU{}
	if m := h.graphicsMemory(); m != (GraphicsMemory{Images: 3, Drawings: 5, Process: 7}) {
		t.Errorf("on the GPU: %+v", m)
	}
}
