// Package queridodiario provides a Go client for the Querido Diário
// (Open Knowledge Brasil) public API, built on top of github.com/respublica-br/garimpo-publico/internal/fontes/coleta
// for auditable local caching, conditional revalidation, rate limiting, and manifests.
package queridodiario

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"net/url"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the public Querido Diário API base URL.
	DefaultBaseURL = "https://api.queridodiario.ok.org.br"

	// DefaultPageSize is the default page size used during automatic pagination
	// when a query does not specify Size.
	DefaultPageSize = 100

	// DefaultRecommendedRPM is the community courtesy rate limit (60 req/min)
	// recommended when configuring the underlying *coleta.Client.
	DefaultRecommendedRPM = 60
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the Querido Diário API base URL (useful for tests or mirrors).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithPageSize sets the default page size for paginated endpoints when Query.Size <= 0.
func WithPageSize(size int) Option {
	return func(c *Client) {
		if size > 0 {
			c.pageSize = size
		}
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every request
// (such as CacheDays, License, Frequency, or custom Headers).
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *Client) {
		c.fetchOptions = cloneFetchOptions(opts)
	}
}

// Client accesses the Querido Diário public API through an auditable *coleta.Client.
type Client struct {
	httpClient   *coleta.Client
	baseURL      string
	pageSize     int
	fetchOptions coleta.FetchOptions
}

// NewClient constructs a Querido Diário Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient: httpClient,
		baseURL:    DefaultBaseURL,
		pageSize:   DefaultPageSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// BaseURL returns the configured API base URL without a trailing slash.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return fmt.Errorf("%w: client requires a non-nil *coleta.Client", ErrInvalidConfig)
	}
	if strings.TrimSpace(c.baseURL) == "" {
		return fmt.Errorf("%w: base URL must not be empty", ErrInvalidConfig)
	}
	return nil
}

func (c *Client) effectivePageSize(requested int) int {
	if requested > 0 {
		return requested
	}
	if c.pageSize > 0 {
		return c.pageSize
	}
	return DefaultPageSize
}

func (c *Client) buildURL(path string, query url.Values) string {
	endpoint := c.baseURL + path
	if len(query) == 0 {
		return endpoint
	}
	return endpoint + "?" + query.Encode()
}

func (c *Client) effectiveFetchOptions(cacheDays int, extra ...coleta.FetchOptions) coleta.FetchOptions {
	out := cloneFetchOptions(c.fetchOptions)
	for _, opt := range extra {
		if opt.CacheDays > 0 {
			out.CacheDays = opt.CacheDays
		}
		if opt.Accept != "" {
			out.Accept = opt.Accept
		}
		if opt.License != "" {
			out.License = opt.License
		}
		if opt.Frequency != "" {
			out.Frequency = opt.Frequency
		}
		if len(opt.Headers) > 0 {
			if out.Headers == nil {
				out.Headers = make(map[string]string, len(opt.Headers))
			}
			maps.Copy(out.Headers, opt.Headers)
		}
	}
	if cacheDays > 0 {
		out.CacheDays = cacheDays
	}
	return out
}

func (c *Client) getJSON(ctx context.Context, rawURL string, cacheDays int, dst any) (coleta.Manifest, error) {
	opts := c.effectiveFetchOptions(cacheDays)
	return c.httpClient.GetJSON(ctx, rawURL, opts, dst)
}

func cloneFetchOptions(src coleta.FetchOptions) coleta.FetchOptions {
	out := src
	if len(src.Headers) > 0 {
		out.Headers = maps.Clone(src.Headers)
	}
	return out
}

func firstFetchOption(opts []coleta.FetchOptions) coleta.FetchOptions {
	if len(opts) == 0 {
		return coleta.FetchOptions{}
	}
	return opts[0]
}

func validateTerritoryIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id, err := validateTerritoryID(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func validateTerritoryID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: territory_id must not be empty", ErrInvalidParams)
	}
	if !isAllDigits(trimmed) {
		return "", fmt.Errorf("%w: territory_id %q must contain only digits", ErrInvalidParams, raw)
	}
	return trimmed, nil
}

func validateDateRange(sinceRaw, untilRaw, fieldPrefix string) (string, string, error) {
	var sinceTime, untilTime time.Time
	var hasSince, hasUntil bool
	since := strings.TrimSpace(sinceRaw)
	until := strings.TrimSpace(untilRaw)

	if since != "" {
		t, err := time.Parse("2006-01-02", since)
		if err != nil {
			return "", "", fmt.Errorf("%w: %s_since must be YYYY-MM-DD, got %q", ErrInvalidParams, fieldPrefix, sinceRaw)
		}
		sinceTime = t
		hasSince = true
	}
	if until != "" {
		t, err := time.Parse("2006-01-02", until)
		if err != nil {
			return "", "", fmt.Errorf("%w: %s_until must be YYYY-MM-DD, got %q", ErrInvalidParams, fieldPrefix, untilRaw)
		}
		untilTime = t
		hasUntil = true
	}
	if hasSince && hasUntil && sinceTime.After(untilTime) {
		return "", "", fmt.Errorf("%w: %s_since (%s) must not be after %s_until (%s)", ErrInvalidParams, fieldPrefix, since, fieldPrefix, until)
	}
	return since, until, nil
}

func validateDateTimeRange(sinceRaw, untilRaw, fieldPrefix string) (string, string, error) {
	var sinceTime, untilTime time.Time
	var hasSince, hasUntil bool
	since := strings.TrimSpace(sinceRaw)
	until := strings.TrimSpace(untilRaw)

	if since != "" {
		t, err := parseFlexibleDateTime(since)
		if err != nil {
			return "", "", fmt.Errorf("%w: %s_since must be YYYY-MM-DD or RFC3339, got %q", ErrInvalidParams, fieldPrefix, sinceRaw)
		}
		sinceTime = t
		hasSince = true
	}
	if until != "" {
		t, err := parseFlexibleDateTime(until)
		if err != nil {
			return "", "", fmt.Errorf("%w: %s_until must be YYYY-MM-DD or RFC3339, got %q", ErrInvalidParams, fieldPrefix, untilRaw)
		}
		untilTime = t
		hasUntil = true
	}
	if hasSince && hasUntil && sinceTime.After(untilTime) {
		return "", "", fmt.Errorf("%w: %s_since (%s) must not be after %s_until (%s)", ErrInvalidParams, fieldPrefix, since, fieldPrefix, until)
	}
	return since, until, nil
}

func parseFlexibleDateTime(val string) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, val); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid datetime %q", val)
}

func validateSortOrder(order SortOrder) (SortOrder, error) {
	trimmed := SortOrder(strings.TrimSpace(string(order)))
	if trimmed == "" {
		return "", nil
	}
	switch trimmed {
	case SortByRelevance, SortByDescendingDate, SortByAscendingDate:
		return trimmed, nil
	default:
		return "", fmt.Errorf("%w: invalid sort_by %q", ErrInvalidParams, order)
	}
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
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

func validateHTTPURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: URL must not be empty", ErrInvalidParams)
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: invalid HTTP(S) URL %q", ErrInvalidParams, raw)
	}
	return trimmed, nil
}

type offsetPageFetcher[T any] func(ctx context.Context, offset, size int) (total int, items []T, pageURL string, manifest coleta.Manifest, err error)

func paginateOffset[T any](
	ctx context.Context,
	startOffset int,
	pageSize int,
	maxPages int,
	fetchPage offsetPageFetcher[T],
	onItem func(pageURL string, item T) error,
) (total int, sourceURLs []string, manifests []coleta.Manifest, err error) {
	visited := make(map[string]bool)
	offset := startOffset
	pages := 0

	for {
		if err := ctx.Err(); err != nil {
			return total, sourceURLs, manifests, err
		}

		pageTotal, items, pageURL, manifest, err := fetchPage(ctx, offset, pageSize)
		if err != nil {
			return total, sourceURLs, manifests, err
		}
		if visited[pageURL] {
			return total, sourceURLs, manifests, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL)
		}
		visited[pageURL] = true

		sourceURLs = append(sourceURLs, pageURL)
		manifests = append(manifests, manifest)
		if pageTotal > total {
			total = pageTotal
		}

		for _, item := range items {
			if onItem != nil {
				if err := onItem(pageURL, item); err != nil {
					return total, sourceURLs, manifests, err
				}
			}
		}

		pages++
		if shouldStopOffsetPagination(len(items), pageSize, offset, pageTotal, pages, maxPages) {
			break
		}
		offset += len(items)
	}

	return total, sourceURLs, manifests, nil
}

func iterOffset[T any](
	ctx context.Context,
	startOffset int,
	pageSize int,
	maxPages int,
	fetchPage offsetPageFetcher[T],
	withSource func(pageURL string, item T) T,
) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		visited := make(map[string]bool)
		offset := startOffset
		pages := 0

		for {
			if err := ctx.Err(); err != nil {
				yield(zero, err)
				return
			}

			pageTotal, items, pageURL, _, err := fetchPage(ctx, offset, pageSize)
			if err != nil {
				yield(zero, err)
				return
			}
			if visited[pageURL] {
				yield(zero, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL))
				return
			}
			visited[pageURL] = true

			for _, item := range items {
				if withSource != nil {
					item = withSource(pageURL, item)
				}
				if !yield(item, nil) {
					return
				}
			}

			pages++
			if shouldStopOffsetPagination(len(items), pageSize, offset, pageTotal, pages, maxPages) {
				return
			}
			offset += len(items)
		}
	}
}

func shouldStopOffsetPagination(itemCount, pageSize, offset, pageTotal, pages, maxPages int) bool {
	if itemCount == 0 {
		return true
	}
	if maxPages > 0 && pages >= maxPages {
		return true
	}
	nextOffset := offset + itemCount
	if pageTotal > 0 && nextOffset >= pageTotal {
		return true
	}
	return itemCount < pageSize
}
