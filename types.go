package wi

// ─── Session ──────────────────────────────────────────────────────────────────

// ConnectionStatus is the state of a session. The set is open: a newer server
// may add values.
type ConnectionStatus string

const (
	StatusCreated      ConnectionStatus = "created"
	StatusConnecting   ConnectionStatus = "connecting"
	StatusConnected    ConnectionStatus = "connected"
	StatusDisconnected ConnectionStatus = "disconnected"
	StatusLoggedOut    ConnectionStatus = "logged_out"
	StatusPaused       ConnectionStatus = "paused"
)

// SessionAccount says which WhatsApp app the number uses, as reported by the
// phone at pairing.
type SessionAccount struct {
	// Type is "business", "personal" or "unknown" (not reported yet). Decide by this field.
	Type string `json:"type"`
	// Platform is the raw platform name ("smba", "smbi", "android", "iphone", ...).
	// Nil until reported.
	Platform *string `json:"platform"`
}

// LastPairing is how the last pairing attempt (QR or code) ended.
type LastPairing struct {
	Method PairingMethod `json:"method"`
	// Result is "success" or "failed".
	Result string `json:"result"`
	// Reason is only set when Result is "failed".
	Reason PairingFailureReason `json:"reason,omitempty"`
	// At is ISO 8601.
	At string `json:"at"`
}

// LastDisconnect is the last time the session went offline.
type LastDisconnect struct {
	Reason DisconnectReason `json:"reason"`
	At     string           `json:"at"`
	// Code is the failure code of the drop (for example 401, 403, 406).
	Code int `json:"code,omitempty"`
	// Detail is the same as the disconnected webhook's; "local" marks a logout you asked for.
	Detail string `json:"detail,omitempty"`
	// RetryAfterSeconds is only set on temporary_ban: seconds until the engine reconnects.
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
}

// SessionStatus is returned by [SessionClient.Status].
type SessionStatus struct {
	Connected bool   `json:"connected"`
	Phone     string `json:"phone,omitempty"`
	PushName  string `json:"pushName,omitempty"`
	// Status is the connection state.
	Status ConnectionStatus `json:"status"`
	Paused bool             `json:"paused"`
	// CanSend is true when a send now has a chance to go out: connected, not
	// paused, not logged out and no restriction on the account. It does not
	// guarantee delivery.
	CanSend bool `json:"canSend"`
	// CanSendReason is "payment_required" or "sending_frozen" when the
	// organization or the session blocks sends; empty otherwise.
	CanSendReason string `json:"canSendReason,omitempty"`
	// StatusVersion grows by 1 on every status change. Pass it to [WithSince]
	// to wait for the next change.
	StatusVersion int64 `json:"statusVersion"`
	// Changed is true when StatusVersion passed the since value, or the status
	// changed while waiting.
	Changed        bool            `json:"changed"`
	Account        *SessionAccount `json:"account,omitempty"`
	LastPairing    *LastPairing    `json:"lastPairing,omitempty"`
	LastDisconnect *LastDisconnect `json:"lastDisconnect,omitempty"`
}

// QRCode is returned by [SessionClient.QR].
type QRCode struct {
	// QR is the pairing string. Empty before Connect and after pairing.
	QR string `json:"qr,omitempty"`
	// QRImage is the QR as a PNG data URI.
	QRImage string `json:"qrImage,omitempty"`
	// Status is the connection state at the moment of the QR.
	Status ConnectionStatus `json:"status,omitempty"`
	// Connected is true with an empty QR: the number is already paired.
	Connected bool   `json:"connected,omitempty"`
	Phone     string `json:"phone,omitempty"`
}

// PairPhoneResult is returned by [SessionClient.PairPhone].
type PairPhoneResult struct {
	Success bool `json:"success,omitempty"`
	// PairCode is the 8-character code to type on the phone.
	PairCode string `json:"pairCode,omitempty"`
	// Code carries the same value as PairCode.
	Code string `json:"code,omitempty"`
}

// ConnectResult is returned by [SessionClient.ConnectDetailed].
type ConnectResult struct {
	Success bool `json:"success"`
	// QR is only set when a QR was generated (the number is not paired yet).
	QR string `json:"qr,omitempty"`
}

// PauseResult is returned by [SessionClient.Pause].
type PauseResult struct {
	Success bool `json:"success"`
	Paused  bool `json:"paused"`
}

// ResumeResult is returned by [SessionClient.Resume].
type ResumeResult struct {
	Success bool `json:"success"`
	Paused  bool `json:"paused"`
	// QR is only set when the number needs pairing.
	QR string `json:"qr,omitempty"`
}

// CheckNumberResult is returned by [SessionClient.CheckNumber].
type CheckNumberResult struct {
	IsOnWhatsApp bool `json:"isOnWhatsApp"`
	// JID is the phone JID under which the account is registered.
	JID   string `json:"jid,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// MessageResponse is returned by all Send* methods. ID and MessageID carry the
// same value.
type MessageResponse struct {
	MessageID string `json:"messageId"`
	ID        string `json:"id"`
	Success   bool   `json:"success,omitempty"`
	// Replayed is true when this is the stored answer of an earlier send with
	// the same idempotency key: nothing was sent again.
	Replayed bool `json:"replayed,omitempty"`
}

// ─── Send params ──────────────────────────────────────────────────────────────

// SendTextParams are the parameters for [SessionClient.SendText].
type SendTextParams struct {
	// Phone number or JID, e.g. "5511999999999" or "5511999999999@s.whatsapp.net"
	To   string `json:"to"`
	Text string `json:"text"`
	// ReplyTo is the ID of the message being replied to.
	ReplyTo string `json:"replyTo,omitempty"`
	// Quoted is the ID of the message to quote.
	//
	// Deprecated: use ReplyTo. It is sent as replyTo; ReplyTo wins when both are set.
	Quoted string `json:"-"`
	// Mentions are JIDs to mention. When omitted, each @<phone> in the text
	// becomes a mention in groups.
	Mentions []string `json:"mentions,omitempty"`
	// MentionAll mentions the whole group (@all). Groups only.
	MentionAll bool `json:"mentionAll,omitempty"`
	// LinkPreview false disables the preview card of the first link. Nil keeps the server default.
	LinkPreview *bool `json:"linkPreview,omitempty"`
}

// SendImageParams are the parameters for [SessionClient.SendImage]. Set
// exactly one of URL and MediaID.
type SendImageParams struct {
	To string `json:"to"`
	// URL is a public URL or a base64 data URI.
	URL string `json:"url,omitempty"`
	// MediaID is a file uploaded with [MediaClient.Upload].
	MediaID string `json:"mediaId,omitempty"`
	Caption string `json:"caption,omitempty"`
	ReplyTo string `json:"replyTo,omitempty"`
	// Quoted is the ID of the message to quote.
	//
	// Deprecated: use ReplyTo. It is sent as replyTo; ReplyTo wins when both are set.
	Quoted     string   `json:"-"`
	Mentions   []string `json:"mentions,omitempty"`
	MentionAll bool     `json:"mentionAll,omitempty"`
}

// SendAudioParams are the parameters for [SessionClient.SendAudio]. Set
// exactly one of URL and MediaID.
type SendAudioParams struct {
	To      string `json:"to"`
	URL     string `json:"url,omitempty"`
	MediaID string `json:"mediaId,omitempty"`
	// PTT sends as a voice note. Default: false.
	PTT     bool   `json:"ptt,omitempty"`
	ReplyTo string `json:"replyTo,omitempty"`
}

// SendVideoParams are the parameters for [SessionClient.SendVideo]. Set
// exactly one of URL and MediaID.
type SendVideoParams struct {
	To      string `json:"to"`
	URL     string `json:"url,omitempty"`
	MediaID string `json:"mediaId,omitempty"`
	Caption string `json:"caption,omitempty"`
	ReplyTo string `json:"replyTo,omitempty"`
	// Quoted is the ID of the message to quote.
	//
	// Deprecated: use ReplyTo. It is sent as replyTo; ReplyTo wins when both are set.
	Quoted     string   `json:"-"`
	Mentions   []string `json:"mentions,omitempty"`
	MentionAll bool     `json:"mentionAll,omitempty"`
}

// SendDocumentParams are the parameters for [SessionClient.SendDocument]. Set
// exactly one of URL and MediaID.
type SendDocumentParams struct {
	To      string `json:"to"`
	URL     string `json:"url,omitempty"`
	MediaID string `json:"mediaId,omitempty"`
	// Filename is shown to the recipient; the right extension is added when missing.
	Filename string `json:"filename,omitempty"`
	Caption  string `json:"caption,omitempty"`
	// Mimetype is only used when the type cannot be detected from the content.
	Mimetype   string   `json:"mimetype,omitempty"`
	ReplyTo    string   `json:"replyTo,omitempty"`
	Mentions   []string `json:"mentions,omitempty"`
	MentionAll bool     `json:"mentionAll,omitempty"`
}

type SendLocationParams struct {
	To        string  `json:"to"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Title     string  `json:"title,omitempty"`
	Address   string  `json:"address,omitempty"`
}

type SendContactParams struct {
	To            string `json:"to"`
	ContactName   string `json:"contactName"`
	ContactNumber string `json:"contactNumber"`
}

// SendStickerParams are the parameters for [SessionClient.SendSticker]. Set
// exactly one of URL and MediaID.
type SendStickerParams struct {
	To      string `json:"to"`
	URL     string `json:"url,omitempty"`
	MediaID string `json:"mediaId,omitempty"`
	// Emojis are up to 3 emojis used by the recipient's sticker search.
	Emojis []string `json:"emojis,omitempty"`
	// AccessibilityLabel is read by screen readers (up to 125 characters).
	AccessibilityLabel string `json:"accessibilityLabel,omitempty"`
	// PackName is shown when the sticker is opened.
	PackName string `json:"packName,omitempty"`
	// Publisher is shown when the sticker is opened.
	Publisher string `json:"publisher,omitempty"`
	// Audio is a URL or base64 of a sound the sticker plays on the recipient's side (max 30 s).
	Audio   string `json:"audio,omitempty"`
	ReplyTo string `json:"replyTo,omitempty"`
}

// PollType is the kind of a poll.
type PollType string

const (
	PollTypePoll PollType = "poll"
	// PollTypeQuiz takes a single answer and requires CorrectAnswer.
	PollTypeQuiz PollType = "quiz"
)

type SendPollParams struct {
	To       string `json:"to"`
	Question string `json:"question"`
	// Options has at least 2 entries.
	Options []string `json:"options"`
	// MultipleAnswers allows choosing every option (becomes MaxAnswers).
	MultipleAnswers bool `json:"multipleAnswers,omitempty"`
	// MaxAnswers is the maximum answers per person (default 1).
	MaxAnswers int `json:"maxAnswers,omitempty"`
	// EndTime closes the poll at this Unix time in seconds (in the future).
	EndTime int64 `json:"endTime,omitempty"`
	// HideParticipantName hides who voted for each option.
	HideParticipantName bool `json:"hideParticipantName,omitempty"`
	// AllowAddOption lets members add options.
	AllowAddOption bool `json:"allowAddOption,omitempty"`
	// PollType is "poll" (default) or "quiz".
	PollType PollType `json:"pollType,omitempty"`
	// CorrectAnswer is the index (from 0) of the right option. Only with [PollTypeQuiz].
	CorrectAnswer *int `json:"correctAnswer,omitempty"`
}

type SendLinkParams struct {
	To          string `json:"to"`
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// VoiceOptions picks the voice of [SessionClient.SendVoice].
type VoiceOptions struct {
	// Provider is "elevenlabs" or "openai".
	Provider string `json:"provider,omitempty"`
	VoiceID  string `json:"voiceId,omitempty"`
}

// SendVoiceParams are the parameters for [SessionClient.SendVoice]: text to
// speech, sent as a voice note.
type SendVoiceParams struct {
	To string `json:"to"`
	// Text to speak, up to 4000 characters.
	Text string `json:"text"`
	// Voice overrides the session's voice (or the account default).
	Voice   *VoiceOptions `json:"voice,omitempty"`
	ReplyTo string        `json:"replyTo,omitempty"`
}

type SendReactionParams struct {
	To        string `json:"to"`
	MessageID string `json:"messageId"`
	// Emoji character, or empty string to remove the reaction.
	Emoji string `json:"emoji"`
}

// EditMessageParams are the parameters for [SessionClient.EditMessage].
type EditMessageParams struct {
	// To is the chat of the message (number or JID).
	To string `json:"to"`
	// ID of the message to edit; only messages this session sent.
	ID   string `json:"id"`
	Text string `json:"text"`
	// Mentions are JIDs to mention; when omitted, each @<phone> in the text becomes a mention.
	Mentions []string `json:"mentions,omitempty"`
	// LinkPreview false disables the preview card of the first link.
	LinkPreview *bool `json:"linkPreview,omitempty"`
}

// DeleteMessageParams are the parameters for [SessionClient.DeleteMessage].
type DeleteMessageParams struct {
	// To is the chat of the message (number or JID).
	To string `json:"to"`
	// ID of the message to delete for everyone.
	ID string `json:"id"`
	// FromMe false deletes someone else's message as a group admin. Nil means true.
	FromMe *bool `json:"fromMe,omitempty"`
	// Participant is the author of the message, when deleting someone else's in a group.
	Participant string `json:"participant,omitempty"`
}

// ─── Chat params ──────────────────────────────────────────────────────────────

type MarkReadParams struct {
	ChatID        string `json:"chatId"`
	LastMessageID string `json:"lastMessageId,omitempty"`
}

// PresenceType is the presence state to broadcast.
type PresenceType string

const (
	PresenceComposing PresenceType = "composing"
	PresenceRecording PresenceType = "recording"
	PresencePaused    PresenceType = "paused"
)

type PresenceParams struct {
	ChatID   string       `json:"chatId"`
	Presence PresenceType `json:"presence"`
}

// Bool returns a pointer to v, for the optional bool fields of the params
// (LinkPreview, FromMe, ...) where false must be sent.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v, for the optional int fields of the params
// (CorrectAnswer, RetryCount) where 0 must be sent.
func Int(v int) *int { return &v }
