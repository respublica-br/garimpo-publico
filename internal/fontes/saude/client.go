// Package saude provides an auditable Go client for OpenDataSUS / CNES
// (apidadosabertos.saude.gov.br) and a streaming CSV parser for DATASUS/CNES
// tabular datasets, backed by github.com/respublica-br/garimpo-publico/internal/fontes/coleta.
package saude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	// DefaultBaseURL is the base URL for the OpenDataSUS REST API.
	DefaultBaseURL = "https://apidadosabertos.saude.gov.br"

	// DefaultPageSize is the default limit per page used when querying /cnes/estabelecimentos.
	DefaultPageSize = 20
)

// Option configures a Client during construction via NewClient.
type Option func(*Client)

// WithBaseURL overrides the OpenDataSUS API base URL (useful for httptest/coletatest).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

// WithPageSize sets the default page size (limit) used during automatic pagination.
func WithPageSize(n int) Option {
	return func(c *Client) {
		if n > 0 {
			c.pageSize = n
		}
	}
}

// Client accesses OpenDataSUS / CNES endpoints and remote CSV resources through
// an auditable *coleta.Client.
type Client struct {
	httpClient *coleta.Client
	baseURL    string
	pageSize   int
}

// NewClient constructs a Client backed by httpClient.
func NewClient(httpClient *coleta.Client, opts ...Option) *Client {
	c := &Client{
		httpClient: httpClient,
		baseURL:    DefaultBaseURL,
		pageSize:   DefaultPageSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) ensureReady() error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	return nil
}

// Estabelecimentos queries /cnes/estabelecimentos with automatic offset-based
// pagination, preserving 6- and 7-digit IBGE codes and per-page coleta.Manifest
// provenance.
func (c *Client) Estabelecimentos(ctx context.Context, params EstabelecimentosParams) (*EstabelecimentosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	ibgeRaw := strings.TrimSpace(params.CodigoIBGE)
	ufRaw := strings.TrimSpace(params.UF)
	if ibgeRaw == "" && ufRaw == "" && !params.AllowUnfiltered {
		return nil, ErrEmptyFilter
	}

	baseQuery := url.Values{}
	if ibgeRaw != "" {
		c6, c7, err := NormalizeIBGE(ibgeRaw)
		if err != nil {
			return nil, err
		}
		if params.PreserveIBGE7Query && c7 != "" {
			baseQuery.Set("codigo_municipio", c7)
		} else {
			baseQuery.Set("codigo_municipio", c6)
		}
	}
	if ufRaw != "" {
		ufCode, _, err := NormalizeUF(ufRaw)
		if err != nil {
			return nil, err
		}
		baseQuery.Set("codigo_uf", ufCode)
	}
	if params.CodigoTipoUnidade > 0 {
		baseQuery.Set("codigo_tipo_unidade", strconv.Itoa(params.CodigoTipoUnidade))
	}

	limit := params.Limit
	if limit <= 0 {
		limit = c.pageSize
	}
	offset := params.Offset
	if offset < 0 {
		offset = 0
	}

	result := &EstabelecimentosResult{}
	pagesFetched := 0

	for {
		q := cloneValues(baseQuery)
		q.Set("limit", strconv.Itoa(limit))
		q.Set("offset", strconv.Itoa(offset))

		pageURL := fmt.Sprintf("%s/cnes/estabelecimentos?%s", c.baseURL, q.Encode())
		var raw json.RawMessage
		manifest, err := c.httpClient.GetJSON(ctx, pageURL, params.FetchOptions, &raw)
		if err != nil {
			return nil, err
		}

		items, err := decodeEstabelecimentosPayload(raw)
		if err != nil {
			return nil, fmt.Errorf("saude: decode estabelecimentos from %s: %w", pageURL, err)
		}

		manifestCopy := manifest
		for i, item := range items {
			recID := fallbackRecordID(item.CodigoCNES.String(), offset, i)
			result.Estabelecimentos = append(result.Estabelecimentos, item.toEstabelecimento(pageURL, recID, &manifestCopy))
		}
		result.Manifests = append(result.Manifests, manifestCopy)
		result.SourceURLs = append(result.SourceURLs, pageURL)
		pagesFetched++

		if len(items) < limit {
			break
		}
		if params.MaxPages > 0 && pagesFetched >= params.MaxPages {
			break
		}
		offset += limit
	}

	return result, nil
}

// EstabelecimentosPorMunicipio fetches all CNES establishments for an IBGE
// municipality code (6 or 7 digits).
func (c *Client) EstabelecimentosPorMunicipio(ctx context.Context, codigoIBGE string, opts coleta.FetchOptions) (*EstabelecimentosResult, error) {
	return c.Estabelecimentos(ctx, EstabelecimentosParams{
		CodigoIBGE:   codigoIBGE,
		FetchOptions: opts,
	})
}

// EstabelecimentosPorUF fetches all CNES establishments for a Brazilian state
// (2-letter UF abbreviation or 2-digit IBGE state code).
func (c *Client) EstabelecimentosPorUF(ctx context.Context, uf string, opts coleta.FetchOptions) (*EstabelecimentosResult, error) {
	return c.Estabelecimentos(ctx, EstabelecimentosParams{
		UF:           uf,
		FetchOptions: opts,
	})
}

// EstabelecimentoPorCNES fetches a single establishment from /cnes/estabelecimentos/{codigo_cnes}.
func (c *Client) EstabelecimentoPorCNES(ctx context.Context, codigoCNES string, opts coleta.FetchOptions) (*EstabelecimentoResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	normalizedCNES, err := NormalizeCNES(codigoCNES)
	if err != nil {
		return nil, err
	}

	rawURL := fmt.Sprintf("%s/cnes/estabelecimentos/%s", c.baseURL, normalizedCNES)
	var raw json.RawMessage
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &raw)
	if err != nil {
		return nil, err
	}

	item, err := decodeSingleEstabelecimentoPayload(raw)
	if err != nil {
		return nil, fmt.Errorf("saude: decode estabelecimento %s from %s: %w", normalizedCNES, rawURL, err)
	}

	manifestCopy := manifest
	recID := fallbackRecordID(item.CodigoCNES.String(), 0, 0)
	if recID == "offset:0:1" {
		recID = "cnes:" + normalizedCNES
	}
	est := item.toEstabelecimento(rawURL, recID, &manifestCopy)
	if est.CodigoCNES == "" {
		est.CodigoCNES = normalizedCNES
	}

	return &EstabelecimentoResult{
		Estabelecimento: est,
		Manifest:        manifestCopy,
		SourceURL:       rawURL,
	}, nil
}

// FetchEstabelecimentosCSV fetches a DATASUS/CNES CSV resource through coleta.Client
// (enabling SHA-256 caching, conditional revalidation, retries, and rate limiting)
// and streams parsed establishments to fn with coleta.Manifest provenance attached.
func (c *Client) FetchEstabelecimentosCSV(
	ctx context.Context,
	csvURL string,
	fetchOpts coleta.FetchOptions,
	fn func(Estabelecimento) error,
	csvOpts ...CSVOption,
) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("saude: callback function must not be nil")
	}

	resp, err := c.httpClient.Get(ctx, csvURL, fetchOpts)
	if err != nil {
		return coleta.Manifest{}, err
	}

	manifest := resp.Manifest
	if err := StreamEstabelecimentosCSV(ctx, bytes.NewReader(resp.Body), &manifest, fn, csvOpts...); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func decodeEstabelecimentosPayload(raw json.RawMessage) ([]apiEstabelecimento, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var items []apiEstabelecimento
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		return items, nil
	}

	var envelope struct {
		Estabelecimentos []apiEstabelecimento `json:"estabelecimentos"`
		Data             []apiEstabelecimento `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, err
	}
	if envelope.Estabelecimentos != nil {
		return envelope.Estabelecimentos, nil
	}
	return envelope.Data, nil
}

func decodeSingleEstabelecimentoPayload(raw json.RawMessage) (apiEstabelecimento, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return apiEstabelecimento{}, fmt.Errorf("empty JSON payload")
	}

	var wrapper struct {
		Estabelecimento  *apiEstabelecimento  `json:"estabelecimento"`
		Estabelecimentos []apiEstabelecimento `json:"estabelecimentos"`
	}
	if trimmed[0] == '{' {
		if err := json.Unmarshal(trimmed, &wrapper); err == nil {
			if wrapper.Estabelecimento != nil {
				return *wrapper.Estabelecimento, nil
			}
			if len(wrapper.Estabelecimentos) > 0 {
				return wrapper.Estabelecimentos[0], nil
			}
		}
	}

	var single apiEstabelecimento
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return apiEstabelecimento{}, err
	}
	return single, nil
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
