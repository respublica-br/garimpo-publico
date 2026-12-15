// Package economia provides an auditable Go client for Brazilian economic
// time series from BCB SGS (IPCA, SELIC, CDI, PTAX) and streaming CSV parsers
// for CVM and ComexStat open data series, built on top of coleta.
package economia

import (
	"errors"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// DefaultBaseURL is the default base URL for the Banco Central do Brasil SGS REST API.
const DefaultBaseURL = "https://api.bcb.gov.br"

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the BCB SGS API base URL (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// Client consumes BCB SGS REST endpoints and auditable CSV streams through a *coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
}

// NewClient constructs an economia Client backed by httpClient.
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

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return errors.New("economia: client requires a non-nil *coleta.Client")
	}
	return nil
}
