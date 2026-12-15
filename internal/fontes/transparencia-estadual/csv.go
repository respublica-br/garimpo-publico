package transparenciaestadual

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ParseOption configures streaming CSV/ZIP parsing provenance and formatting.
type ParseOption func(*parseConfig)

type parseConfig struct {
	uf           string
	datasetID    string
	resourceID   string
	resourceName string
	sourceURL    string
	recordPrefix string
	delimiter    rune
}

// WithRecordUF attaches a two-letter UF code to every parsed record.
func WithRecordUF(uf string) ParseOption {
	return func(c *parseConfig) {
		c.uf = strings.ToUpper(strings.TrimSpace(uf))
	}
}

// WithDatasetID attaches the CKAN dataset identifier to parsed records.
func WithDatasetID(id string) ParseOption {
	return func(c *parseConfig) {
		c.datasetID = strings.TrimSpace(id)
	}
}

// WithResourceID attaches the CKAN resource identifier to parsed records.
func WithResourceID(id string) ParseOption {
	return func(c *parseConfig) {
		c.resourceID = strings.TrimSpace(id)
	}
}

// WithResourceName attaches the CKAN resource name to parsed records.
func WithResourceName(name string) ParseOption {
	return func(c *parseConfig) {
		c.resourceName = strings.TrimSpace(name)
	}
}

// WithSourceURL attaches the downloaded resource URL to parsed records.
func WithSourceURL(rawURL string) ParseOption {
	return func(c *parseConfig) {
		c.sourceURL = strings.TrimSpace(rawURL)
	}
}

// WithDelimiter forces a specific CSV field delimiter instead of auto-detecting ';', ',', or '|'.
func WithDelimiter(comma rune) ParseOption {
	return func(c *parseConfig) {
		c.delimiter = comma
	}
}

func buildParseConfig(opts []ParseOption) parseConfig {
	var cfg parseConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// StreamDespesasResource downloads a CKAN resource (CSV or ZIP containing despesas CSV)
// via coleta and streams parsed Despesa records to fn.
func (c *Client) StreamDespesasResource(ctx context.Context, res ckan.Resource, fn func(Despesa) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	body, manifest, parseOpts, err := c.downloadResourceForParse(ctx, res, opts...)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if isZIPBytes(body) {
		if err := ParseDespesasZIP(bytes.NewReader(body), int64(len(body)), fn, parseOpts...); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseDespesas(bytes.NewReader(body), fn, parseOpts...); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// StreamContratosResource downloads a CKAN resource (CSV or ZIP containing contratos CSV)
// via coleta and streams parsed Contrato records to fn.
func (c *Client) StreamContratosResource(ctx context.Context, res ckan.Resource, fn func(Contrato) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}
	body, manifest, parseOpts, err := c.downloadResourceForParse(ctx, res, opts...)
	if err != nil {
		return coleta.Manifest{}, err
	}
	if isZIPBytes(body) {
		if err := ParseContratosZIP(bytes.NewReader(body), int64(len(body)), fn, parseOpts...); err != nil {
			return manifest, err
		}
		return manifest, nil
	}
	if err := ParseContratos(bytes.NewReader(body), fn, parseOpts...); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func (c *Client) downloadResourceForParse(ctx context.Context, res ckan.Resource, opts ...coleta.FetchOptions) ([]byte, coleta.Manifest, []ParseOption, error) {
	if err := c.ensureReady(); err != nil {
		return nil, coleta.Manifest{}, nil, err
	}
	resp, err := c.ckan.DownloadResource(ctx, res, opts...)
	if err != nil {
		return nil, coleta.Manifest{}, nil, err
	}
	sourceURL := resp.Manifest.URL
	if sourceURL == "" {
		sourceURL = res.URL
	}
	parseOpts := []ParseOption{
		WithRecordUF(c.uf),
		WithDatasetID(res.PackageID),
		WithResourceID(res.ID),
		WithResourceName(res.Name),
		WithSourceURL(sourceURL),
	}
	return resp.Body, resp.Manifest, parseOpts, nil
}

// StreamDespesasDataset selects matching expenditure resources from pkg, downloads
// each, and streams parsed Despesa records to fn, returning all coleta manifests.
func (c *Client) StreamDespesasDataset(ctx context.Context, pkg ckan.Package, fn func(Despesa) error, opts ...coleta.FetchOptions) ([]coleta.Manifest, error) {
	if fn == nil {
		return nil, ErrNilCallback
	}
	return c.streamDatasetResources(ctx, pkg, FindDespesaResources(pkg), "despesa", func(res ckan.Resource) (coleta.Manifest, error) {
		return c.StreamDespesasResource(ctx, res, fn, opts...)
	})
}

// StreamContratosDataset selects matching contract resources from pkg, downloads
// each, and streams parsed Contrato records to fn, returning all coleta manifests.
func (c *Client) StreamContratosDataset(ctx context.Context, pkg ckan.Package, fn func(Contrato) error, opts ...coleta.FetchOptions) ([]coleta.Manifest, error) {
	if fn == nil {
		return nil, ErrNilCallback
	}
	return c.streamDatasetResources(ctx, pkg, FindContratoResources(pkg), "contrato", func(res ckan.Resource) (coleta.Manifest, error) {
		return c.StreamContratosResource(ctx, res, fn, opts...)
	})
}

func (c *Client) streamDatasetResources(
	ctx context.Context,
	pkg ckan.Package,
	resources []ckan.Resource,
	topic string,
	streamFn func(ckan.Resource) (coleta.Manifest, error),
) ([]coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if len(resources) == 0 {
		return nil, fmt.Errorf("%w: dataset %q has no %s CSV/ZIP resource", ErrNoMatchingResource, pkg.Name, topic)
	}
	manifests := make([]coleta.Manifest, 0, len(resources))
	for _, res := range resources {
		if res.PackageID == "" {
			res.PackageID = pkg.ID
		}
		m, err := streamFn(res)
		if err != nil {
			return manifests, err
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

// ParseDespesas streams state expenditure CSV rows directly from r.
func ParseDespesas(r io.Reader, fn func(Despesa) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamCSV(r, cfg.delimiter, func(row csvRow) error {
		rec, err := decodeDespesa(row, cfg)
		if err != nil {
			return err
		}
		return fn(rec)
	})
}

// ParseContratos streams state contract CSV rows directly from r.
func ParseContratos(r io.Reader, fn func(Contrato) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamCSV(r, cfg.delimiter, func(row csvRow) error {
		rec, err := decodeContrato(row, cfg)
		if err != nil {
			return err
		}
		return fn(rec)
	})
}

// ParseDespesasZIP streams matching expenditure CSV entries inside a ZIP archive.
func ParseDespesasZIP(r io.ReaderAt, size int64, fn func(Despesa) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamZIPCSV(r, size, isDespesaZIPCSV, func(entryName string, rc io.Reader) error {
		entryCfg := cfg
		entryCfg.recordPrefix = entryName
		return streamCSV(rc, entryCfg.delimiter, func(row csvRow) error {
			rec, err := decodeDespesa(row, entryCfg)
			if err != nil {
				return err
			}
			return fn(rec)
		})
	})
}

// ParseContratosZIP streams matching contract CSV entries inside a ZIP archive.
func ParseContratosZIP(r io.ReaderAt, size int64, fn func(Contrato) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamZIPCSV(r, size, isContratoZIPCSV, func(entryName string, rc io.Reader) error {
		entryCfg := cfg
		entryCfg.recordPrefix = entryName
		return streamCSV(rc, entryCfg.delimiter, func(row csvRow) error {
			rec, err := decodeContrato(row, entryCfg)
			if err != nil {
				return err
			}
			return fn(rec)
		})
	})
}

func streamZIPCSV(r io.ReaderAt, size int64, matcher func(base string) bool, parseFn func(entryName string, rc io.Reader) error) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: open zip: %v", ErrInvalidCSV, err)
	}

	var csvFiles []*zip.File
	var matched []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(path.Base(f.Name))
		if !strings.HasSuffix(base, ".csv") {
			continue
		}
		csvFiles = append(csvFiles, f)
		if matcher(base) {
			matched = append(matched, f)
		}
	}

	targets := matched
	if len(targets) == 0 && len(csvFiles) == 1 {
		targets = csvFiles
	}
	if len(targets) == 0 {
		return fmt.Errorf("%w: no matching CSV entry inside ZIP archive", ErrNoMatchingResource)
	}

	for _, f := range targets {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: open zip entry %q: %v", ErrInvalidCSV, f.Name, err)
		}
		parseErr := parseFn(f.Name, rc)
		closeErr := rc.Close()
		if parseErr != nil {
			return parseErr
		}
		if closeErr != nil {
			return fmt.Errorf("%w: close zip entry %q: %v", ErrInvalidCSV, f.Name, closeErr)
		}
	}
	return nil
}

func isDespesaZIPCSV(base string) bool {
	return containsAny(base, "despes", "empenh", "pagament", "liquidac", "orcament") &&
		!containsAny(base, "dicionario", "glossario")
}

func isContratoZIPCSV(base string) bool {
	return strings.Contains(base, "contrat") &&
		!containsAny(base, "item", "aditivo", "apostilamento", "dicionario")
}

func isZIPBytes(b []byte) bool {
	return len(b) >= 4 && bytes.Equal(b[:4], []byte{0x50, 0x4b, 0x03, 0x04})
}

func decodeDespesa(row csvRow, cfg parseConfig) (Despesa, error) {
	exercicio, err := parseOptionalInt(row.get("EXERCICIO", "ANO_EXERCICIO", "ANO", "NU_ANO", "ANO_EMPENHO"))
	if err != nil {
		return Despesa{}, fmt.Errorf("%w: row %d exercicio: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlEmpText := row.get("VL_EMPENHADO", "VALOR_EMPENHADO", "VL_EMPENHO", "VALOR_EMPENHO")
	vlEmpCents, hasVlEmp, err := ParseOptionalCentavos(vlEmpText)
	if err != nil {
		return Despesa{}, fmt.Errorf("%w: row %d valor empenhado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlLiqText := row.get("VL_LIQUIDADO", "VALOR_LIQUIDADO", "VL_LIQUIDACAO", "VALOR_LIQUIDACAO")
	vlLiqCents, hasVlLiq, err := ParseOptionalCentavos(vlLiqText)
	if err != nil {
		return Despesa{}, fmt.Errorf("%w: row %d valor liquidado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlPagText := row.get("VL_PAGO", "VALOR_PAGO", "VL_PAGAMENTO", "VALOR_PAGAMENTO")
	vlPagCents, hasVlPag, err := ParseOptionalCentavos(vlPagText)
	if err != nil {
		return Despesa{}, fmt.Errorf("%w: row %d valor pago: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlText := row.get("VALOR", "VL_DESPESA", "VALOR_DESPESA", "VL_MOVIMENTO", "VALOR_MOVIMENTO", "VALOR_TOTAL", "VL_TOTAL")
	vlCents, hasVl, err := ParseOptionalCentavos(vlText)
	if err != nil {
		return Despesa{}, fmt.Errorf("%w: row %d valor: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	uf := cfg.uf
	if rowUF := strings.ToUpper(row.get("UF", "SG_UF", "SIGLA_UF")); uf == "" {
		uf = rowUF
	}

	return Despesa{
		UF:                   uf,
		Exercicio:            exercicio,
		CodigoOrgao:          row.get("CD_ORGAO", "CODIGO_ORGAO", "COD_ORGAO", "ORGAO_CODIGO"),
		NomeOrgao:            row.get("NM_ORGAO", "NOME_ORGAO", "ORGAO", "DS_ORGAO", "DESCRICAO_ORGAO"),
		CodigoUnidadeGestora: row.get("CD_UNIDADE_GESTORA", "CODIGO_UNIDADE_GESTORA", "CODIGO_UG", "COD_UG", "CD_UG", "UG"),
		NomeUnidadeGestora:   row.get("NM_UNIDADE_GESTORA", "NOME_UNIDADE_GESTORA", "NOME_UG", "UNIDADE_GESTORA"),
		NumeroEmpenho:        row.get("NR_EMPENHO", "NUMERO_EMPENHO", "NU_EMPENHO", "EMPENHO"),
		NumeroDocumento:      row.get("NR_DOCUMENTO", "NUMERO_DOCUMENTO", "DOCUMENTO", "NR_LIQUIDACAO", "NR_PAGAMENTO"),
		Data:                 row.get("DATA", "DT_EMPENHO", "DATA_EMPENHO", "DT_PAGAMENTO", "DATA_PAGAMENTO", "DT_MOVIMENTO", "DATA_DESPESA"),
		Fase:                 row.get("FASE", "TP_DESPESA", "TIPO_DESPESA", "ESTAGIO"),
		Funcao:               row.get("FUNCAO", "DS_FUNCAO", "NOME_FUNCAO"),
		Subfuncao:            row.get("SUBFUNCAO", "DS_SUBFUNCAO", "NOME_SUBFUNCAO"),
		Programa:             row.get("PROGRAMA", "DS_PROGRAMA", "NOME_PROGRAMA"),
		ElementoDespesa:      row.get("ELEMENTO_DESPESA", "DS_ELEMENTO", "NATUREZA_DESPESA", "ELEMENTO"),
		FonteRecurso:         row.get("FONTE_RECURSO", "FONTE_RECURSOS", "DS_FONTE", "FONTE"),
		ModalidadeLicitacao:  row.get("MODALIDADE_LICITACAO", "MODALIDADE", "DS_MODALIDADE"),
		FavorecidoDocumento:  row.get("CPF_CNPJ_FAVORECIDO", "CNPJ_CPF_FAVORECIDO", "NR_DOCUMENTO_FAVORECIDO", "DOC_FAVORECIDO", "DOCUMENTO_FAVORECIDO", "CPF_CNPJ_CREDOR", "CNPJ_CPF_CREDOR", "CNPJ_FORNECEDOR", "CPF_CNPJ", "CNPJ_CPF"),
		FavorecidoNome:       row.get("NM_FAVORECIDO", "NOME_FAVORECIDO", "FAVORECIDO", "NM_CREDOR", "NOME_CREDOR", "CREDOR", "NM_FORNECEDOR", "NOME_FORNECEDOR", "RAZAO_SOCIAL"),
		Historico:            row.get("HISTORICO", "DS_HISTORICO", "DESCRICAO", "OBJETO"),
		ValorEmpenhadoCents:  vlEmpCents,
		HasValorEmpenhado:    hasVlEmp,
		ValorEmpenhadoTexto:  vlEmpText,
		ValorLiquidadoCents:  vlLiqCents,
		HasValorLiquidado:    hasVlLiq,
		ValorLiquidadoTexto:  vlLiqText,
		ValorPagoCents:       vlPagCents,
		HasValorPago:         hasVlPag,
		ValorPagoTexto:       vlPagText,
		ValorCents:           vlCents,
		HasValor:             hasVl,
		ValorTexto:           vlText,
		DatasetID:            cfg.datasetID,
		ResourceID:           cfg.resourceID,
		ResourceName:         cfg.resourceName,
		SourceURL:            cfg.sourceURL,
		SourceRecord:         formatSourceRecord(cfg.recordPrefix, row.rowNumber),
		RowNumber:            row.rowNumber,
		Extras:               row.unmapped(),
	}, nil
}

func decodeContrato(row csvRow, cfg parseConfig) (Contrato, error) {
	exercicio, err := parseOptionalInt(row.get("ANO_CONTRATO", "EXERCICIO", "ANO_EXERCICIO", "ANO"))
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d exercicio: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlInitText := row.get("VL_CONTRATO", "VALOR_CONTRATO", "VL_INICIAL", "VALOR_INICIAL", "VALOR_GLOBAL", "VL_GLOBAL", "VALOR")
	vlInitCents, hasVlInit, err := ParseOptionalCentavos(vlInitText)
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d valor inicial: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlAtualText := row.get("VL_ATUALIZADO", "VALOR_ATUALIZADO", "VL_TOTAL", "VALOR_TOTAL", "VALOR_VIGENTE")
	vlAtualCents, hasVlAtual, err := ParseOptionalCentavos(vlAtualText)
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d valor atualizado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	uf := cfg.uf
	if rowUF := strings.ToUpper(row.get("UF", "SG_UF", "SIGLA_UF")); uf == "" {
		uf = rowUF
	}

	return Contrato{
		UF:                   uf,
		Exercicio:            exercicio,
		CodigoOrgao:          row.get("CD_ORGAO", "CODIGO_ORGAO", "COD_ORGAO", "ORGAO_CODIGO"),
		NomeOrgao:            row.get("NM_ORGAO", "NOME_ORGAO", "ORGAO", "DS_ORGAO", "DESCRICAO_ORGAO"),
		CodigoUnidadeGestora: row.get("CD_UNIDADE_GESTORA", "CODIGO_UNIDADE_GESTORA", "CODIGO_UG", "COD_UG", "CD_UG", "UG"),
		NomeUnidadeGestora:   row.get("NM_UNIDADE_GESTORA", "NOME_UNIDADE_GESTORA", "NOME_UG", "UNIDADE_GESTORA"),
		NumeroContrato:       row.get("NR_CONTRATO", "NUMERO_CONTRATO", "NU_CONTRATO", "NUM_CONTRATO", "CONTRATO"),
		NumeroProcesso:       row.get("NR_PROCESSO", "NUMERO_PROCESSO", "PROCESSO"),
		NumeroLicitacao:      row.get("NR_LICITACAO", "NUMERO_LICITACAO", "LICITACAO"),
		ModalidadeLicitacao:  row.get("MODALIDADE_LICITACAO", "MODALIDADE", "DS_MODALIDADE"),
		TipoInstrumento:      row.get("TIPO_INSTRUMENTO", "DS_TIPO_INSTRUMENTO", "TP_INSTRUMENTO", "TIPO"),
		Objeto:               row.get("OBJETO", "DS_OBJETO", "DESCRICAO_OBJETO", "DESCRICAO"),
		Situacao:             row.get("SITUACAO", "DS_SITUACAO", "TP_SITUACAO", "STATUS"),
		ContratadoDocumento:  row.get("CPF_CNPJ_CONTRATADO", "CNPJ_CONTRATADO", "NR_DOCUMENTO_CONTRATADO", "DOCUMENTO_CONTRATADO", "CNPJ_CPF_FORNECEDOR", "CPF_CNPJ_FORNECEDOR", "CNPJ_FORNECEDOR", "CPF_CNPJ", "CNPJ_CPF"),
		ContratadoNome:       row.get("NM_CONTRATADO", "NOME_CONTRATADO", "CONTRATADO", "NM_FORNECEDOR", "NOME_FORNECEDOR", "FORNECEDOR", "RAZAO_SOCIAL", "NM_FAVORECIDO", "NOME_FAVORECIDO"),
		DataAssinatura:       row.get("DT_ASSINATURA", "DATA_ASSINATURA"),
		DataInicioVigencia:   row.get("DT_INICIO_VIGENCIA", "DATA_INICIO_VIGENCIA", "DATA_INICIO", "DT_INICIO", "VIGENCIA_INICIO"),
		DataFimVigencia:      row.get("DT_FIM_VIGENCIA", "DT_FINAL_VIGENCIA", "DATA_FIM_VIGENCIA", "DATA_FIM", "DT_FIM", "VIGENCIA_FIM"),
		DataPublicacao:       row.get("DT_PUBLICACAO", "DATA_PUBLICACAO"),
		ValorInicialCents:    vlInitCents,
		HasValorInicial:      hasVlInit,
		ValorInicialTexto:    vlInitText,
		ValorAtualizadoCents: vlAtualCents,
		HasValorAtualizado:   hasVlAtual,
		ValorAtualizadoTexto: vlAtualText,
		LinkOrigem:           row.get("LINK_CONTRATO", "DS_LINK", "URL"),
		DatasetID:            cfg.datasetID,
		ResourceID:           cfg.resourceID,
		ResourceName:         cfg.resourceName,
		SourceURL:            cfg.sourceURL,
		SourceRecord:         formatSourceRecord(cfg.recordPrefix, row.rowNumber),
		RowNumber:            row.rowNumber,
		Extras:               row.unmapped(),
	}, nil
}

func formatSourceRecord(prefix string, rowNumber int) string {
	if prefix != "" {
		return fmt.Sprintf("%s:row:%d", prefix, rowNumber)
	}
	return fmt.Sprintf("row:%d", rowNumber)
}

func parseOptionalInt(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, err
	}
	return v, nil
}

// --- Streaming CSV reader & encoding normalization ---

type csvRow struct {
	headers   []string
	fields    []string
	index     map[string]int
	used      map[int]bool
	rowNumber int
}

func (r *csvRow) get(aliases ...string) string {
	for _, alias := range aliases {
		key := normalizeColumnKey(alias)
		idx, ok := r.index[key]
		if !ok || idx >= len(r.fields) {
			continue
		}
		r.used[idx] = true
		if val := strings.TrimSpace(r.fields[idx]); val != "" {
			return val
		}
	}
	return ""
}

func (r *csvRow) unmapped() map[string]string {
	var extras map[string]string
	for i, val := range r.fields {
		if r.used[i] || i >= len(r.headers) {
			continue
		}
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			continue
		}
		header := strings.TrimSpace(r.headers[i])
		if header == "" {
			continue
		}
		if extras == nil {
			extras = make(map[string]string)
		}
		extras[header] = trimmed
	}
	return extras
}

func streamCSV(r io.Reader, forcedDelimiter rune, handle func(csvRow) error) error {
	if r == nil {
		return ErrEmptyCSV
	}
	nr := newUTF8NormalizeReader(r)
	br := bufio.NewReaderSize(nr, 64*1024)

	headerLine, err := readNonEmptyLine(br)
	if err == io.EOF && len(bytes.TrimSpace(headerLine)) == 0 {
		return ErrEmptyCSV
	}
	if err != nil && err != io.EOF {
		return fmt.Errorf("%w: read header: %v", ErrInvalidCSV, err)
	}

	sep := forcedDelimiter
	if sep == 0 {
		sep = detectDelimiter(headerLine)
	}

	cr := csv.NewReader(io.MultiReader(bytes.NewReader(headerLine), br))
	cr.Comma = sep
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	headerRec, err := cr.Read()
	if err == io.EOF {
		return ErrEmptyCSV
	}
	if err != nil {
		return fmt.Errorf("%w: parse header: %v", ErrInvalidCSV, err)
	}

	headers := make([]string, len(headerRec))
	index := make(map[string]int, len(headerRec))
	for i, col := range headerRec {
		clean := strings.TrimSpace(strings.TrimPrefix(col, "\ufeff"))
		headers[i] = clean
		norm := normalizeColumnKey(clean)
		if norm != "" {
			if _, exists := index[norm]; !exists {
				index[norm] = i
			}
		}
	}

	rowNum := 1
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: row %d: %v", ErrInvalidCSV, rowNum+1, err)
		}
		rowNum++
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}

		row := csvRow{
			headers:   headers,
			fields:    rec,
			index:     index,
			used:      make(map[int]bool, len(headers)),
			rowNumber: rowNum,
		}
		if err := handle(row); err != nil {
			return err
		}
	}
}

func readNonEmptyLine(br *bufio.Reader) ([]byte, error) {
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			return line, err
		}
		if err != nil {
			return line, err
		}
	}
}

func detectDelimiter(header []byte) rune {
	candidates := []rune{';', ',', '|'}
	counts := make(map[rune]int, len(candidates))
	inQuotes := false
	for _, b := range header {
		switch b {
		case '"':
			inQuotes = !inQuotes
		case ';', ',', '|':
			if !inQuotes {
				counts[rune(b)]++
			}
		}
	}
	best := ';'
	bestCount := 0
	for _, cand := range candidates {
		if counts[cand] > bestCount {
			best = cand
			bestCount = counts[cand]
		}
	}
	return best
}

func normalizeColumnKey(col string) string {
	col = strings.TrimPrefix(col, "\ufeff")
	col = strings.TrimSpace(col)
	if col == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(col))
	for _, r := range col {
		r = foldAccent(unicode.ToUpper(r))
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func foldAccent(r rune) rune {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä':
		return 'A'
	case 'á', 'à', 'â', 'ã', 'ä':
		return 'a'
	case 'É', 'È', 'Ê', 'Ë':
		return 'E'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'Í', 'Ì', 'Î', 'Ï':
		return 'I'
	case 'í', 'ì', 'î', 'ï':
		return 'i'
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
		return 'O'
	case 'ó', 'ò', 'ô', 'õ', 'ö':
		return 'o'
	case 'Ú', 'Ù', 'Û', 'Ü':
		return 'U'
	case 'ú', 'ù', 'û', 'ü':
		return 'u'
	case 'Ç':
		return 'C'
	case 'ç':
		return 'c'
	case 'Ñ':
		return 'N'
	case 'ñ':
		return 'n'
	default:
		return r
	}
}

var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

type utf8NormalizeReader struct {
	br     *bufio.Reader
	buf    []byte
	pos    int
	first  bool
	eofErr error
}

func newUTF8NormalizeReader(r io.Reader) *utf8NormalizeReader {
	return &utf8NormalizeReader{
		br:    bufio.NewReaderSize(r, 32*1024),
		first: true,
	}
}

func (u *utf8NormalizeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if u.pos < len(u.buf) {
			n := copy(p, u.buf[u.pos:])
			u.pos += n
			return n, nil
		}
		if u.eofErr != nil {
			return 0, u.eofErr
		}
		line, err := u.br.ReadBytes('\n')
		if len(line) > 0 {
			if u.first {
				u.first = false
				line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
			}
			u.buf = normalizeLineUTF8(line)
			u.pos = 0
		}
		if err != nil {
			u.eofErr = err
			if len(line) == 0 {
				return 0, err
			}
		}
	}
}

func normalizeLineUTF8(line []byte) []byte {
	hasNul := bytes.IndexByte(line, 0) >= 0
	if utf8.Valid(line) && !hasNul {
		return line
	}
	var out bytes.Buffer
	out.Grow(len(line) + 16)
	if utf8.Valid(line) {
		for _, b := range line {
			if b != 0 {
				out.WriteByte(b)
			}
		}
		return out.Bytes()
	}
	for _, b := range line {
		if b == 0 {
			continue
		}
		if b < 0x80 {
			out.WriteByte(b)
			continue
		}
		if b >= 0x80 && b <= 0x9F {
			out.WriteRune(win1252Extras[b-0x80])
			continue
		}
		out.WriteRune(rune(b))
	}
	return out.Bytes()
}
