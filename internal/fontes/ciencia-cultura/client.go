// Package cienciacultura provides an auditable Go client and streaming parsers
// (backed by github.com/respublica-br/garimpo-publico/internal/fontes/coleta) for Brazilian science and culture
// open datasets: the SALIC / Lei Rouanet REST API and CAPES/CNPq CSV datasets.
package cienciacultura

import (
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultSALICBaseURL is the default base URL for the SALIC / Lei Rouanet REST API v1.
	DefaultSALICBaseURL = "https://api.salic.cultura.gov.br/v1"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the SALIC REST API base URL (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.salicBaseURL = trimmed
		}
	}
}

// WithSALICBaseURL is an alias for WithBaseURL that overrides the SALIC REST API base URL.
func WithSALICBaseURL(baseURL string) Option {
	return WithBaseURL(baseURL)
}

// Client accesses the SALIC REST API and streams CAPES/CNPq CSV datasets over
// an auditable *coleta.Client.
type Client struct {
	httpClient   *coleta.Client
	salicBaseURL string
}

// NewClient constructs a cienciacultura Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:   httpClient,
		salicBaseURL: DefaultSALICBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// SALICBaseURL returns the configured base URL for SALIC API requests.
func (c *Client) SALICBaseURL() string {
	if c == nil || c.salicBaseURL == "" {
		return DefaultSALICBaseURL
	}
	return c.salicBaseURL
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	return nil
}
