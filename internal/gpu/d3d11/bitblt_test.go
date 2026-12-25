//go:build windows

package d3d11

import (
	"bytes"
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// MYGO_D3D_COMPAT=1 has a window's swap chain present by bitblt, which has
// one buffer and none of the flip model's flags; one for composition flips
// all the same.
func TestSwapChainPresentation(t *testing.T) {
	for _, tt := range []struct {
		name, env     string
		composed      bool
		effect, count uint32
		flags         uint32
	}{
		{"default", "", false, swapEffectFlipSequential, 2, swapChainWaitable},
		{"disabled", "0", false, swapEffectFlipSequential, 2, swapChainWaitable},
		{"compat", "1", false, swapEffectSequential, 1, 0},
		{"composition", "1", true, swapEffectFlipSequential, 2, swapChainWaitable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MYGO_D3D_COMPAT", tt.env)
			r := Renderer{composed: tt.composed, bitblt: useBitBlt(tt.composed)}
			d := r.swapChainDesc(640, 480, 2)
			if d.SwapEffect != tt.effect || d.BufferCount != tt.count || d.Flags != tt.flags || d.Scaling != scalingStretch {
				t.Errorf("swap chain = %+v, want effect %d, %d buffers, flags %#x", d, tt.effect, tt.count, tt.flags)
			}
		})
	}
}

// compatRenderer is a renderer that presents by bitblt, in a window of s.
func compatRenderer(t *testing.T, s *scene.Scene) *Renderer {
	t.Helper()
	t.Setenv("MYGO_D3D_COMPAT", "1")
	r, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	t.Cleanup(r.Release)
	return r
}

// The swap chain made is one of bitblt, which draws what the others draw,
// at each size the window takes.
func TestCompatDrawsAndResizes(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	r := compatRenderer(t, s)
	const scGetDesc1 = 18 // IDXGISwapChain1
	w, h := s.Width, s.Height
	for _, size := range [][2]int{{w, h}, {w + 40, h + 30}, {w - 10, h - 10}, {w, h}} {
		s := gputest.Scene()
		s.Width, s.Height = size[0], size[1]
		if err := r.Render(s); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		var d swapChainDesc1
		call(r.swapChain, scGetDesc1, uintptr(unsafe.Pointer(&d)))
		if d.SwapEffect != swapEffectSequential || d.BufferCount != 1 || int(d.Width) != size[0] || int(d.Height) != size[1] {
			t.Fatalf("%v: swap chain = %+v", size, d)
		}
	}
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	pix, stride := r.readBack(t)
	gputest.Compare(t, "d3d11-bitblt", pix, stride, s)
}

// An overlay may draw into the buffer outside what the app changed: the next
// frame, though the same, draws whole and leaves nothing of it.
func TestCompatRepaintsExternalDamage(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	r := compatRenderer(t, s)
	if err := r.draw(s); err != nil {
		t.Fatal(err)
	}
	want, _ := r.readBack(t)
	want = bytes.Clone(want)
	if err := r.present(1); err != nil {
		t.Fatal(err)
	}
	damage := [4]float32{1, 0, 1, 1}
	call(r.ctx, ctxClearRenderTargetView, r.rtv, uintptr(unsafe.Pointer(&damage[0])))
	if got, _ := r.readBack(t); bytes.Equal(got, want) {
		t.Fatal("the damage did not change the buffer")
	}
	drawn, err := r.drawFrame(s)
	if err != nil || !drawn || r.redrew != redrewWhole {
		t.Fatalf("drawn %t, redrew %d, err %v: want the whole frame", drawn, r.redrew, err)
	}
	if got, _ := r.readBack(t); !bytes.Equal(got, want) {
		t.Fatal("the damage stays")
	}
}

// Only the renderer that presents by bitblt draws every frame whole, not the
// others on the device they share.
func TestCompatLeavesOthersPartial(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	r := compatRenderer(t, s)
	t.Setenv("MYGO_D3D_COMPAT", "")
	other, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Release()
	if other.dev != r.dev {
		t.Fatal("the renderers share no device")
	}
	if r.ctx1 != 0 || (other.ctx1 == 0) != (other.dev.ctx1 == 0) || other.bitblt {
		t.Errorf("ctx1 = %#x by bitblt, %#x flipping, %#x of the device", r.ctx1, other.ctx1, other.dev.ctx1)
	}
}
