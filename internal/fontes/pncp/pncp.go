// Package pncp provides a Go client for the Brazilian National Public Procurement
// Portal (Portal Nacional de Contratações Públicas — PNCP) public APIs.
package pncp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultConsultaBaseURL is the default base URL for PNCP Consulta API v1.
	DefaultConsultaBaseURL = "https://pncp.gov.br/api/consulta/v1"

	// DefaultPNCPBaseURL is the default base URL for PNCP Core API v1.
	DefaultPNCPBaseURL = "https://pncp.gov.br/api/pncp/v1"

	// DefaultConsultaPageSize is the default page size for /api/consulta/v1 list endpoints.
	DefaultConsultaPageSize = 50

	// DefaultItensPageSize is the explicit page size used for /itens pagination to avoid
	// PNCP's silent 10-item default truncation.
	DefaultItensPageSize = 500

	// DefaultItemRetryAttempts is the default number of retries on intermittent 403/404
	// responses from /itens and /itens/quantidade.
	DefaultItemRetryAttempts = 2
)

var (
	// ErrInvalidKey indicates a missing or malformed CNPJ/ano/sequencial or numeroControlePNCP.
	ErrInvalidKey = errors.New("pncp: invalid compra reference")

	// ErrInvalidDateRange indicates a missing, malformed, or inverted date range.
	ErrInvalidDateRange = errors.New("pncp: invalid date range")

	// ErrInvalidParams indicates missing or invalid query parameters.
	ErrInvalidParams = errors.New("pncp: invalid parameters")

	// ErrPaginationCycle indicates a repeated URL or stalled pagination loop.
	ErrPaginationCycle = errors.New("pncp: pagination cycle detected")

	// ErrItemCountMismatch indicates that retrieved items differ from expected count.
	ErrItemCountMismatch = errors.New("pncp: item count mismatch")

	// ErrPartialCoverage indicates incomplete data due to 403/404 or count mismatch.
	ErrPartialCoverage = errors.New("pncp: partial coverage")
)

// PartialCoverageError describes an incomplete procurement item collection caused
// by HTTP 403/404 or a count mismatch against /itens/quantidade.
type PartialCoverageError struct {
	URL        string
	StatusCode int
	Expected   *int
	Retrieved  int
	Reason     string
	Err        error
}

// Error implements error.
func (e *PartialCoverageError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("pncp: partial coverage (%s)", e.Reason)
	}
	return fmt.Sprintf("pncp: partial coverage for %s (HTTP %d, retrieved %d)", e.URL, e.StatusCode, e.Retrieved)
}

// Unwrap returns the underlying cause (*coleta.HTTPError or ErrItemCountMismatch).
func (e *PartialCoverageError) Unwrap() error {
	return e.Err
}

// Is reports whether target matches ErrPartialCoverage.
func (e *PartialCoverageError) Is(target error) bool {
	return target == ErrPartialCoverage
}

// Client accesses PNCP Consulta v1 and PNCP v1 endpoints using an underlying
// auditable *coleta.Client.
type Client struct {
	httpClient        *coleta.Client
	consultaBaseURL   string
	pncpBaseURL       string
	consultaPageSize  int
	itemPageSize      int
	itemRetryAttempts int
	itemRetryDelay    time.Duration
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithConsultaBaseURL overrides the PNCP Consulta v1 base URL.
func WithConsultaBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.consultaBaseURL = trimmed
		}
	}
}

// WithPNCPBaseURL overrides the PNCP Core API v1 base URL.
func WithPNCPBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.pncpBaseURL = trimmed
		}
	}
}

// WithConsultaPageSize overrides the default page size for Consulta API v1 list queries.
func WithConsultaPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.consultaPageSize = n
		}
	}
}

// WithItemPageSize overrides the explicit tamanhoPagina used on /itens (default 500).
func WithItemPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.itemPageSize = n
		}
	}
}

// WithItemRetryAttempts sets how many extra retries are attempted when /itens or
// /itens/quantidade returns an intermittent HTTP 403 or 404.
func WithItemRetryAttempts(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.itemRetryAttempts = n
		}
	}
}

// WithItemRetryDelay sets the wait duration between retries on intermittent 403/404.
func WithItemRetryDelay(d time.Duration) Option {
	return func(c *Client) {
		if d >= 0 {
			c.itemRetryDelay = d
		}
	}
}

// NewClient constructs a Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("pncp: httpClient must not be nil")
	}
	c := &Client{
		httpClient:        httpClient,
		consultaBaseURL:   DefaultConsultaBaseURL,
		pncpBaseURL:       DefaultPNCPBaseURL,
		consultaPageSize:  DefaultConsultaPageSize,
		itemPageSize:      DefaultItensPageSize,
		itemRetryAttempts: DefaultItemRetryAttempts,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Validate normalizes and validates a CompraRef.
func (r CompraRef) Validate() (CompraRef, error) {
	cnpj := sanitizeDigits(r.CNPJ)
	if len(cnpj) != 14 || r.Ano <= 0 || r.Sequencial <= 0 {
		return CompraRef{}, fmt.Errorf("%w: cnpj=%q ano=%d sequencial=%d", ErrInvalidKey, r.CNPJ, r.Ano, r.Sequencial)
	}
	return CompraRef{
		CNPJ:       cnpj,
		Ano:        r.Ano,
		Sequencial: r.Sequencial,
	}, nil
}

// ParseNumeroControlePNCP parses a PNCP control number formatted as
// "{cnpj}-{type}-{sequencial}/{ano}" (for example "00394494000136-1-000123/2025").
func ParseNumeroControlePNCP(s string) (CompraRef, error) {
	trimmed := strings.TrimSpace(s)
	slashIdx := strings.LastIndex(trimmed, "/")
	if slashIdx <= 0 || slashIdx == len(trimmed)-1 {
		return CompraRef{}, fmt.Errorf("%w: %q", ErrInvalidKey, s)
	}
	ano, err := strconv.Atoi(trimmed[slashIdx+1:])
	if err != nil || ano <= 0 {
		return CompraRef{}, fmt.Errorf("%w: %q", ErrInvalidKey, s)
	}
	parts := strings.Split(trimmed[:slashIdx], "-")
	if len(parts) != 3 {
		return CompraRef{}, fmt.Errorf("%w: %q", ErrInvalidKey, s)
	}
	seq, err := strconv.Atoi(parts[2])
	if err != nil || seq <= 0 {
		return CompraRef{}, fmt.Errorf("%w: %q", ErrInvalidKey, s)
	}
	return CompraRef{
		CNPJ:       parts[0],
		Ano:        ano,
		Sequencial: seq,
	}.Validate()
}

type consultaEnvelope[T any] struct {
	Data             []T  `json:"data"`
	TotalRegistros   int  `json:"totalRegistros"`
	TotalPaginas     *int `json:"totalPaginas"`
	NumeroPagina     int  `json:"numeroPagina"`
	PaginasRestantes *int `json:"paginasRestantes"`
	Empty            bool `json:"empty"`
}

func (c *Client) getJSONOrNoContent(ctx context.Context, rawURL string, opts coleta.FetchOptions, dst any) (bool, coleta.Manifest, error) {
	if opts.Accept == "" {
		opts.Accept = "application/json"
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		return false, coleta.Manifest{}, err
	}
	if resp.Manifest.HTTPStatus == http.StatusNoContent {
		return true, resp.Manifest, nil
	}
	if looksLikeHTML(resp.Body) {
		return false, resp.Manifest, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
	}
	if dst != nil {
		if err := json.Unmarshal(resp.Body, dst); err != nil {
			return false, resp.Manifest, fmt.Errorf("pncp: invalid JSON from %s: %w", rawURL, err)
		}
	}
	return false, resp.Manifest, nil
}

func (c *Client) getRawOrNoContent(ctx context.Context, rawURL string, opts coleta.FetchOptions) ([]byte, bool, coleta.Manifest, error) {
	if opts.Accept == "" {
		opts.Accept = "application/json"
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		return nil, false, coleta.Manifest{}, err
	}
	if resp.Manifest.HTTPStatus == http.StatusNoContent {
		return nil, true, resp.Manifest, nil
	}
	if looksLikeHTML(resp.Body) {
		return nil, false, resp.Manifest, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
	}
	return resp.Body, false, resp.Manifest, nil
}

func decodeListOrEnvelope[T any](body []byte, envelopeKeys ...string) ([]T, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var items []T
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	if trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, err
		}
		for _, key := range envelopeKeys {
			raw, ok := obj[key]
			if !ok || len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				continue
			}
			var items []T
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, err
			}
			return items, nil
		}
		return nil, fmt.Errorf("pncp: JSON object missing expected list key (%s)", strings.Join(envelopeKeys, ", "))
	}
	return nil, fmt.Errorf("pncp: unexpected JSON token %q", trimmed[:1])
}

type consultaPaginationMeta struct {
	TotalRegistros int
	TotalPaginas   int
	NoContent      bool
	Manifests      []coleta.Manifest
}

func paginateConsulta[T any](
	ctx context.Context,
	c *Client,
	endpoint string,
	baseQuery url.Values,
	startPage int,
	pageSize int,
	maxPages int,
	cacheDays int,
	onPage func(pageURL string, items []T) error,
) (consultaPaginationMeta, error) {
	if startPage <= 0 {
		startPage = 1
	}
	if pageSize <= 0 {
		pageSize = c.consultaPageSize
	}

	var meta consultaPaginationMeta
	visited := make(map[string]bool)
	page := startPage
	fetchedPages := 0

	for {
		q := cloneValues(baseQuery)
		q.Set("pagina", strconv.Itoa(page))
		q.Set("tamanhoPagina", strconv.Itoa(pageSize))
		pageURL := endpoint + "?" + q.Encode()

		if visited[pageURL] {
			return meta, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL)
		}
		visited[pageURL] = true

		var env consultaEnvelope[T]
		noContent, manifest, err := c.getJSONOrNoContent(ctx, pageURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
		if err != nil {
			return meta, err
		}
		meta.Manifests = append(meta.Manifests, manifest)

		if noContent {
			if fetchedPages == 0 {
				meta.NoContent = true
			}
			break
		}

		fetchedPages++
		if env.TotalRegistros > meta.TotalRegistros {
			meta.TotalRegistros = env.TotalRegistros
		}
		if env.TotalPaginas != nil && *env.TotalPaginas > meta.TotalPaginas {
			meta.TotalPaginas = *env.TotalPaginas
		}

		if err := onPage(pageURL, env.Data); err != nil {
			return meta, err
		}

		if maxPages > 0 && fetchedPages >= maxPages {
			break
		}
		if env.Empty || len(env.Data) == 0 {
			break
		}
		if env.PaginasRestantes != nil {
			if *env.PaginasRestantes <= 0 {
				break
			}
		} else if env.TotalPaginas != nil {
			if page >= *env.TotalPaginas {
				break
			}
		} else if len(env.Data) < pageSize {
			break
		}

		page++
	}

	return meta, nil
}

func cloneValues(src url.Values) url.Values {
	dst := make(url.Values, len(src)+2)
	for k, v := range src {
		cp := make([]string, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}

func sanitizeDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func normalizeDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("%w: empty date", ErrInvalidDateRange)
	}
	compact := strings.ReplaceAll(s, "-", "")
	if len(compact) != 8 {
		return "", fmt.Errorf("%w: invalid date %q (expected YYYYMMDD or YYYY-MM-DD)", ErrInvalidDateRange, raw)
	}
	if _, err := time.Parse("20060102", compact); err != nil {
		return "", fmt.Errorf("%w: invalid date %q: %v", ErrInvalidDateRange, raw, err)
	}
	return compact, nil
}

func validateDateRange(startRaw, endRaw string) (string, string, error) {
	start, err := normalizeDate(startRaw)
	if err != nil {
		return "", "", err
	}
	end, err := normalizeDate(endRaw)
	if err != nil {
		return "", "", err
	}
	if start > end {
		return "", "", fmt.Errorf("%w: dataInicial %s > dataFinal %s", ErrInvalidDateRange, start, end)
	}
	return start, end, nil
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
}

var htmlPrefixes = [][]byte{
	[]byte("<!doctype"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
	[]byte("<title"),
	[]byte("<script"),
	[]byte("<style"),
	[]byte("<div"),
	[]byte("<span"),
	[]byte("<p>"),
	[]byte("<h1"),
	[]byte("<!--"),
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range htmlPrefixes {
		if bytes.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
