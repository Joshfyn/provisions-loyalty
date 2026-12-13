package sender

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Provider names.
const (
	ProviderConsole = "console"
	ProviderMeta    = "meta"
	ProviderTermii  = "termii"
)

const defaultTimeout = 10 * time.Second

// ErrProvider is wrapped by every failed provider call. Its text holds the HTTP status and the provider's
// error code only, never the request or response body, which can hold the phone number.
var ErrProvider = errors.New("provider refused the message")

// Option sets an optional client setting.
type Option func(*config)

type config struct {
	http    *http.Client
	baseURL string
}

// WithHTTPClient sets the HTTP client.
func WithHTTPClient(cli *http.Client) Option {
	return func(c *config) { c.http = cli }
}

// WithBaseURL points the client at another address, such as a test server.
func WithBaseURL(url string) Option {
	return func(c *config) { c.baseURL = strings.TrimSuffix(url, "/") }
}

func newConfig(baseURL string, opts []Option) config {
	c := config{http: &http.Client{Timeout: defaultTimeout}, baseURL: baseURL}
	for _, opt := range opts {
		opt(&c)
	}
	return c
}

// providerError builds an error from a refused call without echoing what was sent.
func providerError(provider string, status int, code string) error {
	if code == "" {
		return fmt.Errorf("%w: %s status %d", ErrProvider, provider, status)
	}
	return fmt.Errorf("%w: %s status %d code %s", ErrProvider, provider, status, code)
}

// digitsOnly turns +2348012345601 into 2348012345601, the form both providers expect.
func digitsOnly(phoneNumber string) string {
	return strings.TrimPrefix(phoneNumber, "+")
}
