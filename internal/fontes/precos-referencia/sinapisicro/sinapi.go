package sinapisicro

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

const (
	// TipoInsumo identifies a SINAPI input item (material, labor, or equipment).
	TipoInsumo = "insumo"

	// TipoComposicao identifies a SINAPI service composition.
	TipoComposicao = "composicao"
)

// Bool returns a pointer to v, useful for SINAPIDefaults.Desonerado and
// SICRODefaults.Desonerado.
func Bool(v bool) *bool {
	return &v
}

// SINAPIDefaults supplies fallback metadata when a single-UF or single-month
// SINAPI CSV omits UF, reference month/year, item type, or desonerado columns.
type SINAPIDefaults struct {
	Tipo          string
	UF            string
	MesReferencia int
	AnoReferencia int
	Desonerado    *bool
}

// SINAPIRecord represents one input (insumo) or composition (composição) row
// from a SINAPI reference table.
//
// Values represent median reference prices without BDI; BDI is never hardcoded
// in this package and must be applied externally by the caller.
type SINAPIRecord struct {
	Tipo          string                 `json:"tipo,omitempty"`
	Codigo        string                 `json:"codigo"`
	Descricao     string                 `json:"descricao"`
	Unidade       string                 `json:"unidade,omitempty"`
	OrigemPreco   string                 `json:"origemPreco,omitempty"`
	PrecoMediano  precosreferencia.Money `json:"precoMediano"`
	UF            string                 `json:"uf,omitempty"`
	MesReferencia int                    `json:"mesReferencia,omitempty"`
	AnoReferencia int                    `json:"anoReferencia,omitempty"`
	Referencia    string                 `json:"referencia,omitempty"`
	Desonerado    bool                   `json:"desonerado"`
	Classe        string                 `json:"classe,omitempty"`
	Grupo         string                 `json:"grupo,omitempty"`
	SourceURL     string                 `json:"sourceUrl,omitempty"`
	SourceRecord  string                 `json:"sourceRecord,omitempty"`
}

// StreamSINAPICSV streams a SINAPI CSV table from r, calling fn for each parsed
// SINAPIRecord. Supports ';' or ',' delimiters, UTF-8 (with or without BOM) or
// Latin-1/Windows-1252 encoding, and optional leading Caixa/IBGE preamble lines.
func StreamSINAPICSV(r io.Reader, sourceURL string, defaults SINAPIDefaults, fn func(SINAPIRecord) error) error {
	if fn == nil {
		return fmt.Errorf("sinapisicro: callback fn must not be nil")
	}

	var pre preambleMeta
	cr, err := precosreferencia.NewCSVReader(
		r,
		precosreferencia.WithHeaderMatcher(isSINAPIHeader),
		precosreferencia.WithPreambleHandler(func(line string) {
			inspectPreambleLine(line, &pre)
		}),
	)
	if err != nil {
		return err
	}
	hm := cr.HeaderMap()

	idxCodigo := hm.Find("codigo", "codigo do insumo", "codigo insumo", "codigo da composicao", "codigo composicao")
	idxDescricao := hm.Find("descricao", "descricao do insumo", "descricao insumo", "descricao da composicao", "descricao composicao")
	idxUnidade := hm.Find("unidade", "unidade de medida", "un", "unid")
	idxOrigem := hm.Find("origem de preco", "origem preco", "origem")
	idxPreco := hm.Find("preco mediano", "preco mediano r$", "custo total", "custo unitario", "preco")
	idxPrecoDeson := hm.Find("preco mediano desonerado", "custo desonerado", "preco desonerado")
	idxPrecoOner := hm.Find("preco mediano nao desonerado", "preco mediano onerado", "custo nao desonerado", "preco nao desonerado")
	idxUF := hm.Find("uf", "estado", "sigla uf")
	idxMes := hm.Find("mes", "mes referencia", "mes de referencia")
	idxAno := hm.Find("ano", "ano referencia", "ano de referencia")
	idxRef := hm.Find("referencia", "competencia", "mes ano", "mes ano referencia", "data referencia")
	idxDeson := hm.Find("desonerado", "regime", "desoneracao")
	idxTipo := hm.Find("tipo", "tipo item")
	idxClasse := hm.Find("classe", "sigla classe")
	idxGrupo := hm.Find("grupo")

	if idxPreco < 0 && defaults.Desonerado != nil {
		if *defaults.Desonerado && idxPrecoDeson >= 0 {
			idxPreco = idxPrecoDeson
		} else if !*defaults.Desonerado && idxPrecoOner >= 0 {
			idxPreco = idxPrecoOner
		}
	}
	if idxPreco < 0 {
		idxPreco = hm.Find("preco mediano desonerado", "preco mediano nao desonerado")
	}

	if idxCodigo < 0 || idxDescricao < 0 || idxPreco < 0 {
		return fmt.Errorf("%w: need Codigo, Descricao, and Preco Mediano", ErrMissingSINAPIColumn)
	}

	rowNum := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("sinapisicro: read SINAPI CSV row %d: %w", rowNum+1, err)
		}
		rowNum++

		codigo := precosreferencia.ValueAt(row, idxCodigo)
		desc := precosreferencia.ValueAt(row, idxDescricao)
		precoRaw := precosreferencia.ValueAt(row, idxPreco)
		if codigo == "" && desc == "" && precoRaw == "" {
			continue
		}

		preco, err := precosreferencia.ParseMoney(precoRaw)
		if err != nil {
			return fmt.Errorf("sinapisicro: SINAPI row %d preco mediano %q: %w", rowNum, precoRaw, err)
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
		} else if idxPreco == idxPrecoDeson && idxPrecoDeson >= 0 {
			desonerado = true
		}

		tipo := precosreferencia.ValueAt(row, idxTipo)
		if tipo == "" {
			tipo = defaults.Tipo
		}
		if tipo == "" {
			if hm.Find("codigo da composicao", "codigo composicao") >= 0 {
				tipo = TipoComposicao
			} else if hm.Find("codigo do insumo", "codigo insumo") >= 0 {
				tipo = TipoInsumo
			}
		}

		rec := SINAPIRecord{
			Tipo:          tipo,
			Codigo:        codigo,
			Descricao:     desc,
			Unidade:       precosreferencia.ValueAt(row, idxUnidade),
			OrigemPreco:   precosreferencia.ValueAt(row, idxOrigem),
			PrecoMediano:  preco,
			UF:            uf,
			MesReferencia: mes,
			AnoReferencia: ano,
			Referencia:    ref,
			Desonerado:    desonerado,
			Classe:        precosreferencia.ValueAt(row, idxClasse),
			Grupo:         precosreferencia.ValueAt(row, idxGrupo),
			SourceURL:     sourceURL,
			SourceRecord:  buildEngineeringRecordID(codigo, uf, ref, desonerado, rowNum),
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// ParseSINAPICSV parses all SINAPI records from r into a slice.
func ParseSINAPICSV(r io.Reader, sourceURL string, defaults SINAPIDefaults) ([]SINAPIRecord, error) {
	var out []SINAPIRecord
	err := StreamSINAPICSV(r, sourceURL, defaults, func(rec SINAPIRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func isSINAPIHeader(_ string, fields []string) bool {
	hm := precosreferencia.NewHeaderMap(fields)
	hasCode := hm.Find("codigo", "codigo do insumo", "codigo insumo", "codigo da composicao", "codigo composicao") >= 0
	hasDesc := hm.Find("descricao", "descricao do insumo", "descricao insumo", "descricao da composicao", "descricao composicao") >= 0
	hasPrice := hm.Find("preco mediano", "preco mediano r$", "custo total", "custo unitario", "preco", "preco mediano desonerado", "preco mediano nao desonerado") >= 0
	return hasCode && hasDesc && hasPrice
}

func resolveReferencia(rawRef, rawMes, rawAno string, defMes, defAno int, pre preambleMeta) (mes, ano int, ref string) {
	if rawRef != "" {
		m, y, canon := parseReferencia(rawRef)
		if m > 0 && y > 0 {
			return m, y, canon
		}
		ref = rawRef
	}
	if rawMes != "" {
		if m, err := strconv.Atoi(strings.TrimSpace(rawMes)); err == nil && m >= 1 && m <= 12 {
			mes = m
		}
	}
	if rawAno != "" {
		if y, err := strconv.Atoi(strings.TrimSpace(rawAno)); err == nil && y >= 1990 {
			ano = y
		}
	}
	if mes == 0 {
		mes = defMes
	}
	if ano == 0 {
		ano = defAno
	}
	if mes == 0 {
		mes = pre.mes
	}
	if ano == 0 {
		ano = pre.ano
	}
	if ref == "" && mes > 0 && ano > 0 {
		ref = fmt.Sprintf("%04d-%02d", ano, mes)
	} else if ref == "" {
		ref = pre.referencia
	}
	return mes, ano, ref
}

func buildEngineeringRecordID(codigo, uf, ref string, desonerado bool, rowNum int) string {
	regime := "onerado"
	if desonerado {
		regime = "desonerado"
	}
	if codigo != "" && uf != "" && ref != "" {
		return fmt.Sprintf("%s|%s|%s|%s", codigo, uf, ref, regime)
	}
	if codigo != "" {
		return fmt.Sprintf("%s|row:%d", codigo, rowNum)
	}
	return fmt.Sprintf("row:%d", rowNum)
}
