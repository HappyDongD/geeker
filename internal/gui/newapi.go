package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/newapi"
	"github.com/yetone/magpie/internal/provider"
)

// newAPIRoutes are the Sites page's (the newapi plugin): the New API
// sites the user signs in to (by the site's authorization in the browser,
// or a system access token; never a password), each account's overview and API tokens, and
// a token made a provider in the protocols the user picks. Every call to
// a site goes from here, so the page never holds a site's sign-in.
func newAPIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/newapi", func(rw http.ResponseWriter, r *http.Request) {
		sites, current, err := newapi.List()
		if err != nil {
			fail(rw, err)
			return
		}
		out := make([]newapi.PublicSite, 0, len(sites))
		for _, s := range sites {
			out = append(out, s.Public())
		}
		presets := newapi.Presets
		if presets == nil {
			presets = []newapi.Preset{}
		}
		writeJSON(rw, map[string]any{"sites": out, "current": current, "presets": presets})
	})
	mux.HandleFunc("POST /api/newapi/{action}", func(rw http.ResponseWriter, r *http.Request) {
		var req newAPIRequest
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&req); err != nil {
			fail(rw, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := newAPIAction(ctx, r.PathValue("action"), req)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
}

type newAPIRequest struct {
	Site    string            `json:"site"`
	URL     string            `json:"url"`
	Name    string            `json:"name"`
	Token   string            `json:"token"`
	ID      int               `json:"id"`
	Status  int               `json:"status"`
	Page    int               `json:"page"`
	Size    int               `json:"size"`
	Keyword string            `json:"keyword"`
	Days    int               `json:"days"`
	Input   newapi.TokenInput `json:"input"`
	Formats []string          `json:"formats"`
	Log     newapi.LogQuery   `json:"log"`
}

// newAPIFormats are the protocols a token can be made a provider in, and
// the address each is asked at under the site's root.
var newAPIFormats = map[string]string{
	"chat":      "/v1",
	"responses": "/v1",
	"anthropic": "",
	"gemini":    "/v1beta",
}

func newAPIAction(ctx context.Context, action string, req newAPIRequest) (any, error) {
	site := func() (string, error) {
		if req.Site != "" {
			return req.Site, nil
		}
		if req.URL == "" {
			return "", errors.New("which site?")
		}
		// a site picked or typed at sign-in is added as it is signed in to,
		// at the scheme it answers on when none was typed
		root, st, err := newapi.ResolveURL(ctx, req.URL)
		if err != nil {
			return "", err
		}
		name, logo := strings.TrimSpace(req.Name), st.Logo
		if name == "" {
			name = st.SystemName
		}
		s, err := newapi.Add(name, root, logo)
		return s.ID, err
	}
	switch action {
	case "probe":
		root, st, err := newapi.ResolveURL(ctx, req.URL)
		if err != nil {
			return nil, err
		}
		return map[string]any{"url": root, "status": st}, nil
	case "add":
		id, err := site()
		if err != nil {
			return nil, err
		}
		s, err := newapi.Find(id)
		return s.Public(), err
	case "remove":
		return newAPIOK(), newapi.Remove(req.Site)
	case "current":
		return newAPIOK(), newapi.SetCurrent(req.Site)
	case "authorize":
		// the site's authorize page, to open in the browser; the sign-in
		// finishes when the site sends the browser back (authorize-status)
		return newapi.StartAuthorize(ctx, req.URL, strings.TrimSpace(req.Name))
	case "authorize-status":
		return newapi.AuthorizeStatus(req.Token)
	case "authorize-cancel":
		newapi.CancelAuthorize(req.Token)
		return newAPIOK(), nil
	case "token-login":
		id, err := site()
		if err != nil {
			return nil, err
		}
		return signedIn(id, newapi.LoginToken(ctx, id, req.Token))
	case "logout":
		return newAPIOK(), newapi.Logout(req.Site)
	case "overview":
		return newapi.GetOverview(ctx, req.Site, req.Days)
	case "tokens":
		page, err := newapi.Tokens(ctx, req.Site, req.Page, req.Size, req.Keyword)
		if err != nil {
			return nil, err
		}
		return map[string]any{"page": page, "providers": linkedProviders(req.Site)}, nil
	case "token-create":
		return newapi.CreateToken(ctx, req.Site, req.Input)
	case "token-update":
		return newapi.UpdateToken(ctx, req.Site, req.Input)
	case "token-status":
		return newAPIOK(), newapi.SetTokenStatus(ctx, req.Site, req.ID, req.Status)
	case "token-delete":
		return newAPIOK(), newapi.DeleteToken(ctx, req.Site, req.ID)
	case "token-key":
		key, err := newapi.RevealKey(ctx, req.Site, req.ID)
		return map[string]string{"key": key}, err
	case "logs":
		return newapi.Logs(ctx, req.Site, req.Log)
	case "groups":
		return newapi.Groups(ctx, req.Site)
	case "models":
		return newapi.Models(ctx, req.Site)
	case "provider":
		return newAPIProvider(ctx, req)
	}
	return nil, fmt.Errorf("unknown action %q", action)
}

func newAPIOK() map[string]bool { return map[string]bool{"ok": true} }

// signedIn answers a sign-in: the site as signed in.
func signedIn(id string, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	_ = newapi.SetCurrent(id)
	s, err := newapi.Find(id)
	return map[string]any{"site": s.Public()}, err
}

// linkedProviders are the providers made of each of the site's tokens,
// those still there, by token id.
func linkedProviders(id string) map[string][]string {
	out := map[string][]string{}
	s, err := newapi.Find(id)
	if err != nil {
		return out
	}
	for tok, ids := range s.Providers {
		for _, p := range ids {
			if _, err := provider.Find(p); err == nil {
				out[tok] = append(out[tok], p)
			}
		}
	}
	return out
}

// newAPIProvider makes a token a provider: its whole key, at the site's
// address for each protocol picked, with the models the key is served.
func newAPIProvider(ctx context.Context, req newAPIRequest) (any, error) {
	s, err := newapi.Find(req.Site)
	if err != nil {
		return nil, err
	}
	var formats []string
	for _, f := range req.Formats {
		if _, ok := newAPIFormats[f]; ok && !slices.Contains(formats, f) {
			formats = append(formats, f)
		}
	}
	if len(formats) == 0 {
		return nil, errors.New("pick at least one protocol")
	}
	key, err := newapi.RevealKey(ctx, req.Site, req.ID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = s.Name
	}
	p := provider.Provider{Name: name, Key: key, BaseAPI: formats[0], Website: s.URL, KeysURL: s.URL + "/keys"}
	for _, f := range formats {
		u := s.URL + newAPIFormats[f]
		switch f {
		case "chat":
			p.Chat = u
		case "responses":
			p.Responses = u
		case "anthropic":
			p.Anthropic = u
		case "gemini":
			p.Gemini = u
		}
	}
	// the site's own logo as the provider's icon (its settings' Logo, else
	// its /logo.png); with none, the name's letters on a tile
	if b, from, err := newapi.FetchLogo(ctx, s); err == nil {
		if icon, err := provider.StoreIcon(b); err == nil {
			p.Icon, p.IconFrom = icon, from
		}
	}
	if p.Icon == "" {
		p.Icon, _, _ = provider.IconFromURL(ctx, "", name, s.URL)
	}
	// the models the key is served; none read leaves the list to the
	// provider's own model listing
	if models, err := newapi.KeyModels(ctx, s.URL, key); err == nil {
		p.Models = models
	}
	id, err := provider.Add(p)
	if err != nil {
		return nil, err
	}
	if err := newapi.Link(req.Site, req.ID, id); err != nil {
		return nil, err
	}
	return map[string]any{"provider": id, "models": len(p.Models)}, nil
}
