// Package wi provides a Go client for the wi-api WhatsApp platform.
//
// # Quick start
//
//	client := wi.New("YOUR_API_KEY")
//	msg, err := client.Session("my-instance").SendText(ctx, wi.SendTextParams{
//	    To:   "5511999999999",
//	    Text: "Hello from wi-api",
//	})
//
// # Base URL
//
// Defaults to https://endpoint.wi.api.br. Override with [WithBaseURL].
package wi

import (
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://endpoint.wi.api.br"
const defaultTimeout = 30 * time.Second

// Client is the wi-api HTTP client. Create one with [New] or [NewWithOptions].
type Client struct {
	// Media uploads files once so they can be sent by mediaId.
	Media *MediaClient

	apiKey  string
	baseURL string
	http    *http.Client
}

// Option configures a [Client].
type Option func(*Client)

// WithBaseURL overrides the default API base URL.
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(url, "/")
	}
}

// WithHTTPClient replaces the default http.Client.
// Useful for custom transports, proxies, or mTLS.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.http = hc }
}

// WithTimeout sets the per-request timeout. Default: 30s.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.http.Timeout = d }
}

// New creates a client with the given API key and optional [Option]s.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:  apiKey,
		baseURL: defaultBaseURL,
		http:    &http.Client{Timeout: defaultTimeout},
	}
	c.Media = &MediaClient{client: c}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Session returns a [SessionClient] scoped to the given session ID.
func (c *Client) Session(id string) *SessionClient {
	return &SessionClient{
		id:       id,
		client:   c,
		Groups:   &GroupsClient{session: id, client: c},
		Webhooks: &WebhooksClient{session: id, client: c},
	}
}
