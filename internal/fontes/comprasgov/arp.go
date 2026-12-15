package comprasgov

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const (
	arpEndpoint      = "/modulo-arp/1_consultarARP"
	itensARPEndpoint = "/modulo-arp/2_consultarARPItem"
)

// ARPsParams configures query filters for GET /modulo-arp/1_consultarARP.
// DataVigenciaInicialMin and DataVigenciaInicialMax (YYYY-MM-DD) are required
// and must define a window of at most 365 days.
type ARPsParams struct {
	DataVigenciaInicialMin    string
	DataVigenciaInicialMax    string
	CodigoUnidadeGerenciadora string
	NumeroAtaRegistroPreco    string
	NumeroCompra              string
	AnoCompra                 int
	Pagina                    int
	TamanhoPagina             int
	MaxPages                  int
	CacheDays                 int
}

func (p ARPsParams) queryValues() url.Values {
	q := url.Values{}
	addIfNonEmpty(q, "dataVigenciaInicialMin", p.DataVigenciaInicialMin)
	addIfNonEmpty(q, "dataVigenciaInicialMax", p.DataVigenciaInicialMax)
	addIfNonEmpty(q, "codigoUnidadeGerenciadora", p.CodigoUnidadeGerenciadora)
	addIfNonEmpty(q, "numeroAtaRegistroPreco", p.NumeroAtaRegistroPreco)
	addIfNonEmpty(q, "numeroCompra", p.NumeroCompra)
	addIfPositive(q, "anoCompra", p.AnoCompra)
	return q
}

// ARP represents an Ata de Registro de Preços record from GET /modulo-arp/1_consultarARP.
type ARP struct {
	NumeroAtaRegistroPreco    string  `json:"numeroAtaRegistroPreco"`
	CodigoUnidadeGerenciadora string  `json:"codigoUnidadeGerenciadora"`
	NomeUnidadeGerenciadora   string  `json:"nomeUnidadeGerenciadora,omitempty"`
	CodigoOrgao               int     `json:"codigoOrgao,omitempty"`
	NomeOrgao                 string  `json:"nomeOrgao,omitempty"`
	NumeroCompra              string  `json:"numeroCompra,omitempty"`
	AnoCompra                 string  `json:"anoCompra,omitempty"`
	ModalidadeCompra          string  `json:"modalidadeCompra,omitempty"`
	NumeroControlePNCPATA     string  `json:"numeroControlePncpAta,omitempty"`
	NumeroControlePNCPCompra  string  `json:"numeroControlePncpCompra,omitempty"`
	LinkAtaPNCP               string  `json:"linkAtaPncp,omitempty"`
	DataAssinatura            string  `json:"dataAssinatura,omitempty"`
	DataVigenciaInicial       string  `json:"dataVigenciaInicial"`
	DataVigenciaFinal         string  `json:"dataVigenciaFinal"`
	ValorTotal                float64 `json:"valorTotal,omitempty"`
	StatusAta                 string  `json:"statusAta,omitempty"`
	Objeto                    string  `json:"objeto,omitempty"`
	SourceURL                 string  `json:"sourceUrl,omitempty"`
	SourceRecord              string  `json:"sourceRecord,omitempty"`
}

// ItensARPParams configures query filters for GET /modulo-arp/2_consultarARPItem.
// If DataVigenciaInicialMin or DataVigenciaInicialMax are provided, both must be
// valid YYYY-MM-DD dates spanning at most 365 days.
type ItensARPParams struct {
	DataVigenciaInicialMin    string
	DataVigenciaInicialMax    string
	CodigoUnidadeGerenciadora string
	NumeroAtaRegistroPreco    string
	CodigoItem                int
	TipoItem                  string
	Pagina                    int
	TamanhoPagina             int
	MaxPages                  int
	CacheDays                 int
}

func (p ItensARPParams) queryValues() url.Values {
	q := url.Values{}
	addIfNonEmpty(q, "dataVigenciaInicialMin", p.DataVigenciaInicialMin)
	addIfNonEmpty(q, "dataVigenciaInicialMax", p.DataVigenciaInicialMax)
	addIfNonEmpty(q, "codigoUnidadeGerenciadora", p.CodigoUnidadeGerenciadora)
	addIfNonEmpty(q, "numeroAtaRegistroPreco", p.NumeroAtaRegistroPreco)
	addIfPositive(q, "codigoItem", p.CodigoItem)
	addIfNonEmpty(q, "tipoItem", p.TipoItem)
	return q
}

// ItemARP represents an item line from GET /modulo-arp/2_consultarARPItem.
type ItemARP struct {
	NumeroAtaRegistroPreco    string  `json:"numeroAtaRegistroPreco"`
	CodigoUnidadeGerenciadora string  `json:"codigoUnidadeGerenciadora"`
	NumeroItem                string  `json:"numeroItem,omitempty"`
	CodigoItem                int     `json:"codigoItem"`
	DescricaoItem             string  `json:"descricaoItem,omitempty"`
	TipoItem                  string  `json:"tipoItem,omitempty"`
	UnidadeMedida             string  `json:"unidadeMedida,omitempty"`
	QuantidadeHomologadaItem  float64 `json:"quantidadeHomologadaItem,omitempty"`
	ValorUnitario             float64 `json:"valorUnitario,omitempty"`
	ValorTotal                float64 `json:"valorTotal,omitempty"`
	NIFornecedor              string  `json:"niFornecedor,omitempty"`
	NomeFornecedor            string  `json:"nomeFornecedor,omitempty"`
	NumeroControlePNCPATA     string  `json:"numeroControlePncpAta,omitempty"`
	DataVigenciaInicial       string  `json:"dataVigenciaInicial,omitempty"`
	DataVigenciaFinal         string  `json:"dataVigenciaFinal,omitempty"`
	SourceURL                 string  `json:"sourceUrl,omitempty"`
	SourceRecord              string  `json:"sourceRecord,omitempty"`
}

// ARPs fetches Atas de Registro de Preços from GET /modulo-arp/1_consultarARP,
// enforcing a vigência window of at most 365 days.
func (c *Client) ARPs(ctx context.Context, params ARPsParams) ([]ARP, []coleta.Manifest, error) {
	if err := validateARPWindow(params.DataVigenciaInicialMin, params.DataVigenciaInicialMax, true); err != nil {
		return nil, nil, err
	}

	var out []ARP
	manifests, err := paginate(
		ctx,
		c,
		arpEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[ARP]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := item.NumeroControlePNCPATA
				if rec == "" && item.NumeroAtaRegistroPreco != "" {
					if item.CodigoUnidadeGerenciadora != "" {
						rec = item.CodigoUnidadeGerenciadora + ":" + item.NumeroAtaRegistroPreco
					} else {
						rec = item.NumeroAtaRegistroPreco
					}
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

// ItensARP fetches ARP item lines from GET /modulo-arp/2_consultarARPItem.
func (c *Client) ItensARP(ctx context.Context, params ItensARPParams) ([]ItemARP, []coleta.Manifest, error) {
	if err := validateARPWindow(params.DataVigenciaInicialMin, params.DataVigenciaInicialMax, false); err != nil {
		return nil, nil, err
	}

	var out []ItemARP
	manifests, err := paginate(
		ctx,
		c,
		itensARPEndpoint,
		params.queryValues(),
		params.Pagina,
		params.TamanhoPagina,
		params.MaxPages,
		coleta.FetchOptions{CacheDays: params.CacheDays},
		func(pageURL string, page int, env listEnvelope[ItemARP]) error {
			for i, item := range env.Resultado {
				item.SourceURL = pageURL
				rec := ""
				if item.NumeroAtaRegistroPreco != "" && item.NumeroItem != "" {
					rec = item.NumeroAtaRegistroPreco + ":" + item.NumeroItem
				} else if item.CodigoItem > 0 {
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

func validateARPWindow(minRaw, maxRaw string, required bool) error {
	minStr := strings.TrimSpace(minRaw)
	maxStr := strings.TrimSpace(maxRaw)

	if minStr == "" && maxStr == "" {
		if required {
			return fmt.Errorf("%w: dataVigenciaInicialMin and dataVigenciaInicialMax are required", ErrInvalidARPWindow)
		}
		return nil
	}
	if minStr == "" || maxStr == "" {
		return fmt.Errorf("%w: both dataVigenciaInicialMin and dataVigenciaInicialMax must be provided", ErrInvalidARPWindow)
	}

	minDate, err := time.Parse("2006-01-02", minStr)
	if err != nil {
		return fmt.Errorf("%w: invalid dataVigenciaInicialMin %q: %v", ErrInvalidARPWindow, minStr, err)
	}
	maxDate, err := time.Parse("2006-01-02", maxStr)
	if err != nil {
		return fmt.Errorf("%w: invalid dataVigenciaInicialMax %q: %v", ErrInvalidARPWindow, maxStr, err)
	}
	if maxDate.Before(minDate) {
		return fmt.Errorf("%w: dataVigenciaInicialMax (%s) precedes dataVigenciaInicialMin (%s)", ErrInvalidARPWindow, maxStr, minStr)
	}
	days := int(maxDate.Sub(minDate) / (24 * time.Hour))
	if days > MaxARPWindowDays {
		return fmt.Errorf("%w: window of %d days exceeds %d days", ErrInvalidARPWindow, days, MaxARPWindowDays)
	}
	return nil
}
