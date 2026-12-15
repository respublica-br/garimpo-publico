// Package siorg provides a coleta-backed REST client and io.Reader parsers
// for the Brazilian Federal Government Organizational Structure API (SIORG —
// estruturaorganizacional.dados.gov.br/doc/...), covering agencies (órgãos),
// organizational units, domain metadata, and SIAFI/UASG/UG/CNPJ/SIORG crosswalks.
package siorg

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the SIORG Open Data API.
	DefaultBaseURL = "https://estruturaorganizacional.dados.gov.br"

	// DataLicense records the open data license metadata for SIORG.
	DataLicense = "Dados Abertos SIORG"
)

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("siorg: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("siorg: callback must not be nil")

	// ErrInvalidCode indicates an empty or invalid SIORG unit/agency code.
	ErrInvalidCode = errors.New("siorg: unit or agency code must not be empty")

	// ErrAPIError indicates that the SIORG service envelope reported a non-zero codigoErro.
	ErrAPIError = errors.New("siorg: API returned an error")
)

// APIError represents an application-level error returned inside SIORG's servico envelope.
type APIError struct {
	URL        string
	CodigoErro int
	Mensagem   string
}

func (e *APIError) Error() string {
	if e.Mensagem != "" {
		return fmt.Sprintf("siorg: API error %d for %s: %s", e.CodigoErro, e.URL, e.Mensagem)
	}
	return fmt.Sprintf("siorg: API error %d for %s", e.CodigoErro, e.URL)
}

func (e *APIError) Unwrap() error {
	return ErrAPIError
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the SIORG API base URL (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// Client queries the SIORG REST API via an auditable *coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
}

// NewClient constructs a SIORG Client backed by httpClient.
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
		return ErrNilClient
	}
	return nil
}
