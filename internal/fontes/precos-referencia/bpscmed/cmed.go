package bpscmed

import (
	"fmt"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia"
)

// CMEDRecord represents one presentation row from the official CMED/Anvisa
// medicine price table.
//
// Legal ceiling note: PMVG (Preço Máximo de Venda ao Governo) is the mandatory
// legal price ceiling for government purchases subject to CAP (Coeficiente de
// Adequação de Preços), CONFAZ 87 exemptions, or judicial orders.
type CMEDRecord struct {
	Substancia        string                            `json:"substancia,omitempty"`
	CNPJ              string                            `json:"cnpj,omitempty"`
	Laboratorio       string                            `json:"laboratorio,omitempty"`
	CodigoGGREM       string                            `json:"codigoGgrem,omitempty"`
	Registro          string                            `json:"registro,omitempty"`
	EAN1              string                            `json:"ean1,omitempty"`
	EAN2              string                            `json:"ean2,omitempty"`
	EAN3              string                            `json:"ean3,omitempty"`
	Produto           string                            `json:"produto,omitempty"`
	Apresentacao      string                            `json:"apresentacao,omitempty"`
	ClasseTerapeutica string                            `json:"classeTerapeutica,omitempty"`
	TipoProduto       string                            `json:"tipoProduto,omitempty"`
	RegimePreco       string                            `json:"regimePreco,omitempty"`
	PFSemImpostos     *precosreferencia.Money           `json:"pfSemImpostos,omitempty"`
	PF                map[string]precosreferencia.Money `json:"pf,omitempty"`
	PMCSemImpostos    *precosreferencia.Money           `json:"pmcSemImpostos,omitempty"`
	PMC               map[string]precosreferencia.Money `json:"pmc,omitempty"`
	PMVGSemImpostos   *precosreferencia.Money           `json:"pmvgSemImpostos,omitempty"`
	// PMVG stores the Preço Máximo de Venda ao Governo by ICMS tax rate (e.g. "0%", "18%", "17% ALC"),
	// which is the legal ceiling for public procurement when CAP/CONFAZ 87/judicial rules apply.
	PMVG            map[string]precosreferencia.Money `json:"pmvg,omitempty"`
	CAP             bool                              `json:"cap"`
	CONFAZ87        bool                              `json:"confaz87"`
	ICMS0           bool                              `json:"icms0"`
	AnaliseRecursal string                            `json:"analiseRecursal,omitempty"`
	ListaConcessao  string                            `json:"listaConcessao,omitempty"`
	Comercializacao string                            `json:"comercializacao,omitempty"`
	Tarja           string                            `json:"tarja,omitempty"`
	SourceURL       string                            `json:"sourceUrl,omitempty"`
	SourceRecord    string                            `json:"sourceRecord,omitempty"`
}

// PFForAliquota looks up the Preço Fábrica for the given ICMS rate (e.g. "18%", "18", "17.5% ALC").
func (r CMEDRecord) PFForAliquota(aliquota string) (precosreferencia.Money, bool) {
	return lookupRate(r.PF, aliquota)
}

// PMCForAliquota looks up the Preço Máximo ao Consumidor for the given ICMS rate.
func (r CMEDRecord) PMCForAliquota(aliquota string) (precosreferencia.Money, bool) {
	return lookupRate(r.PMC, aliquota)
}

// PMVGForAliquota looks up the Preço Máximo de Venda ao Governo (legal ceiling) for the given ICMS rate.
func (r CMEDRecord) PMVGForAliquota(aliquota string) (precosreferencia.Money, bool) {
	return lookupRate(r.PMVG, aliquota)
}

func lookupRate(m map[string]precosreferencia.Money, aliquota string) (precosreferencia.Money, bool) {
	if len(m) == 0 {
		return precosreferencia.Money{}, false
	}
	want := normalizeRateKey(aliquota)
	if want == "" {
		return precosreferencia.Money{}, false
	}
	if v, ok := m[want]; ok {
		return v, true
	}
	for k, v := range m {
		if normalizeRateKey(k) == want {
			return v, true
		}
	}
	return precosreferencia.Money{}, false
}

func normalizeRateKey(s string) string {
	norm := precosreferencia.NormalizeHeader(s)
	if norm == "" {
		return ""
	}
	tokens := strings.Fields(norm)
	if len(tokens) == 0 {
		return ""
	}
	// Rejoin decimal numbers split by NormalizeHeader (e.g. "17 5%" -> "17.5%").
	if len(tokens) >= 2 && strings.HasSuffix(tokens[1], "%") && isDigits(tokens[0]) && isDigits(strings.TrimSuffix(tokens[1], "%")) {
		num := tokens[0] + "." + tokens[1]
		if len(tokens) > 2 {
			return num + " " + strings.ToUpper(strings.Join(tokens[2:], " "))
		}
		return num
	}
	if !strings.Contains(tokens[0], "%") && isDigits(tokens[0]) {
		tokens[0] += "%"
	}
	out := strings.Join(tokens, " ")
	return strings.ToUpper(out)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

type rateColumn struct {
	index int
	key   string
}

// StreamCMEDCSV streams a CMED/Anvisa CSV table from r, skipping any leading
// preamble/notes lines before the header row, calling fn for each CMEDRecord.
func StreamCMEDCSV(r io.Reader, sourceURL string, fn func(CMEDRecord) error) error {
	if fn == nil {
		return fmt.Errorf("bpscmed: callback fn must not be nil")
	}

	cr, err := precosreferencia.NewCSVReader(r, precosreferencia.WithHeaderMatcher(isCMEDHeader))
	if err != nil {
		return err
	}
	hm := cr.HeaderMap()

	idxSubstancia := hm.Find("substancia", "principio ativo")
	idxCNPJ := hm.Find("cnpj")
	idxLab := hm.Find("laboratorio")
	idxGGREM := hm.Find("codigo ggrem", "ggrem")
	idxRegistro := hm.Find("registro")
	idxEAN1 := hm.Find("ean 1", "ean1", "ean")
	idxEAN2 := hm.Find("ean 2", "ean2")
	idxEAN3 := hm.Find("ean 3", "ean3")
	idxProduto := hm.Find("produto")
	idxApresentacao := hm.Find("apresentacao")
	idxClasse := hm.Find("classe terapeutica")
	idxTipo := hm.Find("tipo de produto status do produto", "tipo de produto", "tipo produto")
	idxRegime := hm.Find("regime de preco", "regime preco")
	idxPFSemImp := hm.Find("pf sem impostos", "pf sem imposto")
	idxPMCSemImp := hm.Find("pmc sem impostos", "pmc sem imposto")
	idxPMVGSemImp := hm.Find("pmvg sem impostos", "pmvg sem imposto")
	idxCAP := hm.Find("cap")
	idxCONFAZ := hm.Find("confaz 87", "confaz87")
	idxICMS0 := hm.Find("icms 0%", "icms 0", "icms0")
	idxAnalise := hm.Find("analise recursal")
	idxLista := hm.Find("lista de concessao de credito tributario pis cofins", "lista de concessao", "lista concessao")
	idxTarja := hm.Find("tarja")

	idxComerc := -1
	if cols := hm.ColumnsWithPrefix("comercializacao"); len(cols) > 0 {
		idxComerc = cols[0].Index
	}

	if idxSubstancia < 0 && idxGGREM < 0 && idxRegistro < 0 {
		return fmt.Errorf("%w: need Substancia, Codigo GGREM, or Registro", ErrMissingCMEDColumn)
	}

	pfCols := collectRateColumns(hm, "pf", idxPFSemImp)
	pmcCols := collectRateColumns(hm, "pmc", idxPMCSemImp)
	pmvgCols := collectRateColumns(hm, "pmvg", idxPMVGSemImp)

	rowNum := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("bpscmed: read CMED CSV row %d: %w", rowNum+1, err)
		}
		rowNum++

		subst := precosreferencia.ValueAt(row, idxSubstancia)
		ggrem := precosreferencia.ValueAt(row, idxGGREM)
		reg := precosreferencia.ValueAt(row, idxRegistro)
		prod := precosreferencia.ValueAt(row, idxProduto)
		if subst == "" && ggrem == "" && reg == "" && prod == "" {
			continue
		}

		pfSem, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, idxPFSemImp))
		if err != nil {
			return fmt.Errorf("bpscmed: CMED row %d PF sem impostos: %w", rowNum, err)
		}
		pmcSem, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, idxPMCSemImp))
		if err != nil {
			return fmt.Errorf("bpscmed: CMED row %d PMC sem impostos: %w", rowNum, err)
		}
		pmvgSem, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, idxPMVGSemImp))
		if err != nil {
			return fmt.Errorf("bpscmed: CMED row %d PMVG sem impostos: %w", rowNum, err)
		}

		pfMap, err := parseRateMap(row, pfCols, rowNum, "PF")
		if err != nil {
			return err
		}
		pmcMap, err := parseRateMap(row, pmcCols, rowNum, "PMC")
		if err != nil {
			return err
		}
		pmvgMap, err := parseRateMap(row, pmvgCols, rowNum, "PMVG")
		if err != nil {
			return err
		}

		capVal, _ := precosreferencia.ParseBoolBR(precosreferencia.ValueAt(row, idxCAP))
		confazVal, _ := precosreferencia.ParseBoolBR(precosreferencia.ValueAt(row, idxCONFAZ))
		icms0Val, _ := precosreferencia.ParseBoolBR(precosreferencia.ValueAt(row, idxICMS0))

		rec := CMEDRecord{
			Substancia:        subst,
			CNPJ:              precosreferencia.ValueAt(row, idxCNPJ),
			Laboratorio:       precosreferencia.ValueAt(row, idxLab),
			CodigoGGREM:       ggrem,
			Registro:          reg,
			EAN1:              precosreferencia.ValueAt(row, idxEAN1),
			EAN2:              precosreferencia.ValueAt(row, idxEAN2),
			EAN3:              precosreferencia.ValueAt(row, idxEAN3),
			Produto:           prod,
			Apresentacao:      precosreferencia.ValueAt(row, idxApresentacao),
			ClasseTerapeutica: precosreferencia.ValueAt(row, idxClasse),
			TipoProduto:       precosreferencia.ValueAt(row, idxTipo),
			RegimePreco:       precosreferencia.ValueAt(row, idxRegime),
			PFSemImpostos:     pfSem,
			PF:                pfMap,
			PMCSemImpostos:    pmcSem,
			PMC:               pmcMap,
			PMVGSemImpostos:   pmvgSem,
			PMVG:              pmvgMap,
			CAP:               capVal,
			CONFAZ87:          confazVal,
			ICMS0:             icms0Val,
			AnaliseRecursal:   precosreferencia.ValueAt(row, idxAnalise),
			ListaConcessao:    precosreferencia.ValueAt(row, idxLista),
			Comercializacao:   precosreferencia.ValueAt(row, idxComerc),
			Tarja:             precosreferencia.ValueAt(row, idxTarja),
			SourceURL:         sourceURL,
		}
		if rec.CodigoGGREM != "" {
			rec.SourceRecord = rec.CodigoGGREM
		} else if rec.Registro != "" {
			rec.SourceRecord = rec.Registro
		} else {
			rec.SourceRecord = fmt.Sprintf("row:%d", rowNum)
		}

		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// ParseCMEDCSV parses all CMED records from r into a slice.
// For large tables, prefer StreamCMEDCSV.
func ParseCMEDCSV(r io.Reader, sourceURL string) ([]CMEDRecord, error) {
	var out []CMEDRecord
	err := StreamCMEDCSV(r, sourceURL, func(rec CMEDRecord) error {
		out = append(out, rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func isCMEDHeader(_ string, fields []string) bool {
	hm := precosreferencia.NewHeaderMap(fields)
	hasSubstancia := hm.Find("substancia", "principio ativo") >= 0
	hasID := hm.Find("codigo ggrem", "ggrem", "registro", "produto") >= 0
	return hasSubstancia && hasID
}

func collectRateColumns(hm precosreferencia.HeaderMap, prefix string, excludeIdx int) []rateColumn {
	cols := hm.ColumnsWithPrefix(prefix + " ")
	var out []rateColumn
	for _, col := range cols {
		if col.Index == excludeIdx {
			continue
		}
		suffix := strings.TrimPrefix(col.Normalized, prefix+" ")
		key := normalizeRateKey(suffix)
		if key == "" {
			continue
		}
		out = append(out, rateColumn{index: col.Index, key: key})
	}
	return out
}

func parseRateMap(row []string, cols []rateColumn, rowNum int, label string) (map[string]precosreferencia.Money, error) {
	if len(cols) == 0 {
		return nil, nil
	}
	var out map[string]precosreferencia.Money
	for _, col := range cols {
		m, err := precosreferencia.ParseOptionalMoney(precosreferencia.ValueAt(row, col.index))
		if err != nil {
			return nil, fmt.Errorf("bpscmed: CMED row %d %s %s: %w", rowNum, label, col.key, err)
		}
		if m != nil {
			if out == nil {
				out = make(map[string]precosreferencia.Money, len(cols))
			}
			out[col.key] = *m
		}
	}
	return out, nil
}
