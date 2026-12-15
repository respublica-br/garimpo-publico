// Package anp provides streaming parsers for the ANP Série Histórica weekly fuel
// and LPG (GLP) price CSVs and a client for the ANP Revendedores API
// (revendedoresapi.anp.gov.br), backed by coleta.Client.
//
// IMPORTANT LEGAL/DOMAIN DISTINCTION:
// ANP fuel and LPG prices are COMPARATIVE RESEARCHED MARKET PRICES ("preço
// pesquisado comparativo"). They are NOT a legal price ceiling ("tabela-teto
// legal"), unlike CMED PMVG for medicines. In public procurement price analysis
// and anomaly detection, an awarded price above the ANP weekly state/municipal
// median is a comparative indicator that must be combined with other signals,
// never an isolated ceiling violation. Small municipalities outside ANP's 459
// surveyed localities require a documented fallback (municipality -> UF -> region).
package anp

import (
	"errors"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the ANP Revendedores API.
	DefaultBaseURL = "https://revendedoresapi.anp.gov.br"
)

var (
	// ErrInvalidRevendedorTipo indicates an unsupported RevendedorTipo value.
	ErrInvalidRevendedorTipo = errors.New("anp: invalid revendedor tipo")

	// ErrMissingPriceColumn indicates the CSV header lacks required ANP price columns.
	ErrMissingPriceColumn = errors.New("anp: CSV missing required price columns")
)

// Client accesses ANP CSV price series and the ANP Revendedores API using an
// underlying auditable coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the base URL used for Revendedores API calls and
// relative CSV URLs.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// NewClient constructs an ANP Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("anp: httpClient must not be nil")
	}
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

func (c *Client) resolveURL(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "/") {
		return c.baseURL + trimmed
	}
	return c.baseURL + "/" + trimmed
}
