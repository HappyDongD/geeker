package newapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Log is one row of the account's usage log, as the site's own Usage logs
// page reads it (GET /api/log/self). Other is the site's JSON string of
// the row's details (ratios, cache tokens, first-token time…), kept as
// sent for the page to read.
type Log struct {
	ID                int    `json:"id"` // the row's place in the list, not the site's id
	CreatedAt         int64  `json:"created_at"`
	Type              int    `json:"type"` // 1 top-up, 2 use, 3 manage, 4 system, 5 error, 6 refund…
	Content           string `json:"content"`
	TokenName         string `json:"token_name"`
	ModelName         string `json:"model_name"`
	Quota             int64  `json:"quota"`
	PromptTokens      int64  `json:"prompt_tokens"`
	CompletionTokens  int64  `json:"completion_tokens"`
	UseTime           int64  `json:"use_time"` // seconds
	IsStream          bool   `json:"is_stream"`
	Group             string `json:"group"`
	IP                string `json:"ip"`
	RequestID         string `json:"request_id,omitempty"`
	UpstreamRequestID string `json:"upstream_request_id,omitempty"`
	Other             string `json:"other"`
}

// LogQuery is what the page filters the log by. Start and End are Unix
// seconds (0 is no bound); Type 0 is every type.
type LogQuery struct {
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	Type      int    `json:"type"`
	Start     int64  `json:"start"`
	End       int64  `json:"end"`
	TokenName string `json:"token_name"`
	ModelName string `json:"model_name"`
	Group     string `json:"group"`
	RequestID string `json:"request_id"`
}

// LogPage is one page of the log and what the filters add up to.
type LogPage struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int   `json:"total"` // the site stops counting at 10000
	Items    []Log `json:"items"`
	Stat     struct {
		Quota       int64 `json:"quota"`
		RefundQuota int64 `json:"refund_quota"`
		RPM         int64 `json:"rpm"`
		TPM         int64 `json:"tpm"`
	} `json:"stat"`
	// what couldn't be read beside the rows (the stat), in the site's words
	StatError string `json:"statError,omitempty"`
}

// values are the query both of the site's log routes read.
func (q LogQuery) values() url.Values {
	v := url.Values{}
	if q.Type > 0 {
		v.Set("type", strconv.Itoa(q.Type))
	} else {
		v.Set("type", "0")
	}
	if q.Start > 0 {
		v.Set("start_timestamp", strconv.FormatInt(q.Start, 10))
	}
	if q.End > 0 {
		v.Set("end_timestamp", strconv.FormatInt(q.End, 10))
	}
	for k, s := range map[string]string{"token_name": q.TokenName, "model_name": q.ModelName, "group": q.Group, "request_id": q.RequestID} {
		if s = strings.TrimSpace(s); s != "" {
			v.Set(k, s)
		}
	}
	return v
}

// Logs reads a page of the account's usage log and, over the same
// filters, what was spent and the pace of the last minute. A stat the site
// won't give leaves the rows shown.
func Logs(ctx context.Context, id string, q LogQuery) (LogPage, error) {
	var out LogPage
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size < 1 || q.Size > 100 {
		q.Size = 50
	}
	v := q.values()
	v.Set("p", strconv.Itoa(q.Page))
	v.Set("page_size", strconv.Itoa(q.Size))
	if err := Do(ctx, id, http.MethodGet, "/api/log/self?"+v.Encode(), nil, &out); err != nil {
		return out, err
	}
	if out.Items == nil {
		out.Items = []Log{}
	}
	if err := Do(ctx, id, http.MethodGet, "/api/log/self/stat?"+q.values().Encode(), nil, &out.Stat); err != nil {
		out.StatError = err.Error()
	}
	return out, nil
}
