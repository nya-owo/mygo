//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// With MYGO_D3D_COMPAT=1 an opaque window of native UI keeps its redirection
// bitmap, whatever its material; pages and clear windows stay as they were.
func TestBitBltKeepsRedirection(t *testing.T) {
	compose := func() *composition { return &composition{} }
	for _, tt := range []struct {
		name string
		env  string
		opts platform.WindowOptions
		want bool
	}{
		{"off", "", platform.WindowOptions{Surface: true, Vibrancy: "mica"}, false},
		{"opaque", "1", platform.WindowOptions{Surface: true, Vibrancy: "mica"}, true},
		{"clear", "1", platform.WindowOptions{Surface: true, Transparent: true}, false},
		{"flyout", "1", platform.WindowOptions{Surface: true, Flyout: &platform.Flyout{}}, false},
		{"page", "1", platform.WindowOptions{Vibrancy: "mica"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MYGO_D3D_COMPAT", tt.env)
			w := &window{opts: &tt.opts}
			if got := w.presentsByBitBlt(); got != tt.want {
				t.Errorf("presentsByBitBlt = %v, want %v", got, tt.want)
			}
			if tt.want && w.needsNoRedirect(compose) {
				t.Error("the window has no redirection bitmap to present into")
			}
		})
	}
}
