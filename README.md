# wi-api Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/wiApi/go.svg)](https://pkg.go.dev/github.com/wiApi/go)
[![Go Report Card](https://goreportcard.com/badge/github.com/wiApi/go)](https://goreportcard.com/report/github.com/wiApi/go)
[![license](https://img.shields.io/github/license/wiApi/go?style=flat-square)](LICENSE)

Go SDK for [wi-api](https://wi.api.br). Send and receive WhatsApp messages from any Go application.

No runtime dependencies. Context-aware. Idiomatic error types.

## Install

```bash
go get github.com/wiApi/go
```

Requires Go 1.27+.

## Quick start

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    wi "github.com/wiApi/go"
)

func main() {
    client := wi.New(os.Getenv("WI_API_KEY"))

    msg, err := client.Session("my-instance").SendText(context.Background(), wi.SendTextParams{
        To:   "5511999999999",
        Text: "Hello from wi-api",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("sent:", msg.MessageID)
}
```

## Sessions

```go
ctx := context.Background()
session := client.Session("my-instance") // any name: it is percent-encoded in the path

// Start connection flow (ConnectDetailed also returns the first QR)
err := session.Connect(ctx)

// Get QR code
qr, err := session.QR(ctx)
fmt.Println(qr.QR, qr.QRImage) // pairing string, PNG data URI

// Pair by phone number
result, err := session.PairPhone(ctx, "5511999999999")
fmt.Println(result.Code) // 8-character code

// Check status
status, err := session.Status(ctx)
fmt.Println(status.Status, status.CanSend, status.StatusVersion)

// Long poll: answers when the status changes or after the wait
next, err := session.Status(ctx, wi.WithWait(30*time.Second), wi.WithSince(status.StatusVersion))

session.Pause(ctx)  // durable pause, survives restarts
session.Resume(ctx) // clears it and reconnects
session.Disconnect(ctx)
session.Logout(ctx)

// Does this number have WhatsApp?
check, err := session.CheckNumber(ctx, "5511999999999")
fmt.Println(check.IsOnWhatsApp, check.JID)
```

## Sending messages

```go
// Text
session.SendText(ctx, wi.SendTextParams{To: "5511999999999", Text: "Hello!"})

// Image
session.SendImage(ctx, wi.SendImageParams{
    To:      "5511999999999",
    URL:     "https://example.com/photo.jpg",
    Caption: "Look at this",
})

// Voice note
session.SendAudio(ctx, wi.SendAudioParams{To: "5511999999999", URL: "https://example.com/audio.ogg", PTT: true})

// Document
session.SendDocument(ctx, wi.SendDocumentParams{
    To:       "5511999999999",
    URL:      "https://example.com/report.pdf",
    Filename: "report.pdf",
})

// Location
session.SendLocation(ctx, wi.SendLocationParams{
    To:        "5511999999999",
    Latitude:  -23.5505,
    Longitude: -46.6333,
    Title:     "São Paulo",
})

// Poll
session.SendPoll(ctx, wi.SendPollParams{
    To:       "5511999999999",
    Question: "Best stack?",
    Options:  []string{"Go", "Rust", "Node.js"},
})

// Reaction
session.React(ctx, wi.SendReactionParams{
    To:        "5511999999999",
    MessageID: messageID,
    Emoji:     "",
})

// Reply, mention, disable the link preview (a *bool: false is sent)
session.SendText(ctx, wi.SendTextParams{
    To:          groupJID,
    Text:        "see https://example.com",
    ReplyTo:     messageID,
    MentionAll:  true,
    LinkPreview: wi.Bool(false),
})

// Text to speech, sent as a voice note
session.SendVoice(ctx, wi.SendVoiceParams{To: "5511999999999", Text: "Hello!"})

// Edit and delete
session.EditMessage(ctx, wi.EditMessageParams{To: "5511999999999", ID: msg.ID, Text: "fixed"})
session.DeleteMessage(ctx, wi.DeleteMessageParams{To: "5511999999999", ID: msg.ID})
```

`Quoted` on `SendTextParams`, `SendImageParams` and `SendVideoParams` is deprecated: it is sent as `replyTo` (and `ReplyTo` wins when both are set).

### Idempotent sends

Pass `wi.WithIdempotencyKey` to any send. Repeating it with the same key and body within 24 hours returns the first answer (`Replayed` is true) instead of sending again, so a send that timed out is safe to retry.

```go
msg, err := session.SendText(ctx, params, wi.WithIdempotencyKey("order-1042-confirmation"))
```

### Interactive messages

Unofficial WhatsApp formats: WhatsApp may refuse them, and a refusal is `422 interactive_not_delivered` (`wi.CodeInteractiveNotDelivered`). Retrying does not help.

```go
session.SendButtons(ctx, wi.SendButtonsParams{
    To:      "5511999999999",
    Body:    "Confirm the order?",
    Buttons: []wi.ReplyButton{{ID: "yes", Text: "Yes"}, {ID: "no", Text: "No"}},
})

session.SendCta(ctx, wi.SendCtaParams{
    To:     "5511999999999",
    Body:   "Your invoice is ready",
    Header: wi.CtaDocument("https://example.com/invoice.pdf", "invoice.pdf", "application/pdf"),
    Buttons: []wi.CtaButton{
        wi.CtaURL("Open", "https://example.com/i/1042"),
        wi.CtaCopy("Copy Pix", "00020126..."),
        wi.CtaCall("Call us", "+5511999999999"),
    },
})

session.SendList(ctx, wi.SendListParams{
    To: "5511999999999", Title: "Menu", Body: "Pick one", ButtonText: "Options",
    Sections: []wi.ListSection{{Title: "Drinks", Rows: []wi.ListRow{{ID: "1", Title: "Coffee"}}}},
})
```

### Send a file by mediaId

`client.Media.Upload` reserves the upload, `PUT`s the bytes to the signed URL (with exactly the headers the server asks for, and no API key) and confirms it.

```go
media, err := client.Media.Upload(ctx, data, wi.UploadOptions{Filename: "report.pdf", MimeType: "application/pdf"})
session.SendDocument(ctx, wi.SendDocumentParams{To: "5511999999999", MediaID: media.MediaID, Filename: "report.pdf"})
```

## Groups

`session.Groups` calls the `/groups/*` routes for that session.

```go
groups := client.Session("my-instance").Groups

list, err := groups.List(ctx, wi.ListGroupsOptions{Query: "sales", Limit: 20})
fmt.Println(len(list.Groups), list.Total) // Total (X-Total-Count) is nil when the server did not paginate

created, err := groups.Create(ctx, wi.CreateGroupParams{Name: "Team", Participants: []string{"5511999999999"}})
jid := created.Group.JID

groups.AddParticipants(ctx, jid, []string{"5511888888888"}) // per-member outcome in .Participants
groups.PromoteParticipants(ctx, jid, []string{"5511888888888"})
info, err := groups.Info(ctx, jid)                           // members, admins, settings, Me
link, err := groups.InviteLink(ctx, jid)
groups.SetAnnounce(ctx, jid, true)
groups.SetEphemeral(ctx, jid, wi.Ephemeral7Days)
groups.SetPhotoMedia(ctx, jid, media.MediaID) // or SetPhoto(ctx, jid, "https://…/p.jpg")

groups.Join(ctx, wi.InviteLink("https://chat.whatsapp.com/ABC"))
requests, err := groups.JoinRequests(ctx, jid)
groups.UpdateJoinRequests(ctx, wi.UpdateJoinRequestsParams{GroupJID: jid, JIDs: []string{requests[0].JID}, Action: wi.JoinRequestApprove})
```

## Webhook management

`session.Webhooks` registers and inspects the webhooks of a session.

```go
hooks := client.Session("my-instance").Webhooks

// Without Secret the SDK generates one (32 random bytes, 64 hex characters):
// a webhook with no secret is delivered unsigned. Secret is only returned here, store it.
hook, err := hooks.Create(ctx, wi.CreateWebhookParams{
    URL:    "https://example.com/webhook",
    Events: []wi.EventType{wi.EventMessage, wi.EventReceipt, wi.EventDisconnected},
})
fmt.Println(hook.ID, hook.Secret)

page, err := hooks.List(ctx, wi.ListWebhooksOptions{Limit: 100})
for page.NextCursor != "" {
    page, err = hooks.List(ctx, wi.ListWebhooksOptions{Limit: 100, Cursor: page.NextCursor})
}

hooks.Update(ctx, hook.ID, wi.UpdateWebhookParams{Active: wi.Bool(false)})
```

After downtime, list what failed and replay it:

```go
deliveries, err := hooks.Deliveries(ctx, hook.ID, wi.ListDeliveriesOptions{Since: time.Now().Add(-time.Hour)})
for _, d := range deliveries {
    if d.Status == "failed" {
        hooks.Replay(ctx, hook.ID, d.ID)
    }
}
```

`wi.WebhookEvents()` lists the event names a webhook can subscribe to. `messages` and `connection` are not event names (`400 invalid_events`): subscribe `message` and `connected`.

## Receiving webhooks

Every delivery is signed. `WebhookDispatcher` verifies `x-wi-signature-v2`, decodes the payload and calls the handler for its event; leave a handler nil to skip that event.

```go
http.Handle("/webhook", wi.WebhookDispatcher{
    Secret: os.Getenv("WI_WEBHOOK_SECRET"),
    OnMessage: func(e *wi.WebhookEvent[wi.IncomingMessage]) error {
        fmt.Println(e.Data.Sender, e.Data.Text) // Sender, not From: From is never sent
        return nil
    },
    OnQR: func(e *wi.WebhookEvent[wi.QREvent]) error {
        fmt.Println(e.Data.Code) // the field is code
        return nil
    },
    OnDisconnected: func(e *wi.WebhookEvent[wi.Disconnected]) error {
        if !e.Data.WillReconnect {
            fmt.Println("needs", e.Data.Resume)
        }
        return nil
    },
    OnEvent: func(e *wi.Event) error { return nil }, // catch-all, runs first
})
```

Handlers exist for `message`, `message.sent`, `receipt`, `connecting`, `connected`, `disconnected`, `qr`, `pairing.failed`, `pairing.succeeded`, `poll.vote`, `account.security` and `account.restricted`. A handler error answers 500 so the server retries. Any other event reaches `OnEvent` with `Event.Data` as raw JSON; decode it with `wi.EventData[T](e)` or `wi.DecodeEvent[T](e)`. An event name this version does not know still decodes.

`wi.WebhookHandler(secret, func(*wi.Event) error)` is the untyped shortcut.

Verify manually, over the exact bytes received (never re-serialized JSON):

```go
body, _ := io.ReadAll(r.Body)
// x-wi-signature-v2: HMAC-SHA256 of "<timestamp>.<body>", 5 minute replay tolerance.
if !wi.VerifyWebhook(body, r.Header, secret, wi.VerifyOptions{ToleranceSeconds: 300}) {
    http.Error(w, "invalid signature", http.StatusUnauthorized)
    return
}
event, err := wi.ParseEvent(body)
```

Verification is v2 only. A delivery that carries just the legacy `x-wi-signature` has no timestamp, so anyone holding a captured copy could replay it forever; it is rejected unless you set `VerifyOptions{AllowLegacySignature: true}` (only for a receiver behind something that strips the v2 header). A malformed v2 header is rejected and never falls back to the legacy signature, and an empty secret never verifies.

Typed payloads: `wi.IncomingMessage`, `wi.Receipt`, `wi.Connecting`, `wi.Connected`, `wi.Disconnected`, `wi.QREvent`, `wi.PairingFailed`, `wi.PairingSucceeded`, `wi.PollVote`, `wi.AccountSecurity`, `wi.AccountRestricted`. `IncomingMessage.Raw` keeps the payload as received for fields this version does not know. `disconnected`: `WillReconnect` is always set, so decide by it when `!Reason.Known()`. `pairing.failed`: treat a reason you do not know like `wi.PairingError`.

## Error handling

```go
msg, err := session.SendText(ctx, params)
if err != nil {
    var werr *wi.Error
    if errors.As(err, &werr) {
        fmt.Println(werr.Status, werr.Code, werr.Message)
        switch werr.Code {
        case wi.CodeSendRateExceeded, wi.CodeRateLimited:
            time.Sleep(werr.RetryAfter()) // from the body, else the Retry-After header
        case wi.CodeInteractiveNotDelivered:
            // do not retry
        }
        fmt.Println(werr.Details) // other fields of the error object
    }
}
```

`Error.RetryAfterSeconds` is a `*int` (nil when the API gave none). `Error.IsRateLimited()` is true for 429. The `wi.Code*` constants cover the documented codes; the set is open, so keep a default branch. Branch on `Code`, never on `Message`.

## Configuration

```go
client := wi.New(apiKey,
    wi.WithBaseURL("https://endpoint.wi.api.br"),
    wi.WithTimeout(10 * time.Second),
)
```

## Resources

- [pkg.go.dev](https://pkg.go.dev/github.com/wiApi/go)
- [Dashboard](https://wi.api.br)
- [Docs](https://docs.wi.api.br)
- [Changelog](https://github.com/wiApi/go/releases)
