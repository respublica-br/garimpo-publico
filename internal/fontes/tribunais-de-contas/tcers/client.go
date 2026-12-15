// Package tcers implements a client and streaming CSV/ZIP parsers for the
// Tribunal de Contas do Estado do Rio Grande do Sul (TCE-RS) open data portal
// (LicitaCon on CKAN at dados.tce.rs.gov.br).
package tcers

import (
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/tribunais-de-contas"
)

const (
	// DefaultBaseURL is the official TCE-RS CKAN open data portal URL.
	DefaultBaseURL = "https://dados.tce.rs.gov.br"
)

var (
	// ErrInvalidConfig indicates invalid client configuration such as a nil *coleta.Client or malformed base URL.
	ErrInvalidConfig = errors.New("tcers: invalid configuration")

	// ErrNilCallback indicates a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("tcers: callback must not be nil")

	// ErrInvalidParams indicates invalid query or filter parameters.
	ErrInvalidParams = errors.New("tcers: invalid parameters")

	// ErrEmptyCSV indicates a CSV stream contained no header or records.
	ErrEmptyCSV = errors.New("tcers: empty CSV input")

	// ErrInvalidCSV indicates malformed CSV structure or invalid field values.
	ErrInvalidCSV = errors.New("tcers: invalid CSV data")

	// ErrNoMatchingResource indicates no matching downloadable resource was found in a dataset or ZIP archive.
	ErrNoMatchingResource = errors.New("tcers: no matching resource found")
)

// Coverage returns the explicit coverage metadata and known limitations for TCE-RS.
func Coverage() tces.CoverageInfo {
	info, _ := tces.Lookup("TCE-RS")
	return info
}

// Option configures a Client during construction via NewClient.
type Option func(*clientConfig)

type clientConfig struct {
	baseURL      string
	apiKey       string
	fetchOptions *coleta.FetchOptions
	pageSize     int
}

// WithBaseURL overrides the TCE-RS CKAN portal base URL (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(cfg *clientConfig) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			cfg.baseURL = trimmed
		}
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

// Client accesses TCE-RS open data datasets and LicitaCon CSV/ZIP resources
// through github.com/respublica-br/garimpo-publico/internal/fontes/ckan and github.com/respublica-br/garimpo-publico/internal/fontes/coleta.
type Client struct {
	ckan    *ckan.Client
	baseURL string
}

// NewClient constructs a TCE-RS Client backed by coletaClient.
func NewClient(coletaClient *coleta.Client, opts ...Option) (*Client, error) {
	if coletaClient == nil {
		return nil, fmt.Errorf("%w: coletaClient must not be nil", ErrInvalidConfig)
	}

	cfg := clientConfig{
		baseURL: DefaultBaseURL,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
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
		baseURL: strings.TrimRight(cfg.baseURL, "/"),
	}, nil
}

// BaseURL returns the configured TCE-RS portal base URL.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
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
