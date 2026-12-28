//go:build darwin

package metal

// bytes is what t takes, but for what the driver adds.
func (t *texture) bytes() int64 {
	switch {
	case t.tex == 0:
		return 0
	case t.chroma != 0:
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
	for _, t := range r.canvasPool {
		drawings += t.bytes()
	}
	for i := range r.blurred {
		drawings += r.blurred[i].bytes()
	}
	for i := range r.formats {
		b := &r.formats[i].backdrop
		drawings += b[0].bytes() + b[1].bytes()
	}
	return images, drawings + r.blurTmp[0].bytes() + r.blurTmp[1].bytes()
}

// VideoMemory returns how many bytes Metal has the process take on the GPU
// r draws on.
func (r *Renderer) VideoMemory() int64 {
	if r.device == 0 {
		return 0
	}
	return int64(send(r.device, "currentAllocatedSize"))
}
