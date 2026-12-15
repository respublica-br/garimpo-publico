package cienciacultura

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

const defaultSALICLimit = 100

// halLink handles HAL _links values encoded either as a plain URL string or as {"href": "..."}.
type halLink string

func (l *halLink) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*l = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*l = halLink(strings.TrimSpace(s))
		return nil
	}
	var obj struct {
		Href string `json:"href"`
	}
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return err
	}
	*l = halLink(strings.TrimSpace(obj.Href))
	return nil
}

// flexInt handles SALIC integer fields that may arrive as JSON numbers or numeric strings.
type flexInt int

func (fi *flexInt) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*fi = 0
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" || isSentinel(s) {
			*fi = 0
			return nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		*fi = flexInt(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return err
	}
	*fi = flexInt(n)
	return nil
}

type salicPageEnvelope[E any] struct {
	Links    map[string]halLink `json:"_links"`
	Embedded E                  `json:"_embedded"`
	Total    int                `json:"total"`
	Count    int                `json:"count"`
	Offset   int                `json:"offset"`
	Limit    int                `json:"limit"`
}

type salicProjetosEmbedded struct {
	Projetos []rawProjetoSALIC `json:"projetos"`
}

type salicIncentivadoresEmbedded struct {
	Incentivadores []rawIncentivadorSALIC `json:"incentivadores"`
}

type rawProjetoSALIC struct {
	PRONAC          string  `json:"PRONAC"`
	Nome            string  `json:"nome"`
	Proponente      string  `json:"proponente"`
	CGCCPF          string  `json:"cgccpf"`
	UF              string  `json:"UF"`
	Municipio       string  `json:"municipio"`
	Area            string  `json:"area"`
	Segmento        string  `json:"segmento"`
	Mecanismo       string  `json:"mecanismo"`
	Enquadramento   string  `json:"enquadramento"`
	Situacao        string  `json:"situacao"`
	AnoProjeto      flexInt `json:"ano_projeto"`
	DataInicio      string  `json:"data_inicio"`
	DataTermino     string  `json:"data_termino"`
	ValorSolicitado Money   `json:"valor_solicitado"`
	ValorAprovado   Money   `json:"valor_aprovado"`
	ValorCaptado    Money   `json:"valor_captado"`
	ValorProjeto    Money   `json:"valor_projeto"`
	ValorProposta   Money   `json:"valor_proposta"`
}

func (r rawProjetoSALIC) toProjeto(pageURL string, manifest *coleta.Manifest) ProjetoSALIC {
	ano := int(r.AnoProjeto)
	return ProjetoSALIC{
		PRONAC:               CleanField(r.PRONAC),
		Nome:                 CleanField(r.Nome),
		Proponente:           CleanField(r.Proponente),
		CGCCPF:               normalizeDocument(r.CGCCPF),
		UF:                   strings.ToUpper(CleanField(r.UF)),
		Municipio:            CleanField(r.Municipio),
		Area:                 CleanField(r.Area),
		Segmento:             CleanField(r.Segmento),
		Mecanismo:            CleanField(r.Mecanismo),
		Enquadramento:        CleanField(r.Enquadramento),
		Situacao:             CleanField(r.Situacao),
		AnoProjeto:           ano,
		DataInicio:           CleanField(r.DataInicio),
		DataTermino:          CleanField(r.DataTermino),
		ValorSolicitadoCents: r.ValorSolicitado.Cents,
		ValorAprovadoCents:   r.ValorAprovado.Cents,
		ValorCaptadoCents:    r.ValorCaptado.Cents,
		ValorProjetoCents:    r.ValorProjeto.Cents,
		ValorPropostaCents:   r.ValorProposta.Cents,
		Proveniencia: Proveniencia{
			Fonte:     string(FonteSALIC),
			Conjunto:  "projetos",
			Exercicio: ano,
			SourceURL: pageURL,
			Manifest:  manifest,
		},
	}
}

type rawIncentivadorSALIC struct {
	CGCCPF      string `json:"cgccpf"`
	Nome        string `json:"nome"`
	TipoPessoa  string `json:"tipo_pessoa"`
	UF          string `json:"UF"`
	Municipio   string `json:"municipio"`
	Responsavel string `json:"responsavel"`
	TotalDoado  Money  `json:"total_doado"`
}

func (r rawIncentivadorSALIC) toIncentivador(pageURL string, manifest *coleta.Manifest) IncentivadorSALIC {
	return IncentivadorSALIC{
		CGCCPF:          normalizeDocument(r.CGCCPF),
		Nome:            CleanField(r.Nome),
		TipoPessoa:      strings.ToLower(CleanField(r.TipoPessoa)),
		UF:              strings.ToUpper(CleanField(r.UF)),
		Municipio:       CleanField(r.Municipio),
		Responsavel:     CleanField(r.Responsavel),
		TotalDoadoCents: r.TotalDoado.Cents,
		Proveniencia: Proveniencia{
			Fonte:     string(FonteSALIC),
			Conjunto:  "incentivadores",
			SourceURL: pageURL,
			Manifest:  manifest,
		},
	}
}

// ProjetosURL builds the SALIC GET /projetos URL for the given query using the client's base URL.
func (c *Client) ProjetosURL(query ProjetosQuery) (string, error) {
	return buildSALICProjetosURL(c.SALICBaseURL(), query)
}

func buildSALICProjetosURL(baseURL string, query ProjetosQuery) (string, error) {
	if query.Limit < 0 || query.Offset < 0 || query.MaxPages < 0 || query.AnoProjeto < 0 {
		return "", fmt.Errorf("%w: negative pagination or year parameter", ErrInvalidParams)
	}
	limit := query.Limit
	if limit == 0 {
		limit = defaultSALICLimit
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	if query.Offset > 0 {
		params.Set("offset", strconv.Itoa(query.Offset))
	}
	setOptionalParam(params, "PRONAC", query.PRONAC)
	setOptionalParam(params, "nome", query.Nome)
	setOptionalParam(params, "proponente", query.Proponente)
	if doc := normalizeDocument(query.CGCCPF); doc != "" {
		params.Set("cgccpf", doc)
	}
	if uf := strings.ToUpper(strings.TrimSpace(query.UF)); uf != "" {
		params.Set("UF", uf)
	}
	setOptionalParam(params, "municipio", query.Municipio)
	setOptionalParam(params, "area", query.Area)
	setOptionalParam(params, "segmento", query.Segmento)
	setOptionalParam(params, "mecanismo", query.Mecanismo)
	setOptionalParam(params, "enquadramento", query.Enquadramento)
	setOptionalParam(params, "situacao", query.Situacao)
	if query.AnoProjeto > 0 {
		params.Set("ano_projeto", strconv.Itoa(query.AnoProjeto))
	}

	return strings.TrimRight(baseURL, "/") + "/projetos?" + params.Encode(), nil
}

// IncentivadoresURL builds the SALIC GET /incentivadores URL for the given query using the client's base URL.
func (c *Client) IncentivadoresURL(query IncentivadoresQuery) (string, error) {
	return buildSALICIncentivadoresURL(c.SALICBaseURL(), query)
}

func buildSALICIncentivadoresURL(baseURL string, query IncentivadoresQuery) (string, error) {
	if query.Limit < 0 || query.Offset < 0 || query.MaxPages < 0 {
		return "", fmt.Errorf("%w: negative pagination parameter", ErrInvalidParams)
	}
	limit := query.Limit
	if limit == 0 {
		limit = defaultSALICLimit
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	if query.Offset > 0 {
		params.Set("offset", strconv.Itoa(query.Offset))
	}
	if doc := normalizeDocument(query.CGCCPF); doc != "" {
		params.Set("cgccpf", doc)
	}
	setOptionalParam(params, "nome", query.Nome)
	setOptionalParam(params, "tipo_pessoa", strings.ToLower(strings.TrimSpace(query.TipoPessoa)))
	if uf := strings.ToUpper(strings.TrimSpace(query.UF)); uf != "" {
		params.Set("UF", uf)
	}
	setOptionalParam(params, "municipio", query.Municipio)
	setOptionalParam(params, "PRONAC", query.PRONAC)

	return strings.TrimRight(baseURL, "/") + "/incentivadores?" + params.Encode(), nil
}

// StreamProjetos automatically paginates GET /projetos and invokes fn for each ProjetoSALIC,
// returning one coleta.Manifest per fetched page.
func (c *Client) StreamProjetos(ctx context.Context, query ProjetosQuery, fn func(ProjetoSALIC) error) ([]coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	startURL, err := c.ProjetosURL(query)
	if err != nil {
		return nil, err
	}
	manifests, _, err := paginateSALIC(
		ctx,
		c.httpClient,
		startURL,
		query.MaxPages,
		query.Offset,
		coleta.FetchOptions{CacheDays: maxInt(0, query.CacheDays)},
		func(pageURL string, manifest *coleta.Manifest, env salicPageEnvelope[salicProjetosEmbedded]) (int, error) {
			for _, raw := range env.Embedded.Projetos {
				if err := fn(raw.toProjeto(pageURL, manifest)); err != nil {
					return len(env.Embedded.Projetos), err
				}
			}
			return len(env.Embedded.Projetos), nil
		},
	)
	return manifests, err
}

// Projetos fetches and aggregates all pages of GET /projetos matching query.
func (c *Client) Projetos(ctx context.Context, query ProjetosQuery) (*ProjetosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	startURL, err := c.ProjetosURL(query)
	if err != nil {
		return nil, err
	}

	var projetos []ProjetoSALIC
	manifests, total, err := paginateSALIC(
		ctx,
		c.httpClient,
		startURL,
		query.MaxPages,
		query.Offset,
		coleta.FetchOptions{CacheDays: maxInt(0, query.CacheDays)},
		func(pageURL string, manifest *coleta.Manifest, env salicPageEnvelope[salicProjetosEmbedded]) (int, error) {
			for _, raw := range env.Embedded.Projetos {
				projetos = append(projetos, raw.toProjeto(pageURL, manifest))
			}
			return len(env.Embedded.Projetos), nil
		},
	)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		total = len(projetos)
	}
	return &ProjetosResult{
		Projetos:  projetos,
		Total:     total,
		Manifests: manifests,
		SourceURL: startURL,
	}, nil
}

// Projeto fetches a single cultural project by PRONAC from GET /projetos/{pronac}.
func (c *Client) Projeto(ctx context.Context, pronac string) (*ProjetoSALIC, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	clean := strings.TrimSpace(pronac)
	if clean == "" {
		return nil, coleta.Manifest{}, fmt.Errorf("%w: PRONAC must not be empty", ErrInvalidParams)
	}

	rawURL := c.SALICBaseURL() + "/projetos/" + url.PathEscape(clean)
	var raw rawProjetoSALIC
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{}, &raw)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, coleta.Manifest{}, fmt.Errorf("%w: %w", ErrPackageUnavailable, err)
		}
		return nil, coleta.Manifest{}, err
	}
	mCopy := manifest
	proj := raw.toProjeto(rawURL, &mCopy)
	return &proj, manifest, nil
}

// StreamIncentivadores automatically paginates GET /incentivadores and invokes fn for each
// IncentivadorSALIC, returning one coleta.Manifest per fetched page.
func (c *Client) StreamIncentivadores(ctx context.Context, query IncentivadoresQuery, fn func(IncentivadorSALIC) error) ([]coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, fmt.Errorf("%w: callback must not be nil", ErrInvalidParams)
	}
	startURL, err := c.IncentivadoresURL(query)
	if err != nil {
		return nil, err
	}
	manifests, _, err := paginateSALIC(
		ctx,
		c.httpClient,
		startURL,
		query.MaxPages,
		query.Offset,
		coleta.FetchOptions{CacheDays: maxInt(0, query.CacheDays)},
		func(pageURL string, manifest *coleta.Manifest, env salicPageEnvelope[salicIncentivadoresEmbedded]) (int, error) {
			for _, raw := range env.Embedded.Incentivadores {
				if err := fn(raw.toIncentivador(pageURL, manifest)); err != nil {
					return len(env.Embedded.Incentivadores), err
				}
			}
			return len(env.Embedded.Incentivadores), nil
		},
	)
	return manifests, err
}

// Incentivadores fetches and aggregates all pages of GET /incentivadores matching query.
func (c *Client) Incentivadores(ctx context.Context, query IncentivadoresQuery) (*IncentivadoresResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	startURL, err := c.IncentivadoresURL(query)
	if err != nil {
		return nil, err
	}

	var incentivadores []IncentivadorSALIC
	manifests, total, err := paginateSALIC(
		ctx,
		c.httpClient,
		startURL,
		query.MaxPages,
		query.Offset,
		coleta.FetchOptions{CacheDays: maxInt(0, query.CacheDays)},
		func(pageURL string, manifest *coleta.Manifest, env salicPageEnvelope[salicIncentivadoresEmbedded]) (int, error) {
			for _, raw := range env.Embedded.Incentivadores {
				incentivadores = append(incentivadores, raw.toIncentivador(pageURL, manifest))
			}
			return len(env.Embedded.Incentivadores), nil
		},
	)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		total = len(incentivadores)
	}
	return &IncentivadoresResult{
		Incentivadores: incentivadores,
		Total:          total,
		Manifests:      manifests,
		SourceURL:      startURL,
	}, nil
}

func paginateSALIC[E any](
	ctx context.Context,
	httpClient *coleta.Client,
	startURL string,
	maxPages int,
	initialOffset int,
	opts coleta.FetchOptions,
	onPage func(pageURL string, manifest *coleta.Manifest, env salicPageEnvelope[E]) (itemCount int, err error),
) ([]coleta.Manifest, int, error) {
	visited := make(map[string]bool)
	var manifests []coleta.Manifest
	total := 0
	currentOffset := initialOffset
	currentURL := startURL
	page := 0

	for currentURL != "" {
		if visited[currentURL] {
			return manifests, total, fmt.Errorf("%w: %s", ErrPaginationCycle, currentURL)
		}
		visited[currentURL] = true

		var env salicPageEnvelope[E]
		manifest, err := httpClient.GetJSON(ctx, currentURL, opts, &env)
		if err != nil {
			if coleta.IsNotFound(err) {
				return manifests, total, fmt.Errorf("%w: %w", ErrPackageUnavailable, err)
			}
			return manifests, total, err
		}
		manifests = append(manifests, manifest)
		if env.Total > total {
			total = env.Total
		}

		mCopy := manifest
		count, err := onPage(currentURL, &mCopy, env)
		if err != nil {
			return manifests, total, err
		}

		page++
		if maxPages > 0 && page >= maxPages {
			break
		}

		next, err := resolveSALICNextURL(currentURL, env.Links, currentOffset, count, env.Total)
		if err != nil {
			return manifests, total, err
		}
		currentOffset += count
		currentURL = next
	}

	return manifests, total, nil
}

func resolveSALICNextURL(currentURL string, links map[string]halLink, currentOffset, pageCount, total int) (string, error) {
	if rawNext := strings.TrimSpace(string(links["next"])); rawNext != "" {
		base, err := url.Parse(currentURL)
		if err != nil {
			return rawNext, nil
		}
		ref, err := url.Parse(rawNext)
		if err != nil {
			return "", fmt.Errorf("%w: invalid next link %q: %v", ErrInvalidParams, rawNext, err)
		}
		return base.ResolveReference(ref).String(), nil
	}

	if total > 0 && pageCount > 0 && currentOffset+pageCount < total {
		parsed, err := url.Parse(currentURL)
		if err != nil {
			return "", nil
		}
		q := parsed.Query()
		q.Set("offset", strconv.Itoa(currentOffset+pageCount))
		parsed.RawQuery = q.Encode()
		return parsed.String(), nil
	}

	return "", nil
}

func setOptionalParam(params url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		params.Set(key, trimmed)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
