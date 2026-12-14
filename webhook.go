package wi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	signatureHeader   = "x-wi-signature"
	signatureV2Header = "x-wi-signature-v2"

	// DefaultToleranceSeconds is the default max age of the signed timestamp (5 minutes).
	DefaultToleranceSeconds = 300
)

// VerifyOptions tunes [VerifyWebhook]. The zero value means "5 minute tolerance,
// v2 signature only, real clock".
type VerifyOptions struct {
	// ToleranceSeconds is the max distance between the signed timestamp and now.
	// Zero means [DefaultToleranceSeconds].
	ToleranceSeconds int
	// AllowLegacySignature accepts a delivery that carries only the legacy
	// x-wi-signature (no timestamp, so a captured delivery can be replayed
	// forever). Default false: every current delivery carries x-wi-signature-v2,
	// and accepting the legacy header alone would let anyone strip v2 and replay.
	AllowLegacySignature bool
	// Now overrides the clock (unix seconds); for tests. Zero means time.Now().
	Now int64
}

// headerValue looks a header up case-insensitively, even in an http.Header
// built by hand with lowercase keys. found is true for a present header with an
// empty value.
func headerValue(h http.Header, name string) (value string, found bool) {
	if vs, ok := h[http.CanonicalHeaderKey(name)]; ok {
		if len(vs) == 0 {
			return "", true
		}
		return vs[0], true
	}
	for k, vs := range h {
		if strings.EqualFold(k, name) {
			if len(vs) == 0 {
				return "", true
			}
			return vs[0], true
		}
	}
	return "", false
}

// VerifyWebhook verifies a webhook delivery with replay protection. body must
// be the exact bytes received: never re-serialize parsed JSON.
//
// It checks "x-wi-signature-v2: t=<unix seconds>,v1=<hex>", the HMAC-SHA256 of
// "<t>.<body>", and rejects it when t is further than the tolerance from now: a
// captured request cannot be replayed later, and a tampered timestamp fails the
// signature. A malformed v2 header is rejected, never downgraded to the legacy
// signature. A delivery without the v2 header is rejected unless
// [VerifyOptions.AllowLegacySignature] is set. An empty secret never verifies.
func VerifyWebhook(body []byte, header http.Header, secret string, opts VerifyOptions) bool {
	if secret == "" {
		return false
	}
	v2, found := headerValue(header, signatureV2Header)
	if !found {
		if !opts.AllowLegacySignature {
			return false
		}
		legacy, _ := headerValue(header, signatureHeader)
		return legacy != "" && VerifySignature(body, legacy, secret)
	}

	var ts, v1 string
	for _, part := range strings.Split(v2, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch strings.TrimSpace(k) {
		case "t":
			ts = strings.TrimSpace(v)
		case "v1":
			v1 = strings.TrimSpace(v)
		}
	}
	t, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || v1 == "" {
		return false
	}
	got, err := hex.DecodeString(v1)
	if err != nil {
		return false
	}

	tolerance := int64(opts.ToleranceSeconds)
	if tolerance == 0 {
		tolerance = DefaultToleranceSeconds
	}
	now := opts.Now
	if now == 0 {
		now = time.Now().Unix()
	}
	if d := now - t; d > tolerance || -d > tolerance {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), got)
}

// VerifySignature checks the legacy body-only HMAC-SHA256 signature
// ("sha256=<hex>", no replay protection). Prefer [VerifyWebhook].
//
// Returns false (not an error) when the signature is wrong — that is the
// expected outcome for invalid requests; treat it as HTTP 401.
func VerifySignature(body []byte, signature, secret string) bool {
	before, after, found := strings.Cut(signature, "=")
	if !found || before != "sha256" || secret == "" {
		return false
	}
	expected, err := hex.DecodeString(after)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), expected)
}

// ParseEvent decodes a raw webhook body into an [Event].
func ParseEvent(body []byte) (*Event, error) {
	var e Event
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, fmt.Errorf("wi: parse event: %w", err)
	}
	return &e, nil
}

// WebhookHandlerFunc handles a verified, parsed webhook event.
type WebhookHandlerFunc func(event *Event) error

// WebhookHandler returns an [http.Handler] that verifies signatures (v2 only,
// see [WebhookDispatcher] to change that) and passes every event to fn.
//
//	mux.Handle("/webhook", wi.WebhookHandler(secret, func(e *wi.Event) error {
//	    log.Println(e.Event, e.SessionID)
//	    return nil
//	}))
func WebhookHandler(secret string, fn WebhookHandlerFunc) http.Handler {
	return WebhookDispatcher{Secret: secret, OnEvent: fn}
}

// WebhookDispatcher is an [http.Handler] that verifies the signature of each
// delivery and routes the event to the matching typed handler. Handlers left
// nil are skipped. A handler error answers 500, so the server retries.
//
//	mux.Handle("/webhook", wi.WebhookDispatcher{
//	    Secret: secret,
//	    OnMessage: func(e *wi.WebhookEvent[wi.IncomingMessage]) error {
//	        log.Println(e.Data.Sender, e.Data.Text)
//	        return nil
//	    },
//	})
type WebhookDispatcher struct {
	// Secret is the webhook secret that signs each delivery.
	Secret string
	// ToleranceSeconds is the max age of the signed timestamp. Zero means 300.
	ToleranceSeconds int
	// AllowLegacySignature accepts deliveries signed only with x-wi-signature
	// (replayable). Default false.
	AllowLegacySignature bool

	// OnEvent is the catch-all: it runs first, for every verified event.
	OnEvent WebhookHandlerFunc

	OnMessage           func(*WebhookEvent[IncomingMessage]) error
	OnMessageSent       func(*WebhookEvent[IncomingMessage]) error
	OnReceipt           func(*WebhookEvent[Receipt]) error
	OnConnecting        func(*WebhookEvent[Connecting]) error
	OnConnected         func(*WebhookEvent[Connected]) error
	OnDisconnected      func(*WebhookEvent[Disconnected]) error
	OnQR                func(*WebhookEvent[QREvent]) error
	OnPairingFailed     func(*WebhookEvent[PairingFailed]) error
	OnPairingSucceeded  func(*WebhookEvent[PairingSucceeded]) error
	OnPollVote          func(*WebhookEvent[PollVote]) error
	OnAccountSecurity   func(*WebhookEvent[AccountSecurity]) error
	OnAccountRestricted func(*WebhookEvent[AccountRestricted]) error
}

// ServeHTTP implements [http.Handler].
func (d WebhookDispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}

	opts := VerifyOptions{ToleranceSeconds: d.ToleranceSeconds, AllowLegacySignature: d.AllowLegacySignature}
	if !VerifyWebhook(body, r.Header, d.Secret, opts) {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}

	event, err := ParseEvent(body)
	if err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if err := d.dispatch(event); err != nil {
		if _, bad := err.(*payloadError); bad {
			http.Error(w, "invalid payload", http.StatusBadRequest)
			return
		}
		http.Error(w, "handler error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// payloadError marks a payload that does not decode into the event's type.
type payloadError struct{ error }

func route[T any](e *Event, fn func(*WebhookEvent[T]) error) error {
	if fn == nil {
		return nil
	}
	typed, err := DecodeEvent[T](e)
	if err != nil {
		return &payloadError{err}
	}
	return fn(typed)
}

func (d WebhookDispatcher) dispatch(e *Event) error {
	if d.OnEvent != nil {
		if err := d.OnEvent(e); err != nil {
			return err
		}
	}
	switch e.Event {
	case EventMessage:
		return route(e, d.OnMessage)
	case EventMessageSent:
		return route(e, d.OnMessageSent)
	case EventReceipt:
		return route(e, d.OnReceipt)
	case EventConnecting:
		return route(e, d.OnConnecting)
	case EventConnected:
		return route(e, d.OnConnected)
	case EventDisconnected:
		return route(e, d.OnDisconnected)
	case EventQR:
		return route(e, d.OnQR)
	case EventPairingFailed:
		return route(e, d.OnPairingFailed)
	case EventPairingSucceeded:
		return route(e, d.OnPairingSucceeded)
	case EventPollVote:
		return route(e, d.OnPollVote)
	case EventAccountSecurity:
		return route(e, d.OnAccountSecurity)
	case EventAccountRestricted:
		return route(e, d.OnAccountRestricted)
	}
	return nil
}
