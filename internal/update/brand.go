package update

import (
	"errors"
	"os"
	"strings"
)

// Geeker is built from magpie, and magpie's releases are magpie: its feed
// at usemagpie.ai, its GitHub fallback (yetone/magpie-releases) and its
// GitHub-only source all describe magpie's builds. Taken as an update,
// any of them would put magpie, under its own name and logo, in place of
// Geeker. So Geeker asks none of them.
//
// GeekerFeed is where Geeker's own releases are described, in the same
// form as magpie's feed (Release: version, notes, and each file with its
// SHA-256): empty until Geeker publishes releases, so nothing is asked and
// nothing is updated. MAGPIE_UPDATE_FEED names a feed for a test, or for
// a build pointed at a feed before GeekerFeed is set.
var GeekerFeed = ""

// ErrNoUpdates is the answer while Geeker has no feed of its own: there is
// no newer version to know of, and the caller says so, not that a check
// failed.
var ErrNoUpdates = errors.New("Geeker has no update feed yet: install new versions by hand")

// ownFeed is the feed to ask: MAGPIE_UPDATE_FEED, else GeekerFeed; empty
// for none, which stops every check before it reaches magpie's.
func ownFeed() string {
	if f := os.Getenv("MAGPIE_UPDATE_FEED"); f != "" {
		return f
	}
	if feedForTest {
		return siteFeed
	}
	return GeekerFeed
}

// feedForTest has the package's tests take siteFeed, the feed each of them
// serves, for Geeker's own: they test how an update is found and checked
// once there is one.
var feedForTest bool

// geekerBundleID is the bundle id a Geeker app keeps from magpie
// (Info.plist), and geekerName the name it shows: an app downloaded as an
// update must name itself Geeker, so a magpie build, whatever feed handed
// it over, is never put in place of Geeker.
const geekerName = "Geeker"

// isGeekerPlist says the Info.plist bytes name the app Geeker.
func isGeekerPlist(b []byte) bool {
	s := string(b)
	for _, key := range []string{"CFBundleName", "CFBundleDisplayName"} {
		i := strings.Index(s, "<key>"+key+"</key>")
		if i < 0 {
			continue
		}
		rest := s[i+len("<key>"+key+"</key>"):]
		j := strings.Index(rest, "<string>")
		k := strings.Index(rest, "</string>")
		if j >= 0 && k > j && strings.TrimSpace(rest[j+len("<string>"):k]) == geekerName {
			return true
		}
	}
	return false
}
