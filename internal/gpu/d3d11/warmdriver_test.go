//go:build windows

package d3d11

import (
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// Every scene given WarmDriver is answered, whoever asks at once, and the
// device goes a moment after the last, to come again for another.
func TestWarmDriver(t *testing.T) {
	for range 2 {
		done := make(chan struct{})
		go func() {
			defer close(done)
			var all sync.WaitGroup
			for range 3 {
				all.Go(func() { WarmDriver(&scene.Scene{Width: 8, Height: 8}) })
			}
			all.Wait()
		}()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatal("a scene was not answered")
		}
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			driver.Lock()
			gone := driver.jobs == nil
			driver.Unlock()
			if gone {
				break
			}
			if time.Now().After(end) {
				t.Fatal("the device stays")
			}
		}
	}
}
