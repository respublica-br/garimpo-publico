package economia

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// CVMCota represents a daily fund observation streamed from a CVM Informe Diário
// CSV file (supporting both pre-RCVM 175 and RCVM 175 column layouts).
type CVMCota struct {
	TipoFundo          string    `json:"tipoFundo,omitempty"`
	CNPJFundo          string    `json:"cnpjFundo"`
	IDSubclasse        string    `json:"idSubclasse,omitempty"`
	DataCompetencia    time.Time `json:"dataCompetencia"`
	DataCompetenciaRaw string    `json:"dataCompetenciaRaw"`
	ValorTotal         float64   `json:"valorTotal"`
	ValorQuota         float64   `json:"valorQuota"`
	PatrimonioLiquido  float64   `json:"patrimonioLiquido"`
	CaptacaoDia        float64   `json:"captacaoDia"`
	ResgateDia         float64   `json:"resgateDia"`
	NumCotistas        int64     `json:"numCotistas"`
}

// StreamCVMCotas streams CVM Informe Diário fund series records from r without
// loading the entire CSV into memory.
func StreamCVMCotas(ctx context.Context, r io.Reader, fn func(CVMCota) error, opts ...CSVOption) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return fmt.Errorf("%w: callback fn must not be nil", ErrInvalidParams)
	}

	cr, err := NewCSVReader(r, opts...)
	if err != nil {
		return err
	}
	if !cr.HasColumn("DT_COMPTC") {
		return fmt.Errorf("%w: DT_COMPTC", ErrMissingColumn)
	}
	if !cr.HasColumn("CNPJ_FUNDO", "CNPJ_FUNDO_CLASSE") {
		return fmt.Errorf("%w: CNPJ_FUNDO or CNPJ_FUNDO_CLASSE", ErrMissingColumn)
	}
	if !cr.HasColumn("VL_QUOTA", "VL_PATRIM_LIQ") {
		return fmt.Errorf("%w: VL_QUOTA or VL_PATRIM_LIQ", ErrMissingColumn)
	}

	return streamReaderRows(ctx, cr, func(row CSVRow) error {
		dt, ok, err := row.GetDate("DT_COMPTC")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d: %w", row.Line(), err)
		}
		if !ok {
			return fmt.Errorf("%w: cvm cota line %d: missing DT_COMPTC", ErrInvalidRecord, row.Line())
		}

		vlTotal, _, err := row.GetFloat("VL_TOTAL")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d VL_TOTAL: %w", row.Line(), err)
		}
		vlQuota, _, err := row.GetFloat("VL_QUOTA")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d VL_QUOTA: %w", row.Line(), err)
		}
		vlPatrim, _, err := row.GetFloat("VL_PATRIM_LIQ")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d VL_PATRIM_LIQ: %w", row.Line(), err)
		}
		captc, _, err := row.GetFloat("CAPTC_DIA")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d CAPTC_DIA: %w", row.Line(), err)
		}
		resg, _, err := row.GetFloat("RESG_DIA")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d RESG_DIA: %w", row.Line(), err)
		}
		cotistas, _, err := row.GetInt64("NR_COTST")
		if err != nil {
			return fmt.Errorf("economia: cvm cota line %d NR_COTST: %w", row.Line(), err)
		}

		return fn(CVMCota{
			TipoFundo:          row.GetAny("TP_FUNDO", "TP_FUNDO_CLASSE"),
			CNPJFundo:          row.GetAny("CNPJ_FUNDO", "CNPJ_FUNDO_CLASSE"),
			IDSubclasse:        row.Get("ID_SUBCLASSE"),
			DataCompetencia:    dt,
			DataCompetenciaRaw: row.Get("DT_COMPTC"),
			ValorTotal:         vlTotal,
			ValorQuota:         vlQuota,
			PatrimonioLiquido:  vlPatrim,
			CaptacaoDia:        captc,
			ResgateDia:         resg,
			NumCotistas:        cotistas,
		})
	})
}

// CVMConta represents a corporate financial statement line streamed from CVM
// DFP/ITR/FCA CSV datasets.
type CVMConta struct {
	CNPJCia          string    `json:"cnpjCia"`
	Denominacao      string    `json:"denominacao,omitempty"`
	CodigoCVM        string    `json:"codigoCvm,omitempty"`
	DataReferencia   time.Time `json:"dataReferencia"`
	Versao           int64     `json:"versao,omitempty"`
	Grupo            string    `json:"grupo,omitempty"`
	Moeda            string    `json:"moeda,omitempty"`
	EscalaMoeda      string    `json:"escalaMoeda,omitempty"`
	OrdemExercicio   string    `json:"ordemExercicio,omitempty"`
	DataFimExercicio time.Time `json:"dataFimExercicio,omitempty"`
	CodigoConta      string    `json:"codigoConta"`
	DescricaoConta   string    `json:"descricaoConta,omitempty"`
	Valor            float64   `json:"valor"`
	ValorValid       bool      `json:"valorValid"`
	ContaFixa        string    `json:"contaFixa,omitempty"`
}

// StreamCVMDemonstrativo streams CVM DFP/ITR financial statement rows from r.
func StreamCVMDemonstrativo(ctx context.Context, r io.Reader, fn func(CVMConta) error, opts ...CSVOption) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return fmt.Errorf("%w: callback fn must not be nil", ErrInvalidParams)
	}

	cr, err := NewCSVReader(r, opts...)
	if err != nil {
		return err
	}
	for _, required := range []string{"CNPJ_CIA", "DT_REFER", "CD_CONTA", "VL_CONTA"} {
		if !cr.HasColumn(required) {
			return fmt.Errorf("%w: %s", ErrMissingColumn, required)
		}
	}

	return streamReaderRows(ctx, cr, func(row CSVRow) error {
		dtRef, ok, err := row.GetDate("DT_REFER")
		if err != nil {
			return fmt.Errorf("economia: cvm demonstrativo line %d DT_REFER: %w", row.Line(), err)
		}
		if !ok {
			return fmt.Errorf("%w: cvm demonstrativo line %d: missing DT_REFER", ErrInvalidRecord, row.Line())
		}

		dtFim, _, err := row.GetDate("DT_FIM_EXERC")
		if err != nil {
			return fmt.Errorf("economia: cvm demonstrativo line %d DT_FIM_EXERC: %w", row.Line(), err)
		}

		versao, _, err := row.GetInt64("VERSAO")
		if err != nil {
			return fmt.Errorf("economia: cvm demonstrativo line %d VERSAO: %w", row.Line(), err)
		}

		valor, valid, err := row.GetFloat("VL_CONTA")
		if err != nil {
			return fmt.Errorf("economia: cvm demonstrativo line %d VL_CONTA: %w", row.Line(), err)
		}

		return fn(CVMConta{
			CNPJCia:          row.Get("CNPJ_CIA"),
			Denominacao:      row.Get("DENOM_CIA"),
			CodigoCVM:        row.Get("CD_CVM"),
			DataReferencia:   dtRef,
			Versao:           versao,
			Grupo:            row.GetAny("GRUPO_DFP", "GRUPO_ITR"),
			Moeda:            row.Get("MOEDA"),
			EscalaMoeda:      row.Get("ESCALA_MOEDA"),
			OrdemExercicio:   row.Get("ORDEM_EXERC"),
			DataFimExercicio: dtFim,
			CodigoConta:      row.Get("CD_CONTA"),
			DescricaoConta:   row.Get("DS_CONTA"),
			Valor:            valor,
			ValorValid:       valid,
			ContaFixa:        row.Get("ST_CONTA_FIXA"),
		})
	})
}

// ComexStatRegistro represents a foreign trade observation streamed from
// MDIC ComexStat CSV datasets (EXP/IMP NCM or Municipal schemas).
type ComexStatRegistro struct {
	Ano                   int       `json:"ano"`
	Mes                   int       `json:"mes"`
	Periodo               time.Time `json:"periodo"`
	NCM                   string    `json:"ncm,omitempty"`
	SH4                   string    `json:"sh4,omitempty"`
	Unidade               string    `json:"unidade,omitempty"`
	Pais                  string    `json:"pais,omitempty"`
	UF                    string    `json:"uf,omitempty"`
	Municipio             string    `json:"municipio,omitempty"`
	Via                   string    `json:"via,omitempty"`
	URF                   string    `json:"urf,omitempty"`
	QuantidadeEstatistica float64   `json:"quantidadeEstatistica,omitempty"`
	KgLiquido             float64   `json:"kgLiquido,omitempty"`
	ValorFOB              float64   `json:"valorFob"`
	ValorFrete            float64   `json:"valorFrete,omitempty"`
	ValorSeguro           float64   `json:"valorSeguro,omitempty"`
}

// StreamComexStat streams ComexStat export/import trade series rows from r
// without loading the entire CSV into memory. It supports both bulk MDIC
// schemas (CO_ANO, CO_MES, CO_NCM/SH4, VL_FOB) and ComexStat portal exports.
func StreamComexStat(ctx context.Context, r io.Reader, fn func(ComexStatRegistro) error, opts ...CSVOption) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return fmt.Errorf("%w: callback fn must not be nil", ErrInvalidParams)
	}

	cr, err := NewCSVReader(r, opts...)
	if err != nil {
		return err
	}
	if !cr.HasColumn("CO_ANO", "Ano") {
		return fmt.Errorf("%w: CO_ANO or Ano", ErrMissingColumn)
	}
	if !cr.HasColumn("CO_MES", "Mes") {
		return fmt.Errorf("%w: CO_MES or Mes", ErrMissingColumn)
	}
	if !cr.HasColumn("VL_FOB", "Valor FOB (US$)", "Valor US$ FOB") {
		return fmt.Errorf("%w: VL_FOB or Valor FOB (US$)", ErrMissingColumn)
	}

	return streamReaderRows(ctx, cr, func(row CSVRow) error {
		ano64, ok, err := row.GetInt64("CO_ANO", "Ano")
		if err != nil || !ok || ano64 <= 0 {
			return fmt.Errorf("%w: comexstat line %d: invalid year %q", ErrInvalidRecord, row.Line(), row.GetAny("CO_ANO", "Ano"))
		}
		mes, err := parseComexMonth(row.GetAny("CO_MES", "Mes"))
		if err != nil {
			return fmt.Errorf("%w: comexstat line %d: %v", ErrInvalidRecord, row.Line(), err)
		}

		qtEstat, _, err := row.GetFloat("QT_ESTAT", "Quantidade Estatistica")
		if err != nil {
			return fmt.Errorf("economia: comexstat line %d QT_ESTAT: %w", row.Line(), err)
		}
		kgLiquido, _, err := row.GetFloat("KG_LIQUIDO", "Quilograma Liquido")
		if err != nil {
			return fmt.Errorf("economia: comexstat line %d KG_LIQUIDO: %w", row.Line(), err)
		}
		vlFOB, _, err := row.GetFloat("VL_FOB", "Valor FOB (US$)", "Valor US$ FOB")
		if err != nil {
			return fmt.Errorf("economia: comexstat line %d VL_FOB: %w", row.Line(), err)
		}
		vlFrete, _, err := row.GetFloat("VL_FRETE", "Valor Frete (US$)")
		if err != nil {
			return fmt.Errorf("economia: comexstat line %d VL_FRETE: %w", row.Line(), err)
		}
		vlSeguro, _, err := row.GetFloat("VL_SEGURO", "Valor Seguro (US$)")
		if err != nil {
			return fmt.Errorf("economia: comexstat line %d VL_SEGURO: %w", row.Line(), err)
		}

		ano := int(ano64)
		return fn(ComexStatRegistro{
			Ano:                   ano,
			Mes:                   mes,
			Periodo:               time.Date(ano, time.Month(mes), 1, 0, 0, 0, 0, time.UTC),
			NCM:                   row.GetAny("CO_NCM", "Codigo NCM"),
			SH4:                   row.GetAny("SH4", "Codigo SH4"),
			Unidade:               row.Get("CO_UNID"),
			Pais:                  row.GetAny("CO_PAIS", "Pais"),
			UF:                    row.GetAny("SG_UF_NCM", "UF do Produto", "UF"),
			Municipio:             row.GetAny("CO_MUN", "Municipio"),
			Via:                   row.GetAny("CO_VIA", "Via"),
			URF:                   row.GetAny("CO_URF", "URF"),
			QuantidadeEstatistica: qtEstat,
			KgLiquido:             kgLiquido,
			ValorFOB:              vlFOB,
			ValorFrete:            vlFrete,
			ValorSeguro:           vlSeguro,
		})
	})
}

// SerieCSVSpec defines which CSV columns represent the observation date (or year
// and month), numeric value, and optional series label in StreamSerieCSV.
type SerieCSVSpec struct {
	DateColumn  string
	YearColumn  string
	MonthColumn string
	ValueColumn string
	LabelColumn string
}

// PontoCSV represents a generic time series observation streamed from a CSV file.
type PontoCSV struct {
	Data     time.Time `json:"data"`
	Label    string    `json:"label,omitempty"`
	Valor    float64   `json:"valor"`
	ValorRaw string    `json:"valorRaw"`
	Valid    bool      `json:"valid"`
	Line     int       `json:"line"`
}

// StreamSerieCSV streams arbitrary CVM, ComexStat, or custom time series CSVs
// mapped according to spec without buffering the entire stream in memory.
func StreamSerieCSV(ctx context.Context, r io.Reader, spec SerieCSVSpec, fn func(PontoCSV) error, opts ...CSVOption) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return fmt.Errorf("%w: callback fn must not be nil", ErrInvalidParams)
	}
	if strings.TrimSpace(spec.ValueColumn) == "" {
		return fmt.Errorf("%w: ValueColumn must not be empty", ErrInvalidParams)
	}
	useDate := strings.TrimSpace(spec.DateColumn) != ""
	useYearMonth := strings.TrimSpace(spec.YearColumn) != "" && strings.TrimSpace(spec.MonthColumn) != ""
	if !useDate && !useYearMonth {
		return fmt.Errorf("%w: specify DateColumn or both YearColumn and MonthColumn", ErrInvalidParams)
	}

	cr, err := NewCSVReader(r, opts...)
	if err != nil {
		return err
	}
	if !cr.HasColumn(spec.ValueColumn) {
		return fmt.Errorf("%w: %s", ErrMissingColumn, spec.ValueColumn)
	}
	if useDate && !cr.HasColumn(spec.DateColumn) {
		return fmt.Errorf("%w: %s", ErrMissingColumn, spec.DateColumn)
	}
	if useYearMonth {
		if !cr.HasColumn(spec.YearColumn) {
			return fmt.Errorf("%w: %s", ErrMissingColumn, spec.YearColumn)
		}
		if !cr.HasColumn(spec.MonthColumn) {
			return fmt.Errorf("%w: %s", ErrMissingColumn, spec.MonthColumn)
		}
	}

	return streamReaderRows(ctx, cr, func(row CSVRow) error {
		var dt time.Time
		if useDate {
			parsed, ok, err := row.GetDate(spec.DateColumn)
			if err != nil {
				return fmt.Errorf("economia: serie csv line %d %s: %w", row.Line(), spec.DateColumn, err)
			}
			if !ok {
				return fmt.Errorf("%w: serie csv line %d: empty date in %s", ErrInvalidRecord, row.Line(), spec.DateColumn)
			}
			dt = parsed
		} else {
			ano64, ok, err := row.GetInt64(spec.YearColumn)
			if err != nil || !ok || ano64 <= 0 {
				return fmt.Errorf("%w: serie csv line %d: invalid year in %s", ErrInvalidRecord, row.Line(), spec.YearColumn)
			}
			mes, err := parseComexMonth(row.Get(spec.MonthColumn))
			if err != nil {
				return fmt.Errorf("%w: serie csv line %d %s: %v", ErrInvalidRecord, row.Line(), spec.MonthColumn, err)
			}
			dt = time.Date(int(ano64), time.Month(mes), 1, 0, 0, 0, 0, time.UTC)
		}

		rawVal := row.Get(spec.ValueColumn)
		val, valid, err := parseFlexibleFloat(rawVal)
		if err != nil {
			return fmt.Errorf("economia: serie csv line %d %s: %w", row.Line(), spec.ValueColumn, err)
		}

		var label string
		if strings.TrimSpace(spec.LabelColumn) != "" {
			label = row.Get(spec.LabelColumn)
		}

		return fn(PontoCSV{
			Data:     dt,
			Label:    label,
			Valor:    val,
			ValorRaw: rawVal,
			Valid:    valid,
			Line:     row.Line(),
		})
	})
}

func streamReaderRows(ctx context.Context, cr *CSVReader, fn func(CSVRow) error) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, err := cr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := fn(row); err != nil {
			return err
		}
	}
}

func parseComexMonth(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty month")
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n < 1 || n > 12 {
			return 0, fmt.Errorf("month %d out of range [1,12]", n)
		}
		return n, nil
	}
	// Support ComexStat portal month labels (e.g. "01. Janeiro", "Janeiro", "Jan").
	norm := normalizeColumnName(s)
	if idx := strings.IndexByte(norm, '.'); idx > 0 {
		prefix := strings.TrimSpace(norm[:idx])
		if n, err := strconv.Atoi(prefix); err == nil && n >= 1 && n <= 12 {
			return n, nil
		}
	}
	switch norm {
	case "janeiro", "jan":
		return 1, nil
	case "fevereiro", "fev":
		return 2, nil
	case "marco", "mar":
		return 3, nil
	case "abril", "abr":
		return 4, nil
	case "maio", "mai":
		return 5, nil
	case "junho", "jun":
		return 6, nil
	case "julho", "jul":
		return 7, nil
	case "agosto", "ago":
		return 8, nil
	case "setembro", "set":
		return 9, nil
	case "outubro", "out":
		return 10, nil
	case "novembro", "nov":
		return 11, nil
	case "dezembro", "dez":
		return 12, nil
	default:
		return 0, fmt.Errorf("invalid month %q", raw)
	}
}
