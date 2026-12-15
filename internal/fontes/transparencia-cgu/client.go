// Package transparenciacgu provides a Go client for the Brazilian Federal
// Transparency Portal (Portal da Transparência da CGU), covering both bulk
// CSV/ZIP sanctions snapshots (CEIS, CNEP, CEPIM, CEAF, Acordos de Leniência)
// and the authenticated REST API (/api-de-dados).
package transparenciacgu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultAPIBaseURL is the default base URL for the Portal da Transparência REST API.
	DefaultAPIBaseURL = "https://api.portaldatransparencia.gov.br/api-de-dados"

	// DefaultDownloadsBaseURL is the default base URL for bulk open-data CSV/ZIP downloads.
	DefaultDownloadsBaseURL = "https://portaldatransparencia.gov.br/download-de-dados"

	// DefaultUserAgent is the identified User-Agent sent to avoid generic WAF blocks.
	DefaultUserAgent = "respublica-br-transparencia-cgu/0.1"

	// APIKeyHeader is the authentication header required by the CGU REST API.
	APIKeyHeader = "chave-api-dados"
)

// Client accesses the Portal da Transparência bulk downloads and REST API using
// an underlying auditable *coleta.Client.
type Client struct {
	httpClient       *coleta.Client
	apiKey           string
	apiBaseURL       string
	downloadsBaseURL string
	userAgent        string
	now              func() time.Time
}

// Option configures a Client during construction via New.
type Option func(*Client)

// WithAPIKey sets the chave-api-dados authentication key for REST API calls.
func WithAPIKey(apiKey string) Option {
	return func(c *Client) {
		c.apiKey = strings.TrimSpace(apiKey)
	}
}

// WithAPIBaseURL overrides the Portal da Transparência REST API base URL.
func WithAPIBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.apiBaseURL = trimmed
		}
	}
}

// WithDownloadsBaseURL overrides the bulk CSV/ZIP downloads base URL.
func WithDownloadsBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.downloadsBaseURL = trimmed
		}
	}
}

// WithUserAgent sets an explicit User-Agent header sent on every request to
// prevent WAF blocks on generic defaults.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimSpace(ua); trimmed != "" {
			c.userAgent = trimmed
		}
	}
}

// WithClock overrides the clock function used as fallback when deriving snapshot dates.
func WithClock(now func() time.Time) Option {
	return func(c *Client) {
		if now != nil {
			c.now = now
		}
	}
}

// New constructs a Client backed by httpClient. It panics if httpClient is nil.
func New(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("transparenciacgu: httpClient must not be nil")
	}
	c := &Client{
		httpClient:       httpClient,
		apiBaseURL:       DefaultAPIBaseURL,
		downloadsBaseURL: DefaultDownloadsBaseURL,
		userAgent:        DefaultUserAgent,
		now:              func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// NewClient is an alias for New provided for consistency with sibling respublica-br packages.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	return New(httpClient, opts...)
}

func (c *Client) baseHeaders(includeAPIKey bool) (map[string]string, error) {
	headers := make(map[string]string, 2)
	if c.userAgent != "" {
		headers["User-Agent"] = c.userAgent
	}
	if includeAPIKey {
		if c.apiKey == "" {
			return nil, ErrMissingAPIKey
		}
		headers[APIKeyHeader] = c.apiKey
	}
	return headers, nil
}

func (c *Client) getAPIJSON(ctx context.Context, rawURL string, cacheDays int, dst any) (bool, coleta.Manifest, error) {
	headers, err := c.baseHeaders(true)
	if err != nil {
		return false, coleta.Manifest{}, err
	}
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: cacheDays,
		Accept:    "application/json",
		Headers:   headers,
	})
	if err != nil {
		return false, coleta.Manifest{}, err
	}
	if resp.Manifest.HTTPStatus == http.StatusNoContent || len(bytes.TrimSpace(resp.Body)) == 0 {
		return true, resp.Manifest, nil
	}
	if looksLikeHTML(resp.Body) {
		return false, resp.Manifest, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
	}
	if dst != nil {
		if err := json.Unmarshal(resp.Body, dst); err != nil {
			return false, resp.Manifest, fmt.Errorf("transparenciacgu: invalid JSON from %s: %w", rawURL, err)
		}
	}
	return false, resp.Manifest, nil
}

type apiPaginationMeta struct {
	NoContent bool
	Manifests []coleta.Manifest
}

func paginateAPI[T any](
	ctx context.Context,
	c *Client,
	path string,
	baseQuery url.Values,
	startPage int,
	maxPages int,
	cacheDays int,
	onPage func(pageURL string, items []T) error,
) (apiPaginationMeta, error) {
	if _, err := c.baseHeaders(true); err != nil {
		return apiPaginationMeta{}, err
	}
	page := startPage
	if page <= 0 {
		page = 1
	}

	var meta apiPaginationMeta
	visited := make(map[string]bool)
	endpoint := c.apiBaseURL + path
	fetchedPages := 0

	for {
		q := cloneValues(baseQuery)
		q.Set("pagina", strconv.Itoa(page))
		pageURL := endpoint + "?" + q.Encode()

		if visited[pageURL] {
			return meta, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL)
		}
		visited[pageURL] = true

		var items []T
		noContent, manifest, err := c.getAPIJSON(ctx, pageURL, cacheDays, &items)
		if err != nil {
			return meta, err
		}
		meta.Manifests = append(meta.Manifests, manifest)

		if noContent || len(items) == 0 {
			if fetchedPages == 0 {
				meta.NoContent = true
			}
			break
		}

		fetchedPages++
		if err := onPage(pageURL, items); err != nil {
			return meta, err
		}

		if maxPages > 0 && fetchedPages >= maxPages {
			break
		}
		page++
	}

	return meta, nil
}

func collectPaginated[T any](
	ctx context.Context,
	c *Client,
	path string,
	q url.Values,
	startPage int,
	maxPages int,
	cacheDays int,
	setSource func(*T, string),
) ([]T, apiPaginationMeta, error) {
	var out []T
	meta, err := paginateAPI(ctx, c, path, q, startPage, maxPages, cacheDays, func(pageURL string, items []T) error {
		for i := range items {
			if setSource != nil {
				setSource(&items[i], pageURL)
			}
			out = append(out, items[i])
		}
		return nil
	})
	return out, meta, err
}

func cloneValues(src url.Values) url.Values {
	dst := make(url.Values, len(src)+1)
	for k, v := range src {
		cp := make([]string, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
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

// normalizeAPIDate parses DD/MM/YYYY, YYYY-MM-DD, or YYYYMMDD and returns DD/MM/YYYY.
func normalizeAPIDate(raw string) (string, error) {
	t, err := parseFlexibleDate(raw)
	if err != nil {
		return "", err
	}
	return t.Format("02/01/2006"), nil
}

func normalizeAPIDateRange(startRaw, endRaw string) (string, string, error) {
	startTrim := strings.TrimSpace(startRaw)
	endTrim := strings.TrimSpace(endRaw)
	if startTrim == "" && endTrim == "" {
		return "", "", nil
	}
	if startTrim == "" || endTrim == "" {
		return "", "", fmt.Errorf("%w: both dataInicial and dataFinal must be provided together", ErrInvalidParams)
	}
	tStart, err := parseFlexibleDate(startTrim)
	if err != nil {
		return "", "", err
	}
	tEnd, err := parseFlexibleDate(endTrim)
	if err != nil {
		return "", "", err
	}
	if tStart.After(tEnd) {
		return "", "", fmt.Errorf("%w: dataInicial %s > dataFinal %s", ErrInvalidParams, tStart.Format("2006-01-02"), tEnd.Format("2006-01-02"))
	}
	return tStart.Format("02/01/2006"), tEnd.Format("02/01/2006"), nil
}

func parseFlexibleDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: empty date", ErrInvalidParams)
	}
	for _, layout := range []string{"02/01/2006", "2006-01-02", "20060102"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: invalid date %q (expected DD/MM/YYYY, YYYY-MM-DD, or YYYYMMDD)", ErrInvalidParams, raw)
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
