package bpscmed

import (
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

// BPSRecord represents one purchase row from a compiled BPS (Banco de Preços
// em Saúde) CSV file published by the Brazilian Ministry of Health.
type BPSRecord struct {
	CodigoBR            string                 `json:"codigoBr,omitempty"`
	DescricaoCATMAT     string                 `json:"descricaoCatmat,omitempty"`
	UnidadeFornecimento string                 `json:"unidadeFornecimento,omitempty"`
	Generico            bool                   `json:"generico"`
	RegistroAnvisa      string                 `json:"registroAnvisa,omitempty"`
	DataCompra          string                 `json:"dataCompra,omitempty"`
	DataInsercao        string                 `json:"dataInsercao,omitempty"`
	Fabricante          string                 `json:"fabricante,omitempty"`
	Fornecedor          string                 `json:"fornecedor,omitempty"`
	CNPJFornecedor      string                 `json:"cnpjFornecedor,omitempty"`
	Instituicao         string                 `json:"instituicao,omitempty"`
	CNPJInstituicao     string                 `json:"cnpjInstituicao,omitempty"`
	Municipio           string                 `json:"municipio,omitempty"`
	UF                  string                 `json:"uf,omitempty"`
	Modalidade          string                 `json:"modalidade,omitempty"`
	TipoCompra          string                 `json:"tipoCompra,omitempty"`
	Quantidade          float64                `json:"quantidade,omitempty"`
	PrecoUnitario       precosreferencia.Money `json:"precoUnitario"`
	SourceURL           string                 `json:"sourceUrl,omitempty"`
	SourceRecord        string                 `json:"sourceRecord,omitempty"`
}

// StreamBPSCSV streams a compiled BPS CSV file from r, calling fn for each
// parsed BPSRecord. Supports ';' or ',' delimiters, UTF-8 (with or without BOM)
// or Latin-1/Windows-1252 encoding, and optional leading preamble lines.
func StreamBPSCSV(r io.Reader, sourceURL string, fn func(BPSRecord) error) error {
	if fn == nil {
		return fmt.Errorf("bpscmed: callback fn must not be nil")
	}

	cr, err := precosreferencia.NewCSVReader(r, precosreferencia.WithHeaderMatcher(isBPSHeader))
	if err != nil {
		return err
	}
	hm := cr.HeaderMap()

	idxCodigoBR := hm.Find("codigo br", "cod br", "codigo catmat", "catmat")
	idxDescricao := hm.Find("descricao catmat", "descricao do item", "descricao item", "descricao")
	idxUnidade := hm.Find("unidade de fornecimento", "unidade fornecimento", "unid fornecimento", "unidade")
	idxGenerico := hm.Find("generico")
	idxRegistro := hm.Find("registro anvisa", "reg anvisa", "registro")
	idxCompra := hm.Find("compra", "data compra", "data da compra")
	idxInsercao := hm.Find("insercao", "data insercao", "data de insercao")
	idxFabricante := hm.Find("fabricante")
	idxFornecedor := hm.Find("fornecedor", "nome fornecedor", "razao social fornecedor")
	idxCNPJForn := hm.Find("cnpj fornecedor", "cnpj do fornecedor")
	idxInstituicao := hm.Find("nome instituicao", "instituicao", "nome da instituicao", "orgao", "nome do orgao")
	idxCNPJInst := hm.Find("cnpj instituicao", "cnpj da instituicao", "cnpj orgao")
	idxMunicipio := hm.Find("municipio instituicao", "municipio")
	idxUF := hm.Find("uf", "uf instituicao", "estado")
	idxModalidade := hm.Find("modalidade compra", "modalidade da compra", "modalidade")
	idxTipoCompra := hm.Find("tipo compra", "tipo de compra")
	idxQtd := hm.Find("qtd itens comprados", "quantidade", "qtd", "qtd comprada")
	idxPrecoUnit := hm.Find("preco unitario", "valor unitario", "preco unit")

	if idxCodigoBR < 0 || idxPrecoUnit < 0 {
		return fmt.Errorf("%w: need Codigo BR and Preco Unitario", ErrMissingBPSColumn)
	}

	rowNum := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("bpscmed: read BPS CSV row %d: %w", rowNum+1, err)
		}
		rowNum++

		codigoBR := precosreferencia.ValueAt(row, idxCodigoBR)
		precoRaw := precosreferencia.ValueAt(row, idxPrecoUnit)
		if codigoBR == "" && precoRaw == "" {
			continue
		}

		preco, err := precosreferencia.ParseMoney(precoRaw)
		if err != nil {
			return fmt.Errorf("bpscmed: BPS row %d preco unitario %q: %w", rowNum, precoRaw, err)
		}

		var qtd float64
		if qtdRaw := precosreferencia.ValueAt(row, idxQtd); qtdRaw != "" {
			qtd, err = precosreferencia.ParseFloatBR(qtdRaw)
			if err != nil {
				return fmt.Errorf("bpscmed: BPS row %d quantidade %q: %w", rowNum, qtdRaw, err)
			}
		}

		generico, _ := precosreferencia.ParseBoolBR(precosreferencia.ValueAt(row, idxGenerico))
		rec := BPSRecord{
			CodigoBR:            codigoBR,
			DescricaoCATMAT:     precosreferencia.ValueAt(row, idxDescricao),
			UnidadeFornecimento: precosreferencia.ValueAt(row, idxUnidade),
			Generico:            generico,
			RegistroAnvisa:      precosreferencia.ValueAt(row, idxRegistro),
			DataCompra:          precosreferencia.ValueAt(row, idxCompra),
			DataInsercao:        precosreferencia.ValueAt(row, idxInsercao),
			Fabricante:          precosreferencia.ValueAt(row, idxFabricante),
			Fornecedor:          precosreferencia.ValueAt(row, idxFornecedor),
			CNPJFornecedor:      precosreferencia.ValueAt(row, idxCNPJForn),
			Instituicao:         precosreferencia.ValueAt(row, idxInstituicao),
			CNPJInstituicao:     precosreferencia.ValueAt(row, idxCNPJInst),
			Municipio:           precosreferencia.ValueAt(row, idxMunicipio),
			UF:                  strings.ToUpper(precosreferencia.ValueAt(row, idxUF)),
			Modalidade:          precosreferencia.ValueAt(row, idxModalidade),
			TipoCompra:          precosreferencia.ValueAt(row, idxTipoCompra),
			Quantidade:          qtd,
			PrecoUnitario:       preco,
			SourceURL:           sourceURL,
			SourceRecord:        buildBPSRecordID(codigoBR, precosreferencia.ValueAt(row, idxCNPJForn), precosreferencia.ValueAt(row, idxCompra), rowNum),
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// ParseBPSCSV parses all BPS records from r into a slice.
// For large annual compiled files, prefer StreamBPSCSV.
func ParseBPSCSV(r io.Reader, sourceURL string) ([]BPSRecord, error) {
	var out []BPSRecord
	err := StreamBPSCSV(r, sourceURL, func(rec BPSRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func isBPSHeader(_ string, fields []string) bool {
	hm := precosreferencia.NewHeaderMap(fields)
	hasCode := hm.Find("codigo br", "cod br", "codigo catmat", "catmat") >= 0
	hasPrice := hm.Find("preco unitario", "valor unitario", "preco unit") >= 0
	return hasCode && hasPrice
}

func buildBPSRecordID(codigoBR, cnpjForn, dataCompra string, rowNum int) string {
	digits := precosreferencia.DigitsOnly(cnpjForn)
	if codigoBR != "" && digits != "" && dataCompra != "" {
		return fmt.Sprintf("%s|%s|%s|%d", codigoBR, digits, dataCompra, rowNum)
	}
	if codigoBR != "" {
		return fmt.Sprintf("%s|row:%d", codigoBR, rowNum)
	}
	return fmt.Sprintf("row:%d", rowNum)
}
