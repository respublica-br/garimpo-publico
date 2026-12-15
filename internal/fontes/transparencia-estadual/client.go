package transparenciaestadual

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var (
	// ErrInvalidConfig indicates invalid client configuration such as a nil *coleta.Client,
	// missing base URL, or malformed URL.
	ErrInvalidConfig = errors.New("transparenciaestadual: invalid configuration")

	// ErrUnsupportedUF indicates a requested UF is unknown or does not expose a
	// CKAN v3 portal configured in this module without an explicit WithBaseURL override.
	ErrUnsupportedUF = errors.New("transparenciaestadual: unsupported UF for CKAN")

	// ErrNilCallback indicates a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("transparenciaestadual: callback must not be nil")

	// ErrInvalidParams indicates invalid query or filter parameters.
	ErrInvalidParams = errors.New("transparenciaestadual: invalid parameters")

	// ErrEmptyCSV indicates a CSV stream contained no header or records.
	ErrEmptyCSV = errors.New("transparenciaestadual: empty CSV input")

	// ErrInvalidCSV indicates malformed CSV structure or invalid field values.
	ErrInvalidCSV = errors.New("transparenciaestadual: invalid CSV data")

	// ErrNoMatchingResource indicates no matching downloadable resource was found in a dataset or ZIP archive.
	ErrNoMatchingResource = errors.New("transparenciaestadual: no matching resource found")
)

// Option configures a Client during construction via NewClient or NewClientForUF.
type Option func(*clientConfig)

type clientConfig struct {
	uf           string
	baseURL      string
	apiKey       string
	fetchOptions *coleta.FetchOptions
	pageSize     int
}

// WithBaseURL sets or overrides the CKAN portal base URL (for example
// "https://dados.ba.gov.br" or an httptest/coletatest server URL).
func WithBaseURL(baseURL string) Option {
	return func(cfg *clientConfig) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			cfg.baseURL = trimmed
		}
	}
}

// WithUF associates the Client with a Brazilian state code (e.g. "BA", "SC",
// "ES", "MG"). When WithBaseURL is not specified, NewClient resolves the UF's
// verified CKAN base URL from Catalog().
func WithUF(uf string) Option {
	return func(cfg *clientConfig) {
		cfg.uf = strings.ToUpper(strings.TrimSpace(uf))
	}
}

// WithAPIKey sets an optional CKAN API token forwarded to the underlying ckan.Client.
func WithAPIKey(apiKey string) Option {
	return func(cfg *clientConfig) {
		cfg.apiKey = strings.TrimSpace(apiKey)
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every CKAN and resource request.
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(cfg *clientConfig) {
		copied := opts
		cfg.fetchOptions = &copied
	}
}

// WithPageSize sets the default page size used when paginating CKAN dataset searches.
func WithPageSize(size int) Option {
	return func(cfg *clientConfig) {
		if size > 0 {
			cfg.pageSize = size
		}
	}
}

// Client is a unified CKAN v3 state transparency client built on top of
// github.com/respublica-br/garimpo-publico/internal/fontes/ckan and github.com/respublica-br/garimpo-publico/internal/fontes/coleta.
type Client struct {
	ckan    *ckan.Client
	uf      string
	baseURL string
}

// NewClient constructs a unified CKAN Client backed by coletaClient.
// Either WithBaseURL or a CKAN-enabled WithUF (e.g. "BA", "SC", "ES", "MG")
// must be supplied.
func NewClient(coletaClient *coleta.Client, opts ...Option) (*Client, error) {
	if coletaClient == nil {
		return nil, fmt.Errorf("%w: coletaClient must not be nil", ErrInvalidConfig)
	}

	var cfg clientConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if cfg.uf != "" {
		if cov, ok := Lookup(cfg.uf); ok {
			cfg.uf = cov.UF
			if cfg.baseURL == "" {
				if !cov.SupportsCKAN() {
					return nil, fmt.Errorf("%w: %s (%s)", ErrUnsupportedUF, cov.UF, cov.Limitation)
				}
				cfg.baseURL = cov.CKANBaseURL
			}
		} else if cfg.baseURL == "" {
			return nil, fmt.Errorf("%w: unknown UF %q", ErrUnsupportedUF, cfg.uf)
		}
	}

	if cfg.baseURL == "" {
		return nil, fmt.Errorf("%w: baseURL or CKAN-enabled UF must be provided", ErrInvalidConfig)
	}

	var ckanOpts []ckan.Option
	if cfg.apiKey != "" {
		ckanOpts = append(ckanOpts, ckan.WithAPIKey(cfg.apiKey))
	}
	if cfg.fetchOptions != nil {
		ckanOpts = append(ckanOpts, ckan.WithFetchOptions(*cfg.fetchOptions))
	}
	if cfg.pageSize > 0 {
		ckanOpts = append(ckanOpts, ckan.WithPageSize(cfg.pageSize))
	}

	ckanClient, err := ckan.New(coletaClient, cfg.baseURL, ckanOpts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}

	return &Client{
		ckan:    ckanClient,
		uf:      cfg.uf,
		baseURL: strings.TrimRight(cfg.baseURL, "/"),
	}, nil
}

// NewClientForUF constructs a Client configured for uf, resolving its CKAN URL
// from Catalog() unless overridden via WithBaseURL in opts.
func NewClientForUF(coletaClient *coleta.Client, uf string, opts ...Option) (*Client, error) {
	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, WithUF(uf))
	allOpts = append(allOpts, opts...)
	return NewClient(coletaClient, allOpts...)
}

// UF returns the normalized two-letter state code associated with this Client, if any.
func (c *Client) UF() string {
	if c == nil {
		return ""
	}
	return c.uf
}

// BaseURL returns the configured CKAN portal base URL.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// Coverage returns the StateCoverage entry for the Client's configured UF, if any.
func (c *Client) Coverage() (StateCoverage, bool) {
	if c == nil || c.uf == "" {
		return StateCoverage{}, false
	}
	return Lookup(c.uf)
}

// CKAN returns the underlying *ckan.Client for advanced CKAN Action API calls.
func (c *Client) CKAN() *ckan.Client {
	if c == nil {
		return nil
	}
	return c.ckan
}

func (c *Client) ensureReady() error {
	if c == nil || c.ckan == nil {
		return fmt.Errorf("%w: client is not initialized", ErrInvalidConfig)
	}
	return nil
}
