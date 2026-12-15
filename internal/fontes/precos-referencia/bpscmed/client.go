// Package bpscmed provides streaming CSV parsers and coleta-backed HTTP
// clients for Brazilian public health reference prices:
//   - CMED/Anvisa (Câmara de Regulação do Mercado de Medicamentos): PF, PMC,
//     and PMVG (Preço Máximo de Venda ao Governo, the legal price ceiling for
//     eligible public purchases and judicial orders; CC-BY).
//   - BPS (Banco de Preços em Saúde / Ministério da Saúde): annual compiled
//     public and private medicine/device purchase CSVs keyed by CATMAT (Código BR).
package bpscmed

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultCMEDLicense documents the Creative Commons Attribution license declared by Anvisa for CMED tables.
	DefaultCMEDLicense = "CC-BY"
)

var (
	// ErrMissingCMEDColumn indicates the CSV header lacks required CMED columns.
	ErrMissingCMEDColumn = errors.New("bpscmed: CMED CSV missing required columns")

	// ErrMissingBPSColumn indicates the CSV header lacks required BPS columns.
	ErrMissingBPSColumn = errors.New("bpscmed: BPS CSV missing required columns")
)

// Client downloads and streams CMED and BPS CSV resources using an underlying
// auditable coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL sets a base URL used when relative paths are passed to Fetch* methods.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// NewClient constructs a bpscmed Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("bpscmed: httpClient must not be nil")
	}
	c := &Client{
		httpClient: httpClient,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) resolveURL(rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("bpscmed: URL must not be empty")
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed, nil
	}
	if c.baseURL == "" {
		return "", fmt.Errorf("bpscmed: relative URL %q requires WithBaseURL", rawURL)
	}
	if strings.HasPrefix(trimmed, "/") {
		return c.baseURL + trimmed, nil
	}
	return c.baseURL + "/" + trimmed, nil
}

// FetchCMEDCSV downloads a CMED CSV via coleta.Client, streams parsed records
// into fn, and returns the auditable coleta.Manifest.
func (c *Client) FetchCMEDCSV(ctx context.Context, rawURL string, opts coleta.FetchOptions, fn func(CMEDRecord) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("bpscmed: callback fn must not be nil")
	}
	targetURL, err := c.resolveURL(rawURL)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if opts.License == "" {
		opts.License = DefaultCMEDLicense
	}
	resp, err := c.httpClient.Get(ctx, targetURL, opts)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamCMEDCSV(bytes.NewReader(resp.Body), targetURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseCMEDCSVURL downloads a CMED CSV via coleta.Client and returns all
// parsed records along with the auditable coleta.Manifest.
func (c *Client) ParseCMEDCSVURL(ctx context.Context, rawURL string, opts coleta.FetchOptions) ([]CMEDRecord, coleta.Manifest, error) {
	var out []CMEDRecord
	manifest, err := c.FetchCMEDCSV(ctx, rawURL, opts, func(rec CMEDRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// FetchBPSCSV downloads a BPS compiled CSV via coleta.Client, streams parsed
// records into fn, and returns the auditable coleta.Manifest.
func (c *Client) FetchBPSCSV(ctx context.Context, rawURL string, opts coleta.FetchOptions, fn func(BPSRecord) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("bpscmed: callback fn must not be nil")
	}
	targetURL, err := c.resolveURL(rawURL)
	if err != nil {
		return coleta.Manifest{}, err
	}
	resp, err := c.httpClient.Get(ctx, targetURL, opts)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamBPSCSV(bytes.NewReader(resp.Body), targetURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseBPSCSVURL downloads a BPS compiled CSV via coleta.Client and returns all
// parsed records along with the auditable coleta.Manifest.
func (c *Client) ParseBPSCSVURL(ctx context.Context, rawURL string, opts coleta.FetchOptions) ([]BPSRecord, coleta.Manifest, error) {
	var out []BPSRecord
	manifest, err := c.FetchBPSCSV(ctx, rawURL, opts, func(rec BPSRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}
