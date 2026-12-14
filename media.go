package wi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"
)

// defaultUploadTimeout is the minimum timeout of the byte upload: large videos
// take longer than one API call.
const defaultUploadTimeout = 5 * time.Minute

// MediaClient uploads files once so they can be sent by MediaID instead of a
// public URL (POST /media/uploads, PUT uploadUrl, POST /media/{id}/complete).
// Obtain it from [Client.Media].
type MediaClient struct {
	client *Client
}

// MediaPurpose says what an upload is for.
type MediaPurpose string

const (
	MediaPurposeMessage      MediaPurpose = "message"
	MediaPurposeStatus       MediaPurpose = "status"
	MediaPurposeProfilePhoto MediaPurpose = "profile_photo"
	MediaPurposeGroupPhoto   MediaPurpose = "group_photo"
	MediaPurposeChannel      MediaPurpose = "channel"
	MediaPurposeChatbotAsset MediaPurpose = "chatbot_asset"
)

// CreateMediaUploadParams are the parameters for [MediaClient.CreateUpload].
type CreateMediaUploadParams struct {
	Filename string `json:"filename"`
	MimeType string `json:"mimeType"`
	// SizeBytes is the exact size in bytes.
	SizeBytes int64 `json:"sizeBytes"`
	// SHA256 is the hex SHA-256 of the bytes (64 characters); checked on upload when sent.
	SHA256  string       `json:"sha256,omitempty"`
	Purpose MediaPurpose `json:"purpose,omitempty"`
	// TTLSeconds is how long the file stays available (60 s to 7 days, default 24 h).
	TTLSeconds int `json:"ttlSeconds,omitempty"`
}

// MediaError is the failure the server recorded for a media.
type MediaError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Media is an uploaded file.
type Media struct {
	MediaID string `json:"mediaId"`
	// Status is "pending_upload", "ready", "failed" or "deleted" (open).
	Status       string  `json:"status"`
	Filename     string  `json:"filename,omitempty"`
	MimeType     string  `json:"mimeType,omitempty"`
	DetectedMime *string `json:"detectedMime,omitempty"`
	SizeBytes    int64   `json:"sizeBytes,omitempty"`
	SHA256       *string `json:"sha256,omitempty"`
	Purpose      string  `json:"purpose,omitempty"`
	// Source is "upload" or "import" (open).
	Source          string      `json:"source,omitempty"`
	CreatedAt       string      `json:"createdAt,omitempty"`
	UploadedAt      *string     `json:"uploadedAt,omitempty"`
	UploadExpiresAt string      `json:"uploadExpiresAt,omitempty"`
	ExpiresAt       string      `json:"expiresAt,omitempty"`
	Error           *MediaError `json:"error,omitempty"`
	// DownloadURL is a temporary (15 min) download URL.
	DownloadURL string `json:"downloadUrl,omitempty"`
}

// MediaUpload is the reservation returned by [MediaClient.CreateUpload].
type MediaUpload struct {
	Media
	// UploadURL is a single-use URL (15 min) for the bytes. Send no API key
	// there: the URL is the credential.
	UploadURL string `json:"uploadUrl"`
	// UploadHost is the host of UploadURL, for an egress allowlist.
	UploadHost string `json:"uploadHost,omitempty"`
	Method     string `json:"method,omitempty"`
	// Headers are the exact headers the upload request must send.
	Headers      map[string]string `json:"headers,omitempty"`
	CurlExample  string            `json:"curlExample,omitempty"`
	MaxSizeBytes int64             `json:"maxSizeBytes,omitempty"`
}

// UploadOptions tunes [MediaClient.Upload].
type UploadOptions struct {
	Filename string
	// MimeType is the declared type; empty means application/octet-stream.
	MimeType string
	Purpose  MediaPurpose
	// TTLSeconds is how long the file stays available (60 s to 7 days).
	TTLSeconds int
	// SkipChecksum turns off the SHA-256 that lets the server check the bytes.
	SkipChecksum bool
	// UploadTimeout limits the byte upload (PUT). Zero means 5 minutes, or the
	// client timeout when that is longer.
	UploadTimeout time.Duration
}

// CreateUpload reserves a MediaID and a single-use upload URL (valid 15 minutes).
func (m *MediaClient) CreateUpload(ctx context.Context, p CreateMediaUploadParams) (*MediaUpload, error) {
	var out MediaUpload
	if _, err := m.client.send(ctx, request{method: http.MethodPost, path: "/media/uploads", body: p}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Complete confirms the upload and returns the media metadata. It is idempotent.
func (m *MediaClient) Complete(ctx context.Context, mediaID string) (*Media, error) {
	var out Media
	if _, err := m.client.send(ctx, request{method: http.MethodPost, path: "/media/" + segment(mediaID) + "/complete"}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Upload uploads bytes in one call: it reserves the upload, PUTs the bytes to
// the signed URL with exactly the headers the server asked for (and no API
// key), then confirms it. The returned Media's MediaID goes in any media send.
// A failed PUT is returned as an *[Error] and the upload is not completed.
//
//	media, err := client.Media.Upload(ctx, data, wi.UploadOptions{Filename: "report.pdf", MimeType: "application/pdf"})
//	session.SendDocument(ctx, wi.SendDocumentParams{To: to, MediaID: media.MediaID})
func (m *MediaClient) Upload(ctx context.Context, data []byte, opts UploadOptions) (*Media, error) {
	mime := opts.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	create := CreateMediaUploadParams{
		Filename:   opts.Filename,
		MimeType:   mime,
		SizeBytes:  int64(len(data)),
		Purpose:    opts.Purpose,
		TTLSeconds: opts.TTLSeconds,
	}
	if !opts.SkipChecksum {
		sum := sha256.Sum256(data)
		create.SHA256 = hex.EncodeToString(sum[:])
	}
	upload, err := m.CreateUpload(ctx, create)
	if err != nil {
		return nil, err
	}

	if err := m.put(ctx, upload, data, mime, opts.UploadTimeout); err != nil {
		return nil, err
	}
	return m.Complete(ctx, upload.MediaID)
}

func (m *MediaClient) put(ctx context.Context, upload *MediaUpload, data []byte, mime string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = max(m.client.http.Timeout, defaultUploadTimeout)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	method := upload.Method
	if method == "" {
		method = http.MethodPut
	}
	req, err := http.NewRequestWithContext(ctx, method, upload.UploadURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("wi: build upload request: %w", err)
	}
	// Exactly the headers the server asked for; they already name the type.
	if len(upload.Headers) == 0 {
		req.Header.Set("Content-Type", mime)
	}
	for k, v := range upload.Headers {
		req.Header.Set(k, v)
	}

	// The client timeout covers API calls; the upload has its own (ctx).
	hc := *m.client.http
	hc.Timeout = 0
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("wi: upload: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		return parseErrorResponse(res)
	}
	return nil
}
