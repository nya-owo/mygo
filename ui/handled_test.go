package ui

import (
	"testing"
	"time"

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
