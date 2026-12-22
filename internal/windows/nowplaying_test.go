//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A new position alone is the same display; any part of the track is not.
func TestNowPlayingShownOnce(t *testing.T) {
	info := platform.NowPlayingInfo{Title: "a", Artist: "b", Album: "c", Artwork: []byte{1}}
	var none *displayed
	if none.same(&info) {
		t.Error("nothing shown is the same as a track")
	}
	d := &displayed{"a", "b", "c", []byte{1}}
	moved := info
	moved.Position, moved.State = 5, "paused"
	if !d.same(&moved) {
		t.Error("a new position shows the track again")
	}
	cover := info
	cover.Artwork = []byte{2}
	album := info
	album.Album = "d"
	if d.same(&cover) || d.same(&album) {
		t.Error("a changed track is not shown")
	}
}
