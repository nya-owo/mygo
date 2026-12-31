//go:build windows && (amd64 || arm64)

package windows

// tbMarkFullscreen is ITaskbarList2's MarkFullscreenWindow, in
// ITaskbarList3's vtable.
const tbMarkFullscreen = 8

// placeFullScreen puts the full-screen window over its monitor. One with
// Acrylic keeps a pixel off the edges that another monitor shares
// (offSharedEdges). The shell then no longer sees that it covers the
// monitor, and would leave the taskbar over it: it is told.
func (w *window) placeFullScreen(flags uintptr) {
	mon := monitorInfo(w.monitor()).Monitor
	r := mon
	if backdropFor(w.vibrancy) == backdropAcrylic {
		var all []rect
		enumMonitors(func(m uintptr) { all = append(all, monitorInfo(m).Monitor) })
		r = offSharedEdges(mon, all)
	}
	procSetWindowPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|flags)
	w.markFullScreen(r != mon)
}

// refitFullScreen places a full-screen window again as its material or the
// monitors change, if it has Acrylic or is off an edge for it.
func (w *window) refitFullScreen() {
	if w.fullScreen && (w.fullMarked || backdropFor(w.vibrancy) == backdropAcrylic) {
		w.placeFullScreen(swpNoActivate)
	}
}

// markFullScreen tells the shell that the window is full screen though it
// does not cover its monitor, or no longer. It tells it so again each time:
// the shell forgets as the window is placed, and a new Explorer never knew.
func (w *window) markFullScreen(v bool) {
	if !v && !w.fullMarked {
		return
	}
	w.fullMarked = v
	if tl := w.b.taskbar(); tl != 0 {
		on := uintptr(0)
		if v {
			on = 1
		}
		comCall(tl, tbMarkFullscreen, w.hwnd, on)
	}
}

// offSharedEdges returns mon less a pixel at each edge that another of the
// monitors in all shares. DWM draws the Acrylic of a window flush with such
// an edge as a solid fill for some frames whenever a window changes on the
// other monitor: the whole background of a full-screen window flashed, once
// a second beside a clock (nya-owo/cloudy, 2026-12-26; measured too in
// klNuno/explorust#41). A pixel off the edge it does not.
func offSharedEdges(mon rect, all []rect) rect {
	r := mon
	for _, o := range all {
		if o == mon {
			continue // itself, or a mirror of it
		}
		if o.Top < mon.Bottom && o.Bottom > mon.Top {
			if o.Right == mon.Left {
				r.Left = mon.Left + 1
			}
			if o.Left == mon.Right {
				r.Right = mon.Right - 1
			}
		}
		if o.Left < mon.Right && o.Right > mon.Left {
			if o.Bottom == mon.Top {
				r.Top = mon.Top + 1
			}
			if o.Top == mon.Bottom {
				r.Bottom = mon.Bottom - 1
			}
		}
	}
	return r
}
