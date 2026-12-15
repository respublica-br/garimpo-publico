package queridodiario

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type citiesAPIResponse struct {
	Cities []City `json:"cities"`
}

type cityAPIResponse struct {
	City *City `json:"city"`
}

// Cities fetches municipalities indexed by Querido Diário from GET /cities.
// An optional CitiesQuery may be provided to filter by city_name or coverage levels.
func (c *Client) Cities(ctx context.Context, query ...CitiesQuery) (*CitiesResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if len(query) > 1 {
		return nil, fmt.Errorf("%w: Cities accepts at most one CitiesQuery", ErrInvalidParams)
	}

	var opts CitiesQuery
	if len(query) == 1 {
		opts = query[0]
	}

	q := url.Values{}
	if name := strings.TrimSpace(opts.CityName); name != "" {
		q.Set("city_name", name)
	}
	for _, level := range opts.Levels {
		if trimmed := strings.TrimSpace(level); trimmed != "" {
			q.Add("levels", trimmed)
		}
	}

	rawURL := c.buildURL("/cities", q)
	var payload citiesAPIResponse
	manifest, err := c.getJSON(ctx, rawURL, opts.CacheDays, &payload)
	if err != nil {
		return nil, err
	}

	cities := make([]City, len(payload.Cities))
	for i, city := range payload.Cities {
		city.SourceURL = rawURL
		cities[i] = city
	}

	return &CitiesResult{
		Cities:    cities,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// City fetches metadata for a single municipality by its IBGE territory ID
// from GET /cities/{territory_id}.
func (c *Client) City(ctx context.Context, territoryID string, opts ...coleta.FetchOptions) (*CityResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	id, err := validateTerritoryID(territoryID)
	if err != nil {
		return nil, err
	}

	rawURL := c.baseURL + "/cities/" + url.PathEscape(id)
	fetchOpts := c.effectiveFetchOptions(0, firstFetchOption(opts))

	var raw json.RawMessage
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, fetchOpts, &raw)
	if err != nil {
		return nil, err
	}

	var wrapped cityAPIResponse
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, fmt.Errorf("queridodiario: decode city response: %w", err)
	}

	var city City
	if wrapped.City != nil {
		city = *wrapped.City
	} else {
		if err := json.Unmarshal(raw, &city); err != nil {
			return nil, fmt.Errorf("queridodiario: decode city payload: %w", err)
		}
	}
	city.SourceURL = rawURL

	return &CityResult{
		City:      city,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}
