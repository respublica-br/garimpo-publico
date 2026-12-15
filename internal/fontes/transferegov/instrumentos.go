package transferegov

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

var allowedInstrumentosFilters = []string{
	"cnpj_proponente",
	"cnpj_convenente",
	"codigo_ibge",
	"uf",
	"ano",
	"nr_convenio",
	"nr_instrumento",
	"nr_proposta",
	"cod_orgao_concedente",
	"situacao",
	"modalidade",
	"data_assinatura_inicial",
	"data_assinatura_final",
}

var allowedPropostasFilters = []string{
	"cnpj_proponente",
	"codigo_ibge",
	"uf",
	"ano",
	"nr_proposta",
	"cod_orgao_concedente",
	"situacao",
	"data_inicial",
	"data_final",
}

func (p InstrumentosParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJ)
	if err != nil {
		return nil, err
	}
	ibge, err := validateIBGE(p.CodigoIBGE)
	if err != nil {
		return nil, err
	}
	uf, err := validateUF(p.UF)
	if err != nil {
		return nil, err
	}
	if err := validateYear(p.Ano); err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(p.DataAssinaturaInicial, p.DataAssinaturaFinal)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "cnpj_proponente", cnpj)
	addIfNonEmpty(q, "codigo_ibge", ibge)
	addIfNonEmpty(q, "uf", uf)
	if p.Ano > 0 {
		q.Set("ano", strconv.Itoa(p.Ano))
	}
	addIfNonEmpty(q, "nr_convenio", p.NumeroInstrumento)
	addIfNonEmpty(q, "nr_proposta", p.NumeroProposta)
	addIfNonEmpty(q, "cod_orgao_concedente", p.CodigoOrgaoConcedente)
	addIfNonEmpty(q, "situacao", p.Situacao)
	addIfNonEmpty(q, "modalidade", p.Modalidade)
	addIfNonEmpty(q, "data_assinatura_inicial", start)
	addIfNonEmpty(q, "data_assinatura_final", end)
	return q, nil
}

func (p PropostasParams) queryValues() (url.Values, error) {
	cnpj, err := validateCNPJ(p.CNPJ)
	if err != nil {
		return nil, err
	}
	ibge, err := validateIBGE(p.CodigoIBGE)
	if err != nil {
		return nil, err
	}
	uf, err := validateUF(p.UF)
	if err != nil {
		return nil, err
	}
	if err := validateYear(p.Ano); err != nil {
		return nil, err
	}
	start, end, err := validateDateRange(p.DataInicial, p.DataFinal)
	if err != nil {
		return nil, err
	}

	q := url.Values{}
	addIfNonEmpty(q, "cnpj_proponente", cnpj)
	addIfNonEmpty(q, "codigo_ibge", ibge)
	addIfNonEmpty(q, "uf", uf)
	if p.Ano > 0 {
		q.Set("ano", strconv.Itoa(p.Ano))
	}
	addIfNonEmpty(q, "nr_proposta", p.NumeroProposta)
	addIfNonEmpty(q, "cod_orgao_concedente", p.CodigoOrgao)
	addIfNonEmpty(q, "situacao", p.Situacao)
	addIfNonEmpty(q, "data_inicial", start)
	addIfNonEmpty(q, "data_final", end)
	return q, nil
}

func (c *Client) streamInstrumentosInModule(
	ctx context.Context,
	module, endpoint string,
	params InstrumentosParams,
	fn func(Instrumento) error,
) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          module,
		Endpoint:        endpoint,
		Query:           q,
		AllowedFilters:  allowedInstrumentosFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (Instrumento, error) {
		var item Instrumento
		if err := json.Unmarshal(raw, &item); err != nil {
			return Instrumento{}, fmt.Errorf("transferegov: decode instrumento: %w", err)
		}
		item.Module = module
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord(module+":instrumento", item.NumeroInstrumento, item.ID, item.NumeroProposta)
		return item, nil
	}, fn)
}

func (c *Client) streamPropostasInModule(
	ctx context.Context,
	module, endpoint string,
	params PropostasParams,
	fn func(Proposta) error,
) (*Coverage, error) {
	q, err := params.queryValues()
	if err != nil {
		return nil, err
	}
	spec := querySpec{
		Module:          module,
		Endpoint:        endpoint,
		Query:           q,
		AllowedFilters:  allowedPropostasFilters,
		ExtraFilters:    params.ExtraFilters,
		Pagina:          params.Pagina,
		TamanhoPagina:   params.TamanhoPagina,
		MaxPages:        params.MaxPages,
		MaxResults:      params.MaxResults,
		AllowUnfiltered: params.AllowUnfiltered,
		StrictCoverage:  params.StrictCoverage,
		CacheDays:       params.CacheDays,
	}
	return paginateModule(ctx, c, spec, func(raw json.RawMessage, pageURL string) (Proposta, error) {
		var item Proposta
		if err := json.Unmarshal(raw, &item); err != nil {
			return Proposta{}, fmt.Errorf("transferegov: decode proposta: %w", err)
		}
		item.Module = module
		item.SourceURL = pageURL
		item.SourceRecord = buildSourceRecord(module+":proposta", item.NumeroProposta, item.ID)
		return item, nil
	}, fn)
}

// StreamInstrumentos streams transfer instruments (convênios and contratos de
// repasse) from GET /discricionarias/instrumentos page by page.
func (c *Client) StreamInstrumentos(ctx context.Context, params InstrumentosParams, fn func(Instrumento) error) (*Coverage, error) {
	return c.streamInstrumentosInModule(ctx, ModuleDiscricionarias, "/instrumentos", params, fn)
}

// Instrumentos queries GET /discricionarias/instrumentos across all pages
// (unless MaxPages is set) and returns all instruments with explicit Coverage.
func (c *Client) Instrumentos(ctx context.Context, params InstrumentosParams) (*InstrumentosResult, error) {
	var items []Instrumento
	cov, err := c.StreamInstrumentos(ctx, params, func(item Instrumento) error {
		items = append(items, item)
		return nil
	})
	res := &InstrumentosResult{Instrumentos: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamParcerias streams partnership instruments from GET /parcerias/parcerias
// page by page.
func (c *Client) StreamParcerias(ctx context.Context, params InstrumentosParams, fn func(Instrumento) error) (*Coverage, error) {
	return c.streamInstrumentosInModule(ctx, ModuleParcerias, "/parcerias", params, fn)
}

// Parcerias queries GET /parcerias/parcerias across all pages (unless MaxPages is set).
func (c *Client) Parcerias(ctx context.Context, params InstrumentosParams) (*InstrumentosResult, error) {
	var items []Instrumento
	cov, err := c.StreamParcerias(ctx, params, func(item Instrumento) error {
		items = append(items, item)
		return nil
	})
	res := &InstrumentosResult{Instrumentos: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamPropostas streams transfer proposals from GET /discricionarias/propostas.
func (c *Client) StreamPropostas(ctx context.Context, params PropostasParams, fn func(Proposta) error) (*Coverage, error) {
	return c.streamPropostasInModule(ctx, ModuleDiscricionarias, "/propostas", params, fn)
}

// Propostas queries GET /discricionarias/propostas across all pages.
func (c *Client) Propostas(ctx context.Context, params PropostasParams) (*PropostasResult, error) {
	var items []Proposta
	cov, err := c.StreamPropostas(ctx, params, func(item Proposta) error {
		items = append(items, item)
		return nil
	})
	res := &PropostasResult{Propostas: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// StreamPropostasParcerias streams proposals from GET /parcerias/propostas.
func (c *Client) StreamPropostasParcerias(ctx context.Context, params PropostasParams, fn func(Proposta) error) (*Coverage, error) {
	return c.streamPropostasInModule(ctx, ModuleParcerias, "/propostas", params, fn)
}

// PropostasParcerias queries GET /parcerias/propostas across all pages.
func (c *Client) PropostasParcerias(ctx context.Context, params PropostasParams) (*PropostasResult, error) {
	var items []Proposta
	cov, err := c.StreamPropostasParcerias(ctx, params, func(item Proposta) error {
		items = append(items, item)
		return nil
	})
	res := &PropostasResult{Propostas: items}
	if cov != nil {
		res.Coverage = *cov
	}
	return res, err
}

// InstrumentoPorNumero fetches a single transfer instrument by its convênio/instrument
// number from GET /discricionarias/instrumentos?nr_convenio={numero}.
func (c *Client) InstrumentoPorNumero(ctx context.Context, numero string, cacheDays int) (*InstrumentoResult, error) {
	num := strings.TrimSpace(numero)
	if num == "" {
		return nil, fmt.Errorf("%w: numero do instrumento must not be empty", ErrInvalidParams)
	}
	q := url.Values{}
	q.Set("nr_convenio", num)
	rawURL := c.baseURL + "/" + ModuleDiscricionarias + "/instrumentos?" + q.Encode()

	item, noContent, manifest, err := fetchSingleOrFirst[Instrumento](ctx, c, rawURL, cacheDays)
	if err != nil {
		return nil, err
	}
	if noContent || item == nil {
		return &InstrumentoResult{
			NoContent: true,
			SourceURL: rawURL,
			Manifest:  manifest,
		}, nil
	}
	item.Module = ModuleDiscricionarias
	item.SourceURL = rawURL
	item.SourceRecord = buildSourceRecord(ModuleDiscricionarias+":instrumento", item.NumeroInstrumento, item.ID, num)
	return &InstrumentoResult{
		Instrumento: item,
		SourceURL:   rawURL,
		Manifest:    manifest,
	}, nil
}

func fetchSingleOrFirst[T any](ctx context.Context, c *Client, rawURL string, cacheDays int) (*T, bool, coleta.Manifest, error) {
	body, noContent, manifest, err := c.fetchRaw(ctx, rawURL, cacheDays)
	if err != nil {
		return nil, false, coleta.Manifest{}, err
	}
	if noContent {
		return nil, true, manifest, nil
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return nil, true, manifest, nil
	}
	if trimmed[0] == '[' {
		var list []T
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, false, manifest, fmt.Errorf("transferegov: invalid JSON array from %s: %w", rawURL, err)
		}
		if len(list) == 0 {
			return nil, true, manifest, nil
		}
		return &list[0], false, manifest, nil
	}
	if trimmed[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, false, manifest, fmt.Errorf("transferegov: invalid JSON object from %s: %w", rawURL, err)
		}
		for _, key := range []string{"data", "registros", "items", "resultado"} {
			if rawList, ok := obj[key]; ok {
				rt := bytes.TrimSpace(rawList)
				if len(rt) == 0 || bytes.Equal(rt, []byte("null")) {
					return nil, true, manifest, nil
				}
				var list []T
				if err := json.Unmarshal(rt, &list); err != nil {
					return nil, false, manifest, fmt.Errorf("transferegov: invalid %s array from %s: %w", key, rawURL, err)
				}
				if len(list) == 0 {
					return nil, true, manifest, nil
				}
				return &list[0], false, manifest, nil
			}
		}
		var item T
		if err := json.Unmarshal(trimmed, &item); err != nil {
			return nil, false, manifest, fmt.Errorf("transferegov: invalid JSON object from %s: %w", rawURL, err)
		}
		return &item, false, manifest, nil
	}
	return nil, false, manifest, fmt.Errorf("transferegov: unexpected JSON token %q from %s", trimmed[:1], rawURL)
}
