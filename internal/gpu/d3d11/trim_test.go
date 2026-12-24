//go:build windows

package d3d11

import (
	"image"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestTrimDrawing checks that a window that keeps drawing, which never
// comes to TrimIdle, lets the scratch targets and images go that frames
// stopped using, and keeps those still used.
func TestTrimDrawing(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 64))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	for _, tx := range []*texture{&r.grab, &r.backdrop[0], &r.blurTmp[0]} {
		if err := r.newTarget(tx, 512, 512, true); err != nil {
			t.Fatal(err)
		}
	}
	r.blurred = make([]blurredTexture, 3)
	for i := range r.blurred {
		if err := r.newTarget(&r.blurred[i].texture, 256, 256, true); err != nil {
			t.Fatal(err)
		}
	}
	look := func(frame uint64) {
		r.frame, r.builtFrame = frame, frame
		r.trimAt = r.trimAt.Add(-trimEvery)
		r.trimDrawing()
	}
	look(10) // the first look only marks where it started
	if r.grab.tex == 0 || len(r.blurred) != 3 {
		t.Fatal("the first look freed targets")
	}
	// Frames that change nothing build nothing, and tell nothing.
	r.frame = 15
	r.trimAt = r.trimAt.Add(-trimEvery)
	r.trimDrawing()
	if r.grab.tex == 0 || len(r.blurred) != 3 {
		t.Fatal("frames that changed nothing freed targets")
	}
	// The glass reads its backdrop at the size it needs, and one blurred
	// image is drawn, the rest no longer.
	r.grab.lastFrame, r.backdrop[0].lastFrame, r.blurred[0].lastFrame = 20, 20, 20
	r.backNeed = image.Pt(400, 400)
	look(20)
	if r.grab.tex == 0 || r.backdrop[0].tex == 0 {
		t.Error("a backdrop target still used was freed")
	}
	if r.blurTmp[0].tex != 0 {
		t.Error("the unused blur pass target was kept")
	}
	if len(r.blurred) != 1 || r.blurred[0].tex == 0 {
		t.Errorf("kept %d blurred targets, want the one drawn", len(r.blurred))
	}
	// The glass then needs a small area only: the large targets go.
	r.grab.lastFrame, r.backdrop[0].lastFrame, r.blurred[0].lastFrame = 30, 30, 30
	r.backNeed = image.Pt(100, 100)
	look(30)
	if r.grab.tex != 0 || r.backdrop[0].tex != 0 {
		t.Error("backdrop targets far larger than needed were kept")
	}
}

// TestTrimDrawingImages checks that the images of a page left stay while
// the window draws another, but those beyond keptImages, and come back
// drawn the same with it.
func TestTrimDrawingImages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	draw := func(s *scene.Scene) {
		if err := r.draw(s); err != nil {
			t.Fatal(err)
		}
		r.trimAt = r.trimAt.Add(-trimEvery)
		r.trimDrawing()
	}
	draw(s)
	draw(s)
	if len(r.images) == 0 {
		t.Fatal("the images drawn were freed")
	}
	plain := &scene.Scene{Width: s.Width, Height: s.Height, Clear: s.Clear, MaskAtlas: s.MaskAtlas, ColorAtlas: s.ColorAtlas}
	n := len(r.images)
	draw(plain)
	draw(plain)
	if len(r.images) != n {
		t.Errorf("kept %d of the %d images of the page left", len(r.images), n)
	}
	kept := keptImages
	defer func() { keptImages = kept }()
	keptImages = 0
	draw(plain)
	if n := len(r.images); n != 0 {
		t.Errorf("kept %d images beyond what may stay", n)
	}
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	pix, stride := r.readBack(t)
	gputest.Compare(t, "d3d11-after-trim", pix, stride, s)
}

// TestCanvasesShowingEachOther checks that two canvases drawn from each other
// in turn, as a spectrogram scrolling by, draw once the window was idle, which
// frees the textures of both, and that an image only they show is made again.
func TestCanvasesShowingEachOther(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 64))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	whole := scene.Rect{W: 32, H: 32}
	show := func(img *scene.Image) scene.Op {
		return scene.Op{Kind: scene.OpImage, Rect: whole, Src: whole, Image: img}
	}
	restored := 0
	dropped := scene.NewImageRGBA(32, 32, nil)
	dropped.RestoreAside = true
	dropped.Restore = func() []byte { restored++; return make([]byte, 4*32*32) }
	canvases := [2]*scene.Image{scene.NewCanvas(32, 32), scene.NewCanvas(32, 32)}
	front := 0
	frame := func(scroll bool) {
		t.Helper()
		s := &scene.Scene{Width: 64, Height: 64, Scale: 1}
		if scroll {
			back := canvases[1-front]
			back.Scene.Reset(32, 32, scene.Color{})
			back.Scene.Ops = append(back.Scene.Ops, show(canvases[front]), show(dropped))
			back.Changed()
			s.Canvases = append(s.Canvases, back)
			front = 1 - front
		}
		s.Ops = append(s.Ops, show(canvases[front]))
		if err := r.draw(s); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		frame(true)
	}
	for _, scroll := range []bool{false, true} {
		r.TrimHidden() // the textures of images too
		dropped.Pix, restored = nil, 0
		frame(scroll)
		if restored != 1 {
			t.Errorf("scrolling %v: the image was made again %d times, want once", scroll, restored)
		}
		if len(r.looked) != 0 {
			t.Error("the canvases looked through are kept")
		}
	}
}
