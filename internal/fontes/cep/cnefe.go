package cep

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CSVEncoding controls character encoding detection when streaming CNEFE CSV inputs.
type CSVEncoding int

const (
	// EncodingAuto strips a UTF-8 BOM if present and transparently falls back
	// to Windows-1252 / Latin-1 when non-UTF-8 byte sequences are encountered.
	EncodingAuto CSVEncoding = iota

	// EncodingUTF8 treats input bytes as UTF-8 (still stripping a leading BOM).
	EncodingUTF8

	// EncodingWindows1252 decodes Windows-1252 / Latin-1 bytes into UTF-8.
	EncodingWindows1252
)

// CSVOption configures NewCNEFEReader and StreamCNEFE.
type CSVOption func(*csvConfig)

type csvConfig struct {
	delimiter  rune
	encoding   CSVEncoding
	lazyQuotes *bool
}

// WithDelimiter forces a specific CSV field delimiter instead of auto-detecting
// among ';', ',', and '\t'.
func WithDelimiter(comma rune) CSVOption {
	return func(c *csvConfig) {
		if comma != 0 {
			c.delimiter = comma
		}
	}
}

// WithEncoding sets the character encoding mode for streaming CNEFE CSV inputs.
func WithEncoding(enc CSVEncoding) CSVOption {
	return func(c *csvConfig) {
		c.encoding = enc
	}
}

// WithLazyQuotes configures encoding/csv.Reader.LazyQuotes (default true).
func WithLazyQuotes(lazy bool) CSVOption {
	return func(c *csvConfig) {
		c.lazyQuotes = &lazy
	}
}

// CNEFEReader streams address records from an IBGE CNEFE CSV input without
// buffering the entire file in memory.
type CNEFEReader struct {
	reader    *csv.Reader
	delimiter rune
	header    []string
	colIndex  map[string]int
	line      int
}

// NewCNEFEReader wraps r in a streaming encoding normalizer, detects the CSV
// delimiter (unless overridden with WithDelimiter), parses and validates the
// CNEFE header row, and prepares the reader for row-by-row streaming via Next.
func NewCNEFEReader(r io.Reader, opts ...CSVOption) (*CNEFEReader, error) {
	if r == nil {
		return nil, ErrEmptyCSV
	}
	var cfg csvConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	br := bufio.NewReaderSize(newLineDecoderReader(r, cfg.encoding), 64*1024)

	delim := cfg.delimiter
	if delim == 0 {
		peeked, err := br.Peek(4096)
		if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
			return nil, fmt.Errorf("cep: peek CNEFE CSV header: %w", err)
		}
		if len(peeked) == 0 {
			return nil, ErrEmptyCSV
		}
		delim = detectDelimiter(peeked)
	}

	lazy := true
	if cfg.lazyQuotes != nil {
		lazy = *cfg.lazyQuotes
	}

	cr := csv.NewReader(br)
	cr.Comma = delim
	cr.LazyQuotes = lazy
	cr.FieldsPerRecord = -1

	var header []string
	lineNum := 0
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil, ErrEmptyCSV
		}
		if err != nil {
			return nil, fmt.Errorf("cep: read CNEFE CSV header: %w", err)
		}
		lineNum++
		if isBlankRecord(rec) {
			continue
		}
		header = make([]string, len(rec))
		for i, col := range rec {
			col = strings.TrimPrefix(col, "\ufeff")
			header[i] = strings.TrimSpace(col)
		}
		break
	}

	colIndex := make(map[string]int, len(header))
	for i, col := range header {
		norm := normalizeColumnName(col)
		if norm != "" {
			if _, exists := colIndex[norm]; !exists {
				colIndex[norm] = i
			}
		}
	}

	if !hasCNEFEColumns(colIndex) {
		return nil, fmt.Errorf("%w: missing required CNEFE address columns", ErrInvalidCSVHeader)
	}

	return &CNEFEReader{
		reader:    cr,
		delimiter: delim,
		header:    header,
		colIndex:  colIndex,
		line:      lineNum,
	}, nil
}

// Header returns a copy of the parsed CSV header column names.
func (r *CNEFEReader) Header() []string {
	out := make([]string, len(r.header))
	copy(out, r.header)
	return out
}

// Delimiter returns the active CSV delimiter rune.
func (r *CNEFEReader) Delimiter() rune {
	return r.delimiter
}

// Line returns the 1-based line number of the most recently read CSV record.
func (r *CNEFEReader) Line() int {
	return r.line
}

// Next reads and parses the next non-blank CNEFE address record.
// It returns io.EOF when the stream ends.
func (r *CNEFEReader) Next() (Address, error) {
	for {
		rec, err := r.reader.Read()
		if err != nil {
			if err == io.EOF {
				return Address{}, io.EOF
			}
			return Address{}, fmt.Errorf("cep: read CNEFE CSV line %d: %w", r.line+1, err)
		}
		r.line++
		if isBlankRecord(rec) {
			continue
		}
		return r.parseRecord(rec)
	}
}

// StreamCNEFE streams CNEFE/IBGE CSV records from r and invokes fn for each
// parsed Address until EOF, context cancellation, or a non-nil error from fn.
func StreamCNEFE(ctx context.Context, r io.Reader, fn func(Address) error, opts ...CSVOption) error {
	if fn == nil {
		return ErrNilCallback
	}
	if ctx == nil {
		ctx = context.Background()
	}

	reader, err := NewCNEFEReader(r, opts...)
	if err != nil {
		return err
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		addr, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := fn(addr); err != nil {
			return err
		}
	}
}

func (r *CNEFEReader) parseRecord(rec []string) (Address, error) {
	ibgeCode := r.field(rec, "COD_MUNICIPIO", "CD_MUN", "CO_MUNICIPIO", "CODIGO_IBGE", "COD_MUN", "IBGE")
	codUF := r.field(rec, "COD_UF", "CD_UF", "CO_UF")
	if len(ibgeCode) == 5 && len(codUF) == 2 && allDigits(ibgeCode) && allDigits(codUF) {
		ibgeCode = codUF + ibgeCode
	}

	rawCEP := r.field(rec, "CEP", "COD_CEP", "CO_CEP", "NR_CEP")
	cepNorm := ""
	if rawCEP != "" {
		if n, err := Normalize(rawCEP); err == nil {
			cepNorm = n
		}
	}

	logradouro := r.field(rec, "LOGRADOURO", "DSC_LOGRADOURO", "NOM_LOGRADOURO", "NM_LOGRADOURO", "ENDERECO")
	if logradouro == "" {
		tipo := r.field(rec, "NOM_TIPO_SEGLOGR", "TIPO_LOGRADOURO", "TP_LOGRADOURO")
		titulo := r.field(rec, "NOM_TITULO_SEGLOGR", "TITULO_LOGRADOURO")
		nome := r.field(rec, "NOM_SEGLOGR", "NOME_LOGRADOURO")
		logradouro = joinNonEmpty(" ", tipo, titulo, nome)
	}

	numero := r.field(rec, "NUM_ENDERECO", "NUMERO", "NR_ENDERECO")
	complemento := r.field(rec, "COMPLEMENTO", "DSC_COMPLEMENTO")
	bairro := r.field(rec, "BAIRRO", "DSC_LOCALIDADE", "NM_BAIRRO", "DSC_BAIRRO", "LOCALIDADE")
	cidade := r.field(rec, "MUNICIPIO", "NOM_MUNICIPIO", "NM_MUN", "CIDADE")
	uf := strings.ToUpper(r.field(rec, "UF", "SIGLA_UF"))
	if uf == "" {
		if len(codUF) == 2 {
			uf = ibgeCodeToUF[codUF]
		} else if len(ibgeCode) >= 2 {
			uf = ibgeCodeToUF[ibgeCode[:2]]
		}
	}
	setor := r.field(rec, "COD_SETOR", "CD_SETOR", "SETOR_CENSITARIO")

	lat, err := parseOptionalCoord(r.field(rec, "LATITUDE", "LAT", "NU_LATITUDE", "COORD_Y"))
	if err != nil {
		return Address{}, fmt.Errorf("cep: CNEFE CSV line %d latitude: %w", r.line, err)
	}
	lon, err := parseOptionalCoord(r.field(rec, "LONGITUDE", "LON", "LNG", "LONG", "NU_LONGITUDE", "COORD_X"))
	if err != nil {
		return Address{}, fmt.Errorf("cep: CNEFE CSV line %d longitude: %w", r.line, err)
	}

	return Address{
		CEP:             cepNorm,
		Logradouro:      logradouro,
		Complemento:     complemento,
		Numero:          numero,
		Bairro:          bairro,
		Cidade:          cidade,
		UF:              uf,
		IBGE:            ibgeCode,
		SetorCensitario: setor,
		Latitude:        lat,
		Longitude:       lon,
		Provider:        ProviderCNEFE,
	}, nil
}

func (r *CNEFEReader) field(rec []string, aliases ...string) string {
	for _, alias := range aliases {
		idx, ok := r.colIndex[alias]
		if !ok || idx >= len(rec) {
			continue
		}
		if val := collapseSpaces(rec[idx]); val != "" {
			return val
		}
	}
	return ""
}

func hasCNEFEColumns(colIndex map[string]int) bool {
	recognized := []string{
		"CEP", "COD_CEP", "CO_CEP", "NR_CEP",
		"COD_MUNICIPIO", "CD_MUN", "CO_MUNICIPIO", "CODIGO_IBGE", "COD_MUN", "IBGE",
		"LOGRADOURO", "DSC_LOGRADOURO", "NOM_LOGRADOURO", "NM_LOGRADOURO", "ENDERECO",
		"NOM_SEGLOGR", "NOM_TIPO_SEGLOGR",
	}
	for _, name := range recognized {
		if _, ok := colIndex[name]; ok {
			return true
		}
	}
	return false
}

func parseOptionalCoord(raw string) (*float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	s = strings.ReplaceAll(s, ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid coordinate %q: %w", raw, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("non-finite coordinate %q", raw)
	}
	return &v, nil
}

func joinNonEmpty(sep string, parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, sep)
}

func collapseSpaces(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return strings.Join(fields, " ")
}

func allDigits(s string) bool {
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

func isBlankRecord(rec []string) bool {
	for _, col := range rec {
		if strings.TrimSpace(strings.TrimPrefix(col, "\ufeff")) != "" {
			return false
		}
	}
	return true
}

func normalizeColumnName(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	lastUnderscore := false
	for _, r := range strings.ToUpper(s) {
		r = stripAccent(r)
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if r == '_' || r == '-' || unicode.IsSpace(r) {
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	return strings.Trim(b.String(), "_")
}

func stripAccent(r rune) rune {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä':
		return 'A'
	case 'É', 'È', 'Ê', 'Ë':
		return 'E'
	case 'Í', 'Ì', 'Î', 'Ï':
		return 'I'
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
		return 'O'
	case 'Ú', 'Ù', 'Û', 'Ü':
		return 'U'
	case 'Ç':
		return 'C'
	case 'Ñ':
		return 'N'
	default:
		return r
	}
}

func detectDelimiter(sample []byte) rune {
	line := sample
	if idx := bytes.IndexByte(sample, '\n'); idx >= 0 {
		line = sample[:idx]
	}
	var semicolons, commas, tabs int
	inQuotes := false
	for _, b := range line {
		switch b {
		case '"':
			inQuotes = !inQuotes
		case ';':
			if !inQuotes {
				semicolons++
			}
		case ',':
			if !inQuotes {
				commas++
			}
		case '\t':
			if !inQuotes {
				tabs++
			}
		}
	}
	switch {
	case semicolons >= commas && semicolons >= tabs && semicolons > 0:
		return ';'
	case tabs > commas && tabs > semicolons:
		return '\t'
	case commas > 0:
		return ','
	default:
		return ';'
	}
}

var ibgeCodeToUF = map[string]string{
	"11": "RO", "12": "AC", "13": "AM", "14": "RR", "15": "PA", "16": "AP", "17": "TO",
	"21": "MA", "22": "PI", "23": "CE", "24": "RN", "25": "PB", "26": "PE", "27": "AL", "28": "SE", "29": "BA",
	"31": "MG", "32": "ES", "33": "RJ", "35": "SP",
	"41": "PR", "42": "SC", "43": "RS",
	"50": "MS", "51": "MT", "52": "GO", "53": "DF",
}

var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

type lineDecoderReader struct {
	br       *bufio.Reader
	encoding CSVEncoding
	buf      []byte
	pos      int
	first    bool
	eofErr   error
}

func newLineDecoderReader(r io.Reader, enc CSVEncoding) *lineDecoderReader {
	return &lineDecoderReader{
		br:       bufio.NewReaderSize(r, 32*1024),
		encoding: enc,
		first:    true,
	}
}

func (l *lineDecoderReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if l.pos < len(l.buf) {
			n := copy(p, l.buf[l.pos:])
			l.pos += n
			return n, nil
		}
		if l.eofErr != nil {
			return 0, l.eofErr
		}
		line, err := l.br.ReadBytes('\n')
		if len(line) > 0 {
			if l.first {
				l.first = false
				line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
			}
			l.buf = l.normalizeLine(line)
			l.pos = 0
		}
		if err != nil {
			l.eofErr = err
			if len(line) == 0 {
				return 0, err
			}
		}
	}
}

func (l *lineDecoderReader) normalizeLine(line []byte) []byte {
	hasNul := bytes.IndexByte(line, 0) >= 0
	if l.encoding != EncodingWindows1252 && utf8.Valid(line) && !hasNul {
		return line
	}
	if l.encoding == EncodingUTF8 {
		var out bytes.Buffer
		out.Grow(len(line))
		for _, b := range line {
			if b != 0 {
				out.WriteByte(b)
			}
		}
		return out.Bytes()
	}

	var out bytes.Buffer
	out.Grow(len(line) + 16)
	if utf8.Valid(line) && l.encoding == EncodingAuto {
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
