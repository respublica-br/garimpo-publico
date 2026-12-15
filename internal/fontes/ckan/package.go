package ckan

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

// PackageList fetches all dataset names (identifiers) from CKAN package_list.
func (c *Client) PackageList(ctx context.Context, opts ...coleta.FetchOptions) ([]string, error) {
	var names []string
	_, _, err := c.callAction(ctx, "package_list", nil, firstFetchOption(opts), &names)
	if err != nil {
		return nil, err
	}
	return names, nil
}

// PackageShow fetches full metadata for a dataset by ID or slug name via package_show.
func (c *Client) PackageShow(ctx context.Context, idOrName string, opts ...coleta.FetchOptions) (*Package, error) {
	trimmed := strings.TrimSpace(idOrName)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: package id or name must not be empty", ErrInvalidParams)
	}

	query := url.Values{"id": {trimmed}}
	var pkg Package
	rawURL, manifest, err := c.callAction(ctx, "package_show", query, firstFetchOption(opts), &pkg)
	if err != nil {
		return nil, err
	}
	pkg.SourceURL = rawURL
	pkg.Manifest = manifest
	return &pkg, nil
}

// PackageSearch queries CKAN package_search with optional q, fq, rows, start, and sort parameters.
func (c *Client) PackageSearch(ctx context.Context, params PackageSearchParams) (*PackageSearchResult, error) {
	if params.Rows < 0 {
		return nil, fmt.Errorf("%w: rows must not be negative (%d)", ErrInvalidParams, params.Rows)
	}
	if params.Start < 0 {
		return nil, fmt.Errorf("%w: start must not be negative (%d)", ErrInvalidParams, params.Start)
	}
	if params.FacetLimit < 0 {
		return nil, fmt.Errorf("%w: facet limit must not be negative (%d)", ErrInvalidParams, params.FacetLimit)
	}

	query := url.Values{}
	if params.Q != "" {
		query.Set("q", params.Q)
	}
	if params.FQ != "" {
		query.Set("fq", params.FQ)
	}
	if params.Rows > 0 {
		query.Set("rows", strconv.Itoa(params.Rows))
	}
	if params.Start > 0 {
		query.Set("start", strconv.Itoa(params.Start))
	}
	if params.Sort != "" {
		query.Set("sort", params.Sort)
	}
	if params.IncludePrivate {
		query.Set("include_private", "true")
	}
	if len(params.FacetFields) > 0 {
		encoded, err := json.Marshal(params.FacetFields)
		if err != nil {
			return nil, fmt.Errorf("%w: encode facet fields: %v", ErrInvalidParams, err)
		}
		query.Set("facet.field", string(encoded))
	}
	if params.FacetLimit > 0 {
		query.Set("facet.limit", strconv.Itoa(params.FacetLimit))
	}

	var res PackageSearchResult
	rawURL, manifest, err := c.callAction(ctx, "package_search", query, &params.FetchOptions, &res)
	if err != nil {
		return nil, err
	}

	res.Start = params.Start
	res.SourceURL = rawURL
	res.Manifest = manifest
	res.Manifests = []coleta.Manifest{manifest}
	for i := range res.Results {
		res.Results[i].SourceURL = rawURL
		res.Results[i].Manifest = manifest
	}
	return &res, nil
}

// SearchAllPackages automatically paginates through package_search starting at
// params.Start and collects all matching packages into a single PackageSearchResult.
func (c *Client) SearchAllPackages(ctx context.Context, params PackageSearchParams) (*PackageSearchResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if params.Rows < 0 {
		return nil, fmt.Errorf("%w: rows must not be negative (%d)", ErrInvalidParams, params.Rows)
	}
	if params.Start < 0 {
		return nil, fmt.Errorf("%w: start must not be negative (%d)", ErrInvalidParams, params.Start)
	}
	if params.Rows == 0 {
		params.Rows = c.pageSize
	}

	var combined *PackageSearchResult
	cur := params

	for {
		page, err := c.PackageSearch(ctx, cur)
		if err != nil {
			return nil, err
		}
		if combined == nil {
			combined = &PackageSearchResult{
				Count:        page.Count,
				Sort:         page.Sort,
				Facets:       page.Facets,
				SearchFacets: page.SearchFacets,
				Results:      make([]Package, 0, len(page.Results)),
				Start:        page.Start,
				SourceURL:    page.SourceURL,
				Manifest:     page.Manifest,
				Manifests:    make([]coleta.Manifest, 0, 1),
			}
		}
		combined.Results = append(combined.Results, page.Results...)
		combined.Manifests = append(combined.Manifests, page.Manifest)

		if !page.HasNext() {
			break
		}
		cur = page.NextParams(cur)
	}

	return combined, nil
}

// IterPackages returns an iterator that streams all packages matching params
// across paginated package_search requests.
func (c *Client) IterPackages(ctx context.Context, params PackageSearchParams) iter.Seq2[Package, error] {
	return func(yield func(Package, error) bool) {
		if err := c.ensureReady(); err != nil {
			yield(Package{}, err)
			return
		}
		if params.Rows < 0 {
			yield(Package{}, fmt.Errorf("%w: rows must not be negative (%d)", ErrInvalidParams, params.Rows))
			return
		}
		if params.Start < 0 {
			yield(Package{}, fmt.Errorf("%w: start must not be negative (%d)", ErrInvalidParams, params.Start))
			return
		}
		if params.Rows == 0 {
			params.Rows = c.pageSize
		}

		cur := params
		for {
			page, err := c.PackageSearch(ctx, cur)
			if err != nil {
				yield(Package{}, err)
				return
			}
			for _, pkg := range page.Results {
				if !yield(pkg, nil) {
					return
				}
			}
			if !page.HasNext() {
				return
			}
			cur = page.NextParams(cur)
		}
	}
}
