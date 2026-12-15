package transparenciaestadual

import (
	"context"
	"fmt"
	"iter"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ListDatasets returns all dataset identifiers (slugs) exposed by the portal's
// CKAN package_list action.
func (c *Client) ListDatasets(ctx context.Context, opts ...coleta.FetchOptions) ([]string, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	return c.ckan.PackageList(ctx, opts...)
}

// SearchDatasets queries a single page of CKAN packages on the state portal.
func (c *Client) SearchDatasets(ctx context.Context, params SearchParams) (*SearchResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	ckanParams, err := buildCKANSearchParams(params)
	if err != nil {
		return nil, err
	}

	res, err := c.ckan.PackageSearch(ctx, ckanParams)
	if err != nil {
		return nil, err
	}
	return c.toSearchResult(res), nil
}

// SearchAllDatasets automatically paginates through all matching CKAN packages.
func (c *Client) SearchAllDatasets(ctx context.Context, params SearchParams) (*SearchResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	ckanParams, err := buildCKANSearchParams(params)
	if err != nil {
		return nil, err
	}

	res, err := c.ckan.SearchAllPackages(ctx, ckanParams)
	if err != nil {
		return nil, err
	}
	return c.toSearchResult(res), nil
}

// IterDatasets returns a streaming iterator across paginated CKAN package search results.
func (c *Client) IterDatasets(ctx context.Context, params SearchParams) iter.Seq2[ckan.Package, error] {
	return func(yield func(ckan.Package, error) bool) {
		if err := c.ensureReady(); err != nil {
			yield(ckan.Package{}, err)
			return
		}
		ckanParams, err := buildCKANSearchParams(params)
		if err != nil {
			yield(ckan.Package{}, err)
			return
		}
		for pkg, err := range c.ckan.IterPackages(ctx, ckanParams) {
			if !yield(pkg, err) {
				return
			}
			if err != nil {
				return
			}
		}
	}
}

// SearchDespesas searches all CKAN datasets related to state expenditures
// (optionally narrowed to a specific year when year > 0).
func (c *Client) SearchDespesas(ctx context.Context, year int, opts ...coleta.FetchOptions) (*SearchResult, error) {
	if year < 0 {
		return nil, fmt.Errorf("%w: year must not be negative (%d)", ErrInvalidParams, year)
	}
	return c.SearchAllDatasets(ctx, SearchParams{
		Kind:         KindDespesas,
		Year:         year,
		FetchOptions: mergeCallFetchOptions(opts),
	})
}

// SearchContratos searches all CKAN datasets related to state contracts
// (optionally narrowed to a specific year when year > 0).
func (c *Client) SearchContratos(ctx context.Context, year int, opts ...coleta.FetchOptions) (*SearchResult, error) {
	if year < 0 {
		return nil, fmt.Errorf("%w: year must not be negative (%d)", ErrInvalidParams, year)
	}
	return c.SearchAllDatasets(ctx, SearchParams{
		Kind:         KindContratos,
		Year:         year,
		FetchOptions: mergeCallFetchOptions(opts),
	})
}

// PackageShow retrieves full CKAN metadata and resources for a dataset by ID or slug.
func (c *Client) PackageShow(ctx context.Context, idOrName string, opts ...coleta.FetchOptions) (*ckan.Package, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	return c.ckan.PackageShow(ctx, idOrName, opts...)
}

// FilterResources returns all resources in pkg satisfying predicate.
func FilterResources(pkg ckan.Package, predicate func(ckan.Resource) bool) []ckan.Resource {
	if predicate == nil {
		out := make([]ckan.Resource, len(pkg.Resources))
		copy(out, pkg.Resources)
		return out
	}
	var out []ckan.Resource
	for _, res := range pkg.Resources {
		if predicate(res) {
			out = append(out, res)
		}
	}
	return out
}

// FindCSVResources returns all CSV resources in pkg. When keywords are supplied,
// only resources whose normalized name, description, or URL contains at least
// one keyword are returned.
func FindCSVResources(pkg ckan.Package, keywords ...string) []ckan.Resource {
	return FilterResources(pkg, func(res ckan.Resource) bool {
		return isCSVResource(res) && resourceMatchesAny(res, keywords...)
	})
}

// FindDespesaResources returns resources in pkg matching state expenditure tables.
// It prefers CSV resources matching despesa/empenho/pagamento keywords, falls back
// to ZIP resources matching those keywords (or a sole ZIP resource), and finally
// falls back to any CSV resource in pkg.
func FindDespesaResources(pkg ckan.Package) []ckan.Resource {
	return findTopicResources(pkg, isDespesaResourceName, "despes", "empenh", "pagament", "orcament", "execuc")
}

// FindContratoResources returns resources in pkg matching state contract tables.
// It prefers CSV resources matching contrato keywords, falls back to ZIP resources
// matching contrato keywords (or a sole ZIP resource), and finally falls back to
// any CSV resource in pkg.
func FindContratoResources(pkg ckan.Package) []ckan.Resource {
	return findTopicResources(pkg, isContratoResourceName, "contrat", "termo")
}

func findTopicResources(pkg ckan.Package, csvMatcher func(ckan.Resource) bool, zipKeywords ...string) []ckan.Resource {
	csvs := FilterResources(pkg, func(res ckan.Resource) bool {
		return isCSVResource(res) && csvMatcher(res)
	})
	if len(csvs) > 0 {
		return csvs
	}

	zips := FilterResources(pkg, func(res ckan.Resource) bool {
		return isZIPResource(res) && (resourceMatchesAny(res, zipKeywords...) || len(pkg.Resources) == 1)
	})
	if len(zips) > 0 {
		return zips
	}

	return FilterResources(pkg, isCSVResource)
}

func buildCKANSearchParams(params SearchParams) (ckan.PackageSearchParams, error) {
	if params.Year < 0 {
		return ckan.PackageSearchParams{}, fmt.Errorf("%w: year must not be negative (%d)", ErrInvalidParams, params.Year)
	}
	if params.Rows < 0 {
		return ckan.PackageSearchParams{}, fmt.Errorf("%w: rows must not be negative (%d)", ErrInvalidParams, params.Rows)
	}
	if params.Start < 0 {
		return ckan.PackageSearchParams{}, fmt.Errorf("%w: start must not be negative (%d)", ErrInvalidParams, params.Start)
	}

	var terms []string
	switch params.Kind {
	case KindAll:
	case KindDespesas:
		terms = append(terms, "despesas")
	case KindContratos:
		terms = append(terms, "contratos")
	default:
		return ckan.PackageSearchParams{}, fmt.Errorf("%w: unsupported dataset kind %q", ErrInvalidParams, params.Kind)
	}

	if q := strings.TrimSpace(params.Query); q != "" {
		terms = append(terms, q)
	}
	if params.Year > 0 {
		terms = append(terms, strconv.Itoa(params.Year))
	}

	return ckan.PackageSearchParams{
		Q:            strings.Join(terms, " "),
		FQ:           strings.TrimSpace(params.FQ),
		Rows:         params.Rows,
		Start:        params.Start,
		Sort:         strings.TrimSpace(params.Sort),
		FetchOptions: params.FetchOptions,
	}, nil
}

func (c *Client) toSearchResult(res *ckan.PackageSearchResult) *SearchResult {
	if res == nil {
		return &SearchResult{UF: c.uf}
	}
	return &SearchResult{
		UF:        c.uf,
		Count:     res.Count,
		Packages:  res.Results,
		SourceURL: res.SourceURL,
		Manifest:  res.Manifest,
		Manifests: res.Manifests,
	}
}

func mergeCallFetchOptions(opts []coleta.FetchOptions) coleta.FetchOptions {
	var merged coleta.FetchOptions
	for _, opt := range opts {
		if opt.CacheDays != 0 {
			merged.CacheDays = opt.CacheDays
		}
		if opt.Accept != "" {
			merged.Accept = opt.Accept
		}
		if opt.License != "" {
			merged.License = opt.License
		}
		if opt.Frequency != "" {
			merged.Frequency = opt.Frequency
		}
		if len(opt.Headers) > 0 {
			if merged.Headers == nil {
				merged.Headers = make(map[string]string, len(opt.Headers))
			}
			for k, v := range opt.Headers {
				merged.Headers[k] = v
			}
		}
	}
	return merged
}

func isCSVResource(res ckan.Resource) bool {
	if strings.EqualFold(strings.TrimSpace(res.Format), "CSV") {
		return true
	}
	mime := strings.ToLower(strings.TrimSpace(res.Mimetype))
	if strings.Contains(mime, "csv") {
		return true
	}
	return strings.EqualFold(urlPathExt(res.URL), ".csv")
}

func isZIPResource(res ckan.Resource) bool {
	if strings.EqualFold(strings.TrimSpace(res.Format), "ZIP") {
		return true
	}
	mime := strings.ToLower(strings.TrimSpace(res.Mimetype))
	if strings.Contains(mime, "zip") {
		return true
	}
	return strings.EqualFold(urlPathExt(res.URL), ".zip")
}

func urlPathExt(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return path.Ext(u.Path)
}

func resourceSearchText(res ckan.Resource) string {
	return normalizeSearchText(res.Name + " " + res.Description + " " + res.URL)
}

func resourceMatchesAny(res ckan.Resource, keywords ...string) bool {
	if len(keywords) == 0 {
		return true
	}
	haystack := resourceSearchText(res)
	for _, kw := range keywords {
		norm := normalizeSearchText(kw)
		if norm != "" && strings.Contains(haystack, norm) {
			return true
		}
	}
	return false
}

func isDespesaResourceName(res ckan.Resource) bool {
	text := resourceSearchText(res)
	if !containsAny(text, "despes", "empenh", "pagament", "liquidac", "orcament") {
		return false
	}
	return !containsAny(text, "dicionario", "glossario", "metadado")
}

func isContratoResourceName(res ckan.Resource) bool {
	text := resourceSearchText(res)
	if !strings.Contains(text, "contrat") {
		return false
	}
	return !containsAny(text, "item", "aditivo", "apostilamento", "dicionario", "glossario")
}

func containsAny(s string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func normalizeSearchText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		r = foldAccent(r)
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
