package wi

import (
	"context"
	"net/http"
)

// Interactive sends are unofficial WhatsApp formats: WhatsApp may refuse them
// depending on the account and the recipient's app. A refusal comes back as
// 422 [CodeInteractiveNotDelivered]; retrying does not help.

// ReplyButton is a quick-reply button.
type ReplyButton struct {
	// ID is yours; it comes back in the button_response message.
	ID string `json:"id"`
	// Text is shown on the button.
	Text string `json:"text"`
}

// SendButtonsParams are the parameters for [SessionClient.SendButtons].
type SendButtonsParams struct {
	To string `json:"to"`
	// Body is the main text.
	Body   string `json:"body"`
	Footer string `json:"footer,omitempty"`
	// Buttons are up to 3 quick-reply buttons.
	Buttons []ReplyButton `json:"buttons"`
	ReplyTo string        `json:"replyTo,omitempty"`
}

// CtaButton is an action button: build it with [CtaURL], [CtaCopy] or [CtaCall].
type CtaButton struct {
	// Type is "url", "copy" or "call".
	Type string `json:"type"`
	Text string `json:"text"`
	// URL is an absolute http or https URL ("url" buttons).
	URL string `json:"url,omitempty"`
	// Code is the text copied when the button is tapped ("copy" buttons: Pix code, coupon, ticket).
	Code string `json:"code,omitempty"`
	// Phone has 7 to 15 digits, "+" optional ("call" buttons).
	Phone string `json:"phone,omitempty"`
}

// CtaURL is a button that opens a link.
func CtaURL(text, url string) CtaButton { return CtaButton{Type: "url", Text: text, URL: url} }

// CtaCopy is a button that copies a code.
func CtaCopy(text, code string) CtaButton { return CtaButton{Type: "copy", Text: text, Code: code} }

// CtaCall is a button that calls a number.
func CtaCall(text, phone string) CtaButton { return CtaButton{Type: "call", Text: text, Phone: phone} }

// CtaHeader is the media above the text of a CTA message: exactly one of Image,
// Video or Document. Build it with [CtaImage], [CtaVideo] or [CtaDocument].
type CtaHeader struct {
	Image    string `json:"image,omitempty"`
	Video    string `json:"video,omitempty"`
	Document string `json:"document,omitempty"`
	// Filename and Mimetype only go with Document.
	Filename string `json:"filename,omitempty"`
	Mimetype string `json:"mimetype,omitempty"`
}

// CtaImage is an image header (URL or base64 data URI).
func CtaImage(url string) *CtaHeader { return &CtaHeader{Image: url} }

// CtaVideo is a video header (URL or base64 data URI).
func CtaVideo(url string) *CtaHeader { return &CtaHeader{Video: url} }

// CtaDocument is a document header; filename and mimetype may be empty.
func CtaDocument(url, filename, mimetype string) *CtaHeader {
	return &CtaHeader{Document: url, Filename: filename, Mimetype: mimetype}
}

// SendCtaParams are the parameters for [SessionClient.SendCta].
type SendCtaParams struct {
	To     string `json:"to"`
	Body   string `json:"body"`
	Footer string `json:"footer,omitempty"`
	// Header is optional media above the text.
	Header *CtaHeader `json:"header,omitempty"`
	// Buttons are 1 to 3 buttons: open a link, copy a code or call a number.
	Buttons []CtaButton `json:"buttons"`
	ReplyTo string      `json:"replyTo,omitempty"`
}

// ListRow is one option of a list.
type ListRow struct {
	// ID is yours; it comes back in the list_response message.
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

// ListSection groups rows under a title.
type ListSection struct {
	Title string    `json:"title"`
	Rows  []ListRow `json:"rows"`
}

// SendListParams are the parameters for [SessionClient.SendList].
type SendListParams struct {
	To     string `json:"to"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Footer string `json:"footer,omitempty"`
	// ButtonText is the text of the button that opens the list.
	ButtonText string        `json:"buttonText"`
	Sections   []ListSection `json:"sections"`
	ReplyTo    string        `json:"replyTo,omitempty"`
}

func (s *SessionClient) sendInstance(ctx context.Context, path string, body any, opts []SendOption) (*MessageResponse, error) {
	return s.sendMessage(ctx, request{method: http.MethodPost, path: path, body: body, session: s.id}, opts)
}

// SendButtons sends up to 3 quick-reply buttons (POST /chat/send/buttons).
func (s *SessionClient) SendButtons(ctx context.Context, p SendButtonsParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendInstance(ctx, "/chat/send/buttons", p, opts)
}

// SendCta sends 1 to 3 action buttons (open a link, copy a code, call a
// number) with an optional image, video or document header (POST /chat/send/cta).
func (s *SessionClient) SendCta(ctx context.Context, p SendCtaParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendInstance(ctx, "/chat/send/cta", p, opts)
}

// SendList sends a list of options in sections (POST /chat/send/list).
func (s *SessionClient) SendList(ctx context.Context, p SendListParams, opts ...SendOption) (*MessageResponse, error) {
	return s.sendInstance(ctx, "/chat/send/list", p, opts)
}
