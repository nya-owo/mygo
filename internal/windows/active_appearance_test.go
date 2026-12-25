package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// TestActiveAppearanceKeepsFrameActive checks that a window told it is no
// longer the active one stays framed active while SetActiveAppearance
// keeps it so, and is framed as it is again after: DWM draws the material
// of a window framed inactive as a solid fill.
func TestActiveAppearanceKeepsFrameActive(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	h, _, err := procCreateWindowExW.Call(wsExNoActivate|wsExToolWindow, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, 100, 100, 0, 0, 0, 0)
	if h == 0 {
		t.Fatalf("CreateWindowEx: %v", err)
	}
	defer procDestroyWindow.Call(h)
	w := &window{b: New(), hwnd: h, vibrancy: "acrylic", opts: &platform.WindowOptions{}}
	if _, handled := w.message(wmNCActivate, 0, 0); handled {
		t.Error("WM_NCACTIVATE(FALSE) of a window like any other was not left to Windows")
	}
	w.SetActiveAppearance(true)
	if !framedActive(t, h) {
		t.Error("SetActiveAppearance(true) left the window framed inactive")
	}
	if r, handled := w.message(wmNCActivate, 0, 0); !handled || r == 0 {
		t.Errorf("WM_NCACTIVATE(FALSE): result %d, handled %v; want it to let the activation go", r, handled)
	}
	if !framedActive(t, h) {
		t.Error("told inactive, the window is framed inactive")
	}
	w.SetActiveAppearance(false)
	if framedActive(t, h) {
		t.Error("SetActiveAppearance(false) left an inactive window framed active")
	}
}
