// Package lexml provides a Go client for the Brazilian LexML SRU/XML search API
// and a parser for LexML URN identifiers (urn:lex:...), built on top of
// github.com/respublica-br/garimpo-publico/internal/fontes/coleta for auditable caching and provenance manifests.
package lexml

import (
	"errors"
	"maps"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default SRU endpoint for LexML Brasil.
	DefaultBaseURL = "https://www.lexml.gov.br/busca/SRU"

	// DefaultSRUVersion is the SRU protocol version sent in searchRetrieve requests.
	DefaultSRUVersion = "1.1"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the LexML SRU base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every SRU request.
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *Client) {
		c.fetchOptions = cloneFetchOptions(opts)
	}
}

// Client accesses the LexML Brasil SRU/XML search endpoint through an auditable *coleta.Client.
type Client struct {
	httpClient   *coleta.Client
	baseURL      string
	fetchOptions coleta.FetchOptions
}

// NewClient constructs a LexML Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient: httpClient,
		baseURL:    DefaultBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// BaseURL returns the configured SRU endpoint URL.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return errors.New("lexml: client requires a non-nil *coleta.Client")
	}
	return nil
}

func cloneFetchOptions(opts coleta.FetchOptions) coleta.FetchOptions {
	cloned := opts
	if opts.Headers != nil {
		cloned.Headers = maps.Clone(opts.Headers)
	}
	return cloned
}
