package saude

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

var win1252Table = [32]rune{
	'\u20AC', '\u0081', '\u201A', '\u0192', '\u201E', '\u2026', '\u2020', '\u2021',
	'\u02C6', '\u2030', '\u0160', '\u2039', '\u0152', '\u008D', '\u017D', '\u008F',
	'\u0090', '\u2018', '\u2019', '\u201C', '\u201D', '\u2022', '\u2013', '\u2014',
	'\u02DC', '\u2122', '\u0161', '\u203A', '\u0153', '\u009D', '\u017E', '\u0178',
}

type streamEncoding int

const (
	encodingAuto streamEncoding = iota
	encodingUTF8
	encodingWin1252
)

// lineDecoderReader streams an io.Reader, stripping a leading UTF-8 BOM and NUL
// bytes and transparently converting Windows-1252/Latin-1 lines to UTF-8 if
// non-UTF-8 sequences are encountered.
type lineDecoderReader struct {
	br      *bufio.Reader
	mode    streamEncoding
	started bool
	pending []byte
	eof     bool
}

func newLineDecoderReader(r io.Reader) *lineDecoderReader {
	return &lineDecoderReader{
		br:   bufio.NewReaderSize(r, 32*1024),
		mode: encodingAuto,
	}
}

func (l *lineDecoderReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(l.pending) == 0 {
		if l.eof {
			return 0, io.EOF
		}
		line, err := l.br.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return 0, err
		}
		if err == io.EOF {
			l.eof = true
		}
		if len(line) == 0 && l.eof {
			return 0, io.EOF
		}

		if !l.started {
			l.started = true
			if bytes.HasPrefix(line, utf8BOM) {
				line = bytes.TrimPrefix(line, utf8BOM)
				l.mode = encodingUTF8
			}
		}

		if bytes.IndexByte(line, 0) >= 0 {
			line = bytes.ReplaceAll(line, []byte{0}, nil)
		}

		if l.mode == encodingAuto && !utf8.Valid(line) {
			l.mode = encodingWin1252
		}
		if l.mode == encodingWin1252 && len(line) > 0 {
			line = decodeWin1252ToUTF8(line)
		}
		l.pending = line
	}

	n := copy(p, l.pending)
	l.pending = l.pending[n:]
	return n, nil
}

func decodeWin1252ToUTF8(src []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(src) + len(src)/8)
	for _, b := range src {
		if b < 0x80 {
			out.WriteByte(b)
			continue
		}
		if b <= 0x9F {
			out.WriteRune(win1252Table[b-0x80])
			continue
		}
		out.WriteRune(rune(b))
	}
	return out.Bytes()
}

// CSVOption configures NewCSVReader and StreamEstabelecimentosCSV.
type CSVOption func(*csvOptions)

type csvOptions struct {
	delimiter rune
	manifest  *coleta.Manifest
}

// WithDelimiter forces a specific CSV delimiter (e.g. ';' or ',') instead of
// auto-detecting from the header row.
func WithDelimiter(comma rune) CSVOption {
	return func(o *csvOptions) {
		o.delimiter = comma
	}
}

// WithManifest attaches a coleta.Manifest provenance record to streamed rows
// and parsed establishments.
func WithManifest(m coleta.Manifest) CSVOption {
	return func(o *csvOptions) {
		cp := m
		o.manifest = &cp
	}
}

// CSVRow represents a single streamed record from a DATASUS/CNES CSV file.
type CSVRow struct {
	Line     int
	Manifest *coleta.Manifest

	header []string
	fields []string
	index  map[string]int
}

// Header returns a copy of the trimmed CSV header column names.
func (r CSVRow) Header() []string {
	cp := make([]string, len(r.header))
	copy(cp, r.header)
	return cp
}

// Fields returns a copy of the row's trimmed field values.
func (r CSVRow) Fields() []string {
	cp := make([]string, len(r.fields))
	copy(cp, r.fields)
	return cp
}

// Get returns the first non-empty trimmed value matching any of the supplied
// column names (case-insensitive).
func (r CSVRow) Get(aliases ...string) string {
	for _, alias := range aliases {
		idx, ok := r.index[normalizeColumnName(alias)]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if v := strings.TrimSpace(r.fields[idx]); v != "" {
			return v
		}
	}
	return ""
}

// Map returns a map of header column name to trimmed value for the row.
func (r CSVRow) Map() map[string]string {
	m := make(map[string]string, len(r.header))
	for i, col := range r.header {
		if i < len(r.fields) {
			m[col] = r.fields[i]
		} else {
			m[col] = ""
		}
	}
	return m
}

// CSVReader streams DATASUS/CNES tabular CSV files line by line in constant
// memory, supporting UTF-8 (with or without BOM), Latin-1/Windows-1252, and
// ';' or ',' delimiters.
type CSVReader struct {
	reader    *csv.Reader
	delimiter rune
	header    []string
	index     map[string]int
	manifest  *coleta.Manifest
	line      int
}

// NewCSVReader wraps r in a streaming UTF-8/Windows-1252 normalizer, detects the
// delimiter (';' or ','), reads the header row, and prepares for row-by-row
// streaming via Next.
func NewCSVReader(r io.Reader, opts ...CSVOption) (*CSVReader, error) {
	if r == nil {
		return nil, ErrEmptyCSV
	}
	var cfg csvOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	br := bufio.NewReaderSize(newLineDecoderReader(r), 32*1024)
	var headerLine string
	lineNum := 0

	for {
		line, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("saude: read CSV header: %w", err)
		}
		lineNum++
		trimmed := strings.TrimSpace(strings.TrimRight(line, "\r\n"))
		if trimmed != "" {
			headerLine = trimmed
			break
		}
		if err == io.EOF {
			return nil, ErrEmptyCSV
		}
	}

	comma := cfg.delimiter
	if comma == 0 {
		comma = detectDelimiter(headerLine)
	}

	headerFields, err := parseSingleCSVLine(headerLine, comma)
	if err != nil {
		return nil, fmt.Errorf("saude: parse CSV header: %w", err)
	}
	if len(headerFields) == 0 {
		return nil, ErrEmptyCSV
	}

	index := make(map[string]int, len(headerFields))
	for i, col := range headerFields {
		clean := strings.TrimSpace(col)
		headerFields[i] = clean
		norm := normalizeColumnName(clean)
		if norm != "" {
			if _, exists := index[norm]; !exists {
				index[norm] = i
			}
		}
	}

	cr := csv.NewReader(br)
	cr.Comma = comma
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	return &CSVReader{
		reader:    cr,
		delimiter: comma,
		header:    headerFields,
		index:     index,
		manifest:  cfg.manifest,
		line:      lineNum,
	}, nil
}

// Delimiter returns the active CSV field delimiter.
func (c *CSVReader) Delimiter() rune {
	return c.delimiter
}

// Header returns a copy of the parsed CSV header columns.
func (c *CSVReader) Header() []string {
	cp := make([]string, len(c.header))
	copy(cp, c.header)
	return cp
}

// Manifest returns a copy of the attached coleta.Manifest, if present.
func (c *CSVReader) Manifest() *coleta.Manifest {
	if c.manifest == nil {
		return nil
	}
	cp := *c.manifest
	return &cp
}

// Next reads and returns the next non-empty CSV record. It returns io.EOF when
// all records have been read.
func (c *CSVReader) Next() (CSVRow, error) {
	for {
		rec, err := c.reader.Read()
		if err != nil {
			return CSVRow{}, err
		}
		c.line++
		if isBlankRecord(rec) {
			continue
		}
		fields := make([]string, len(rec))
		for i, v := range rec {
			fields[i] = strings.TrimSpace(v)
		}
		var manifestCopy *coleta.Manifest
		if c.manifest != nil {
			cp := *c.manifest
			manifestCopy = &cp
		}
		return CSVRow{
			Line:     c.line,
			Manifest: manifestCopy,
			header:   c.header,
			fields:   fields,
			index:    c.index,
		}, nil
	}
}

// StreamEstabelecimentosCSV streams a DATASUS/CNES tabular CSV from r,
// preserving 6- and 7-digit IBGE municipality codes and attaching coleta.Manifest
// provenance to each parsed Estabelecimento passed to fn.
func StreamEstabelecimentosCSV(
	ctx context.Context,
	r io.Reader,
	manifest *coleta.Manifest,
	fn func(Estabelecimento) error,
	opts ...CSVOption,
) error {
	if fn == nil {
		return fmt.Errorf("saude: callback function must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	allOpts := make([]CSVOption, 0, len(opts)+1)
	if manifest != nil {
		allOpts = append(allOpts, WithManifest(*manifest))
	}
	allOpts = append(allOpts, opts...)

	reader, err := NewCSVReader(r, allOpts...)
	if err != nil {
		return err
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("saude: read CSV row: %w", err)
		}
		est := estabelecimentoFromCSVRow(row)
		if err := fn(est); err != nil {
			return err
		}
	}
}

func estabelecimentoFromCSVRow(row CSVRow) Estabelecimento {
	var sourceURL string
	if row.Manifest != nil {
		sourceURL = row.Manifest.URL
	}

	est := Estabelecimento{
		CodigoCNES:                       row.Get("CO_CNES", "CNES", "codigo_cnes", "NU_CNES"),
		NomeRazaoSocial:                  row.Get("NO_RAZAO_SOCIAL", "RAZAO_SOCIAL", "nome_razao_social"),
		NomeFantasia:                     row.Get("NO_FANTASIA", "FANTASIA", "nome_fantasia"),
		NumeroCNPJ:                       row.Get("NU_CNPJ", "CNPJ", "numero_cnpj", "CPF_CNPJ"),
		NumeroCNPJEntidade:               row.Get("NU_CNPJ_MANTENEDORA", "CNPJ_MANTENEDORA", "CNPJ_MANT", "numero_cnpj_entidade"),
		CodigoUF:                         row.Get("CO_UF", "UF", "codigo_uf"),
		SiglaUF:                          row.Get("SG_UF", "sigla_uf", "UF_SIGLA"),
		CodigoMunicipio:                  row.Get("CO_MUNICIPIO_GESTOR", "CODUFMUN", "CO_MUNICIPIO", "codigo_municipio", "CO_IBGE", "IBGE", "codigo_ibge"),
		CodigoIBGE6:                      row.Get("codigo_ibge_6", "CO_IBGE_6", "IBGE6"),
		CodigoIBGE7:                      row.Get("codigo_ibge_7", "CO_IBGE_7", "IBGE7"),
		CodigoTipoUnidade:                row.Get("TP_UNIDADE", "CO_TIPO_UNIDADE", "codigo_tipo_unidade"),
		DescricaoTipoUnidade:             row.Get("DS_TIPO_UNIDADE", "descricao_tipo_unidade"),
		EsferaAdministrativa:             row.Get("CO_ESFERA_ADMINISTRATIVA", "ESFERA_ADMINISTRATIVA", "codigo_esfera_administrativa"),
		NaturezaJuridica:                 row.Get("CO_NATUREZA_JUR", "CO_NATUREZA_JURIDICA", "codigo_natureza_juridica"),
		TipoGestao:                       row.Get("TP_GESTAO", "tipo_gestao"),
		Endereco:                         row.Get("NO_LOGRADOURO", "endereco_estabelecimento", "LOGRADOURO"),
		Numero:                           row.Get("NU_ENDERECO", "numero_estabelecimento", "NUMERO"),
		Complemento:                      row.Get("NO_COMPLEMENTO", "complemento_estabelecimento", "COMPLEMENTO"),
		Bairro:                           row.Get("NO_BAIRRO", "bairro_estabelecimento", "BAIRRO"),
		CEP:                              row.Get("CO_CEP", "CEP", "codigo_cep_estabelecimento"),
		Telefone:                         row.Get("NU_TELEFONE", "TELEFONE", "numero_telefone_estabelecimento"),
		Email:                            row.Get("NO_EMAIL", "EMAIL", "endereco_email_estabelecimento"),
		Latitude:                         row.Get("NU_LATITUDE", "LATITUDE", "latitude_estabelecimento_decimo_grau"),
		Longitude:                        row.Get("NU_LONGITUDE", "LONGITUDE", "longitude_estabelecimento_decimo_grau"),
		EstabelecimentoFazAtendimentoSUS: row.Get("ST_ATEND_SUS", "TP_ATEND_SUS", "estabelecimento_faz_atendimento_sus", "indicador_estabelecimento_faz_atendimento_sus"),
		DataAtualizacao:                  row.Get("DT_ATUALIZACAO", "data_atualizacao"),
		SourceURL:                        sourceURL,
		SourceRecord:                     fmt.Sprintf("csv:line:%d", row.Line),
		Manifest:                         row.Manifest,
	}

	// Preserve explicit 6/7-digit IBGE columns if provided alongside or instead of CodigoMunicipio.
	if est.CodigoMunicipio == "" {
		if est.CodigoIBGE7 != "" {
			est.CodigoMunicipio = est.CodigoIBGE7
		} else if est.CodigoIBGE6 != "" {
			est.CodigoMunicipio = est.CodigoIBGE6
		}
	}
	if est.CodigoIBGE6 != "" {
		if c6, c7, err := NormalizeIBGE(est.CodigoIBGE6); err == nil {
			est.CodigoIBGE6 = c6
			if est.CodigoIBGE7 == "" && c7 != "" {
				est.CodigoIBGE7 = c7
			}
		}
	}
	if est.CodigoIBGE7 != "" {
		if c6, c7, err := NormalizeIBGE(est.CodigoIBGE7); err == nil && c7 != "" {
			est.CodigoIBGE7 = c7
			if est.CodigoIBGE6 == "" {
				est.CodigoIBGE6 = c6
			}
		}
	}

	est.enrich()
	return est
}

func normalizeColumnName(name string) string {
	trimmed := strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
	return strings.ToLower(trimmed)
}

func detectDelimiter(line string) rune {
	var semiCount, commaCount int
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case ';':
			if !inQuotes {
				semiCount++
			}
		case ',':
			if !inQuotes {
				commaCount++
			}
		}
	}
	if commaCount > semiCount {
		return ','
	}
	return ';'
}

func parseSingleCSVLine(line string, comma rune) ([]string, error) {
	cr := csv.NewReader(strings.NewReader(line))
	cr.Comma = comma
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	return cr.Read()
}

func isBlankRecord(rec []string) bool {
	for _, field := range rec {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}
