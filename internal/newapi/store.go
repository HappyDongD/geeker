// Package newapi signs in to New API relay sites, the user's own account
// on each, and manages that account's API tokens: list, create, change,
// delete, reveal a key, and hand a key to magpie as a provider in the
// protocol the user picks.
//
// A site is signed in to with an access token (nap_…) and nothing else:
// one the site issues when the user approves magpie in the browser
// (authorize.go: OAuth's authorization code with PKCE, back to a loopback
// address), or a system access token the user pastes. The token carries
// the scopes it was given on the site; magpie never sees the password. It
// is kept in sites.json beside providers.json, readable by the user alone.
package newapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/steady"
)

// Site is one New API site the user has added, and their sign-in there.
type Site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// URL is the site's root, scheme and host with no trailing slash:
	// https://relay.example
	URL  string `json:"url"`
	Logo string `json:"logo,omitempty"`
	// the sign-in: the access token (nap_…) the site issued, by its
	// authorization or pasted by the user, and the name the site gave it
	PAT       string `json:"pat,omitempty"`
	TokenName string `json:"tokenName,omitempty"`
	// the account signed in, as the site last said
	UserID   int    `json:"userId,omitempty"`
	Username string `json:"username,omitempty"`
	// Providers are the magpie providers made of each token, by token id
	Providers map[string][]string `json:"providers,omitempty"`
}

// SignedIn says the site has a sign-in to use.
func (s Site) SignedIn() bool { return s.PAT != "" }

// Preset is a main site offered at sign-in before the user has added it.
type Preset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Presets are the main sites the sign-in sheet lists. A site the user
// types in is added beside them.
var Presets = []Preset{}

type file struct {
	Sites   []Site `json:"sites"`
	Current string `json:"current,omitempty"`
}

var mu sync.Mutex

// Path is where the sites and their sign-ins are kept.
func Path() string { return filepath.Join(appdir.Config(), "sites.json") }

func read() (file, error) {
	var f file
	b, err := lastgood.Read(Path(), lastgood.Into[file])
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return f, nil
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, err
	}
	return f, nil
}

func write(f file) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(Path()), 0o700); err != nil {
		return err
	}
	if err := lastgood.Keep(Path(), lastgood.Into[file], 0o600); err != nil {
		return err
	}
	return steady.WriteFile(Path(), b, 0o600)
}

// List answers the sites added and the one last used.
func List() ([]Site, string, error) {
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	return f.Sites, f.Current, err
}

// Find answers the site with that id.
func Find(id string) (Site, error) {
	sites, _, err := List()
	if err != nil {
		return Site{}, err
	}
	for _, s := range sites {
		if s.ID == id {
			return s, nil
		}
	}
	return Site{}, fmt.Errorf("no site %q", id)
}

// update changes the saved site with s's id through change, under the
// lock, and answers it as saved.
func update(id string, change func(*Site)) (Site, error) {
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	if err != nil {
		return Site{}, err
	}
	for i := range f.Sites {
		if f.Sites[i].ID == id {
			change(&f.Sites[i])
			return f.Sites[i], write(f)
		}
	}
	return Site{}, fmt.Errorf("no site %q", id)
}

// NormalizeURL makes a typed address a site root: https:// when no scheme
// is given, the path, query and trailing slash taken off.
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("enter the site's address")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", fmt.Errorf("%q isn't a site address, such as https://relay.example", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

// Add saves a site at rawURL, named name, and answers it. A site already
// added at that address is answered as it is, renamed when name is given.
func Add(name, rawURL, logo string) (Site, error) {
	root, err := NormalizeURL(rawURL)
	if err != nil {
		return Site{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	if err != nil {
		return Site{}, err
	}
	for i := range f.Sites {
		if f.Sites[i].URL == root {
			if name != "" {
				f.Sites[i].Name = name
			}
			if logo != "" {
				f.Sites[i].Logo = logo
			}
			return f.Sites[i], write(f)
		}
	}
	if name == "" {
		name = strings.TrimPrefix(strings.TrimPrefix(root, "https://"), "http://")
	}
	s := Site{ID: freeID(f.Sites, slug(root)), Name: name, URL: root, Logo: logo}
	f.Sites = append(f.Sites, s)
	return s, write(f)
}

// Remove forgets a site and its sign-in.
func Remove(id string) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	if err != nil {
		return err
	}
	out := f.Sites[:0]
	for _, s := range f.Sites {
		if s.ID != id {
			out = append(out, s)
		}
	}
	f.Sites = out
	if f.Current == id {
		f.Current = ""
	}
	return write(f)
}

// SetCurrent remembers the site shown last.
func SetCurrent(id string) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	if err != nil {
		return err
	}
	if f.Current == id {
		return nil
	}
	f.Current = id
	return write(f)
}

// slug is a site's id made of its host: relay-example-com.
func slug(root string) string {
	host := root
	if u, err := url.Parse(root); err == nil {
		host = u.Host
	}
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(host) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "site"
	}
	return s
}

func freeID(sites []Site, id string) string {
	taken := map[string]bool{}
	for _, s := range sites {
		taken[s.ID] = true
	}
	if !taken[id] {
		return id
	}
	for n := 2; ; n++ {
		if c := fmt.Sprintf("%s-%d", id, n); !taken[c] {
			return c
		}
	}
}

// Link records that provider was made of the site's token.
func Link(id string, token int, provider string) error {
	_, err := update(id, func(x *Site) {
		if x.Providers == nil {
			x.Providers = map[string][]string{}
		}
		k := fmt.Sprint(token)
		for _, p := range x.Providers[k] {
			if p == provider {
				return
			}
		}
		x.Providers[k] = append(x.Providers[k], provider)
	})
	return err
}

// KeepOnly makes site id the one site: magpie is signed in to a single site
// at a time, and signing in to another replaces it.
func KeepOnly(id string) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := read()
	if err != nil {
		return err
	}
	out := f.Sites[:0]
	for _, s := range f.Sites {
		if s.ID == id {
			out = append(out, s)
		}
	}
	f.Sites, f.Current = out, id
	return write(f)
}
