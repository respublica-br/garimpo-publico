// Package transporte provides streaming CSV/ZIP parsers and an auditable
// coleta-backed HTTP client for Brazilian official transport datasets:
// ANAC RAB (Registro Aeronáutico Brasileiro), PRF highway traffic accidents,
// and SENATRAN/DNIT municipal vehicle fleet records by IBGE municipality code.
package transporte

import (
	"context"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultANACRABBaseURL is the default base URL for ANAC Open Data downloads.
	DefaultANACRABBaseURL = "https://sistemas.anac.gov.br"

	// DefaultANACRABPath is the default path for the ANAC RAB aircraft registry CSV.
	DefaultANACRABPath = "/dadosabertos/Aeronaves/RAB/dados_aeronaves.csv"

	// DefaultPRFBaseURL is the default base URL for PRF Open Data accident archives.
	DefaultPRFBaseURL = "https://arquivos.prf.gov.br"

	// DefaultSENATRANBaseURL is the default base URL for SENATRAN Open Data on dados.transportes.gov.br.
	DefaultSENATRANBaseURL = "https://dados.transportes.gov.br"

	// DefaultSENATRANFrotaPath is the default path for municipal vehicle fleet CSV snapshots.
	DefaultSENATRANFrotaPath = "/dataset/frota-de-veiculos/frota-municipios.csv"

	// DefaultDNITBaseURL is the default base URL for DNIT Open Data endpoints.
	DefaultDNITBaseURL = "https://servicos.dnit.gov.br"

	// LicenseANAC records the provenance license label for ANAC open data.
	LicenseANAC = "Dados Abertos ANAC"

	// LicensePRF records the provenance license label for PRF open data.
	LicensePRF = "Dados Abertos PRF"

	// LicenseSENATRAN records the provenance license label for SENATRAN open data.
	LicenseSENATRAN = "Dados Abertos SENATRAN / Ministério dos Transportes"

	// LicenseDNIT records the provenance license label for DNIT open data.
	LicenseDNIT = "Dados Abertos DNIT"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides all dataset base URLs (ANAC RAB, PRF, SENATRAN, DNIT),
// which is useful when pointing the client at an httptest/coletatest server.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.anacBaseURL = trimmed
			c.prfBaseURL = trimmed
			c.senatranBaseURL = trimmed
			c.dnitBaseURL = trimmed
		}
	}
}

// WithANACBaseURL overrides the ANAC RAB base URL.
func WithANACBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.anacBaseURL = trimmed
		}
	}
}

// WithPRFBaseURL overrides the PRF Open Data base URL.
func WithPRFBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.prfBaseURL = trimmed
		}
	}
}

// WithSENATRANBaseURL overrides the SENATRAN Open Data base URL.
func WithSENATRANBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.senatranBaseURL = trimmed
		}
	}
}

// WithDNITBaseURL overrides the DNIT Open Data base URL.
func WithDNITBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.dnitBaseURL = trimmed
		}
	}
}

// Client accesses ANAC RAB, PRF, and SENATRAN/DNIT datasets via an auditable *coleta.Client.
type Client struct {
	httpClient      *coleta.Client
	anacBaseURL     string
	prfBaseURL      string
	senatranBaseURL string
	dnitBaseURL     string
}

// NewClient constructs a transporte Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:      httpClient,
		anacBaseURL:     DefaultANACRABBaseURL,
		prfBaseURL:      DefaultPRFBaseURL,
		senatranBaseURL: DefaultSENATRANBaseURL,
		dnitBaseURL:     DefaultDNITBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// New is an alias for NewClient provided for consistency with sibling packages.
func New(httpClient *coleta.Client, opts ...Option) *Client {
	return NewClient(httpClient, opts...)
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	return nil
}

// RABURL returns the configured endpoint URL for the ANAC RAB dataset.
func (c *Client) RABURL() string {
	base := DefaultANACRABBaseURL
	if c != nil && c.anacBaseURL != "" {
		base = c.anacBaseURL
	}
	return base + DefaultANACRABPath
}

// PRFAcidentesURL returns the endpoint URL for PRF accident data for ano and optional mes.
// When mes is 0 it returns the annual datatran ZIP path; when mes is 1..12 it returns
// the monthly accident ZIP path.
func (c *Client) PRFAcidentesURL(ano, mes int) (string, error) {
	if ano < 2007 || ano > 2100 {
		return "", fmt.Errorf("%w: invalid PRF year %d", ErrInvalidParams, ano)
	}
	if mes < 0 || mes > 12 {
		return "", fmt.Errorf("%w: invalid PRF month %d", ErrInvalidParams, mes)
	}
	base := DefaultPRFBaseURL
	if c != nil && c.prfBaseURL != "" {
		base = c.prfBaseURL
	}
	if mes > 0 {
		return fmt.Sprintf("%s/dados-abertos/acidentes-%04d-%02d.zip", base, ano, mes), nil
	}
	return fmt.Sprintf("%s/dados-abertos/datatran%04d.zip", base, ano), nil
}

// FrotaMunicipioURL returns the endpoint URL for municipal fleet data for optional ano and mes.
// When ano and mes are both 0 it returns the latest snapshot path.
func (c *Client) FrotaMunicipioURL(ano, mes int) (string, error) {
	return c.frotaMunicipioURL("SENATRAN", ano, mes)
}

func (c *Client) frotaMunicipioURL(orgao string, ano, mes int) (string, error) {
	if ano == 0 && mes != 0 {
		return "", fmt.Errorf("%w: month %d requires a non-zero year", ErrInvalidParams, mes)
	}
	if ano != 0 && (ano < 1990 || ano > 2100) {
		return "", fmt.Errorf("%w: invalid fleet year %d", ErrInvalidParams, ano)
	}
	if mes < 0 || mes > 12 {
		return "", fmt.Errorf("%w: invalid fleet month %d", ErrInvalidParams, mes)
	}
	base := DefaultSENATRANBaseURL
	if strings.EqualFold(strings.TrimSpace(orgao), "DNIT") {
		base = DefaultDNITBaseURL
		if c != nil && c.dnitBaseURL != "" {
			base = c.dnitBaseURL
		}
	} else if c != nil && c.senatranBaseURL != "" {
		base = c.senatranBaseURL
	}
	if ano == 0 {
		return base + DefaultSENATRANFrotaPath, nil
	}
	if mes > 0 {
		return fmt.Sprintf("%s/dataset/frota-de-veiculos/frota-municipios-%04d-%02d.csv", base, ano, mes), nil
	}
	return fmt.Sprintf("%s/dataset/frota-de-veiculos/frota-municipios-%04d.csv", base, ano), nil
}

func (c *Client) fetchPayload(ctx context.Context, rawURL, license, frequency string, cacheDays int) (*coleta.Response, error) {
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   license,
		Frequency: frequency,
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %s", ErrPackageUnavailable, rawURL)
		}
		return nil, err
	}
	return resp, nil
}
