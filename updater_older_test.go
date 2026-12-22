//go:build !js

package mygo

import (
	"testing"

	"github.com/egoist/mygo/internal/update"
)

// Only a check for any version goes back to one before the running one,
// which must be signed as any update.
func TestCheckAnyFindsOlder(t *testing.T) {
	signed := func(v string) *testSource {
		return &testSource{m: update.Manifest{Version: v, Notes: "- " + v, URL: "x", Size: 1, Signature: "x", Signature2: "x"}}
	}
	for _, tt := range []struct {
		name, offered, current string
		any                    bool
		want                   string
		older                  bool
	}{
		{"not by itself", "1.6.0", "1.7.0-preview.2", false, "", false},
		{"back to the release", "1.6.0", "1.7.0-preview.2", true, "1.6.0", true},
		{"the one running", "1.6.0", "1.6.0", true, "", false},
		{"a newer one", "1.7.0", "1.7.0-preview.2", true, "1.7.0", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			up, err := findUpdate(t.Context(), signed(tt.offered), "", tt.current, false, tt.any)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" {
				if up != nil {
					t.Fatalf("found %s", up.Version)
				}
				return
			}
			if up == nil || up.Version != tt.want || up.Older != tt.older || up.Notes != "- "+tt.want {
				t.Fatalf("found %+v, want %s, older %v", up, tt.want, tt.older)
			}
		})
	}
	src := signed("1.5.2")
	src.m.Signature2 = ""
	if up, err := findUpdate(t.Context(), src, "", "1.6.0-preview.1", false, true); err == nil {
		t.Errorf("an unsigned release was offered: %+v", up)
	}
}
