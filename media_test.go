package wi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// uploadHost is a storage server: it records the PUT it receives.
type uploadHost struct {
	*httptest.Server
	mu     sync.Mutex
	header http.Header
	method string
	body   []byte
}

func newUploadHost(t *testing.T, status int) *uploadHost {
	t.Helper()
	u := &uploadHost{}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		u.mu.Lock()
		u.header, u.method, u.body = r.Header.Clone(), r.Method, b
		u.mu.Unlock()
		w.WriteHeader(status)
		if status >= 400 {
			_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code></Error>`))
		}
	}))
	t.Cleanup(u.Close)
	return u
}

func uploadReply(host *uploadHost, headers string) reply {
	return ok(`{"mediaId":"med_1","status":"pending_upload","uploadUrl":"` + host.URL + `/put","uploadHost":"h","method":"PUT"` + headers + `}`)
}

func TestMediaUploadFlow(t *testing.T) {
	host := newUploadHost(t, 200)
	m := newMock(t,
		uploadReply(host, `,"headers":{"Content-Type":"application/pdf","x-amz-meta-k":"v"}`),
		ok(`{"mediaId":"med_1","status":"ready","sizeBytes":5,"mimeType":"application/pdf"}`),
	)
	data := []byte("%PDF-")
	media, err := m.client().Media.Upload(context.Background(), data, UploadOptions{
		Filename: "r.pdf", MimeType: "application/pdf", Purpose: MediaPurposeMessage, TTLSeconds: 3600,
	})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "media status", media.Status, "ready")
	mustEq(t, "media id", media.MediaID, "med_1")

	if m.count() != 2 {
		t.Fatalf("API calls = %d, want create + complete", m.count())
	}
	m.mu.Lock()
	create, complete := m.reqs[0], m.reqs[1]
	m.mu.Unlock()
	mustEq(t, "create path", create.path, "/media/uploads")
	b := create.body(t)
	sum := sha256.Sum256(data)
	mustEq(t, "sha256", b["sha256"], any(hex.EncodeToString(sum[:])))
	mustEq(t, "sizeBytes", b["sizeBytes"], any(float64(5)))
	mustEq(t, "purpose", b["purpose"], any("message"))
	mustEq(t, "ttl", b["ttlSeconds"], any(float64(3600)))
	mustEq(t, "complete path", complete.path, "/media/med_1/complete")

	host.mu.Lock()
	defer host.mu.Unlock()
	mustEq(t, "PUT method", host.method, "PUT")
	mustEq(t, "PUT body", string(host.body), string(data))
	if k := host.header.Get("X-Api-Key"); k != "" {
		t.Errorf("API key leaked to the storage host: %q", k)
	}
	mustEq(t, "content-type", host.header.Get("Content-Type"), "application/pdf")
	mustEq(t, "extra header", host.header.Get("X-Amz-Meta-K"), "v")
	if got := host.header.Values("Content-Type"); len(got) != 1 {
		t.Errorf("Content-Type duplicated: %v", got)
	}
}

func TestMediaUploadFallbackContentTypeAndSkipChecksum(t *testing.T) {
	host := newUploadHost(t, 200)
	m := newMock(t, uploadReply(host, ``), ok(`{"mediaId":"med_1","status":"ready"}`))
	_, err := m.client().Media.Upload(context.Background(), []byte("x"), UploadOptions{Filename: "a.bin", SkipChecksum: true})
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	b := m.reqs[0].body(t)
	m.mu.Unlock()
	if _, has := b["sha256"]; has {
		t.Error("sha256 sent despite SkipChecksum")
	}
	mustEq(t, "default mimeType", b["mimeType"], any("application/octet-stream"))
	host.mu.Lock()
	defer host.mu.Unlock()
	mustEq(t, "fallback content-type", host.header.Get("Content-Type"), "application/octet-stream")
}

func TestMediaUploadFailedPutDoesNotComplete(t *testing.T) {
	host := newUploadHost(t, 403)
	m := newMock(t, uploadReply(host, `,"headers":{"Content-Type":"image/png"}`), ok(`{"mediaId":"med_1","status":"ready"}`))
	_, err := m.client().Media.Upload(context.Background(), []byte("x"), UploadOptions{Filename: "a.png", MimeType: "image/png"})
	var werr *Error
	if !errors.As(err, &werr) || werr.Status != 403 {
		t.Fatalf("err = %v, want *Error 403", err)
	}
	if m.count() != 1 {
		t.Errorf("complete was called after a failed PUT (%d API calls)", m.count())
	}
}

func TestMediaCreateUploadAndComplete(t *testing.T) {
	m := newMock(t,
		reply{status: 201, body: `{"mediaId":"med/2","status":"pending_upload","uploadUrl":"https://up/x","headers":{"A":"b"},"maxSizeBytes":100}`},
		ok(`{"mediaId":"med/2","status":"failed","error":{"code":"hash_mismatch","message":"bad"}}`),
	)
	up, err := m.client().Media.CreateUpload(context.Background(), CreateMediaUploadParams{Filename: "a", MimeType: "x/y", SizeBytes: 1})
	if err != nil || up.UploadURL != "https://up/x" || up.Headers["A"] != "b" {
		t.Fatalf("upload = %+v, %v", up, err)
	}
	med, err := m.client().Media.Complete(context.Background(), "med/2")
	if err != nil || med.Error == nil || med.Error.Code != CodeHashMismatch {
		t.Fatalf("media = %+v, %v", med, err)
	}
	if !strings.HasSuffix(m.last(t).path, "/media/med%2F2/complete") {
		t.Errorf("path = %s", m.last(t).path)
	}
}
