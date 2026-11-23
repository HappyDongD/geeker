package newapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// The site's side of the sign-in (new-api controller/desktop_oauth.go, a
// desktop client's, which names no app):
// magpie opens the site's authorize page in the browser; the user signs
// in there if they aren't, and approves; the site sends the browser back
// to a loopback address magpie listens on, with a code; magpie trades the
// code, with the PKCE verifier only it holds, for an access token that
// may read the profile and usage and manage API tokens.
const (
	ClientID      = "desktop-client"
	authorizePath = "/api/oauth/desktop/authorize"
	tokenPath     = "/api/oauth/desktop/token"
	authScope     = "account:manage"
)

// AuthorizeWait is how long a sign-in waits for the browser to come back.
var AuthorizeWait = 10 * time.Minute

// Authorization is a sign-in under way, as the window sees it.
type Authorization struct {
	ID    string      `json:"id"`
	URL   string      `json:"url"`   // the site's authorize page, to open in the browser
	State string      `json:"state"` // "waiting", "done", "failed" or "canceled"
	Error string      `json:"error,omitempty"`
	Site  *PublicSite `json:"site,omitempty"`
}

type pending struct {
	mu     sync.Mutex
	a      Authorization
	cancel context.CancelFunc
}

var (
	pendingMu sync.Mutex
	pendings  = map[string]*pending{}
)

func randomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// deviceName is this computer's name, which the site names the access
// token after: one per computer, so signing in again on it replaces only
// its own.
func deviceName() string {
	h, _ := os.Hostname()
	h = strings.TrimSuffix(strings.TrimSpace(h), ".local")
	return h
}

// StartAuthorize begins a sign-in to the site at rawURL: it listens on a
// loopback port for the browser to come back, and answers the page to
// open. The site is added (by its address) when the sign-in finishes.
func StartAuthorize(ctx context.Context, rawURL, name string) (Authorization, error) {
	root, err := NormalizeURL(rawURL)
	if err != nil {
		return Authorization{}, err
	}
	st, err := GetStatus(ctx, root)
	if err != nil {
		return Authorization{}, fmt.Errorf("%s doesn't answer as a New API site: %w", root, err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Authorization{}, err
	}
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port)
	verifier, state := randomString(48), randomString(24)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id":             {ClientID},
		"redirect_uri":          {redirect},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"scope":                 {authScope},
	}
	if d := deviceName(); d != "" {
		q.Set("device", d)
	}
	wait, cancel := context.WithTimeout(context.Background(), AuthorizeWait)
	p := &pending{a: Authorization{ID: randomString(12), URL: root + authorizePath + "?" + q.Encode(), State: "waiting"}, cancel: cancel}
	pendingMu.Lock()
	pendings[p.a.ID] = p
	pendingMu.Unlock()

	if name == "" {
		name = st.SystemName
	}
	codes := make(chan url.Values, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(rw, r)
			return
		}
		v := r.URL.Query()
		if v.Get("state") != state {
			callbackPage(rw, false, "这个登录链接不是本客户端发起的，请回到客户端重新登录。")
			return
		}
		select {
		case codes <- v:
		default:
		}
		// the page waits for the trade, so it can say how it went
		for range 100 {
			p.mu.Lock()
			s := p.a.State
			p.mu.Unlock()
			if s != "waiting" {
				if s == "done" {
					callbackPage(rw, true, "")
				} else {
					// the reason is said in magpie's window, in the reader's language
					callbackPage(rw, false, "回到客户端查看原因，或重新登录。")
				}
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		callbackPage(rw, true, "")
	})}
	go func() { _ = srv.Serve(ln) }()
	go func() {
		defer cancel()
		// let the browser's page get its answer before the listener goes
		defer time.AfterFunc(15*time.Second, func() { _ = srv.Close() })
		var v url.Values
		select {
		case <-wait.Done():
			if errors.Is(wait.Err(), context.Canceled) {
				p.finish("canceled", "", nil)
			} else {
				p.finish("failed", "The site didn't come back in time. Start the sign-in again.", nil)
			}
			_ = srv.Close()
			return
		case v = <-codes:
		}
		if e := v.Get("error"); e != "" {
			why := v.Get("error_description")
			if e == "access_denied" {
				why = "You turned the sign-in down on the site."
			}
			p.finish("failed", why, nil)
			return
		}
		site, err := exchange(wait, root, name, st.Logo, redirect, v.Get("code"), verifier)
		if err != nil {
			p.finish("failed", err.Error(), nil)
			return
		}
		pub := site.Public()
		p.finish("done", "", &pub)
	}()
	return p.a, nil
}

func (p *pending) finish(state, why string, site *PublicSite) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.a.State != "waiting" {
		return
	}
	p.a.State, p.a.Error, p.a.Site = state, why, site
}

// exchange trades the code for the site's access token, and saves the
// site signed in.
func exchange(ctx context.Context, root, name, logo, redirect, code, verifier string) (Site, error) {
	if code == "" {
		return Site{}, errors.New("the site came back with no code")
	}
	env, err := call(ctx, root, http.MethodPost, tokenPath, map[string]string{
		"grant_type": "authorization_code", "client_id": ClientID, "code": code,
		"code_verifier": verifier, "redirect_uri": redirect,
	}, "")
	if err != nil {
		var e *Error
		if errors.As(err, &e) && e.Status == http.StatusNotFound {
			return Site{}, errors.New("this site has no magpie sign-in yet: update its New API, or sign in with a system access token")
		}
		return Site{}, err
	}
	var out struct {
		AccessToken string `json:"access_token"`
		TokenName   string `json:"token_name"`
		UserID      int    `json:"user_id"`
		Username    string `json:"username"`
		Name        string `json:"name"`
		Logo        string `json:"logo"`
	}
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return Site{}, err
	}
	if out.AccessToken == "" {
		return Site{}, errors.New("the site gave no access token")
	}
	if out.Name != "" {
		name = out.Name
	}
	if out.Logo != "" {
		logo = out.Logo
	}
	s, err := Add(name, root, logo)
	if err != nil {
		return Site{}, err
	}
	s, err = update(s.ID, func(x *Site) {
		x.PAT, x.TokenName = out.AccessToken, out.TokenName
		x.UserID, x.Username = out.UserID, out.Username
	})
	if err == nil {
		err = KeepOnly(s.ID)
	}
	return s, err
}

// AuthorizeStatus answers how a sign-in under way stands.
func AuthorizeStatus(id string) (Authorization, error) {
	pendingMu.Lock()
	p := pendings[id]
	pendingMu.Unlock()
	if p == nil {
		return Authorization{}, errors.New("no such sign-in")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.a
	if a.State != "waiting" {
		pendingMu.Lock()
		delete(pendings, id)
		pendingMu.Unlock()
	}
	return a, nil
}

// CancelAuthorize stops waiting for a sign-in.
func CancelAuthorize(id string) {
	pendingMu.Lock()
	p := pendings[id]
	delete(pendings, id)
	pendingMu.Unlock()
	if p != nil {
		p.cancel()
	}
}

// callbackPage is what the browser shows once the site sends it back.
func callbackPage(rw http.ResponseWriter, ok bool, why string) {
	title, line := "授权成功", "可以关闭这个页面，回到客户端。"
	if !ok {
		title, line = "登录没有完成", why
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(rw, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f4f5;color:#18181b;font:15px/1.6 -apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei",sans-serif}
.card{background:#fff;border:1px solid #e4e4e7;border-radius:14px;padding:32px 36px;max-width:420px;text-align:center}
h1{font-size:20px;margin:0 0 8px}p{margin:0;color:#52525b}.mark{font-size:34px;margin-bottom:8px}
@media (prefers-color-scheme:dark){body{background:#18181b;color:#fafafa}.card{background:#27272a;border-color:#3f3f46}p{color:#a1a1aa}}</style></head>
<body><div class="card"><div class="mark">%s</div><h1>%s</h1><p>%s</p></div>%s</body></html>`,
		html.EscapeString(title), map[bool]string{true: "✓", false: "!"}[ok], html.EscapeString(title), html.EscapeString(line),
		map[bool]string{true: `<script>setTimeout(()=>window.close(),1500)</script>`, false: ""}[ok])
}
