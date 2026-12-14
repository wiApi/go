package wi

import (
	"context"
	"regexp"
	"testing"
	"time"
)

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestWebhooksListQueryAndCursor(t *testing.T) {
	m := newMock(t, reply{status: 200, body: `[{"id":"wh_1","sessionId":"s","url":"https://x","hasSecret":true,"secretFingerprint":"abcd1234","events":["message"],"retryCount":3,"legacySignatures":false,"active":true,"consecutiveFailures":2,"lastError":null}]`,
		header: map[string]string{"X-Next-Cursor": "cur2"}})
	w := m.client().Session(oddName).Webhooks

	res, err := w.List(context.Background(), ListWebhooksOptions{Mine: true, Limit: 50, Cursor: "cur1"})
	if err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "method", got.method, "GET")
	mustEq(t, "path", got.path, "/webhooks")
	for k, v := range map[string]string{"sessionId": oddName, "mine": "true", "limit": "50", "cursor": "cur1"} {
		mustEq(t, k, got.query.Get(k), v)
	}
	mustEq(t, "next cursor", res.NextCursor, "cur2")
	hook := res.Webhooks[0]
	if hook.Secret != "" || !hook.HasSecret || *hook.SecretFingerprint != "abcd1234" || hook.LegacySignatures == nil || *hook.LegacySignatures {
		t.Errorf("hook = %+v", hook)
	}
}

func TestWebhooksListLastPageHasNoCursor(t *testing.T) {
	m := newMock(t, ok(`[]`))
	res, err := m.client().Session("s").Webhooks.List(context.Background(), ListWebhooksOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.NextCursor != "" || res.Webhooks == nil {
		t.Errorf("res = %+v", res)
	}
	q := m.last(t).query
	if len(q) != 1 || q.Get("sessionId") != "s" {
		t.Errorf("query = %v", q)
	}
}

func TestWebhooksCreateGeneratesDistinctSecretsAndKeepsGiven(t *testing.T) {
	m := newMock(t, ok(`{"id":"wh_1","sessionId":"s","url":"https://x","hasSecret":true,"events":[],"retryCount":3,"active":true}`))
	w := m.client().Session(oddName).Webhooks
	ctx := context.Background()

	seen := map[string]bool{}
	for range 3 {
		if _, err := w.Create(ctx, CreateWebhookParams{URL: "https://x/hook"}); err != nil {
			t.Fatal(err)
		}
		secret, _ := m.last(t).body(t)["secret"].(string)
		if !hex64.MatchString(secret) {
			t.Fatalf("generated secret %q is not 64 hex chars", secret)
		}
		if seen[secret] {
			t.Fatal("generated secret repeated")
		}
		seen[secret] = true
	}

	if _, err := w.Create(ctx, CreateWebhookParams{URL: "https://x/hook", Secret: "mine"}); err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "method", got.method, "POST")
	mustEq(t, "path", got.path, "/webhooks")
	b := got.body(t)
	mustEq(t, "given secret kept", b["secret"], any("mine"))
	mustEq(t, "sessionId", b["sessionId"], any(oddName))
	mustEq(t, "url", b["url"], any("https://x/hook"))
	for _, k := range []string{"retryCount", "legacySignatures", "events", "headers", "label"} {
		if _, present := b[k]; present {
			t.Errorf("unset %s was sent", k)
		}
	}
}

func TestWebhooksCreateSendsOptionsIncludingZeroAndFalse(t *testing.T) {
	m := newMock(t, ok(`{"id":"wh_1","secret":"s3","hasSecret":true}`))
	hook, err := m.client().Session("s").Webhooks.Create(context.Background(), CreateWebhookParams{
		URL: "https://x", Events: []EventType{EventMessage, EventReceipt}, Headers: map[string]string{"X-A": "1"},
		RetryCount: Int(0), Label: "prod", LegacySignatures: Bool(false),
	})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "returned secret", hook.Secret, "s3")
	b := m.last(t).body(t)
	mustEq(t, "retryCount 0 sent", b["retryCount"], any(float64(0)))
	mustEq(t, "legacySignatures false sent", b["legacySignatures"], any(false))
	mustEq(t, "label", b["label"], any("prod"))
	if !equalJSON(b["events"], []any{"message", "receipt"}) {
		t.Errorf("events = %v", b["events"])
	}
}

func TestNewWebhookSecret(t *testing.T) {
	a, err := NewWebhookSecret()
	if err != nil || !hex64.MatchString(a) {
		t.Fatalf("secret = %q, %v", a, err)
	}
	if b, _ := NewWebhookSecret(); a == b {
		t.Error("two secrets are equal")
	}
}

func TestWebhooksUpdateLabelStates(t *testing.T) {
	m := newMock(t, ok(`{"id":"wh/1"}`))
	w := m.client().Session("s").Webhooks
	ctx := context.Background()

	if _, err := w.Update(ctx, "wh/1", UpdateWebhookParams{Active: Bool(false), RetryCount: Int(0)}); err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "method", got.method, "PATCH")
	mustEq(t, "path", got.path, "/webhooks/wh%2F1")
	b := got.body(t)
	if len(b) != 2 || b["active"] != false || b["retryCount"] != float64(0) {
		t.Errorf("body = %v", b)
	}

	_, _ = w.Update(ctx, "wh", UpdateWebhookParams{Label: new("new label")})
	mustEq(t, "label set", m.last(t).body(t)["label"], any("new label"))

	_, _ = w.Update(ctx, "wh", UpdateWebhookParams{ClearLabel: true})
	if v, present := m.last(t).body(t)["label"]; !present || v != nil {
		t.Errorf("label must be null, got %v present=%v", v, present)
	}
}

func TestWebhooksDeleteDeliveriesReplay(t *testing.T) {
	ctx := context.Background()
	m := newMock(t,
		ok(`{"deleted":true,"id":"wh_1"}`),
		ok(`[{"id":"d1","event":"message","status":"failed","statusCode":500,"attempts":4,"error":"boom","createdAt":"2026-12-01T00:00:00Z"}]`),
		ok(`{"id":"d1","replayed":true,"statusCode":200}`),
	)
	w := m.client().Session("s").Webhooks

	del, err := w.Delete(ctx, "wh_1")
	if err != nil || !del.Deleted {
		t.Fatalf("delete = %+v, %v", del, err)
	}
	mustEq(t, "delete method", m.last(t).method, "DELETE")
	mustEq(t, "delete path", m.last(t).path, "/webhooks/wh_1")

	since := time.Date(2026, 12, 1, 12, 30, 0, 0, time.FixedZone("BRT", -3*3600))
	ds, err := w.Deliveries(ctx, "wh_1", ListDeliveriesOptions{Since: since, Event: "message"})
	if err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "deliveries path", got.path, "/webhooks/wh_1/deliveries")
	mustEq(t, "since RFC 3339 UTC", got.query.Get("since"), "2026-12-01T15:30:00Z")
	mustEq(t, "event", got.query.Get("event"), "message")
	if ds[0].Status != "failed" || *ds[0].StatusCode != 500 || ds[0].Attempts != 4 {
		t.Errorf("delivery = %+v", ds[0])
	}

	rep, err := w.Replay(ctx, "wh_1", "d1")
	if err != nil || !rep.Replayed {
		t.Fatalf("replay = %+v, %v", rep, err)
	}
	mustEq(t, "replay method", m.last(t).method, "POST")
	mustEq(t, "replay path", m.last(t).path, "/webhooks/wh_1/deliveries/d1/replay")

	_, _ = w.Deliveries(ctx, "wh_1", ListDeliveriesOptions{})
	if len(m.last(t).query) != 0 {
		t.Errorf("empty options sent query %v", m.last(t).query)
	}
}
