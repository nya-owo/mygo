//go:build linux && (amd64 || arm64)

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestNowPlayingMPRIS drives the app's MPRIS player as the desktop's
// media controls do, with gdbus.
func TestNowPlayingMPRIS(t *testing.T) {
	gdbus, err := exec.LookPath("gdbus")
	if err != nil {
		t.Skip("gdbus is needed to act as an MPRIS client")
	}
	call := func(args ...string) (string, error) {
		out, err := exec.Command(gdbus, append([]string{"call", "--session"}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	var (
		mu       sync.Mutex
		cmds     []string
		selected []string
	)
	off := mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		mu.Lock()
		cmds = append(cmds, fmt.Sprint(cmd, " ", pos))
		mu.Unlock()
		if cmd == mygo.MediaPause {
			mygo.NowPlaying.SetPlayback(mygo.PlaybackPaused, 10*time.Second)
		}
	})
	defer off()
	offTrack := mygo.NowPlaying.OnTrackSelected(func(id string) {
		mu.Lock()
		selected = append(selected, "track "+id)
		mu.Unlock()
	})
	defer offTrack()
	offPlaylist := mygo.NowPlaying.OnPlaylistActivated(func(id string) {
		mu.Lock()
		selected = append(selected, "playlist "+id)
		mu.Unlock()
	})
	defer offPlaylist()
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title: "Spring", Artist: "Vivaldi", Album: "The Four Seasons", Artwork: []byte("\x89PNG\r\n\x1a\n"),
		Lyrics: "First line\nSecond line", TrackID: "/org/mygo/track/1",
		Tracks: []mygo.NowPlayingTrack{
			{ID: "/org/mygo/track/1", Title: "Spring", Artist: "Vivaldi", Album: "The Four Seasons", Duration: 3 * time.Minute},
			{ID: "/org/mygo/track/2", Title: "Summer", Artist: "Vivaldi", Album: "The Four Seasons", Duration: 4 * time.Minute},
		},
		Playlists:        []mygo.NowPlayingPlaylist{{ID: "/org/mygo/playlist/1", Name: "Concertos", Icon: "https://example.com/cover.png"}},
		ActivePlaylistID: "/org/mygo/playlist/1",
		Duration:         3 * time.Minute, Position: 10 * time.Second, State: mygo.PlaybackPaused,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaSeek,
	})
	defer mygo.NowPlaying.Clear()

	var name string
	eventually(t, "the player's bus name", func() bool {
		out, _ := call("-d", "org.freedesktop.DBus", "-o", "/org/freedesktop/DBus", "-m", "org.freedesktop.DBus.ListNames")
		// A list of quoted names, as (['org.freedesktop.DBus', ':1.0'],)
		name = regexp.MustCompile(fmt.Sprintf(`org\.mpris\.MediaPlayer2\.[^']+\.instance%d\b`, os.Getpid())).FindString(out)
		return name != ""
	})
	player := func(args ...string) string {
		t.Helper()
		out, err := call(append([]string{"-d", name, "-o", "/org/mpris/MediaPlayer2", "-m"}, args...)...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		return out
	}
	get := func(prop string) string {
		t.Helper()
		return player("org.freedesktop.DBus.Properties.Get", "org.mpris.MediaPlayer2.Player", prop)
	}

	if got := get("PlaybackStatus"); got != "(<'Paused'>,)" {
		t.Errorf("PlaybackStatus = %s", got)
	}
	if got := get("Position"); got != "(<int64 10000000>,)" {
		t.Errorf("Position = %s, want 10 s while paused", got)
	}
	meta := get("Metadata")
	for _, want := range []string{"'xesam:title': <'Spring'>", "'xesam:artist': <['Vivaldi']>", "'xesam:album': <'The Four Seasons'>", "'mpris:length': <int64 180000000>", "'mpris:artUrl': <'file://"} {
		if !strings.Contains(meta, want) {
			t.Errorf("Metadata %s lacks %s", meta, want)
		}
	}
	if !strings.Contains(meta, "'xesam:asText': <'First line\\nSecond line'>") {
		t.Errorf("Metadata %s lacks lyrics", meta)
	}
	if got := player("org.freedesktop.DBus.Properties.Get", "org.mpris.MediaPlayer2", "HasTrackList"); !strings.Contains(got, "true") {
		t.Errorf("HasTrackList = %s", got)
	}
	if got := player("org.freedesktop.DBus.Properties.Get", "org.mpris.MediaPlayer2.TrackList", "Tracks"); !strings.Contains(got, "/org/mygo/track/1") || !strings.Contains(got, "/org/mygo/track/2") {
		t.Errorf("Tracks = %s", got)
	}
	trackMetadata := player("org.mpris.MediaPlayer2.TrackList.GetTracksMetadata", "['/org/mygo/track/1']")
	if !strings.Contains(trackMetadata, "'xesam:asText': <'First line\\nSecond line'>") {
		t.Errorf("track metadata = %s", trackMetadata)
	}
	playlists := player("org.mpris.MediaPlayer2.Playlists.GetPlaylists", "0", "10", "User", "false")
	if !strings.Contains(playlists, "/org/mygo/playlist/1") || !strings.Contains(playlists, "Concertos") {
		t.Errorf("Playlists = %s", playlists)
	}
	activePlaylist := player("org.freedesktop.DBus.Properties.Get", "org.mpris.MediaPlayer2.Playlists", "ActivePlaylist")
	if !strings.Contains(activePlaylist, "/org/mygo/playlist/1") {
		t.Errorf("ActivePlaylist = %s", activePlaylist)
	}
	for prop, want := range map[string]string{"CanPlay": "true", "CanPause": "true", "CanGoNext": "true", "CanGoPrevious": "false", "CanSeek": "true"} {
		if got := get(prop); got != "(<"+want+">,)" {
			t.Errorf("%s = %s, want %s", prop, got, want)
		}
	}

	player("org.mpris.MediaPlayer2.Player.PlayPause")              // paused: play
	player("org.mpris.MediaPlayer2.Player.Previous")               // not offered
	player("org.mpris.MediaPlayer2.Player.Seek", "5000000")        // 10 s + 5 s
	player("org.mpris.MediaPlayer2.Player.SetPosition", "/x", "1") // another track
	track := meta[strings.Index(meta, "/org/mygo/track/"):]
	track = track[:strings.IndexByte(track, '\'')]
	player("org.mpris.MediaPlayer2.Player.SetPosition", track, "60000000")
	player("org.mpris.MediaPlayer2.TrackList.GoTo", "/org/mygo/track/2")
	player("org.mpris.MediaPlayer2.Playlists.ActivatePlaylist", "/org/mygo/playlist/1")
	want := []string{
		fmt.Sprint(mygo.MediaPlay, " 10s"), // where it was paused
		fmt.Sprint(mygo.MediaSeek, " 15s"),
		fmt.Sprint(mygo.MediaSeek, " 1m0s"),
	}
	eventually(t, "the commands", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(cmds) >= len(want)
	})
	mu.Lock()
	got := strings.Join(cmds, ", ")
	mu.Unlock()
	if got != strings.Join(want, ", ") {
		t.Errorf("commands = %s, want %s", got, strings.Join(want, ", "))
	}
	eventually(t, "the selected track and playlist", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(selected) == 2
	})
	mu.Lock()
	got = strings.Join(selected, ", ")
	mu.Unlock()
	if got != "track /org/mygo/track/2, playlist /org/mygo/playlist/1" {
		t.Errorf("selections = %s", got)
	}

	mygo.NowPlaying.Clear()
	eventually(t, "the player leaving the bus", func() bool {
		out, _ := call("-d", "org.freedesktop.DBus", "-o", "/org/freedesktop/DBus", "-m", "org.freedesktop.DBus.NameHasOwner", name)
		return out == "(false,)"
	})
}
