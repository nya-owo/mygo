package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// A released bitmap's picture and its smaller levels, made only as they
// show, get the pixels they would have had, all at once on other
// goroutines.
func TestReleasedLevelsRestoreAside(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 37, 21))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	for y := range 21 {
		for x := range 37 {
			src.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 11), uint8(x * y), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	kept, err := DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	b.ReleasePixels()
	var want, got []*scene.Image
	for _, shrink := range []float32{1, 2, 4} {
		want, got = append(want, kept.smaller(shrink)), append(got, b.smaller(shrink))
	}
	for i, img := range got {
		if img.Pix != nil || !img.RestoreAside {
			t.Fatalf("level %d of a released bitmap holds %d bytes, aside %v", i, len(img.Pix), img.RestoreAside)
		}
	}
	scene.RestoreAll(got)
	for i, img := range got {
		if img.W != want[i].W || img.H != want[i].H || !bytes.Equal(img.Pix, want[i].Pix) {
			t.Errorf("level %d restored to other pixels", i)
		}
		img.Uploaded()
		if img.Pix != nil {
			t.Errorf("level %d keeps its pixels once uploaded", i)
		}
	}
}
