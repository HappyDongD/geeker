package newapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is what the package asks sites with: no redirect is followed, so
// an access token never reaches another host, and nothing waits past
// Timeout.
var Client = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// now is the clock, a variable for tests.
var now = time.Now

// envelope is how every dashboard answer comes: success, a message, the
// data, and on a refused sign-in a code.
type envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

// Error is a site's refusal, in its own words.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return fmt.Sprintf("the site answered %d", e.Status)
}

// ErrSignedOut is a site with no access token, or one the site refused:
// it needs signing in again.
var ErrSignedOut = errors.New("signed out of this site: sign in again")

// call asks root at path with method and body (JSON when not nil), with
// the bearer token given, and reads its envelope.
func call(ctx context.Context, root, method, path string, body any, bearer string) (envelope, error) {
	var env envelope
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return env, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, root+path, rd)
	if err != nil {
		return env, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := Client.Do(req)
	if err != nil {
		return env, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return env, err
	}
	if err := json.Unmarshal(b, &env); err != nil {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return env, &Error{Status: resp.StatusCode, Message: "the site redirected to " + resp.Header.Get("Location") + "; check its address"}
		}
		snippet := strings.TrimSpace(string(b))
		if len(snippet) > 160 {
			snippet = snippet[:160] + "…"
		}
		return env, &Error{Status: resp.StatusCode, Message: fmt.Sprintf("the site answered %d, not New API's JSON: %s", resp.StatusCode, snippet)}
	}
	if resp.StatusCode >= 400 || !env.Success {
		return env, &Error{Status: resp.StatusCode, Code: env.Code, Message: env.Message}
	}
	return env, nil
}

// Status is what a site says of itself, before any sign-in.
type Status struct {
	SystemName                 string  `json:"system_name"`
	Logo                       string  `json:"logo"`
	ServerAddress              string  `json:"server_address"`
	QuotaPerUnit               float64 `json:"quota_per_unit"`
	DisplayInCurrency          bool    `json:"display_in_currency"`
	QuotaDisplayType           string  `json:"quota_display_type"`
	CustomCurrencySymbol       string  `json:"custom_currency_symbol"`
	CustomCurrencyExchangeRate float64 `json:"custom_currency_exchange_rate"`
	USDExchangeRate            float64 `json:"usd_exchange_rate"`
	Version                    string  `json:"version"`
}

// GetStatus asks a site at root what it is.
func GetStatus(ctx context.Context, root string) (Status, error) {
	var st Status
	env, err := call(ctx, root, http.MethodGet, "/api/status", nil, "")
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(env.Data, &st)
	return st, err
}

// User is the account signed in.
type User struct {
	ID           int    `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	Email        string `json:"email"`
	Group        string `json:"group"`
	Role         int    `json:"role"`
	Quota        int64  `json:"quota"`
	UsedQuota    int64  `json:"used_quota"`
	RequestCount int64  `json:"request_count"`
}

// LoginToken signs in to site id with a system access token (nap_…),
// checked by asking who it belongs to.
func LoginToken(ctx context.Context, id, token string) error {
	s, err := Find(id)
	if err != nil {
		return err
	}
	token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(token), "Bearer "))
	if token == "" {
		return errors.New("paste the access token")
	}
	env, err := call(ctx, s.URL, http.MethodGet, "/api/user/self", nil, token)
	if err != nil {
		return err
	}
	var u User
	if err := json.Unmarshal(env.Data, &u); err != nil {
		return err
	}
	if _, err = update(s.ID, func(x *Site) {
		x.PAT, x.TokenName = token, ""
		x.UserID, x.Username = u.ID, u.Username
	}); err != nil {
		return err
	}
	return KeepOnly(s.ID)
}

// Logout forgets the site and its access token here, and the window asks
// for a sign-in again. The token itself stays on the site, where the user
// revokes it under Access tokens; providers made of its API tokens stay.
func Logout(id string) error { return Remove(id) }

// Do asks signed-in site id at path with its access token, and decodes the
// data into out (when not nil). A token the site refuses signs the site
// out, so the window asks for a sign-in again.
func Do(ctx context.Context, id, method, path string, body, out any) error {
	s, err := Find(id)
	if err != nil {
		return err
	}
	if s.PAT == "" {
		return ErrSignedOut
	}
	env, err := call(ctx, s.URL, method, path, body, s.PAT)
	var e *Error
	if err != nil && errors.As(err, &e) && e.Status == http.StatusUnauthorized {
		_, _ = update(id, func(x *Site) { x.PAT = "" })
		return fmt.Errorf("%w (%v)", ErrSignedOut, err)
	}
	if err != nil {
		return err
	}
	if out == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}
