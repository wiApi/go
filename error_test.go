package wi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func callErr(t *testing.T, r reply) *Error {
	t.Helper()
	m := newMock(t, r)
	_, err := m.client().Session("s").Status(context.Background())
	var werr *Error
	if !errors.As(err, &werr) {
		t.Fatalf("err = %v (%T), want *Error", err, err)
	}
	return werr
}

func TestErrorNestedShapeWithDetails(t *testing.T) {
	e := callErr(t, reply{status: 403, body: `{"error":{"code":"key_forbidden","message":"Key lacks scope","requiredScope":"sessions:write","n":3}}`})
	mustEq(t, "status", e.Status, 403)
	mustEq(t, "code", e.Code, CodeKeyForbidden)
	mustEq(t, "message", e.Message, "Key lacks scope")
	mustEq(t, "scope", e.Details["requiredScope"], any("sessions:write"))
	if _, leaked := e.Details["code"]; leaked {
		t.Error("code leaked into Details")
	}
	if e.RetryAfterSeconds != nil || e.IsRateLimited() {
		t.Errorf("unexpected retry/rate-limit: %+v", e)
	}
}

func TestErrorFlatLegacyShape(t *testing.T) {
	e := callErr(t, reply{status: 400, body: `{"error":"bad thing","code":"invalid_input"}`})
	mustEq(t, "message", e.Message, "bad thing")
	mustEq(t, "code", e.Code, CodeInvalidInput)
	e = callErr(t, reply{status: 401, body: `{"message":"Unauthorized"}`})
	mustEq(t, "message", e.Message, "Unauthorized")
}

func TestErrorNonJSONBodyFallsBackToStatusText(t *testing.T) {
	e := callErr(t, reply{status: 502, body: `<html>bad gateway</html>`})
	mustEq(t, "message", e.Message, "Bad Gateway")
	if e.Details == nil {
		t.Error("Details must never be nil")
	}
}

func TestErrorRetryAfterFromBodyThenHeader(t *testing.T) {
	e := callErr(t, reply{status: 429, body: `{"error":{"code":"send_rate_exceeded","message":"slow down","retryAfterSeconds":12}}`, header: map[string]string{"Retry-After": "99"}})
	if e.RetryAfterSeconds == nil || *e.RetryAfterSeconds != 12 {
		t.Fatalf("body must win: %v", e.RetryAfterSeconds)
	}
	if !e.IsRateLimited() {
		t.Error("429 must be rate limited")
	}
	mustEq(t, "RetryAfter", e.RetryAfter(), 12*time.Second)

	e = callErr(t, reply{status: 503, body: `{"error":{"code":"service_unavailable","message":"later"}}`, header: map[string]string{"Retry-After": "7"}})
	if e.RetryAfterSeconds == nil || *e.RetryAfterSeconds != 7 {
		t.Fatalf("header seconds: %v", e.RetryAfterSeconds)
	}
}

func TestErrorRetryAfterHTTPDate(t *testing.T) {
	at := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
	e := callErr(t, reply{status: 429, body: `{}`, header: map[string]string{"Retry-After": at}})
	if e.RetryAfterSeconds == nil || *e.RetryAfterSeconds < 28 || *e.RetryAfterSeconds > 31 {
		t.Fatalf("date delta = %v", e.RetryAfterSeconds)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	e = callErr(t, reply{status: 429, body: `{}`, header: map[string]string{"Retry-After": past}})
	if e.RetryAfterSeconds == nil || *e.RetryAfterSeconds != 0 {
		t.Fatalf("past date must clamp to 0: %v", e.RetryAfterSeconds)
	}
	e = callErr(t, reply{status: 429, body: `{}`, header: map[string]string{"Retry-After": "soon"}})
	if e.RetryAfterSeconds != nil {
		t.Fatalf("garbage Retry-After must be ignored: %v", *e.RetryAfterSeconds)
	}
}

func TestErrorsAsThroughWrapping(t *testing.T) {
	var err error = &Error{Status: 429, Code: CodeRateLimited, Message: "x"}
	wrapped := fmt.Errorf("sending: %w", err)
	var werr *Error
	if !errors.As(wrapped, &werr) || werr.Code != CodeRateLimited {
		t.Fatal("errors.As did not find *Error")
	}
}
