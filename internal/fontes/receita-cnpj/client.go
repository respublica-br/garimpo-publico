package receitacnpj

import (
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the base URL for RFB CNPJ open data monthly snapshots
// (default DefaultBaseURL). Useful for mirrors and httptest/coletatest fixtures.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithMinhaReceitaBaseURL overrides the base URL for optional point-lookup
// queries against Minha Receita (default DefaultMinhaReceitaBaseURL).
// Point lookups are intended only for ad-hoc queries, never bulk ingestion.
func WithMinhaReceitaBaseURL(baseURL string) Option {
	return func(c *Client) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed != "" {
			c.minhaReceitaBaseURL = trimmed
		}
	}
}

// WithCacheDays overrides the CacheDays passed to coleta.FetchOptions.
// When unset, historical snapshots older than the previous calendar year
// default to coleta.Client.HistoricalCacheDays(year).
func WithCacheDays(days int) Option {
	return func(c *Client) {
		if days >= 0 {
			c.cacheDays = days
			c.hasCacheDays = true
		}
	}
}

// Client streams and parses Receita Federal CNPJ open data packages via an
// auditable *coleta.Client, and optionally performs point lookups via Minha Receita.
type Client struct {
	httpClient          *coleta.Client
	baseURL             string
	minhaReceitaBaseURL string
	cacheDays           int
	hasCacheDays        bool
}

// NewClient constructs a receitacnpj Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:          httpClient,
		baseURL:             DefaultBaseURL,
		minhaReceitaBaseURL: DefaultMinhaReceitaBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Sources returns a snapshot copy of all provenance manifests recorded on the
// underlying *coleta.Client.
func (c *Client) Sources() map[string]coleta.Manifest {
	if c == nil || c.httpClient == nil {
		return map[string]coleta.Manifest{}
	}
	return c.httpClient.Sources()
}
