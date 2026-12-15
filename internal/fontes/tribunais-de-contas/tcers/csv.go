package tcers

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
	"github.com/respublica-br/garimpo-publico/internal/fontes/tribunais-de-contas"
)

// ParseOption configures streaming CSV/ZIP parsing provenance and formatting.
type ParseOption func(*parseConfig)

type parseConfig struct {
	datasetID    string
	resourceID   string
	resourceName string
	sourceURL    string
	recordPrefix string
	delimiter    rune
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

// StreamLicitacoesResource downloads a CKAN resource (CSV or ZIP containing licitações CSV)
// via coleta and streams parsed Licitacao records to fn.
func (c *Client) StreamLicitacoesResource(ctx context.Context, res ckan.Resource, fn func(Licitacao) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}

	resp, err := c.ckan.DownloadResource(ctx, res, opts...)
	if err != nil {
		return coleta.Manifest{}, err
	}

	sourceURL := resp.Manifest.URL
	if sourceURL == "" {
		sourceURL = res.URL
	}
	parseOpts := []ParseOption{
		WithDatasetID(res.PackageID),
		WithResourceID(res.ID),
		WithResourceName(res.Name),
		WithSourceURL(sourceURL),
	}

	if isZIPBytes(resp.Body) {
		if err := ParseLicitacoesZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), fn, parseOpts...); err != nil {
			return resp.Manifest, err
		}
		return resp.Manifest, nil
	}

	if err := ParseLicitacoes(bytes.NewReader(resp.Body), fn, parseOpts...); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// StreamContratosResource downloads a CKAN resource (CSV or ZIP containing contratos CSV)
// via coleta and streams parsed Contrato records to fn.
func (c *Client) StreamContratosResource(ctx context.Context, res ckan.Resource, fn func(Contrato) error, opts ...coleta.FetchOptions) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if fn == nil {
		return coleta.Manifest{}, ErrNilCallback
	}

	resp, err := c.ckan.DownloadResource(ctx, res, opts...)
	if err != nil {
		return coleta.Manifest{}, err
	}

	sourceURL := resp.Manifest.URL
	if sourceURL == "" {
		sourceURL = res.URL
	}
	parseOpts := []ParseOption{
		WithDatasetID(res.PackageID),
		WithResourceID(res.ID),
		WithResourceName(res.Name),
		WithSourceURL(sourceURL),
	}

	if isZIPBytes(resp.Body) {
		if err := ParseContratosZIP(bytes.NewReader(resp.Body), int64(len(resp.Body)), fn, parseOpts...); err != nil {
			return resp.Manifest, err
		}
		return resp.Manifest, nil
	}

	if err := ParseContratos(bytes.NewReader(resp.Body), fn, parseOpts...); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// StreamLicitacoesDataset selects matching licitação resources from pkg, downloads each,
// and streams parsed Licitacao records to fn, returning all coleta manifests.
func (c *Client) StreamLicitacoesDataset(ctx context.Context, pkg ckan.Package, fn func(Licitacao) error, opts ...coleta.FetchOptions) ([]coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, ErrNilCallback
	}
	resources := FindLicitacaoResources(pkg)
	if len(resources) == 0 {
		return nil, fmt.Errorf("%w: dataset %q has no licitação CSV/ZIP resource", ErrNoMatchingResource, pkg.Name)
	}
	manifests := make([]coleta.Manifest, 0, len(resources))
	for _, res := range resources {
		if res.PackageID == "" {
			res.PackageID = pkg.ID
		}
		m, err := c.StreamLicitacoesResource(ctx, res, fn, opts...)
		if err != nil {
			return manifests, err
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

// StreamContratosDataset selects matching contrato resources from pkg, downloads each,
// and streams parsed Contrato records to fn, returning all coleta manifests.
func (c *Client) StreamContratosDataset(ctx context.Context, pkg ckan.Package, fn func(Contrato) error, opts ...coleta.FetchOptions) ([]coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, ErrNilCallback
	}
	resources := FindContratoResources(pkg)
	if len(resources) == 0 {
		return nil, fmt.Errorf("%w: dataset %q has no contrato CSV/ZIP resource", ErrNoMatchingResource, pkg.Name)
	}
	manifests := make([]coleta.Manifest, 0, len(resources))
	for _, res := range resources {
		if res.PackageID == "" {
			res.PackageID = pkg.ID
		}
		m, err := c.StreamContratosResource(ctx, res, fn, opts...)
		if err != nil {
			return manifests, err
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

// ParseLicitacoes streams TCE-RS LicitaCon procurement rows directly from r.
func ParseLicitacoes(r io.Reader, fn func(Licitacao) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamCSV(r, cfg.delimiter, func(row csvRow) error {
		rec, err := decodeLicitacao(row, cfg)
		if err != nil {
			return err
		}
		return fn(rec)
	})
}

// ParseContratos streams TCE-RS LicitaCon contract rows directly from r.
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

// ParseLicitacoesZIP streams matching licitações CSV entries inside a ZIP archive.
func ParseLicitacoesZIP(r io.ReaderAt, size int64, fn func(Licitacao) error, opts ...ParseOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	cfg := buildParseConfig(opts)
	return streamZIPCSV(r, size, isLicitacaoZIPCSV, func(entryName string, rc io.Reader) error {
		entryCfg := cfg
		entryCfg.recordPrefix = entryName
		return streamCSV(rc, entryCfg.delimiter, func(row csvRow) error {
			rec, err := decodeLicitacao(row, entryCfg)
			if err != nil {
				return err
			}
			return fn(rec)
		})
	})
}

// ParseContratosZIP streams matching contratos CSV entries inside a ZIP archive.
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

func isLicitacaoZIPCSV(base string) bool {
	return strings.Contains(base, "licitac") &&
		!strings.Contains(base, "licitante") &&
		!strings.Contains(base, "item") &&
		!strings.Contains(base, "lote")
}

func isContratoZIPCSV(base string) bool {
	return strings.Contains(base, "contrat") &&
		!strings.Contains(base, "item") &&
		!strings.Contains(base, "alteracao") &&
		!strings.Contains(base, "aditivo")
}

func isZIPBytes(b []byte) bool {
	return len(b) >= 4 && bytes.Equal(b[:4], []byte{0x50, 0x4b, 0x03, 0x04})
}

func decodeLicitacao(row csvRow, cfg parseConfig) (Licitacao, error) {
	ano, err := parseOptionalInt(row.get("ANO_LICITACAO", "ANO"))
	if err != nil {
		return Licitacao{}, fmt.Errorf("%w: row %d ANO_LICITACAO: %v", ErrInvalidCSV, row.rowNumber, err)
	}
	anoProc, err := parseOptionalInt(row.get("ANO_PROCESSO"))
	if err != nil {
		return Licitacao{}, fmt.Errorf("%w: row %d ANO_PROCESSO: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlEstText := row.get("VL_LICITACAO", "VL_ESTIMADO", "VL_PREVISTO", "VALOR_ESTIMADO", "VALOR_LICITACAO")
	vlEstCents, hasVlEst, err := tces.ParseOptionalCentavos(vlEstText)
	if err != nil {
		return Licitacao{}, fmt.Errorf("%w: row %d valor estimado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlHomText := row.get("VL_HOMOLOGADO", "VL_TOTAL_HOMOLOGADO", "VL_ADJUDICADO", "VALOR_HOMOLOGADO")
	vlHomCents, hasVlHom, err := tces.ParseOptionalCentavos(vlHomText)
	if err != nil {
		return Licitacao{}, fmt.Errorf("%w: row %d valor homologado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	modalidade := row.get("DS_MODALIDADE", "MODALIDADE", "DS_TIPO_MODALIDADE")
	codModalidade := row.get("CD_TIPO_MODALIDADE", "CD_MODALIDADE", "TP_LICITACAO")
	if modalidade == "" {
		modalidade = codModalidade
	}

	rec := Licitacao{
		CodigoOrgao:          row.get("CD_ORGAO", "CD_ORGAO_ENTIDADE", "CODIGO_ORGAO"),
		NomeOrgao:            row.get("NM_ORGAO", "NOME_ORGAO", "ORGAO"),
		CNPJOrgao:            row.get("NR_CNPJ_ORGAO", "CNPJ_ORGAO", "CNPJ_ENTIDADE"),
		CodigoMunicipioIBGE:  row.get("CD_MUNICIPIO_IBGE", "CD_IBGE", "CODIGO_MUNICIPIO_IBGE"),
		NomeMunicipio:        row.get("NM_MUNICIPIO", "MUNICIPIO", "NOME_MUNICIPIO"),
		Esfera:               row.get("TP_ESFERA", "ESFERA"),
		Ano:                  ano,
		Numero:               row.get("NR_LICITACAO", "NUMERO_LICITACAO", "NUMERO"),
		NumeroProcesso:       row.get("NR_PROCESSO", "NUMERO_PROCESSO", "PROCESSO"),
		AnoProcesso:          anoProc,
		Modalidade:           modalidade,
		CodigoModalidade:     codModalidade,
		TipoObjeto:           row.get("TP_OBJETO", "TIPO_OBJETO"),
		Objeto:               row.get("DS_OBJETO", "OBJETO"),
		Situacao:             row.get("DS_SITUACAO", "TP_SITUACAO", "SITUACAO"),
		DataAbertura:         row.get("DT_ABERTURA", "DATA_ABERTURA"),
		DataHomologacao:      row.get("DT_HOMOLOGACAO", "DATA_HOMOLOGACAO"),
		DataAdjudicacao:      row.get("DT_ADJUDICACAO", "DATA_ADJUDICACAO"),
		DataPublicacao:       row.get("DT_PUBLICACAO", "DT_EDITAL", "DATA_PUBLICACAO"),
		ValorEstimadoCents:   vlEstCents,
		HasValorEstimado:     hasVlEst,
		ValorEstimadoTexto:   vlEstText,
		ValorHomologadoCents: vlHomCents,
		HasValorHomologado:   hasVlHom,
		ValorHomologadoTexto: vlHomText,
		CPFCNPJVencedor:      row.get("NR_DOCUMENTO_VENCEDOR", "CPF_CNPJ_VENCEDOR", "CNPJ_VENCEDOR", "NR_DOCUMENTO"),
		NomeVencedor:         row.get("NM_VENCEDOR", "NOME_VENCEDOR", "NM_FORNECEDOR"),
		LinkOrigem:           row.get("LINK_LICITACAO", "DS_LINK", "URL"),
		DatasetID:            cfg.datasetID,
		ResourceID:           cfg.resourceID,
		ResourceName:         cfg.resourceName,
		SourceURL:            cfg.sourceURL,
		SourceRecord:         formatSourceRecord(cfg.recordPrefix, row.rowNumber),
		RowNumber:            row.rowNumber,
		Extras:               row.unmapped(),
	}
	return rec, nil
}

func decodeContrato(row csvRow, cfg parseConfig) (Contrato, error) {
	anoContrato, err := parseOptionalInt(row.get("ANO_CONTRATO", "ANO"))
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d ANO_CONTRATO: %v", ErrInvalidCSV, row.rowNumber, err)
	}
	anoLicitacao, err := parseOptionalInt(row.get("ANO_LICITACAO"))
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d ANO_LICITACAO: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlContratoText := row.get("VL_CONTRATO", "VL_INICIAL", "VALOR_CONTRATO", "VALOR_INICIAL")
	vlContratoCents, hasVlContrato, err := tces.ParseOptionalCentavos(vlContratoText)
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d valor contrato: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	vlAtualText := row.get("VL_ATUALIZADO", "VL_TOTAL", "VALOR_ATUALIZADO", "VALOR_TOTAL")
	vlAtualCents, hasVlAtual, err := tces.ParseOptionalCentavos(vlAtualText)
	if err != nil {
		return Contrato{}, fmt.Errorf("%w: row %d valor atualizado: %v", ErrInvalidCSV, row.rowNumber, err)
	}

	rec := Contrato{
		CodigoOrgao:          row.get("CD_ORGAO", "CD_ORGAO_ENTIDADE", "CODIGO_ORGAO"),
		NomeOrgao:            row.get("NM_ORGAO", "NOME_ORGAO", "ORGAO"),
		CNPJOrgao:            row.get("NR_CNPJ_ORGAO", "CNPJ_ORGAO", "CNPJ_ENTIDADE"),
		CodigoMunicipioIBGE:  row.get("CD_MUNICIPIO_IBGE", "CD_IBGE", "CODIGO_MUNICIPIO_IBGE"),
		NomeMunicipio:        row.get("NM_MUNICIPIO", "MUNICIPIO", "NOME_MUNICIPIO"),
		Esfera:               row.get("TP_ESFERA", "ESFERA"),
		NumeroContrato:       row.get("NR_CONTRATO", "NUMERO_CONTRATO"),
		AnoContrato:          anoContrato,
		TipoInstrumento:      row.get("DS_TIPO_INSTRUMENTO", "TP_INSTRUMENTO", "TIPO_INSTRUMENTO"),
		NumeroLicitacao:      row.get("NR_LICITACAO", "NUMERO_LICITACAO"),
		AnoLicitacao:         anoLicitacao,
		ModalidadeLicitacao:  row.get("DS_MODALIDADE", "MODALIDADE", "CD_TIPO_MODALIDADE"),
		NumeroProcesso:       row.get("NR_PROCESSO", "NUMERO_PROCESSO", "PROCESSO"),
		Objeto:               row.get("DS_OBJETO", "OBJETO"),
		Situacao:             row.get("DS_SITUACAO", "TP_SITUACAO", "SITUACAO"),
		ContratadoDocumento:  row.get("NR_DOCUMENTO_CONTRATADO", "CPF_CNPJ_CONTRATADO", "CNPJ_CONTRATADO", "NR_DOCUMENTO"),
		ContratadoNome:       row.get("NM_CONTRATADO", "NOME_CONTRATADO", "NM_FORNECEDOR", "RAZAO_SOCIAL"),
		DataInicioVigencia:   row.get("DT_INICIO_VIGENCIA", "DATA_INICIO_VIGENCIA"),
		DataFimVigencia:      row.get("DT_FINAL_VIGENCIA", "DT_FIM_VIGENCIA", "DATA_FIM_VIGENCIA"),
		DataAssinatura:       row.get("DT_ASSINATURA", "DATA_ASSINATURA"),
		ValorContratoCents:   vlContratoCents,
		HasValorContrato:     hasVlContrato,
		ValorContratoTexto:   vlContratoText,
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
	}
	return rec, nil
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

	rowNum := 1 // header is line 1; data rows start at 2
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
