// Package tcu provides streaming parsers and coleta-backed HTTP clients for
// Tribunal de Contas da União (TCU) open data: annual jurisprudence CSVs
// (Acórdãos, Jurisprudência Selecionada, Súmulas, Respostas a Consultas) and
// the three strictly separated sanction/irregularity registries
// (Licitantes Inidôneos, Inabilitados, and CADIRREG / Contas Irregulares).
package tcu

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultJurisprudenciaBaseURL is the default base URL for TCU jurisprudence open data CSVs.
	DefaultJurisprudenciaBaseURL = "https://sites.tcu.gov.br/dados-abertos/jurisprudencia/arquivos"

	// DefaultSancoesBaseURL is the default base URL for TCU sanction/irregularity lists.
	DefaultSancoesBaseURL = "https://contas.tcu.gov.br"
)

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("tcu: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("tcu: callback must not be nil")

	// ErrInvalidYear indicates a non-positive year where an annual dataset is required.
	ErrInvalidYear = errors.New("tcu: year must be positive")

	// ErrPackageUnavailable indicates that the requested TCU dataset returned HTTP 404.
	ErrPackageUnavailable = errors.New("tcu: dataset unavailable (HTTP 404)")

	// ErrUnsupportedFormat indicates an unexpected or malformed payload format.
	ErrUnsupportedFormat = errors.New("tcu: unsupported or malformed payload format")
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides both the jurisprudence and sanctions base URLs (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.jurisprudenciaBaseURL = trimmed
			c.sancoesBaseURL = trimmed
		}
	}
}

// WithJurisprudenciaBaseURL overrides the base URL for TCU jurisprudence CSV datasets.
func WithJurisprudenciaBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.jurisprudenciaBaseURL = trimmed
		}
	}
}

// WithSancoesBaseURL overrides the base URL for TCU sanction/irregularity lists.
func WithSancoesBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.sancoesBaseURL = trimmed
		}
	}
}

// Client accesses TCU open data datasets via an auditable *coleta.Client.
type Client struct {
	httpClient            *coleta.Client
	jurisprudenciaBaseURL string
	sancoesBaseURL        string
}

// NewClient constructs a TCU Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:            httpClient,
		jurisprudenciaBaseURL: DefaultJurisprudenciaBaseURL,
		sancoesBaseURL:        DefaultSancoesBaseURL,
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

// AcordaosURL returns the annual Acórdãos CSV URL for year.
func (c *Client) AcordaosURL(year int) string {
	return fmt.Sprintf("%s/acordao/acordao-completo-%d.csv", c.jurisprudenciaBaseURL, year)
}

// JurisprudenciaSelecionadaURL returns the Jurisprudência Selecionada CSV URL.
// When year > 0, it builds the annual CSV URL; otherwise it uses the consolidated file.
func (c *Client) JurisprudenciaSelecionadaURL(year int) string {
	if year > 0 {
		return fmt.Sprintf("%s/jurisprudencia-selecionada/jurisprudencia-selecionada-%d.csv", c.jurisprudenciaBaseURL, year)
	}
	return c.jurisprudenciaBaseURL + "/jurisprudencia-selecionada/jurisprudencia-selecionada.csv"
}

// SumulasURL returns the Súmulas CSV URL.
// When year > 0, it builds the annual CSV URL; otherwise it uses the consolidated file.
func (c *Client) SumulasURL(year int) string {
	if year > 0 {
		return fmt.Sprintf("%s/sumula/sumula-%d.csv", c.jurisprudenciaBaseURL, year)
	}
	return c.jurisprudenciaBaseURL + "/sumula/sumula.csv"
}

// RespostasConsultasURL returns the Respostas a Consultas CSV URL.
// When year > 0, it builds the annual CSV URL; otherwise it uses the consolidated file.
func (c *Client) RespostasConsultasURL(year int) string {
	if year > 0 {
		return fmt.Sprintf("%s/resposta-consulta/resposta-consulta-%d.csv", c.jurisprudenciaBaseURL, year)
	}
	return c.jurisprudenciaBaseURL + "/resposta-consulta/resposta-consulta.csv"
}

// LicitantesInidoneosURL returns the endpoint URL for TCU Licitantes Inidôneos (Art. 46 Lei 8.443/1992).
func (c *Client) LicitantesInidoneosURL() string {
	return c.sancoesBaseURL + "/dados-abertos/licitantes-inidoneos.csv"
}

// InabilitadosURL returns the endpoint URL for TCU Inabilitados para Cargo em Comissão (Art. 60 Lei 8.443/1992).
func (c *Client) InabilitadosURL() string {
	return c.sancoesBaseURL + "/dados-abertos/inabilitados.csv"
}

// ContasIrregularesURL returns the endpoint URL for TCU CADIRREG (Contas Julgadas Irregulares).
func (c *Client) ContasIrregularesURL() string {
	return c.sancoesBaseURL + "/dados-abertos/contas-irregulares.csv"
}
