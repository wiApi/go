package wi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVerifyWebhookEmptySecretNeverVerifies(t *testing.T) {
	body := []byte(`{"event":"message"}`)
	const now = int64(1_800_000_000)
	hd := http.Header{}
	hd.Set("x-wi-signature-v2", generateSigV2(body, "", now))
	hd.Set("x-wi-signature", generateSig(body, ""))
	if VerifyWebhook(body, hd, "", VerifyOptions{Now: now, AllowLegacySignature: true}) {
		t.Fatal("a signature made with an empty secret verified")
	}
	if VerifySignature(body, generateSig(body, ""), "") {
		t.Fatal("legacy signature with empty secret verified")
	}
}

func TestVerifyWebhookHeaderLookupIsCaseInsensitive(t *testing.T) {
	body := []byte(`{"event":"message"}`)
	const now = int64(1_800_000_000)
	// A header map built by hand, not through Header.Set (non-canonical keys).
	hd := http.Header{"X-WI-SIGNATURE-V2": {generateSigV2(body, webhookSecret, now)}}
	if !VerifyWebhook(body, hd, webhookSecret, VerifyOptions{Now: now}) {
		t.Error("upper-case v2 header not found")
	}
	hd = http.Header{"x-wi-signature": {generateSig(body, webhookSecret)}}
	if !VerifyWebhook(body, hd, webhookSecret, VerifyOptions{AllowLegacySignature: true}) {
		t.Error("lower-case legacy header not found")
	}
}

func TestVerifyWebhookDoesNotFallBackWhenV2IsBadEvenWithAllowLegacy(t *testing.T) {
	body := []byte(`{"event":"message"}`)
	const now = int64(1_800_000_000)
	good := generateSig(body, webhookSecret)

	// Wrong v1 over a valid legacy header.
	hd := http.Header{}
	hd.Set("x-wi-signature-v2", generateSigV2(body, "other-secret", now))
	hd.Set("x-wi-signature", good)
	if VerifyWebhook(body, hd, webhookSecret, VerifyOptions{Now: now, AllowLegacySignature: true}) {
		t.Error("bad v2 fell back to the valid legacy signature")
	}
	// Stale v2 over a valid legacy header.
	hd.Set("x-wi-signature-v2", generateSigV2(body, webhookSecret, now-10_000))
	if VerifyWebhook(body, hd, webhookSecret, VerifyOptions{Now: now, AllowLegacySignature: true}) {
		t.Error("stale v2 fell back to the valid legacy signature")
	}
	// Present but empty v2 header is malformed, not absent.
	hd.Set("x-wi-signature-v2", "")
	if VerifyWebhook(body, hd, webhookSecret, VerifyOptions{Now: now, AllowLegacySignature: true}) {
		t.Error("empty v2 header fell back to legacy")
	}
}

func TestVerifyWebhookV2WinsOverBadLegacy(t *testing.T) {
	body := []byte(`{"event":"message"}`)
	const now = int64(1_800_000_000)
	hd := http.Header{}
	hd.Set("x-wi-signature-v2", generateSigV2(body, webhookSecret, now))
	hd.Set("x-wi-signature", "sha256=00")
	if !VerifyWebhook(body, hd, webhookSecret, VerifyOptions{Now: now}) {
		t.Error("valid v2 rejected because of a bad legacy header")
	}
}

func dispatch(t *testing.T, d WebhookDispatcher, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
	req.Header.Set("x-wi-signature-v2", generateSigV2([]byte(body), webhookSecret, time.Now().Unix()))
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	return rec.Code
}

func TestWebhookDispatcherRoutesTypedPayloads(t *testing.T) {
	var (
		msg     *WebhookEvent[IncomingMessage]
		qr      *WebhookEvent[QREvent]
		vote    *WebhookEvent[PollVote]
		sec     *WebhookEvent[AccountSecurity]
		restr   *WebhookEvent[AccountRestricted]
		conn    *WebhookEvent[Connected]
		connect *WebhookEvent[Connecting]
		dis     *WebhookEvent[Disconnected]
		pf      *WebhookEvent[PairingFailed]
		ps      *WebhookEvent[PairingSucceeded]
		rec     *WebhookEvent[Receipt]
		sent    *WebhookEvent[IncomingMessage]
		all     []EventType
	)
	d := WebhookDispatcher{
		Secret:              webhookSecret,
		OnEvent:             func(e *Event) error { all = append(all, e.Event); return nil },
		OnMessage:           func(e *WebhookEvent[IncomingMessage]) error { msg = e; return nil },
		OnMessageSent:       func(e *WebhookEvent[IncomingMessage]) error { sent = e; return nil },
		OnReceipt:           func(e *WebhookEvent[Receipt]) error { rec = e; return nil },
		OnConnecting:        func(e *WebhookEvent[Connecting]) error { connect = e; return nil },
		OnConnected:         func(e *WebhookEvent[Connected]) error { conn = e; return nil },
		OnDisconnected:      func(e *WebhookEvent[Disconnected]) error { dis = e; return nil },
		OnQR:                func(e *WebhookEvent[QREvent]) error { qr = e; return nil },
		OnPairingFailed:     func(e *WebhookEvent[PairingFailed]) error { pf = e; return nil },
		OnPairingSucceeded:  func(e *WebhookEvent[PairingSucceeded]) error { ps = e; return nil },
		OnPollVote:          func(e *WebhookEvent[PollVote]) error { vote = e; return nil },
		OnAccountSecurity:   func(e *WebhookEvent[AccountSecurity]) error { sec = e; return nil },
		OnAccountRestricted: func(e *WebhookEvent[AccountRestricted]) error { restr = e; return nil },
	}
	env := func(event, data string) string {
		return `{"event":"` + event + `","session_id":"s1","session":{"id":"s1","name":"Vendas","phone":null},"session_metadata":{"team":"a"},"data":` + data + `,"timestamp":"2026-12-01T00:00:00Z"}`
	}
	send := func(event, data string) {
		t.Helper()
		if code := dispatch(t, d, env(event, data)); code != http.StatusNoContent {
			t.Fatalf("%s: status %d", event, code)
		}
	}

	send("message", `{"id":"m1","chat":"c@g.us","chatId":"c@g.us","sender":"1@s.whatsapp.net","pushName":"Ana","fromMe":false,"isGroup":true,"type":"button_response","button":{"id":"b1","text":"Yes"},"timestamp":1800000000,"replyTo":"m0","replyToParticipant":"2@s.whatsapp.net","mentions":["3"],"quoted":{"id":"m0","participant":"2@s.whatsapp.net"},"brandNew":true}`)
	send("message.sent", `{"id":"m2","chat":"c","sender":"","fromMe":true,"senderDevice":0,"type":"text","text":"hi","timestamp":1}`)
	send("receipt", `{"status":"read","rawType":"read","type":"read","chat":"c","sender":"s","messageIds":["m1"],"timestamp":2,"isFromMe":false,"messageFromMe":true}`)
	send("connecting", `{"at":"2026-12-01T00:00:00Z","session":{"status":"connecting","previousStatus":"disconnected","statusAt":null,"statusVersion":4,"account":{"type":"unknown","platform":null}}}`)
	send("connected", `{"phone":"5511","pushName":"Ana","platform":"smba","accountType":"business","phoneChanged":true,"previousPhone":"5500"}`)
	send("disconnected", `{"reason":"future_reason","willReconnect":false,"resume":"connect"}`)
	send("qr", `{"code":"2@abc","qrImage":"data:image/png;base64,AA"}`)
	send("pairing.failed", `{"method":"qr","reason":"timeout","at":"x"}`)
	send("pairing.succeeded", `{"method":"code","at":"x"}`)
	send("poll.vote", `{"chat":"c","sender":"s","pollId":"p","messageId":"v","fromMe":false,"timestamp":3,"selectedOptionHashes":["aa"],"votes":["A"]}`)
	send("account.security", `{"kind":"device_linked","origin":"other_device","at":"x","detail":{"device":2}}`)
	send("account.restricted", `{"is_active":true,"enforcement_type":"x","ends_at":1900000000}`)
	send("message.reaction", `{"anything":1}`) // no typed handler: still 204 and OnEvent runs

	if msg.Data.Sender != "1@s.whatsapp.net" || msg.Data.Button == nil || msg.Data.Button.ID != "b1" || msg.Data.Quoted.Participant != "2@s.whatsapp.net" || !msg.Data.IsGroup {
		t.Errorf("message = %+v", msg.Data)
	}
	if !bytes.Contains(msg.Data.Raw, []byte(`"brandNew":true`)) {
		t.Errorf("unknown fields not reachable through Raw: %s", msg.Data.Raw)
	}
	mustEq(t, "metadata", msg.SessionMetadata["team"], "a")
	mustEq(t, "session name", msg.Session.Name, "Vendas")
	if msg.Session.Phone != nil {
		t.Error("null phone must decode to nil")
	}
	if sent.Data.Sender != "" || sent.Data.SenderDevice == nil || *sent.Data.SenderDevice != 0 {
		t.Errorf("sent = %+v", sent.Data)
	}
	if rec.Data.Status != ReceiptRead || !rec.Data.MessageFromMe {
		t.Errorf("receipt = %+v", rec.Data)
	}
	if connect.Data.Session.StatusVersion != 4 || connect.Data.Session.StatusAt != nil || connect.Data.Session.Account.Platform != nil {
		t.Errorf("connecting = %+v", connect.Data)
	}
	if !conn.Data.PhoneChanged || conn.Data.AccountType != "business" || conn.Data.PreviousPhone != "5500" {
		t.Errorf("connected = %+v", conn.Data)
	}
	if dis.Data.Reason.Known() || dis.Data.WillReconnect || dis.Data.Resume != "connect" {
		t.Errorf("disconnected = %+v", dis.Data)
	}
	mustEq(t, "qr code", qr.Data.Code, "2@abc")
	mustEq(t, "pairing reason", pf.Data.Reason, PairingTimeout)
	mustEq(t, "pairing method", ps.Data.Method, PairingCode)
	if len(vote.Data.SelectedOptionHashes) != 1 || vote.Data.Votes[0] != "A" {
		t.Errorf("vote = %+v", vote.Data)
	}
	if sec.Data.Kind != SecurityDeviceLinked || sec.Data.Detail["device"] != float64(2) {
		t.Errorf("security = %+v", sec.Data)
	}
	if !restr.Data.IsActive || restr.Data.EndsAt != 1900000000 || restr.Data.EnforcementType != "x" {
		t.Errorf("restricted = %+v", restr.Data)
	}
	if len(all) != 13 || all[12] != EventMessageReaction {
		t.Errorf("catch-all saw %v", all)
	}
}

func TestWebhookDispatcherStatusCodes(t *testing.T) {
	good := `{"event":"message","session_id":"s","data":{"id":"m"},"timestamp":"x"}`

	if code := dispatch(t, WebhookDispatcher{Secret: webhookSecret, OnMessage: func(*WebhookEvent[IncomingMessage]) error { return http.ErrAbortHandler }}, good); code != http.StatusInternalServerError {
		t.Errorf("handler error = %d, want 500 so the server retries", code)
	}
	if code := dispatch(t, WebhookDispatcher{Secret: webhookSecret, OnMessage: func(*WebhookEvent[IncomingMessage]) error { return nil }},
		`{"event":"message","session_id":"s","data":"not an object","timestamp":"x"}`); code != http.StatusBadRequest {
		t.Errorf("undecodable payload = %d, want 400", code)
	}
	if code := dispatch(t, WebhookDispatcher{Secret: webhookSecret}, `nope`); code != http.StatusBadRequest {
		t.Errorf("invalid JSON = %d, want 400", code)
	}

	// Wrong secret and legacy-only are 401; legacy-only passes with the option.
	body := []byte(good)
	req := func(d WebhookDispatcher, h func(*http.Request)) int {
		r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		h(r)
		w := httptest.NewRecorder()
		d.ServeHTTP(w, r)
		return w.Code
	}
	legacy := func(r *http.Request) { r.Header.Set("x-wi-signature", generateSig(body, webhookSecret)) }
	if code := req(WebhookDispatcher{Secret: webhookSecret}, legacy); code != http.StatusUnauthorized {
		t.Errorf("legacy-only = %d, want 401", code)
	}
	if code := req(WebhookDispatcher{Secret: webhookSecret, AllowLegacySignature: true}, legacy); code != http.StatusNoContent {
		t.Errorf("legacy-only with option = %d, want 204", code)
	}
	if code := req(WebhookDispatcher{Secret: "other"}, func(r *http.Request) {
		r.Header.Set("x-wi-signature-v2", generateSigV2(body, webhookSecret, time.Now().Unix()))
	}); code != http.StatusUnauthorized {
		t.Errorf("wrong secret = %d, want 401", code)
	}
	if code := req(WebhookDispatcher{Secret: ""}, func(r *http.Request) {
		r.Header.Set("x-wi-signature-v2", generateSigV2(body, "", time.Now().Unix()))
	}); code != http.StatusUnauthorized {
		t.Errorf("empty secret = %d, want 401", code)
	}
}

func TestWebhookEventCatalog(t *testing.T) {
	events := WebhookEvents()
	if len(events) != 64 {
		t.Fatalf("catalog has %d events, want 64", len(events))
	}
	seen := map[EventType]bool{}
	for _, e := range events {
		if seen[e] {
			t.Errorf("duplicate %q", e)
		}
		seen[e] = true
	}
	for _, never := range []EventType{EventMessageDeleted, EventCallIncoming, EventCallAccepted, EventCallRejected, "messages", "connection"} {
		if seen[never] {
			t.Errorf("%q must not be in the catalog", never)
		}
	}
}

func TestIncomingMessageDecodesWithoutFromAndKeepsDeprecatedFrom(t *testing.T) {
	var m IncomingMessage
	if err := json.Unmarshal([]byte(`{"id":"1","chat":"c","sender":"s","fromMe":false,"type":"text","timestamp":1}`), &m); err != nil {
		t.Fatal(err)
	}
	mustEq(t, "sender", m.Sender, "s")
	mustEq(t, "from", m.From, "")
}
