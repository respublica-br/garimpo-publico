// Package ambiente provides streaming CSV/JSON parsers and an auditable
// coleta-backed client for Brazilian environmental enforcement datasets from
// IBAMA and ICMBio (autos de infração e áreas embargadas).
package ambiente

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultIBAMABaseURL is the default base URL for IBAMA Open Data downloads.
	DefaultIBAMABaseURL = "https://dadosabertos.ibama.gov.br"

	// DefaultICMBioBaseURL is the default base URL for ICMBio Open Data downloads.
	DefaultICMBioBaseURL = "https://www.gov.br/icmbio/pt-br/assuntos/dados_abertos"

	// DefaultIBAMAAutosPath is the default path for IBAMA autos de infração CSV.
	DefaultIBAMAAutosPath = "/dados/SICAFI/AI/Quantidade/auto_infracao.csv"

	// DefaultIBAMAAreasEmbargadasPath is the default path for IBAMA termos de embargo CSV.
	DefaultIBAMAAreasEmbargadasPath = "/dados/SICAFI/TE/termo_embargo.csv"

	// DefaultICMBioAutosPath is the default path for ICMBio autos de infração CSV.
	DefaultICMBioAutosPath = "/icmbio/autos_infracao.csv"

	// DefaultICMBioAreasEmbargadasPath is the default path for ICMBio áreas embargadas CSV.
	DefaultICMBioAreasEmbargadasPath = "/icmbio/areas_embargadas.csv"

	// LicenseIBAMA records the provenance license string for IBAMA open data.
	LicenseIBAMA = "Dados Abertos IBAMA"

	// LicenseICMBio records the provenance license string for ICMBio open data.
	LicenseICMBio = "Dados Abertos ICMBio"
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides both the IBAMA and ICMBio base URLs (useful for tests).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.ibamaBaseURL = trimmed
			c.icmbioBaseURL = trimmed
		}
	}
}

// WithIBAMABaseURL overrides the IBAMA Open Data base URL.
func WithIBAMABaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.ibamaBaseURL = trimmed
		}
	}
}

// WithICMBioBaseURL overrides the ICMBio Open Data base URL.
func WithICMBioBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.icmbioBaseURL = trimmed
		}
	}
}

// Client accesses IBAMA and ICMBio open-data datasets via an auditable *coleta.Client.
type Client struct {
	httpClient    *coleta.Client
	ibamaBaseURL  string
	icmbioBaseURL string
}

// NewClient constructs an ambiente Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient:    httpClient,
		ibamaBaseURL:  DefaultIBAMABaseURL,
		icmbioBaseURL: DefaultICMBioBaseURL,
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

// AutosInfracaoURL returns the configured default autos de infração URL for orgao.
func (c *Client) AutosInfracaoURL(orgao Orgao) (string, error) {
	norm, err := ParseOrgao(string(orgao))
	if err != nil {
		return "", err
	}
	switch norm {
	case OrgaoIBAMA:
		return c.ibamaBaseURL + DefaultIBAMAAutosPath, nil
	case OrgaoICMBio:
		return c.icmbioBaseURL + DefaultICMBioAutosPath, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidOrgao, orgao)
	}
}

// AreasEmbargadasURL returns the configured default áreas embargadas URL for orgao.
func (c *Client) AreasEmbargadasURL(orgao Orgao) (string, error) {
	norm, err := ParseOrgao(string(orgao))
	if err != nil {
		return "", err
	}
	switch norm {
	case OrgaoIBAMA:
		return c.ibamaBaseURL + DefaultIBAMAAreasEmbargadasPath, nil
	case OrgaoICMBio:
		return c.icmbioBaseURL + DefaultICMBioAreasEmbargadasPath, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidOrgao, orgao)
	}
}

// StreamAutosInfracao fetches and streams environmental infraction notices (autos
// de infração) for orgao (IBAMA or ICMBio), preserving coleta.Manifest provenance
// on each record and returning the recorded manifest.
func (c *Client) StreamAutosInfracao(ctx context.Context, orgao Orgao, fn func(AutoInfracao) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	norm, err := ParseOrgao(string(orgao))
	if err != nil {
		return coleta.Manifest{}, err
	}
	rawURL, err := c.AutosInfracaoURL(norm)
	if err != nil {
		return coleta.Manifest{}, err
	}
	return c.StreamAutosInfracaoURL(ctx, rawURL, norm, 0, fn)
}

// StreamAutosInfracaoURL fetches and streams autos de infração (CSV, JSON, or ZIP)
// from an explicit URL, preserving coleta.Manifest provenance.
func (c *Client) StreamAutosInfracaoURL(ctx context.Context, rawURL string, orgao Orgao, cacheDays int, fn func(AutoInfracao) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	norm, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: empty URL", ErrInvalidParams)
	}

	resp, err := c.fetchPayload(ctx, rawURL, norm, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	err = streamBytesOrZIP(resp.Body, func(r io.Reader) error {
		return parseAutosInfracaoStream(r, norm, rawURL, &resp.Manifest, fn)
	})
	if err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// AutosInfracao fetches and optionally filters environmental infraction notices.
func (c *Client) AutosInfracao(ctx context.Context, params AutosInfracaoParams) ([]AutoInfracao, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	targetURL := strings.TrimSpace(params.URL)
	var norm Orgao
	if targetURL == "" {
		var err error
		norm, err = ParseOrgao(string(params.Orgao))
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
		targetURL, err = c.AutosInfracaoURL(norm)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
	} else {
		var err error
		norm, err = normalizeOptionalOrgao(params.Orgao)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
	}

	var out []AutoInfracao
	manifest, err := c.StreamAutosInfracaoURL(ctx, targetURL, norm, params.CacheDays, func(item AutoInfracao) error {
		if !matchesDocFilter(params.CPFCNPJ, item.CPFCNPJ, item.CPFCNPJMascarado) {
			return nil
		}
		if !matchesIBGEFilter(params.MunicipioIBGE, item.MunicipioIBGE) {
			return nil
		}
		if !matchesUFFilter(params.UF, item.UF) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// StreamAreasEmbargadas fetches and streams embargoed areas (áreas embargadas /
// termos de embargo) for orgao (IBAMA or ICMBio), preserving coleta.Manifest
// provenance on each record and returning the recorded manifest.
func (c *Client) StreamAreasEmbargadas(ctx context.Context, orgao Orgao, fn func(AreaEmbargada) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	norm, err := ParseOrgao(string(orgao))
	if err != nil {
		return coleta.Manifest{}, err
	}
	rawURL, err := c.AreasEmbargadasURL(norm)
	if err != nil {
		return coleta.Manifest{}, err
	}
	return c.StreamAreasEmbargadasURL(ctx, rawURL, norm, 0, fn)
}

// StreamAreasEmbargadasURL fetches and streams áreas embargadas (CSV, JSON,
// GeoJSON, or ZIP) from an explicit URL, preserving coleta.Manifest provenance.
func (c *Client) StreamAreasEmbargadasURL(ctx context.Context, rawURL string, orgao Orgao, cacheDays int, fn func(AreaEmbargada) error) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	norm, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: empty URL", ErrInvalidParams)
	}

	resp, err := c.fetchPayload(ctx, rawURL, norm, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	err = streamBytesOrZIP(resp.Body, func(r io.Reader) error {
		return parseAreasEmbargadasStream(r, norm, rawURL, &resp.Manifest, fn)
	})
	if err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// AreasEmbargadas fetches and optionally filters embargoed environmental areas.
func (c *Client) AreasEmbargadas(ctx context.Context, params AreasEmbargadasParams) ([]AreaEmbargada, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	targetURL := strings.TrimSpace(params.URL)
	var norm Orgao
	if targetURL == "" {
		var err error
		norm, err = ParseOrgao(string(params.Orgao))
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
		targetURL, err = c.AreasEmbargadasURL(norm)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
	} else {
		var err error
		norm, err = normalizeOptionalOrgao(params.Orgao)
		if err != nil {
			return nil, coleta.Manifest{}, err
		}
	}

	var out []AreaEmbargada
	manifest, err := c.StreamAreasEmbargadasURL(ctx, targetURL, norm, params.CacheDays, func(item AreaEmbargada) error {
		if !matchesDocFilter(params.CPFCNPJ, item.CPFCNPJ, item.CPFCNPJMascarado) {
			return nil
		}
		if !matchesIBGEFilter(params.MunicipioIBGE, item.MunicipioIBGE) {
			return nil
		}
		if !matchesUFFilter(params.UF, item.UF) {
			return nil
		}
		if !matchesExactFoldFilter(params.CodigoUC, item.CodigoUC) {
			return nil
		}
		out = append(out, item)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

func (c *Client) fetchPayload(ctx context.Context, rawURL string, orgao Orgao, cacheDays int) (*coleta.Response, error) {
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   licenseForOrgao(orgao),
		Frequency: "daily",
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

func licenseForOrgao(orgao Orgao) string {
	switch orgao {
	case OrgaoIBAMA:
		return LicenseIBAMA
	case OrgaoICMBio:
		return LicenseICMBio
	default:
		return ""
	}
}

func matchesDocFilter(filter, value string, masked bool) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	if masked {
		return strings.EqualFold(f, strings.TrimSpace(value))
	}
	fNorm, fMasked := normalizeCPFCNPJ(f)
	if fMasked {
		return false
	}
	return fNorm != "" && strings.EqualFold(fNorm, value)
}

func matchesIBGEFilter(filter, value string) bool {
	f := normalizeMunicipioIBGE(filter)
	if strings.TrimSpace(filter) == "" {
		return true
	}
	return f != "" && f == value
}

func matchesUFFilter(filter, value string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	return strings.EqualFold(f, value)
}

func matchesExactFoldFilter(filter, value string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	return strings.EqualFold(f, strings.TrimSpace(value))
}
