package newapi

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// fakeSite is a New API site with the desktop sign-in (controller/
// desktop_oauth.go): its authorize page, signed in and approved, sends the
// browser back with a code; the code and the PKCE verifier trade for an
// access token, which the token routes take.
type fakeSite struct {
	mu       sync.Mutex
	deny     bool
	codes    map[string]url.Values // code -> the authorize request
	pat      string
	tokens   []Token
	keys     map[int]string
	trades   int
	selfAsks int
}

func newFakeSite(t *testing.T) (*fakeSite, *httptest.Server) {
	f := &fakeSite{codes: map[string]url.Values{}, keys: map[int]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func reply(w http.ResponseWriter, status int, ok bool, msg string, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": ok, "message": msg, "data": data})
}

func (f *fakeSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	authed := func() bool {
		if f.pat == "" || r.Header.Get("Authorization") != "Bearer "+f.pat {
			reply(w, 401, false, "access token invalid", nil)
			return false
		}
		return true
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch r.Method + " " + r.URL.Path {
	case "GET /logo.png", "GET /brand.png":
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(append([]byte("\x89PNG\r\n\x1a\n"), []byte(r.URL.Path)...))
		return
	case "GET /api/status":
		reply(w, 200, true, "", map[string]any{"system_name": "Fake Relay", "quota_per_unit": 500000})
	case "GET " + authorizePath:
		q := r.URL.Query()
		cb, _ := url.Parse(q.Get("redirect_uri"))
		v := url.Values{"state": {q.Get("state")}}
		if f.deny {
			v.Set("error", "access_denied")
		} else {
			code := fmt.Sprintf("code-%d", len(f.codes)+1)
			f.codes[code] = q
			v.Set("code", code)
		}
		cb.RawQuery = v.Encode()
		http.Redirect(w, r, cb.String(), http.StatusFound)
	case "POST " + tokenPath:
		q, ok := f.codes[fmt.Sprint(body["code"])]
		delete(f.codes, fmt.Sprint(body["code"]))
		sum := sha256.Sum256([]byte(fmt.Sprint(body["code_verifier"])))
		if !ok || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || q.Get("redirect_uri") != body["redirect_uri"] || body["client_id"] != ClientID {
			reply(w, 400, false, "invalid or expired code", nil)
			return
		}
		f.trades++
		f.pat = fmt.Sprintf("nap_%d", f.trades)
		reply(w, 200, true, "", map[string]any{"access_token": f.pat, "token_name": "Desktop · " + q.Get("device"), "user_id": 7, "username": "dong", "name": "Fake Relay"})
	case "GET /api/user/self":
		f.selfAsks++
		if authed() {
			reply(w, 200, true, "", map[string]any{"id": 7, "username": "dong", "quota": 1000000, "used_quota": 250000, "request_count": 12})
		}
	case "GET /api/token/", "GET /api/token/search":
		if authed() {
			items := []Token{}
			for _, tk := range f.tokens {
				if kw := r.URL.Query().Get("keyword"); kw == "" || strings.Contains(tk.Name, kw) {
					items = append(items, tk)
				}
			}
			reply(w, 200, true, "", map[string]any{"page": 1, "page_size": 50, "total": len(items), "items": items})
		}
	case "POST /api/token/":
		if authed() {
			id := len(f.tokens) + 1
			f.keys[id] = fmt.Sprintf("abcdefgh%040d", id)
			f.tokens = append(f.tokens, Token{ID: id, Name: fmt.Sprint(body["name"]), Key: "abcd**********" + fmt.Sprintf("%04d", id), Status: 1, ExpiredTime: -1, UnlimitedQuota: true})
			reply(w, 200, true, "", nil)
		}
	default:
		var id int
		if _, err := fmt.Sscanf(r.URL.Path, "/api/token/%d/key", &id); err == nil && r.Method == "POST" {
			if authed() {
				reply(w, 200, true, "", map[string]any{"key": f.keys[id]})
			}
			return
		}
		if authed() {
			reply(w, 200, true, "", nil)
		}
	}
}

func reset(t *testing.T) {
	t.Helper()
	_ = os.Remove(Path())
	t.Cleanup(func() { _ = os.Remove(Path()) })
}

// browse opens the authorize page as the browser would, following the
// site back to magpie's loopback address, and answers the page shown.
func browse(t *testing.T, page string) string {
	t.Helper()
	resp, err := http.Get(page)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func waitDone(t *testing.T, id string) Authorization {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		a, err := AuthorizeStatus(id)
		if err != nil {
			t.Fatal(err)
		}
		if a.State != "waiting" {
			return a
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the sign-in never finished")
	return Authorization{}
}

// Approved on the site, the browser comes back to magpie with a code, the
// code and verifier trade for an access token, and the site is saved
// signed in; its tokens are then managed with that token.
func TestAuthorizeSignsIn(t *testing.T) {
	reset(t)
	f, srv := newFakeSite(t)
	ctx := context.Background()
	a, err := StartAuthorize(ctx, srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.URL, srv.URL+authorizePath+"?") || a.State != "waiting" {
		t.Fatalf("start %+v", a)
	}
	u, _ := url.Parse(a.URL)
	if q := u.Query(); q.Get("client_id") != ClientID || q.Get("code_challenge_method") != "S256" || !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
		t.Fatalf("authorize query %v", q)
	}
	if page := browse(t, a.URL); !strings.Contains(page, "授权成功") {
		t.Fatalf("callback page: %s", page)
	}
	done := waitDone(t, a.ID)
	if done.State != "done" || done.Site == nil || !done.Site.SignedIn || done.Site.Name != "Fake Relay" || done.Site.Username != "dong" {
		t.Fatalf("done %+v", done)
	}
	s, err := Find(done.Site.ID)
	if err != nil || s.PAT != f.pat || s.TokenName == "" {
		t.Fatalf("saved %+v %v", s, err)
	}
	if fi, err := os.Stat(Path()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("sites.json mode: %v %v", fi, err)
	}
	if strings.Contains(fmt.Sprint(s.Public()), s.PAT) {
		t.Fatal("the public site carries the access token")
	}
	made, err := CreateToken(ctx, s.ID, TokenInput{Name: "claude"})
	if err != nil || made.ID != 1 {
		t.Fatalf("create: %+v %v", made, err)
	}
	if key, err := RevealKey(ctx, s.ID, made.ID); err != nil || key != "sk-"+f.keys[1] {
		t.Fatalf("key %q %v", key, err)
	}
	if o, err := GetOverview(ctx, s.ID, 7); err != nil || o.User.Quota != 1000000 || o.Tokens != 1 || len(o.Days) != 7 || o.Models == nil {
		t.Fatalf("overview %+v %v", o, err)
	}
}

// A sign-in turned down on the site fails, and saves nothing.
func TestAuthorizeDenied(t *testing.T) {
	reset(t)
	f, srv := newFakeSite(t)
	f.deny = true
	a, err := StartAuthorize(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if page := browse(t, a.URL); !strings.Contains(page, "登录没有完成") {
		t.Fatalf("callback page: %s", page)
	}
	if done := waitDone(t, a.ID); done.State != "failed" || !strings.Contains(done.Error, "turned the sign-in down") {
		t.Fatalf("denied %+v", done)
	}
	if sites, _, _ := List(); len(sites) != 0 {
		t.Fatalf("saved %+v", sites)
	}
}

// A callback whose state isn't the sign-in's is turned away; the sign-in
// keeps waiting for its own, and a cancel ends it.
func TestAuthorizeWrongState(t *testing.T) {
	reset(t)
	_, srv := newFakeSite(t)
	a, err := StartAuthorize(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(a.URL)
	cb, _ := url.Parse(u.Query().Get("redirect_uri"))
	cb.RawQuery = url.Values{"state": {"forged"}, "code": {"code-1"}}.Encode()
	if page := browse(t, cb.String()); !strings.Contains(page, "不是本客户端发起的") {
		t.Fatalf("forged callback page: %s", page)
	}
	if now, _ := AuthorizeStatus(a.ID); now.State != "waiting" {
		t.Fatalf("after a forged callback: %+v", now)
	}
	CancelAuthorize(a.ID)
	if _, err := AuthorizeStatus(a.ID); err == nil {
		t.Fatal("a canceled sign-in is still there")
	}
}

// A system access token signs in once the site says whose it is; one the
// site refuses later signs the site out.
func TestAccessTokenSignInAndRefusal(t *testing.T) {
	reset(t)
	f, srv := newFakeSite(t)
	ctx := context.Background()
	s, err := Add("", srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := LoginToken(ctx, s.ID, "nap_wrong"); err == nil {
		t.Fatal("a wrong token signed in")
	}
	f.mu.Lock()
	f.pat = "nap_pasted"
	f.mu.Unlock()
	if err := LoginToken(ctx, s.ID, " Bearer nap_pasted "); err != nil {
		t.Fatal(err)
	}
	if got, _ := Find(s.ID); !got.SignedIn() || got.Username != "dong" {
		t.Fatalf("saved %+v", got)
	}
	// one site at a time: signing in to another replaced any before
	if sites, _, _ := List(); len(sites) != 1 {
		t.Fatalf("sites %+v", sites)
	}
	f.mu.Lock()
	f.pat = "nap_revoked-on-the-site"
	f.mu.Unlock()
	var u User
	if err := Do(ctx, s.ID, http.MethodGet, "/api/user/self", nil, &u); err == nil || !strings.Contains(err.Error(), "sign in again") {
		t.Fatalf("want signed out, got %v", err)
	}
	if got, _ := Find(s.ID); got.SignedIn() {
		t.Fatalf("still signed in: %+v", got)
	}
}

// Signed in to one site, signing in to another replaces it; signing out
// leaves none, so the window asks again.
func TestOneSiteAtATime(t *testing.T) {
	reset(t)
	_, a := newFakeSite(t)
	_, b := newFakeSite(t)
	ctx := context.Background()
	for _, srv := range []*httptest.Server{a, b} {
		x, err := StartAuthorize(ctx, srv.URL, "")
		if err != nil {
			t.Fatal(err)
		}
		browse(t, x.URL)
		if done := waitDone(t, x.ID); done.State != "done" {
			t.Fatalf("%s: %+v", srv.URL, done)
		}
	}
	sites, current, _ := List()
	if len(sites) != 1 || sites[0].URL != b.URL || current != sites[0].ID {
		t.Fatalf("after the second sign-in: %+v current %q", sites, current)
	}
	if err := Logout(sites[0].ID); err != nil {
		t.Fatal(err)
	}
	if sites, _, _ := List(); len(sites) != 0 {
		t.Fatalf("after signing out: %+v", sites)
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"relay.example":                     "https://relay.example",
		"https://relay.example/console/":    "https://relay.example",
		"http://127.0.0.1:3000/?x=1":        "http://127.0.0.1:3000",
		" HTTPS://Relay.Example:8443/path ": "https://relay.example:8443",
		"relay。example／console":             "https://relay.example",
		"http：//localhost：3000":             "http://localhost:3000",
		"“relay.example ”":                  "https://relay.example",
	} {
		if got, err := NormalizeURL(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x", "https://user:pw@x"} {
		if _, err := NormalizeURL(bad); err == nil {
			t.Errorf("%q taken", bad)
		}
	}
}

// An address typed with no scheme is the site at whichever scheme it
// answers on: this computer's over http first (a local New API serves
// plain http, and https:// was refused as "server gave HTTP response to
// HTTPS client"), another host's over https first. A typed scheme is kept.
func TestResolveURLFindsTheScheme(t *testing.T) {
	_, plain := newFakeSite(t) // http only, on 127.0.0.1
	host := strings.TrimPrefix(plain.URL, "http://")
	ctx := context.Background()
	for _, typed := range []string{host, host + "/console", "localhost:" + strings.Split(host, ":")[1]} {
		root, st, err := ResolveURL(ctx, typed)
		if err != nil || !strings.HasPrefix(root, "http://") || st.SystemName != "Fake Relay" {
			t.Fatalf("%q: %q %+v %v", typed, root, st, err)
		}
	}
	if _, _, err := ResolveURL(ctx, "https://"+host); err == nil {
		t.Fatal("a typed https:// was asked over http")
	}
	// a host that answers only over https, typed bare
	tls := httptest.NewTLSServer(&fakeSite{codes: map[string]url.Values{}, keys: map[int]string{}})
	t.Cleanup(tls.Close)
	was := Client.Transport
	Client.Transport = tls.Client().Transport
	t.Cleanup(func() { Client.Transport = was })
	root, _, err := ResolveURL(ctx, strings.TrimPrefix(tls.URL, "https://"))
	if err != nil || !strings.HasPrefix(root, "https://") {
		t.Fatalf("https-only site: %q %v", root, err)
	}
	if !localHost("192.168.1.5:3000") || !localHost("[::1]:80") || !localHost("nas.local") || localHost("relay.example") {
		t.Fatal("localHost")
	}
}

// A channel's icon is the site's logo: the one its settings name (a path,
// an address or a data: URI), else its /logo.png.
func TestFetchLogo(t *testing.T) {
	_, srv := newFakeSite(t)
	ctx := context.Background()
	for _, c := range []struct{ logo, want string }{
		{"", "/logo.png"},
		{"/brand.png", "/brand.png"},
		{srv.URL + "/brand.png", "/brand.png"},
		{"/missing.png", "/logo.png"},
	} {
		b, from, err := FetchLogo(ctx, Site{URL: srv.URL, Logo: c.logo})
		if err != nil || !strings.HasSuffix(string(b), c.want) || !strings.HasSuffix(from, c.want) {
			t.Errorf("logo %q: %q from %q %v", c.logo, b, from, err)
		}
	}
	b, _, err := FetchLogo(ctx, Site{URL: srv.URL, Logo: "data:image/png;base64,iVBORw0KGgo="})
	if err != nil || string(b[:4]) != "\x89PNG" {
		t.Errorf("data URI: %q %v", b, err)
	}
}
