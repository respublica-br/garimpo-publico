package ckan

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Envelope is the standard CKAN v3 Action API response wrapper.
type Envelope[T any] struct {
	Help    string          `json:"help"`
	Success bool            `json:"success"`
	Result  T               `json:"result"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rawEnvelope struct {
	Help    string          `json:"help"`
	Success *bool           `json:"success"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error,omitempty"`
}

// Package represents a CKAN dataset (package) returned by package_search or package_show.
type Package struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Title            string          `json:"title"`
	Notes            string          `json:"notes,omitempty"`
	URL              string          `json:"url,omitempty"`
	Author           string          `json:"author,omitempty"`
	AuthorEmail      string          `json:"author_email,omitempty"`
	Maintainer       string          `json:"maintainer,omitempty"`
	MaintainerEmail  string          `json:"maintainer_email,omitempty"`
	LicenseID        string          `json:"license_id,omitempty"`
	LicenseTitle     string          `json:"license_title,omitempty"`
	LicenseURL       string          `json:"license_url,omitempty"`
	State            string          `json:"state,omitempty"`
	Type             string          `json:"type,omitempty"`
	Private          bool            `json:"private,omitempty"`
	NumResources     int             `json:"num_resources,omitempty"`
	NumTags          int             `json:"num_tags,omitempty"`
	MetadataCreated  string          `json:"metadata_created,omitempty"`
	MetadataModified string          `json:"metadata_modified,omitempty"`
	OwnerOrg         string          `json:"owner_org,omitempty"`
	Organization     *Organization   `json:"organization,omitempty"`
	Resources        []Resource      `json:"resources,omitempty"`
	Tags             []Tag           `json:"tags,omitempty"`
	Extras           []Extra         `json:"extras,omitempty"`
	Groups           []Group         `json:"groups,omitempty"`
	SourceURL        string          `json:"-"`
	Manifest         coleta.Manifest `json:"-"`
}

// Resource represents a downloadable file or DataStore table inside a CKAN Package.
type Resource struct {
	ID               string          `json:"id"`
	PackageID        string          `json:"package_id,omitempty"`
	Name             string          `json:"name,omitempty"`
	Description      string          `json:"description,omitempty"`
	Format           string          `json:"format,omitempty"`
	Mimetype         string          `json:"mimetype,omitempty"`
	MimetypeInner    string          `json:"mimetype_inner,omitempty"`
	URL              string          `json:"url"`
	URLType          string          `json:"url_type,omitempty"`
	ResourceType     string          `json:"resource_type,omitempty"`
	Size             *int64          `json:"size,omitempty"`
	Hash             string          `json:"hash,omitempty"`
	Created          string          `json:"created,omitempty"`
	LastModified     string          `json:"last_modified,omitempty"`
	MetadataModified string          `json:"metadata_modified,omitempty"`
	CacheURL         string          `json:"cache_url,omitempty"`
	CacheLastUpdated string          `json:"cache_last_updated,omitempty"`
	DatastoreActive  bool            `json:"datastore_active,omitempty"`
	Position         int             `json:"position,omitempty"`
	State            string          `json:"state,omitempty"`
	SourceURL        string          `json:"-"`
	Manifest         coleta.Manifest `json:"-"`
}

// UnmarshalJSON decodes a CKAN resource while tolerating portals that encode
// size as a numeric string or empty string instead of an integer or null.
func (r *Resource) UnmarshalJSON(data []byte) error {
	type resourceAlias Resource
	var aux struct {
		resourceAlias
		RawSize json.RawMessage `json:"size,omitempty"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*r = Resource(aux.resourceAlias)
	size, err := parseNullableInt64(aux.RawSize)
	if err != nil {
		return fmt.Errorf("ckan: resource size: %w", err)
	}
	r.Size = size
	return nil
}

func parseNullableInt64(raw json.RawMessage) (*int64, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return &n, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		parsed, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, err
		}
		return &parsed, nil
	}
	return nil, fmt.Errorf("unexpected JSON value %s", trimmed)
}

// Organization represents a CKAN publisher organization.
type Organization struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Title          string          `json:"title,omitempty"`
	Description    string          `json:"description,omitempty"`
	ImageURL       string          `json:"image_url,omitempty"`
	Created        string          `json:"created,omitempty"`
	State          string          `json:"state,omitempty"`
	Type           string          `json:"type,omitempty"`
	IsOrganization bool            `json:"is_organization,omitempty"`
	ApprovalStatus string          `json:"approval_status,omitempty"`
	PackageCount   int             `json:"package_count,omitempty"`
	Packages       []Package       `json:"packages,omitempty"`
	Extras         []Extra         `json:"extras,omitempty"`
	SourceURL      string          `json:"-"`
	Manifest       coleta.Manifest `json:"-"`
}

// Tag represents a CKAN dataset tag.
type Tag struct {
	ID           string `json:"id,omitempty"`
	Name         string `json:"name"`
	DisplayName  string `json:"display_name,omitempty"`
	State        string `json:"state,omitempty"`
	VocabularyID string `json:"vocabulary_id,omitempty"`
}

// Extra represents a custom key/value metadata entry on a CKAN package or organization.
type Extra struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// UnmarshalJSON decodes a CKAN extra entry while tolerating non-string scalar values.
func (e *Extra) UnmarshalJSON(data []byte) error {
	var aux struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	e.Key = aux.Key
	trimmed := strings.TrimSpace(string(aux.Value))
	if trimmed == "" || trimmed == "null" {
		e.Value = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(aux.Value, &s); err == nil {
		e.Value = s
		return nil
	}
	e.Value = trimmed
	return nil
}

// Group represents a CKAN thematic group attached to a package.
type Group struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

// PackageSearchParams configures a call to CKAN package_search.
type PackageSearchParams struct {
	Q              string
	FQ             string
	Rows           int
	Start          int
	Sort           string
	IncludePrivate bool
	FacetFields    []string
	FacetLimit     int
	FetchOptions   coleta.FetchOptions
}

// PackageSearchResult holds the response from package_search (or aggregated pages
// from SearchAllPackages) along with coleta provenance metadata.
type PackageSearchResult struct {
	Count        int                       `json:"count"`
	Sort         string                    `json:"sort,omitempty"`
	Facets       map[string]map[string]int `json:"facets,omitempty"`
	SearchFacets map[string]any            `json:"search_facets,omitempty"`
	Results      []Package                 `json:"results"`
	Start        int                       `json:"-"`
	SourceURL    string                    `json:"-"`
	Manifest     coleta.Manifest           `json:"-"`
	Manifests    []coleta.Manifest         `json:"-"`
}

// HasNext reports whether another page of results is available after this page.
func (r *PackageSearchResult) HasNext() bool {
	if r == nil || len(r.Results) == 0 || r.Count <= 0 {
		return false
	}
	return r.Start+len(r.Results) < r.Count
}

// NextParams returns a copy of prev positioned at the next start offset.
func (r *PackageSearchResult) NextParams(prev PackageSearchParams) PackageSearchParams {
	next := prev
	if r != nil {
		next.Start = r.Start + len(r.Results)
	}
	return next
}

// DatastoreSearchParams configures a call to CKAN datastore_search.
type DatastoreSearchParams struct {
	ResourceID   string
	Q            string
	Filters      map[string]any
	Limit        int
	Offset       int
	Fields       []string
	Sort         string
	Distinct     bool
	FetchOptions coleta.FetchOptions
}

// DatastoreField describes a column returned by CKAN datastore_search.
type DatastoreField struct {
	ID   string         `json:"id"`
	Type string         `json:"type"`
	Info map[string]any `json:"info,omitempty"`
}

// DatastoreLinks holds pagination links returned by CKAN datastore_search.
type DatastoreLinks struct {
	Start string `json:"start,omitempty"`
	Next  string `json:"next,omitempty"`
	Prev  string `json:"prev,omitempty"`
}

// DatastoreSearchResult holds the response from datastore_search (or aggregated
// pages from DatastoreSearchAll) along with coleta provenance metadata.
type DatastoreSearchResult struct {
	ResourceID   string            `json:"resource_id"`
	Fields       []DatastoreField  `json:"fields"`
	Records      []map[string]any  `json:"records"`
	Total        int               `json:"total"`
	Limit        int               `json:"limit"`
	Offset       int               `json:"offset"`
	IncludeTotal bool              `json:"include_total,omitempty"`
	Links        *DatastoreLinks   `json:"_links,omitempty"`
	SourceURL    string            `json:"-"`
	Manifest     coleta.Manifest   `json:"-"`
	Manifests    []coleta.Manifest `json:"-"`
}

// HasNext reports whether additional records remain beyond this page.
func (r *DatastoreSearchResult) HasNext() bool {
	if r == nil || len(r.Records) == 0 {
		return false
	}
	if r.Total > 0 {
		return r.Offset+len(r.Records) < r.Total
	}
	if r.Limit > 0 && len(r.Records) < r.Limit {
		return false
	}
	return r.Links != nil && strings.TrimSpace(r.Links.Next) != ""
}

// NextParams returns a copy of prev positioned at the next offset.
func (r *DatastoreSearchResult) NextParams(prev DatastoreSearchParams) DatastoreSearchParams {
	next := prev
	if r != nil {
		next.Offset = r.Offset + len(r.Records)
	}
	return next
}
