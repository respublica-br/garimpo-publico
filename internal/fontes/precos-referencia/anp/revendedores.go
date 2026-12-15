package anp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

const (
	combustivelEndpoint = "/v1/combustivel"
	glpEndpoint         = "/v1/glp"
)

// RevendedorTipo selects which ANP reseller registry endpoint to query.
type RevendedorTipo string

const (
	// TipoCombustivel queries automotive fuel resellers (/v1/combustivel).
	TipoCombustivel RevendedorTipo = "combustivel"

	// TipoGLP queries LPG (cooking gas) resellers (/v1/glp).
	TipoGLP RevendedorTipo = "glp"
)

// RevendedorParams configures query filters for the ANP Revendedores API.
type RevendedorParams struct {
	Tipo          RevendedorTipo
	CNPJ          string
	UF            string
	Municipio     string
	Pagina        int
	TamanhoPagina int
	CacheDays     int
}

func (p RevendedorParams) endpoint() (string, error) {
	switch p.Tipo {
	case "", TipoCombustivel:
		return combustivelEndpoint, nil
	case TipoGLP:
		return glpEndpoint, nil
	default:
		return "", fmt.Errorf("%w: %q (want %q or %q)", ErrInvalidRevendedorTipo, p.Tipo, TipoCombustivel, TipoGLP)
	}
}

func (p RevendedorParams) queryValues() url.Values {
	q := url.Values{}
	if cnpj := precosreferencia.DigitsOnly(p.CNPJ); cnpj != "" {
		q.Set("cnpj", cnpj)
	}
	if uf := strings.ToUpper(strings.TrimSpace(p.UF)); uf != "" {
		q.Set("uf", uf)
	}
	if mun := strings.TrimSpace(p.Municipio); mun != "" {
		q.Set("municipio", mun)
	}
	if p.Pagina > 0 {
		q.Set("pagina", strconv.Itoa(p.Pagina))
	}
	if p.TamanhoPagina > 0 {
		q.Set("tamanhoPagina", strconv.Itoa(p.TamanhoPagina))
	}
	return q
}

// FlexString accepts either a JSON string or JSON number and stores its string representation.
type FlexString string

// UnmarshalJSON decodes a JSON string, number, or null into FlexString.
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
	*f = FlexString(string(trimmed))
	return nil
}

// Revendedor represents a fuel or GLP reseller returned by revendedoresapi.anp.gov.br.
type Revendedor struct {
	CNPJ              string     `json:"cnpj,omitempty"`
	RazaoSocial       string     `json:"razaoSocial,omitempty"`
	NomeFantasia      string     `json:"nomeFantasia,omitempty"`
	CodigoSIMP        FlexString `json:"codigoSimp,omitempty"`
	NumeroAutorizacao FlexString `json:"numeroAutorizacao,omitempty"`
	DataPublicacao    string     `json:"dataPublicacao,omitempty"`
	Endereco          string     `json:"endereco,omitempty"`
	Numero            FlexString `json:"numero,omitempty"`
	Complemento       string     `json:"complemento,omitempty"`
	Bairro            string     `json:"bairro,omitempty"`
	CEP               string     `json:"cep,omitempty"`
	Municipio         string     `json:"municipio,omitempty"`
	UF                string     `json:"uf,omitempty"`
	Distribuidora     string     `json:"distribuidora,omitempty"`
	StatusSigaaf      string     `json:"statusSigaaf,omitempty"`
	Situacao          string     `json:"situacao,omitempty"`
	Classe            string     `json:"classe,omitempty"`
	Latitude          FlexString `json:"latitude,omitempty"`
	Longitude         FlexString `json:"longitude,omitempty"`
	SourceURL         string     `json:"sourceUrl,omitempty"`
	SourceRecord      string     `json:"sourceRecord,omitempty"`
}

// Revendedores queries the ANP Revendedores API (/v1/combustivel or /v1/glp)
// and returns matching reseller records together with the auditable coleta.Manifest.
func (c *Client) Revendedores(ctx context.Context, params RevendedorParams) ([]Revendedor, coleta.Manifest, error) {
	endpoint, err := params.endpoint()
	if err != nil {
		return nil, coleta.Manifest{}, err
	}

	targetURL := c.baseURL + endpoint
	if encoded := params.queryValues().Encode(); encoded != "" {
		targetURL += "?" + encoded
	}

	var raw json.RawMessage
	manifest, err := c.httpClient.GetJSON(ctx, targetURL, coleta.FetchOptions{
		CacheDays: params.CacheDays,
	}, &raw)
	if err != nil {
		return nil, manifest, err
	}

	items, err := decodeRevendedoresPayload(raw)
	if err != nil {
		return nil, manifest, fmt.Errorf("anp: decode revendedores from %s: %w", targetURL, err)
	}

	for i := range items {
		items[i].SourceURL = targetURL
		if simp := strings.TrimSpace(string(items[i].CodigoSIMP)); simp != "" {
			items[i].SourceRecord = simp
		} else if cnpj := precosreferencia.DigitsOnly(items[i].CNPJ); cnpj != "" {
			items[i].SourceRecord = cnpj
		} else {
			items[i].SourceRecord = fmt.Sprintf("idx:%d", i+1)
		}
	}
	return items, manifest, nil
}

func decodeRevendedoresPayload(raw json.RawMessage) ([]Revendedor, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var list []Revendedor
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var env struct {
		Data      []Revendedor `json:"data"`
		Resultado []Revendedor `json:"resultado"`
		Items     []Revendedor `json:"items"`
		Registros []Revendedor `json:"registros"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, err
	}
	switch {
	case env.Data != nil:
		return env.Data, nil
	case env.Resultado != nil:
		return env.Resultado, nil
	case env.Items != nil:
		return env.Items, nil
	case env.Registros != nil:
		return env.Registros, nil
	default:
		return nil, nil
	}
}
