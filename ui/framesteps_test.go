package ui

import (
	"testing"
	"time"
)

// stepped runs frames that start at the given times after a base through
// frameSteps on a display of hz, and returns their times after it.
func stepped(hz float64, starts []time.Duration) []time.Duration {
	var s frameSteps
	base := time.Unix(1000, 0)
	period := func() time.Duration { return time.Duration(float64(time.Second) / hz) }
	out := make([]time.Duration, len(starts))
	for i, d := range starts {
		out[i] = s.next(base.Add(d), true, period).Sub(base)
	}
	return out
}

// TestFrameStepsEvenOutStarts checks that frames that start a millisecond or so
// early or late step by the display's refresh, and stay by Go's clock, though
// the display's rate is a little off what it tells.
func TestFrameStepsEvenOutStarts(t *testing.T) {
	jitter := []time.Duration{0, 1200, -900, 400, -1500, 1500, -300, 800} // µs
	const real = 5570 * time.Microsecond                                  // the display tells 5556
	var starts []time.Duration
	for i := range 2000 {
		starts = append(starts, time.Duration(i)*real+jitter[i%len(jitter)]*time.Microsecond)
	}
	at := stepped(180, starts)
	for i := 1; i < len(at); i++ {
		if d := at[i] - at[i-1]; d < 5300*time.Microsecond || d > 5850*time.Microsecond {
			t.Fatalf("frame %d is %v after the last", i, d)
		}
		if d := at[i] - starts[i]; d < -3*time.Millisecond || d > 3*time.Millisecond {
			t.Fatalf("frame %d is %v off Go's clock", i, d)
		}
	}
}

// TestFrameStepsOverMissedRefresh checks that a frame after refreshes that
// passed without one steps over them.
func TestFrameStepsOverMissedRefresh(t *testing.T) {
	const p = time.Second / 180
	at := stepped(180, []time.Duration{0, p, 2 * p, 5 * p, 6 * p})
	if d := at[3] - at[2]; d < 3*p-p/10 || d > 3*p+p/10 {
		t.Fatalf("a frame three refreshes after the last steps %v", d)
	}
}

// TestFrameStepsFirstFramesTogether checks an animation's first two frames, which
// start together, the second built ahead of the screen: it steps a refresh too.
func TestFrameStepsFirstFramesTogether(t *testing.T) {
	const p = time.Second / 180
	at := stepped(180, []time.Duration{0, p / 10, p, 2 * p, 3 * p})
	for i := 1; i < len(at); i++ {
		if d := at[i] - at[i-1]; d < p*8/10 || d > p*12/10 {
			t.Fatalf("frame %d is %v after the last, want about %v", i, d, p)
		}
	}
}

// TestFrameStepsAnewAfterPause checks that a frame long after the last is at its
// own time.
func TestFrameStepsAnewAfterPause(t *testing.T) {
	at := stepped(180, []time.Duration{0, 5 * time.Millisecond, 300 * time.Millisecond})
	if at[2] != 300*time.Millisecond {
		t.Fatalf("a frame at 300 ms, after a pause, is at %v", at[2])
	}
}

// TestFrameStepsOffWhenFasterThanTold checks that frames that come faster than
// the display's rate, as those of a window on a slower display than the one that
// paces them, do not run ahead of the clock, nor go back.
func TestFrameStepsOffWhenFasterThanTold(t *testing.T) {
	const real = time.Second / 180
	var starts []time.Duration
	for i := range 200 {
		starts = append(starts, time.Duration(i)*real)
	}
	at := stepped(60, starts)
	for i := 1; i < len(at); i++ {
		if at[i] < at[i-1] {
			t.Fatalf("frame %d goes back from %v to %v", i, at[i-1], at[i])
		}
		if d := at[i] - starts[i]; d > 26*time.Millisecond || i > 20 && d != 0 {
			t.Fatalf("frame %d is %v ahead of Go's clock", i, d)
		}
	}
}

// TestFrameStepsUnknownRate checks that frames keep their own times on a display
// that does not tell its rate.
func TestFrameStepsUnknownRate(t *testing.T) {
	var s frameSteps
	base := time.Unix(1000, 0)
	for i := range 5 {
		now := base.Add(time.Duration(i) * 7 * time.Millisecond)
		if at := s.next(now, true, func() time.Duration { return 0 }); !at.Equal(now) {
			t.Fatalf("frame %d at %v is at %v", i, now.Sub(base), at.Sub(base))
		}
	}
}
