//go:build windows

package d3d11

import (
	"image"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TextureMemory follows the textures made and freed, and VideoMemory what
// Windows counts, which holds them.
func TestMemory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 64))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	if images, drawings := r.TextureMemory(); images != 0 || drawings != 0 {
		t.Fatalf("before a frame: %d of images, %d of drawings", images, drawings)
	}
	before := r.VideoMemory()
	img := scene.NewImage(image.NewRGBA(image.Rect(0, 0, 2048, 2048)))
	if r.imageView(img) == 0 {
		t.Fatal("no texture")
	}
	if err := r.newTarget(&r.grab, 100, 50, true); err != nil {
		t.Fatal(err)
	}
	const size = 4 * 2048 * 2048
	if images, drawings := r.TextureMemory(); images != size || drawings != 4*100*50 {
		t.Errorf("%d of images, %d of drawings; want %d and %d", images, drawings, size, 4*100*50)
	}
	if r.dev.warp || before == 0 {
		t.Log("Windows tells no video memory here")
	} else if after := r.VideoMemory(); after < size {
		t.Errorf("Windows counts %d bytes, %d before a texture of %d", after, before, size)
	}
	freeTarget(&r.grab)
	freeTexture(r.images[img.ID()])
	delete(r.images, img.ID())
	if images, drawings := r.TextureMemory(); images != 0 || drawings != 0 {
		t.Errorf("once freed: %d of images, %d of drawings", images, drawings)
	}
	runtime.KeepAlive(img)
}

func BenchmarkVideoMemory(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd, err := newHiddenWindow(64, 64)
	if err != nil {
		b.Fatal(err)
	}
	defer destroyWindow(hwnd)
	r, err := New(hwnd)
	if err != nil {
		b.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	for b.Loop() {
		r.VideoMemory()
	}
}
