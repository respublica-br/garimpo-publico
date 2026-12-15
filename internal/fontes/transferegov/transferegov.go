// Package transferegov provides a Go client for the Brazilian Federal
// Transferegov.br Open Data APIs (https://api-publica.transferegov.gestao.gov.br/),
// covering Transferências Especiais (Emendas Pix), Gestão de Parcerias,
// Transferências Discricionárias e Legais (convênios e contratos de repasse),
// Fundo a Fundo, and Termos de Execução Descentralizada (TED).
//
// All requests run over an auditable *coleta.Client, preserving coleta.Manifest
// provenance, explicit Coverage reporting, local filter allowlist validation
// (preventing silent unfiltered full-table 200 responses), and exact integer
// centavos (int64) monetary parsing.
package transferegov

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the unified Transferegov Open Data API base URL.
	DefaultBaseURL = "https://api-publica.transferegov.gestao.gov.br"

	// ModuleEspeciais is the module path for Transferências Especiais (Emendas Pix).
	ModuleEspeciais = "especiais"

	// ModuleParcerias is the module path for Gestão de Parcerias.
	ModuleParcerias = "parcerias"

	// ModuleDiscricionarias is the module path for Transferências Discricionárias e Legais.
	ModuleDiscricionarias = "discricionarias"

	// ModuleFundoAFundo is the module path for Transferências Fundo a Fundo.
	ModuleFundoAFundo = "fundoafundo"

	// ModuleTED is the module path for Termo de Execução Descentralizada.
	ModuleTED = "ted"

	// DefaultPageSize is the reported page size (200 rows) for especiais,
	// parcerias, and discricionarias modules.
	DefaultPageSize = 200

	// DefaultBulkPageSize is the reported page size (1000 rows) for fundoafundo
	// and ted modules.
	DefaultBulkPageSize = 1000

	// DefaultUserAgent is the default User-Agent header sent by the client.
	DefaultUserAgent = "respublica-br-transferegov/0.1"
)

var supportedModules = map[string]bool{
	ModuleEspeciais:       true,
	ModuleParcerias:       true,
	ModuleDiscricionarias: true,
	ModuleFundoAFundo:     true,
	ModuleTED:             true,
}

// Client accesses the five Transferegov.br Open Data API modules using an
// underlying auditable *coleta.Client.
type Client struct {
	httpClient    *coleta.Client
	baseURL       string
	pageSize      int
	bulkPageSize  int
	requireFilter bool
	maxResults    int
	userAgent     string
}

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the Transferegov Open Data API base URL (commonly used
// in tests with httptest.Server or coletatest.NewFixtureServer).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithPageSize overrides the default page size for standard modules
// (especiais, parcerias, discricionarias; default 200).
func WithPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.pageSize = n
		}
	}
}

// WithBulkPageSize overrides the default page size for fundoafundo and ted
// modules (default 1000).
func WithBulkPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.bulkPageSize = n
		}
	}
}

// WithRequireFilter enables or disables rejecting paginated queries that provide
// zero filter parameters (default true, unless AllowUnfiltered is set on a query).
func WithRequireFilter(require bool) Option {
	return func(c *Client) {
		c.requireFilter = require
	}
}

// WithMaxResults sets an optional safety cap on total/accumulated records per
// query to detect silent full-table dumps when the API ignores a filter.
// Zero disables the cap.
func WithMaxResults(n int) Option {
	return func(c *Client) {
		if n >= 0 {
			c.maxResults = n
		}
	}
}

// WithUserAgent sets an explicit User-Agent header sent on outbound requests.
func WithUserAgent(ua string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimSpace(ua); trimmed != "" {
			c.userAgent = trimmed
		}
	}
}

// NewClient constructs a Client backed by httpClient. It panics if httpClient is nil.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	if httpClient == nil {
		panic("transferegov: httpClient must not be nil")
	}
	c := &Client{
		httpClient:    httpClient,
		baseURL:       DefaultBaseURL,
		pageSize:      DefaultPageSize,
		bulkPageSize:  DefaultBulkPageSize,
		requireFilter: true,
		userAgent:     DefaultUserAgent,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) validateBaseURL() error {
	u, err := url.Parse(c.baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: invalid baseURL %q", ErrInvalidParams, c.baseURL)
	}
	host := strings.ToLower(u.Hostname())
	if host == "api.transferegov.gestao.gov.br" {
		return fmt.Errorf("%w: %s", ErrDeprecatedHost, host)
	}
	return nil
}

func (c *Client) defaultPageSizeForModule(module string) int {
	if module == ModuleFundoAFundo || module == ModuleTED {
		return c.bulkPageSize
	}
	return c.pageSize
}

func (c *Client) fetchRaw(ctx context.Context, rawURL string, cacheDays int) ([]byte, bool, coleta.Manifest, error) {
	if err := c.validateBaseURL(); err != nil {
		return nil, false, coleta.Manifest{}, err
	}
	var headers map[string]string
	if c.userAgent != "" {
		headers = map[string]string{"User-Agent": c.userAgent}
	}
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{
		CacheDays: cacheDays,
		Accept:    "application/json",
		Headers:   headers,
	})
	if err != nil {
		return nil, false, coleta.Manifest{}, err
	}
	if resp.Manifest.HTTPStatus == http.StatusNoContent || len(bytes.TrimSpace(resp.Body)) == 0 {
		return nil, true, resp.Manifest, nil
	}
	if looksLikeHTML(resp.Body) {
		return nil, false, resp.Manifest, fmt.Errorf("%w: %s", coleta.ErrUnexpectedHTML, rawURL)
	}
	return resp.Body, false, resp.Manifest, nil
}

type pageEnvelope struct {
	Items            []json.RawMessage
	TotalRegistros   *int
	TotalPaginas     *int
	PaginasRestantes *int
	Empty            bool
	HasNextSignal    *bool
}

func decodePagePayload(body []byte) (pageEnvelope, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return pageEnvelope{Empty: true}, nil
	}
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return pageEnvelope{}, fmt.Errorf("transferegov: invalid JSON array: %w", err)
		}
		return pageEnvelope{
			Items: items,
			Empty: len(items) == 0,
		}, nil
	}
	if trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return pageEnvelope{}, fmt.Errorf("transferegov: invalid JSON object: %w", err)
		}
		var env pageEnvelope
		var foundList bool
		for _, key := range []string{"data", "registros", "items", "resultado"} {
			raw, ok := obj[key]
			if !ok {
				continue
			}
			rt := bytes.TrimSpace(raw)
			if len(rt) == 0 || bytes.Equal(rt, []byte("null")) {
				foundList = true
				continue
			}
			if err := json.Unmarshal(rt, &env.Items); err != nil {
				return pageEnvelope{}, fmt.Errorf("transferegov: invalid %s array: %w", key, err)
			}
			foundList = true
			break
		}
		if !foundList {
			return pageEnvelope{}, errors.New("transferegov: JSON envelope missing expected list key (data/registros/items)")
		}

		env.TotalRegistros = decodeOptionalInt(obj, "totalRegistros", "total_registros", "totalRegistrosConsulta", "total", "count")
		env.TotalPaginas = decodeOptionalInt(obj, "totalPaginas", "total_paginas")
		env.PaginasRestantes = decodeOptionalInt(obj, "paginasRestantes", "paginas_restantes")

		if rawEmpty, ok := obj["empty"]; ok {
			var b bool
			if err := json.Unmarshal(rawEmpty, &b); err == nil {
				env.Empty = b
			}
		}
		if len(env.Items) == 0 {
			env.Empty = true
		}

		if rawLinks, ok := obj["links"]; ok {
			rt := bytes.TrimSpace(rawLinks)
			if len(rt) > 0 && rt[0] == '{' {
				var links map[string]json.RawMessage
				if err := json.Unmarshal(rt, &links); err == nil {
					if nextRaw, hasKey := links["next"]; hasKey {
						var nextStr string
						if err := json.Unmarshal(nextRaw, &nextStr); err == nil && strings.TrimSpace(nextStr) != "" {
							sig := true
							env.HasNextSignal = &sig
						} else {
							sig := false
							env.HasNextSignal = &sig
						}
					}
				}
			}
		}
		return env, nil
	}
	return pageEnvelope{}, fmt.Errorf("transferegov: unexpected JSON token %q", trimmed[:1])
}

func decodeOptionalInt(obj map[string]json.RawMessage, keys ...string) *int {
	for _, k := range keys {
		raw, ok := obj[k]
		if !ok {
			continue
		}
		rt := bytes.TrimSpace(raw)
		if len(rt) == 0 || bytes.Equal(rt, []byte("null")) {
			continue
		}
		var n int
		if err := json.Unmarshal(rt, &n); err == nil {
			return &n
		}
	}
	return nil
}

type querySpec struct {
	Module          string
	Endpoint        string
	Query           url.Values
	AllowedFilters  []string
	ExtraFilters    map[string]string
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	StrictCoverage  bool
	CacheDays       int
}

func (c *Client) prepareQuery(spec querySpec) (url.Values, error) {
	if !supportedModules[spec.Module] {
		return nil, fmt.Errorf("%w: unsupported module %q", ErrInvalidParams, spec.Module)
	}
	endpoint := strings.TrimSpace(spec.Endpoint)
	if endpoint == "" {
		return nil, fmt.Errorf("%w: endpoint must not be empty", ErrInvalidParams)
	}
	if err := c.validateBaseURL(); err != nil {
		return nil, err
	}

	q := cloneValues(spec.Query)
	if err := mergeExtraFilters(spec.Module+"/"+strings.TrimPrefix(endpoint, "/"), q, spec.ExtraFilters, spec.AllowedFilters); err != nil {
		return nil, err
	}

	if c.requireFilter && !spec.AllowUnfiltered && len(q) == 0 {
		return nil, fmt.Errorf("%w: at least one filter is required for %s/%s (set AllowUnfiltered to override)",
			ErrInvalidParams, spec.Module, strings.TrimPrefix(endpoint, "/"))
	}
	return q, nil
}

func paginateModule[T any](
	ctx context.Context,
	c *Client,
	spec querySpec,
	decodeItem func(raw json.RawMessage, pageURL string) (T, error),
	onItem func(item T) error,
) (*Coverage, error) {
	q, err := c.prepareQuery(spec)
	if err != nil {
		return nil, err
	}

	startPage := spec.Pagina
	if startPage <= 0 {
		startPage = 1
	}
	pageSize := spec.TamanhoPagina
	if pageSize <= 0 {
		pageSize = c.defaultPageSizeForModule(spec.Module)
	}
	maxResults := c.maxResults
	if spec.MaxResults > 0 {
		maxResults = spec.MaxResults
	}

	endpointPath := "/" + strings.TrimPrefix(spec.Endpoint, "/")
	fullEndpoint := c.baseURL + "/" + spec.Module + endpointPath

	cov := &Coverage{
		Module:   spec.Module,
		Endpoint: endpointPath,
	}

	visited := make(map[string]bool)
	page := startPage
	morePagesRemain := false

	for {
		pq := cloneValues(q)
		pq.Set("pagina", strconv.Itoa(page))
		pq.Set("tamanho_da_pagina", strconv.Itoa(pageSize))
		pageURL := fullEndpoint + "?" + pq.Encode()

		if visited[pageURL] {
			cov.Complete = false
			cov.Partial = true
			cov.PartialReason = "pagination_cycle_detected"
			return cov, fmt.Errorf("%w: %s", ErrPaginationCycle, pageURL)
		}
		visited[pageURL] = true

		body, noContent, manifest, err := c.fetchRaw(ctx, pageURL, spec.CacheDays)
		if err != nil {
			if cov.PagesFetched > 0 {
				cov.Complete = false
				cov.Partial = true
				cov.PartialReason = err.Error()
			}
			return cov, err
		}
		cov.Manifests = append(cov.Manifests, manifest)

		if noContent {
			if cov.PagesFetched == 0 {
				cov.NoContent = true
				cov.Complete = true
			} else if cov.Expected != nil && cov.Retrieved < *cov.Expected {
				morePagesRemain = true
			}
			break
		}

		env, err := decodePagePayload(body)
		if err != nil {
			if cov.PagesFetched > 0 {
				cov.Complete = false
				cov.Partial = true
				cov.PartialReason = err.Error()
			}
			return cov, fmt.Errorf("%s: %w", pageURL, err)
		}

		cov.PagesFetched++
		if env.TotalRegistros != nil {
			v := *env.TotalRegistros
			if cov.Expected == nil || v > *cov.Expected {
				cov.Expected = &v
			}
		}
		if env.TotalPaginas != nil && *env.TotalPaginas > cov.TotalPages {
			cov.TotalPages = *env.TotalPaginas
		}

		if maxResults > 0 && cov.Expected != nil && *cov.Expected > maxResults {
			cov.Complete = false
			cov.Partial = true
			cov.PartialReason = fmt.Sprintf("expected %d exceeds maxResults %d", *cov.Expected, maxResults)
			return cov, fmt.Errorf("%w: %s/%s reported %d records (maxResults=%d)",
				ErrUnfilteredDump, spec.Module, endpointPath, *cov.Expected, maxResults)
		}

		for _, rawItem := range env.Items {
			item, err := decodeItem(rawItem, pageURL)
			if err != nil {
				return cov, err
			}
			if onItem != nil {
				if err := onItem(item); err != nil {
					return cov, err
				}
			}
			cov.Retrieved++
			if maxResults > 0 && cov.Retrieved > maxResults {
				cov.Complete = false
				cov.Partial = true
				cov.PartialReason = fmt.Sprintf("retrieved exceeded maxResults %d", maxResults)
				return cov, fmt.Errorf("%w: %s/%s returned >%d records",
					ErrUnfilteredDump, spec.Module, endpointPath, maxResults)
			}
		}

		pageHasMore := pageHasMoreRecords(env, page, pageSize, cov.Retrieved)
		if !pageHasMore {
			morePagesRemain = false
			break
		}
		if spec.MaxPages > 0 && cov.PagesFetched >= spec.MaxPages {
			morePagesRemain = true
			break
		}
		if env.Empty || len(env.Items) == 0 {
			morePagesRemain = cov.Expected != nil && cov.Retrieved < *cov.Expected
			break
		}

		page++
	}

	if cov.Expected != nil && cov.Retrieved < *cov.Expected {
		cov.Complete = false
		cov.Partial = true
		if spec.MaxPages > 0 && cov.PagesFetched >= spec.MaxPages && morePagesRemain {
			cov.PartialReason = "max_pages_limit_reached"
			if spec.StrictCoverage {
				return cov, &PartialCoverageError{
					Module:    spec.Module,
					Endpoint:  endpointPath,
					Expected:  cov.Expected,
					Retrieved: cov.Retrieved,
					Reason:    cov.PartialReason,
				}
			}
			return cov, nil
		}
		cov.PartialReason = fmt.Sprintf("retrieved %d of %d expected records", cov.Retrieved, *cov.Expected)
		return cov, &PartialCoverageError{
			Module:    spec.Module,
			Endpoint:  endpointPath,
			Expected:  cov.Expected,
			Retrieved: cov.Retrieved,
			Reason:    cov.PartialReason,
		}
	}

	if morePagesRemain {
		cov.Complete = false
		cov.Partial = true
		cov.PartialReason = "max_pages_limit_reached"
		if spec.StrictCoverage {
			return cov, &PartialCoverageError{
				Module:    spec.Module,
				Endpoint:  endpointPath,
				Expected:  cov.Expected,
				Retrieved: cov.Retrieved,
				Reason:    cov.PartialReason,
			}
		}
		return cov, nil
	}

	cov.Complete = true
	cov.Partial = false
	return cov, nil
}

func pageHasMoreRecords(env pageEnvelope, page, pageSize, retrievedSoFar int) bool {
	if env.Empty || len(env.Items) == 0 {
		return false
	}
	if env.PaginasRestantes != nil {
		return *env.PaginasRestantes > 0
	}
	if env.TotalPaginas != nil {
		return page < *env.TotalPaginas
	}
	if env.HasNextSignal != nil {
		return *env.HasNextSignal
	}
	if env.TotalRegistros != nil {
		return retrievedSoFar < *env.TotalRegistros
	}
	return len(env.Items) >= pageSize
}

func mergeExtraFilters(endpoint string, q url.Values, extra map[string]string, allowed []string) error {
	if len(extra) == 0 {
		return nil
	}
	allowSet := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		allowSet[k] = true
	}
	for rawKey, rawVal := range extra {
		key := strings.TrimSpace(rawKey)
		if key == "" || !allowSet[key] {
			return &unknownFilterError{Endpoint: endpoint, Key: rawKey}
		}
		if val := strings.TrimSpace(rawVal); val != "" {
			q.Set(key, val)
		}
	}
	return nil
}

func cloneValues(src url.Values) url.Values {
	dst := make(url.Values, len(src)+2)
	for k, v := range src {
		cp := make([]string, len(v))
		copy(cp, v)
		dst[k] = cp
	}
	return dst
}

func validateCNPJ(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	digits := sanitizeDigits(trimmed)
	if len(digits) != 14 {
		return "", fmt.Errorf("%w: cnpj must have 14 digits, got %q", ErrInvalidParams, raw)
	}
	return digits, nil
}

func validateIBGE(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	digits := sanitizeDigits(trimmed)
	if len(digits) != 6 && len(digits) != 7 {
		return "", fmt.Errorf("%w: codigo_ibge must have 6 or 7 digits, got %q", ErrInvalidParams, raw)
	}
	return digits, nil
}

func validateUF(raw string) (string, error) {
	uf := strings.ToUpper(strings.TrimSpace(raw))
	if uf == "" {
		return "", nil
	}
	if len(uf) != 2 || uf[0] < 'A' || uf[0] > 'Z' || uf[1] < 'A' || uf[1] > 'Z' {
		return "", fmt.Errorf("%w: uf must be 2 ASCII letters, got %q", ErrInvalidParams, raw)
	}
	return uf, nil
}

func validateYear(ano int) error {
	if ano == 0 {
		return nil
	}
	if ano < 1990 || ano > 2100 {
		return fmt.Errorf("%w: ano must be between 1990 and 2100, got %d", ErrInvalidParams, ano)
	}
	return nil
}

func normalizeDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	compact := strings.ReplaceAll(s, "-", "")
	if len(compact) != 8 {
		return "", fmt.Errorf("%w: invalid date %q (expected YYYY-MM-DD or YYYYMMDD)", ErrInvalidDateRange, raw)
	}
	t, err := time.Parse("20060102", compact)
	if err != nil {
		return "", fmt.Errorf("%w: invalid date %q: %v", ErrInvalidDateRange, raw, err)
	}
	return t.Format("2006-01-02"), nil
}

func validateDateRange(startRaw, endRaw string) (string, string, error) {
	start, err := normalizeDate(startRaw)
	if err != nil {
		return "", "", err
	}
	end, err := normalizeDate(endRaw)
	if err != nil {
		return "", "", err
	}
	if start != "" && end != "" && start > end {
		return "", "", fmt.Errorf("%w: dataInicial %s > dataFinal %s", ErrInvalidDateRange, start, end)
	}
	return start, end, nil
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func buildSourceRecord(prefix string, candidates ...string) string {
	id := firstNonEmpty(candidates...)
	if id == "" {
		return ""
	}
	return prefix + ":" + id
}
