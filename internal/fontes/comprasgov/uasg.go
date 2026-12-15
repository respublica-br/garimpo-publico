package comprasgov

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	uasgEndpoint  = "/modulo-uasg/1_consultarUasg"
	orgaoEndpoint = "/modulo-uasg/2_consultarOrgao"
)

// UASGsParams configures query filters for GET /modulo-uasg/1_consultarUasg.
// StatusUASG is required because the Compras.gov.br API returns HTTP 404 when omitted.
type UASGsParams struct {
	StatusUASG    *bool
	CodigoUASG    string
	CodigoOrgao   int
	NomeUASG      string
	SiglaUF       string
	UsoSISG       *bool
	Pagina        int
	TamanhoPagina int
	MaxPages      int
	CacheDays     int
}

func (p UASGsParams) queryValues() url.Values {
	q := url.Values{}
	addIfBoolPtr(q, "statusUasg", p.StatusUASG)
	addIfNonEmpty(q, "codigoUasg", p.CodigoUASG)
	addIfPositive(q, "codigoOrgao", p.CodigoOrgao)
	addIfNonEmpty(q, "nomeUasg", p.NomeUASG)
	addIfNonEmpty(q, "siglaUf", p.SiglaUF)
	addIfBoolPtr(q, "usoSisg", p.UsoSISG)
	return q
}

// UASG represents a buying administrative unit from GET /modulo-uasg/1_consultarUasg.
type UASG struct {
	CodigoUASG          string `json:"codigoUasg"`
	NomeUASG            string `json:"nomeUasg"`
	CodigoOrgao         int    `json:"codigoOrgao"`
	NomeOrgao           string `json:"nomeOrgao,omitempty"`
	CNPJCPFUasg         string `json:"cnpjCpfUasg,omitempty"`
	SiglaUF             string `json:"siglaUf,omitempty"`
	CodigoMunicipio     int    `json:"codigoMunicipio,omitempty"`
	NomeMunicipio       string `json:"nomeMunicipio,omitempty"`
	StatusUASG          bool   `json:"statusUasg"`
	UsoSISG             bool   `json:"usoSisg,omitempty"`
	AdesaoSIASG         bool   `json:"adesaoSiasg,omitempty"`
	DataHoraAtualizacao string `json:"dataHoraAtualizacao,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// OrgaosParams configures query filters for GET /modulo-uasg/2_consultarOrgao.
// StatusOrgao is required because the Compras.gov.br API returns HTTP 404 when omitted.
type OrgaosParams struct {
	StatusOrgao   *bool
	CodigoOrgao   int
	CNPJCPFOrgao  string
	UsoSISG       *bool
	Pagina        int
	TamanhoPagina int
	MaxPages      int
	CacheDays     int
}

func (p OrgaosParams) queryValues() url.Values {
	q := url.Values{}
	addIfBoolPtr(q, "statusOrgao", p.StatusOrgao)
	addIfPositive(q, "codigoOrgao", p.CodigoOrgao)
	addIfNonEmpty(q, "cnpjCpfOrgao", p.CNPJCPFOrgao)
	addIfBoolPtr(q, "usoSisg", p.UsoSISG)
	return q
}

// Orgao represents a public agency record from GET /modulo-uasg/2_consultarOrgao.
type Orgao struct {
	CodigoOrgao          int    `json:"codigoOrgao"`
	NomeOrgao            string `json:"nomeOrgao"`
	CNPJCPFOrgao         string `json:"cnpjCpfOrgao,omitempty"`
	CodigoOrgaoVinculado int    `json:"codigoOrgaoVinculado,omitempty"`
	Esfera               string `json:"esfera,omitempty"`
	Poder                string `json:"poder,omitempty"`
	StatusOrgao          bool   `json:"statusOrgao"`
	UsoSISG              bool   `json:"usoSisg,omitempty"`
	DataHoraAtualizacao  string `json:"dataHoraAtualizacao,omitempty"`
	SourceURL            string `json:"sourceUrl,omitempty"`
	SourceRecord         string `json:"sourceRecord,omitempty"`
}

// UASGs fetches buying units from GET /modulo-uasg/1_consultarUasg, requiring
// StatusUASG to prevent the Compras.gov.br 404 trap.
func (c *Client) UASGs(ctx context.Context, params UASGsParams) ([]UASG, []coleta.Manifest, error) {
	if params.StatusUASG == nil {
		return nil, nil, fmt.Errorf("%w: statusUasg must be set (e.g., comprasgov.Bool(true))", ErrMissingStatusParam)
	}

	var out []UASG
	manifests, err := paginate(
		ctx,
		c,
		uasgEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[UASG]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				item.SourceRecord = fallbackRecordID(item.CodigoUASG, page, i)
				out = append(out, item)
			}
			return nil
		},
	)
	if err != nil {
		return nil, manifests, err
	}
	return out, manifests, nil
}

// Orgaos fetches public agencies from GET /modulo-uasg/2_consultarOrgao, requiring
// StatusOrgao to prevent the Compras.gov.br 404 trap.
func (c *Client) Orgaos(ctx context.Context, params OrgaosParams) ([]Orgao, []coleta.Manifest, error) {
	if params.StatusOrgao == nil {
		return nil, nil, fmt.Errorf("%w: statusOrgao must be set (e.g., comprasgov.Bool(true))", ErrMissingStatusParam)
	}

	var out []Orgao
	manifests, err := paginate(
		ctx,
		c,
		orgaoEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[Orgao]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := ""
				if item.CodigoOrgao > 0 {
					rec = strconv.Itoa(item.CodigoOrgao)
				}
				item.SourceRecord = fallbackRecordID(rec, page, i)
				out = append(out, item)
			}
			return nil
		},
	)
	if err != nil {
		return nil, manifests, err
	}
	return out, manifests, nil
}
