package transparenciamunicipal

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// SAPLPathParlamentares is the SAPL DRF endpoint path for parliamentarians.
	SAPLPathParlamentares = "/api/parlamentares/parlamentar/"

	// SAPLPathMaterias is the SAPL DRF endpoint path for legislative matters.
	SAPLPathMaterias = "/api/materia/materialegislativa/"

	// SAPLPathSessoes is the SAPL DRF endpoint path for plenary sessions.
	SAPLPathSessoes = "/api/sessao/sessaoplenaria/"

	// DefaultSAPLPageSize is the default page_size sent on SAPL list requests when
	// neither the client nor the query specifies one.
	DefaultSAPLPageSize = 50

	// DefaultSAPLRecommendedRPM is the courtesy rate limit (35 req/min per site)
	// noted for Interlegis SAPL deployments.
	DefaultSAPLRecommendedRPM = 35
)

// Option configures an SAPLClient during construction via NewSAPLClient.
type Option func(*SAPLClient)

// WithBaseURL sets the target SAPL instance base URL (e.g.
// "https://sapl.campinas.sp.leg.br" or an httptest server URL).
// Trailing slashes and a trailing "/api" suffix are normalized automatically.
func WithBaseURL(baseURL string) Option {
	return func(c *SAPLClient) {
		if trimmed := strings.TrimSpace(baseURL); trimmed != "" {
			c.rawBaseURL = trimmed
		}
	}
}

// WithCodigoIBGE associates a 7-digit IBGE municipality code with records
// collected by the SAPL client.
func WithCodigoIBGE(codigoIBGE string) Option {
	return func(c *SAPLClient) {
		c.rawCodigoIBGE = strings.TrimSpace(codigoIBGE)
	}
}

// WithInstancia configures the SAPLClient from a registered InstanciaMunicipal
// (setting BaseURL and CodigoIBGE).
func WithInstancia(inst InstanciaMunicipal) Option {
	return func(c *SAPLClient) {
		if strings.TrimSpace(inst.BaseURL) != "" {
			c.rawBaseURL = strings.TrimSpace(inst.BaseURL)
		}
		if strings.TrimSpace(inst.CodigoIBGE) != "" {
			c.rawCodigoIBGE = strings.TrimSpace(inst.CodigoIBGE)
		}
	}
}

// WithPageSize sets the default DRF page_size for paginated SAPL endpoints when
// query PageSize <= 0.
func WithPageSize(size int) Option {
	return func(c *SAPLClient) {
		if size > 0 {
			c.pageSize = size
		}
	}
}

// WithFetchOptions sets default coleta.FetchOptions merged into every request
// (such as CacheDays, License, Frequency, or custom Headers).
func WithFetchOptions(opts coleta.FetchOptions) Option {
	return func(c *SAPLClient) {
		c.fetchOptions = cloneFetchOptions(opts)
	}
}

// SAPLClient accesses an Interlegis SAPL REST API instance through an auditable
// *coleta.Client, supporting DRF results/next pagination across instances.
type SAPLClient struct {
	httpClient    *coleta.Client
	rawBaseURL    string
	rawCodigoIBGE string
	baseURL       string
	baseOrigin    *url.URL
	codigoIBGE    string
	pageSize      int
	fetchOptions  coleta.FetchOptions
	configErr     error
}

// NewSAPLClient constructs an SAPLClient backed by httpClient.
// Callers must configure a base URL via WithBaseURL (or WithInstancia).
func NewSAPLClient(httpClient *coleta.Client, opts ...Option) *SAPLClient {
	c := &SAPLClient{
		httpClient: httpClient,
		pageSize:   DefaultSAPLPageSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	if c.httpClient == nil {
		c.configErr = fmt.Errorf("%w: client requires a non-nil *coleta.Client", ErrInvalidConfig)
		return c
	}
	if c.rawCodigoIBGE != "" {
		code, err := ValidateCodigoIBGE(c.rawCodigoIBGE)
		if err != nil {
			c.configErr = err
			return c
		}
		c.codigoIBGE = code
	}
	if c.rawBaseURL == "" {
		c.configErr = fmt.Errorf("%w: SAPL base URL must be configured via WithBaseURL", ErrInvalidConfig)
		return c
	}
	normalized, origin, err := normalizeSAPLBaseURL(c.rawBaseURL)
	if err != nil {
		c.configErr = err
		return c
	}
	c.baseURL = normalized
	c.baseOrigin = origin
	return c
}

// BaseURL returns the normalized SAPL instance base URL without trailing slash or "/api".
func (c *SAPLClient) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// CodigoIBGE returns the normalized 7-digit IBGE municipality code configured on this client, if any.
func (c *SAPLClient) CodigoIBGE() string {
	if c == nil {
		return ""
	}
	return c.codigoIBGE
}

func (c *SAPLClient) ensureReady() error {
	if c == nil {
		return fmt.Errorf("%w: SAPLClient must not be nil", ErrInvalidConfig)
	}
	if c.configErr != nil {
		return c.configErr
	}
	if c.httpClient == nil || c.baseURL == "" || c.baseOrigin == nil {
		return fmt.Errorf("%w: SAPLClient is not properly initialized", ErrInvalidConfig)
	}
	return nil
}

// ListParlamentaresPage fetches a single DRF page from /api/parlamentares/parlamentar/.
func (c *SAPLClient) ListParlamentaresPage(ctx context.Context, params ParlamentaresParams) (*SAPLPage[Parlamentar], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildParlamentaresQuery(params)
	if err != nil {
		return nil, err
	}
	return fetchSAPLPage(ctx, c, SAPLPathParlamentares, q, params.CacheDays, c.enrichParlamentar)
}

// ListParlamentares retrieves parliamentarians from /api/parlamentares/parlamentar/,
// automatically following DRF next links until exhausted or params.MaxPages is reached.
func (c *SAPLClient) ListParlamentares(ctx context.Context, params ParlamentaresParams) (*SAPLResult[Parlamentar], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildParlamentaresQuery(params)
	if err != nil {
		return nil, err
	}
	return collectSAPLPages(ctx, c, SAPLPathParlamentares, q, params.MaxPages, params.CacheDays, c.enrichParlamentar)
}

// IterParlamentares lazily yields parliamentarians across DRF pages from
// /api/parlamentares/parlamentar/.
func (c *SAPLClient) IterParlamentares(ctx context.Context, params ParlamentaresParams) iter.Seq2[Parlamentar, error] {
	if err := c.ensureReady(); err != nil {
		return singleErrorIter[Parlamentar](err)
	}
	q, err := c.buildParlamentaresQuery(params)
	if err != nil {
		return singleErrorIter[Parlamentar](err)
	}
	return iterSAPLPages(ctx, c, SAPLPathParlamentares, q, params.MaxPages, params.CacheDays, c.enrichParlamentar)
}

// ListMateriasPage fetches a single DRF page from /api/materia/materialegislativa/.
func (c *SAPLClient) ListMateriasPage(ctx context.Context, params MateriasParams) (*SAPLPage[MateriaLegislativa], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildMateriasQuery(params)
	if err != nil {
		return nil, err
	}
	return fetchSAPLPage(ctx, c, SAPLPathMaterias, q, params.CacheDays, c.enrichMateria)
}

// ListMaterias retrieves legislative matters from /api/materia/materialegislativa/,
// automatically following DRF next links until exhausted or params.MaxPages is reached.
func (c *SAPLClient) ListMaterias(ctx context.Context, params MateriasParams) (*SAPLResult[MateriaLegislativa], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildMateriasQuery(params)
	if err != nil {
		return nil, err
	}
	return collectSAPLPages(ctx, c, SAPLPathMaterias, q, params.MaxPages, params.CacheDays, c.enrichMateria)
}

// IterMaterias lazily yields legislative matters across DRF pages from
// /api/materia/materialegislativa/.
func (c *SAPLClient) IterMaterias(ctx context.Context, params MateriasParams) iter.Seq2[MateriaLegislativa, error] {
	if err := c.ensureReady(); err != nil {
		return singleErrorIter[MateriaLegislativa](err)
	}
	q, err := c.buildMateriasQuery(params)
	if err != nil {
		return singleErrorIter[MateriaLegislativa](err)
	}
	return iterSAPLPages(ctx, c, SAPLPathMaterias, q, params.MaxPages, params.CacheDays, c.enrichMateria)
}

// ListSessoesPage fetches a single DRF page from /api/sessao/sessaoplenaria/.
func (c *SAPLClient) ListSessoesPage(ctx context.Context, params SessoesParams) (*SAPLPage[SessaoPlenaria], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildSessoesQuery(params)
	if err != nil {
		return nil, err
	}
	return fetchSAPLPage(ctx, c, SAPLPathSessoes, q, params.CacheDays, c.enrichSessao)
}

// ListSessoes retrieves plenary sessions from /api/sessao/sessaoplenaria/,
// automatically following DRF next links until exhausted or params.MaxPages is reached.
func (c *SAPLClient) ListSessoes(ctx context.Context, params SessoesParams) (*SAPLResult[SessaoPlenaria], error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	q, err := c.buildSessoesQuery(params)
	if err != nil {
		return nil, err
	}
	return collectSAPLPages(ctx, c, SAPLPathSessoes, q, params.MaxPages, params.CacheDays, c.enrichSessao)
}

// IterSessoes lazily yields plenary sessions across DRF pages from
// /api/sessao/sessaoplenaria/.
func (c *SAPLClient) IterSessoes(ctx context.Context, params SessoesParams) iter.Seq2[SessaoPlenaria, error] {
	if err := c.ensureReady(); err != nil {
		return singleErrorIter[SessaoPlenaria](err)
	}
	q, err := c.buildSessoesQuery(params)
	if err != nil {
		return singleErrorIter[SessaoPlenaria](err)
	}
	return iterSAPLPages(ctx, c, SAPLPathSessoes, q, params.MaxPages, params.CacheDays, c.enrichSessao)
}

func (c *SAPLClient) enrichParlamentar(pageURL string, item Parlamentar) Parlamentar {
	if c.codigoIBGE != "" && item.CodigoIBGE == "" {
		item.CodigoIBGE = c.codigoIBGE
	}
	item.SourceURL = pageURL
	return item
}

func (c *SAPLClient) enrichMateria(pageURL string, item MateriaLegislativa) MateriaLegislativa {
	if c.codigoIBGE != "" && item.CodigoIBGE == "" {
		item.CodigoIBGE = c.codigoIBGE
	}
	item.SourceURL = pageURL
	return item
}

func (c *SAPLClient) enrichSessao(pageURL string, item SessaoPlenaria) SessaoPlenaria {
	if c.codigoIBGE != "" && item.CodigoIBGE == "" {
		item.CodigoIBGE = c.codigoIBGE
	}
	item.SourceURL = pageURL
	return item
}

func (c *SAPLClient) buildCommonQuery(p SAPLPaginationParams) (url.Values, error) {
	if p.Page < 0 {
		return nil, fmt.Errorf("%w: page must be >= 0, got %d", ErrInvalidParams, p.Page)
	}
	if p.PageSize < 0 {
		return nil, fmt.Errorf("%w: page_size must be >= 0, got %d", ErrInvalidParams, p.PageSize)
	}
	if p.MaxPages < 0 {
		return nil, fmt.Errorf("%w: max_pages must be >= 0, got %d", ErrInvalidParams, p.MaxPages)
	}
	if p.CacheDays < 0 {
		return nil, fmt.Errorf("%w: cache_days must be >= 0, got %d", ErrInvalidParams, p.CacheDays)
	}

	q := make(url.Values)
	for k, vals := range p.Extra {
		if strings.TrimSpace(k) == "" {
			continue
		}
		q[k] = append([]string(nil), vals...)
	}
	if p.Page > 0 {
		q.Set("page", strconv.Itoa(p.Page))
	}
	pageSize := p.PageSize
	if pageSize == 0 {
		pageSize = c.pageSize
	}
	if pageSize > 0 {
		q.Set("page_size", strconv.Itoa(pageSize))
	}
	if ord := strings.TrimSpace(p.Ordering); ord != "" {
		q.Set("o", ord)
	}
	return q, nil
}

func (c *SAPLClient) buildParlamentaresQuery(p ParlamentaresParams) (url.Values, error) {
	q, err := c.buildCommonQuery(p.SAPLPaginationParams)
	if err != nil {
		return nil, err
	}
	if p.Ativo != nil {
		q.Set("ativo", strconv.FormatBool(*p.Ativo))
	}
	if nome := strings.TrimSpace(p.NomeParlamentar); nome != "" {
		q.Set("nome_parlamentar", nome)
	}
	if completo := strings.TrimSpace(p.NomeCompleto); completo != "" {
		q.Set("nome_completo", completo)
	}
	return q, nil
}

func (c *SAPLClient) buildMateriasQuery(p MateriasParams) (url.Values, error) {
	if p.Tipo < 0 {
		return nil, fmt.Errorf("%w: tipo must be >= 0, got %d", ErrInvalidParams, p.Tipo)
	}
	if p.Numero < 0 {
		return nil, fmt.Errorf("%w: numero must be >= 0, got %d", ErrInvalidParams, p.Numero)
	}
	if p.Ano < 0 {
		return nil, fmt.Errorf("%w: ano must be >= 0, got %d", ErrInvalidParams, p.Ano)
	}
	inicio, fim, err := validateDateRange(p.DataApresentacaoInicio, p.DataApresentacaoFim, "data_apresentacao")
	if err != nil {
		return nil, err
	}

	q, err := c.buildCommonQuery(p.SAPLPaginationParams)
	if err != nil {
		return nil, err
	}
	if p.Tipo > 0 {
		q.Set("tipo", strconv.FormatInt(p.Tipo, 10))
	}
	if p.Numero > 0 {
		q.Set("numero", strconv.Itoa(p.Numero))
	}
	if p.Ano > 0 {
		q.Set("ano", strconv.Itoa(p.Ano))
	}
	if p.EmTramitacao != nil {
		q.Set("em_tramitacao", strconv.FormatBool(*p.EmTramitacao))
	}
	if inicio != "" {
		q.Set("data_apresentacao__gte", inicio)
	}
	if fim != "" {
		q.Set("data_apresentacao__lte", fim)
	}
	return q, nil
}

func (c *SAPLClient) buildSessoesQuery(p SessoesParams) (url.Values, error) {
	if p.Legislatura < 0 {
		return nil, fmt.Errorf("%w: legislatura must be >= 0, got %d", ErrInvalidParams, p.Legislatura)
	}
	if p.Tipo < 0 {
		return nil, fmt.Errorf("%w: tipo must be >= 0, got %d", ErrInvalidParams, p.Tipo)
	}
	if p.Numero < 0 {
		return nil, fmt.Errorf("%w: numero must be >= 0, got %d", ErrInvalidParams, p.Numero)
	}
	inicio, fim, err := validateDateRange(p.DataInicio, p.DataFim, "data_inicio")
	if err != nil {
		return nil, err
	}

	q, err := c.buildCommonQuery(p.SAPLPaginationParams)
	if err != nil {
		return nil, err
	}
	if p.Legislatura > 0 {
		q.Set("legislatura", strconv.FormatInt(p.Legislatura, 10))
	}
	if p.Tipo > 0 {
		q.Set("tipo", strconv.FormatInt(p.Tipo, 10))
	}
	if p.Numero > 0 {
		q.Set("numero", strconv.Itoa(p.Numero))
	}
	if inicio != "" {
		q.Set("data_inicio__gte", inicio)
	}
	if fim != "" {
		q.Set("data_inicio__lte", fim)
	}
	if p.Iniciada != nil {
		q.Set("iniciada", strconv.FormatBool(*p.Iniciada))
	}
	if p.Finalizada != nil {
		q.Set("finalizada", strconv.FormatBool(*p.Finalizada))
	}
	return q, nil
}

func fetchSAPLPage[T any](
	ctx context.Context,
	c *SAPLClient,
	endpointPath string,
	query url.Values,
	cacheDays int,
	enrich func(pageURL string, item T) T,
) (*SAPLPage[T], error) {
	pageURL := c.buildEndpointURL(endpointPath, query)
	return fetchSAPLPageByURL(ctx, c, endpointPath, pageURL, cacheDays, enrich)
}

func fetchSAPLPageByURL[T any](
	ctx context.Context,
	c *SAPLClient,
	endpointPath string,
	pageURL string,
	cacheDays int,
	enrich func(pageURL string, item T) T,
) (*SAPLPage[T], error) {
	var raw drfPageResponse[T]
	manifest, err := c.getJSON(ctx, pageURL, cacheDays, &raw)
	if err != nil {
		return nil, wrapSAPPLError(endpointPath, err)
	}

	nextURL, err := resolveNextURL(c.baseOrigin, pageURL, raw.nextLink())
	if err != nil {
		return nil, err
	}
	prevURL, _ := resolveNextURL(c.baseOrigin, pageURL, raw.previousLink())

	results := make([]T, len(raw.Results))
	for i, item := range raw.Results {
		if enrich != nil {
			item = enrich(pageURL, item)
		}
		results[i] = item
	}

	return &SAPLPage[T]{
		Count:      raw.totalCount(),
		Next:       nextURL,
		Previous:   prevURL,
		Results:    results,
		CodigoIBGE: c.codigoIBGE,
		SourceURL:  pageURL,
		Manifest:   manifest,
	}, nil
}

func collectSAPLPages[T any](
	ctx context.Context,
	c *SAPLClient,
	endpointPath string,
	query url.Values,
	maxPages int,
	cacheDays int,
	enrich func(pageURL string, item T) T,
) (*SAPLResult[T], error) {
	nextURL := c.buildEndpointURL(endpointPath, query)
	visited := make(map[string]struct{})

	res := &SAPLResult[T]{
		CodigoIBGE: c.codigoIBGE,
	}

	for pages := 0; nextURL != ""; pages++ {
		if maxPages > 0 && pages >= maxPages {
			res.HasMore = true
			res.NextURL = nextURL
			break
		}
		if _, seen := visited[nextURL]; seen {
			return res, fmt.Errorf("%w: repeated URL %s", ErrPaginationCycle, nextURL)
		}
		visited[nextURL] = struct{}{}

		page, err := fetchSAPLPageByURL(ctx, c, endpointPath, nextURL, cacheDays, enrich)
		if err != nil {
			return res, err
		}
		if page.Count > res.Count {
			res.Count = page.Count
		}
		res.Results = append(res.Results, page.Results...)
		res.SourceURLs = append(res.SourceURLs, page.SourceURL)
		res.Manifests = append(res.Manifests, page.Manifest)

		nextURL = page.Next
	}

	return res, nil
}

func iterSAPLPages[T any](
	ctx context.Context,
	c *SAPLClient,
	endpointPath string,
	query url.Values,
	maxPages int,
	cacheDays int,
	enrich func(pageURL string, item T) T,
) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		nextURL := c.buildEndpointURL(endpointPath, query)
		visited := make(map[string]struct{})

		for pages := 0; nextURL != ""; pages++ {
			if maxPages > 0 && pages >= maxPages {
				return
			}
			if _, seen := visited[nextURL]; seen {
				var zero T
				yield(zero, fmt.Errorf("%w: repeated URL %s", ErrPaginationCycle, nextURL))
				return
			}
			visited[nextURL] = struct{}{}

			page, err := fetchSAPLPageByURL(ctx, c, endpointPath, nextURL, cacheDays, enrich)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range page.Results {
				if !yield(item, nil) {
					return
				}
			}
			nextURL = page.Next
		}
	}
}

func (c *SAPLClient) buildEndpointURL(endpointPath string, query url.Values) string {
	endpoint := c.baseURL + endpointPath
	if len(query) == 0 {
		return endpoint
	}
	return endpoint + "?" + query.Encode()
}

func (c *SAPLClient) getJSON(ctx context.Context, rawURL string, cacheDays int, dst any) (coleta.Manifest, error) {
	opts := cloneFetchOptions(c.fetchOptions)
	if cacheDays > 0 {
		opts.CacheDays = cacheDays
	}
	if opts.Accept == "" {
		opts.Accept = "application/json"
	}
	return c.httpClient.GetJSON(ctx, rawURL, opts, dst)
}

func normalizeSAPLBaseURL(raw string) (string, *url.URL, error) {
	u, err := validateHTTPBaseURL(raw)
	if err != nil {
		return "", nil, err
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/api")
	u.Path = p
	u.RawPath = ""

	origin := &url.URL{
		Scheme: strings.ToLower(u.Scheme),
		Host:   strings.ToLower(u.Host),
	}
	return strings.TrimRight(u.String(), "/"), origin, nil
}

func resolveNextURL(baseOrigin *url.URL, currentURL, rawNext string) (string, error) {
	trimmed := strings.TrimSpace(rawNext)
	if trimmed == "" {
		return "", nil
	}
	currentParsed, err := url.Parse(currentURL)
	if err != nil {
		return "", fmt.Errorf("%w: invalid current URL %q: %v", ErrPaginationCycle, currentURL, err)
	}
	nextParsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: invalid next URL %q: %v", ErrPaginationCycle, rawNext, err)
	}
	resolved := currentParsed.ResolveReference(nextParsed)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("%w: unsupported scheme in next URL %q", ErrPaginationCycle, resolved.String())
	}
	if !strings.EqualFold(resolved.Host, baseOrigin.Host) {
		return "", fmt.Errorf("%w: next URL %q leaves origin host %q", ErrPaginationCycle, resolved.String(), baseOrigin.Host)
	}
	if resolved.String() == currentURL {
		return "", fmt.Errorf("%w: next URL points to current page %s", ErrPaginationCycle, currentURL)
	}
	return resolved.String(), nil
}

func wrapSAPPLError(endpointPath string, err error) error {
	var httpErr *coleta.HTTPError
	if errors.As(err, &httpErr) && (httpErr.StatusCode == http.StatusNotFound || httpErr.StatusCode == http.StatusNotImplemented) {
		return &UnavailableError{
			Endpoint: endpointPath,
			Err:      err,
		}
	}
	return err
}

func validateDateRange(since, until, field string) (string, string, error) {
	normSince, err := validateOptionalDate(since, field+"_inicio")
	if err != nil {
		return "", "", err
	}
	normUntil, err := validateOptionalDate(until, field+"_fim")
	if err != nil {
		return "", "", err
	}
	if normSince != "" && normUntil != "" && normSince > normUntil {
		return "", "", fmt.Errorf("%w: %s_inicio (%s) must be <= %s_fim (%s)", ErrInvalidParams, field, normSince, field, normUntil)
	}
	return normSince, normUntil, nil
}

func validateOptionalDate(raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return "", fmt.Errorf("%w: %s must be YYYY-MM-DD, got %q", ErrInvalidParams, field, raw)
	}
	return trimmed, nil
}

func cloneFetchOptions(src coleta.FetchOptions) coleta.FetchOptions {
	out := src
	if len(src.Headers) > 0 {
		out.Headers = maps.Clone(src.Headers)
	}
	return out
}

func singleErrorIter[T any](err error) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		yield(zero, err)
	}
}
