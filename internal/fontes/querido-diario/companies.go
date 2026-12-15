package queridodiario

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type companyEntitiesAPIResponse struct {
	TotalEntities  int             `json:"total_entities"`
	TotalCompanies int             `json:"total_companies"`
	Total          int             `json:"total"`
	Entities       []CompanyEntity `json:"entities"`
	Companies      []CompanyEntity `json:"companies"`
	Items          []CompanyEntity `json:"items"`
}

func (r companyEntitiesAPIResponse) totalCount() int {
	if r.TotalEntities > 0 {
		return r.TotalEntities
	}
	if r.TotalCompanies > 0 {
		return r.TotalCompanies
	}
	return r.Total
}

func (r companyEntitiesAPIResponse) items() []CompanyEntity {
	if len(r.Entities) > 0 {
		return r.Entities
	}
	if len(r.Companies) > 0 {
		return r.Companies
	}
	return r.Items
}

type companyAPIResponse struct {
	Company *Company `json:"company"`
}

// CompanyEntities queries /companies/entities when supported by the target API
// deployment. If the endpoint returns HTTP 404 or 501, the returned error matches
// ErrEndpointUnavailable.
func (c *Client) CompanyEntities(ctx context.Context, query CompanyEntitiesQuery) (*CompanyEntitiesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if query.Offset < 0 {
		return nil, fmt.Errorf("%w: offset must be >= 0, got %d", ErrInvalidParams, query.Offset)
	}
	if query.Size < 0 {
		return nil, fmt.Errorf("%w: size must be >= 0, got %d", ErrInvalidParams, query.Size)
	}
	if query.MaxPages < 0 {
		return nil, fmt.Errorf("%w: max_pages must be >= 0, got %d", ErrInvalidParams, query.MaxPages)
	}

	territoryIDs, err := validateTerritoryIDs(query.TerritoryIDs)
	if err != nil {
		return nil, err
	}
	pubSince, pubUntil, err := validateDateRange(query.PublishedSince, query.PublishedUntil, "published")
	if err != nil {
		return nil, err
	}

	baseParams := url.Values{}
	if strings.TrimSpace(query.CNPJ) != "" {
		cnpj, err := validateCNPJ(query.CNPJ)
		if err != nil {
			return nil, err
		}
		baseParams.Set("cnpj", cnpj)
	}
	if q := strings.TrimSpace(query.Query); q != "" {
		baseParams.Set("querystring", q)
	}
	for _, id := range territoryIDs {
		baseParams.Add("territory_ids", id)
	}
	if pubSince != "" {
		baseParams.Set("published_since", pubSince)
	}
	if pubUntil != "" {
		baseParams.Set("published_until", pubUntil)
	}

	pageSize := c.effectivePageSize(query.Size)
	var entities []CompanyEntity

	total, sourceURLs, manifests, err := paginateOffset(
		ctx,
		query.Offset,
		pageSize,
		query.MaxPages,
		func(ctx context.Context, offset, size int) (int, []CompanyEntity, string, coleta.Manifest, error) {
			params := cloneURLValues(baseParams)
			params.Set("offset", strconv.Itoa(offset))
			params.Set("size", strconv.Itoa(size))

			pageURL := c.buildURL("/companies/entities", params)
			var payload companyEntitiesAPIResponse
			manifest, reqErr := c.getJSON(ctx, pageURL, query.CacheDays, &payload)
			if reqErr != nil {
				return 0, nil, pageURL, manifest, wrapUnavailable("/companies/entities", reqErr)
			}
			return payload.totalCount(), payload.items(), pageURL, manifest, nil
		},
		func(pageURL string, ent CompanyEntity) error {
			ent.SourceURL = pageURL
			entities = append(entities, ent)
			return nil
		},
	)

	res := &CompanyEntitiesResult{
		TotalEntities: total,
		Entities:      entities,
		SourceURLs:    sourceURLs,
		Manifests:     manifests,
	}
	if err != nil {
		return res, err
	}
	return res, nil
}

// Company queries /companies/{cnpj} when supported by the target API deployment.
// Formatted or raw 14-digit CNPJs are accepted. If the endpoint returns HTTP 404
// or 501, the returned error matches ErrEndpointUnavailable (and coleta.IsNotFound
// for HTTP 404).
func (c *Client) Company(ctx context.Context, cnpj string, opts ...coleta.FetchOptions) (*CompanyResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	digits, err := validateCNPJ(cnpj)
	if err != nil {
		return nil, err
	}

	rawURL := c.baseURL + "/companies/" + url.PathEscape(digits)
	fetchOpts := c.effectiveFetchOptions(0, firstFetchOption(opts))

	var raw json.RawMessage
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, fetchOpts, &raw)
	if err != nil {
		return nil, wrapUnavailable("/companies/{cnpj}", err)
	}

	var wrapped companyAPIResponse
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, fmt.Errorf("queridodiario: decode company response: %w", err)
	}

	var company Company
	if wrapped.Company != nil {
		company = *wrapped.Company
	} else {
		if err := json.Unmarshal(raw, &company); err != nil {
			return nil, fmt.Errorf("queridodiario: decode company payload: %w", err)
		}
	}
	company.SourceURL = rawURL

	return &CompanyResult{
		Company:   company,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func validateCNPJ(raw string) (string, error) {
	digits := sanitizeDigits(raw)
	if len(digits) != 14 {
		return "", fmt.Errorf("%w: cnpj must have 14 digits, got %q", ErrInvalidParams, raw)
	}
	return digits, nil
}

func wrapUnavailable(endpoint string, err error) error {
	var httpErr *coleta.HTTPError
	if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusNotFound || httpErr.StatusCode == http.StatusNotImplemented) {
		return &UnavailableError{
			Endpoint: endpoint,
			Err:      err,
		}
	}
	return err
}
