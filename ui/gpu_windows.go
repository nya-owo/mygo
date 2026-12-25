package ui

import (
	"errors"

	"github.com/egoist/mygo/internal/gpu/d3d11"
	"github.com/egoist/mygo/internal/gpu/d3d11/device"
	"github.com/egoist/mygo/internal/platform"
)

func init() {
	prepareGPU = func(_ platform.Surface, ready func()) bool { return d3d11.Prepare(ready) }
}

// EnableD3DCompatibility has the opaque windows made from now on present
// their frames whole, by copying them into the window (bitblt) rather than
// flipping, for display drivers and overlays that garble what flips, at the
// cost of the window's material, such as Mica. Call it before the app makes
// its windows. It does what MYGO_D3D_COMPAT=1 does, for this process alone,
// and nothing on systems other than Windows.
func EnableD3DCompatibility() { device.EnableBitBltPresentation() }

func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.HWND == 0 {
		return nil, errors.New("the surface has no window")
	}
	if n.Composed {
		// The window shows its material where the frames are transparent.
		return d3d11.NewComposed(n.HWND)
	}
	return d3d11.New(n.HWND)
}
