package anp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

// PriceRecord represents one row from an official ANP Série Histórica weekly
// fuel/GLP price survey CSV.
//
// Note: ValorVenda and ValorCompra are comparative researched market prices,
// NOT legal price ceilings.
type PriceRecord struct {
	Regiao       string                  `json:"regiao,omitempty"`
	Estado       string                  `json:"estado,omitempty"`
	Municipio    string                  `json:"municipio,omitempty"`
	Revenda      string                  `json:"revenda,omitempty"`
	CNPJ         string                  `json:"cnpj,omitempty"`
	Rua          string                  `json:"rua,omitempty"`
	NumeroRua    string                  `json:"numeroRua,omitempty"`
	Complemento  string                  `json:"complemento,omitempty"`
	Bairro       string                  `json:"bairro,omitempty"`
	CEP          string                  `json:"cep,omitempty"`
	Produto      string                  `json:"produto"`
	DataColeta   string                  `json:"dataColeta,omitempty"`
	Data         time.Time               `json:"data,omitempty"`
	ValorVenda   precosreferencia.Money  `json:"valorVenda"`
	ValorCompra  *precosreferencia.Money `json:"valorCompra,omitempty"`
	Unidade      string                  `json:"unidade,omitempty"`
	Bandeira     string                  `json:"bandeira,omitempty"`
	SourceURL    string                  `json:"sourceUrl,omitempty"`
	SourceRecord string                  `json:"sourceRecord,omitempty"`
}

// StreamCSV streams an official ANP Série Histórica CSV from r, calling fn for
// each parsed PriceRecord. Supports ';' or ',' delimiters and UTF-8 (with or
// without BOM) or Latin-1/Windows-1252 encoding.
//
// If fn returns a non-nil error, streaming stops immediately and returns that error.
func StreamCSV(r io.Reader, sourceURL string, fn func(PriceRecord) error) error {
	if fn == nil {
		return fmt.Errorf("anp: callback fn must not be nil")
	}
	cr, err := precosreferencia.NewCSVReader(r)
	if err != nil {
		return err
	}
	hm := cr.HeaderMap()

	idxRegiao := hm.Find("regiao sigla", "regiao")
	idxEstado := hm.Find("estado sigla", "uf", "estado")
	idxMunicipio := hm.Find("municipio")
	idxRevenda := hm.Find("revenda", "razao social")
	idxCNPJ := hm.Find("cnpj da revenda", "cnpj")
	idxRua := hm.Find("nome da rua", "endereco", "logradouro")
	idxNum := hm.Find("numero rua", "numero")
	idxCompl := hm.Find("complemento")
	idxBairro := hm.Find("bairro")
	idxCEP := hm.Find("cep")
	idxProduto := hm.Find("produto")
	idxData := hm.Find("data da coleta", "data coleta")
	idxVenda := hm.Find("valor de venda", "valor venda", "preco de venda", "preco venda")
	idxCompra := hm.Find("valor de compra", "valor compra", "preco de compra", "preco compra")
	idxUnidade := hm.Find("unidade de medida", "unidade")
	idxBandeira := hm.Find("bandeira")

	if idxProduto < 0 || idxVenda < 0 {
		return fmt.Errorf("%w: need Produto and Valor de Venda", ErrMissingPriceColumn)
	}

	rowNum := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("anp: read CSV row %d: %w", rowNum+1, err)
		}
		rowNum++

		vendaRaw := precosreferencia.ValueAt(row, idxVenda)
		venda, err := precosreferencia.ParseMoney(vendaRaw)
		if err != nil {
			return fmt.Errorf("anp: row %d valor de venda %q: %w", rowNum, vendaRaw, err)
		}

		compra, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, idxCompra))
		if err != nil {
			return fmt.Errorf("anp: row %d valor de compra: %w", rowNum, err)
		}

		dataRaw := precosreferencia.ValueAt(row, idxData)
		rec := PriceRecord{
			Regiao:      precosreferencia.ValueAt(row, idxRegiao),
			Estado:      strings.ToUpper(precosreferencia.ValueAt(row, idxEstado)),
			Municipio:   precosreferencia.ValueAt(row, idxMunicipio),
			Revenda:     precosreferencia.ValueAt(row, idxRevenda),
			CNPJ:        precosreferencia.ValueAt(row, idxCNPJ),
			Rua:         precosreferencia.ValueAt(row, idxRua),
			NumeroRua:   precosreferencia.ValueAt(row, idxNum),
			Complemento: precosreferencia.ValueAt(row, idxCompl),
			Bairro:      precosreferencia.ValueAt(row, idxBairro),
			CEP:         precosreferencia.ValueAt(row, idxCEP),
			Produto:     precosreferencia.ValueAt(row, idxProduto),
			DataColeta:  dataRaw,
			Data:        parseANPDate(dataRaw),
			ValorVenda:  venda,
			ValorCompra: compra,
			Unidade:     precosreferencia.ValueAt(row, idxUnidade),
			Bandeira:    precosreferencia.ValueAt(row, idxBandeira),
			SourceURL:   sourceURL,
		}
		rec.SourceRecord = buildPriceRecordID(rec, rowNum)

		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// ParseCSV parses all ANP Série Histórica records from r into a slice.
// For large files, prefer StreamCSV to process records with constant memory.
func ParseCSV(r io.Reader, sourceURL string) ([]PriceRecord, error) {
	var out []PriceRecord
	err := StreamCSV(r, sourceURL, func(rec PriceRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FetchCSV downloads rawURL (or a path relative to BaseURL) via coleta.Client,
// streams all parsed PriceRecord values into fn, and returns the coleta.Manifest.
func (c *Client) FetchCSV(ctx context.Context, rawURL string, opts coleta.FetchOptions, fn func(PriceRecord) error) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, fmt.Errorf("anp: callback fn must not be nil")
	}
	targetURL := c.resolveURL(rawURL)
	resp, err := c.httpClient.Get(ctx, targetURL, opts)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamCSV(bytes.NewReader(resp.Body), targetURL, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseCSVURL downloads rawURL via coleta.Client and returns all parsed records
// along with the auditable coleta.Manifest.
func (c *Client) ParseCSVURL(ctx context.Context, rawURL string, opts coleta.FetchOptions) ([]PriceRecord, coleta.Manifest, error) {
	var out []PriceRecord
	manifest, err := c.FetchCSV(ctx, rawURL, opts, func(rec PriceRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

func parseANPDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{"02/01/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func buildPriceRecordID(rec PriceRecord, rowNum int) string {
	digits := precosreferencia.DigitsOnly(rec.CNPJ)
	if digits != "" && rec.Produto != "" && rec.DataColeta != "" {
		return fmt.Sprintf("%s|%s|%s", digits, rec.Produto, rec.DataColeta)
	}
	return fmt.Sprintf("row:%d", rowNum)
}
