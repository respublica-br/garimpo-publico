package comprasgov

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const catmatEndpoint = "/modulo-material/4_consultarItemMaterial"

// CATMATParams configures query filters for GET /modulo-material/4_consultarItemMaterial.
//
// By default, at least one narrowing filter must be set and total/returned items
// must stay within maxCATMATResults (to guard against the Compras.gov.br API
// ignoring filters and dumping the entire ~340k-item CATMAT universe). Set
// AllowUnfiltered only when intentionally scanning the full catalog.
type CATMATParams struct {
	CodigoItem      int
	DescricaoItem   string
	CodigoGrupo     int
	CodigoClasse    int
	CodigoPDM       int
	CodigoNCM       string
	StatusItem      *bool
	Pagina          int
	TamanhoPagina   int
	MaxPages        int
	MaxResults      int
	AllowUnfiltered bool
	CacheDays       int
}

func (p CATMATParams) hasFilter() bool {
	return p.CodigoItem > 0 ||
		strings.TrimSpace(p.DescricaoItem) != "" ||
		p.CodigoGrupo > 0 ||
		p.CodigoClasse > 0 ||
		p.CodigoPDM > 0 ||
		strings.TrimSpace(p.CodigoNCM) != "" ||
		p.StatusItem != nil
}

func (p CATMATParams) queryValues() url.Values {
	q := url.Values{}
	addIfPositive(q, "codigoItem", p.CodigoItem)
	addIfNonEmpty(q, "descricaoItem", p.DescricaoItem)
	addIfPositive(q, "codigoGrupo", p.CodigoGrupo)
	addIfPositive(q, "codigoClasse", p.CodigoClasse)
	addIfPositive(q, "codigoPdm", p.CodigoPDM)
	addIfNonEmpty(q, "codigo_ncm", p.CodigoNCM)
	addIfBoolPtr(q, "statusItem", p.StatusItem)
	return q
}

// CATMATItem represents an item record from GET /modulo-material/4_consultarItemMaterial.
type CATMATItem struct {
	CodigoGrupo         int    `json:"codigoGrupo"`
	NomeGrupo           string `json:"nomeGrupo"`
	CodigoClasse        int    `json:"codigoClasse"`
	NomeClasse          string `json:"nomeClasse"`
	CodigoPDM           int    `json:"codigoPdm"`
	NomePDM             string `json:"nomePdm"`
	CodigoItem          int    `json:"codigoItem"`
	DescricaoItem       string `json:"descricaoItem"`
	StatusItem          bool   `json:"statusItem"`
	ItemSustentavel     bool   `json:"itemSustentavel,omitempty"`
	CodigoNCM           string `json:"codigoNcm,omitempty"`
	DescricaoNCM        string `json:"descricaoNcm,omitempty"`
	DataHoraAtualizacao string `json:"dataHoraAtualizacao,omitempty"`
	SourceURL           string `json:"sourceUrl,omitempty"`
	SourceRecord        string `json:"sourceRecord,omitempty"`
}

// CATMAT queries GET /modulo-material/4_consultarItemMaterial with protection
// against unfiltered requests and ignored filters (unrestricted full-catalog dumps).
func (c *Client) CATMAT(ctx context.Context, params CATMATParams) ([]CATMATItem, []coleta.Manifest, error) {
	if !params.AllowUnfiltered && !params.hasFilter() {
		return nil, nil, fmt.Errorf("%w: at least one filter (e.g., codigoItem, descricaoItem, codigoGrupo, codigoClasse, codigoPdm, codigo_ncm, statusItem) is required", ErrUnfilteredCATMAT)
	}

	limit := c.maxCATMATResults
	if params.MaxResults > 0 {
		limit = params.MaxResults
	}

	var out []CATMATItem
	manifests, err := paginate(
		ctx,
		c,
		catmatEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[CATMATItem]) error {
			if !params.AllowUnfiltered && limit > 0 {
				if env.TotalRegistros > limit {
					return fmt.Errorf("%w: totalRegistros=%d exceeds limit=%d (filter may have been ignored)", ErrUnfilteredCATMAT, env.TotalRegistros, limit)
				}
				if len(out)+len(env.Resultado) > limit {
					return fmt.Errorf("%w: accumulated items=%d exceed limit=%d (filter may have been ignored)", ErrUnfilteredCATMAT, len(out)+len(env.Resultado), limit)
				}
			}
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := ""
				if item.CodigoItem > 0 {
					rec = strconv.Itoa(item.CodigoItem)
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
