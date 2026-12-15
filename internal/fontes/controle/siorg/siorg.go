package siorg

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	unidadeEndpoint           = "/doc/unidade-organizacional"
	estruturaCompletaEndpoint = "/doc/estrutura-organizacional/completa"
	estruturaResumidaEndpoint = "/doc/estrutura-organizacional/resumida"
	esferaEndpoint            = "/doc/esfera"
	poderEndpoint             = "/doc/poder"
	tipoUnidadeEndpoint       = "/doc/tipo-unidade"
	naturezaJuridicaEndpoint  = "/doc/natureza-juridica"
)

type rawUnidade struct {
	CodigoUnidade       FlexString `json:"codigoUnidade"`
	CodigoSIORG         FlexString `json:"codigoSIORG"`
	CodigoSiorgAlt      FlexString `json:"codigoSiorg"`
	CodigoOrgaoEntidade FlexString `json:"codigoOrgaoEntidade"`
	CodigoUnidadePai    FlexString `json:"codigoUnidadePai"`
	Nome                string     `json:"nome"`
	Sigla               string     `json:"sigla"`
	CNPJ                FlexString `json:"cnpj"`
	CodigoSIAFI         FlexString `json:"codigoSiafi"`
	CodigoSiafiAlt      FlexString `json:"codigoOrgaoSiafi"`
	CodigoUASG          FlexString `json:"codigoUasg"`
	CodigoUG            FlexString `json:"codigoUg"`
	CodigoUGAlt         FlexString `json:"codigoUnidadeGestora"`
	Esfera              FlexString `json:"esfera"`
	CodigoEsfera        FlexString `json:"codigoEsfera"`
	Poder               FlexString `json:"poder"`
	CodigoPoder         FlexString `json:"codigoPoder"`
	NaturezaJuridica    FlexString `json:"naturezaJuridica"`
	TipoUnidade         FlexString `json:"tipoUnidade"`
	CodigoTipoUnidade   FlexString `json:"codigoTipoUnidade"`
	NivelHierarquico    int        `json:"nivelHierarquico"`
	Situacao            string     `json:"situacao"`
	DataInicioVigencia  string     `json:"dataInicioVigencia"`
	DataFimVigencia     string     `json:"dataFimVigencia"`
	AtoNormativo        string     `json:"atoNormativo"`
	Competencia         string     `json:"competencia"`
	Finalidade          string     `json:"finalidade"`
	UF                  string     `json:"uf"`
	Municipio           string     `json:"municipio"`
	CodigoIBGEMunicipio FlexString `json:"codigoIbgeMunicipio"`
}

type rawEstruturaResponse struct {
	Servico                 *ServicoMeta `json:"servico,omitempty"`
	Unidade                 *rawUnidade  `json:"unidade,omitempty"`
	Unidades                []rawUnidade `json:"unidades,omitempty"`
	Orgaos                  []rawUnidade `json:"orgaos,omitempty"`
	EstruturaOrganizacional []rawUnidade `json:"estruturaOrganizacional,omitempty"`
}

type rawDominio struct {
	Codigo            FlexString `json:"codigo"`
	CodigoEsfera      FlexString `json:"codigoEsfera"`
	CodigoPoder       FlexString `json:"codigoPoder"`
	CodigoTipoUnidade FlexString `json:"codigoTipoUnidade"`
	CodigoNatureza    FlexString `json:"codigoNaturezaJuridica"`
	Nome              string     `json:"nome"`
	Sigla             string     `json:"sigla"`
	Descricao         string     `json:"descricao"`
}

type rawDominioResponse struct {
	Servico      *ServicoMeta `json:"servico,omitempty"`
	Esferas      []rawDominio `json:"esferas,omitempty"`
	Poderes      []rawDominio `json:"poderes,omitempty"`
	TiposUnidade []rawDominio `json:"tiposUnidade,omitempty"`
	Naturezas    []rawDominio `json:"naturezasJuridicas,omitempty"`
	Itens        []rawDominio `json:"itens,omitempty"`
	Dados        []rawDominio `json:"dados,omitempty"`
}

// Unidade fetches a single organizational unit or agency by SIORG code from
// GET /doc/unidade-organizacional/{codigo}.
func (c *Client) Unidade(ctx context.Context, codigoSIORG string) (UnidadeOrganizacional, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return UnidadeOrganizacional{}, coleta.Manifest{}, err
	}
	code := strings.TrimSpace(codigoSIORG)
	if code == "" {
		return UnidadeOrganizacional{}, coleta.Manifest{}, ErrInvalidCode
	}
	reqURL := fmt.Sprintf("%s%s/%s", c.baseURL, unidadeEndpoint, url.PathEscape(code))
	var raw rawEstruturaResponse
	manifest, err := c.httpClient.GetJSON(ctx, reqURL, coleta.FetchOptions{
		License:   DataLicense,
		Frequency: "daily",
	}, &raw)
	if err != nil {
		return UnidadeOrganizacional{}, manifest, err
	}
	if err := checkServicoError(reqURL, raw.Servico); err != nil {
		return UnidadeOrganizacional{}, manifest, err
	}
	if raw.Unidade == nil {
		return UnidadeOrganizacional{}, manifest, fmt.Errorf("siorg: empty unidade payload from %s", reqURL)
	}
	return normalizeUnidade(*raw.Unidade, reqURL, 0), manifest, nil
}

// EstruturaCompleta fetches the detailed organizational structure from
// GET /doc/estrutura-organizacional/completa.
func (c *Client) EstruturaCompleta(ctx context.Context, params EstruturaParams) ([]UnidadeOrganizacional, coleta.Manifest, error) {
	return c.fetchEstrutura(ctx, estruturaCompletaEndpoint, params)
}

// EstruturaResumida fetches the summarized organizational structure from
// GET /doc/estrutura-organizacional/resumida.
func (c *Client) EstruturaResumida(ctx context.Context, params EstruturaParams) ([]UnidadeOrganizacional, coleta.Manifest, error) {
	return c.fetchEstrutura(ctx, estruturaResumidaEndpoint, params)
}

func (c *Client) fetchEstrutura(ctx context.Context, endpoint string, params EstruturaParams) ([]UnidadeOrganizacional, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	reqURL := buildURL(c.baseURL+endpoint, params.queryValues())
	var raw rawEstruturaResponse
	manifest, err := c.httpClient.GetJSON(ctx, reqURL, coleta.FetchOptions{
		CacheDays: params.CacheDays,
		License:   DataLicense,
		Frequency: "daily",
	}, &raw)
	if err != nil {
		return nil, manifest, err
	}
	if err := checkServicoError(reqURL, raw.Servico); err != nil {
		return nil, manifest, err
	}
	items := collectRawUnidades(raw)
	out := make([]UnidadeOrganizacional, 0, len(items))
	for i, item := range items {
		out = append(out, normalizeUnidade(item, reqURL, i))
	}
	return out, manifest, nil
}

// Orgaos fetches federal agencies (órgãos/entidades) from SIORG. By default it
// queries /doc/estrutura-organizacional/resumida (or /completa when Detalhado
// is true) and filters top-level agencies unless IncluirSubunidades is set.
func (c *Client) Orgaos(ctx context.Context, params OrgaosParams) ([]Orgao, coleta.Manifest, error) {
	endpoint := estruturaResumidaEndpoint
	if params.Detalhado {
		endpoint = estruturaCompletaEndpoint
	}
	unidades, manifest, err := c.fetchEstrutura(ctx, endpoint, params.toEstruturaParams())
	if err != nil {
		return nil, manifest, err
	}
	out := make([]Orgao, 0, len(unidades))
	for _, u := range unidades {
		if !params.IncluirSubunidades && !isOrgaoTopLevel(u) {
			continue
		}
		out = append(out, unidadeToOrgao(u))
	}
	return out, manifest, nil
}

// DePara fetches detailed SIORG structure metadata and returns normalized
// SIAFI/UASG/UG/CNPJ/SIORG crosswalk records with validity dates (vigência).
func (c *Client) DePara(ctx context.Context, params EstruturaParams) ([]DeParaOrgao, coleta.Manifest, error) {
	unidades, manifest, err := c.EstruturaCompleta(ctx, params)
	if err != nil {
		return nil, manifest, err
	}
	out := make([]DeParaOrgao, 0, len(unidades))
	for _, u := range unidades {
		out = append(out, u.DePara())
	}
	return out, manifest, nil
}

// Esferas fetches domain metadata for government spheres from GET /doc/esfera.
func (c *Client) Esferas(ctx context.Context) ([]DominioItem, coleta.Manifest, error) {
	return c.fetchDominio(ctx, esferaEndpoint)
}

// Poderes fetches domain metadata for government branches from GET /doc/poder.
func (c *Client) Poderes(ctx context.Context) ([]DominioItem, coleta.Manifest, error) {
	return c.fetchDominio(ctx, poderEndpoint)
}

// TiposUnidade fetches domain metadata for organizational unit types from GET /doc/tipo-unidade.
func (c *Client) TiposUnidade(ctx context.Context) ([]DominioItem, coleta.Manifest, error) {
	return c.fetchDominio(ctx, tipoUnidadeEndpoint)
}

// NaturezasJuridicas fetches domain metadata for legal natures from GET /doc/natureza-juridica.
func (c *Client) NaturezasJuridicas(ctx context.Context) ([]DominioItem, coleta.Manifest, error) {
	return c.fetchDominio(ctx, naturezaJuridicaEndpoint)
}

func (c *Client) fetchDominio(ctx context.Context, endpoint string) ([]DominioItem, coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, err
	}
	reqURL := c.baseURL + endpoint
	var raw rawDominioResponse
	manifest, err := c.httpClient.GetJSON(ctx, reqURL, coleta.FetchOptions{
		License:   DataLicense,
		Frequency: "monthly",
	}, &raw)
	if err != nil {
		return nil, manifest, err
	}
	if err := checkServicoError(reqURL, raw.Servico); err != nil {
		return nil, manifest, err
	}
	items := collectRawDominios(raw)
	out := make([]DominioItem, 0, len(items))
	for i, d := range items {
		code, _ := extractSIORGCode(firstNonEmpty(
			string(d.Codigo),
			string(d.CodigoEsfera),
			string(d.CodigoPoder),
			string(d.CodigoTipoUnidade),
			string(d.CodigoNatureza),
		))
		recID := code
		if recID == "" {
			recID = fmt.Sprintf("item:%d", i+1)
		}
		out = append(out, DominioItem{
			Codigo:       code,
			Nome:         strings.TrimSpace(d.Nome),
			Sigla:        strings.TrimSpace(d.Sigla),
			Descricao:    strings.TrimSpace(d.Descricao),
			SourceURL:    reqURL,
			SourceRecord: recID,
		})
	}
	return out, manifest, nil
}

// ParseUnidade parses a single SIORG organizational unit JSON payload from r.
func ParseUnidade(r io.Reader) (UnidadeOrganizacional, error) {
	if r == nil {
		return UnidadeOrganizacional{}, fmt.Errorf("siorg: reader must not be nil")
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return UnidadeOrganizacional{}, fmt.Errorf("siorg: read unidade payload: %w", err)
	}
	var raw rawEstruturaResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return UnidadeOrganizacional{}, fmt.Errorf("siorg: invalid unidade JSON: %w", err)
	}
	if err := checkServicoError("io.Reader", raw.Servico); err != nil {
		return UnidadeOrganizacional{}, err
	}
	if raw.Unidade != nil {
		return normalizeUnidade(*raw.Unidade, "", 0), nil
	}
	var direct rawUnidade
	if err := json.Unmarshal(body, &direct); err != nil {
		return UnidadeOrganizacional{}, fmt.Errorf("siorg: invalid unidade JSON: %w", err)
	}
	if direct.Nome == "" && direct.CodigoUnidade == "" && direct.CodigoSIORG == "" && direct.CodigoSiorgAlt == "" {
		return UnidadeOrganizacional{}, fmt.Errorf("siorg: empty unidade payload")
	}
	return normalizeUnidade(direct, "", 0), nil
}

// ParseEstrutura streams organizational unit records from a SIORG structure JSON payload in r.
func ParseEstrutura(r io.Reader, fn func(UnidadeOrganizacional) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	if r == nil {
		return fmt.Errorf("siorg: reader must not be nil")
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("siorg: read estrutura payload: %w", err)
	}
	var raw rawEstruturaResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("siorg: invalid estrutura JSON: %w", err)
	}
	if err := checkServicoError("io.Reader", raw.Servico); err != nil {
		return err
	}
	items := collectRawUnidades(raw)
	for i, item := range items {
		if err := fn(normalizeUnidade(item, "", i)); err != nil {
			return err
		}
	}
	return nil
}

// ParseOrgaos streams top-level agency records from a SIORG structure JSON payload in r.
func ParseOrgaos(r io.Reader, fn func(Orgao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return ParseEstrutura(r, func(u UnidadeOrganizacional) error {
		if !isOrgaoTopLevel(u) {
			return nil
		}
		return fn(unidadeToOrgao(u))
	})
}

func checkServicoError(rawURL string, s *ServicoMeta) error {
	if s == nil || s.CodigoErro == 0 {
		return nil
	}
	return &APIError{
		URL:        rawURL,
		CodigoErro: s.CodigoErro,
		Mensagem:   strings.TrimSpace(s.Mensagem),
	}
}

func collectRawUnidades(raw rawEstruturaResponse) []rawUnidade {
	switch {
	case len(raw.Unidades) > 0:
		return raw.Unidades
	case len(raw.Orgaos) > 0:
		return raw.Orgaos
	case len(raw.EstruturaOrganizacional) > 0:
		return raw.EstruturaOrganizacional
	case raw.Unidade != nil:
		return []rawUnidade{*raw.Unidade}
	default:
		return nil
	}
}

func collectRawDominios(raw rawDominioResponse) []rawDominio {
	switch {
	case len(raw.Esferas) > 0:
		return raw.Esferas
	case len(raw.Poderes) > 0:
		return raw.Poderes
	case len(raw.TiposUnidade) > 0:
		return raw.TiposUnidade
	case len(raw.Naturezas) > 0:
		return raw.Naturezas
	case len(raw.Itens) > 0:
		return raw.Itens
	case len(raw.Dados) > 0:
		return raw.Dados
	default:
		return nil
	}
}

func normalizeUnidade(raw rawUnidade, sourceURL string, idx int) UnidadeOrganizacional {
	code, uri := extractSIORGCode(firstNonEmpty(
		string(raw.CodigoSIORG),
		string(raw.CodigoSiorgAlt),
		string(raw.CodigoUnidade),
	))
	orgaoCode, _ := extractSIORGCode(string(raw.CodigoOrgaoEntidade))
	paiCode, _ := extractSIORGCode(string(raw.CodigoUnidadePai))
	esfera, _ := extractSIORGCode(firstNonEmpty(string(raw.Esfera), string(raw.CodigoEsfera)))
	poder, _ := extractSIORGCode(firstNonEmpty(string(raw.Poder), string(raw.CodigoPoder)))
	tipoUnidade, _ := extractSIORGCode(firstNonEmpty(string(raw.TipoUnidade), string(raw.CodigoTipoUnidade)))
	natJur, _ := extractSIORGCode(string(raw.NaturezaJuridica))

	recID := code
	if recID == "" {
		recID = fmt.Sprintf("unidade:%d", idx+1)
	}

	return UnidadeOrganizacional{
		CodigoSIORG:         code,
		CodigoOrgaoEntidade: orgaoCode,
		CodigoUnidadePai:    paiCode,
		URI:                 uri,
		Nome:                strings.TrimSpace(raw.Nome),
		Sigla:               strings.TrimSpace(raw.Sigla),
		CNPJ:                strings.TrimSpace(string(raw.CNPJ)),
		CodigoSIAFI:         strings.TrimSpace(firstNonEmpty(string(raw.CodigoSIAFI), string(raw.CodigoSiafiAlt))),
		CodigoUASG:          strings.TrimSpace(string(raw.CodigoUASG)),
		CodigoUG:            strings.TrimSpace(firstNonEmpty(string(raw.CodigoUG), string(raw.CodigoUGAlt))),
		Esfera:              esfera,
		Poder:               poder,
		NaturezaJuridica:    natJur,
		TipoUnidade:         tipoUnidade,
		NivelHierarquico:    raw.NivelHierarquico,
		Situacao:            strings.TrimSpace(raw.Situacao),
		DataInicioVigencia:  strings.TrimSpace(raw.DataInicioVigencia),
		DataFimVigencia:     strings.TrimSpace(raw.DataFimVigencia),
		AtoNormativo:        strings.TrimSpace(raw.AtoNormativo),
		Competencia:         strings.TrimSpace(raw.Competencia),
		Finalidade:          strings.TrimSpace(raw.Finalidade),
		UF:                  strings.TrimSpace(raw.UF),
		Municipio:           strings.TrimSpace(raw.Municipio),
		CodigoIBGEMunicipio: strings.TrimSpace(string(raw.CodigoIBGEMunicipio)),
		SourceURL:           sourceURL,
		SourceRecord:        recID,
	}
}

func isOrgaoTopLevel(u UnidadeOrganizacional) bool {
	if u.CodigoUnidadePai == "" {
		return true
	}
	if u.CodigoOrgaoEntidade != "" && u.CodigoOrgaoEntidade == u.CodigoSIORG {
		return true
	}
	tipoUpper := strings.ToUpper(u.TipoUnidade)
	return strings.Contains(tipoUpper, "ORGAO") || strings.Contains(tipoUpper, "ÓRGÃO") || strings.Contains(tipoUpper, "ENTIDADE")
}

func unidadeToOrgao(u UnidadeOrganizacional) Orgao {
	return Orgao{
		CodigoSIORG:         u.CodigoSIORG,
		CodigoOrgaoEntidade: u.CodigoOrgaoEntidade,
		CodigoUnidadePai:    u.CodigoUnidadePai,
		URI:                 u.URI,
		Nome:                u.Nome,
		Sigla:               u.Sigla,
		CNPJ:                u.CNPJ,
		CodigoSIAFI:         u.CodigoSIAFI,
		CodigoUASG:          u.CodigoUASG,
		CodigoUG:            u.CodigoUG,
		Esfera:              u.Esfera,
		Poder:               u.Poder,
		NaturezaJuridica:    u.NaturezaJuridica,
		TipoUnidade:         u.TipoUnidade,
		Situacao:            u.Situacao,
		DataInicioVigencia:  u.DataInicioVigencia,
		DataFimVigencia:     u.DataFimVigencia,
		AtoNormativo:        u.AtoNormativo,
		SourceURL:           u.SourceURL,
		SourceRecord:        u.SourceRecord,
	}
}

func buildURL(base string, q url.Values) string {
	if len(q) == 0 {
		return base
	}
	return base + "?" + q.Encode()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
