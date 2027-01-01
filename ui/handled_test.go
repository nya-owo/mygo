package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// What OnHandled was given runs once after the handlers of an event, a timer
// or a post, and not for an event nothing heard, nor for frames.
func TestOnHandled(t *testing.T) {
	var told, clicks int
	rev := NewSignal(0)
	tt := NewTester(func() {
		c := Current()
		c.OnHandled(func() { told++; rev.Set(told) })
		Button("Go").OnClick(func() { clicks++ })
		Button("Later").OnClick(func() { c.After(time.Minute, func() {}) })
		Text(func() string {
			rev.Get()
			return map[bool]string{true: "clicked", false: "not yet"}[clicks > 0]
		})
	}, 300, 200)
	if told != 0 {
		t.Fatalf("told %d times before anything happened", told)
	}
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 || told == 0 || !tt.HasText("clicked") {
		t.Fatalf("clicks %d, told %d, want the text to follow", clicks, told)
	}
	was := told
	tt.Frame()
	tt.MoveTo(Point{X: 280, Y: 190})
	if told != was {
		t.Errorf("told %d times for a frame and a move nothing heard", told-was)
	}
	if err := tt.Click("Later"); err != nil {
		t.Fatal(err)
	}
	was = told
	tt.Advance(time.Minute)
	if told != was+1 {
		t.Errorf("told %d times for a timer, want 1", told-was)
	}
}

// A drawing asking to be painted again later is a frame's doing: OnHandled
// does not run for it, or a view reading all it shows again there would do so
// as often as the drawing moves.
func TestOnHandledRepaintAfter(t *testing.T) {
	var told, painted int
	tt := NewTester(func() {
		Current().OnHandled(func() { told++ })
		Box().Style(style.Width(40), style.Height(40)).Draw(func(p *Painter, _ Rect) {
			painted++
			p.RepaintAfter(time.Second)
		})
	}, 300, 200)
	was, drew := told, painted
	for range 3 {
		tt.Advance(time.Second)
	}
	if painted < drew+3 {
		t.Fatalf("painted %d times in three seconds, want 3", painted-drew)
	}
	if told != was {
		t.Errorf("told %d times for a drawing painted again, want none", told-was)
	}
}

// The pointer moving has OnHandled run once a frame at most, for what heard it
// as a drag, and not at all for OnPointerMove: a mouse moves a thousand times
// a second.
func TestOnHandledMoves(t *testing.T) {
	var told, moves, drags int
	tt := NewTester(func() {
		Current().OnHandled(func() { told++ })
		Box().Style(style.Width(200), style.Height(100)).OnPointerMove(func(_, _ float32) { moves++ })
		Box().Style(style.Width(200), style.Height(100)).OnPointer(func(PointerEvent) { drags++ })
	}, 200, 200)
	move := func(x, y float64) { tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y}) }
	was := told
	for i := range 20 {
		move(float64(10+i), 20)
	}
	tt.Frame()
	if moves != 20 || told != was {
		t.Errorf("%d moves heard, told %d times, want 20 and none", moves, told-was)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 10, Y: 120, Clicks: 1})
	tt.Frame()
	was = told
	for i := range 20 {
		move(float64(20+i), 130)
	}
	if told != was {
		t.Errorf("told %d times before the frame", told-was)
	}
	tt.Frame()
	tt.Frame()
	if drags < 20 || told != was+1 {
		t.Errorf("%d drags heard, told %d times, want 20 and once", drags, told-was)
	}
}

// A drawing that paints at a rate of its own is a frame's doing too: the
// timer that has it painted again ran OnHandled as often as it was painted,
// and a view reading all it shows again there did so 60 times a second.
func TestOnHandledAnimationFrameRate(t *testing.T) {
	var told, painted int
	tt := NewTester(func() {
		Current().OnHandled(func() { told++ })
		Box().Style(style.Width(40), style.Height(40)).Draw(func(p *Painter, _ Rect) {
			painted++
			p.AnimationFrameRate(30)
		})
	}, 300, 200)
	was, drew := told, painted
	for range 30 {
		tt.Advance(time.Second / 30)
	}
	if painted < drew+20 {
		t.Fatalf("painted %d times in a second, want about 30", painted-drew)
	}
	if told != was {
		t.Errorf("told %d times for a drawing painted again, want none", told-was)
	}
}
