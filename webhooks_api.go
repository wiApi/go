package wi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// WebhooksClient manages the webhook registrations of one session (/webhooks).
// Obtain it from [SessionClient.Webhooks].
type WebhooksClient struct {
	session string
	client  *Client
}

// Webhook is a registered webhook.
type Webhook struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	URL       string `json:"url"`
	// Secret is only set in the response of [WebhooksClient.Create]. Store it:
	// List and Update carry only HasSecret and SecretFingerprint.
	Secret    string `json:"secret,omitempty"`
	HasSecret bool   `json:"hasSecret"`
	// SecretFingerprint is the first 8 hex characters of the SHA-256 of the secret.
	SecretFingerprint *string  `json:"secretFingerprint,omitempty"`
	Label             *string  `json:"label,omitempty"`
	CreatedByKeyID    *string  `json:"createdByKeyId,omitempty"`
	Events            []string `json:"events"`
	RetryCount        int      `json:"retryCount"`
	// LegacySignatures true: deliveries also carry the legacy body-only signature.
	LegacySignatures *bool `json:"legacySignatures,omitempty"`
	Active           bool  `json:"active"`
	// Status is "active", "inactive", "failed" or "paused" (open).
	Status              string  `json:"status,omitempty"`
	PausedReason        *string `json:"pausedReason,omitempty"`
	PausedAt            *string `json:"pausedAt,omitempty"`
	LastTriggeredAt     *string `json:"lastTriggeredAt,omitempty"`
	LastSuccessAt       *string `json:"lastSuccessAt,omitempty"`
	LastFailureAt       *string `json:"lastFailureAt,omitempty"`
	ConsecutiveFailures int     `json:"consecutiveFailures,omitempty"`
	LastError           *string `json:"lastError,omitempty"`
	CreatedAt           string  `json:"createdAt,omitempty"`
	UpdatedAt           string  `json:"updatedAt,omitempty"`
}

// CreateWebhookParams are the parameters for [WebhooksClient.Create].
type CreateWebhookParams struct {
	URL string `json:"url"`
	// Secret signs each delivery. When empty, the SDK generates 32 random bytes
	// (64 hex characters) and returns them in [Webhook.Secret]: a webhook
	// without a secret is delivered unsigned and cannot be verified.
	Secret string `json:"secret"`
	// Events are the names to subscribe to (see [WebhookEvents]); "messages" and
	// "connection" are not accepted (400 invalid_events). Without Events the
	// server subscribes message, connected and disconnected.
	Events []EventType `json:"events,omitempty"`
	// Headers are extra headers sent on each delivery.
	Headers map[string]string `json:"headers,omitempty"`
	// RetryCount is the number of retries after the first failure, 0 to 10
	// (default 3). Nil keeps the server default; use [Int] for 0.
	RetryCount *int `json:"retryCount,omitempty"`
	// Label is a free name, up to 100 characters.
	Label string `json:"label,omitempty"`
	// LegacySignatures false sends only x-wi-signature-v2. Nil keeps the server default.
	LegacySignatures *bool `json:"legacySignatures,omitempty"`
}

// UpdateWebhookParams are the parameters for [WebhooksClient.Update]. Only the
// fields you set change.
type UpdateWebhookParams struct {
	URL    *string `json:"url,omitempty"`
	Secret *string `json:"secret,omitempty"`
	// Events replaces the subscription. Nil keeps it.
	Events  []EventType       `json:"events,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	// Active false pauses deliveries without deleting; true reactivates a paused webhook.
	Active     *bool `json:"active,omitempty"`
	RetryCount *int  `json:"retryCount,omitempty"`
	// Label sets the label. To clear it set ClearLabel instead.
	Label *string `json:"-"`
	// ClearLabel sends label: null.
	ClearLabel       bool  `json:"-"`
	LegacySignatures *bool `json:"legacySignatures,omitempty"`
}

// MarshalJSON adds label to the omitempty fields: a string, or null with ClearLabel.
func (p UpdateWebhookParams) MarshalJSON() ([]byte, error) {
	type plain UpdateWebhookParams
	b, err := json.Marshal(plain(p))
	if err != nil || (p.Label == nil && !p.ClearLabel) {
		return b, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if p.ClearLabel {
		m["label"] = json.RawMessage("null")
	} else if m["label"], err = json.Marshal(*p.Label); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

// ListWebhooksOptions tunes [WebhooksClient.List].
type ListWebhooksOptions struct {
	// Mine lists only the webhooks created by this API key.
	Mine bool
	// Limit is the page size (1 to 500, default 200).
	Limit int
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

// ListWebhooksResult is one page of webhooks, newest first, without Secret.
type ListWebhooksResult struct {
	Webhooks []Webhook
	// NextCursor is the cursor of the next page (X-Next-Cursor); empty on the last page.
	NextCursor string
}

// DeleteWebhookResult is returned by [WebhooksClient.Delete].
type DeleteWebhookResult struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
}

// WebhookDelivery is one delivery attempt series of a webhook.
type WebhookDelivery struct {
	// ID is the same value as the x-wi-delivery-id header of the delivery.
	ID    string `json:"id"`
	Event string `json:"event"`
	// Status is "delivered" or "failed" (open).
	Status     string  `json:"status"`
	StatusCode *int    `json:"statusCode,omitempty"`
	Attempts   int     `json:"attempts"`
	Error      *string `json:"error,omitempty"`
	CreatedAt  string  `json:"createdAt"`
}

// ListDeliveriesOptions tunes [WebhooksClient.Deliveries].
type ListDeliveriesOptions struct {
	// Since keeps only deliveries created from this instant (sent as RFC 3339).
	Since time.Time
	// Event keeps only deliveries of this event.
	Event string
}

// ReplayDeliveryResult is returned by [WebhooksClient.Replay].
type ReplayDeliveryResult struct {
	ID         string  `json:"id"`
	Replayed   bool    `json:"replayed"`
	StatusCode *int    `json:"statusCode,omitempty"`
	Error      *string `json:"error,omitempty"`
}

// NewWebhookSecret returns 32 random bytes from the system CSPRNG as 64 hex characters.
func NewWebhookSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("wi: generate webhook secret: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// List returns one page of the session's webhooks (GET /webhooks?sessionId=).
func (w *WebhooksClient) List(ctx context.Context, opts ListWebhooksOptions) (*ListWebhooksResult, error) {
	r := request{method: http.MethodGet, path: "/webhooks"}
	r.setQuery("sessionId", w.session)
	if opts.Mine {
		r.setQuery("mine", "true")
	}
	if opts.Limit > 0 {
		r.setQuery("limit", strconv.Itoa(opts.Limit))
	}
	if opts.Cursor != "" {
		r.setQuery("cursor", opts.Cursor)
	}
	var out []Webhook
	h, err := w.client.send(ctx, r, &out)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Webhook{}
	}
	return &ListWebhooksResult{Webhooks: out, NextCursor: h.Get("X-Next-Cursor")}, nil
}

// Create registers a webhook. Without p.Secret the SDK generates one, so every
// delivery is signed. Secret is only returned here: store it.
func (w *WebhooksClient) Create(ctx context.Context, p CreateWebhookParams) (*Webhook, error) {
	if p.Secret == "" {
		secret, err := NewWebhookSecret()
		if err != nil {
			return nil, err
		}
		p.Secret = secret
	}
	body := struct {
		SessionID string `json:"sessionId"`
		CreateWebhookParams
	}{w.session, p}
	var out Webhook
	if _, err := w.client.send(ctx, request{method: http.MethodPost, path: "/webhooks", body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update changes a webhook (PATCH /webhooks/{id}).
func (w *WebhooksClient) Update(ctx context.Context, webhookID string, p UpdateWebhookParams) (*Webhook, error) {
	var out Webhook
	if _, err := w.client.send(ctx, request{method: http.MethodPatch, path: "/webhooks/" + segment(webhookID), body: p}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete removes a webhook.
func (w *WebhooksClient) Delete(ctx context.Context, webhookID string) (*DeleteWebhookResult, error) {
	var out DeleteWebhookResult
	if _, err := w.client.send(ctx, request{method: http.MethodDelete, path: "/webhooks/" + segment(webhookID)}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Deliveries returns the recent deliveries of a webhook (the latest 50 that
// match the filters). After downtime, filter by Since and replay what is missing.
func (w *WebhooksClient) Deliveries(ctx context.Context, webhookID string, opts ListDeliveriesOptions) ([]WebhookDelivery, error) {
	r := request{method: http.MethodGet, path: "/webhooks/" + segment(webhookID) + "/deliveries", query: url.Values{}}
	if !opts.Since.IsZero() {
		r.setQuery("since", opts.Since.UTC().Format(time.RFC3339Nano))
	}
	if opts.Event != "" {
		r.setQuery("event", opts.Event)
	}
	var out []WebhookDelivery
	if _, err := w.client.send(ctx, r, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []WebhookDelivery{}
	}
	return out, nil
}

// Replay sends the original payload of a delivery again, with the same delivery ID.
func (w *WebhooksClient) Replay(ctx context.Context, webhookID, deliveryID string) (*ReplayDeliveryResult, error) {
	var out ReplayDeliveryResult
	path := "/webhooks/" + segment(webhookID) + "/deliveries/" + segment(deliveryID) + "/replay"
	if _, err := w.client.send(ctx, request{method: http.MethodPost, path: path}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
