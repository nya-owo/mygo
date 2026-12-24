package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/internal/pacing"
	"github.com/egoist/mygo/internal/platform"
)

// frameSteps times the frames that follow each other on a surface that does not
// tell when the display shows them (Windows'). Each shows a refresh after the
// last, but starts when the main thread gets to it, a millisecond or two sooner
// or later: drawn at the time it starts, what moves at a steady speed goes now
// less, now more far each refresh. So a frame's time is the last one's and as
// many whole refreshes as passed, one at least, drawn slowly to Go's clock, which
// the refresh rate the display tells is a little off.
type frameSteps struct {
	last time.Time
	// period is the display's refresh period, 0 when it does not tell, read
	// at readAt.
	period time.Duration
	readAt time.Time
	// off has frames keep their own times until some time passes without one:
	// they came faster than the display refreshes, as those of a window on
	// another display than the one that paces them.
	off bool
}

const (
	// stepsGap is how long after the last frame one starts anew, at its own
	// time.
	stepsGap = 50 * time.Millisecond
	// stepsPull is the part of what the steps are off Go's clock that each
	// frame makes up for.
	stepsPull = 1.0 / 16
	// stepsLead is how many refreshes the steps may be ahead of Go's clock:
	// the first two frames of an animation start together, the second built
	// ahead of the screen.
	stepsLead = 1.5
)

// next returns the time of a frame that starts at now. follows tells that the
// display paces it; period reads the display's refresh period.
func (s *frameSteps) next(now time.Time, follows bool, period func() time.Duration) time.Time {
	gap := now.Sub(s.last)
	if s.last.IsZero() || gap > stepsGap || gap < -stepsGap {
		if s.readAt.IsZero() || now.Sub(s.readAt) > refreshFor {
			s.period, s.readAt = period(), now
		}
		s.last, s.off = now, false
		return now
	}
	if follows && !s.off && s.period > 0 {
		n := max(1, math.Round(float64(gap)/float64(s.period)))
		at := s.last.Add(time.Duration(n * float64(s.period)))
		if d := now.Sub(at); float64(d) >= -stepsLead*float64(s.period) {
			s.last = at.Add(time.Duration(stepsPull * float64(d)))
			return s.last
		}
		s.off = true
	}
	// Frames never go back in time.
	if now.After(s.last) {
		s.last = now
	}
	return s.last
}

// stepTime returns the time of a frame that starts at now, in steps of the
// display's refreshes where the surface shows frames as soon as they are drawn
// (platform.RefreshSurface) and tells no time for them.
func (h *windowHost) stepTime(now time.Time, follows bool) time.Time {
	if _, ok := h.conn.Surface.(platform.RefreshSurface); !ok || pacing.Uncapped {
		return now
	}
	return h.steps.next(now, follows, h.refreshPeriod)
}

// refreshPeriod returns the display's refresh period, 0 when it does not tell.
func (h *windowHost) refreshPeriod() time.Duration {
	if hz := h.refreshRate(); hz > 0 {
		return time.Duration(float64(time.Second) / float64(hz))
	}
	return 0
}
