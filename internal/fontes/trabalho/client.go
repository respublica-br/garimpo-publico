// Package trabalho provides streaming parsers and coleta-backed HTTP clients for
// Brazilian labor open data: Cadastro de Empregadores ("Lista Suja" do trabalho
// análogo à escravidão and CEAC) and Novo CAGED tabular series (admissions and
// dismissals by IBGE municipality and CNAE).
package trabalho

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultListaSujaBaseURL is the default MTE base URL for the main Cadastro de Empregadores.
	DefaultListaSujaBaseURL = "https://www.gov.br/trabalho-e-emprego/pt-br/assuntos/inspecao-do-trabalho/areas-de-atuacao/documentos-pdf"

	// DefaultCEACBaseURL is the default MTE base URL for CEAC (Ajustamento de Conduta).
	DefaultCEACBaseURL = "https://www.gov.br/trabalho-e-emprego/pt-br/assuntos/inspecao-do-trabalho/cadastro-de-empregadores-em-ajustamento-de-conduta-ceac-1"

	// DefaultCAGEDBaseURL is the default base URL for Novo CAGED tabular series.
	DefaultCAGEDBaseURL = "https://dados.gov.br/dados/conjuntos-dados/novo-caged"

	// DataLicenseListaSuja records the transparency regime for Lista Suja / CEAC snapshots.
	DataLicenseListaSuja = "LAI / Transparência Ativa MTE"

	// DataLicenseCAGED records the open data source regime for Novo CAGED tabular series.
	DataLicenseCAGED = "PDET / MTE Dados Abertos"
)

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("trabalho: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("trabalho: callback must not be nil")

	// ErrInvalidPeriod indicates an invalid year or month for Novo CAGED.
	ErrInvalidPeriod = errors.New("trabalho: invalid year or month")

	// ErrDatasetUnavailable indicates that the requested dataset returned HTTP 404.
	ErrDatasetUnavailable = errors.New("trabalho: dataset unavailable (HTTP 404)")

	// ErrUnsupportedFormat indicates an unexpected, malformed, or unparsed binary payload (e.g. raw PDF).
	ErrUnsupportedFormat = errors.New("trabalho: unsupported or malformed payload format")

	// ErrUnexpectedHTML indicates that an HTML payload was returned instead of tabular data or JSON.
	ErrUnexpectedHTML = errors.New("trabalho: unexpected HTML response")
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the base URLs for Lista Suja, CEAC, and Novo CAGED (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.listaSujaBaseURL = trimmed
			c.ceacBaseURL = trimmed
			c.cagedBaseURL = trimmed
		}
	}
}

// WithListaSujaBaseURL overrides the base URL for the main Cadastro de Empregadores.
func WithListaSujaBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.listaSujaBaseURL = trimmed
		}
	}
}

// WithCEACBaseURL overrides the base URL for CEAC (Ajustamento de Conduta).
func WithCEACBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.ceacBaseURL = trimmed
		}
	}
}

// WithCAGEDBaseURL overrides the base URL for Novo CAGED tabular series.
func WithCAGEDBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.cagedBaseURL = trimmed
		}
	}
}

// Client accesses MTE labor datasets via an auditable *coleta.Client.
type Client struct {
	httpClient       *coleta.Client
	listaSujaBaseURL string
	ceacBaseURL      string
	cagedBaseURL     string
}

// NewClient constructs a trabalho Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:       httpClient,
		listaSujaBaseURL: DefaultListaSujaBaseURL,
		ceacBaseURL:      DefaultCEACBaseURL,
		cagedBaseURL:     DefaultCAGEDBaseURL,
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

// ListaSujaURL returns the endpoint URL for the main Cadastro de Empregadores tabular snapshot.
func (c *Client) ListaSujaURL() string {
	return c.listaSujaBaseURL + "/cadastro_de_empregadores.csv"
}

// CEACURL returns the endpoint URL for the CEAC tabular snapshot.
func (c *Client) CEACURL() string {
	return c.ceacBaseURL + "/ceac.csv"
}

// NovoCAGEDURL returns the endpoint URL for a Novo CAGED tabular series.
// When month is in 1..12 it builds the monthly series URL; when month is 0 it
// builds the annual consolidated series URL.
func (c *Client) NovoCAGEDURL(year, month int) string {
	if month > 0 {
		return fmt.Sprintf("%s/novo-caged-%04d-%02d.csv", c.cagedBaseURL, year, month)
	}
	return fmt.Sprintf("%s/novo-caged-%04d.csv", c.cagedBaseURL, year)
}
