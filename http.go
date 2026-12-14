package wi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// SendOption tunes one send call. See [WithIdempotencyKey].
type SendOption func(*request)

// WithIdempotencyKey sets the Idempotency-Key header (up to 255 characters).
// Repeating a send with the same key and the same body within 24 hours returns
// the first response (MessageResponse.Replayed is true) without sending again,
// so a send that timed out can be retried safely. The same key with another
// body fails with 422 [CodeIdempotencyConflict].
func WithIdempotencyKey(key string) SendOption {
	return func(r *request) { r.idempotencyKey = key }
}

// request is one API call. path is already percent-encoded.
type request struct {
	method string
	path   string
	query  url.Values
	body   any
	// session names the session for routes outside /sessions/{id}: it goes in
	// the session_id query parameter (the API reads it like the x-instance
	// header, and a query value can carry a name a header cannot).
	session        string
	idempotencyKey string
	// minTimeout raises the client timeout for this call (long poll).
	minTimeout time.Duration
}

func (r *request) setQuery(key, value string) {
	if r.query == nil {
		r.query = url.Values{}
	}
	r.query.Set(key, value)
}

func applySend(r request, opts []SendOption) request {
	for _, o := range opts {
		o(&r)
	}
	return r
}

// send performs the call and decodes a JSON body into out (when out is not nil
// and the body is not empty). A non-2xx response is returned as *[Error].
func (c *Client) send(ctx context.Context, r request, out any) (http.Header, error) {
	var reqBody io.Reader
	if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			return nil, fmt.Errorf("wi: marshal request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	q := r.query
	if r.session != "" {
		q = url.Values{"session_id": {r.session}}
		for k, v := range r.query {
			q[k] = v
		}
	}
	target := c.baseURL + r.path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, r.method, target, reqBody)
	if err != nil {
		return nil, fmt.Errorf("wi: build request: %w", err)
	}
	req.Header.Set("x-api-key", c.apiKey)
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", r.idempotencyKey)
	}

	res, err := c.httpWithMinTimeout(r.minTimeout).Do(req)
	if err != nil {
		return nil, fmt.Errorf("wi: request: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode >= 400 {
		return res.Header, parseErrorResponse(res)
	}
	if out == nil {
		return res.Header, nil
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return res.Header, fmt.Errorf("wi: read response: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return res.Header, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return res.Header, fmt.Errorf("wi: decode response: %w", err)
	}
	return res.Header, nil
}

// httpWithMinTimeout returns the client's http.Client, or a copy whose timeout
// is at least min (a zero timeout, meaning none, is kept).
func (c *Client) httpWithMinTimeout(min time.Duration) *http.Client {
	if min <= 0 || c.http.Timeout == 0 || c.http.Timeout >= min {
		return c.http
	}
	hc := *c.http
	hc.Timeout = min
	return &hc
}

// segment percent-encodes one path segment: a session name may hold spaces,
// "/", "?" and non-ASCII characters.
func segment(s string) string {
	return url.PathEscape(s)
}
