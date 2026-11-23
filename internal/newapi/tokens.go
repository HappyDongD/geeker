package newapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Token is one of the account's API tokens. Key comes masked; RevealKey
// answers it whole.
type Token struct {
	ID                 int             `json:"id"`
	Name               string          `json:"name"`
	Key                string          `json:"key"`
	Status             int             `json:"status"` // 1 on, 2 off, 3 expired, 4 used up
	CreatedTime        int64           `json:"created_time"`
	AccessedTime       int64           `json:"accessed_time"`
	ExpiredTime        int64           `json:"expired_time"` // -1 never
	RemainQuota        int64           `json:"remain_quota"`
	UnlimitedQuota     bool            `json:"unlimited_quota"`
	UsedQuota          int64           `json:"used_quota"`
	ModelLimitsEnabled bool            `json:"model_limits_enabled"`
	ModelLimits        string          `json:"model_limits"`
	AllowIPs           *string         `json:"allow_ips"`
	Group              string          `json:"group"`
	AutoGroups         json.RawMessage `json:"auto_groups,omitempty"`
	CrossGroupRetry    bool            `json:"cross_group_retry"`
}

// TokenPage is one page of the account's tokens.
type TokenPage struct {
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
	Total    int     `json:"total"`
	Items    []Token `json:"items"`
}

// Tokens lists a page of the account's tokens, those whose name has
// keyword in it when one is given.
func Tokens(ctx context.Context, id string, page, size int, keyword string) (TokenPage, error) {
	var out TokenPage
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	q := url.Values{"p": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(size)}}
	path := "/api/token/?"
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		path = "/api/token/search?"
		q.Set("keyword", keyword)
	}
	err := Do(ctx, id, http.MethodGet, path+q.Encode(), nil, &out)
	if out.Items == nil {
		out.Items = []Token{}
	}
	return out, err
}

// TokenInput is what the page sends to create or change a token: the
// fields the site's own form has.
type TokenInput struct {
	ID                 int      `json:"id,omitempty"`
	Name               string   `json:"name"`
	ExpiredTime        int64    `json:"expired_time"`
	RemainQuota        int64    `json:"remain_quota"`
	UnlimitedQuota     bool     `json:"unlimited_quota"`
	ModelLimitsEnabled bool     `json:"model_limits_enabled"`
	ModelLimits        string   `json:"model_limits"`
	AllowIPs           string   `json:"allow_ips"`
	Group              string   `json:"group"`
	AutoGroups         []string `json:"auto_groups,omitempty"`
	CrossGroupRetry    bool     `json:"cross_group_retry"`
}

// CreateToken makes a token, and answers it as listed: the site's create
// answers nothing of what it made.
func CreateToken(ctx context.Context, id string, in TokenInput) (Token, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Token{}, errors.New("give the token a name")
	}
	if in.ExpiredTime == 0 {
		in.ExpiredTime = -1
	}
	in.ID = 0
	if err := Do(ctx, id, http.MethodPost, "/api/token/", in, nil); err != nil {
		return Token{}, err
	}
	// the newest token of that name is the one just made
	page, err := Tokens(ctx, id, 1, 100, in.Name)
	if err != nil {
		return Token{}, err
	}
	var made Token
	for _, t := range page.Items {
		if t.Name == in.Name && t.ID > made.ID {
			made = t
		}
	}
	if made.ID == 0 {
		return Token{}, errors.New("the site made the token but doesn't list it yet: refresh the list")
	}
	return made, nil
}

// UpdateToken changes a token.
func UpdateToken(ctx context.Context, id string, in TokenInput) (Token, error) {
	var out Token
	if in.ID == 0 {
		return out, errors.New("which token?")
	}
	if in.ExpiredTime == 0 {
		in.ExpiredTime = -1
	}
	err := Do(ctx, id, http.MethodPut, "/api/token/", in, &out)
	return out, err
}

// SetTokenStatus turns a token on (1) or off (2).
func SetTokenStatus(ctx context.Context, id string, token, status int) error {
	return Do(ctx, id, http.MethodPut, "/api/token/?status_only=1", map[string]int{"id": token, "status": status}, nil)
}

// DeleteToken deletes a token.
func DeleteToken(ctx context.Context, id string, token int) error {
	return Do(ctx, id, http.MethodDelete, "/api/token/"+strconv.Itoa(token), nil, nil)
}

// RevealKey answers a token's whole key, sk- in front as clients send it.
func RevealKey(ctx context.Context, id string, token int) (string, error) {
	var out struct {
		Key string `json:"key"`
	}
	if err := Do(ctx, id, http.MethodPost, "/api/token/"+strconv.Itoa(token)+"/key", nil, &out); err != nil {
		return "", err
	}
	if out.Key == "" {
		return "", errors.New("the site gave no key")
	}
	if !strings.HasPrefix(out.Key, "sk-") {
		out.Key = "sk-" + out.Key
	}
	return out.Key, nil
}

// Group is one group a token can be made in.
type Group struct {
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Ratio any    `json:"ratio"`
}

// Groups lists the groups the account can make tokens in.
func Groups(ctx context.Context, id string) ([]Group, error) {
	var m map[string]struct {
		Ratio any    `json:"ratio"`
		Desc  string `json:"desc"`
	}
	if err := Do(ctx, id, http.MethodGet, "/api/user/self/groups", nil, &m); err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(m))
	for name, g := range m {
		out = append(out, Group{Name: name, Desc: g.Desc, Ratio: g.Ratio})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Models lists the models the account can use.
func Models(ctx context.Context, id string) ([]string, error) {
	var out []string
	err := Do(ctx, id, http.MethodGet, "/api/user/models", nil, &out)
	return out, err
}

// KeyModels lists the models a key is served, from the site's
// /v1/models: what its group and limits leave it.
func KeyModels(ctx context.Context, root, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the site's model list answered %d", resp.StatusCode)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list.Data))
	for _, m := range list.Data {
		if m.ID != "" {
			out = append(out, m.ID)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Day is one day's use of the account.
type Day struct {
	Day    string `json:"day"` // 2006-01-02, the computer's own zone
	Quota  int64  `json:"quota"`
	Tokens int64  `json:"tokens"`
	Count  int64  `json:"count"`
}

// ModelUse is a model's share of the account's use over the days.
type ModelUse struct {
	Model  string `json:"model"`
	Quota  int64  `json:"quota"`
	Tokens int64  `json:"tokens"`
	Count  int64  `json:"count"`
}

// Overview is the account at a glance: who, the balance and what was
// spent, today's pace, and the last days' use by day and by model.
type Overview struct {
	Site   PublicSite `json:"site"`
	Status Status     `json:"status"`
	User   User       `json:"user"`
	Today  Stat       `json:"today"`
	Days   []Day      `json:"days"`
	Models []ModelUse `json:"models"`
	Tokens int        `json:"tokens"`
	// what couldn't be read, by part: the rest is still shown
	Errors map[string]string `json:"errors,omitempty"`
}

// Stat is what the account spent in a span, and its pace now.
type Stat struct {
	Quota int64 `json:"quota"`
	RPM   int64 `json:"rpm"`
	TPM   int64 `json:"tpm"`
}

// GetOverview reads the account's overview over the last days (at most
// 30, the site's own bound).
func GetOverview(ctx context.Context, id string, days int) (Overview, error) {
	if days < 1 || days > 30 {
		days = 7
	}
	o := Overview{Days: []Day{}, Models: []ModelUse{}, Errors: map[string]string{}}
	if err := Do(ctx, id, http.MethodGet, "/api/user/self", nil, &o.User); err != nil {
		return o, err
	}
	s, err := Find(id)
	if err != nil {
		return o, err
	}
	o.Site = s.Public()
	if st, err := GetStatus(ctx, s.URL); err != nil {
		o.Errors["status"] = err.Error()
	} else {
		o.Status = st
	}
	t := now()
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	start := midnight.AddDate(0, 0, -(days - 1))
	q := url.Values{"type": {"0"}, "start_timestamp": {strconv.FormatInt(midnight.Unix(), 10)}, "end_timestamp": {strconv.FormatInt(t.Unix(), 10)}}
	if err := Do(ctx, id, http.MethodGet, "/api/log/self/stat?"+q.Encode(), nil, &o.Today); err != nil {
		o.Errors["today"] = err.Error()
	}
	var rows []struct {
		ModelName string `json:"model_name"`
		CreatedAt int64  `json:"created_at"`
		TokenUsed int64  `json:"token_used"`
		Count     int64  `json:"count"`
		Quota     int64  `json:"quota"`
	}
	q = url.Values{"start_timestamp": {strconv.FormatInt(start.Unix(), 10)}, "end_timestamp": {strconv.FormatInt(t.Unix(), 10)}}
	byDay := map[string]*Day{}
	for d := 0; d < days; d++ {
		k := start.AddDate(0, 0, d).Format(time.DateOnly)
		byDay[k] = &Day{Day: k}
		o.Days = append(o.Days, Day{Day: k})
	}
	if err := Do(ctx, id, http.MethodGet, "/api/data/self?"+q.Encode(), nil, &rows); err != nil {
		o.Errors["days"] = err.Error()
	}
	byModel := map[string]*ModelUse{}
	for _, r := range rows {
		k := time.Unix(r.CreatedAt, 0).In(t.Location()).Format(time.DateOnly)
		if d := byDay[k]; d != nil {
			d.Quota += r.Quota
			d.Tokens += r.TokenUsed
			d.Count += r.Count
		}
		m := byModel[r.ModelName]
		if m == nil {
			m = &ModelUse{Model: r.ModelName}
			byModel[r.ModelName] = m
		}
		m.Quota += r.Quota
		m.Tokens += r.TokenUsed
		m.Count += r.Count
	}
	for i := range o.Days {
		o.Days[i] = *byDay[o.Days[i].Day]
	}
	for _, m := range byModel {
		o.Models = append(o.Models, *m)
	}
	sort.Slice(o.Models, func(i, j int) bool {
		if o.Models[i].Quota != o.Models[j].Quota {
			return o.Models[i].Quota > o.Models[j].Quota
		}
		return o.Models[i].Model < o.Models[j].Model
	})
	if page, err := Tokens(ctx, id, 1, 1, ""); err != nil {
		o.Errors["tokens"] = err.Error()
	} else {
		o.Tokens = page.Total
	}
	if len(o.Errors) == 0 {
		o.Errors = nil
	}
	return o, nil
}

// PublicSite is a site as the page sees it: no secret of its sign-in.
type PublicSite struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Logo      string `json:"logo,omitempty"`
	SignedIn  bool   `json:"signedIn"`
	TokenName string `json:"tokenName,omitempty"` // the access token's name on the site
	Username  string `json:"username,omitempty"`
}

// Public is the site with its secrets left out.
func (s Site) Public() PublicSite {
	return PublicSite{ID: s.ID, Name: s.Name, URL: s.URL, Logo: s.Logo, SignedIn: s.SignedIn(), Username: s.Username, TokenName: s.TokenName}
}

// MaxLogo is the most of a site's logo that is read: a provider's icon is
// at most 1 MB (provider.MaxIcon).
const MaxLogo = 1 << 20

// FetchLogo reads the site's logo, for a provider made of one of its
// tokens: the Logo its settings name (an http(s) address, or a data: URI),
// else the /logo.png every New API serves. It answers the picture's bytes
// and the address they came from. The site is the one the user signed in
// to, so one on this computer or the local network is read too.
func FetchLogo(ctx context.Context, s Site) ([]byte, string, error) {
	var tries []string
	if l := strings.TrimSpace(s.Logo); l != "" {
		if strings.HasPrefix(l, "data:image/") {
			if i := strings.Index(l, ";base64,"); i > 0 {
				if b, err := base64.StdEncoding.DecodeString(l[i+len(";base64,"):]); err == nil && len(b) > 0 && len(b) <= MaxLogo {
					return b, "", nil
				}
			}
		} else if u, err := url.Parse(l); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			tries = append(tries, l)
		} else if strings.HasPrefix(l, "/") {
			tries = append(tries, s.URL+l)
		}
	}
	tries = append(tries, s.URL+"/logo.png")
	// a logo may sit on a CDN behind a redirect, unlike the API: followed,
	// to http(s) only
	c := &http.Client{Timeout: 10 * time.Second, Transport: Client.Transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || (r.URL.Scheme != "http" && r.URL.Scheme != "https") {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	var last error = errors.New("the site has no logo")
	for _, u := range tries {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			last = err
			continue
		}
		req.Header.Set("Accept", "image/*")
		resp, err := c.Do(req)
		if err != nil {
			last = err
			continue
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, MaxLogo+1))
		resp.Body.Close()
		switch {
		case err != nil:
			last = err
		case resp.StatusCode != http.StatusOK:
			last = fmt.Errorf("%s answered %d", u, resp.StatusCode)
		case len(b) == 0 || len(b) > MaxLogo:
			last = fmt.Errorf("%s is no logo of at most 1 MB", u)
		default:
			return b, u, nil
		}
	}
	return nil, "", last
}
