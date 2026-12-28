//go:build windows

package d3d11

import "unsafe"

var iidIDXGIAdapter3 = guid{0x645967a4, 0x1392, 0x4310, [8]byte{0xa7, 0x98, 0x80, 0x53, 0xce, 0x3e, 0x93, 0xfd}}

const adapterQueryVideoMemoryInfo = 14 // IDXGIAdapter3

// bytes is what t takes, but for what the driver adds.
func (t *texture) bytes() int64 {
	switch {
	case t.tex == 0:
		return 0
	case t.chroma != nil:
		// A frame of video: a byte a pixel, and two for every four.
		return int64(t.w) * int64(t.h) * 3 / 2
	}
	return 4 * int64(t.w) * int64(t.h)
}

// TextureMemory returns how many bytes the textures of the images r keeps
// take, and those of what it draws into: canvases, blurs and backdrops.
func (r *Renderer) TextureMemory() (images, drawings int64) {
	for _, t := range r.images {
		images += t.bytes()
	}
	for _, t := range r.canvases {
		drawings += t.bytes()
	}
	for i := range r.blurred {
		drawings += r.blurred[i].bytes()
	}
	for _, t := range []*texture{&r.grab, &r.backdrop[0], &r.backdrop[1], &r.blurTmp[0], &r.blurTmp[1]} {
		drawings += t.bytes()
	}
	return images, drawings
}

// VideoMemory returns how many bytes of the memory of the GPU r draws on
// the process takes, 0 where Windows (before 10) or WARP does not tell.
func (r *Renderer) VideoMemory() int64 {
	if r.device == 0 {
		return 0
	}
	var dxgiDev, adapter, adapter3 uintptr
	if failed(call(r.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dxgiDev)))) {
		return 0
	}
	defer free(&dxgiDev)
	if failed(call(dxgiDev, dxgiDevGetAdapter, uintptr(unsafe.Pointer(&adapter)))) {
		return 0
	}
	defer free(&adapter)
	if failed(call(adapter, 0, uintptr(unsafe.Pointer(&iidIDXGIAdapter3)), uintptr(unsafe.Pointer(&adapter3)))) {
		return 0
	}
	defer free(&adapter3)
	// DXGI_QUERY_VIDEO_MEMORY_INFO, of the segment local to the GPU of its
	// first node.
	var info struct{ budget, usage, available, reserved uint64 }
	if failed(call(adapter3, adapterQueryVideoMemoryInfo, 0, 0, uintptr(unsafe.Pointer(&info)))) {
		return 0
	}
	return int64(info.usage)
}
