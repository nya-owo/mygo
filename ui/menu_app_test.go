package ui

import "testing"

// SetAppMenus hands a text input's menu to the app, whose choice acts on
// the text, and leaves the menu to the window where the app declines it.
func TestAppMenus(t *testing.T) {
	v := NewSignal("hello world")
	var got []AppMenu
	take := true
	tt := NewTester(func() {
		Current().SetAppMenus(func(m AppMenu) bool { got = append(got, m); return take })
		TextInput(v).Label("name")
	}, 300, 80)
	if err := tt.RightClick("name"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("the app was handed %d menus, want 1", len(got))
	}
	choose := func(command string) {
		for _, it := range got[len(got)-1].Items {
			if it.Command == command {
				it.Choose()
				return
			}
		}
		t.Fatalf("no %s in %+v", command, got[len(got)-1].Items)
	}
	choose("selectAll")
	if err := tt.RightClick("name"); err != nil {
		t.Fatal(err)
	}
	choose("cut")
	if v.Peek() != "" {
		t.Errorf("cut left %q", v.Peek())
	}
	if m := got[1]; m.Owner.ID() == 0 && !m.Owner.Valid() {
		t.Error("the menu has no owner")
	}
}

// OnKeyFirst hears a key before the text input with the focus, which gets
// those it leaves.
func TestOnKeyFirst(t *testing.T) {
	v := NewSignal("ab")
	down := 0
	tt := NewTester(func() {
		Current().OnKeyFirst(func(k KeyEvent) bool {
			if k.Key != KeyDown {
				return false
			}
			down++
			return true
		})
		TextInput(v).Label("name").AutoFocus()
	}, 300, 80)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyBackspace)
	if down != 1 || v.Peek() != "a" {
		t.Errorf("heard Down %d times, left %q", down, v.Peek())
	}
}
