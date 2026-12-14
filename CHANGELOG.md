# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.0] - 2026-12-13

Covers API 1.42. Every 0.2.0 function, method and type still exists (`apidiff` against v0.2.0 lists only the changes below). Check before upgrading:

- `VerifyWebhook` and `WebhookHandler` now reject a delivery without `x-wi-signature-v2` (every current delivery has it). Only a receiver behind something that strips that header needs `VerifyOptions{AllowLegacySignature: true}`, which gives up replay protection. An empty secret never verifies.
- Webhook payload types follow what the server sends: `QuotedMessage` is `{ID, Participant}` (the `From` and `Text` fields were never sent and are gone), and `IncomingMessage.From` is never sent (it stays, deprecated: use `Sender`). The `qr` event payload is `QREvent{Code}`: the field is `code`.
- `Status` and every `Send*` method gained trailing variadic options (`StatusOption`, `SendOption`), which does not change a call but does change the method's function type: code that assigns these methods to a typed function variable needs a wrapper.
- Routes outside `/sessions/{id}` send the session as `?session_id=`, not the `x-instance` header.
- A session ID is percent-encoded as one path segment. An empty 2xx body is no longer a decode error.
- `Quoted` is sent as `replyTo`, the contract field; the deprecated `quoted` field is no longer sent.
- `Error`, `IncomingMessage` and the image, video, document and sticker send params gained slice or map fields, so they are no longer comparable with `==`.
- `Webhooks.Create` without a secret generates one (64 hex characters from `crypto/rand`), so that webhook's deliveries are signed. Store the returned `Secret`.

### Added
- Interactive sends: `SendButtons`, `SendCta` (`url`, `copy` and `call` buttons via `CtaURL`/`CtaCopy`/`CtaCall`, `CtaImage`/`CtaVideo`/`CtaDocument` header) and `SendList`
- `WithIdempotencyKey` send option (`Idempotency-Key` header) on every send; `MessageResponse.Replayed`
- Send params: `ReplyTo`, `MentionAll`, `LinkPreview` (`*bool`, so `false` is sent), `MediaID` in place of `URL`, sticker `Emojis`/`PackName`/`Publisher`/`AccessibilityLabel`/`Audio`, poll `MaxAnswers`/`EndTime`/`HideParticipantName`/`AllowAddOption`/`PollType`/`CorrectAnswer`, document `Mimetype`, `Mentions` on media sends
- `SendLink`, `SendVoice` (text to speech), `EditMessage`, `DeleteMessage`, `CheckNumber`
- `Status` long poll (`WithWait`, `WithSince`; the request timeout is raised to cover the wait); `SessionStatus` gains `Status`, `Paused`, `CanSend`, `CanSendReason`, `StatusVersion`, `Changed`, `PushName`, `Account`, `LastPairing`, `LastDisconnect`; `QRCode` gains `QRImage`, `Status`, `Connected`, `Phone`; `PairPhoneResult.Code`
- `Pause`, `Resume`, `ConnectDetailed`
- `session.Groups`: `List` (`Query`, `Fields`, `Participants`, `Limit`, `Offset`, `Total` from `X-Total-Count`), `Create`, `Info`, `ParticipantsDetailed`, `UpdateParticipants` and `Add`/`Remove`/`Promote`/`DemoteParticipants`, `InviteLink`, `RevokeInviteLink`, `InviteInfo`, `Join`, `Leave`, `SetName`, `SetTopic`, `SetPhoto`, `SetPhotoMedia`, `RemovePhoto`, `SetAnnounce`, `SetLocked`, `SetEphemeral`, `SendInvite`, `JoinRequests`, `UpdateJoinRequests`, `SetJoinApproval`, `SetMemberAddMode`
- `session.Webhooks`: `List` (with `NextCursor`), `Create`, `Update` (`ClearLabel`), `Delete`, `Deliveries` and `Replay`; `NewWebhookSecret`
- `client.Media`: `CreateUpload`, `Complete` and `Upload` (reserve, `PUT` the bytes without the API key and with exactly the server's headers, confirm) to send files by `MediaID`
- `Error`: `Code*` constants for every documented code, `RetryAfterSeconds` (body, else the `Retry-After` header as seconds or HTTP date), `RetryAfter()`, `Details`, `IsRateLimited()`
- `VerifyOptions.AllowLegacySignature`
- `WebhookDispatcher`: typed handlers for `message`, `message.sent`, `receipt`, `connecting`, `connected`, `disconnected`, `qr`, `pairing.failed`, `pairing.succeeded`, `poll.vote`, `account.security`, `account.restricted`, plus a catch-all `OnEvent`; `DecodeEvent[T]` and `EventData[T]`
- Event catalog: `WebhookEvents()` and an `Event*` constant for each of the 64 names; payload types `Connecting`, `Connected`, `QREvent`, `PollVote`, `AccountSecurity`, `AccountRestricted`, `EventSessionState`; `Event.Session`; `IncomingMessage` gains `Sender`, `ChatID`, `RemoteJID`, `PushName`, `SenderDevice`, `IsGroup`, `PTT`, `Transcript`, `TranscriptLanguage`, `ReplyTo`, `ReplyToParticipant`, `Mentions`, `Button`, `List` and `Raw`; `Disconnected` gains `At` and `Session`
- `Bool` and `Int` helpers for optional pointer fields

### Changed
- `VerifyWebhook` and `WebhookHandler` reject a delivery without `x-wi-signature-v2` unless `AllowLegacySignature` is set, so a captured legacy-signed delivery cannot be replayed; header lookup is case-insensitive
- `Quoted` (message ID) on `SendTextParams`, `SendImageParams` and `SendVideoParams` is sent as `replyTo`
- Routes outside `/sessions/{id}` (`/chat/send/*`, `/chat/delete`, `/groups/*`, `/user/check`) name the session in the `session_id` query parameter; groups are listed with `GET /sessions/{id}/groups`
- The session ID is percent-encoded in the path; an empty 2xx body resolves to an empty result
- `WebhookHandler` is a thin wrapper over `WebhookDispatcher`
- Webhook payload types follow what the server sends (see above)

### Deprecated
- `Quoted` on send params: use `ReplyTo`
- `EventMessageDeleted` (the server sends `EventMessageDelete`), `EventCallIncoming`, `EventCallAccepted`, `EventCallRejected` (calls arrive as `EventCallOffer`, `EventCallActive`, `EventCallReject`, ...)
- `IncomingMessage.From`: never sent; use `Sender`

## [0.2.0] - 2026-11-13

### Added
- `pairing.failed` / `pairing.succeeded` events: `EventPairingFailed`, `EventPairingSucceeded`, the `PairingFailed` payload (`Method`, `Reason`, `At`), `PairingSucceeded`, the `PairingFailureReason` constants and `PairingFailureReasons()`. An unknown `Reason` still decodes; treat it like `PairingError` (`Reason.Known()` tells them apart)
- `disconnected` event: `Disconnected` payload (`Reason`, always-present `WillReconnect`, `Resume`, `Code`, `Detail`, `ExpireSeconds`, `RetryAfterSeconds`), the `DisconnectReason` constants and `DisconnectReasons()`. An unknown `Reason` still decodes; branch on `WillReconnect` (`Reason.Known()` tells them apart)
- `VerifyWebhook(body, header, secret, VerifyOptions)`: verifies `x-wi-signature-v2` (HMAC of `<t>.<body>`) with replay protection (default tolerance 300 s); falls back to the legacy `x-wi-signature` only when no v2 header is sent
- `receipt` event: `EventReceipt`, `Receipt` and `ReceiptStatus`

### Changed
- `WebhookHandler` verifies with `VerifyWebhook`

## [0.1.1] - 2026-09-03

### Added
- Comprehensive unit tests covering all session methods, webhooks, and options via `httptest`
- Race detector enabled in continuous integration

### Fixed
- Updated Go directive to Go 1.27
- Corrected import paths and module declaration to `github.com/wiApi/go`

## [0.1.0] - 2026-09-03

### Added
- Initial release of the official wi-api Go SDK
- Zero runtime dependencies (stdlib only)
- Complete WhatsApp session management and messaging APIs
- HTTP webhook signature verification and standard `http.Handler` integration
