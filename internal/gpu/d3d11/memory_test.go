//go:build windows

package d3d11

import (
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu/gputest"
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

// Out of sight for long, a window idle already has the driver give back the
// memory of its images as well, which it keeps for others to come.
func TestTrimHiddenGivesMemoryBack(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	draw := func() {
		t.Helper()
		if err := r.draw(s); err != nil {
			t.Fatal(err)
		}
		if err := r.present(1); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	before := r.VideoMemory()
	if r.dev.warp || before == 0 {
		t.Skip("Windows tells no video memory here")
	}
	const n, side = 160, 300
	images := make([]*scene.Image, n)
	for i := range images {
		images[i] = scene.NewImage(image.NewRGBA(image.Rect(0, 0, side, side)))
		if r.imageView(images[i]) == 0 {
			t.Fatal("no texture")
		}
	}
	draw()
	r.TrimIdle()
	if kept := r.VideoMemory() - before; kept < n*4*side*side/2 {
		t.Fatalf("idle, the images take %d bytes", kept)
	}
	r.TrimHidden()
	// The driver takes its time.
	kept := int64(0)
	for range 50 {
		if kept = r.VideoMemory() - before; kept < n*4*side*side/10 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("hidden, %d bytes of %d are kept", kept, n*4*side*side)
	runtime.KeepAlive(images)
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
