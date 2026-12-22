package mygo

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// channelServer stands in for GitHub: manifests by the path of their URL,
// and the URLs asked for.
func channelServer(t *testing.T, versions map[string]string) (asked func() string) {
	t.Helper()
	urls := make(chan string, 100)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		urls <- r.Host + r.URL.Path
		switch v, ok := versions[r.URL.Path]; {
		case !ok:
			http.NotFound(w, r)
		case v == "broken":
			http.Error(w, "no", http.StatusBadGateway)
		default:
			fmt.Fprintf(w, `{"version":%q,"notes":"- New","url":"https://github.com/a","size":1,"signature":"x"}`, v)
		}
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	tr.TLSClientConfig.InsecureSkipVerify = true
	old := updateClient
	updateClient = &http.Client{Transport: tr}
	t.Cleanup(func() { updateClient = old })
	return func() string {
		var all []string
		for {
			select {
			case u := <-urls:
				all = append(all, u)
			default:
				return strings.Join(all, " ")
			}
		}
	}
}

const (
	channelFeed     = "https://github.com/me/app/releases/latest/download/update-windows-amd64.json"
	channelRelease  = "/me/app/releases/latest/download/update-windows-amd64.json"
	channelPreviews = "/me/app/releases/download/preview/update-windows-amd64.json"
)

// With a prerelease tag, a check takes the higher of the release and the
// prerelease, never asking the GitHub API, and one without prereleases
// never asks for the prerelease. Only a check for any version goes back.
func TestUpdaterPrereleaseTag(t *testing.T) {
	previews := checkOptions{pre: true, tag: "preview"}
	for _, tc := range []struct {
		name, release, preview, current string
		opts                            checkOptions
		want                            string
		older, fails                    bool
	}{
		{"takes the preview", "1.4.2", "1.5.0-preview.3", "1.4.2", previews, "1.5.0-preview.3", false, false},
		{"next preview", "1.4.2", "1.5.0-preview.10", "1.5.0-preview.9", previews, "1.5.0-preview.10", false, false},
		{"the release after it", "1.5.0", "1.5.0-preview.10", "1.5.0-preview.10", previews, "1.5.0", false, false},
		{"a fix of the release before", "1.4.3", "1.5.0-preview.3", "1.5.0-preview.3", previews, "", false, false},
		{"no preview yet", "1.4.2", "", "1.4.1", previews, "1.4.2", false, false},
		{"no preview to reach", "1.4.2", "broken", "1.4.1", previews, "", false, true},
		{"no release to reach", "broken", "1.5.0-preview.3", "1.4.1", previews, "", false, true},
		{"releases only", "1.4.2", "1.5.0-preview.3", "1.4.1", checkOptions{tag: "preview"}, "1.4.2", false, false},
		{"not back by itself", "1.4.2", "1.5.0-preview.3", "1.5.0-preview.3", checkOptions{tag: "preview"}, "", false, false},
		{"back to the release", "1.4.2", "1.5.0-preview.3", "1.5.0-preview.3", checkOptions{tag: "preview", older: true}, "1.4.2", true, false},
		{"the release running", "1.4.2", "1.5.0-preview.3", "1.4.2", checkOptions{tag: "preview", older: true}, "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			versions := map[string]string{channelRelease: tc.release}
			if tc.preview != "" {
				versions[channelPreviews] = tc.preview
			}
			asked := channelServer(t, versions)
			up, err := checkUpdate(context.Background(), channelFeed, "key", tc.current, tc.opts)
			if (err != nil) != tc.fails {
				t.Fatalf("err %v", err)
			}
			got, older := "", false
			if up != nil {
				got, older = up.Version, up.Older
			}
			if got != tc.want || older != tc.older {
				t.Errorf("found %q older %v, want %q older %v", got, older, tc.want, tc.older)
			}
			all := asked()
			if strings.Contains(all, "api.github.com") || !tc.opts.pre && strings.Contains(all, "/preview/") {
				t.Errorf("asked %s", all)
			}
		})
	}
}

// Mirrors carry the manifest of the prerelease as they do the release's.
func TestUpdaterPrereleaseTagMirror(t *testing.T) {
	asked := channelServer(t, map[string]string{
		"/https://github.com" + channelRelease:  "1.4.2",
		"/https://github.com" + channelPreviews: "1.5.0-preview.3",
	})
	Updater.SetMirrors("https://mirror.example.com/")
	Updater.SetMirrorsOnly(true)
	defer func() { Updater.SetMirrors(); Updater.SetMirrorsOnly(false) }()
	up, err := checkUpdate(context.Background(), channelFeed, "key", "1.4.2", checkOptions{pre: true, tag: "preview"})
	if err != nil || up == nil || up.Version != "1.5.0-preview.3" {
		t.Fatalf("%+v, %v", up, err)
	}
	for _, u := range strings.Fields(asked()) {
		if !strings.HasPrefix(u, "mirror.example.com/") {
			t.Errorf("asked %s", u)
		}
	}
}

// With a variant set, a check reads its manifest where there is one, and
// the feed's own only where there is none: not where the variant's could
// not be read, which would offer the version for other systems.
func TestUpdaterFeedVariant(t *testing.T) {
	variant := func(path string) string { return strings.TrimSuffix(path, ".json") + "-gtk4.json" }
	for _, tc := range []struct {
		name     string
		versions map[string]string
		opts     checkOptions
		want     string
		fails    bool
	}{
		{"the variant's", map[string]string{channelRelease: "1.5.2", variant(channelRelease): "1.6.0"}, checkOptions{}, "1.6.0", false},
		{"none yet", map[string]string{channelRelease: "1.5.2"}, checkOptions{}, "1.5.2", false},
		{"not to reach", map[string]string{channelRelease: "1.5.2", variant(channelRelease): "broken"}, checkOptions{}, "", true},
		{"the preview's", map[string]string{
			channelRelease: "1.5.2", channelPreviews: "1.5.5-preview.4", variant(channelPreviews): "1.6.0-preview.1",
		}, checkOptions{pre: true, tag: "preview"}, "1.6.0-preview.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			channelServer(t, tc.versions)
			Updater.SetFeedVariant("-gtk4")
			defer Updater.SetFeedVariant("")
			up, err := checkUpdate(context.Background(), channelFeed, "key", "1.5.1", tc.opts)
			if (err != nil) != tc.fails {
				t.Fatalf("err %v", err)
			}
			got := ""
			if up != nil {
				got = up.Version
			}
			if got != tc.want {
				t.Errorf("found %q, want %q", got, tc.want)
			}
		})
	}
}

// Where GitHub cannot be reached, a mirror tells that the variant has no
// manifest yet, and the feed's own is read.
func TestUpdaterFeedVariantMirror(t *testing.T) {
	const mirror = "/https://github.com"
	channelServer(t, map[string]string{
		channelRelease: "broken", strings.TrimSuffix(channelRelease, ".json") + "-gtk4.json": "broken",
		mirror + channelRelease: "1.5.2",
	})
	Updater.SetMirrors("https://mirror.example.com/")
	Updater.SetFeedVariant("-gtk4")
	defer func() { Updater.SetMirrors(); Updater.SetFeedVariant("") }()
	up, err := checkUpdate(context.Background(), channelFeed, "key", "1.5.1", checkOptions{})
	if err != nil || up == nil || up.Version != "1.5.2" {
		t.Fatalf("%+v, %v", up, err)
	}
}
