package wi

import (
	"encoding/json"
	"fmt"
)

// EventType is the name of a webhook event. The set is open: a newer server
// can add events, and an unknown name still decodes.
type EventType string

// Event names the server delivers (https://docs.wi.api.br/api/webhooks/#eventos).
// MessageHistory, HistoryChats and HistoryContacts are only delivered to
// webhooks that list them by name.
const (
	EventMessage              EventType = "message"
	EventMessageSent          EventType = "message.sent"
	EventReceipt              EventType = "receipt"
	EventMessageEdit          EventType = "message.edit"
	EventMessageDelete        EventType = "message.delete"
	EventMessageReaction      EventType = "message.reaction"
	EventPollVote             EventType = "poll.vote"
	EventAIGenerationDone     EventType = "ai.generation.completed"
	EventAIImage              EventType = "ai.image"
	EventMessageStar          EventType = "message.star"
	EventMessageDeleteForMe   EventType = "message.delete_for_me"
	EventMessageUndecryptable EventType = "message.undecryptable"
	EventMessageHistory       EventType = "message.history"
	EventHistorySync          EventType = "history.sync"
	EventHistoryChats         EventType = "history.chats"
	EventHistoryContacts      EventType = "history.contacts"
	EventOfflineSync          EventType = "offline.sync"
	EventConnecting           EventType = "connecting"
	EventConnected            EventType = "connected"
	EventDisconnected         EventType = "disconnected"
	EventQR                   EventType = "qr"
	EventPairingFailed        EventType = "pairing.failed"
	EventPairingSucceeded     EventType = "pairing.succeeded"
	EventCallOffer            EventType = "call_offer"
	EventCallOutgoing         EventType = "call_outgoing"
	EventCallActive           EventType = "call_active"
	EventCallTerminate        EventType = "call_terminate"
	EventCallReject           EventType = "call_reject"
	EventPresence             EventType = "presence"
	EventChatPresence         EventType = "chat_presence"
	EventContactUpdate        EventType = "contact.update"
	EventPictureUpdate        EventType = "picture.update"
	EventContactAbout         EventType = "contact.about"
	EventUserStatusMute       EventType = "user.status_mute"
	EventPushnameSelf         EventType = "pushname.self"
	EventBlocklistUpdate      EventType = "blocklist.update"
	EventIdentityChange       EventType = "identity.change"
	EventPrivacyUpdate        EventType = "privacy.update"
	EventChatUpdate           EventType = "chat.update"
	EventGroupUpdate          EventType = "group.update"
	EventLabelChat            EventType = "label.chat"
	EventLabelMessage         EventType = "label.message"
	EventLabelEdit            EventType = "label.edit"
	EventNewsletterJoin       EventType = "newsletter.join"
	EventNewsletterLeave      EventType = "newsletter.leave"
	EventNewsletterMute       EventType = "newsletter.mute"
	EventNewsletterUpdate     EventType = "newsletter.update"
	EventAccountRestricted    EventType = "account.restricted"
	EventAccountSecurity      EventType = "account.security"
	EventAppStateError        EventType = "appstate.error"
	EventAppStateRecovered    EventType = "appstate.recovered"
	EventConnectionUnstable   EventType = "connection.unstable"
	EventConnectionError      EventType = "connection.error"
	EventCall                 EventType = "call"
	// EventCallAcceptedBySession is "call_accepted": a call this session accepted.
	EventCallAcceptedBySession EventType = "call_accepted"
	EventCallAcceptFailed      EventType = "call_accept_failed"
	EventEventResponse         EventType = "event.response"
	EventEventResponseFailed   EventType = "event.response.failed"
	EventPasskeyRequest        EventType = "passkey.request"
	EventPasskeyConfirmation   EventType = "passkey.confirmation"
	EventPasskeyError          EventType = "passkey.error"
	EventCallTranscript        EventType = "call.transcript"
	EventCallAgentState        EventType = "call.agent_state"
	EventCallAgentResult       EventType = "call.agent_result"
)

// Names the server never sends. Kept so existing code compiles.
const (
	// Deprecated: never sent; the server sends [EventMessageDelete].
	EventMessageDeleted EventType = "message.deleted"
	// Deprecated: never sent; calls arrive as [EventCallOffer].
	EventCallIncoming EventType = "call.incoming"
	// Deprecated: never sent; an accepted call arrives as [EventCallAcceptedBySession] or [EventCallActive].
	EventCallAccepted EventType = "call.accepted"
	// Deprecated: never sent; calls arrive as [EventCallReject].
	EventCallRejected EventType = "call.rejected"
)

// WebhookEvents returns the event catalog: every name a webhook can subscribe
// to (the events array of [WebhooksClient.Create]).
func WebhookEvents() []EventType {
	return []EventType{
		EventMessage, EventMessageSent, EventReceipt, EventMessageEdit, EventMessageDelete,
		EventMessageReaction, EventPollVote, EventAIGenerationDone, EventAIImage, EventMessageStar,
		EventMessageDeleteForMe, EventMessageUndecryptable, EventMessageHistory, EventHistorySync,
		EventHistoryChats, EventHistoryContacts, EventOfflineSync, EventConnecting, EventConnected,
		EventDisconnected, EventQR, EventPairingFailed, EventPairingSucceeded, EventCallOffer,
		EventCallOutgoing, EventCallActive, EventCallTerminate, EventCallReject, EventPresence,
		EventChatPresence, EventContactUpdate, EventPictureUpdate, EventContactAbout,
		EventUserStatusMute, EventPushnameSelf, EventBlocklistUpdate, EventIdentityChange,
		EventPrivacyUpdate, EventChatUpdate, EventGroupUpdate, EventLabelChat, EventLabelMessage,
		EventLabelEdit, EventNewsletterJoin, EventNewsletterLeave, EventNewsletterMute,
		EventNewsletterUpdate, EventAccountRestricted, EventAccountSecurity, EventAppStateError,
		EventAppStateRecovered, EventConnectionUnstable, EventConnectionError, EventCall,
		EventCallAcceptedBySession, EventCallAcceptFailed, EventEventResponse,
		EventEventResponseFailed, EventPasskeyRequest, EventPasskeyConfirmation, EventPasskeyError,
		EventCallTranscript, EventCallAgentState, EventCallAgentResult,
	}
}

// EventSession is the session that produced an event.
type EventSession struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Phone is nil while the session has no number.
	Phone *string `json:"phone"`
}

// Event is a raw webhook event. Use [ParseEvent] to decode it, then
// [DecodeEvent] (or [EventData]) for the typed payload.
type Event struct {
	Event     EventType     `json:"event"`
	SessionID string        `json:"session_id"`
	Session   *EventSession `json:"session,omitempty"`
	// SessionMetadata is the session's metadata (labels set with `metadata` on
	// POST /sessions or PATCH /sessions/{id}) when the event was sent, so you can
	// route on it without a lookup. Empty when the session has none, and nil on a
	// server older than this field.
	SessionMetadata map[string]string `json:"session_metadata,omitempty"`
	Data            json.RawMessage   `json:"data"`
	Timestamp       string            `json:"timestamp"`
}

// WebhookEvent is an [Event] whose Data is decoded into T (for example
// [IncomingMessage] or [Receipt]).
type WebhookEvent[T any] struct {
	Event           EventType         `json:"event"`
	SessionID       string            `json:"session_id"`
	Session         *EventSession     `json:"session,omitempty"`
	SessionMetadata map[string]string `json:"session_metadata,omitempty"`
	Data            T                 `json:"data"`
	Timestamp       string            `json:"timestamp"`
}

// EventData decodes the payload of e into T.
func EventData[T any](e *Event) (T, error) {
	var data T
	if len(e.Data) == 0 {
		return data, nil
	}
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return data, fmt.Errorf("wi: decode %s data: %w", e.Event, err)
	}
	return data, nil
}

// DecodeEvent returns e with its payload decoded into T.
func DecodeEvent[T any](e *Event) (*WebhookEvent[T], error) {
	data, err := EventData[T](e)
	if err != nil {
		return nil, err
	}
	return &WebhookEvent[T]{
		Event:           e.Event,
		SessionID:       e.SessionID,
		Session:         e.Session,
		SessionMetadata: e.SessionMetadata,
		Data:            data,
		Timestamp:       e.Timestamp,
	}, nil
}

// ButtonResponse is the button a user tapped (type "button_response").
type ButtonResponse struct {
	// ID is the one you set when sending.
	ID   string `json:"id"`
	Text string `json:"text"`
}

// ListResponse is the row a user chose (type "list_response").
type ListResponse struct {
	RowID string `json:"rowId"`
	Title string `json:"title"`
}

// QuotedMessage is the message a reply points to.
type QuotedMessage struct {
	ID string `json:"id"`
	// Participant is the author of the original message.
	Participant string `json:"participant,omitempty"`
}

// IncomingMessage is the data payload for [EventMessage] and [EventMessageSent].
type IncomingMessage struct {
	ID   string `json:"id"`
	Chat string `json:"chat"`
	// ChatID and RemoteJID carry the same value as Chat, for integrations
	// written for other APIs.
	ChatID    string `json:"chatId,omitempty"`
	RemoteJID string `json:"remoteJid,omitempty"`
	// Sender is who sent the message. Always present; empty on some message.sent echoes.
	Sender string `json:"sender"`
	// From is never sent by the server.
	//
	// Deprecated: use Sender.
	From     string `json:"from,omitempty"`
	PushName string `json:"pushName,omitempty"`
	FromMe   bool   `json:"fromMe"`
	// SenderDevice is only set on fromMe messages: the device that sent it (0 is
	// the phone). Nil when sent through the API.
	SenderDevice *int `json:"senderDevice,omitempty"`
	IsGroup      bool `json:"isGroup,omitempty"`
	// Type is open: text, image, audio, video, document, sticker, location,
	// contact, poll, poll_result, button_response, list_response, group_invite,
	// event, interactive, undecryptable, revoked, unknown, ...
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Caption  string `json:"caption,omitempty"`
	MediaURL string `json:"mediaUrl,omitempty"`
	Mimetype string `json:"mimetype,omitempty"`
	Filename string `json:"filename,omitempty"`
	// PTT is true for a voice note (push to talk).
	PTT bool `json:"ptt,omitempty"`
	// Transcript is set on voice notes when the session transcribes them.
	Transcript         string  `json:"transcript,omitempty"`
	TranscriptLanguage string  `json:"transcriptLanguage,omitempty"`
	Latitude           float64 `json:"latitude,omitempty"`
	Longitude          float64 `json:"longitude,omitempty"`
	// Timestamp is unix seconds.
	Timestamp int64 `json:"timestamp"`
	// ReplyTo is the ID of the quoted message, when this is a reply.
	ReplyTo            string          `json:"replyTo,omitempty"`
	ReplyToParticipant string          `json:"replyToParticipant,omitempty"`
	Mentions           []string        `json:"mentions,omitempty"`
	Button             *ButtonResponse `json:"button,omitempty"`
	List               *ListResponse   `json:"list,omitempty"`
	Quoted             *QuotedMessage  `json:"quoted,omitempty"`

	// Raw is the payload as received, for fields this version does not know.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the message and keeps the payload in Raw.
func (m *IncomingMessage) UnmarshalJSON(b []byte) error {
	type plain IncomingMessage
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*m = IncomingMessage(p)
	m.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// DisconnectReason says why a session went offline. The set is closed, but a
// newer server may add a value: decoding never fails on one, so branch on
// [Disconnected.WillReconnect] for a reason you do not know ([DisconnectReason.Known]).
type DisconnectReason string

const (
	// DisconnectTransient is a network or WhatsApp drop the engine retries by itself.
	DisconnectTransient DisconnectReason = "transient"
	// DisconnectManual is a disconnect you asked for.
	DisconnectManual DisconnectReason = "manual"
	// DisconnectPaused is a durable pause you asked for; resume it explicitly.
	DisconnectPaused DisconnectReason = "paused"
	// DisconnectLoggedOut means the link was removed; pair again.
	DisconnectLoggedOut DisconnectReason = "logged_out"
	// DisconnectReplaced means another client took over the session.
	DisconnectReplaced DisconnectReason = "replaced"
	// DisconnectTemporaryBan is a temporary ban; the engine reconnects after RetryAfterSeconds.
	DisconnectTemporaryBan DisconnectReason = "temporary_ban"
	// DisconnectClientOutdated means WhatsApp refused the engine's client version.
	DisconnectClientOutdated DisconnectReason = "client_outdated"
	// DisconnectConnectFailure is a connect error WhatsApp reported (see Code).
	DisconnectConnectFailure DisconnectReason = "connect_failure"
)

// DisconnectReasons returns every reason the server publishes today.
func DisconnectReasons() []DisconnectReason {
	return []DisconnectReason{
		DisconnectTransient, DisconnectManual, DisconnectPaused, DisconnectLoggedOut,
		DisconnectReplaced, DisconnectTemporaryBan, DisconnectClientOutdated, DisconnectConnectFailure,
	}
}

// Known reports whether r is one of [DisconnectReasons].
func (r DisconnectReason) Known() bool {
	for _, k := range DisconnectReasons() {
		if r == k {
			return true
		}
	}
	return false
}

// EventSessionState is where the session is after a connection event
// (connecting, qr, connected, disconnected), read after the change was stored.
// On a late event, Status shows the current state: compare StatusVersion.
type EventSessionState struct {
	Status ConnectionStatus `json:"status"`
	// PreviousStatus is the state before this event; equal to Status when the event changed nothing.
	PreviousStatus ConnectionStatus `json:"previousStatus"`
	// StatusAt is nil when unknown.
	StatusAt      *string        `json:"statusAt"`
	StatusVersion int64          `json:"statusVersion"`
	Account       SessionAccount `json:"account"`
}

// Connecting is the data payload for [EventConnecting].
type Connecting struct {
	// At is the instant of the transition (engine clock, ISO 8601).
	At      string             `json:"at,omitempty"`
	Session *EventSessionState `json:"session,omitempty"`
}

// Connected is the data payload for [EventConnected].
type Connected struct {
	Phone    string `json:"phone,omitempty"`
	PushName string `json:"pushName,omitempty"`
	// Platform is the raw platform name ("smba", "android", "iphone", ...).
	Platform string `json:"platform,omitempty"`
	// AccountType is "business" or "personal".
	AccountType string             `json:"accountType,omitempty"`
	At          string             `json:"at,omitempty"`
	Session     *EventSessionState `json:"session,omitempty"`
	// PhoneChanged is true when the connected number differs from the one the session had.
	PhoneChanged  bool   `json:"phoneChanged,omitempty"`
	PreviousPhone string `json:"previousPhone,omitempty"`
}

// Disconnected is the data payload for [EventDisconnected]. WillReconnect is
// always present: true means the engine reconnects by itself, false means the
// session stays offline until you act (see Resume).
type Disconnected struct {
	Reason        DisconnectReason `json:"reason"`
	WillReconnect bool             `json:"willReconnect"`
	// Resume is the call that brings the session back ("connect" or "resume").
	// Empty while WillReconnect is true.
	Resume string `json:"resume,omitempty"`
	// Code is the code WhatsApp reported (logged_out, temporary_ban, connect_failure).
	Code int `json:"code,omitempty"`
	// Detail is diagnostic text; do not branch on it. "local" marks a logout you asked for.
	Detail string `json:"detail,omitempty"`
	// ExpireSeconds is the length of a temporary_ban.
	ExpireSeconds int `json:"expireSeconds,omitempty"`
	// RetryAfterSeconds is how long until the engine reconnects after a temporary_ban.
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
	// At is the instant of the transition (engine clock, ISO 8601).
	At      string             `json:"at,omitempty"`
	Session *EventSessionState `json:"session,omitempty"`
}

// QREvent is the data payload for [EventQR]: a new QR code to scan (a fresh one
// about every 20 s).
type QREvent struct {
	// Code is the text of the QR code; render it as a QR or use QRImage.
	Code string `json:"code"`
	// QRImage is the same QR as a PNG data URI.
	QRImage string             `json:"qrImage,omitempty"`
	At      string             `json:"at,omitempty"`
	Session *EventSessionState `json:"session,omitempty"`
}

// PairingMethod is how a pairing attempt links the device.
type PairingMethod string

const (
	// PairingQR is a scan of the QR code.
	PairingQR PairingMethod = "qr"
	// PairingCode is a pairing code typed on the phone ([SessionClient.PairPhone]).
	PairingCode PairingMethod = "code"
)

// PairingFailureReason says why a pairing attempt ended without linking the
// number. The set is closed, but a newer server may add a value: decoding never
// fails on one, so treat a reason you do not know ([PairingFailureReason.Known])
// like [PairingError].
type PairingFailureReason string

const (
	// PairingTimeout means nobody read the QR or typed the code in time (the QR
	// channel lasts about 160 s).
	PairingTimeout PairingFailureReason = "timeout"
	// PairingRejected means WhatsApp refused the link.
	PairingRejected PairingFailureReason = "rejected"
	// PairingCancelled means disconnect or pause ended the attempt.
	PairingCancelled PairingFailureReason = "cancelled"
	// PairingClientOutdated means WhatsApp refuses the connector's version.
	PairingClientOutdated PairingFailureReason = "client_outdated"
	// PairingError is any other failure.
	PairingError PairingFailureReason = "error"
)

// PairingFailureReasons returns every reason the server publishes today.
func PairingFailureReasons() []PairingFailureReason {
	return []PairingFailureReason{
		PairingTimeout, PairingRejected, PairingCancelled, PairingClientOutdated, PairingError,
	}
}

// Known reports whether r is one of [PairingFailureReasons].
func (r PairingFailureReason) Known() bool {
	for _, k := range PairingFailureReasons() {
		if r == k {
			return true
		}
	}
	return false
}

// PairingFailed is the data payload for [EventPairingFailed]: how a pairing
// attempt ended without linking the number. The same result is on the session as
// lastPairing.
type PairingFailed struct {
	Method PairingMethod        `json:"method"`
	Reason PairingFailureReason `json:"reason"`
	// At is the end of the attempt, ISO 8601.
	At string `json:"at"`
}

// PairingSucceeded is the data payload for [EventPairingSucceeded], sent just
// before [EventConnected].
type PairingSucceeded struct {
	Method PairingMethod `json:"method"`
	// At is the end of the attempt, ISO 8601.
	At string `json:"at"`
}

// ReceiptStatus is the normalized delivery state of a [Receipt].
type ReceiptStatus string

const (
	ReceiptDelivered ReceiptStatus = "delivered"
	ReceiptRead      ReceiptStatus = "read"
	ReceiptPlayed    ReceiptStatus = "played"
)

// Receipt is the data payload for [EventReceipt]. One receipt can acknowledge
// several messages (MessageIDs); in groups there is one receipt per participant.
type Receipt struct {
	// Status is empty for receipt types that say nothing about delivery
	// (retry, server-error, inactive, peer_msg, hist_sync).
	Status ReceiptStatus `json:"status,omitempty"`
	// RawType is the raw WhatsApp type ("" delivered, sender, read, read-self,
	// played, played-self, ...). Type carries the same value.
	RawType    string   `json:"rawType"`
	Type       string   `json:"type"`
	Chat       string   `json:"chat"`
	Sender     string   `json:"sender"`
	MessageIDs []string `json:"messageIds"`
	// Timestamp is unix seconds.
	Timestamp int64 `json:"timestamp"`
	// IsFromMe: the receipt came from another device of your own account.
	IsFromMe bool `json:"isFromMe"`
	// MessageFromMe: the acknowledged messages were sent by you; only these
	// update the status of sent messages.
	MessageFromMe bool   `json:"messageFromMe"`
	MessageSender string `json:"messageSender,omitempty"`
}

// PollVote is the data payload for [EventPollVote].
type PollVote struct {
	Chat   string `json:"chat"`
	Sender string `json:"sender"`
	// PollID is the ID of the poll message.
	PollID string `json:"pollId"`
	// MessageID is the ID of the vote message.
	MessageID string `json:"messageId"`
	FromMe    bool   `json:"fromMe"`
	// Timestamp is unix seconds.
	Timestamp int64 `json:"timestamp"`
	// SelectedOptionHashes are the hex SHA-256 of each chosen option. Always present.
	SelectedOptionHashes []string `json:"selectedOptionHashes"`
	// Votes are the names of the chosen options, when the poll's options are known.
	Votes []string `json:"votes,omitempty"`
	// Error is only set when the vote could not be decrypted.
	Error string `json:"error,omitempty"`
}

// AccountSecurityKind says what changed on the session's own WhatsApp account.
// The set is open: ignore a kind you do not know.
type AccountSecurityKind string

const (
	SecurityProfilePictureChanged AccountSecurityKind = "profile_picture_changed"
	SecurityProfilePictureRemoved AccountSecurityKind = "profile_picture_removed"
	SecurityProfileNameChanged    AccountSecurityKind = "profile_name_changed"
	SecurityBusinessNameChanged   AccountSecurityKind = "business_name_changed"
	SecurityAboutChanged          AccountSecurityKind = "about_changed"
	SecurityDeviceRemoved         AccountSecurityKind = "device_removed"
	SecuritySessionReplaced       AccountSecurityKind = "session_replaced"
	SecurityDeviceLinked          AccountSecurityKind = "device_linked"
	SecurityDeviceUnlinked        AccountSecurityKind = "device_unlinked"
)

// AccountSecurity is the data payload for [EventAccountSecurity].
type AccountSecurity struct {
	Kind AccountSecurityKind `json:"kind"`
	// Origin is who made the change: "wi", "other_device" or "whatsapp".
	Origin string `json:"origin"`
	// At is ISO 8601 UTC.
	At string `json:"at"`
	// Detail depends on Kind (for example device, hosted, via on device_linked).
	Detail map[string]any `json:"detail,omitempty"`
}

// AccountRestricted is the data payload for [EventAccountRestricted]. The
// fields are snake_case on the wire.
type AccountRestricted struct {
	EnforcementType string `json:"enforcement_type,omitempty"`
	// IsActive is true while the restriction holds; false when it is lifted.
	IsActive bool `json:"is_active"`
	// EndsAt is the Unix time (seconds) the restriction ends; 0 when WhatsApp does not say.
	EndsAt int64 `json:"ends_at,omitempty"`
}
