package wi

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

const oddName = "Vendas – SP/1?x"

func mustEq[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestSessionPathEncodesNameAsOneSegment(t *testing.T) {
	m := newMock(t, ok(`{"connected":true}`))
	if _, err := m.client().Session(oddName).Status(context.Background()); err != nil {
		t.Fatal(err)
	}
	mustEq(t, "path", m.last(t).path, "/sessions/Vendas%20%E2%80%93%20SP%2F1%3Fx/status")
}

func TestStatusDecodesFullShape(t *testing.T) {
	m := newMock(t, ok(`{"connected":true,"phone":"5511","pushName":"Ana","status":"connected","paused":false,
		"canSend":true,"statusVersion":7,"changed":false,"account":{"type":"business","platform":"smba"},
		"lastPairing":{"method":"qr","result":"failed","reason":"timeout","at":"2026-12-01T00:00:00Z"},
		"lastDisconnect":{"reason":"temporary_ban","at":"2026-12-01T00:00:00Z","code":403,"retryAfterSeconds":90}}`))
	st, err := m.client().Session("s").Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "status", st.Status, StatusConnected)
	mustEq(t, "version", st.StatusVersion, 7)
	mustEq(t, "account", st.Account.Type, "business")
	mustEq(t, "platform", *st.Account.Platform, "smba")
	mustEq(t, "pairing reason", st.LastPairing.Reason, PairingTimeout)
	mustEq(t, "retry", st.LastDisconnect.RetryAfterSeconds, 90)
	if len(m.last(t).query) != 0 {
		t.Errorf("plain status sent query %v", m.last(t).query)
	}
}

func TestStatusLongPollQueryAndTimeout(t *testing.T) {
	// The server answers after 300 ms; the client timeout is 100 ms. A plain
	// status times out, a long poll raises the timeout to wait + 10 s.
	slow := newMock(t, ok(`{"status":"connected","changed":true,"statusVersion":9}`))
	slowSrv := slow.Server.Config.Handler
	slow.Server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		slowSrv.ServeHTTP(w, r)
	})
	c := slow.client(WithTimeout(100 * time.Millisecond))
	s := c.Session("s")

	if _, err := s.Status(context.Background()); err == nil {
		t.Fatal("plain status should time out at 100 ms")
	}
	st, err := s.Status(context.Background(), WithWait(1500*time.Millisecond), WithSince(8))
	if err != nil {
		t.Fatalf("long poll timed out: %v", err)
	}
	if !st.Changed || st.StatusVersion != 9 {
		t.Errorf("status = %+v", st)
	}
	q := slow.last(t).query
	mustEq(t, "wait", q.Get("wait"), "2") // rounded up to whole seconds
	mustEq(t, "since", q.Get("since"), "8")
}

func TestPauseResumeConnect(t *testing.T) {
	m := newMock(t,
		ok(`{"success":true,"paused":true}`),
		ok(`{"success":true,"paused":false,"qr":"2@abc"}`),
		ok(`{"success":true,"qr":"2@def"}`),
		reply{status: 200}, // empty 2xx body
	)
	s := m.client().Session("s")
	ctx := context.Background()

	p, err := s.Pause(ctx)
	if err != nil || !p.Paused {
		t.Fatalf("pause = %+v, %v", p, err)
	}
	mustEq(t, "pause path", m.last(t).path, "/sessions/s/pause")
	r, err := s.Resume(ctx)
	if err != nil || r.QR != "2@abc" {
		t.Fatalf("resume = %+v, %v", r, err)
	}
	mustEq(t, "resume path", m.last(t).path, "/sessions/s/resume")
	c, err := s.ConnectDetailed(ctx)
	if err != nil || c.QR != "2@def" {
		t.Fatalf("connect = %+v, %v", c, err)
	}
	if err := s.Connect(ctx); err != nil {
		t.Fatalf("empty 2xx body must not fail: %v", err)
	}
}

func TestQRAndPairPhone(t *testing.T) {
	m := newMock(t,
		ok(`{"qr":"2@x","qrImage":"data:image/png;base64,AA","status":"connecting","connected":false}`),
		ok(`{"success":true,"code":"ABCD-1234","pairCode":"ABCD-1234"}`),
	)
	s := m.client().Session("s")
	q, err := s.QR(context.Background())
	if err != nil || q.QRImage == "" || q.Status != StatusConnecting {
		t.Fatalf("qr = %+v, %v", q, err)
	}
	p, err := s.PairPhone(context.Background(), "5511999999999")
	if err != nil || p.Code != "ABCD-1234" || p.PairCode != "ABCD-1234" {
		t.Fatalf("pair = %+v, %v", p, err)
	}
	mustEq(t, "phone", m.last(t).body(t)["phone"], any("5511999999999"))
}

func TestSendRoutesAndBodies(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		path string
		call func(s *SessionClient) (*MessageResponse, error)
		want map[string]any
	}{
		{"text", "/sessions/s/messages/send-text", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendText(ctx, SendTextParams{To: "55", Text: "hi", ReplyTo: "r1", MentionAll: true})
		}, map[string]any{"to": "55", "text": "hi", "replyTo": "r1", "mentionAll": true}},
		{"image by mediaId", "/sessions/s/messages/send-image", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendImage(ctx, SendImageParams{To: "55", MediaID: "med_1", Caption: "c", Mentions: []string{"1"}})
		}, map[string]any{"to": "55", "mediaId": "med_1", "caption": "c", "mentions": []any{"1"}}},
		{"audio", "/sessions/s/messages/send-audio", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendAudio(ctx, SendAudioParams{To: "55", URL: "u", PTT: true, ReplyTo: "r"})
		}, map[string]any{"to": "55", "url": "u", "ptt": true, "replyTo": "r"}},
		{"document", "/sessions/s/messages/send-document", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendDocument(ctx, SendDocumentParams{To: "55", MediaID: "m", Filename: "a.pdf", Mimetype: "application/pdf"})
		}, map[string]any{"to": "55", "mediaId": "m", "filename": "a.pdf", "mimetype": "application/pdf"}},
		{"sticker", "/sessions/s/messages/send-sticker", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendSticker(ctx, SendStickerParams{To: "55", URL: "u", Emojis: []string{"😀"}, AccessibilityLabel: "a", PackName: "p", Publisher: "b", Audio: "au"})
		}, map[string]any{"to": "55", "url": "u", "emojis": []any{"😀"}, "accessibilityLabel": "a", "packName": "p", "publisher": "b", "audio": "au"}},
		{"poll quiz", "/sessions/s/messages/send-poll", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendPoll(ctx, SendPollParams{To: "55", Question: "q", Options: []string{"a", "b"}, PollType: PollTypeQuiz, CorrectAnswer: Int(0), MaxAnswers: 1, EndTime: 1900000000, HideParticipantName: true, AllowAddOption: true})
		}, map[string]any{"to": "55", "question": "q", "options": []any{"a", "b"}, "pollType": "quiz", "correctAnswer": float64(0), "maxAnswers": float64(1), "endTime": float64(1900000000), "hideParticipantName": true, "allowAddOption": true}},
		{"link", "/sessions/s/messages/send-link", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendLink(ctx, SendLinkParams{To: "55", URL: "https://x", Title: "t", Description: "d"})
		}, map[string]any{"to": "55", "url": "https://x", "title": "t", "description": "d"}},
		{"voice", "/sessions/s/messages/send-voice", func(s *SessionClient) (*MessageResponse, error) {
			return s.SendVoice(ctx, SendVoiceParams{To: "55", Text: "oi", Voice: &VoiceOptions{Provider: "openai", VoiceID: "v"}, ReplyTo: "r"})
		}, map[string]any{"to": "55", "text": "oi", "voice": map[string]any{"provider": "openai", "voiceId": "v"}, "replyTo": "r"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMock(t, ok(`{"success":true,"messageId":"m1"}`))
			res, err := tc.call(m.client().Session("s"))
			if err != nil {
				t.Fatal(err)
			}
			if res.ID != "m1" || res.MessageID != "m1" {
				t.Errorf("ids not mirrored: %+v", res)
			}
			got := m.last(t)
			mustEq(t, "method", got.method, http.MethodPost)
			mustEq(t, "path", got.path, tc.path)
			body := got.body(t)
			for k, want := range tc.want {
				if !equalJSON(body[k], want) {
					t.Errorf("body[%s] = %v, want %v", k, body[k], want)
				}
			}
			for k := range body {
				if _, ok := tc.want[k]; !ok {
					t.Errorf("unexpected body field %q", k)
				}
			}
		})
	}
}

func equalJSON(a, b any) bool {
	switch av := a.(type) {
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !equalJSON(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k := range av {
			if !equalJSON(av[k], bv[k]) {
				return false
			}
		}
		return true
	}
	return a == b
}

func TestSendResponseFillsIDsBothWays(t *testing.T) {
	m := newMock(t, ok(`{"id":"only-id"}`), ok(`{"messageId":"only-mid","replayed":true}`))
	s := m.client().Session("s")
	a, _ := s.SendText(context.Background(), SendTextParams{To: "1", Text: "x"})
	mustEq(t, "messageId from id", a.MessageID, "only-id")
	b, _ := s.SendText(context.Background(), SendTextParams{To: "1", Text: "x"})
	mustEq(t, "id from messageId", b.ID, "only-mid")
	if !b.Replayed {
		t.Error("replayed lost")
	}
}

func TestSendTextLinkPreviewFalseIsSentAndNilIsNot(t *testing.T) {
	m := newMock(t, ok(`{"id":"a"}`))
	s := m.client().Session("s")
	if _, err := s.SendText(context.Background(), SendTextParams{To: "1", Text: "x", LinkPreview: Bool(false)}); err != nil {
		t.Fatal(err)
	}
	if v, present := m.last(t).body(t)["linkPreview"]; !present || v != false {
		t.Errorf("linkPreview false not sent: %v %v", v, present)
	}
	if _, err := s.SendText(context.Background(), SendTextParams{To: "1", Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, present := m.last(t).body(t)["linkPreview"]; present {
		t.Error("unset linkPreview was sent")
	}
}

func TestQuotedIsSentAsReplyToAndReplyToWins(t *testing.T) {
	m := newMock(t, ok(`{"id":"a"}`))
	s := m.client().Session("s")
	ctx := context.Background()

	_, _ = s.SendImage(ctx, SendImageParams{To: "1", URL: "u", Quoted: "q"})
	b := m.last(t).body(t)
	mustEq(t, "image replyTo", b["replyTo"], any("q"))
	if _, has := b["quoted"]; has {
		t.Error("quoted was sent")
	}
	_, _ = s.SendVideo(ctx, SendVideoParams{To: "1", URL: "u", Quoted: "q", ReplyTo: "r"})
	mustEq(t, "video replyTo wins", m.last(t).body(t)["replyTo"], any("r"))
	_, _ = s.SendText(ctx, SendTextParams{To: "1", Text: "x", Quoted: "q", ReplyTo: "r"})
	mustEq(t, "text replyTo wins", m.last(t).body(t)["replyTo"], any("r"))
}

func TestIdempotencyKeyHeader(t *testing.T) {
	m := newMock(t, ok(`{"id":"a"}`))
	s := m.client().Session("s")
	ctx := context.Background()

	_, _ = s.SendText(ctx, SendTextParams{To: "1", Text: "x"}, WithIdempotencyKey("k-1"))
	mustEq(t, "header", m.last(t).header.Get("Idempotency-Key"), "k-1")
	_, _ = s.SendText(ctx, SendTextParams{To: "1", Text: "x"})
	mustEq(t, "no key", m.last(t).header.Get("Idempotency-Key"), "")
	_, _ = s.SendButtons(ctx, SendButtonsParams{To: "1", Body: "b", Buttons: []ReplyButton{{ID: "1", Text: "a"}}}, WithIdempotencyKey("k-2"))
	mustEq(t, "interactive header", m.last(t).header.Get("Idempotency-Key"), "k-2")
	_, _ = s.EditMessage(ctx, EditMessageParams{To: "1", ID: "m", Text: "t"}, WithIdempotencyKey("k-3"))
	mustEq(t, "edit header", m.last(t).header.Get("Idempotency-Key"), "k-3")
}

func TestInteractiveRoutesUseSessionIDQuery(t *testing.T) {
	ctx := context.Background()
	m := newMock(t, ok(`{"messageId":"m1"}`))
	s := m.client().Session(oddName)

	check := func(name, path string) map[string]any {
		t.Helper()
		got := m.last(t)
		mustEq(t, name+" path", got.path, path)
		mustEq(t, name+" session_id", got.query.Get("session_id"), oddName)
		mustEq(t, name+" x-instance", got.header.Get("x-instance"), "")
		return got.body(t)
	}

	if _, err := s.SendButtons(ctx, SendButtonsParams{To: "1", Body: "b", Footer: "f", Buttons: []ReplyButton{{ID: "a", Text: "A"}}, ReplyTo: "r"}); err != nil {
		t.Fatal(err)
	}
	b := check("buttons", "/chat/send/buttons")
	mustEq(t, "buttons body", b["body"], any("b"))
	mustEq(t, "buttons replyTo", b["replyTo"], any("r"))

	if _, err := s.SendCta(ctx, SendCtaParams{
		To: "1", Body: "b", Header: CtaDocument("https://x/f.pdf", "f.pdf", "application/pdf"),
		Buttons: []CtaButton{CtaURL("Site", "https://x"), CtaCopy("Pix", "000201"), CtaCall("Ligar", "+5511999999999")},
	}); err != nil {
		t.Fatal(err)
	}
	b = check("cta", "/chat/send/cta")
	hdr := b["header"].(map[string]any)
	if len(hdr) != 3 || hdr["document"] != "https://x/f.pdf" || hdr["filename"] != "f.pdf" {
		t.Errorf("cta header = %v", hdr)
	}
	btns := b["buttons"].([]any)
	first := btns[0].(map[string]any)
	if len(first) != 3 || first["type"] != "url" || first["url"] != "https://x" {
		t.Errorf("url button = %v", first)
	}
	if copyBtn := btns[1].(map[string]any); copyBtn["code"] != "000201" || copyBtn["type"] != "copy" {
		t.Errorf("copy button = %v", copyBtn)
	}
	if call := btns[2].(map[string]any); call["phone"] != "+5511999999999" || call["type"] != "call" {
		t.Errorf("call button = %v", call)
	}

	if _, err := s.SendCta(ctx, SendCtaParams{To: "1", Body: "b", Header: CtaImage("u"), Buttons: []CtaButton{CtaURL("a", "https://x")}}); err != nil {
		t.Fatal(err)
	}
	if h := m.last(t).body(t)["header"].(map[string]any); len(h) != 1 || h["image"] != "u" {
		t.Errorf("image header = %v", h)
	}

	if _, err := s.SendList(ctx, SendListParams{
		To: "1", Title: "t", Body: "b", ButtonText: "Open",
		Sections: []ListSection{{Title: "S", Rows: []ListRow{{ID: "r1", Title: "R", Description: "d"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	b = check("list", "/chat/send/list")
	mustEq(t, "buttonText", b["buttonText"], any("Open"))
	row := b["sections"].([]any)[0].(map[string]any)["rows"].([]any)[0].(map[string]any)
	mustEq(t, "row id", row["id"], any("r1"))
}

func TestInteractiveNotDeliveredIsTypedError(t *testing.T) {
	m := newMock(t, reply{status: 422, body: `{"error":{"code":"interactive_not_delivered","message":"WhatsApp refused it"}}`})
	_, err := m.client().Session("s").SendButtons(context.Background(), SendButtonsParams{To: "1", Body: "b", Buttons: []ReplyButton{{ID: "1", Text: "a"}}})
	var werr *Error
	if !errors.As(err, &werr) || werr.Code != CodeInteractiveNotDelivered || werr.Status != 422 {
		t.Fatalf("err = %v", err)
	}
}

func TestEditDeleteCheckNumber(t *testing.T) {
	ctx := context.Background()
	m := newMock(t, ok(`{"id":"m2"}`), ok(`{"success":true}`), ok(`{"isOnWhatsApp":true,"jid":"5511@s.whatsapp.net","phone":"5511"}`))
	s := m.client().Session(oddName)

	if _, err := s.EditMessage(ctx, EditMessageParams{To: "1", ID: "m1", Text: "new", LinkPreview: Bool(false)}); err != nil {
		t.Fatal(err)
	}
	got := m.last(t)
	mustEq(t, "edit path", got.path, "/chat/send/edit")
	mustEq(t, "edit session_id", got.query.Get("session_id"), oddName)
	b := got.body(t)
	mustEq(t, "edit id", b["id"], any("m1"))
	mustEq(t, "edit linkPreview", b["linkPreview"], any(false))

	if err := s.DeleteMessage(ctx, DeleteMessageParams{To: "g@g.us", ID: "m1", FromMe: Bool(false), Participant: "p@s.whatsapp.net"}); err != nil {
		t.Fatal(err)
	}
	got = m.last(t)
	mustEq(t, "delete path", got.path, "/chat/delete")
	mustEq(t, "delete session_id", got.query.Get("session_id"), oddName)
	b = got.body(t)
	if b["fromMe"] != false || b["participant"] != "p@s.whatsapp.net" {
		t.Errorf("delete body = %v", b)
	}

	res, err := s.CheckNumber(ctx, "5511")
	if err != nil || !res.IsOnWhatsApp || res.JID != "5511@s.whatsapp.net" {
		t.Fatalf("check = %+v, %v", res, err)
	}
	got = m.last(t)
	mustEq(t, "check path", got.path, "/user/check")
	mustEq(t, "check session_id", got.query.Get("session_id"), oddName)
	mustEq(t, "check body", got.body(t)["phone"], any("5511"))
}

func TestChatRoutesKeepSessionPath(t *testing.T) {
	m := newMock(t)
	s := m.client().Session("s")
	ctx := context.Background()
	_ = s.React(ctx, SendReactionParams{To: "1", MessageID: "m", Emoji: ""})
	mustEq(t, "react", m.last(t).path, "/sessions/s/chat/react")
	mustEq(t, "react emoji sent when empty", m.last(t).body(t)["emoji"], any(""))
	_ = s.MarkRead(ctx, MarkReadParams{ChatID: "c"})
	mustEq(t, "markread", m.last(t).path, "/sessions/s/chat/markread")
	_ = s.Presence(ctx, PresenceParams{ChatID: "c", Presence: PresenceComposing})
	mustEq(t, "presence", m.last(t).path, "/sessions/s/chat/presence")
}

func TestClientHeadersAndMedia(t *testing.T) {
	m := newMock(t)
	c := m.client()
	if c.Media == nil {
		t.Fatal("Client.Media is nil")
	}
	_ = c.Session("s").Connect(context.Background())
	mustEq(t, "api key", m.last(t).header.Get("x-api-key"), "test-key")
}
