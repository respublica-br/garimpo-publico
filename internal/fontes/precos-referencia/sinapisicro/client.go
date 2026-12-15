// Package sinapisicro provides streaming CSV/tabular parsers and coleta-backed
// HTTP clients for Brazilian public engineering cost reference tables:
//   - SINAPI (Sistema Nacional de Pesquisa de Custos e Índices da Construção
//     Civil — Caixa/IBGE, Decreto 7.983/2013): inputs (insumos) and service
//     compositions (composições) with median prices in centavos and
//     desonerado vs não-desonerado payroll tax regimes.
//   - SICRO (Sistema de Custos Referenciais de Obras — DNIT): transport and
//     infrastructure reference unit costs in centavos.
//
// IMPORTANT DESIGN CONSTRAINT:
// This package intentionally NEVER hardcodes a BDI (Benefícios e Despesas
// Indiretas) percentage. BDI is a dated, contract- and regime-specific external
// parameter (e.g. DNIT SICRO BDI tables by contract size/regime/SELIC and
// Acórdão TCU 2622/2013) and must be supplied by the caller/auditor.
package sinapisicro

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

var (
	// ErrMissingSINAPIColumn indicates the CSV header lacks required SINAPI columns.
	ErrMissingSINAPIColumn = errors.New("sinapisicro: SINAPI CSV missing required columns")

	// ErrMissingSICROColumn indicates the CSV header lacks required SICRO columns.
	ErrMissingSICROColumn = errors.New("sinapisicro: SICRO CSV missing required columns")
)

// Client downloads and streams SINAPI and SICRO CSV tables using an underlying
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

// NewClient constructs a sinapisicro Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("sinapisicro: httpClient must not be nil")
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
		return "", fmt.Errorf("sinapisicro: URL must not be empty")
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed, nil
	}
	if c.baseURL == "" {
		return "", fmt.Errorf("sinapisicro: relative URL %q requires WithBaseURL", rawURL)
	}
	if strings.HasPrefix(trimmed, "/") {
		return c.baseURL + trimmed, nil
	}
	return c.baseURL + "/" + trimmed, nil
}

// FetchSINAPICSV downloads a SINAPI CSV via coleta.Client, streams parsed
// records into fn, and returns the auditable coleta.Manifest.
func (c *Client) FetchSINAPICSV(ctx context.Context, rawURL string, defaults SINAPIDefaults, opts coleta.FetchOptions, fn func(SINAPIRecord) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("sinapisicro: callback fn must not be nil")
	}
	targetURL, err := c.resolveURL(rawURL)
	if err != nil {
		return coleta.Manifest{}, err
	}
	resp, err := c.httpClient.Get(ctx, targetURL, opts)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamSINAPICSV(bytes.NewReader(resp.Body), targetURL, defaults, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseSINAPICSVURL downloads a SINAPI CSV via coleta.Client and returns all
// parsed records along with the auditable coleta.Manifest.
func (c *Client) ParseSINAPICSVURL(ctx context.Context, rawURL string, defaults SINAPIDefaults, opts coleta.FetchOptions) ([]SINAPIRecord, coleta.Manifest, error) {
	var out []SINAPIRecord
	manifest, err := c.FetchSINAPICSV(ctx, rawURL, defaults, opts, func(rec SINAPIRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// FetchSICROCSV downloads a SICRO CSV via coleta.Client, streams parsed
// records into fn, and returns the auditable coleta.Manifest.
func (c *Client) FetchSICROCSV(ctx context.Context, rawURL string, defaults SICRODefaults, opts coleta.FetchOptions, fn func(SICRORecord) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("sinapisicro: callback fn must not be nil")
	}
	targetURL, err := c.resolveURL(rawURL)
	if err != nil {
		return coleta.Manifest{}, err
	}
	resp, err := c.httpClient.Get(ctx, targetURL, opts)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamSICROCSV(bytes.NewReader(resp.Body), targetURL, defaults, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseSICROCSVURL downloads a SICRO CSV via coleta.Client and returns all
// parsed records along with the auditable coleta.Manifest.
func (c *Client) ParseSICROCSVURL(ctx context.Context, rawURL string, defaults SICRODefaults, opts coleta.FetchOptions) ([]SICRORecord, coleta.Manifest, error) {
	var out []SICRORecord
	manifest, err := c.FetchSICROCSV(ctx, rawURL, defaults, opts, func(rec SICRORecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// parseReferencia parses month/year references in formats such as "03/2026",
// "2026-03", or "202603".
func parseReferencia(raw string) (mes, ano int, canonical string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, ""
	}
	if strings.Contains(s, "/") {
		parts := strings.Split(s, "/")
		if len(parts) == 2 {
			m, errM := strconv.Atoi(strings.TrimSpace(parts[0]))
			y, errY := strconv.Atoi(strings.TrimSpace(parts[1]))
			if errM == nil && errY == nil && m >= 1 && m <= 12 && y >= 1990 {
				return m, y, fmt.Sprintf("%04d-%02d", y, m)
			}
		}
	}
	if strings.Contains(s, "-") {
		parts := strings.Split(s, "-")
		if len(parts) == 2 {
			y, errY := strconv.Atoi(strings.TrimSpace(parts[0]))
			m, errM := strconv.Atoi(strings.TrimSpace(parts[1]))
			if errM == nil && errY == nil && m >= 1 && m <= 12 && y >= 1990 {
				return m, y, fmt.Sprintf("%04d-%02d", y, m)
			}
		}
	}
	digits := precosreferencia.DigitsOnly(s)
	if len(digits) == 6 {
		y, errY := strconv.Atoi(digits[:4])
		m, errM := strconv.Atoi(digits[4:])
		if errY == nil && errM == nil && y >= 1990 && m >= 1 && m <= 12 {
			return m, y, fmt.Sprintf("%04d-%02d", y, m)
		}
	}
	return 0, 0, s
}

func parseDesoneradoValue(s string) (bool, bool) {
	if b, ok := precosreferencia.ParseBoolBR(s); ok {
		return b, true
	}
	switch precosreferencia.NormalizeHeader(s) {
	case "desonerado", "com desoneracao":
		return true, true
	case "nao desonerado", "sem desoneracao", "onerado":
		return false, true
	default:
		return false, false
	}
}

type preambleMeta struct {
	uf         string
	mes        int
	ano        int
	referencia string
	desonerado *bool
}

func inspectPreambleLine(line string, meta *preambleMeta) {
	norm := precosreferencia.NormalizeHeader(line)
	if norm == "" {
		return
	}
	tokens := strings.Fields(norm)
	if strings.Contains(norm, "nao desonerado") || strings.Contains(norm, "sem desoneracao") || slices.Contains(tokens, "onerado") {
		v := false
		meta.desonerado = &v
	} else if slices.Contains(tokens, "desonerado") || strings.Contains(norm, "com desoneracao") {
		v := true
		meta.desonerado = &v
	}

	// Look for "uf sp" or "abrangencia sp" in preamble tokens.
	for i := 0; i < len(tokens)-1; i++ {
		if tokens[i] == "uf" && len(tokens[i+1]) == 2 {
			meta.uf = strings.ToUpper(tokens[i+1])
		}
	}
	// Look for MM/YYYY or YYYY-MM inside the raw line.
	for _, field := range strings.FieldsFunc(line, func(r rune) bool {
		return r == ' ' || r == ';' || r == ',' || r == ':' || r == '\t'
	}) {
		if m, y, canon := parseReferencia(field); m > 0 && y > 0 {
			meta.mes = m
			meta.ano = y
			meta.referencia = canon
		}
	}
}
