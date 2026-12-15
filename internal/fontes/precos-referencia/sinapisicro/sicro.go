package sinapisicro

import (
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

// SICRODefaults supplies fallback metadata when a single-UF or single-month
// SICRO CSV omits UF, reference month/year, item type, or desonerado columns.
type SICRODefaults struct {
	Tipo          string
	UF            string
	MesReferencia int
	AnoReferencia int
	Desonerado    *bool
}

// SICRORecord represents one item or composition row from a DNIT SICRO
// (Sistema de Custos Referenciais de Obras) tabular export.
//
// CustoUnitario is stored in centavos without any hardcoded BDI percentage.
// BDI rates vary by date, contract size, tax regime, and SELIC and must be
// supplied externally by the caller/auditor.
type SICRORecord struct {
	Tipo                    string                  `json:"tipo,omitempty"`
	Codigo                  string                  `json:"codigo"`
	Descricao               string                  `json:"descricao"`
	Unidade                 string                  `json:"unidade,omitempty"`
	CustoUnitario           precosreferencia.Money  `json:"custoUnitario"`
	CustoHorarioProdutivo   *precosreferencia.Money `json:"custoHorarioProdutivo,omitempty"`
	CustoHorarioImprodutivo *precosreferencia.Money `json:"custoHorarioImprodutivo,omitempty"`
	UF                      string                  `json:"uf,omitempty"`
	MesReferencia           int                     `json:"mesReferencia,omitempty"`
	AnoReferencia           int                     `json:"anoReferencia,omitempty"`
	Referencia              string                  `json:"referencia,omitempty"`
	Desonerado              bool                    `json:"desonerado"`
	Observacao              string                  `json:"observacao,omitempty"`
	SourceURL               string                  `json:"sourceUrl,omitempty"`
	SourceRecord            string                  `json:"sourceRecord,omitempty"`
}

// StreamSICROCSV streams a SICRO/DNIT CSV table from r, calling fn for each
// parsed SICRORecord. Supports ';' or ',' delimiters, UTF-8 (with or without
// BOM) or Latin-1/Windows-1252 encoding, and optional leading DNIT preamble lines.
func StreamSICROCSV(r io.Reader, sourceURL string, defaults SICRODefaults, fn func(SICRORecord) error) error {
	if fn == nil {
		return fmt.Errorf("sinapisicro: callback fn must not be nil")
	}

	var pre preambleMeta
	cr, err := precosreferencia.NewCSVReader(
		r,
		precosreferencia.WithHeaderMatcher(isSICROHeader),
		precosreferencia.WithPreambleHandler(func(line string) {
			inspectPreambleLine(line, &pre)
		}),
	)
	if err != nil {
		return err
	}
	hm := cr.HeaderMap()

	idxCodigo := hm.Find("codigo", "codigo sicro", "codigo servico", "codigo insumo")
	idxDescricao := hm.Find("descricao", "descricao do servico", "descricao servico", "descricao insumo")
	idxUnidade := hm.Find("unidade", "unidade de medida", "un", "unid")
	idxCusto := hm.Find("custo unitario", "custo unitario r$", "custo unitario de referencia", "preco unitario", "custo", "valor unitario")
	idxCHP := hm.Find("custo horario produtivo", "chp", "produtivo")
	idxCHI := hm.Find("custo horario improdutivo", "chi", "improdutivo")
	idxUF := hm.Find("uf", "estado", "sigla uf")
	idxMes := hm.Find("mes", "mes referencia", "mes de referencia")
	idxAno := hm.Find("ano", "ano referencia", "ano de referencia")
	idxRef := hm.Find("referencia", "competencia", "mes ano", "mes ano referencia", "data base")
	idxDeson := hm.Find("desonerado", "regime", "desoneracao")
	idxTipo := hm.Find("tipo", "grupo", "categoria")
	idxObs := hm.Find("observacao", "observacoes", "obs")

	if idxCodigo < 0 || idxDescricao < 0 || (idxCusto < 0 && idxCHP < 0) {
		return fmt.Errorf("%w: need Codigo, Descricao, and Custo Unitario (or CHP)", ErrMissingSICROColumn)
	}

	rowNum := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("sinapisicro: read SICRO CSV row %d: %w", rowNum+1, err)
		}
		rowNum++

		codigo := precosreferencia.ValueAt(row, idxCodigo)
		desc := precosreferencia.ValueAt(row, idxDescricao)
		custoRaw := precosreferencia.ValueAt(row, idxCusto)
		chpRaw := precosreferencia.ValueAt(row, idxCHP)
		if codigo == "" && desc == "" && custoRaw == "" && chpRaw == "" {
			continue
		}

		// Equipment rows may report productive/unproductive hourly costs without a
		// separate Custo Unitario value; fall back to CHP when Custo Unitario is empty.
		primaryRaw := custoRaw
		if primaryRaw == "" && chpRaw != "" {
			primaryRaw = chpRaw
		}
		custo, err := precosreferencia.ParseMoney(primaryRaw)
		if err != nil {
			return fmt.Errorf("sinapisicro: SICRO row %d custo unitario %q: %w", rowNum, primaryRaw, err)
		}

		chp, err := precosreferencia.ParseOptionalMoney(chpRaw)
		if err != nil {
			return fmt.Errorf("sinapisicro: SICRO row %d custo horario produtivo: %w", rowNum, err)
		}
		chi, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, idxCHI))
		if err != nil {
			return fmt.Errorf("sinapisicro: SICRO row %d custo horario improdutivo: %w", rowNum, err)
		}

		uf := strings.ToUpper(precosreferencia.ValueAt(row, idxUF))
		if uf == "" {
			uf = strings.ToUpper(strings.TrimSpace(defaults.UF))
		}
		if uf == "" {
			uf = pre.uf
		}

		mes, ano, ref := resolveReferencia(
			precosreferencia.ValueAt(row, idxRef),
			precosreferencia.ValueAt(row, idxMes),
			precosreferencia.ValueAt(row, idxAno),
			defaults.MesReferencia,
			defaults.AnoReferencia,
			pre,
		)

		desonerado := false
		if d, ok := parseDesoneradoValue(precosreferencia.ValueAt(row, idxDeson)); ok {
			desonerado = d
		} else if defaults.Desonerado != nil {
			desonerado = *defaults.Desonerado
		} else if pre.desonerado != nil {
			desonerado = *pre.desonerado
		}

		tipo := precosreferencia.ValueAt(row, idxTipo)
		if tipo == "" {
			tipo = defaults.Tipo
		}

		rec := SICRORecord{
			Tipo:                    tipo,
			Codigo:                  codigo,
			Descricao:               desc,
			Unidade:                 precosreferencia.ValueAt(row, idxUnidade),
			CustoUnitario:           custo,
			CustoHorarioProdutivo:   chp,
			CustoHorarioImprodutivo: chi,
			UF:                      uf,
			MesReferencia:           mes,
			AnoReferencia:           ano,
			Referencia:              ref,
			Desonerado:              desonerado,
			Observacao:              precosreferencia.ValueAt(row, idxObs),
			SourceURL:               sourceURL,
			SourceRecord:            buildEngineeringRecordID(codigo, uf, ref, desonerado, rowNum),
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// ParseSICROCSV parses all SICRO records from r into a slice.
func ParseSICROCSV(r io.Reader, sourceURL string, defaults SICRODefaults) ([]SICRORecord, error) {
	var out []SICRORecord
	err := StreamSICROCSV(r, sourceURL, defaults, func(rec SICRORecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func isSICROHeader(_ string, fields []string) bool {
	hm := precosreferencia.NewHeaderMap(fields)
	hasCode := hm.Find("codigo", "codigo sicro", "codigo servico", "codigo insumo") >= 0
	hasDesc := hm.Find("descricao", "descricao do servico", "descricao servico", "descricao insumo") >= 0
	hasCost := hm.Find("custo unitario", "custo unitario r$", "custo unitario de referencia", "preco unitario", "custo", "valor unitario", "custo horario produtivo", "chp") >= 0
	return hasCode && hasDesc && hasCost
}
