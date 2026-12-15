package ibge

import (
	"errors"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultLocalidadesBaseURL is the base URL for IBGE Localidades API v1.
	DefaultLocalidadesBaseURL = "https://servicodados.ibge.gov.br/api/v1/localidades"
	// DefaultSIDRABaseURL is the base URL for IBGE Agregados (SIDRA) API v3.
	DefaultSIDRABaseURL = "https://servicodados.ibge.gov.br/api/v3/agregados"
	// DefaultMalhasBaseURL is the base URL for IBGE Malhas Territoriais API v3.
	DefaultMalhasBaseURL = "https://servicodados.ibge.gov.br/api/v3/malhas"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithLocalidadesBaseURL overrides the IBGE Localidades API base URL.
func WithLocalidadesBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.localidadesBaseURL = trimmed
		}
	}
}

// WithSIDRABaseURL overrides the IBGE SIDRA/Agregados API base URL.
func WithSIDRABaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.sidraBaseURL = trimmed
		}
	}
}

// WithMalhasBaseURL overrides the IBGE Malhas Territoriais API base URL.
func WithMalhasBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.malhasBaseURL = trimmed
		}
	}
}

// Client consumes official IBGE Localidades, SIDRA (Agregados), and Malhas APIs
// through an auditable *coleta.Client.
type Client struct {
	httpClient         *coleta.Client
	localidadesBaseURL string
	sidraBaseURL       string
	malhasBaseURL      string
}

// NewClient constructs an IBGE Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:         httpClient,
		localidadesBaseURL: DefaultLocalidadesBaseURL,
		sidraBaseURL:       DefaultSIDRABaseURL,
		malhasBaseURL:      DefaultMalhasBaseURL,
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
		return errors.New("ibge: client requires a non-nil *coleta.Client")
	}
	return nil
}
