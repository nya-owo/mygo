package ui

import (
	"math"
	"testing"
	"time"
)

// In a window, a motion that just started goes one refresh on in a frame
// that came late, as the first frames of what opens with it do, and by the
// time that passed once it is on its way.
func TestMotionAwaitsLateFrames(t *testing.T) {
	const dur = 400 * time.Millisecond
	linear := Animation{Duration: dur, Ease: Linear}
	refresh := time.Second / 60
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, linear)
		Box()
	}, 100, 100)
	tt.e.onScreen = true
	at := func() time.Duration { return time.Duration(math.Round(float64(x.Get()) * float64(dur))) }
	near := func(what string, got, want time.Duration) {
		t.Helper()
		if d := got - want; d < -time.Millisecond || d > time.Millisecond {
			t.Errorf("%s: %v into the motion, want %v", what, got, want)
		}
	}
	tt.frameAt(tt.now.Add(time.Second))
	handle(func() { x.Set(1) })
	tt.frameAt(tt.now.Add(70 * time.Millisecond))
	near("the first frame, 70 ms late", at(), refresh)
	tt.frameAt(tt.now.Add(90 * time.Millisecond))
	near("the second, 90 ms late", at(), 2*refresh)
	tt.frameAt(tt.now.Add(2 * refresh))
	near("the third, a refresh late", at(), 4*refresh)
	for range youngFrames {
		tt.frameAt(tt.now.Add(8 * time.Millisecond))
	}
	was := at()
	tt.frameAt(tt.now.Add(100 * time.Millisecond))
	near("one well on its way, 100 ms late", at()-was, 100*time.Millisecond)
}
