// Package ckan provides a generic CKAN v3 Action API and resource client built
// on top of github.com/respublica-br/garimpo-publico/internal/fontes/coleta for auditable caching, manifests,
// rate limiting, and retries.
package ckan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultPageSize is the default page size used by automatic pagination helpers
	// when Rows or Limit is not specified.
	DefaultPageSize = 100

	actionBaseSuffix = "/api/3/action"
	apiV3Suffix      = "/api/3"
)

// Option configures a Client during construction via New.
type Option func(*Client)

// WithAPIKey sets the CKAN API token sent in the Authorization header for
// Action API requests and same-host resource downloads.
func WithAPIKey(apiKey string) Option {
	return func(c *Client) {
		c.apiKey = strings.TrimSpace(apiKey)
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every request
// (such as CacheDays, License, Frequency, or custom Headers).
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *Client) {
		c.fetchOptions = cloneFetchOptions(opts)
	}
}

// WithPageSize sets the default page size used by SearchAllPackages,
// IterPackages, DatastoreSearchAll, and IterDatastoreRecords.
func WithPageSize(size int) Option {
	return func(c *Client) {
		if size > 0 {
			c.pageSize = size
		}
	}
}

// Client accesses a CKAN v3 portal through an auditable *coleta.Client.
type Client struct {
	httpClient    *coleta.Client
	actionBaseURL string
	baseOrigin    *url.URL
	apiKey        string
	fetchOptions  coleta.FetchOptions
	pageSize      int
}

// New constructs a CKAN v3 Client backed by coletaClient for baseURL.
// baseURL may be a portal root ("https://dados.gov.br"), an API v3 root
// ("https://dados.gov.br/api/3"), or an action root ("https://dados.gov.br/api/3/action");
// it is normalized to end with "/api/3/action".
func New(coletaClient *coleta.Client, baseURL string, opts ...Option) (*Client, error) {
	if coletaClient == nil {
		return nil, fmt.Errorf("%w: coletaClient must not be nil", ErrInvalidConfig)
	}
	normalized, parsedOrigin, err := normalizeActionBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	c := &Client{
		httpClient:    coletaClient,
		actionBaseURL: normalized,
		baseOrigin:    parsedOrigin,
		pageSize:      DefaultPageSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c, nil
}

// ActionBaseURL returns the normalized CKAN Action API v3 base URL
// (always ending with "/api/3/action").
func (c *Client) ActionBaseURL() string {
	if c == nil {
		return ""
	}
	return c.actionBaseURL
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil || c.actionBaseURL == "" {
		return fmt.Errorf("%w: client is not initialized", ErrInvalidConfig)
	}
	return nil
}

func normalizeActionBaseURL(raw string) (string, *url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil, fmt.Errorf("%w: baseURL must not be empty", ErrInvalidConfig)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", nil, fmt.Errorf("%w: invalid baseURL %q: %v", ErrInvalidConfig, raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", nil, fmt.Errorf("%w: baseURL %q must include http/https scheme and host", ErrInvalidConfig, raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", nil, fmt.Errorf("%w: baseURL %q must not contain query or fragment", ErrInvalidConfig, raw)
	}

	p := strings.TrimRight(u.Path, "/")
	switch {
	case strings.HasSuffix(p, actionBaseSuffix):
		// Already normalized.
	case strings.HasSuffix(p, apiV3Suffix):
		p += "/action"
	default:
		p += actionBaseSuffix
	}
	u.Path = p
	u.RawPath = ""

	origin := &url.URL{
		Scheme: strings.ToLower(u.Scheme),
		Host:   strings.ToLower(u.Host),
	}
	return u.String(), origin, nil
}

func (c *Client) actionURL(action string, query url.Values) string {
	endpoint := c.actionBaseURL + "/" + action
	if len(query) == 0 {
		return endpoint
	}
	return endpoint + "?" + query.Encode()
}

func mergeFetchOptions(dst *coleta.FetchOptions, src coleta.FetchOptions) {
	if src.CacheDays != 0 {
		dst.CacheDays = src.CacheDays
	}
	if src.Accept != "" {
		dst.Accept = src.Accept
	}
	if src.License != "" {
		dst.License = src.License
	}
	if src.Frequency != "" {
		dst.Frequency = src.Frequency
	}
	if len(src.Headers) > 0 {
		if dst.Headers == nil {
			dst.Headers = make(map[string]string, len(src.Headers))
		}
		maps.Copy(dst.Headers, src.Headers)
	}
}

func (c *Client) effectiveFetchOptions(override *coleta.FetchOptions, includeAuth bool) coleta.FetchOptions {
	merged := cloneFetchOptions(c.fetchOptions)
	if override != nil {
		mergeFetchOptions(&merged, *override)
	}

	if includeAuth && c.apiKey != "" {
		if merged.Headers == nil {
			merged.Headers = make(map[string]string, 1)
		}
		if _, exists := merged.Headers["Authorization"]; !exists {
			merged.Headers["Authorization"] = c.apiKey
		}
	}
	return merged
}

func cloneFetchOptions(opts coleta.FetchOptions) coleta.FetchOptions {
	cloned := opts
	if opts.Headers != nil {
		cloned.Headers = maps.Clone(opts.Headers)
	}
	return cloned
}

func firstFetchOption(opts []coleta.FetchOptions) *coleta.FetchOptions {
	if len(opts) == 0 {
		return nil
	}
	var acc coleta.FetchOptions
	for _, o := range opts {
		mergeFetchOptions(&acc, o)
	}
	return &acc
}

func (c *Client) callAction(ctx context.Context, action string, query url.Values, override *coleta.FetchOptions, dst any) (string, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return "", coleta.Manifest{}, err
	}

	rawURL := c.actionURL(action, query)
	opts := c.effectiveFetchOptions(override, true)

	var env rawEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &env)
	if err != nil {
		var httpErr *coleta.HTTPError
		if errors.As(err, &httpErr) && len(httpErr.Body) > 0 {
			var errEnv rawEnvelope
			if json.Unmarshal(httpErr.Body, &errEnv) == nil && errEnv.Success != nil && !*errEnv.Success {
				return rawURL, manifest, buildAPIError(action, rawURL, httpErr.StatusCode, errEnv.Help, errEnv.Error, err)
			}
		}
		return rawURL, manifest, err
	}

	if env.Success == nil || !*env.Success {
		return rawURL, manifest, buildAPIError(action, rawURL, manifest.HTTPStatus, env.Help, env.Error, nil)
	}

	if dst != nil {
		if err := json.Unmarshal(env.Result, dst); err != nil {
			return rawURL, manifest, fmt.Errorf("ckan: decode %s result from %s: %w", action, rawURL, err)
		}
	}
	return rawURL, manifest, nil
}
