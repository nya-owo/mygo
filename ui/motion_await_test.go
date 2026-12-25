package ui

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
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

// What started, or was on its way, as the window was out of sight is where the
// time puts it once the window shows again: over, if it had the time. What
// starts right before the window shows still starts with it.
func TestMotionOutOfSightDoesNotWait(t *testing.T) {
	const dur = 300 * time.Millisecond
	linear := Animation{Duration: dur, Ease: Linear}
	var x, seq *Animated
	var song *Signal[int]
	var songs Element
	tt := NewTester(func() {
		x, seq = NewAnimated(0, linear), NewAnimated(0, linear)
		song = NewSignal(1)
		songs = Box().Children(func() {
			For(func() []int { return []int{song.Get()} }, func(i int) int { return i }, func(i int) {
				Text(fmt.Sprint("song ", i)).Style(
					style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)),
					Animate(&Transition{Opacity: true, Animation: linear}))
			})
		})
	}, 100, 100)
	tt.e.onScreen = true
	// A window out of sight draws no frames: only its clock goes on.
	pass := func(d time.Duration) {
		tt.now = tt.now.Add(d)
		tt.h.clock = tt.now
	}
	tt.frameAt(tt.now.Add(time.Second))
	tt.SetWindowHidden(true)
	handle(func() {
		song.Set(2)
		x.Set(1)
		seq.Play([]Keyframe{{At: 0, Value: 0}, {At: dur, Value: 1}})
	})
	pass(2 * time.Second)
	tt.SetWindowHidden(false)
	tt.frameAt(tt.now.Add(20 * time.Millisecond))
	if n := len(leavingIn(tt, songs.node())); n != 0 {
		t.Error("the element that left out of sight still shows")
	}
	if x.Get() != 1 || seq.Get() != 1 {
		t.Errorf("animated out of sight for 2 s: %v and %v, want 1", x.Get(), seq.Get())
	}

	// Windows' draw a frame as they show, before they tell that they do.
	tt.SetWindowHidden(true)
	handle(func() { song.Set(1) })
	pass(2 * time.Second)
	tt.frameAt(tt.now)
	if n := len(leavingIn(tt, songs.node())); n != 0 {
		t.Error("the element that left out of sight still shows in the frame before the window tells it shows")
	}
	tt.SetWindowHidden(false)

	tt.SetWindowHidden(true)
	pass(2 * time.Second)
	handle(func() { song.Set(3); x.Set(0) })
	tt.SetWindowHidden(false)
	tt.frameAt(tt.now.Add(90 * time.Millisecond))
	if n := len(leavingIn(tt, songs.node())); n != 1 || x.Get() < 0.8 {
		t.Errorf("started as the window shows: %d elements leaving, value %v, want 1 and its start", n, x.Get())
	}
}
