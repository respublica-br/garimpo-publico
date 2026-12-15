package siorg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// FlexString decodes JSON strings, integers, floats, or null into a trimmed string.
type FlexString string

// UnmarshalJSON implements json.Unmarshaler for FlexString.
func (f *FlexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = FlexString(strings.TrimSpace(s))
		return nil
	}
	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return fmt.Errorf("siorg: invalid string or number value %s: %w", string(trimmed), err)
	}
	*f = FlexString(num.String())
	return nil
}

// ServicoMeta holds the service status envelope returned by SIORG /doc/... endpoints.
type ServicoMeta struct {
	CodigoErro    int    `json:"codigoErro"`
	Mensagem      string `json:"mensagem,omitempty"`
	Data          string `json:"data,omitempty"`
	VersaoServico string `json:"versaoServico,omitempty"`
}

// UnidadeOrganizacional represents an organizational unit or agency returned by SIORG.
type UnidadeOrganizacional struct {
	CodigoSIORG         string `json:"codigoSIORG"`
	CodigoOrgaoEntidade string `json:"codigoOrgaoEntidade,omitempty"`
	CodigoUnidadePai    string `json:"codigoUnidadePai,omitempty"`
	URI                 string `json:"uri,omitempty"`
	Nome                string `json:"nome"`
	Sigla               string `json:"sigla,omitempty"`
	CNPJ                string `json:"cnpj,omitempty"`
	CodigoSIAFI         string `json:"codigoSiafi,omitempty"`
	CodigoUASG          string `json:"codigoUasg,omitempty"`
	CodigoUG            string `json:"codigoUg,omitempty"`
	Esfera              string `json:"esfera,omitempty"`
	Poder               string `json:"poder,omitempty"`
	NaturezaJuridica    string `json:"naturezaJuridica,omitempty"`
	TipoUnidade         string `json:"tipoUnidade,omitempty"`
	NivelHierarquico    int    `json:"nivelHierarquico,omitempty"`
	Situacao            string `json:"situacao,omitempty"`
	DataInicioVigencia  string `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia     string `json:"dataFimVigencia,omitempty"`
	AtoNormativo        string `json:"atoNormativo,omitempty"`
	Competencia         string `json:"competencia,omitempty"`
	Finalidade          string `json:"finalidade,omitempty"`
	UF                  string `json:"uf,omitempty"`
	Municipio           string `json:"municipio,omitempty"`
	CodigoIBGEMunicipio string `json:"codigoIbgeMunicipio,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// DePara extracts a normalized SIAFI/UASG/UG/CNPJ/SIORG crosswalk row with validity dates.
func (u UnidadeOrganizacional) DePara() DeParaOrgao {
	return DeParaOrgao{
		CodigoSIORG:         u.CodigoSIORG,
		CodigoOrgaoEntidade: u.CodigoOrgaoEntidade,
		CodigoUnidadePai:    u.CodigoUnidadePai,
		Nome:                u.Nome,
		Sigla:               u.Sigla,
		CNPJ:                u.CNPJ,
		CodigoSIAFI:         u.CodigoSIAFI,
		CodigoUASG:          u.CodigoUASG,
		CodigoUG:            u.CodigoUG,
		Esfera:              u.Esfera,
		Poder:               u.Poder,
		TipoUnidade:         u.TipoUnidade,
		Situacao:            u.Situacao,
		DataInicioVigencia:  u.DataInicioVigencia,
		DataFimVigencia:     u.DataFimVigencia,
		SourceURL:           u.SourceURL,
		SourceRecord:        u.SourceRecord,
	}
}

// Orgao represents an agency (órgão/entidade) in SIORG.
type Orgao struct {
	CodigoSIORG         string `json:"codigoSIORG"`
	CodigoOrgaoEntidade string `json:"codigoOrgaoEntidade,omitempty"`
	CodigoUnidadePai    string `json:"codigoUnidadePai,omitempty"`
	URI                 string `json:"uri,omitempty"`
	Nome                string `json:"nome"`
	Sigla               string `json:"sigla,omitempty"`
	CNPJ                string `json:"cnpj,omitempty"`
	CodigoSIAFI         string `json:"codigoSiafi,omitempty"`
	CodigoUASG          string `json:"codigoUasg,omitempty"`
	CodigoUG            string `json:"codigoUg,omitempty"`
	Esfera              string `json:"esfera,omitempty"`
	Poder               string `json:"poder,omitempty"`
	NaturezaJuridica    string `json:"naturezaJuridica,omitempty"`
	TipoUnidade         string `json:"tipoUnidade,omitempty"`
	Situacao            string `json:"situacao,omitempty"`
	DataInicioVigencia  string `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia     string `json:"dataFimVigencia,omitempty"`
	AtoNormativo        string `json:"atoNormativo,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// DePara extracts a normalized SIAFI/UASG/UG/CNPJ/SIORG crosswalk row from Orgao.
func (o Orgao) DePara() DeParaOrgao {
	return DeParaOrgao{
		CodigoSIORG:         o.CodigoSIORG,
		CodigoOrgaoEntidade: o.CodigoOrgaoEntidade,
		CodigoUnidadePai:    o.CodigoUnidadePai,
		Nome:                o.Nome,
		Sigla:               o.Sigla,
		CNPJ:                o.CNPJ,
		CodigoSIAFI:         o.CodigoSIAFI,
		CodigoUASG:          o.CodigoUASG,
		CodigoUG:            o.CodigoUG,
		Esfera:              o.Esfera,
		Poder:               o.Poder,
		TipoUnidade:         o.TipoUnidade,
		Situacao:            o.Situacao,
		DataInicioVigencia:  o.DataInicioVigencia,
		DataFimVigencia:     o.DataFimVigencia,
		SourceURL:           o.SourceURL,
		SourceRecord:        o.SourceRecord,
	}
}

// DeParaOrgao represents a crosswalk entry linking SIORG, SIAFI, UASG, UG, and CNPJ
// together with validity bounds (vigência) and ministerial hierarchy.
type DeParaOrgao struct {
	CodigoSIORG         string `json:"codigoSIORG"`
	CodigoOrgaoEntidade string `json:"codigoOrgaoEntidade,omitempty"`
	CodigoUnidadePai    string `json:"codigoUnidadePai,omitempty"`
	Nome                string `json:"nome"`
	Sigla               string `json:"sigla,omitempty"`
	CNPJ                string `json:"cnpj,omitempty"`
	CodigoSIAFI         string `json:"codigoSiafi,omitempty"`
	CodigoUASG          string `json:"codigoUasg,omitempty"`
	CodigoUG            string `json:"codigoUg,omitempty"`
	Esfera              string `json:"esfera,omitempty"`
	Poder               string `json:"poder,omitempty"`
	TipoUnidade         string `json:"tipoUnidade,omitempty"`
	Situacao            string `json:"situacao,omitempty"`
	DataInicioVigencia  string `json:"dataInicioVigencia,omitempty"`
	DataFimVigencia     string `json:"dataFimVigencia,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// DominioItem represents a domain/lookup metadata item (esfera, poder, tipo de unidade,
// natureza jurídica) returned by SIORG /doc/... domain endpoints.
type DominioItem struct {
	Codigo       string `json:"codigo"`
	Nome         string `json:"nome"`
	Sigla        string `json:"sigla,omitempty"`
	Descricao    string `json:"descricao,omitempty"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	SourceRecord string `json:"sourceRecord,omitempty"`
}

// EstruturaParams configures queries to SIORG organizational structure endpoints.
type EstruturaParams struct {
	CodigoPoder         string
	CodigoEsfera        string
	CodigoTipoUnidade   string
	CodigoUnidade       string
	CodigoOrgaoEntidade string
	DataReferencia      string
	CacheDays           int
}

func (p EstruturaParams) queryValues() url.Values {
	q := url.Values{}
	addIfNonEmpty(q, "codigoPoder", p.CodigoPoder)
	addIfNonEmpty(q, "codigoEsfera", p.CodigoEsfera)
	addIfNonEmpty(q, "codigoTipoUnidade", p.CodigoTipoUnidade)
	addIfNonEmpty(q, "codigoUnidade", p.CodigoUnidade)
	addIfNonEmpty(q, "codigoOrgaoEntidade", p.CodigoOrgaoEntidade)
	addIfNonEmpty(q, "dataReferencia", p.DataReferencia)
	return q
}

// OrgaosParams configures queries for agencies (órgãos/entidades) in SIORG.
type OrgaosParams struct {
	CodigoPoder         string
	CodigoEsfera        string
	CodigoOrgaoEntidade string
	DataReferencia      string
	Detalhado           bool
	IncluirSubunidades  bool
	CacheDays           int
}

func (p OrgaosParams) toEstruturaParams() EstruturaParams {
	return EstruturaParams{
		CodigoPoder:         p.CodigoPoder,
		CodigoEsfera:        p.CodigoEsfera,
		CodigoOrgaoEntidade: p.CodigoOrgaoEntidade,
		DataReferencia:      p.DataReferencia,
		CacheDays:           p.CacheDays,
	}
}

func addIfNonEmpty(q url.Values, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		q.Set(key, trimmed)
	}
}

func extractSIORGCode(raw string) (code string, uri string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		uri = s
		if parsed, err := url.Parse(s); err == nil {
			base := path.Base(strings.TrimRight(parsed.Path, "/"))
			if base != "" && base != "." && base != "/" {
				return base, uri
			}
		}
	}
	return s, ""
}
