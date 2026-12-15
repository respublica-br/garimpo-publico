package tse

import (
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Option configures a tse Client during construction via NewClient.
type Option func(*Client)

// WithCDNBaseURL overrides the base URL for TSE open data packages
// (default DefaultCDNBaseURL).
func WithCDNBaseURL(baseURL string) Option {
	return func(c *Client) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed != "" {
			c.cdnBaseURL = trimmed
		}
	}
}

// WithPhotosBaseURL overrides the base URL for TSE candidate photo ZIP packages
// (default DefaultPhotosBaseURL).
func WithPhotosBaseURL(baseURL string) Option {
	return func(c *Client) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed != "" {
			c.photosBaseURL = trimmed
		}
	}
}

// Client streams and parses TSE open data packages via an auditable *coleta.Client.
type Client struct {
	httpClient    *coleta.Client
	cdnBaseURL    string
	photosBaseURL string
}

// NewClient constructs a TSE Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:    httpClient,
		cdnBaseURL:    DefaultCDNBaseURL,
		photosBaseURL: DefaultPhotosBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}
