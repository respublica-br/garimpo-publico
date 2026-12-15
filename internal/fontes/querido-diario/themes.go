package queridodiario

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type themesAPIResponse struct {
	Themes []string `json:"themes"`
}

type themedExcerptsAPIResponse struct {
	TotalExcerpts       int             `json:"total_excerpts"`
	TotalThemedExcerpts int             `json:"total_themed_excerpts"`
	Excerpts            []ThemedExcerpt `json:"excerpts"`
	ThemedExcerpts      []ThemedExcerpt `json:"themed_excerpts"`
}

func (r themedExcerptsAPIResponse) totalCount() int {
	if r.TotalExcerpts > 0 {
		return r.TotalExcerpts
	}
	return r.TotalThemedExcerpts
}

func (r themedExcerptsAPIResponse) items() []ThemedExcerpt {
	if len(r.Excerpts) > 0 {
		return r.Excerpts
	}
	return r.ThemedExcerpts
}

// Themes fetches the available thematic categories from GET /themes.
func (c *Client) Themes(ctx context.Context, opts ...coleta.FetchOptions) (*ThemesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	rawURL := c.baseURL + "/themes"
	fetchOpts := c.effectiveFetchOptions(0, firstFetchOption(opts))

	var raw json.RawMessage
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, fetchOpts, &raw)
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(string(raw))
	var themes []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &themes); err != nil {
			return nil, fmt.Errorf("queridodiario: decode themes array: %w", err)
		}
	} else {
		var wrapped themesAPIResponse
		if err := json.Unmarshal(raw, &wrapped); err != nil {
			return nil, fmt.Errorf("queridodiario: decode themes response: %w", err)
		}
		themes = wrapped.Themes
	}

	return &ThemesResult{
		Themes:    themes,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func (q ThemedExcerptsQuery) commonFields() commonSearchFields {
	return commonSearchFields{
		TerritoryIDs:     q.TerritoryIDs,
		PublishedSince:   q.PublishedSince,
		PublishedUntil:   q.PublishedUntil,
		ScrapedSince:     q.ScrapedSince,
		ScrapedUntil:     q.ScrapedUntil,
		QueryString:      q.QueryString,
		ExcerptSize:      q.ExcerptSize,
		NumberOfExcerpts: q.NumberOfExcerpts,
		PreTags:          q.PreTags,
		PostTags:         q.PostTags,
		SortBy:           q.SortBy,
		Offset:           q.Offset,
		Size:             q.Size,
		MaxPages:         q.MaxPages,
	}
}

func (c *Client) buildThemedExcerptsParams(query ThemedExcerptsQuery) (url.Values, int, error) {
	params, pageSize, err := c.buildSearchQueryValues(query.commonFields())
	if err != nil {
		return nil, 0, err
	}
	if theme := strings.TrimSpace(query.Theme); theme != "" {
		params.Set("themes", theme)
	}
	for _, sub := range query.Subthemes {
		if trimmed := strings.TrimSpace(sub); trimmed != "" {
			params.Add("subthemes", trimmed)
		}
	}
	for _, ent := range query.Entities {
		if trimmed := strings.TrimSpace(ent); trimmed != "" {
			params.Add("entities", trimmed)
		}
	}
	return params, pageSize, nil
}

func (c *Client) themedExcerptsFetcher(baseParams url.Values, cacheDays int) offsetPageFetcher[ThemedExcerpt] {
	return func(ctx context.Context, offset, size int) (int, []ThemedExcerpt, string, coleta.Manifest, error) {
		params := cloneURLValues(baseParams)
		params.Set("offset", strconv.Itoa(offset))
		params.Set("size", strconv.Itoa(size))

		pageURL := c.buildURL("/themed_excerpts", params)
		var payload themedExcerptsAPIResponse
		manifest, err := c.getJSON(ctx, pageURL, cacheDays, &payload)
		if err != nil {
			return 0, nil, pageURL, manifest, err
		}
		return payload.totalCount(), payload.items(), pageURL, manifest, nil
	}
}

// ThemedExcerpts queries /themed_excerpts with automatic offset pagination
// starting at query.Offset until all matching excerpts are retrieved or query.MaxPages is reached.
func (c *Client) ThemedExcerpts(ctx context.Context, query ThemedExcerptsQuery) (*ThemedExcerptsResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	baseParams, pageSize, err := c.buildThemedExcerptsParams(query)
	if err != nil {
		return nil, err
	}

	var items []ThemedExcerpt
	total, sourceURLs, manifests, err := paginateOffset(
		ctx,
		query.Offset,
		pageSize,
		query.MaxPages,
		c.themedExcerptsFetcher(baseParams, query.CacheDays),
		func(pageURL string, ex ThemedExcerpt) error {
			ex.SourceURL = pageURL
			items = append(items, ex)
			return nil
		},
	)

	res := &ThemedExcerptsResult{
		TotalExcerpts: total,
		Excerpts:      items,
		SourceURLs:    sourceURLs,
		Manifests:     manifests,
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

// ThemedExcerptsPage fetches a single page from /themed_excerpts at query.Offset with query.Size.
func (c *Client) ThemedExcerptsPage(ctx context.Context, query ThemedExcerptsQuery) (*ThemedExcerptsResult, error) {
	query.MaxPages = 1
	return c.ThemedExcerpts(ctx, query)
}

// IterThemedExcerpts lazily streams matching themed excerpts across /themed_excerpts pages.
func (c *Client) IterThemedExcerpts(ctx context.Context, query ThemedExcerptsQuery) iter.Seq2[ThemedExcerpt, error] {
	if err := c.ensureReady(); err != nil {
		return singleErrorIter[ThemedExcerpt](err)
	}

	baseParams, pageSize, err := c.buildThemedExcerptsParams(query)
	if err != nil {
		return singleErrorIter[ThemedExcerpt](err)
	}

	return iterOffset(
		ctx,
		query.Offset,
		pageSize,
		query.MaxPages,
		c.themedExcerptsFetcher(baseParams, query.CacheDays),
		func(pageURL string, ex ThemedExcerpt) ThemedExcerpt {
			ex.SourceURL = pageURL
			return ex
		},
	)
}
