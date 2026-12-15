package ckan

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// OrganizationList fetches publisher organizations via organization_list?all_fields=true.
// If a portal returns organization slugs ([]string) instead of objects, each slug is
// returned as an Organization with Name populated.
func (c *Client) OrganizationList(ctx context.Context, opts ...coleta.FetchOptions) ([]Organization, error) {
	query := url.Values{"all_fields": {"true"}}
	var raw json.RawMessage
	rawURL, manifest, err := c.callAction(ctx, "organization_list", query, firstFetchOption(opts), &raw)
	if err != nil {
		return nil, err
	}

	var orgs []Organization
	if err := json.Unmarshal(raw, &orgs); err == nil {
		for i := range orgs {
			orgs[i].SourceURL = rawURL
			orgs[i].Manifest = manifest
		}
		return orgs, nil
	}

	var slugs []string
	if err := json.Unmarshal(raw, &slugs); err == nil {
		orgs = make([]Organization, len(slugs))
		for i, slug := range slugs {
			orgs[i] = Organization{
				Name:      slug,
				SourceURL: rawURL,
				Manifest:  manifest,
			}
		}
		return orgs, nil
	}

	return nil, fmt.Errorf("ckan: decode organization_list result from %s: unexpected JSON shape", rawURL)
}

// OrganizationShow fetches details for an organization by ID or slug name via organization_show.
func (c *Client) OrganizationShow(ctx context.Context, idOrName string, opts ...coleta.FetchOptions) (*Organization, error) {
	trimmed := strings.TrimSpace(idOrName)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: organization id or name must not be empty", ErrInvalidParams)
	}

	query := url.Values{"id": {trimmed}}
	var org Organization
	rawURL, manifest, err := c.callAction(ctx, "organization_show", query, firstFetchOption(opts), &org)
	if err != nil {
		return nil, err
	}
	org.SourceURL = rawURL
	org.Manifest = manifest
	return &org, nil
}
