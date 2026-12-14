package wi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
)

// seen is one request the mock server received.
type seen struct {
	method string
	// path is the escaped path as sent on the wire.
	path   string
	query  url.Values
	header http.Header
	raw    []byte
}

func (s seen) body(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if len(s.raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(s.raw, &m); err != nil {
		t.Fatalf("request body is not a JSON object: %v (%s)", err, s.raw)
	}
	return m
}

// reply is what the mock answers.
type reply struct {
	status int
	body   string
	header map[string]string
}

// mock is an HTTP server that records requests and answers from a queue (the
// last reply repeats).
type mock struct {
	*httptest.Server
	mu      sync.Mutex
	reqs    []seen
	replies []reply
}

func newMock(t *testing.T, replies ...reply) *mock {
	t.Helper()
	if len(replies) == 0 {
		replies = []reply{{status: 200, body: `{}`}}
	}
	m := &mock{replies: replies}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.reqs = append(m.reqs, seen{r.Method, r.URL.EscapedPath(), r.URL.Query(), r.Header.Clone(), raw})
		rep := m.replies[min(len(m.reqs)-1, len(m.replies)-1)]
		m.mu.Unlock()
		for k, v := range rep.header {
			w.Header().Set(k, v)
		}
		if rep.status == 0 {
			rep.status = 200
		}
		w.WriteHeader(rep.status)
		_, _ = w.Write([]byte(rep.body))
	}))
	t.Cleanup(m.Close)
	return m
}

func (m *mock) client(opts ...Option) *Client {
	return New("test-key", append([]Option{WithBaseURL(m.URL)}, opts...)...)
}

// last returns the only (or last) request seen, failing when there is none.
func (m *mock) last(t *testing.T) seen {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	return m.reqs[len(m.reqs)-1]
}

func (m *mock) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.reqs)
}

func ok(body string) reply { return reply{status: 200, body: body} }
