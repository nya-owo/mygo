package ui

import (
	"testing"
	"time"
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
		Button("Later").OnClick(func() { c.After(10*time.Millisecond, func() {}) })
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
	tt.Advance(50 * time.Millisecond)
	if told != was+1 {
		t.Errorf("told %d times for a timer, want 1", told-was)
	}
}
