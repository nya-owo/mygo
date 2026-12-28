//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

// bytes is what im takes, but for what the driver adds.
func (im *vkImage) bytes() int64 {
	if im == nil {
		return 0
	}
	return 4 * int64(im.w) * int64(im.h)
}

func (t *texture) bytes() int64 {
	if t.chroma != nil {
		// A frame of video: a byte a pixel, and two for every four.
		return int64(t.im.w) * int64(t.im.h) * 3 / 2
	}
	return t.im.bytes()
}

// TextureMemory returns how many bytes the textures of the images r keeps
// take, and those of what it draws into: canvases, blurs and backdrops.
func (r *Renderer) TextureMemory() (images, drawings int64) {
	for _, t := range r.images {
		images += t.bytes()
	}
	for _, t := range r.canvases {
		drawings += t.im.bytes()
	}
	for _, im := range r.blurred {
		drawings += im.bytes()
	}
	for i := range r.formats {
		b := &r.formats[i].backdrop
		drawings += b[0].bytes() + b[1].bytes()
	}
	return images, drawings + r.blurTmp[0].bytes() + r.blurTmp[1].bytes()
}
