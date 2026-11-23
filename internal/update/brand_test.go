package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// With no feed of Geeker's own, a check asks nobody: not magpie's feed,
// nor its GitHub fallback, nor GitHub alone, each of which would hand over
// magpie's build to put in place of Geeker.
func TestNoGeekerFeedAsksNobody(t *testing.T) {
	t.Setenv("MAGPIE_UPDATE_FEED", "")
	was, wasTest := GeekerFeed, feedForTest
	GeekerFeed, feedForTest = "", false
	t.Cleanup(func() { GeekerFeed, feedForTest = was, wasTest })
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`{"version":"9.9.9","assets":{}}`))
	}))
	t.Cleanup(srv.Close)
	oldFeed, oldWeb, oldAPI := siteFeed, githubWeb, githubAPI
	siteFeed, githubWeb, githubAPI = srv.URL+"/api/latest", srv.URL, srv.URL
	t.Cleanup(func() { siteFeed, githubWeb, githubAPI = oldFeed, oldWeb, oldAPI })
	ctx := context.Background()
	for name, f := range map[string]func() (*Release, error){
		"LatestIn":     func() (*Release, error) { return LatestIn(ctx, "") },
		"LatestEvery":  func() (*Release, error) { return LatestEvery(ctx, "") },
		"LatestStable": func() (*Release, error) { return LatestStable(ctx) },
	} {
		if rel, err := f(); !errors.Is(err, ErrNoUpdates) || rel != nil {
			t.Errorf("%s: %+v %v, want ErrNoUpdates", name, rel, err)
		}
	}
	if n := asked.Load(); n != 0 {
		t.Fatalf("magpie's feed or GitHub was asked %d times", n)
	}
}

// A feed named for Geeker is asked.
func TestGeekerFeedIsAsked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"version":"9.9.9","assets":{}}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MAGPIE_UPDATE_FEED", srv.URL+"/geeker/latest")
	if Feed() != srv.URL+"/geeker/latest" {
		t.Fatalf("Feed() = %q", Feed())
	}
	if _, err := LatestIn(context.Background(), ""); errors.Is(err, ErrNoUpdates) {
		t.Fatal("a Geeker feed was not asked")
	}
}

// Only an app whose Info.plist names it Geeker is put in: magpie's own
// build is refused.
func TestIsGeekerPlist(t *testing.T) {
	geeker := `<dict><key>CFBundleName</key><string>Geeker</string><key>CFBundleIdentifier</key><string>com.yetone.magpie</string></dict>`
	magpie := `<dict><key>CFBundleName</key><string>magpie</string><key>CFBundleDisplayName</key><string>magpie</string></dict>`
	display := "<dict>\n\t<key>CFBundleDisplayName</key>\n\t<string> Geeker </string>\n</dict>"
	if !isGeekerPlist([]byte(geeker)) || !isGeekerPlist([]byte(display)) {
		t.Fatal("Geeker's plist refused")
	}
	if isGeekerPlist([]byte(magpie)) || isGeekerPlist(nil) {
		t.Fatal("magpie's plist taken for Geeker's")
	}
}
