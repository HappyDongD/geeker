package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

// Geeker is built from magpie, and magpie's releases are magpie: its feed
// at usemagpie.ai, its GitHub fallback (yetone/magpie-releases) and its
// GitHub-only source all describe magpie's builds. Taken as an update,
// any of them would put magpie, under its own name and logo, in place of
// Geeker. So Geeker asks none of them.
const geekerOrigin = "https://file.geeknow.ai"
const geekerPublicKey = "av7PYx5DAlYfOTvlmH736kw4jJHprWVy+sjEuGGWdws="

var GeekerFeed = geekerOrigin + "/latest.json"

func geekerRelease(body io.Reader, key string) (*Release, error) {
	var envelope struct {
		Payload   []byte `json:"payload"`
		Signature []byte `json:"signature"`
	}
	data, err := io.ReadAll(io.LimitReader(body, 65537))
	if err != nil || len(data) > 65536 || json.Unmarshal(data, &envelope) != nil {
		return nil, errors.New("invalid Geeker update manifest")
	}
	public, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, envelope.Payload, envelope.Signature) {
		return nil, errors.New("invalid Geeker update signature")
	}
	var release Release
	if json.Unmarshal(envelope.Payload, &release) != nil || !Released(release.Version) {
		return nil, errors.New("invalid Geeker release")
	}
	assets := make(map[string]Asset)
	for _, name := range []string{"macos-arm64.zip", "macos-amd64.zip", "windows-amd64.exe", "windows-arm64.exe", "linux-amd64"} {
		asset := release.Assets["Geeker-"+name]
		digest, err := hex.DecodeString(asset.SHA256)
		if err != nil || len(digest) != 32 || asset.Size <= 0 || !strings.HasPrefix(asset.URL, geekerOrigin+"/releases/v"+release.Version+"/") || !strings.HasSuffix(asset.URL, "/Geeker-"+name) {
			return nil, errors.New("invalid Geeker asset: " + name)
		}
		assets["magpie-"+strings.Replace(name, "macos-", "darwin-", 1)] = asset
	}
	release.Assets = assets
	return &release, nil
}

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
