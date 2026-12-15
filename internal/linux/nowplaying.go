//go:build linux && (amd64 || arm64)

package linux

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

func (b *Backend) NowPlaying() platform.NowPlaying { return nowPlaying{b} }

// nowPlaying is an MPRIS player (org.mpris.MediaPlayer2) on the session
// bus, which GNOME's and KDE's media controls, their lock screens and
// playerctl show and drive, and which the desktops send the media keys
// to. The app owns its bus name only while it shows something, so the
// player leaves the desktop's controls once it shows nothing.
type nowPlaying struct{ b *Backend }

// nowPlayingSet is the code of NowPlaying, which LinkNowPlaying links:
// the backend's methods are linked into every app, and only call it.
var nowPlayingSet func(b *Backend, info *platform.NowPlayingInfo)

// LinkNowPlaying links the code of NowPlaying, when the app first shows
// what it plays.
func LinkNowPlaying() { nowPlayingSet = setNowPlaying }

func (n nowPlaying) Set(info *platform.NowPlayingInfo) {
	if nowPlayingSet != nil {
		nowPlayingSet(n.b, info)
	}
}

const (
	mprisPath      = "/org/mpris/MediaPlayer2"
	mprisRoot      = "org.mpris.MediaPlayer2"
	mprisPlayer    = "org.mpris.MediaPlayer2.Player"
	mprisTrackList = "org.mpris.MediaPlayer2.TrackList"
	mprisPlaylists = "org.mpris.MediaPlayer2.Playlists"
	mprisNoTrack   = "/org/mpris/MediaPlayer2/TrackList/NoTrack"
)

const mprisXML = `<node>
  <interface name="org.mpris.MediaPlayer2">
    <method name="Raise"/>
    <method name="Quit"/>
    <property name="CanQuit" type="b" access="read"/>
    <property name="CanRaise" type="b" access="read"/>
    <property name="HasTrackList" type="b" access="read"/>
    <property name="Identity" type="s" access="read"/>
    <property name="DesktopEntry" type="s" access="read"/>
    <property name="SupportedUriSchemes" type="as" access="read"/>
    <property name="SupportedMimeTypes" type="as" access="read"/>
  </interface>
  <interface name="org.mpris.MediaPlayer2.Player">
    <method name="Next"/>
    <method name="Previous"/>
    <method name="Pause"/>
    <method name="PlayPause"/>
    <method name="Stop"/>
    <method name="Play"/>
    <method name="Seek"><arg direction="in" name="Offset" type="x"/></method>
    <method name="SetPosition"><arg direction="in" name="TrackId" type="o"/><arg direction="in" name="Position" type="x"/></method>
    <method name="OpenUri"><arg direction="in" name="Uri" type="s"/></method>
    <signal name="Seeked"><arg name="Position" type="x"/></signal>
    <property name="PlaybackStatus" type="s" access="read"/>
    <property name="Rate" type="d" access="read"/>
    <property name="Metadata" type="a{sv}" access="read"/>
    <property name="Volume" type="d" access="read"/>
    <property name="Position" type="x" access="read"/>
    <property name="MinimumRate" type="d" access="read"/>
    <property name="MaximumRate" type="d" access="read"/>
    <property name="CanGoNext" type="b" access="read"/>
    <property name="CanGoPrevious" type="b" access="read"/>
    <property name="CanPlay" type="b" access="read"/>
    <property name="CanPause" type="b" access="read"/>
    <property name="CanSeek" type="b" access="read"/>
    <property name="CanControl" type="b" access="read"/>
  </interface>
  <interface name="org.mpris.MediaPlayer2.TrackList">
    <method name="GetTracksMetadata"><arg direction="in" name="TrackIds" type="ao"/><arg direction="out" name="Metadata" type="aa{sv}"/></method>
    <method name="AddTrack"><arg direction="in" name="Uri" type="s"/><arg direction="in" name="AfterTrack" type="o"/><arg direction="in" name="SetAsCurrent" type="b"/></method>
    <method name="RemoveTrack"><arg direction="in" name="TrackId" type="o"/></method>
    <method name="GoTo"><arg direction="in" name="TrackId" type="o"/></method>
    <signal name="TrackListReplaced"><arg name="Tracks" type="ao"/><arg name="CurrentTrack" type="o"/></signal>
    <signal name="TrackAdded"><arg name="Metadata" type="a{sv}"/><arg name="AfterTrack" type="o"/></signal>
    <signal name="TrackRemoved"><arg name="TrackId" type="o"/></signal>
    <signal name="TrackMetadataChanged"><arg name="TrackId" type="o"/><arg name="Metadata" type="a{sv}"/></signal>
    <property name="Tracks" type="ao" access="read"/>
    <property name="CanEditTracks" type="b" access="read"/>
  </interface>
  <interface name="org.mpris.MediaPlayer2.Playlists">
    <method name="ActivatePlaylist"><arg direction="in" name="PlaylistId" type="o"/></method>
    <method name="GetPlaylists"><arg direction="in" name="Index" type="u"/><arg direction="in" name="MaxCount" type="u"/><arg direction="in" name="Order" type="s"/><arg direction="in" name="ReverseOrder" type="b"/><arg direction="out" name="Playlists" type="a(oss)"/></method>
    <signal name="PlaylistChanged"><arg name="PlaylistId" type="o"/><arg name="Name" type="s"/><arg name="Icon" type="s"/></signal>
    <property name="PlaylistCount" type="u" access="read"/>
    <property name="Orderings" type="as" access="read"/>
    <property name="ActivePlaylist" type="b(oss)" access="read"/>
  </interface>
</node>`

// The player's state, main thread only.
var mpris struct {
	conn       ptr
	registered bool
	owner      uint32 // the bus name's owner id, 0 while not owned
	info       *platform.NowPlayingInfo
	at         time.Time // when info.Position was
	track      int       // counts the tracks, for their ids
	art        string    // the artwork's file
	artHash    uint64
}

// GIO's functions of exported objects, bound with the player.
var (
	gDBusNodeInfoNewForXML               func(xml *byte, err *ptr) ptr
	gDBusNodeInfoLookupInterface         func(node ptr, name *byte) ptr
	gDBusConnectionRegisterObject        func(conn ptr, path *byte, iface ptr, vtable unsafe.Pointer, data, free ptr, err *ptr) uint32
	gBusOwnNameOnConnection              func(conn ptr, name *byte, flags int32, acquired, lost, data, free ptr) uint32
	gBusUnownName                        func(id uint32)
	gDBusMethodInvocationReturnValue     func(inv, params ptr)
	gDBusMethodInvocationReturnDBusError func(inv ptr, name, msg *byte)
	gVariantGetInt64                     func(v ptr) int64

	// mprisVtable is the GDBusInterfaceVTable of both interfaces: method
	// calls, property reads, no writes, and GLib's padding.
	mprisVtable [11]ptr
	mprisOnce   sync.Once
	// mprisStrings is the GVariantType of strings, of empty arrays.
	mprisStrings         ptr
	mprisObjects         ptr
	mprisMetadataType    ptr
	mprisDictEntryType   ptr
	mprisPlaylistEntries ptr
)

func bindMPRIS() {
	mprisOnce.Do(func() {
		i := libGIO
		mustBind(i, &gDBusNodeInfoNewForXML, "g_dbus_node_info_new_for_xml")
		mustBind(i, &gDBusNodeInfoLookupInterface, "g_dbus_node_info_lookup_interface")
		mustBind(i, &gDBusConnectionRegisterObject, "g_dbus_connection_register_object")
		mustBind(i, &gBusOwnNameOnConnection, "g_bus_own_name_on_connection")
		mustBind(i, &gBusUnownName, "g_bus_unown_name")
		mustBind(i, &gDBusMethodInvocationReturnValue, "g_dbus_method_invocation_return_value")
		mustBind(i, &gDBusMethodInvocationReturnDBusError, "g_dbus_method_invocation_return_dbus_error")
		mustBind(libGLib, &gVariantGetInt64, "g_variant_get_int64")
		mprisStrings = gVariantTypeNew(cs("s"))
		mprisObjects = gVariantTypeNew(cs("o"))
		mprisMetadataType = gVariantTypeNew(cs("a{sv}"))
		mprisDictEntryType = gVariantTypeNew(cs("{sv}"))
		mprisPlaylistEntries = gVariantTypeNew(cs("(oss)"))
		// Created once: the player is registered once per process.
		mprisVtable[0] = purego.NewCallback(func(conn, sender, path, iface, method, params, inv, data ptr) {
			mprisCall(goStr(iface), goStr(method), params, inv)
		})
		mprisVtable[1] = purego.NewCallback(func(conn, sender, path, iface, prop, gerr, data ptr) ptr {
			return mprisProperty(goStr(iface), goStr(prop))
		})
	})
}

func setNowPlaying(b *Backend, info *platform.NowPlayingInfo) {
	conn, err := bus()
	if err != nil {
		return
	}
	bindMPRIS()
	if !mpris.registered {
		var gerr ptr
		node := gDBusNodeInfoNewForXML(cs(mprisXML), &gerr)
		if node == 0 {
			_ = gErr(gerr)
			return
		}
		for _, iface := range []string{mprisRoot, mprisPlayer, mprisTrackList, mprisPlaylists} {
			if gDBusConnectionRegisterObject(conn, cs(mprisPath), gDBusNodeInfoLookupInterface(node, cs(iface)), unsafe.Pointer(&mprisVtable), 0, 0, &gerr) == 0 {
				_ = gErr(gerr)
				return
			}
		}
		mpris.conn, mpris.registered = conn, true
	}
	old := mpris.info
	if info == nil {
		mpris.info = nil
		if mpris.owner != 0 {
			gBusUnownName(mpris.owner)
			mpris.owner = 0
		}
		mprisSetArt(nil)
		return
	}
	expected := mprisPosition()
	if old == nil || old.Title != info.Title || old.Artist != info.Artist || old.Album != info.Album || old.Duration != info.Duration {
		mpris.track++
	}
	mpris.info, mpris.at = info, time.Now()
	mprisSetArt(info.Artwork)
	if mpris.owner == 0 {
		name := fmt.Sprintf("org.mpris.MediaPlayer2.%s.instance%d", busNameElement(appName()), os.Getpid())
		mpris.owner = gBusOwnNameOnConnection(conn, cs(name), 0, 0, 0, 0, 0)
		return
	}
	mprisChanged(mprisPlayer, "PlaybackStatus", "Rate", "Metadata", "CanGoNext", "CanGoPrevious", "CanPlay", "CanPause", "CanSeek")
	if old == nil || !slices.Equal(old.Tracks, info.Tracks) || old.TrackID != info.TrackID {
		if old == nil || (len(old.Tracks) == 0) != (len(info.Tracks) == 0) {
			mprisChanged(mprisRoot, "HasTrackList")
		}
		mprisChanged(mprisTrackList, "Tracks", "CanEditTracks")
		mprisEmit(mprisTrackList, "TrackListReplaced", mprisTracks(), gVariantNewObjectPath(cs(mprisCurrentTrackID())))
	}
	var oldPlaylists []platform.NowPlayingPlaylist
	if old != nil {
		oldPlaylists = old.Playlists
	}
	if old == nil || !slices.Equal(oldPlaylists, info.Playlists) {
		mprisChanged(mprisPlaylists, "PlaylistCount")
		for _, playlist := range info.Playlists {
			if previous, ok := mprisPlaylistIn(oldPlaylists, playlist.ID); !ok || previous != playlist {
				mprisEmit(mprisPlaylists, "PlaylistChanged",
					gVariantNewObjectPath(cs(playlist.ID)), gVariantNewString(cs(playlist.Name)), gVariantNewString(cs(playlist.Icon)))
			}
		}
	}
	if old == nil || old.ActivePlaylistID != info.ActivePlaylistID {
		mprisChanged(mprisPlaylists, "ActivePlaylist")
	}
	if old != nil && old.TrackID == info.TrackID && old.Lyrics != info.Lyrics && validMPRISPath(info.TrackID) {
		if track, ok := mprisTrack(info.TrackID); ok {
			mprisEmit(mprisTrackList, "TrackMetadataChanged", gVariantNewObjectPath(cs(info.TrackID)), mprisTrackMetadata(track))
		}
	}
	// Clients advance the position at the rate, and hear only of jumps.
	if d := info.Position - expected; old != nil && (d > time.Second/2 || d < -time.Second/2) {
		var gerr ptr
		if !gDBusConnectionEmitSignal(conn, nil, cs(mprisPath), cs(mprisPlayer), cs("Seeked"), tuple(gVariantNewInt64(info.Position.Microseconds())), &gerr) {
			_ = gErr(gerr)
		}
	}
}

// busNameElement makes s an element of a bus name: ASCII letters,
// digits, _ and -, not starting with a digit.
func busNameElement(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_', r == '-', r >= '0' && r <= '9' && b.Len() > 0:
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteString("_")
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "mygo"
	}
	return b.String()
}

// mprisSetArt writes the artwork to a file, whose URL the metadata gives,
// and removes the one before. Clients read it whenever they like, so the
// file stays until the artwork changes.
func mprisSetArt(art []byte) {
	h := fnv.New64a()
	h.Write(art)
	sum := h.Sum64()
	if len(art) > 0 && mpris.art != "" && sum == mpris.artHash {
		return
	}
	if mpris.art != "" {
		os.Remove(mpris.art)
		mpris.art = ""
	}
	if len(art) == 0 {
		return
	}
	// The user's runtime directory goes away as the session ends.
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, busNameElement(appName()))
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	path := filepath.Join(dir, fmt.Sprintf("now-playing-%d-%x", os.Getpid(), sum))
	if os.WriteFile(path, art, 0o600) == nil {
		mpris.art, mpris.artHash = path, sum
	}
}

// mprisPosition is where playback is now.
func mprisPosition() time.Duration {
	info := mpris.info
	if info == nil {
		return 0
	}
	pos := info.Position
	if info.State == "playing" {
		pos += time.Duration(float64(time.Since(mpris.at)) * info.Rate)
	}
	if info.Duration > 0 {
		pos = min(pos, info.Duration)
	}
	return max(pos, 0)
}

func mprisTrackID() string {
	if mpris.info == nil {
		return mprisNoTrack
	}
	if validMPRISPath(mpris.info.TrackID) {
		return mpris.info.TrackID
	}
	return fmt.Sprintf("/org/mygo/track/%d", mpris.track)
}

func mprisCurrentTrackID() string {
	if mpris.info == nil || !validMPRISPath(mpris.info.TrackID) {
		return mprisNoTrack
	}
	for _, track := range mpris.info.Tracks {
		if track.ID == mpris.info.TrackID {
			return mpris.info.TrackID
		}
	}
	return mprisNoTrack
}

func validMPRISPath(path string) bool {
	if path == "/" {
		return true
	}
	if len(path) < 2 || path[0] != '/' || path[len(path)-1] == '/' {
		return false
	}
	componentStart := 1
	for i := 1; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			if i == componentStart {
				return false
			}
			componentStart = i + 1
			continue
		}
		ch := path[i]
		if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_') {
			return false
		}
	}
	return true
}

// mprisCan reports whether the player offers cmd.
func mprisCan(cmd platform.MediaCommand) bool {
	return mpris.info != nil && mpris.info.Commands&cmd != 0
}

// mprisProperty returns a property's value, a new GVariant.
func mprisProperty(iface, prop string) ptr {
	info := mpris.info
	switch prop {
	case "CanQuit", "CanRaise":
		return gVariantNewBoolean(false)
	case "HasTrackList":
		return gVariantNewBoolean(info != nil && len(info.Tracks) > 0)
	case "Identity":
		return gVariantNewString(cs(appName()))
	case "DesktopEntry":
		return gVariantNewString(cs(strings.TrimSuffix(desktopEntryID(), ".desktop")))
	case "SupportedUriSchemes", "SupportedMimeTypes":
		return gVariantNewArray(mprisStrings, nil, 0)
	case "PlaybackStatus":
		status := "Stopped"
		if info != nil {
			status = strings.ToUpper(info.State[:1]) + info.State[1:]
		}
		return gVariantNewString(cs(status))
	case "Rate":
		if info != nil {
			return gVariantNewDouble(info.Rate)
		}
		return gVariantNewDouble(1)
	case "Volume", "MinimumRate", "MaximumRate":
		return gVariantNewDouble(1)
	case "Position":
		return gVariantNewInt64(mprisPosition().Microseconds())
	case "Metadata":
		return mprisMetadata()
	case "CanGoNext":
		return gVariantNewBoolean(mprisCan(platform.MediaNext))
	case "CanGoPrevious":
		return gVariantNewBoolean(mprisCan(platform.MediaPrevious))
	case "CanPlay":
		return gVariantNewBoolean(mprisCan(platform.MediaPlay))
	case "CanPause":
		return gVariantNewBoolean(mprisCan(platform.MediaPause))
	case "CanSeek":
		return gVariantNewBoolean(mprisCan(platform.MediaSeek) && info.Duration > 0)
	case "CanControl":
		return gVariantNewBoolean(true)
	case "Tracks":
		return mprisTracks()
	case "CanEditTracks":
		return gVariantNewBoolean(false)
	case "PlaylistCount":
		if info == nil {
			return gVariantNewUint32(0)
		}
		return gVariantNewUint32(uint32(len(info.Playlists)))
	case "Orderings":
		user := gVariantNewString(cs("User"))
		return gVariantNewArray(mprisStrings, unsafe.Pointer(&user), 1)
	case "ActivePlaylist":
		return mprisActivePlaylist()
	}
	return 0
}

func mprisMetadata() ptr {
	if info := mpris.info; info != nil {
		return mprisTrackMetadata(platform.NowPlayingTrack{
			ID: mprisTrackID(), Title: info.Title, Artist: info.Artist,
			Album: info.Album, Duration: info.Duration,
		})
	}
	return mprisTrackMetadata(platform.NowPlayingTrack{ID: mprisNoTrack})
}

func mprisTrackMetadata(track platform.NowPlayingTrack) ptr {
	entry := func(key string, v ptr) ptr {
		return gVariantNewDictEntry(gVariantNewString(cs(key)), gVariantNewVariant(v))
	}
	trackID := track.ID
	if !validMPRISPath(trackID) {
		trackID = mprisNoTrack
	}
	entries := []ptr{entry("mpris:trackid", gVariantNewObjectPath(cs(trackID)))}
	if track.Title != "" {
		entries = append(entries, entry("xesam:title", gVariantNewString(cs(track.Title))))
	}
	if track.Artist != "" {
		artist := gVariantNewString(cs(track.Artist))
		entries = append(entries, entry("xesam:artist", gVariantNewArray(0, unsafe.Pointer(&artist), 1)))
	}
	if track.Album != "" {
		entries = append(entries, entry("xesam:album", gVariantNewString(cs(track.Album))))
	}
	if track.Duration > 0 {
		entries = append(entries, entry("mpris:length", gVariantNewInt64(track.Duration.Microseconds())))
	}
	if mpris.info != nil && track.ID == mprisTrackID() && mpris.info.Lyrics != "" {
		entries = append(entries, entry("xesam:asText", gVariantNewString(cs(mpris.info.Lyrics))))
	}
	if mpris.info != nil && track.ID == mprisTrackID() && mpris.art != "" {
		entries = append(entries, entry("mpris:artUrl", gVariantNewString(cs("file://"+mpris.art))))
	}
	return gVariantNewArray(0, unsafe.Pointer(&entries[0]), uintptr(len(entries)))
}

func mprisTracks() ptr {
	var ids []ptr
	if mpris.info != nil {
		for _, track := range mpris.info.Tracks {
			if validMPRISPath(track.ID) {
				ids = append(ids, gVariantNewObjectPath(cs(track.ID)))
			}
		}
	}
	return mprisArray(mprisObjects, ids)
}

func mprisActivePlaylist() ptr {
	if mpris.info != nil {
		for _, playlist := range mpris.info.Playlists {
			if playlist.ID == mpris.info.ActivePlaylistID && validMPRISPath(playlist.ID) {
				return tuple(gVariantNewBoolean(true), mprisPlaylistTuple(playlist))
			}
		}
	}
	return tuple(gVariantNewBoolean(false), tuple(
		gVariantNewObjectPath(cs("/")), gVariantNewString(cs("")), gVariantNewString(cs("")),
	))
}

func mprisPlaylistTuple(playlist platform.NowPlayingPlaylist) ptr {
	id := playlist.ID
	if !validMPRISPath(id) {
		id = "/"
	}
	return tuple(gVariantNewObjectPath(cs(id)), gVariantNewString(cs(playlist.Name)), gVariantNewString(cs(playlist.Icon)))
}

func mprisArray(elementType ptr, values []ptr) ptr {
	if len(values) == 0 {
		return gVariantNewArray(elementType, nil, 0)
	}
	return gVariantNewArray(elementType, unsafe.Pointer(&values[0]), uintptr(len(values)))
}

func mprisTrack(id string) (platform.NowPlayingTrack, bool) {
	if mpris.info == nil {
		return platform.NowPlayingTrack{}, false
	}
	for _, track := range mpris.info.Tracks {
		if track.ID == id && validMPRISPath(track.ID) {
			return track, true
		}
	}
	return platform.NowPlayingTrack{}, false
}

func mprisPlaylist(id string) (platform.NowPlayingPlaylist, bool) {
	if mpris.info == nil {
		return platform.NowPlayingPlaylist{}, false
	}
	for _, playlist := range mpris.info.Playlists {
		if playlist.ID == id && validMPRISPath(playlist.ID) {
			return playlist, true
		}
	}
	return platform.NowPlayingPlaylist{}, false
}

func mprisPlaylistIn(playlists []platform.NowPlayingPlaylist, id string) (platform.NowPlayingPlaylist, bool) {
	for _, playlist := range playlists {
		if playlist.ID == id {
			return playlist, true
		}
	}
	return platform.NowPlayingPlaylist{}, false
}

// mprisChanged emits PropertiesChanged with the values of props.
func mprisChanged(iface string, props ...string) {
	entries := make([]ptr, len(props))
	for i, p := range props {
		entries[i] = gVariantNewDictEntry(gVariantNewString(cs(p)), gVariantNewVariant(mprisProperty(iface, p)))
	}
	params := tuple(
		gVariantNewString(cs(iface)),
		gVariantNewArray(0, unsafe.Pointer(&entries[0]), uintptr(len(entries))),
		gVariantNewArray(mprisStrings, nil, 0),
	)
	var gerr ptr
	if !gDBusConnectionEmitSignal(mpris.conn, nil, cs(mprisPath), cs("org.freedesktop.DBus.Properties"), cs("PropertiesChanged"), params, &gerr) {
		_ = gErr(gerr)
	}
}

func mprisEmit(iface, signal string, values ...ptr) {
	var gerr ptr
	if !gDBusConnectionEmitSignal(mpris.conn, nil, cs(mprisPath), cs(iface), cs(signal), tuple(values...), &gerr) {
		_ = gErr(gerr)
	}
}

func mprisTrackListCall(method string, params, inv ptr) {
	switch method {
	case "GetTracksMetadata":
		ids := gVariantGetChildValue(params, 0)
		defer gVariantUnref(ids)
		metadata := make([]ptr, 0, gVariantNChildren(ids))
		for i, n := uintptr(0), gVariantNChildren(ids); i < n; i++ {
			child := gVariantGetChildValue(ids, i)
			id := goStr(gVariantGetString(child, nil))
			gVariantUnref(child)
			if track, ok := mprisTrack(id); ok {
				metadata = append(metadata, mprisTrackMetadata(track))
			} else {
				metadata = append(metadata, gVariantNewArray(mprisDictEntryType, nil, 0))
			}
		}
		gDBusMethodInvocationReturnValue(inv, tuple(mprisArray(mprisMetadataType, metadata)))
	case "GoTo":
		child := gVariantGetChildValue(params, 0)
		id := goStr(gVariantGetString(child, nil))
		gVariantUnref(child)
		if _, ok := mprisTrack(id); !ok {
			gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.InvalidArgs"), cs("unknown track ID"))
			return
		}
		gDBusMethodInvocationReturnValue(inv, 0)
		theBackend.h.NowPlayingTrackSelected(id)
	case "AddTrack", "RemoveTrack":
		gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.NotSupported"), cs("the player does not edit its track list"))
	}
}

func mprisPlaylistsCall(method string, params, inv ptr) {
	switch method {
	case "GetPlaylists":
		indexValue := gVariantGetChildValue(params, 0)
		index := int(gVariantGetUint32(indexValue))
		gVariantUnref(indexValue)
		countValue := gVariantGetChildValue(params, 1)
		count := int(gVariantGetUint32(countValue))
		gVariantUnref(countValue)
		orderValue := gVariantGetChildValue(params, 2)
		order := goStr(gVariantGetString(orderValue, nil))
		gVariantUnref(orderValue)
		reverseValue := gVariantGetChildValue(params, 3)
		reverse := gVariantGetBoolean(reverseValue)
		gVariantUnref(reverseValue)
		if order != "User" {
			gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.NotSupported"), cs("the player only supports User ordering"))
			return
		}
		var playlists []platform.NowPlayingPlaylist
		if mpris.info != nil {
			playlists = append(playlists, mpris.info.Playlists...)
		}
		if reverse {
			slices.Reverse(playlists)
		}
		if index > len(playlists) {
			index = len(playlists)
		}
		end := min(index+count, len(playlists))
		entries := make([]ptr, 0, end-index)
		for _, playlist := range playlists[index:end] {
			if validMPRISPath(playlist.ID) {
				entries = append(entries, mprisPlaylistTuple(playlist))
			}
		}
		gDBusMethodInvocationReturnValue(inv, tuple(mprisArray(mprisPlaylistEntries, entries)))
	case "ActivatePlaylist":
		child := gVariantGetChildValue(params, 0)
		id := goStr(gVariantGetString(child, nil))
		gVariantUnref(child)
		if _, ok := mprisPlaylist(id); !ok {
			gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.InvalidArgs"), cs("unknown playlist ID"))
			return
		}
		gDBusMethodInvocationReturnValue(inv, 0)
		theBackend.h.NowPlayingPlaylistActivated(id)
	}
}

// mprisCall answers a method call, reporting the player's commands.
func mprisCall(iface, method string, params, inv ptr) {
	if iface == mprisTrackList {
		mprisTrackListCall(method, params, inv)
		return
	}
	if iface == mprisPlaylists {
		mprisPlaylistsCall(method, params, inv)
		return
	}
	var cmd platform.MediaCommand
	var pos time.Duration
	switch method {
	case "Play":
		cmd = platform.MediaPlay
	case "Pause":
		cmd = platform.MediaPause
	case "PlayPause":
		cmd = platform.MediaTogglePlayPause
	case "Stop":
		cmd = platform.MediaStop
	case "Next":
		cmd = platform.MediaNext
	case "Previous":
		cmd = platform.MediaPrevious
	case "Seek":
		child := gVariantGetChildValue(params, 0)
		offset := time.Duration(gVariantGetInt64(child)) * time.Microsecond
		gVariantUnref(child)
		cmd, pos = platform.MediaSeek, max(mprisPosition()+offset, 0)
	case "SetPosition":
		track := gVariantGetChildValue(params, 0)
		id := goStr(gVariantGetString(track, nil))
		gVariantUnref(track)
		child := gVariantGetChildValue(params, 1)
		pos = time.Duration(gVariantGetInt64(child)) * time.Microsecond
		gVariantUnref(child)
		// The specification ignores positions of other tracks, and out
		// of the track.
		if info := mpris.info; id == mprisTrackID() && info != nil && pos >= 0 && (info.Duration == 0 || pos <= info.Duration) {
			cmd = platform.MediaSeek
		}
	case "OpenUri":
		gDBusMethodInvocationReturnDBusError(inv, cs("org.freedesktop.DBus.Error.NotSupported"), cs("the player opens no URIs"))
		return
	}
	gDBusMethodInvocationReturnValue(inv, 0)
	if cmd != 0 && mpris.info != nil {
		theBackend.h.MediaCommand(cmd, pos)
	}
}
