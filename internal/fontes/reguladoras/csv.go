package reguladoras

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// win1252Extras maps Windows-1252 bytes 0x80..0x9F to Unicode runes.
var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// utf8NormalizeReader streams lines from r, keeping valid UTF-8 lines as-is
// and decoding invalid-UTF-8 (ISO-8859-1 / Windows-1252) lines to UTF-8 while
// stripping NUL bytes and leading UTF-8 BOMs.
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
		if b <= 0x9F {
			out.WriteRune(win1252Extras[b-0x80])
			continue
		}
		out.WriteRune(rune(b))
	}
	return out.Bytes()
}

// ParseOutorgas streams Outorga records from a CSV reader into fn, preserving
// agency, normalized CNPJ/CPF-CNPJ, act metadata, and provenance.
func ParseOutorgas(r io.Reader, opts ParseOptions, fn func(Outorga) error) error {
	return parseCSVRecords(r, opts, KindOutorga, fn, buildOutorgaRecord)
}

// ParseSancoes streams Sancao records from a CSV reader into fn, preserving
// agency, normalized CNPJ/CPF-CNPJ, act metadata, fine amount in centavos, and provenance.
func ParseSancoes(r io.Reader, opts ParseOptions, fn func(Sancao) error) error {
	return parseCSVRecords(r, opts, KindSancao, fn, buildSancaoRecord)
}

// ParseTarifas streams Tarifa records from a CSV reader into fn, preserving
// agency, normalized CNPJ/CPF-CNPJ, act metadata, tariff value in centavos, and provenance.
func ParseTarifas(r io.Reader, opts ParseOptions, fn func(Tarifa) error) error {
	return parseCSVRecords(r, opts, KindTarifa, fn, buildTarifaRecord)
}

// ParseOutorgasZIP extracts CSV/TXT entries from a ZIP archive and streams
// Outorga records into fn.
func ParseOutorgasZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(Outorga) error) error {
	return parseZIPRecords(r, size, opts, fn, ParseOutorgas)
}

// ParseSancoesZIP extracts CSV/TXT entries from a ZIP archive and streams
// Sancao records into fn.
func ParseSancoesZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(Sancao) error) error {
	return parseZIPRecords(r, size, opts, fn, ParseSancoes)
}

// ParseTarifasZIP extracts CSV/TXT entries from a ZIP archive and streams
// Tarifa records into fn.
func ParseTarifasZIP(r io.ReaderAt, size int64, opts ParseOptions, fn func(Tarifa) error) error {
	return parseZIPRecords(r, size, opts, fn, ParseTarifas)
}

func parseZIPRecords[T any](
	r io.ReaderAt,
	size int64,
	opts ParseOptions,
	fn func(T) error,
	parser streamParseFunc[T],
) error {
	if r == nil {
		return fmt.Errorf("%w: zip reader must not be nil", ErrInvalidParams)
	}
	if fn == nil {
		return ErrNilCallback
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: open zip archive: %v", ErrUnsupportedFormat, err)
	}
	return streamZipReader(zr, func(entry io.Reader) error {
		return parser(entry, opts, fn)
	})
}

func streamCSVOrZIP(body []byte, fn func(io.Reader) error) error {
	if isZIPPayload(body) {
		zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return fmt.Errorf("%w: open zip archive: %v", ErrUnsupportedFormat, err)
		}
		return streamZipReader(zr, fn)
	}
	return fn(bytes.NewReader(body))
}

func streamZipReader(zr *zip.Reader, fn func(io.Reader) error) error {
	processed := 0
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		ext := strings.ToLower(path.Ext(f.Name))
		if ext != ".csv" && ext != ".txt" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%w: open zip entry %s: %v", ErrUnsupportedFormat, f.Name, err)
		}
		callErr := fn(rc)
		closeErr := rc.Close()
		if callErr != nil {
			return callErr
		}
		if closeErr != nil {
			return closeErr
		}
		processed++
	}
	if processed == 0 {
		return fmt.Errorf("%w: zip archive contained no CSV/TXT entries", ErrUnsupportedFormat)
	}
	return nil
}

func isZIPPayload(body []byte) bool {
	return bytes.HasPrefix(body, []byte{'P', 'K', 0x03, 0x04}) ||
		bytes.HasPrefix(body, []byte{'P', 'K', 0x05, 0x06})
}

func parseCSVRecords[T any](
	r io.Reader,
	opts ParseOptions,
	kind RecordKind,
	fn func(T) error,
	builder func(csvRow, ParseOptions, int) (T, error),
) error {
	if r == nil {
		return fmt.Errorf("%w: csv reader must not be nil", ErrInvalidParams)
	}
	if fn == nil {
		return ErrNilCallback
	}

	reader, err := newCSVRowReader(r, opts.Delimiter)
	if err != nil {
		return err
	}

	rowNum := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowNum++
		rec, err := builder(row, opts, rowNum)
		if err != nil {
			return err
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
}

type csvRow struct {
	fields []string
	index  map[string]int
}

func (r csvRow) get(aliases ...string) string {
	for _, alias := range aliases {
		key := normalizeColumnKey(alias)
		idx, ok := r.index[key]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if val := strings.TrimSpace(r.fields[idx]); val != "" {
			return val
		}
	}
	return ""
}

type csvRowReader struct {
	cr    *csv.Reader
	index map[string]int
}

func newCSVRowReader(r io.Reader, forcedDelimiter rune) (*csvRowReader, error) {
	norm := newUTF8NormalizeReader(r)
	br := bufio.NewReaderSize(norm, 64*1024)

	var headerLine string
	for {
		line, err := br.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if looksLikeHTML([]byte(trimmed)) {
				return nil, fmt.Errorf("%w: expected CSV header, received HTML", ErrUnsupportedFormat)
			}
			headerLine = line
			break
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, ErrEmptyCSV
			}
			return nil, fmt.Errorf("%w: read header: %v", ErrInvalidCSV, err)
		}
	}

	delimiter := forcedDelimiter
	if delimiter == 0 {
		delimiter = detectDelimiter(headerLine)
	}

	combined := io.MultiReader(strings.NewReader(headerLine), br)
	cr := csv.NewReader(combined)
	cr.Comma = delimiter
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	headerFields, err := cr.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, ErrEmptyCSV
		}
		return nil, fmt.Errorf("%w: parse CSV header: %v", ErrInvalidCSV, err)
	}

	index := make(map[string]int, len(headerFields))
	for i, h := range headerFields {
		key := normalizeColumnKey(h)
		if key == "" {
			continue
		}
		if _, exists := index[key]; !exists {
			index[key] = i
		}
	}
	if len(index) == 0 {
		return nil, ErrEmptyCSV
	}

	cr.ReuseRecord = true
	return &csvRowReader{cr: cr, index: index}, nil
}

func (r *csvRowReader) next() (csvRow, bool, error) {
	for {
		fields, err := r.cr.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return csvRow{}, false, nil
			}
			return csvRow{}, false, fmt.Errorf("%w: read CSV row: %v", ErrInvalidCSV, err)
		}
		if isBlankRecord(fields) {
			continue
		}
		return csvRow{fields: fields, index: r.index}, true, nil
	}
}

func isBlankRecord(fields []string) bool {
	for _, f := range fields {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func detectDelimiter(line string) rune {
	candidates := []rune{';', ',', '\t', '|'}
	best := ';'
	bestCount := -1
	for _, sep := range candidates {
		count := countUnquotedDelimiter(line, sep)
		if count > bestCount {
			bestCount = count
			best = sep
		}
	}
	if bestCount <= 0 {
		return ';'
	}
	return best
}

func countUnquotedDelimiter(line string, sep rune) int {
	inQuotes := false
	count := 0
	for _, ch := range line {
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && ch == sep {
			count++
		}
	}
	return count
}

type commonRecordFields struct {
	Agency      AgencyCode
	CNPJ        string
	CNPJRaw     string
	CPFCNPJ     string
	RazaoSocial string
	Ato         string
	TipoAto     string
	NumeroAto   string
	DataAto     string
	Processo    string
	UF          string
	Municipio   string
	Provenance  Provenance
}

func extractCommonFields(row csvRow, opts ParseOptions, kind RecordKind, rowNum int) commonRecordFields {
	agency := opts.Agency
	if agency != "" {
		if parsed, err := ParseAgencyCode(string(agency)); err == nil {
			agency = parsed
		}
	} else if rawAgency := row.get("agencia", "sigla_agencia", "orgao", "orgao_regulador", "entidade_reguladora"); rawAgency != "" {
		if parsed, err := ParseAgencyCode(rawAgency); err == nil {
			agency = parsed
		} else {
			agency = AgencyCode(strings.ToUpper(strings.TrimSpace(rawAgency)))
		}
	}

	cnpjRaw := row.get(
		"cnpj",
		"numcpfcnpj",
		"num_cpf_cnpj",
		"cpf_cnpj",
		"cpfcnpj",
		"cnpj_cpf",
		"nr_cnpj",
		"nu_cnpj",
		"nr_cnpj_cpf",
		"cnpj_empresa",
		"cnpj_prestadora",
		"nu_cnpj_prestadora",
		"cnpj_operadora",
		"cnpj_outorgado",
		"cnpj_outorgada",
		"cnpj_autuado",
		"cnpj_autuada",
		"cnpj_concessionaria",
		"cnpj_agente",
		"cnpj_titular",
		"cnpj_infrator",
		"documento",
	)
	cnpj, cpfCnpj := splitCPFCNPJ(cnpjRaw)

	razaoSocial := row.get(
		"razao_social",
		"nome_razao_social",
		"nom_razao_social",
		"nm_razao_social",
		"denominacao",
		"denominacao_social",
		"nome_empresa",
		"empresa",
		"prestadora",
		"operadora",
		"concessionaria",
		"agente",
		"nom_agente",
		"outorgado",
		"outorgada",
		"autuado",
		"autuada",
		"titular",
		"empreendedor",
		"entidade",
		"nome",
	)

	tipoAto := row.get("tipo_ato", "tp_ato", "especie_ato", "instrumento", "tipo_documento", "natureza_ato")
	numeroAto := row.get(
		"numero_ato",
		"num_ato",
		"nr_ato",
		"nu_ato",
		"numero_resolucao",
		"num_resolucao",
		"nr_resolucao",
		"numero_portaria",
		"num_portaria",
		"numero_despacho",
		"numero_auto",
		"num_auto_infracao",
		"nr_auto",
	)
	dataAto := row.get(
		"data_ato",
		"dt_ato",
		"data_publicacao",
		"dt_publicacao",
		"data_resolucao",
		"data_portaria",
		"data_despacho",
		"data_auto",
		"dt_auto",
	)
	ato := row.get(
		"ato",
		"ato_autorizativo",
		"ato_outorga",
		"ato_sancionador",
		"ato_tarifario",
		"resolucao",
		"despacho",
		"portaria",
		"auto_infracao",
		"documento_ato",
	)
	if ato == "" {
		ato = composeAto(tipoAto, numeroAto)
	}

	processo := row.get(
		"processo",
		"num_processo",
		"numero_processo",
		"nr_processo",
		"nu_processo",
		"processo_sei",
		"nu_processo_sei",
		"nup",
		"processo_administrativo",
		"pado",
	)
	uf := strings.ToUpper(row.get("uf", "sigla_uf", "sg_uf", "estado"))
	municipio := row.get("municipio", "nom_municipio", "nm_municipio", "cidade", "localidade")

	fetchedAt := opts.FetchedAt
	var manifestCopy *coleta.Manifest
	if opts.Manifest != nil {
		m := *opts.Manifest
		manifestCopy = &m
		if fetchedAt == "" {
			fetchedAt = m.FetchedAt
		}
	}

	sourceRecord := formatSourceRecord(agency, kind, opts.ResourceID, rowNum, firstNonEmpty(cnpj, cpfCnpj, ato, processo))

	return commonRecordFields{
		Agency:      agency,
		CNPJ:        cnpj,
		CNPJRaw:     cnpjRaw,
		CPFCNPJ:     cpfCnpj,
		RazaoSocial: razaoSocial,
		Ato:         ato,
		TipoAto:     tipoAto,
		NumeroAto:   numeroAto,
		DataAto:     dataAto,
		Processo:    processo,
		UF:          uf,
		Municipio:   municipio,
		Provenance: Provenance{
			Agency:       agency,
			DatasetID:    opts.DatasetID,
			ResourceID:   opts.ResourceID,
			SourceURL:    opts.SourceURL,
			SourceRecord: sourceRecord,
			RowNumber:    rowNum,
			FetchedAt:    fetchedAt,
			Manifest:     manifestCopy,
		},
	}
}

func composeAto(tipoAto, numeroAto string) string {
	switch {
	case tipoAto != "" && numeroAto != "":
		return tipoAto + " " + numeroAto
	case numeroAto != "":
		return numeroAto
	default:
		return tipoAto
	}
}

func formatSourceRecord(agency AgencyCode, kind RecordKind, resourceID string, rowNum int, key string) string {
	ag := string(agency)
	if ag == "" {
		ag = "UNKNOWN"
	}
	k := strings.ToLower(string(kind))
	if k == "" {
		k = "record"
	}
	if resourceID != "" && key != "" {
		return fmt.Sprintf("%s:%s:%s:row:%d:%s", ag, k, resourceID, rowNum, key)
	}
	if resourceID != "" {
		return fmt.Sprintf("%s:%s:%s:row:%d", ag, k, resourceID, rowNum)
	}
	if key != "" {
		return fmt.Sprintf("%s:%s:row:%d:%s", ag, k, rowNum, key)
	}
	return fmt.Sprintf("%s:%s:row:%d", ag, k, rowNum)
}

func buildOutorgaRecord(row csvRow, opts ParseOptions, rowNum int) (Outorga, error) {
	common := extractCommonFields(row, opts, KindOutorga, rowNum)
	return Outorga{
		Agency:         common.Agency,
		CNPJ:           common.CNPJ,
		CNPJRaw:        common.CNPJRaw,
		CPFCNPJ:        common.CPFCNPJ,
		RazaoSocial:    common.RazaoSocial,
		Ato:            common.Ato,
		TipoAto:        common.TipoAto,
		NumeroAto:      common.NumeroAto,
		DataAto:        common.DataAto,
		Processo:       common.Processo,
		TipoOutorga:    row.get("tipo_outorga", "tp_outorga", "modalidade_outorga", "regime", "modalidade", "tipo_autorizacao"),
		Servico:        row.get("servico", "desc_servico", "servico_telecom", "objeto", "atividade", "modal"),
		CodigoOutorga:  row.get("codigo_outorga", "cod_outorga", "ceg", "codigo_ceg", "fistel", "num_fistel", "registro_ans", "cd_operadora", "afe", "numero_afe", "codigo_empreendimento"),
		Empreendimento: row.get("empreendimento", "nom_empreendimento", "nome_empreendimento", "usina", "porto", "terminal", "aerodromo", "estacao"),
		Situacao:       row.get("situacao", "status", "situacao_outorga", "dsc_situacao", "fase"),
		UF:             common.UF,
		Municipio:      common.Municipio,
		DataInicio:     row.get("data_inicio", "dt_inicio", "inicio_vigencia", "data_outorga", "dt_outorga", "data_concessao"),
		DataFim:        row.get("data_fim", "dt_fim", "fim_vigencia", "data_termino", "vencimento"),
		Provenance:     common.Provenance,
	}, nil
}

func buildSancaoRecord(row csvRow, opts ParseOptions, rowNum int) (Sancao, error) {
	common := extractCommonFields(row, opts, KindSancao, rowNum)
	valorRaw := row.get("valor_multa", "vl_multa", "valor", "valor_penalidade", "multa", "valor_aplicado", "vl_penalidade")
	valorCents, err := ParseOptionalCentavos(valorRaw)
	if err != nil {
		return Sancao{}, fmt.Errorf("%w: row %d valor_multa: %v", ErrInvalidCSV, rowNum, err)
	}
	return Sancao{
		Agency:          common.Agency,
		CNPJ:            common.CNPJ,
		CNPJRaw:         common.CNPJRaw,
		CPFCNPJ:         common.CPFCNPJ,
		RazaoSocial:     common.RazaoSocial,
		Ato:             common.Ato,
		TipoAto:         common.TipoAto,
		NumeroAto:       common.NumeroAto,
		DataAto:         common.DataAto,
		Processo:        common.Processo,
		TipoSancao:      row.get("tipo_sancao", "tp_sancao", "penalidade", "tipo_penalidade", "sancao", "natureza_infracao"),
		Motivo:          row.get("motivo", "descricao_infracao", "infracao", "enquadramento", "fundamentacao", "ocorrencia", "descricao"),
		Situacao:        row.get("situacao", "status", "situacao_sancao", "situacao_processo", "status_pagamento"),
		ValorMultaCents: valorCents,
		ValorMultaRaw:   valorRaw,
		UF:              common.UF,
		Municipio:       common.Municipio,
		DataInicio:      row.get("data_inicio", "dt_inicio", "data_aplicacao", "data_infracao", "dt_infracao"),
		DataFim:         row.get("data_fim", "dt_fim", "fim_vigencia", "data_baixa", "data_transito_julgado"),
		Provenance:      common.Provenance,
	}, nil
}

func buildTarifaRecord(row csvRow, opts ParseOptions, rowNum int) (Tarifa, error) {
	common := extractCommonFields(row, opts, KindTarifa, rowNum)
	valorRaw := row.get("valor_tarifa", "vl_tarifa", "tarifa", "valor", "preco", "vl_unitario", "tarifa_basica", "valor_pedagio", "reajuste")
	valorCents, err := ParseOptionalCentavos(valorRaw)
	if err != nil {
		return Tarifa{}, fmt.Errorf("%w: row %d valor_tarifa: %v", ErrInvalidCSV, rowNum, err)
	}
	moeda := row.get("moeda", "unidade_monetaria")
	if moeda == "" && valorCents != nil {
		moeda = "BRL"
	}
	return Tarifa{
		Agency:           common.Agency,
		CNPJ:             common.CNPJ,
		CNPJRaw:          common.CNPJRaw,
		CPFCNPJ:          common.CPFCNPJ,
		RazaoSocial:      common.RazaoSocial,
		Ato:              common.Ato,
		TipoAto:          common.TipoAto,
		NumeroAto:        common.NumeroAto,
		DataAto:          common.DataAto,
		Processo:         common.Processo,
		TipoTarifa:       row.get("tipo_tarifa", "tp_tarifa", "modalidade_tarifaria", "grupo_tarifario", "subgrupo", "servico"),
		Categoria:        row.get("categoria", "classe", "classe_consumo", "eixo", "faixa", "praca", "trecho", "produto"),
		Unidade:          row.get("unidade", "unidade_medida", "unid", "base_calculo"),
		ValorTarifaCents: valorCents,
		ValorTarifaRaw:   valorRaw,
		Moeda:            moeda,
		UF:               common.UF,
		Municipio:        common.Municipio,
		VigenciaInicio:   row.get("vigencia_inicio", "inicio_vigencia", "data_inicio", "dt_inicio", "data_vigencia", "dt_vigencia"),
		VigenciaFim:      row.get("vigencia_fim", "fim_vigencia", "data_fim", "dt_fim"),
		Provenance:       common.Provenance,
	}, nil
}

// NormalizeCNPJ extracts digits from raw and returns a 14-digit CNPJ if present,
// or an empty string otherwise.
func NormalizeCNPJ(raw string) string {
	cnpj, _ := splitCPFCNPJ(raw)
	return cnpj
}

func splitCPFCNPJ(raw string) (cnpj string, cpfCnpj string) {
	digits := digitsOnly(raw)
	if digits == "" {
		return "", ""
	}
	if len(digits) == 14 {
		return digits, digits
	}
	return "", digits
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func normalizeColumnKey(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	lastUnderscore := false
	for _, r := range strings.TrimSpace(raw) {
		folded := foldLatinRune(unicode.ToLower(r))
		if (folded >= 'a' && folded <= 'z') || (folded >= '0' && folded <= '9') {
			b.WriteRune(folded)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func foldLatinRune(r rune) rune {
	switch r {
	case 'á', 'à', 'â', 'ã', 'ä', 'å':
		return 'a'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'í', 'ì', 'î', 'ï':
		return 'i'
	case 'ó', 'ò', 'ô', 'õ', 'ö':
		return 'o'
	case 'ú', 'ù', 'û', 'ü':
		return 'u'
	case 'ç':
		return 'c'
	case 'ñ':
		return 'n'
	default:
		return r
	}
}

// ParseOptionalCentavos parses raw into *int64 centavos, returning (nil, nil)
// when raw is blank or "-".
func ParseOptionalCentavos(raw string) (*int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "-" {
		return nil, nil
	}
	v, err := ParseCentavos(trimmed)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ParseCentavos parses a Brazilian or dot-decimal monetary string into exact
// integer centavos (1/100 BRL) without floating-point intermediates.
func ParseCentavos(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%w: empty input", ErrInvalidMoney)
	}

	neg := false
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
		if s[0] == '-' {
			neg = !neg
			s = s[1:]
			continue
		}
		if s[0] == '+' {
			s = s[1:]
			continue
		}
		if strings.HasPrefix(strings.ToUpper(s), "R$") {
			s = s[2:]
			continue
		}
		break
	}

	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}

	var intPartStr, fracPartStr string
	if commaIdx := strings.IndexByte(s, ','); commaIdx >= 0 {
		intPartStr = s[:commaIdx]
		fracPartStr = s[commaIdx+1:]
		if strings.IndexByte(fracPartStr, ',') >= 0 || strings.IndexByte(fracPartStr, '.') >= 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
	} else {
		switch strings.Count(s, ".") {
		case 0:
			intPartStr = s
		case 1:
			dotIdx := strings.IndexByte(s, '.')
			intPartStr = s[:dotIdx]
			fracPartStr = s[dotIdx+1:]
		default:
			intPartStr = s
		}
	}

	var intPart int64
	var hasDigits bool
	for i := 0; i < len(intPartStr); i++ {
		ch := intPartStr[i]
		if ch == '.' || ch == ' ' {
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
		hasDigits = true
		d := int64(ch - '0')
		if intPart > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
		}
		intPart = intPart*10 + d
	}

	var fracPart int64
	var roundUp bool
	if fracPartStr != "" {
		for i := 0; i < len(fracPartStr); i++ {
			ch := fracPartStr[i]
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
			}
			hasDigits = true
			d := int64(ch - '0')
			switch i {
			case 0:
				fracPart = d * 10
			case 1:
				fracPart += d
			case 2:
				roundUp = d >= 5
			}
		}
	}
	if !hasDigits {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}
	if roundUp {
		fracPart++
		if fracPart == 100 {
			fracPart = 0
			if intPart == math.MaxInt64 {
				return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
			}
			intPart++
		}
	}

	if intPart > (math.MaxInt64-fracPart)/100 {
		return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
	}
	cents := intPart*100 + fracPart
	if neg {
		cents = -cents
	}
	return cents, nil
}

var htmlPrefixes = [][]byte{
	[]byte("<!doctype"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
	[]byte("<title"),
	[]byte("<script"),
	[]byte("<style"),
	[]byte("<div"),
	[]byte("<span"),
	[]byte("<p>"),
	[]byte("<h1"),
	[]byte("<!--"),
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range htmlPrefixes {
		if bytes.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
