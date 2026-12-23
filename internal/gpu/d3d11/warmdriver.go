//go:build windows

package d3d11

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// The driver compiles a pixel shader too, for the GPU it has, as it first
// draws with it: NVIDIA's takes from 0.15 to 0.45 s for one of a few hundred
// lines, in the frame drawing it, and keeps what it made on disk for each
// device after. WarmDriver has it do so on a device of its own, on a thread
// of its own, so that a window's first draw finds it made.

// WarmDriver draws s once where nothing shows, for the driver to compile
// the shaders it draws with, and returns once it is drawn. Scenes come one
// after another, on a device let go of a moment after the last.
func WarmDriver(s *scene.Scene) {
	j := warmJob{s, make(chan struct{})}
	driver.Lock()
	if driver.jobs == nil {
		driver.jobs = make(chan warmJob)
		go warmDrivers(driver.jobs)
	}
	driver.waiting++
	jobs := driver.jobs
	driver.Unlock()
	jobs <- j
	<-j.done
}

type warmJob struct {
	s    *scene.Scene
	done chan struct{}
}

// driver is the goroutine drawing for WarmDriver, while it runs.
var driver struct {
	sync.Mutex
	jobs    chan warmJob
	waiting int // the calls it has not answered
}

// warmIdle is how long the device waits for another scene.
const warmIdle = time.Second

// warmDrivers draws the scenes of jobs until none came for warmIdle.
func warmDrivers(jobs chan warmJob) {
	// The window belongs to the thread that made it, which must look for
	// messages for those sending to every window not to wait for it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	f, err := NewFrames(8, 8)
	if err == nil {
		defer f.Release()
	}
	peek := user32.NewProc("PeekMessageW")
	pump := time.NewTicker(50 * time.Millisecond)
	defer pump.Stop()
	last := time.Now()
	for {
		select {
		case j := <-jobs:
			if err == nil && !f.Software() {
				f.r.draw(j.s)
			}
			close(j.done)
			last = time.Now()
			driver.Lock()
			driver.waiting--
			driver.Unlock()
		case <-pump.C:
			var msg [48]byte
			peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if time.Since(last) < warmIdle {
				continue
			}
			driver.Lock()
			idle := driver.waiting == 0
			if idle {
				driver.jobs = nil
			}
			driver.Unlock()
			if idle {
				return
			}
		}
	}
}
