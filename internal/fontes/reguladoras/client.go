package reguladoras

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"iter"
	"maps"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// Option configures a Client during construction via NewClient.
type Option func(*clientConfig)

type clientConfig struct {
	baseURL        string
	agencyBaseURLs map[AgencyCode]string
	apiKey         string
	fetchOptions   *coleta.FetchOptions
	pageSize       int
}

// WithBaseURL overrides the CKAN base URL for all regulatory agencies
// (primarily useful for tests with httptest/coletatest or a unified mirror).
func WithBaseURL(baseURL string) Option {
	return func(cfg *clientConfig) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			cfg.baseURL = trimmed
		}
	}
}

// WithAgencyBaseURL overrides the CKAN/download base URL for a specific agency.
func WithAgencyBaseURL(code AgencyCode, baseURL string) Option {
	return func(cfg *clientConfig) {
		trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if trimmed == "" {
			return
		}
		if cfg.agencyBaseURLs == nil {
			cfg.agencyBaseURLs = make(map[AgencyCode]string)
		}
		normalized := AgencyCode(strings.ToUpper(strings.TrimSpace(string(code))))
		cfg.agencyBaseURLs[normalized] = trimmed
	}
}

// WithAPIKey sets an optional CKAN API token forwarded to underlying ckan.Clients.
func WithAPIKey(apiKey string) Option {
	return func(cfg *clientConfig) {
		cfg.apiKey = strings.TrimSpace(apiKey)
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every request.
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(cfg *clientConfig) {
		copied := cloneFetchOptions(opts)
		cfg.fetchOptions = &copied
	}
}

// WithPageSize sets the default page size used when paginating CKAN searches.
func WithPageSize(size int) Option {
	return func(cfg *clientConfig) {
		if size > 0 {
			cfg.pageSize = size
		}
	}
}

// Client is a unified client for Brazilian federal regulatory agencies built on
// github.com/respublica-br/garimpo-publico/internal/fontes/coleta and github.com/respublica-br/garimpo-publico/internal/fontes/ckan.
type Client struct {
	httpClient     *coleta.Client
	defaultBaseURL string
	agencyBaseURLs map[AgencyCode]string
	apiKey         string
	fetchOptions   *coleta.FetchOptions
	pageSize       int

	mu          sync.Mutex
	ckanClients map[AgencyCode]*ckan.Client
}

// NewClient constructs a unified regulatory agency Client backed by coletaClient.
func NewClient(coletaClient *coleta.Client, opts ...Option) (*Client, error) {
	if coletaClient == nil {
		return nil, fmt.Errorf("%w: coletaClient must not be nil", ErrInvalidConfig)
	}

	cfg := clientConfig{
		agencyBaseURLs: make(map[AgencyCode]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	return &Client{
		httpClient:     coletaClient,
		defaultBaseURL: cfg.baseURL,
		agencyBaseURLs: cfg.agencyBaseURLs,
		apiKey:         cfg.apiKey,
		fetchOptions:   cfg.fetchOptions,
		pageSize:       cfg.pageSize,
		ckanClients:    make(map[AgencyCode]*ckan.Client),
	}, nil
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return fmt.Errorf("%w: client is not initialized", ErrInvalidConfig)
	}
	return nil
}

// BaseURL returns the effective CKAN base URL configured for agency.
func (c *Client) BaseURL(agency AgencyCode) (string, error) {
	if err := c.ensureReady(); err != nil {
		return "", err
	}
	code, err := ParseAgencyCode(string(agency))
	if err != nil {
		return "", err
	}
	if u := c.agencyBaseURLs[code]; u != "" {
		return u, nil
	}
	if c.defaultBaseURL != "" {
		return c.defaultBaseURL, nil
	}
	info, _ := LookupAgency(code)
	if info.CKANURL != "" {
		return info.CKANURL, nil
	}
	return "", fmt.Errorf("%w: %s (%s: %s)", ErrCKANUnavailable, code, info.AccessMethod, info.Limitation)
}

// CKANClient returns (and caches) a *ckan.Client configured for agency.
func (c *Client) CKANClient(agency AgencyCode) (*ckan.Client, error) {
	baseURL, err := c.BaseURL(agency)
	if err != nil {
		return nil, err
	}
	code, _ := ParseAgencyCode(string(agency))

	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.ckanClients[code]; ok {
		return existing, nil
	}

	var ckanOpts []ckan.Option
	if c.apiKey != "" {
		ckanOpts = append(ckanOpts, ckan.WithAPIKey(c.apiKey))
	}
	if c.fetchOptions != nil {
		ckanOpts = append(ckanOpts, ckan.WithFetchOptions(*c.fetchOptions))
	}
	if c.pageSize > 0 {
		ckanOpts = append(ckanOpts, ckan.WithPageSize(c.pageSize))
	}

	cc, err := ckan.New(c.httpClient, baseURL, ckanOpts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrInvalidConfig, code, err)
	}
	c.ckanClients[code] = cc
	return cc, nil
}

// DiscoverDatasets queries CKAN datasets for agency and flattens their
// resources with inferred RecordKind metadata.
func (c *Client) DiscoverDatasets(ctx context.Context, agency AgencyCode, params DiscoveryParams) (*DiscoveryResult, error) {
	code, info, cc, ckanParams, err := c.prepareDiscovery(agency, params)
	if err != nil {
		return nil, err
	}

	var res *ckan.PackageSearchResult
	if params.AllPages {
		res, err = cc.SearchAllPackages(ctx, ckanParams)
	} else {
		res, err = cc.PackageSearch(ctx, ckanParams)
	}
	if err != nil {
		return nil, err
	}

	out := &DiscoveryResult{
		Agency:    info,
		Count:     res.Count,
		Packages:  res.Results,
		SourceURL: res.SourceURL,
		Manifest:  res.Manifest,
		Manifests: res.Manifests,
	}
	for _, pkg := range res.Results {
		for _, r := range pkg.Resources {
			kind := InferRecordKind(pkg, r)
			if params.Kind != "" && kind != "" && kind != params.Kind {
				continue
			}
			out.Resources = append(out.Resources, DiscoveredResource{
				Agency:       code,
				PackageID:    pkg.ID,
				PackageName:  pkg.Name,
				PackageTitle: pkg.Title,
				LicenseID:    pkg.LicenseID,
				Kind:         kind,
				Resource:     r,
			})
		}
	}
	return out, nil
}

// IterDatasets returns a streaming iterator across paginated CKAN dataset results
// for agency.
func (c *Client) IterDatasets(ctx context.Context, agency AgencyCode, params DiscoveryParams) iter.Seq2[ckan.Package, error] {
	return func(yield func(ckan.Package, error) bool) {
		_, _, cc, ckanParams, err := c.prepareDiscovery(agency, params)
		if err != nil {
			yield(ckan.Package{}, err)
			return
		}
		for pkg, err := range cc.IterPackages(ctx, ckanParams) {
			if !yield(pkg, err) {
				return
			}
			if err != nil {
				return
			}
		}
	}
}

// PackageShow retrieves full CKAN metadata and resources for a single dataset.
func (c *Client) PackageShow(ctx context.Context, agency AgencyCode, idOrName string, opts ...coleta.FetchOptions) (*ckan.Package, error) {
	cc, err := c.CKANClient(agency)
	if err != nil {
		return nil, err
	}
	return cc.PackageShow(ctx, idOrName, opts...)
}

func (c *Client) prepareDiscovery(agency AgencyCode, params DiscoveryParams) (AgencyCode, AgencyInfo, *ckan.Client, ckan.PackageSearchParams, error) {
	if err := c.ensureReady(); err != nil {
		return "", AgencyInfo{}, nil, ckan.PackageSearchParams{}, err
	}
	code, err := ParseAgencyCode(string(agency))
	if err != nil {
		return "", AgencyInfo{}, nil, ckan.PackageSearchParams{}, err
	}
	if params.Rows < 0 {
		return "", AgencyInfo{}, nil, ckan.PackageSearchParams{}, fmt.Errorf("%w: rows must not be negative (%d)", ErrInvalidParams, params.Rows)
	}
	if params.Start < 0 {
		return "", AgencyInfo{}, nil, ckan.PackageSearchParams{}, fmt.Errorf("%w: start must not be negative (%d)", ErrInvalidParams, params.Start)
	}

	cc, err := c.CKANClient(code)
	if err != nil {
		return "", AgencyInfo{}, nil, ckan.PackageSearchParams{}, err
	}
	info, _ := LookupAgency(code)

	query := strings.TrimSpace(params.Query)
	if query == "" && params.Kind != "" {
		query = defaultKindQuery(params.Kind)
	}
	fetchOpts := c.effectiveFetchOptions(info, params.FetchOptions)

	return code, info, cc, ckan.PackageSearchParams{
		Q:            query,
		FQ:           strings.TrimSpace(params.FQ),
		Rows:         params.Rows,
		Start:        params.Start,
		Sort:         strings.TrimSpace(params.Sort),
		FetchOptions: fetchOpts,
	}, nil
}

func defaultKindQuery(kind RecordKind) string {
	switch kind {
	case KindOutorga:
		return "outorga"
	case KindSancao:
		return "sancao"
	case KindTarifa:
		return "tarifa"
	default:
		return ""
	}
}

// FilterResources returns all resources in pkg satisfying predicate.
func FilterResources(pkg ckan.Package, predicate func(ckan.Resource) bool) []ckan.Resource {
	if predicate == nil {
		out := make([]ckan.Resource, len(pkg.Resources))
		copy(out, pkg.Resources)
		return out
	}
	var out []ckan.Resource
	for _, r := range pkg.Resources {
		if predicate(r) {
			out = append(out, r)
		}
	}
	return out
}

// FindCSVResources returns resources in pkg that appear to be CSV or ZIP-wrapped CSV files.
func FindCSVResources(pkg ckan.Package) []ckan.Resource {
	return FilterResources(pkg, isCSVOrZipResource)
}

func isCSVOrZipResource(res ckan.Resource) bool {
	format := strings.ToUpper(strings.TrimSpace(res.Format))
	if format == "CSV" || format == "ZIP" || format == "CSV/ZIP" {
		return true
	}
	mime := strings.ToLower(strings.TrimSpace(res.Mimetype))
	if strings.Contains(mime, "csv") || strings.Contains(mime, "zip") {
		return true
	}
	ext := strings.ToLower(path.Ext(strings.Split(strings.TrimSpace(res.URL), "?")[0]))
	return ext == ".csv" || ext == ".zip"
}

// InferRecordKind infers whether a CKAN package/resource corresponds to outorgas,
// sanctions, or tariffs based on its name, title, description, and tags.
func InferRecordKind(pkg ckan.Package, res ckan.Resource) RecordKind {
	var parts []string
	parts = append(parts, res.Name, res.Description, res.URL, pkg.Name, pkg.Title, pkg.Notes)
	for _, t := range pkg.Tags {
		parts = append(parts, t.Name, t.DisplayName)
	}
	text := normalizeColumnKey(strings.Join(parts, " "))

	switch {
	case containsAny(text, "sancao", "sancoes", "multa", "penalidade", "infracao", "infracoes", "autuacao", "autuacoes", "pado", "sifama"):
		return KindSancao
	case containsAny(text, "tarifa", "tarifas", "pedagio", "reajuste", "preco", "precos", "tarifario"):
		return KindTarifa
	case containsAny(text, "outorga", "outorgas", "autorizacao", "autorizacoes", "concessao", "concessoes", "licenca", "licencas", "prestadora", "operadora", "afe", "siga"):
		return KindOutorga
	default:
		return ""
	}
}

func containsAny(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}

// DownloadResource fetches res via *coleta.Client (delegating to CKAN when configured
// for agency) and returns the raw response with its auditable coleta.Manifest.
func (c *Client) DownloadResource(ctx context.Context, agency AgencyCode, res ckan.Resource, opts ...coleta.FetchOptions) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := ParseAgencyCode(string(agency))
	if err != nil {
		return nil, err
	}
	info, _ := LookupAgency(code)
	merged := c.effectiveFetchOptions(info, mergeFetchOptionsSlice(opts))

	resolvedURL, err := c.resolveResourceURL(code, info, res.URL)
	if err != nil {
		return nil, err
	}
	resCopy := res
	resCopy.URL = resolvedURL

	if cc, err := c.CKANClient(code); err == nil {
		return cc.DownloadResource(ctx, resCopy, merged)
	}
	return c.httpClient.Get(ctx, resolvedURL, merged)
}

// OpenResource downloads res and returns a stream reader alongside its coleta.Manifest.
func (c *Client) OpenResource(ctx context.Context, agency AgencyCode, res ckan.Resource, opts ...coleta.FetchOptions) (io.ReadCloser, coleta.Manifest, error) {
	resp, err := c.DownloadResource(ctx, agency, res, opts...)
	if err != nil {
		return nil, coleta.Manifest{}, err
	}
	return io.NopCloser(bytes.NewReader(resp.Body)), resp.Manifest, nil
}

// StreamOutorgasResource downloads res for agency and streams parsed Outorga records to fn.
func (c *Client) StreamOutorgasResource(ctx context.Context, agency AgencyCode, res ckan.Resource, fn func(Outorga) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return streamResource(ctx, c, agency, res, fn, ParseOutorgas, opts...)
}

// StreamSancoesResource downloads res for agency and streams parsed Sancao records to fn.
func (c *Client) StreamSancoesResource(ctx context.Context, agency AgencyCode, res ckan.Resource, fn func(Sancao) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return streamResource(ctx, c, agency, res, fn, ParseSancoes, opts...)
}

// StreamTarifasResource downloads res for agency and streams parsed Tarifa records to fn.
func (c *Client) StreamTarifasResource(ctx context.Context, agency AgencyCode, res ckan.Resource, fn func(Tarifa) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return streamResource(ctx, c, agency, res, fn, ParseTarifas, opts...)
}

// StreamOutorgasURL downloads rawURL for agency and streams parsed Outorga records to fn.
func (c *Client) StreamOutorgasURL(ctx context.Context, agency AgencyCode, rawURL string, fn func(Outorga) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return c.StreamOutorgasResource(ctx, agency, ckan.Resource{URL: rawURL}, fn, opts...)
}

// StreamSancoesURL downloads rawURL for agency and streams parsed Sancao records to fn.
func (c *Client) StreamSancoesURL(ctx context.Context, agency AgencyCode, rawURL string, fn func(Sancao) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return c.StreamSancoesResource(ctx, agency, ckan.Resource{URL: rawURL}, fn, opts...)
}

// StreamTarifasURL downloads rawURL for agency and streams parsed Tarifa records to fn.
func (c *Client) StreamTarifasURL(ctx context.Context, agency AgencyCode, rawURL string, fn func(Tarifa) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	return c.StreamTarifasResource(ctx, agency, ckan.Resource{URL: rawURL}, fn, opts...)
}

type streamParseFunc[T any] func(io.Reader, ParseOptions, func(T) error) error

func streamResource[T any](
	ctx context.Context,
	c *Client,
	agency AgencyCode,
	res ckan.Resource,
	fn func(T) error,
	parser streamParseFunc[T],
	opts ...coleta.FetchOptions,
) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	code, err := ParseAgencyCode(string(agency))
	if err != nil {
		return coleta.Manifest{}, err
	}
	resp, err := c.DownloadResource(ctx, code, res, opts...)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if looksLikeHTML(resp.Body) {
		return resp.Manifest, fmt.Errorf("%w: HTML payload received from %s", ErrUnsupportedFormat, resp.Manifest.URL)
	}

	manifestCopy := resp.Manifest
	parseOpts := ParseOptions{
		Agency:     code,
		DatasetID:  res.PackageID,
		ResourceID: res.ID,
		SourceURL:  resp.Manifest.URL,
		FetchedAt:  resp.Manifest.FetchedAt,
		Manifest:   &manifestCopy,
	}

	if err := streamCSVOrZIP(resp.Body, func(r io.Reader) error {
		return parser(r, parseOpts, fn)
	}); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

func (c *Client) resolveResourceURL(code AgencyCode, info AgencyInfo, rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", fmt.Errorf("%w: resource URL must not be empty", ErrInvalidParams)
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("%w: invalid resource URL %q", ErrInvalidParams, rawURL)
		}
		return trimmed, nil
	}

	base := c.agencyBaseURLs[code]
	if base == "" {
		base = c.defaultBaseURL
	}
	if base == "" {
		base = info.CKANURL
	}
	if base == "" {
		base = strings.TrimRight(info.PortalURL, "/")
	}
	if base == "" {
		return "", fmt.Errorf("%w: cannot resolve relative URL %q for %s", ErrInvalidParams, rawURL, code)
	}
	if strings.HasPrefix(trimmed, "/") {
		return base + trimmed, nil
	}
	return base + "/" + trimmed, nil
}

func (c *Client) effectiveFetchOptions(info AgencyInfo, override coleta.FetchOptions) coleta.FetchOptions {
	var merged coleta.FetchOptions
	if c.fetchOptions != nil {
		merged = cloneFetchOptions(*c.fetchOptions)
	}
	mergeFetchOptions(&merged, override)
	if merged.License == "" && info.License != "" {
		merged.License = info.License
	}
	return merged
}

func mergeFetchOptionsSlice(opts []coleta.FetchOptions) coleta.FetchOptions {
	var acc coleta.FetchOptions
	for _, o := range opts {
		mergeFetchOptions(&acc, o)
	}
	return acc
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

func cloneFetchOptions(opts coleta.FetchOptions) coleta.FetchOptions {
	cloned := opts
	if opts.Headers != nil {
		cloned.Headers = maps.Clone(opts.Headers)
	}
	return cloned
}
