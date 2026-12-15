// Package educacao provides streaming parsers and an auditable Go client
// (backed by github.com/respublica-br/garimpo-publico/internal/fontes/coleta) for official Brazilian education
// open datasets from INEP (Censo Escolar) and FNDE (PNAE, PNATE, PDDE).
package educacao

import (
	"context"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultINEPBaseURL is the default base URL for INEP open data microdata packages.
	DefaultINEPBaseURL = "https://download.inep.gov.br/dados_abertos"

	// DefaultFNDEBaseURL is the default base URL for FNDE open data transfer files.
	DefaultFNDEBaseURL = "https://www.fnde.gov.br/dadosabertos"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides both the INEP and FNDE base URLs (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.inepBaseURL = trimmed
			c.fndeBaseURL = trimmed
		}
	}
}

// WithINEPBaseURL overrides only the INEP base URL.
func WithINEPBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.inepBaseURL = trimmed
		}
	}
}

// WithFNDEBaseURL overrides only the FNDE base URL.
func WithFNDEBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.fndeBaseURL = trimmed
		}
	}
}

// Client fetches and streams INEP and FNDE datasets over an auditable *coleta.Client.
type Client struct {
	httpClient  *coleta.Client
	inepBaseURL string
	fndeBaseURL string
}

// NewClient constructs an educacao Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:  httpClient,
		inepBaseURL: DefaultINEPBaseURL,
		fndeBaseURL: DefaultFNDEBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// CensoEscolarURL returns the INEP Censo Escolar ZIP URL for ano using the client's base URL.
func (c *Client) CensoEscolarURL(ano int) string {
	if c == nil {
		return censoEscolarURL(DefaultINEPBaseURL, ano)
	}
	return censoEscolarURL(c.inepBaseURL, ano)
}

// CensoEscolarURL returns the default INEP Censo Escolar ZIP URL for ano.
func CensoEscolarURL(ano int) string {
	return censoEscolarURL(DefaultINEPBaseURL, ano)
}

func censoEscolarURL(base string, ano int) string {
	return fmt.Sprintf("%s/microdados_censo_escolar_%d.zip", strings.TrimRight(base, "/"), ano)
}

// FNDERepasseURL returns the FNDE transfer CSV URL for programa and ano using the client's base URL.
func (c *Client) FNDERepasseURL(programa ProgramaFNDE, ano int) string {
	if c == nil {
		return fndeRepasseURL(DefaultFNDEBaseURL, programa, ano)
	}
	return fndeRepasseURL(c.fndeBaseURL, programa, ano)
}

// FNDERepasseURL returns the default FNDE transfer CSV URL for programa and ano.
func FNDERepasseURL(programa ProgramaFNDE, ano int) string {
	return fndeRepasseURL(DefaultFNDEBaseURL, programa, ano)
}

func fndeRepasseURL(base string, programa ProgramaFNDE, ano int) string {
	slug := strings.ToLower(strings.TrimSpace(string(programa)))
	return fmt.Sprintf("%s/%s_repasses_%d.csv", strings.TrimRight(base, "/"), slug, ano)
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	return nil
}

func (c *Client) fetchPayload(ctx context.Context, rawURL string, ano int, cacheDays int) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if cacheDays < 0 {
		cacheDays = 0
	} else if cacheDays == 0 && ano > 0 {
		cacheDays = c.httpClient.HistoricalCacheDays(ano)
	}
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: cacheDays,
	})
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %w", ErrPackageUnavailable, err)
		}
		return nil, err
	}
	return resp, nil
}
