package wi

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"
)

// SessionClient is a scoped client for a single WhatsApp session.
// Obtain one via [Client.Session].
type SessionClient struct {
	// Groups are the group routes of this session.
	Groups *GroupsClient
	// Webhooks are the webhook registrations of this session.
	Webhooks *WebhooksClient

	id     string
	client *Client
}

// path returns the percent-encoded /sessions/{id}<suffix> path.
func (s *SessionClient) path(suffix string) string {
	return "/sessions/" + segment(s.id) + suffix
}

func (s *SessionClient) get(ctx context.Context, suffix string, out any) error {
	_, err := s.client.send(ctx, request{method: http.MethodGet, path: s.path(suffix)}, out)
	return err
}

func (s *SessionClient) post(ctx context.Context, suffix string, body, out any, opts ...SendOption) error {
	r := applySend(request{method: http.MethodPost, path: s.path(suffix), body: body}, opts)
	_, err := s.client.send(ctx, r, out)
	return err
}

// ─── Session lifecycle ────────────────────────────────────────────────────────

// StatusOption tunes [SessionClient.Status] into a long poll.
type StatusOption func(*request)

// WithWait makes Status wait up to d (rounded up to whole seconds, 1 to 50)
// for a change before answering. The request timeout is raised to cover the wait.
func WithWait(d time.Duration) StatusOption {
	return func(r *request) {
		secs := int(math.Ceil(d.Seconds()))
		if secs <= 0 {
			return
		}
		r.setQuery("wait", strconv.Itoa(secs))
		r.minTimeout = time.Duration(secs)*time.Second + longPollMargin
	}
}

// WithSince is the last StatusVersion you know: Status answers right away when
// the session has a newer one, otherwise it waits (see [WithWait]).
func WithSince(statusVersion int64) StatusOption {
	return func(r *request) { r.setQuery("since", strconv.FormatInt(statusVersion, 10)) }
}

// longPollMargin is the extra time on top of the wait before a long poll is cut.
const longPollMargin = 10 * time.Second

// Status returns the connection state of the session. With [WithWait] it is a
// long poll: it answers as soon as StatusVersion passes the [WithSince] value or
// the status changes, or at the end of the wait with Changed false.
//
//	st, _ := session.Status(ctx)
//	next, _ := session.Status(ctx, wi.WithWait(30*time.Second), wi.WithSince(st.StatusVersion))
func (s *SessionClient) Status(ctx context.Context, opts ...StatusOption) (*SessionStatus, error) {
	r := request{method: http.MethodGet, path: s.path("/status")}
	for _, o := range opts {
		o(&r)
	}
	var out SessionStatus
	if _, err := s.client.send(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// QR returns the current QR code (the pairing string and a PNG data URI) and
// the connection state behind it. Empty QR fields mean no QR is pending.
func (s *SessionClient) QR(ctx context.Context) (*QRCode, error) {
	var out QRCode
	if err := s.get(ctx, "/qr", &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Connect initiates the WhatsApp connection flow.
// Poll [SessionClient.Status] or [SessionClient.QR] for progress, or use
// [SessionClient.ConnectDetailed] to get the first QR.
func (s *SessionClient) Connect(ctx context.Context) error {
	return s.post(ctx, "/connect", nil, nil)
}

// ConnectDetailed starts the connection flow like [SessionClient.Connect] and
// returns the answer: QR is set when the number is not paired yet.
func (s *SessionClient) ConnectDetailed(ctx context.Context) (*ConnectResult, error) {
	var out ConnectResult
	if err := s.post(ctx, "/connect", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Disconnect closes the WhatsApp connection without removing session keys.
func (s *SessionClient) Disconnect(ctx context.Context) error {
	return s.post(ctx, "/disconnect", nil, nil)
}

// Logout disconnects and deletes session keys. The session must be re-paired.
func (s *SessionClient) Logout(ctx context.Context) error {
	return s.post(ctx, "/logout", nil, nil)
}

// Pause is a durable pause: it survives restarts and turns off automatic reconnection.
func (s *SessionClient) Pause(ctx context.Context) (*PauseResult, error) {
	var out PauseResult
	if err := s.post(ctx, "/pause", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Resume clears the pause and reconnects. QR is only set when the number needs pairing.
func (s *SessionClient) Resume(ctx context.Context) (*ResumeResult, error) {
	var out ResumeResult
	if err := s.post(ctx, "/resume", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PairPhone requests a pairing code for the given phone number.
// Returns an 8-character code the user enters on their phone.
func (s *SessionClient) PairPhone(ctx context.Context, phone string) (*PairPhoneResult, error) {
	var out PairPhoneResult
	if err := s.post(ctx, "/pairphone", map[string]string{"phone": phone}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CheckNumber reports whether a number has a WhatsApp account and under which
// JID. Brazilian numbers are checked with and without the 9th digit, like sends.
func (s *SessionClient) CheckNumber(ctx context.Context, phone string) (*CheckNumberResult, error) {
	var out CheckNumberResult
	r := request{method: http.MethodPost, path: "/user/check", body: map[string]string{"phone": phone}, session: s.id}
	if _, err := s.client.send(ctx, r, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ─── Send ─────────────────────────────────────────────────────────────────────

// sendMessage posts a send and fills ID and MessageID from each other.
func (s *SessionClient) sendMessage(ctx context.Context, r request, opts []SendOption) (*MessageResponse, error) {
	var out MessageResponse
	if _, err := s.client.send(ctx, applySend(r, opts), &out); err != nil {
		return nil, err
	}
	if out.MessageID == "" {
		out.MessageID = out.ID
	}
	if out.ID == "" {
		out.ID = out.MessageID
	}
	return &out, nil
}

func (s *SessionClient) sendSession(ctx context.Context, suffix string, body any, opts []SendOption) (*MessageResponse, error) {
	return s.sendMessage(ctx, request{method: http.MethodPost, path: s.path(suffix), body: body}, opts)
}

// orReplyTo sends the deprecated quoted message ID as replyTo; replyTo wins.
func orReplyTo(replyTo, quoted string) string {
	if replyTo != "" {
		return replyTo
	}
	return quoted
}

// SendText sends a text message. Pass [WithIdempotencyKey] to make a retry safe.
func (s *SessionClient) SendText(ctx context.Context, p SendTextParams, opts ...SendOption) (*MessageResponse, error) {
	p.ReplyTo = orReplyTo(p.ReplyTo, p.Quoted)
	return s.sendSession(ctx, "/messages/send-text", p, opts)
}

// SendImage sends an image by URL or MediaID.
func (s *SessionClient) SendImage(ctx context.Context, p SendImageParams, opts ...SendOption) (*MessageResponse, error) {
	p.ReplyTo = orReplyTo(p.ReplyTo, p.Quoted)
	return s.sendSession(ctx, "/messages/send-image", p, opts)
}

// SendAudio sends an audio by URL or MediaID; PTT sends a voice note.
func (s *SessionClient) SendAudio(ctx context.Context, p SendAudioParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-audio", p, opts)
}

// SendVideo sends a video by URL or MediaID.
func (s *SessionClient) SendVideo(ctx context.Context, p SendVideoParams, opts ...SendOption) (*MessageResponse, error) {
	p.ReplyTo = orReplyTo(p.ReplyTo, p.Quoted)
	return s.sendSession(ctx, "/messages/send-video", p, opts)
}

// SendDocument sends a document by URL or MediaID.
func (s *SessionClient) SendDocument(ctx context.Context, p SendDocumentParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-document", p, opts)
}

func (s *SessionClient) SendLocation(ctx context.Context, p SendLocationParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-location", p, opts)
}

func (s *SessionClient) SendContact(ctx context.Context, p SendContactParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-contact", p, opts)
}

// SendSticker sends a sticker by URL or MediaID.
func (s *SessionClient) SendSticker(ctx context.Context, p SendStickerParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-sticker", p, opts)
}

func (s *SessionClient) SendPoll(ctx context.Context, p SendPollParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-poll", p, opts)
}

// SendLink sends a link with a preview card.
func (s *SessionClient) SendLink(ctx context.Context, p SendLinkParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-link", p, opts)
}

// SendVoice turns Text into speech with the session's voice (or p.Voice) and
// sends it as a voice note. It needs a voice key on the account.
func (s *SessionClient) SendVoice(ctx context.Context, p SendVoiceParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendSession(ctx, "/messages/send-voice", p, opts)
}

func (s *SessionClient) React(ctx context.Context, p SendReactionParams) error {
	return s.post(ctx, "/chat/react", p, nil)
}

// EditMessage replaces the text of a message this session sent (POST /chat/send/edit).
func (s *SessionClient) EditMessage(ctx context.Context, p EditMessageParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendInstance(ctx, "/chat/send/edit", p, opts)
}

// DeleteMessage deletes a message for everyone (POST /chat/delete). In groups
// an admin can delete someone else's message: set FromMe to false and Participant.
func (s *SessionClient) DeleteMessage(ctx context.Context, p DeleteMessageParams) error {
	_, err := s.client.send(ctx, request{method: http.MethodPost, path: "/chat/delete", body: p, session: s.id}, nil)
	return err
}

// ─── Chat ─────────────────────────────────────────────────────────────────────

func (s *SessionClient) MarkRead(ctx context.Context, p MarkReadParams) error {
	return s.post(ctx, "/chat/markread", p, nil)
}

func (s *SessionClient) Presence(ctx context.Context, p PresenceParams) error {
	return s.post(ctx, "/chat/presence", p, nil)
}
