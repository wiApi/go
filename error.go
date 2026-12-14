package wi

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Stable error codes documented by the API (https://docs.wi.api.br/api/errors/).
// Branch on [Error.Code], never on the message. The set is open: a newer
// server can add codes, so keep a default branch.
const (
	// Auth and limits.
	CodeUnauthorized     = "unauthorized"
	CodeAPIKeyExpired    = "api_key_expired"
	CodeRateLimited      = "rate_limited"
	CodeSendRateExceeded = "send_rate_exceeded"
	CodeSendingFrozen    = "sending_frozen"
	CodePaymentRequired  = "payment_required"

	// Permission.
	CodeKeyForbidden     = "key_forbidden"
	CodeIPNotAllowed     = "ip_not_allowed"
	CodeSessionForbidden = "session_forbidden"
	CodeInstanceLimit    = "instance_limit"
	CodeNoOrganization   = "no_organization"
	CodeChatRefused      = "chat_refused"
	CodeNotInGroup       = "not_in_group"
	CodeGroupAdminsOnly  = "group_admins_only"

	// Session and connection.
	CodeSessionNotFound      = "session_not_found"
	CodeSessionNotInInstall  = "session_not_in_installation"
	CodeSessionNameAmbiguous = "session_name_ambiguous"
	CodeMissingSession       = "missing_session"
	CodeNotConnected         = "not_connected"
	CodeLoggedOut            = "logged_out"
	CodeEngineUnreachable    = "engine_unreachable"
	CodeEngineError          = "engine_error"
	CodeServiceUnavailable   = "service_unavailable"
	CodeUpstreamError        = "upstream_error"

	// Request.
	CodeInvalidInput            = "invalid_input"
	CodeInvalidJID              = "invalid_jid"
	CodeInvalidName             = "invalid_name"
	CodeInvalidMetadata         = "invalid_metadata"
	CodeInvalidEvents           = "invalid_events"
	CodeInvalidIdempotencyKey   = "invalid_idempotency_key"
	CodeURLNotAllowed           = "url_not_allowed"
	CodeNotFound                = "not_found"
	CodeNotOnWhatsApp           = "not_on_whatsapp"
	CodeNameTaken               = "name_taken"
	CodeConflict                = "conflict"
	CodeIdempotencyConflict     = "idempotency_conflict"
	CodeIdempotencyInProgress   = "idempotency_in_progress"
	CodeInteractiveNotDelivered = "interactive_not_delivered"
	CodeMediaFailed             = "media_failed"
	CodeUploadFailed            = "upload_failed"
	CodeMediaGone               = "media_gone"
	CodeUnsupported             = "unsupported"

	// Media by mediaId.
	CodeMediaNotFound     = "media_not_found"
	CodeMediaNotReady     = "media_not_ready"
	CodeMediaTooLarge     = "media_too_large"
	CodeUploadURLInvalid  = "upload_url_invalid"
	CodeUploadURLExpired  = "upload_url_expired"
	CodeUploadAlreadyUsed = "upload_already_used"
	CodeSizeMismatch      = "size_mismatch"
	CodeHashMismatch      = "hash_mismatch"
	CodeMimeMismatch      = "mime_mismatch"
	CodeInternalError     = "internal_error"
)

// Error is returned when the API responds with a 4xx or 5xx status. Use
// [errors.As] to read it:
//
//	var werr *wi.Error
//	if errors.As(err, &werr) && werr.Code == wi.CodeSendRateExceeded { ... }
type Error struct {
	// Status is the HTTP status of the response.
	Status int
	// Message is the human-readable message; do not branch on it.
	Message string
	// Code is the stable error code, when the API sent one (see the Code constants).
	Code string
	// RetryAfterSeconds is how long to wait before retrying: the body's
	// retryAfterSeconds, else the Retry-After header (seconds or HTTP date).
	// Set on 429 and on errors that send Retry-After. Nil when absent.
	RetryAfterSeconds *int
	// Details holds the other fields of the error object (for example
	// requiredScope, reason, frozenAt). Never nil.
	Details map[string]any
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("wi: HTTP %d %s (%s)", e.Status, e.Message, e.Code)
	}
	return fmt.Sprintf("wi: HTTP %d %s", e.Status, e.Message)
}

// IsRateLimited reports a 429: wait [Error.RetryAfterSeconds] and repeat.
func (e *Error) IsRateLimited() bool { return e.Status == http.StatusTooManyRequests }

// RetryAfter returns RetryAfterSeconds as a duration, or 0 when absent.
func (e *Error) RetryAfter() time.Duration {
	if e.RetryAfterSeconds == nil {
		return 0
	}
	return time.Duration(*e.RetryAfterSeconds) * time.Second
}

func parseErrorResponse(res *http.Response) *Error {
	e := &Error{
		Status:  res.StatusCode,
		Message: http.StatusText(res.StatusCode),
		Details: map[string]any{},
	}

	// Current shape: {"error":{"code","message",...extra}}. The legacy flat
	// shape {"error":"...","message":"...","code":"..."} is still read.
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err == nil && body != nil {
		source := body
		if nested, ok := body["error"].(map[string]any); ok {
			source = nested
			setString(&e.Message, nested["message"])
			setString(&e.Code, nested["code"])
		} else {
			setString(&e.Message, body["error"])
			setString(&e.Message, body["message"])
			setString(&e.Code, body["code"])
		}
		for k, v := range source {
			if k != "code" && k != "message" && k != "error" {
				e.Details[k] = v
			}
		}
		if n, ok := source["retryAfterSeconds"].(float64); ok {
			e.setRetryAfter(n)
		} else if n, ok := body["retryAfterSeconds"].(float64); ok {
			e.setRetryAfter(n)
		}
	}

	if e.RetryAfterSeconds == nil {
		e.RetryAfterSeconds = parseRetryAfter(res.Header.Get("Retry-After"), time.Now())
	}
	return e
}

func setString(dst *string, v any) {
	if s, ok := v.(string); ok && s != "" {
		*dst = s
	}
}

func (e *Error) setRetryAfter(n float64) {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return
	}
	s := int(math.Ceil(n))
	e.RetryAfterSeconds = &s
}

// parseRetryAfter reads a Retry-After value: delta-seconds or an HTTP date.
func parseRetryAfter(v string, now time.Time) *int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return &n
	}
	at, err := http.ParseTime(v)
	if err != nil {
		return nil
	}
	s := max(0, int(math.Ceil(at.Sub(now).Seconds())))
	return &s
}
