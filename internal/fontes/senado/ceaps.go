package senado

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

type ceapsJSONRow struct {
	ID               RawNumber `json:"id"`
	Ano              int       `json:"ano"`
	Mes              int       `json:"mes"`
	Senador          string    `json:"senador"`
	CodSenador       RawNumber `json:"codSenador"`
	TipoDespesa      string    `json:"tipoDespesa"`
	CpfCnpj          string    `json:"cpfCnpj"`
	Fornecedor       string    `json:"fornecedor"`
	Documento        string    `json:"documento"`
	Data             string    `json:"data"`
	Detalhamento     string    `json:"detalhamento"`
	ValorReembolsado RawNumber `json:"valorReembolsado"`
	TipoDocumento    string    `json:"tipoDocumento"`
}

type recursosUtilizadosEnvelope struct {
	StatusCode int                      `json:"statusCode"`
	Data       []recursosUtilizadosItem `json:"data"`
}

type recursosUtilizadosItem struct {
	Ano               int `json:"ano"`
	GastosNaoInclusos struct {
		Despesas []struct {
			Recurso string    `json:"recurso"`
			Valor   RawNumber `json:"valor"`
		} `json:"despesas"`
	} `json:"gastosNaoInclusos"`
}

// DespesasCEAPS fetches annual CEAPS expenses from /despesas_ceaps/{year} using
// HistoricalCacheDays(year), validates non-empty array and competence (ano == year,
// mes in 1..12), and converts valorReembolsado into exact integer cents (preserving
// negative reversals).
func (c *Client) DespesasCEAPS(ctx context.Context, year int) (*CEAPSResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if year <= 0 {
		return nil, fmt.Errorf("senado: ano CEAPS invalido: %d", year)
	}

	rawURL := fmt.Sprintf("%s/despesas_ceaps/%d", c.adminBaseURL, year)
	opts := coleta.FetchOptions{
		CacheDays: c.httpClient.HistoricalCacheDays(year),
	}

	var rawRows []ceapsJSONRow
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &rawRows)
	if err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, fmt.Errorf("senado: CEAPS vazia ou contrato invalido para %d", year)
	}

	despesas := make([]DespesaCEAPS, 0, len(rawRows))
	for i, row := range rawRows {
		if row.Ano != year || row.Mes < 1 || row.Mes > 12 {
			return nil, fmt.Errorf("senado: competencia CEAPS invalida na linha %d (ano=%d, mes=%d)", i, row.Ano, row.Mes)
		}
		cents, err := parseCents(string(row.ValorReembolsado), false)
		if err != nil {
			return nil, fmt.Errorf("senado: valorReembolsado invalido na linha %d: %w", i, err)
		}
		despesas = append(despesas, DespesaCEAPS{
			ID:                    string(row.ID),
			Ano:                   row.Ano,
			Mes:                   row.Mes,
			Senador:               row.Senador,
			CodSenador:            string(row.CodSenador),
			TipoDespesa:           row.TipoDespesa,
			CpfCnpj:               row.CpfCnpj,
			Fornecedor:            row.Fornecedor,
			Documento:             row.Documento,
			TipoDocumento:         row.TipoDocumento,
			Data:                  row.Data,
			Detalhamento:          row.Detalhamento,
			ValorReembolsadoCents: cents,
		})
	}

	return &CEAPSResult{
		Year:      year,
		Despesas:  despesas,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

// StreamCEAPSCSV fetches the annual CEAPS CSV using Accept: */* (avoiding HTTP 406),
// streams records to fn, validates competence, and preserves negative reversals.
func (c *Client) StreamCEAPSCSV(ctx context.Context, csvURL string, year int, fn func(DespesaCEAPS) error) (*StreamCEAPSResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(csvURL) == "" {
		return nil, errors.New("senado: csvURL vazio")
	}
	if year <= 0 {
		return nil, fmt.Errorf("senado: ano CEAPS invalido: %d", year)
	}
	if fn == nil {
		return nil, errors.New("senado: callback fn obrigatorio")
	}

	opts := coleta.FetchOptions{
		CacheDays: c.httpClient.HistoricalCacheDays(year),
		Accept:    "*/*",
	}
	resp, err := c.httpClient.Get(ctx, csvURL, opts)
	if err != nil {
		return nil, err
	}

	body := bytes.TrimPrefix(resp.Body, []byte("\xef\xbb\xbf"))
	delim, readerStart, err := detectCEAPSCSVFormat(body)
	if err != nil {
		return nil, err
	}

	r := csv.NewReader(bytes.NewReader(readerStart))
	r.Comma = delim
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("senado: falha ao ler cabecalho CSV CEAPS: %w", err)
	}
	cols := indexCSVColumns(header)
	if _, ok := cols["ANO"]; !ok {
		return nil, errors.New("senado: cabecalho CSV CEAPS sem coluna ANO")
	}
	if _, ok := cols["MES"]; !ok {
		return nil, errors.New("senado: cabecalho CSV CEAPS sem coluna MES")
	}
	if _, ok := cols["VALOR_REEMBOLSADO"]; !ok {
		return nil, errors.New("senado: cabecalho CSV CEAPS sem coluna VALOR_REEMBOLSADO")
	}

	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("senado: erro ao ler linha CSV CEAPS: %w", err)
		}
		if isBlankCSVRow(row) {
			continue
		}

		rec, err := parseCEAPSCSVRow(row, cols, year)
		if err != nil {
			return nil, err
		}
		if err := fn(rec); err != nil {
			return nil, err
		}
		count++
	}

	if count == 0 {
		return nil, fmt.Errorf("senado: CSV CEAPS vazio para %d", year)
	}

	return &StreamCEAPSResult{
		Year:      year,
		Count:     count,
		SourceURL: csvURL,
		Manifest:  resp.Manifest,
	}, nil
}

// RecursosUtilizados fetches /{codigo}/recursos-utilizados?ano={year}.
// If the endpoint returns HTTP 404, it returns Status: CoverageUnavailable and never
// reports zero spending as collected.
func (c *Client) RecursosUtilizados(ctx context.Context, codigo string, year int) (*RecursosUtilizadosResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	code, err := validateCodigo(codigo)
	if err != nil {
		return nil, err
	}
	if year <= 0 {
		return nil, fmt.Errorf("senado: ano invalido: %d", year)
	}

	rawURL := fmt.Sprintf("%s/%s/recursos-utilizados?ano=%d", c.adminBaseURL, url.PathEscape(code), year)
	opts := coleta.FetchOptions{
		CacheDays: c.httpClient.HistoricalCacheDays(year),
	}

	var env recursosUtilizadosEnvelope
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, opts, &env)
	if err != nil {
		if coleta.IsNotFound(err) {
			m := c.httpClient.Sources()[rawURL]
			return &RecursosUtilizadosResult{
				Codigo:    code,
				Year:      year,
				Status:    CoverageUnavailable,
				Reason:    "O endpoint individual nao publica recursos para este cadastro (HTTP 404).",
				SourceURL: rawURL,
				Manifest:  m,
			}, nil
		}
		return nil, err
	}

	if env.StatusCode != 200 || env.Data == nil {
		return nil, fmt.Errorf("senado: contrato de recursos-utilizados invalido (statusCode=%d)", env.StatusCode)
	}

	var recursos []RecursoUtilizado
	for _, item := range env.Data {
		if item.Ano != year {
			return nil, fmt.Errorf("senado: ano de recursos divergente: esperado %d, obtido %d", year, item.Ano)
		}
		for _, exp := range item.GastosNaoInclusos.Despesas {
			cents, err := parseCents(string(exp.Valor), false)
			if err != nil {
				return nil, fmt.Errorf("senado: valor de recurso invalido (%q): %w", exp.Recurso, err)
			}
			recursos = append(recursos, RecursoUtilizado{
				Ano:        year,
				Tipo:       exp.Recurso,
				ValorCents: cents,
			})
		}
	}

	return &RecursosUtilizadosResult{
		Codigo:    code,
		Year:      year,
		Status:    CoverageCollected,
		Recursos:  recursos,
		SourceURL: rawURL,
		Manifest:  manifest,
	}, nil
}

func detectCEAPSCSVFormat(body []byte) (rune, []byte, error) {
	offset := 0
	for offset < len(body) {
		rest := body[offset:]
		nl := bytes.IndexByte(rest, '\n')
		var line []byte
		var nextOffset int
		if nl == -1 {
			line = rest
			nextOffset = len(body)
		} else {
			line = rest[:nl]
			nextOffset = offset + nl + 1
		}

		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			offset = nextOffset
			continue
		}

		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(upper, "ULTIMA_ATUALIZACAO") && !strings.Contains(upper, "VALOR_REEMBOLSADO") {
			offset = nextOffset
			continue
		}

		delim := ';'
		if strings.Count(trimmed, ",") > strings.Count(trimmed, ";") {
			delim = ','
		}
		return delim, body[offset:], nil
	}
	return 0, nil, errors.New("senado: CSV CEAPS vazio")
}

func indexCSVColumns(header []string) map[string]int {
	cols := make(map[string]int, len(header))
	for i, name := range header {
		key := strings.ToUpper(strings.TrimSpace(name))
		if key != "" {
			cols[key] = i
		}
	}
	return cols
}

func csvField(row []string, cols map[string]int, keys ...string) string {
	for _, k := range keys {
		if idx, ok := cols[k]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
	}
	return ""
}

func isBlankCSVRow(row []string) bool {
	for _, col := range row {
		if strings.TrimSpace(col) != "" {
			return false
		}
	}
	return true
}

func parseCEAPSCSVRow(row []string, cols map[string]int, expectedYear int) (DespesaCEAPS, error) {
	anoStr := csvField(row, cols, "ANO")
	mesStr := csvField(row, cols, "MES")
	ano, err := strconv.Atoi(anoStr)
	if err != nil {
		return DespesaCEAPS{}, fmt.Errorf("senado: ano CSV invalido %q: %w", anoStr, err)
	}
	mes, err := strconv.Atoi(mesStr)
	if err != nil {
		return DespesaCEAPS{}, fmt.Errorf("senado: mes CSV invalido %q: %w", mesStr, err)
	}
	if ano != expectedYear || mes < 1 || mes > 12 {
		return DespesaCEAPS{}, fmt.Errorf("senado: competencia CSV CEAPS invalida (ano=%d, mes=%d)", ano, mes)
	}

	rawValor := csvField(row, cols, "VALOR_REEMBOLSADO")
	brazilian := strings.Contains(rawValor, ",")
	cents, err := parseCents(rawValor, brazilian)
	if err != nil {
		return DespesaCEAPS{}, fmt.Errorf("senado: VALOR_REEMBOLSADO CSV invalido %q: %w", rawValor, err)
	}

	return DespesaCEAPS{
		ID:                    csvField(row, cols, "COD_DOCUMENTO", "ID"),
		Ano:                   ano,
		Mes:                   mes,
		Senador:               csvField(row, cols, "SENADOR"),
		CodSenador:            csvField(row, cols, "COD_SENADOR"),
		TipoDespesa:           csvField(row, cols, "TIPO_DESPESA"),
		CpfCnpj:               csvField(row, cols, "CNPJ_CPF", "CPF_CNPJ"),
		Fornecedor:            csvField(row, cols, "FORNECEDOR"),
		Documento:             csvField(row, cols, "DOCUMENTO"),
		TipoDocumento:         csvField(row, cols, "TIPO_DOCUMENTO"),
		Data:                  csvField(row, cols, "DATA"),
		Detalhamento:          csvField(row, cols, "DETALHAMENTO"),
		ValorReembolsadoCents: cents,
	}, nil
}
