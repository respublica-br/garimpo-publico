package senado

import (
	"errors"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultLegisBaseURL is the base URL for Senado Federal legislative open data.
	DefaultLegisBaseURL = "https://legis.senado.leg.br/dadosabertos"
	// DefaultAdminBaseURL is the base URL for Senado Federal administrative open data.
	DefaultAdminBaseURL = "https://adm.senado.gov.br/adm-dadosabertos/api/v1/senadores"
	// DefaultMinSenadores is the minimum sanity floor for SenadoresAtuais.
	DefaultMinSenadores = 70
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithLegisBaseURL overrides the legislative API base URL.
func WithLegisBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.legisBaseURL = trimmed
		}
	}
}

// WithAdminBaseURL overrides the administrative API base URL.
func WithAdminBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.adminBaseURL = trimmed
		}
	}
}

// WithMinSenadores overrides the minimum sanity floor for SenadoresAtuais (default 70).
func WithMinSenadores(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.minSenadores = n
		}
	}
}

// Client consumes Senado Federal legislative and administrative open data endpoints.
type Client struct {
	httpClient   *coleta.Client
	legisBaseURL string
	adminBaseURL string
	minSenadores int
}

// NewClient constructs a Senado Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:   httpClient,
		legisBaseURL: DefaultLegisBaseURL,
		adminBaseURL: DefaultAdminBaseURL,
		minSenadores: DefaultMinSenadores,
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
		return errors.New("senado: client requires a non-nil *coleta.Client")
	}
	return nil
}
