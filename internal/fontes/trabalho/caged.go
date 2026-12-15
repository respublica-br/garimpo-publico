package trabalho

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var ibgeUFCodes = map[string]string{
	"11": "RO", "12": "AC", "13": "AM", "14": "RR", "15": "PA", "16": "AP", "17": "TO",
	"21": "MA", "22": "PI", "23": "CE", "24": "RN", "25": "PB", "26": "PE", "27": "AL", "28": "SE", "29": "BA",
	"31": "MG", "32": "ES", "33": "RJ", "35": "SP",
	"41": "PR", "42": "SC", "43": "RS",
	"50": "MS", "51": "MT", "52": "GO", "53": "DF",
}

func (c *Client) fetchNovoCAGEDPayload(ctx context.Context, rawURL string, cacheDays int) (*coleta.Response, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	opts := coleta.FetchOptions{
		CacheDays: cacheDays,
		License:   DataLicenseCAGED,
		Frequency: "monthly",
	}
	resp, err := c.httpClient.Get(ctx, rawURL, opts)
	if err != nil {
		if coleta.IsNotFound(err) {
			return nil, fmt.Errorf("%w: %s", ErrDatasetUnavailable, rawURL)
		}
		return nil, err
	}
	return resp, nil
}

// StreamNovoCAGED fetches and streams tabular Novo CAGED series for year and month
// (1..12 for monthly series, or 0 for an annual consolidated series), preserving
// coleta.Manifest provenance.
func (c *Client) StreamNovoCAGED(ctx context.Context, year, month int, fn func(SerieNovoCAGED) error) (coleta.Manifest, error) {
	if year <= 0 || month < 0 || month > 12 {
		return coleta.Manifest{}, ErrInvalidPeriod
	}
	cacheDays := 0
	if c != nil && c.httpClient != nil {
		cacheDays = c.httpClient.HistoricalCacheDays(year)
	}
	return c.streamNovoCAGED(ctx, c.NovoCAGEDURL(year, month), ParseOptions{Ano: year, Mes: month}, cacheDays, fn)
}

// NovoCAGED fetches and optionally filters tabular Novo CAGED series for the
// period and filters specified in params.
func (c *Client) NovoCAGED(ctx context.Context, params NovoCAGEDParams) ([]SerieNovoCAGED, coleta.Manifest, error) {
	if params.Ano <= 0 || params.Mes < 0 || params.Mes > 12 {
		return nil, coleta.Manifest{}, ErrInvalidPeriod
	}
	cacheDays := params.CacheDays
	if cacheDays == 0 && c != nil && c.httpClient != nil {
		cacheDays = c.httpClient.HistoricalCacheDays(params.Ano)
	}
	var out []SerieNovoCAGED
	manifest, err := c.streamNovoCAGED(
		ctx,
		c.NovoCAGEDURL(params.Ano, params.Mes),
		ParseOptions{Ano: params.Ano, Mes: params.Mes},
		cacheDays,
		func(item SerieNovoCAGED) error {
			if !matchesNovoCAGEDParams(item, params) {
				return nil
			}
			out = append(out, item)
			return nil
		},
	)
	if err != nil {
		return nil, manifest, err
	}
	return out, manifest, nil
}

// StreamNovoCAGEDURL fetches and streams a Novo CAGED tabular payload (CSV, ZIP,
// or JSON) from an explicit URL.
func (c *Client) StreamNovoCAGEDURL(ctx context.Context, rawURL string, opts ParseOptions, cacheDays int, fn func(SerieNovoCAGED) error) (coleta.Manifest, error) {
	return c.streamNovoCAGED(ctx, rawURL, opts, cacheDays, fn)
}

func (c *Client) streamNovoCAGED(
	ctx context.Context,
	rawURL string,
	opts ParseOptions,
	cacheDays int,
	fn func(SerieNovoCAGED) error,
) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	resp, err := c.fetchNovoCAGEDPayload(ctx, rawURL, cacheDays)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if opts.SnapshotAt == "" {
		opts.SnapshotAt = resp.Manifest.FetchedAt
	}
	if opts.SourceURL == "" {
		opts.SourceURL = rawURL
	}
	if err := parseNovoCAGEDBytes(resp.Body, opts, fn); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// ParseNovoCAGED streams SerieNovoCAGED records directly from r (CSV, JSON, or ZIP).
func ParseNovoCAGED(r io.Reader, fn func(SerieNovoCAGED) error) error {
	return ParseNovoCAGEDWithOptions(r, ParseOptions{}, fn)
}

// ParseNovoCAGEDWithOptions streams SerieNovoCAGED records directly from r (CSV,
// JSON, or ZIP) using opts as fallback period and provenance metadata.
func ParseNovoCAGEDWithOptions(r io.Reader, opts ParseOptions, fn func(SerieNovoCAGED) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	if r == nil {
		return fmt.Errorf("%w: nil reader", ErrUnsupportedFormat)
	}
	kind, br, err := inspectStream(r)
	if err != nil {
		return err
	}
	switch kind {
	case payloadZIP:
		data, err := io.ReadAll(br)
		if err != nil {
			return fmt.Errorf("trabalho: read ZIP payload: %w", err)
		}
		return ParseNovoCAGEDZIP(bytes.NewReader(data), int64(len(data)), opts, fn)
	case payloadJSON:
		return streamNovoCAGEDJSON(br, opts, fn)
	default:
		return streamNovoCAGEDCSV(br, opts, fn)
	}
}

// ParseNovoCAGEDZIP streams SerieNovoCAGED records from a ZIP archive via io.ReaderAt.
func ParseNovoCAGEDZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(SerieNovoCAGED) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return streamZIPReaderAt(r, size, func(entry io.Reader) error {
		return ParseNovoCAGEDWithOptions(entry, opts, fn)
	})
}

func parseNovoCAGEDBytes(body []byte, opts ParseOptions, fn func(SerieNovoCAGED) error) error {
	if len(body) >= 4 && bytes.Equal(body[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		return ParseNovoCAGEDZIP(bytes.NewReader(body), int64(len(body)), opts, fn)
	}
	return ParseNovoCAGEDWithOptions(bytes.NewReader(body), opts, fn)
}

func streamNovoCAGEDJSON(r io.Reader, opts ParseOptions, fn func(SerieNovoCAGED) error) error {
	rowIdx := 0
	return streamJSONRecords(r, func(item *SerieNovoCAGED, envelopeSnapshot string) {
		rowIdx++
		comp, ano, mes := resolveCompetencia(item.Competencia, item.Ano, item.Mes, opts.Ano, opts.Mes)
		item.Competencia = comp
		item.Ano = ano
		item.Mes = mes
		item.MunicipioIBGE = digitsOnly(item.MunicipioIBGE)
		item.Municipio = strings.TrimSpace(item.Municipio)
		item.UF = resolveUF(item.UF, item.MunicipioIBGE)
		item.CNAE = strings.TrimSpace(item.CNAE)
		item.CNAESecao = strings.ToUpper(strings.TrimSpace(item.CNAESecao))
		item.CNAEDescricao = strings.TrimSpace(item.CNAEDescricao)
		if item.Saldo == 0 && item.Admissoes != item.Desligamentos {
			item.Saldo = item.Admissoes - item.Desligamentos
		}
		item.SnapshotAt = firstNonEmpty(item.SnapshotAt, envelopeSnapshot, opts.SnapshotAt)
		item.SourceURL = firstNonEmpty(item.SourceURL, opts.SourceURL)
		item.SourceRecord = firstNonEmpty(item.SourceRecord, buildCAGEDSourceRecord(comp, item.MunicipioIBGE, item.CNAE, rowIdx))
	}, fn)
}

func streamNovoCAGEDCSV(r io.Reader, opts ParseOptions, fn func(SerieNovoCAGED) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	defaultSnapshot := firstNonEmpty(reader.snapshotDate, opts.SnapshotAt)

	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}

		compRaw := row.get(
			"COMPETENCIA",
			"COMPETENCIAMOV",
			"COMPETENCIA_MOV",
			"COMPETENCIA_MOVIMENTACAO",
			"ANO_MES",
			"ANOMES",
			"PERIODO",
		)
		anoRaw, _ := parseIntTolerant(row.get("ANO", "NU_ANO", "YEAR"))
		mesRaw, _ := parseIntTolerant(row.get("MES", "NU_MES", "MONTH"))
		comp, ano, mes := resolveCompetencia(compRaw, anoRaw, mesRaw, opts.Ano, opts.Mes)

		munIBGE := digitsOnly(row.get(
			"MUNICIPIO_IBGE",
			"COD_MUNICIPIO_IBGE",
			"CODIGO_MUNICIPIO_IBGE",
			"COD_MUNICIPIO",
			"CODIGO_MUNICIPIO",
			"CD_MUNICIPIO",
			"ID_MUNICIPIO",
			"MUNICIPIO_COD",
			"CODMUN",
		))
		munNome := row.get("NOME_MUNICIPIO", "NM_MUNICIPIO", "MUNICIPIO_NOME", "DESC_MUNICIPIO")
		munField := row.get("MUNICIPIO")
		if munField != "" {
			if d := digitsOnly(munField); munIBGE == "" && len(d) >= 6 && d == strings.TrimSpace(munField) {
				munIBGE = d
			} else if munNome == "" {
				munNome = munField
			}
		}

		cnae := row.get(
			"CNAE",
			"CNAE_2",
			"CNAE2",
			"CNAE_SUBCLASSE",
			"CNAE_2_SUBCLASSE",
			"CNAE20_SUBCLASSE",
			"SUBCLASSE",
			"COD_CNAE",
			"CD_CNAE",
			"CNAE_CLASSE",
			"CLASSE_CNAE",
		)
		cnaeSecao := strings.ToUpper(row.get("CNAE_SECAO", "SECAO", "SECAO_CNAE"))
		cnaeDesc := row.get("CNAE_DESCRICAO", "DESCRICAO_CNAE", "DESC_CNAE")

		uf := resolveUF(row.get("UF", "SG_UF", "SIGLA_UF", "COD_UF", "CODIGO_UF"), munIBGE)

		admissoes, hasAdm := parseIntTolerant(row.get(
			"ADMISSOES",
			"QT_ADMISSOES",
			"QTD_ADMISSOES",
			"QTDE_ADMISSOES",
			"TOTAL_ADMISSOES",
			"ADMITIDOS",
		))
		desligamentos, hasDes := parseIntTolerant(row.get(
			"DESLIGAMENTOS",
			"QT_DESLIGAMENTOS",
			"QTD_DESLIGAMENTOS",
			"QTDE_DESLIGAMENTOS",
			"TOTAL_DESLIGAMENTOS",
			"DESLIGADOS",
		))
		saldo, hasSaldo := parseIntTolerant(row.get(
			"SALDO",
			"SALDO_MOVIMENTACAO",
			"SALDO_MOV",
			"SALDOMOVIMENTACAO",
		))
		if !hasSaldo {
			saldo = admissoes - desligamentos
		}

		if munIBGE == "" && cnae == "" && !hasAdm && !hasDes && !hasSaldo {
			continue
		}

		rowIdx++
		snapshot := firstNonEmpty(
			row.get("SNAPSHOT_AT", "SNAPSHOT", "DATA_SNAPSHOT", "DATA_ATUALIZACAO", "ATUALIZADO_EM"),
			defaultSnapshot,
		)
		explicitID := row.get("ID", "KEY", "SOURCE_RECORD")

		item := SerieNovoCAGED{
			Competencia:   comp,
			Ano:           ano,
			Mes:           mes,
			UF:            uf,
			MunicipioIBGE: munIBGE,
			Municipio:     munNome,
			CNAE:          cnae,
			CNAESecao:     cnaeSecao,
			CNAEDescricao: cnaeDesc,
			Admissoes:     admissoes,
			Desligamentos: desligamentos,
			Saldo:         saldo,
			SnapshotAt:    snapshot,
			SourceURL:     opts.SourceURL,
			SourceRecord:  firstNonEmpty(explicitID, buildCAGEDSourceRecord(comp, munIBGE, cnae, rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func resolveCompetencia(raw string, ano, mes, fallbackAno, fallbackMes int) (string, int, int) {
	trimmed := strings.TrimSpace(raw)
	if trimmed != "" {
		if d := digitsOnly(trimmed); len(d) == 6 {
			if y, err := strconv.Atoi(d[:4]); err == nil && y >= 1900 && y <= 2100 {
				if m, err := strconv.Atoi(d[4:6]); err == nil && m >= 1 && m <= 12 {
					return fmt.Sprintf("%04d-%02d", y, m), y, m
				}
			}
			// Handle MMYYYY (e.g., 01/2024 stripped to 012024).
			if m, err := strconv.Atoi(d[:2]); err == nil && m >= 1 && m <= 12 {
				if y, err := strconv.Atoi(d[2:6]); err == nil && y >= 1900 && y <= 2100 {
					return fmt.Sprintf("%04d-%02d", y, m), y, m
				}
			}
		}
		// Handle YYYY-MM or YYYY/MM.
		sep := strings.FieldsFunc(trimmed, func(r rune) bool { return r == '-' || r == '/' })
		if len(sep) == 2 {
			a, errA := strconv.Atoi(strings.TrimSpace(sep[0]))
			b, errB := strconv.Atoi(strings.TrimSpace(sep[1]))
			if errA == nil && errB == nil {
				if a >= 1900 && b >= 1 && b <= 12 {
					return fmt.Sprintf("%04d-%02d", a, b), a, b
				}
				if b >= 1900 && a >= 1 && a <= 12 {
					return fmt.Sprintf("%04d-%02d", b, a), b, a
				}
			}
		}
	}

	if ano <= 0 {
		ano = fallbackAno
	}
	if mes <= 0 {
		mes = fallbackMes
	}
	if ano > 0 && mes >= 1 && mes <= 12 {
		return fmt.Sprintf("%04d-%02d", ano, mes), ano, mes
	}
	if ano > 0 {
		return fmt.Sprintf("%04d", ano), ano, mes
	}
	return trimmed, ano, mes
}

func resolveUF(rawUF, munIBGE string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(rawUF))
	if trimmed != "" {
		if mapped, ok := ibgeUFCodes[trimmed]; ok {
			return mapped
		}
		return trimmed
	}
	if len(munIBGE) >= 6 {
		if mapped, ok := ibgeUFCodes[munIBGE[:2]]; ok {
			return mapped
		}
	}
	return ""
}

func buildCAGEDSourceRecord(comp, munIBGE, cnae string, rowIdx int) string {
	if comp != "" && munIBGE != "" && cnae != "" {
		return fmt.Sprintf("caged:%s:%s:%s:%d", comp, munIBGE, normalizeCNAECode(cnae), rowIdx)
	}
	return fmt.Sprintf("caged:%d", rowIdx)
}

func matchesNovoCAGEDParams(item SerieNovoCAGED, params NovoCAGEDParams) bool {
	if params.Ano > 0 && item.Ano != 0 && item.Ano != params.Ano {
		return false
	}
	if params.Mes > 0 && item.Mes != 0 && item.Mes != params.Mes {
		return false
	}
	if ufFilter := strings.TrimSpace(params.UF); ufFilter != "" {
		if !strings.EqualFold(strings.TrimSpace(item.UF), ufFilter) {
			return false
		}
	}
	if munFilter := digitsOnly(params.MunicipioIBGE); munFilter != "" {
		if digitsOnly(item.MunicipioIBGE) != munFilter {
			return false
		}
	} else if strings.TrimSpace(params.MunicipioIBGE) != "" {
		if !strings.Contains(normalizeSearchText(item.Municipio), normalizeSearchText(params.MunicipioIBGE)) {
			return false
		}
	}
	if cnaeFilter := normalizeCNAECode(params.CNAE); cnaeFilter != "" {
		if normalizeCNAECode(item.CNAE) != cnaeFilter {
			return false
		}
	}
	return true
}
