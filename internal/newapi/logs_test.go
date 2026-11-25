package newapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// logSite answers the routes the Usage logs page reads, as New API does
// (controller/log.go GetUserLogs, GetLogsSelfStat), and keeps what each
// was asked.
type logSite struct {
	mu        sync.Mutex
	asked     map[string]url.Values
	statFails bool
}

func (s *logSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer nap_logs" {
		reply(w, 401, false, "access token invalid", nil)
		return
	}
	s.asked[r.URL.Path] = r.URL.Query()
	switch r.URL.Path {
	case "/api/user/self":
		reply(w, 200, true, "", map[string]any{"id": 7, "username": "dong"})
	case "/api/log/self":
		reply(w, 200, true, "", map[string]any{"page": 2, "page_size": 20, "total": 21, "items": []map[string]any{{
			"id": 21, "created_at": 1764000000, "type": 2, "token_name": "work", "model_name": "gpt-5",
			"quota": 1234, "prompt_tokens": 100, "completion_tokens": 50, "use_time": 3, "is_stream": true,
			"group": "default", "request_id": "req-1", "other": `{"frt":812.5,"cache_tokens":40}`,
			"channel": 9, "channel_name": "",
		}}})
	case "/api/log/self/stat":
		if s.statFails {
			reply(w, 403, false, "access token scope denied", nil)
			return
		}
		reply(w, 200, true, "", map[string]any{"quota": 5000, "refund_quota": 10, "rpm": 3, "tpm": 900})
	default:
		reply(w, 404, false, "no such route", nil)
	}
}

func logsSignedIn(t *testing.T) (*logSite, string) {
	t.Helper()
	reset(t)
	site := &logSite{asked: map[string]url.Values{}}
	srv := httptest.NewServer(site)
	t.Cleanup(srv.Close)
	s, err := Add("", srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := LoginToken(context.Background(), s.ID, "nap_logs"); err != nil {
		t.Fatal(err)
	}
	return site, s.ID
}

// The page's filters reach both routes as the site's own page sends them,
// the rows come back with their details as the site wrote them, and the
// stat sits beside them.
func TestLogsSendTheFiltersAndReadTheRows(t *testing.T) {
	site, id := logsSignedIn(t)
	got, err := Logs(context.Background(), id, LogQuery{Page: 2, Size: 20, Type: 2, Start: 1763900000, End: 1764003600, TokenName: " work ", ModelName: "gpt-%", RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	q := site.asked["/api/log/self"]
	for k, want := range map[string]string{"p": "2", "page_size": "20", "type": "2", "start_timestamp": "1763900000", "end_timestamp": "1764003600", "token_name": "work", "model_name": "gpt-%", "request_id": "req-1", "group": ""} {
		if q.Get(k) != want {
			t.Errorf("/api/log/self %s = %q, want %q (%v)", k, q.Get(k), want, q)
		}
	}
	sq := site.asked["/api/log/self/stat"]
	if sq.Get("token_name") != "work" || sq.Get("start_timestamp") != "1763900000" || sq.Has("p") {
		t.Errorf("/api/log/self/stat asked %v", sq)
	}
	if got.Total != 21 || len(got.Items) != 1 || got.Stat.Quota != 5000 || got.Stat.RPM != 3 || got.Stat.TPM != 900 || got.Stat.RefundQuota != 10 || got.StatError != "" {
		t.Fatalf("got %+v", got)
	}
	l := got.Items[0]
	if l.ModelName != "gpt-5" || l.Quota != 1234 || !l.IsStream || l.UseTime != 3 || !strings.Contains(l.Other, `"frt":812.5`) {
		t.Fatalf("row %+v", l)
	}
}

// With no filters every type is asked for, no bound is sent, and a page
// size past the site's 100 is brought back to the default.
func TestLogsDefaults(t *testing.T) {
	site, id := logsSignedIn(t)
	if _, err := Logs(context.Background(), id, LogQuery{Size: 500}); err != nil {
		t.Fatal(err)
	}
	q := site.asked["/api/log/self"]
	if q.Get("type") != "0" || q.Get("p") != "1" || q.Get("page_size") != "50" || q.Has("start_timestamp") || q.Has("end_timestamp") || q.Has("token_name") {
		t.Fatalf("asked %v", q)
	}
}

// A stat the site refuses leaves the rows shown, with why.
func TestLogsStatRefusedKeepsTheRows(t *testing.T) {
	site, id := logsSignedIn(t)
	site.mu.Lock()
	site.statFails = true
	site.mu.Unlock()
	got, err := Logs(context.Background(), id, LogQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || !strings.Contains(got.StatError, "scope denied") {
		t.Fatalf("got %+v", got)
	}
}
