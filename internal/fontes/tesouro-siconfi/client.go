// Package siconfi provides a Go client for the Brazilian National Treasury
// SICONFI Open Data REST API (apidatalake.tesouro.gov.br/ords/siconfi/tt)
// backed by an auditable *coleta.Client.
package siconfi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the default base URL for the SICONFI ORDS REST API.
	DefaultBaseURL = "https://apidatalake.tesouro.gov.br/ords/siconfi/tt"
)

var (
	// ErrInvalidParams indicates missing or invalid query parameters.
	ErrInvalidParams = errors.New("siconfi: invalid parameters")

	// ErrPaginationStalled indicates the API reported hasMore=true with an empty page.
	ErrPaginationStalled = errors.New("siconfi: pagination stalled on empty page")

	// ErrPaginationCycle indicates a repeated offset or URL during pagination.
	ErrPaginationCycle = errors.New("siconfi: pagination cycle detected")
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the SICONFI API base URL (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithMaxPages sets a default safety cap on paginated pages per query (0 = unlimited).
func WithMaxPages(maxPages int) Option {
	return func(c *Client) {
		if maxPages >= 0 {
			c.maxPages = maxPages
		}
	}
}

// Client consumes the SICONFI ORDS REST API over an auditable *coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
	maxPages   int
}

// NewClient constructs a SICONFI Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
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

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return errors.New("siconfi: client requires a non-nil *coleta.Client")
	}
	return nil
}

type ordsLink struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

type ordsEnvelope[T any] struct {
	Items   []T        `json:"items"`
	HasMore bool       `json:"hasMore"`
	Limit   int        `json:"limit"`
	Offset  int        `json:"offset"`
	Count   int        `json:"count"`
	Links   []ordsLink `json:"links"`
}

func paginate[T any](
	ctx context.Context,
	c *Client,
	endpointPath string,
	baseQuery url.Values,
	startOffset int,
	maxPages int,
	cacheDays int,
	onItem func(item *T, pageURL string),
) ([]T, []coleta.Manifest, bool, error) {
	if startOffset < 0 {
		return nil, nil, false, fmt.Errorf("%w: offset must be >= 0", ErrInvalidParams)
	}
	if maxPages <= 0 {
		maxPages = c.maxPages
	}

	offset := startOffset
	visited := make(map[int]bool)
	var allItems []T
	var manifests []coleta.Manifest
	pagesFetched := 0

	for {
		if visited[offset] {
			return allItems, manifests, false, fmt.Errorf("%w: offset %d", ErrPaginationCycle, offset)
		}
		visited[offset] = true

		q := cloneValues(baseQuery)
		q.Set("offset", strconv.Itoa(offset))

		pageURL := fmt.Sprintf("%s%s?%s", c.baseURL, endpointPath, q.Encode())
		var env ordsEnvelope[T]
		manifest, err := c.httpClient.GetJSON(ctx, pageURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
		if err != nil {
			return allItems, manifests, false, err
		}

		manifests = append(manifests, manifest)
		pagesFetched++

		for i := range env.Items {
			if onItem != nil {
				onItem(&env.Items[i], pageURL)
			}
			allItems = append(allItems, env.Items[i])
		}

		if !env.HasMore {
			return allItems, manifests, false, nil
		}
		if maxPages > 0 && pagesFetched >= maxPages {
			return allItems, manifests, true, nil
		}
		if len(env.Items) == 0 {
			return allItems, manifests, true, fmt.Errorf("%w: %s", ErrPaginationStalled, pageURL)
		}

		offset += len(env.Items)
	}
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

func normalizeIDEnte(id string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if !isASCIIDigits(trimmed) {
		return "", fmt.Errorf("%w: id_ente must be numeric IBGE code, got %q", ErrInvalidParams, id)
	}
	return trimmed, nil
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
}
