package precosreferencia

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	// ErrEmptyCSV indicates an input stream contained no CSV header or records.
	ErrEmptyCSV = errors.New("precosreferencia: empty CSV input")

	// ErrHeaderNotFound indicates no line matched the configured header predicate.
	ErrHeaderNotFound = errors.New("precosreferencia: CSV header not found")
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

type streamEncoding int

const (
	encodingAuto streamEncoding = iota
	encodingUTF8
	encodingWin1252
)

// lineDecoderReader streams an underlying io.Reader, stripping a leading UTF-8
// BOM and transparently converting Latin-1 / Windows-1252 lines to UTF-8 if any
// non-UTF-8 byte sequence is encountered.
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

		if l.mode == encodingAuto && !utf8.Valid(line) {
			l.mode = encodingWin1252
		}
		if l.mode == encodingWin1252 && len(line) > 0 {
			decoded, decErr := charmap.Windows1252.NewDecoder().Bytes(line)
			if decErr == nil {
				line = decoded
			}
		}
		l.pending = line
	}

	n := copy(p, l.pending)
	l.pending = l.pending[n:]
	return n, nil
}

// CSVOption configures NewCSVReader.
type CSVOption func(*csvOptions)

type csvOptions struct {
	delimiter       rune
	headerMatcher   func(rawLine string, fields []string) bool
	preambleHandler func(rawLine string)
}

// WithDelimiter forces a specific CSV field delimiter instead of auto-detecting
// between ';' and ','.
func WithDelimiter(comma rune) CSVOption {
	return func(o *csvOptions) {
		o.delimiter = comma
	}
}

// WithHeaderMatcher scans lines until fn returns true for the header row.
// Leading metadata/title lines before the matching header are skipped (and
// optionally passed to WithPreambleHandler).
func WithHeaderMatcher(fn func(rawLine string, fields []string) bool) CSVOption {
	return func(o *csvOptions) {
		o.headerMatcher = fn
	}
}

// WithPreambleHandler receives each skipped non-empty line before the header
// when WithHeaderMatcher skips preamble lines.
func WithPreambleHandler(fn func(rawLine string)) CSVOption {
	return func(o *csvOptions) {
		o.preambleHandler = fn
	}
}

// CSVReader is a streaming CSV reader supporting UTF-8 (with or without BOM) and
// Latin-1/Windows-1252 encodings, automatic ';' or ',' delimiter detection, and
// normalized column lookups.
type CSVReader struct {
	reader    *csv.Reader
	delimiter rune
	header    []string
	normHdr   []string
	headerMap HeaderMap
}

// NewCSVReader wraps r in a streaming UTF-8/Latin-1 normalizer, detects the
// delimiter (';' or ','), locates and parses the header row, and prepares the
// reader for streaming data rows.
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
	sawLine := false

	for {
		line, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, fmt.Errorf("precosreferencia: read CSV header: %w", err)
		}
		trimmed := strings.TrimRight(line, "\r\n")
		trimmed = strings.TrimSpace(trimmed)
		if trimmed != "" {
			sawLine = true
			comma := cfg.delimiter
			if comma == 0 {
				comma = detectDelimiter(trimmed)
			}
			fields, parseErr := parseSingleCSVLine(trimmed, comma)
			if parseErr == nil {
				if cfg.headerMatcher == nil || cfg.headerMatcher(trimmed, fields) {
					normHdr := make([]string, len(fields))
					for i, f := range fields {
						fields[i] = strings.TrimSpace(f)
						normHdr[i] = NormalizeHeader(f)
					}
					cr := csv.NewReader(br)
					cr.Comma = comma
					cr.LazyQuotes = true
					cr.FieldsPerRecord = -1
					return &CSVReader{
						reader:    cr,
						delimiter: comma,
						header:    fields,
						normHdr:   normHdr,
						headerMap: NewHeaderMap(fields),
					}, nil
				}
			}
			if cfg.preambleHandler != nil {
				cfg.preambleHandler(trimmed)
			}
		}

		if err == io.EOF {
			if !sawLine {
				return nil, ErrEmptyCSV
			}
			return nil, ErrHeaderNotFound
		}
	}
}

// Delimiter returns the active CSV delimiter (e.g. ';' or ',').
func (c *CSVReader) Delimiter() rune {
	return c.delimiter
}

// Header returns a copy of the raw trimmed header column names.
func (c *CSVReader) Header() []string {
	cp := make([]string, len(c.header))
	copy(cp, c.header)
	return cp
}

// NormalizedHeader returns a copy of the normalized header column names.
func (c *CSVReader) NormalizedHeader() []string {
	cp := make([]string, len(c.normHdr))
	copy(cp, c.normHdr)
	return cp
}

// HeaderMap returns the normalized column index map for the header row.
func (c *CSVReader) HeaderMap() HeaderMap {
	return c.headerMap
}

// Read reads the next non-empty CSV record. It returns io.EOF when finished.
func (c *CSVReader) Read() ([]string, error) {
	for {
		rec, err := c.reader.Read()
		if err != nil {
			return nil, err
		}
		if isBlankRecord(rec) {
			continue
		}
		return rec, nil
	}
}

func isBlankRecord(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func detectDelimiter(line string) rune {
	var semi, comma int
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			if inQuotes && i+1 < len(line) && line[i+1] == '"' {
				i++
			} else {
				inQuotes = !inQuotes
			}
		case ';':
			if !inQuotes {
				semi++
			}
		case ',':
			if !inQuotes {
				comma++
			}
		}
	}
	if semi >= comma && semi > 0 {
		return ';'
	}
	if comma > 0 {
		return ','
	}
	return ';'
}

func parseSingleCSVLine(line string, comma rune) ([]string, error) {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = comma
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	return r.Read()
}

// HeaderColumn represents a column header and its index in a CSV row.
type HeaderColumn struct {
	Index      int
	Raw        string
	Normalized string
}

// HeaderMap maps normalized header names to column indices and preserves the
// ordered column list for prefix matching.
type HeaderMap struct {
	indices map[string]int
	columns []HeaderColumn
}

// NewHeaderMap builds a HeaderMap from a slice of raw CSV column headers.
func NewHeaderMap(headers []string) HeaderMap {
	hm := HeaderMap{
		indices: make(map[string]int, len(headers)),
		columns: make([]HeaderColumn, len(headers)),
	}
	for i, h := range headers {
		raw := strings.TrimSpace(h)
		normName := NormalizeHeader(raw)
		hm.columns[i] = HeaderColumn{
			Index:      i,
			Raw:        raw,
			Normalized: normName,
		}
		if normName != "" {
			if _, exists := hm.indices[normName]; !exists {
				hm.indices[normName] = i
			}
		}
	}
	return hm
}

// Find returns the first column index matching any normalized alias, or -1.
func (m HeaderMap) Find(aliases ...string) int {
	for _, alias := range aliases {
		normAlias := NormalizeHeader(alias)
		if idx, ok := m.indices[normAlias]; ok {
			return idx
		}
	}
	return -1
}

// Value returns the trimmed cell value for the first matching header alias, or "".
func (m HeaderMap) Value(row []string, aliases ...string) string {
	idx := m.Find(aliases...)
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// ValueAt returns the trimmed cell value at column index idx, or "" if out of range.
func ValueAt(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

// ColumnsWithPrefix returns all columns whose normalized name starts with the
// normalized prefix.
func (m HeaderMap) ColumnsWithPrefix(prefix string) []HeaderColumn {
	normPrefix := NormalizeHeader(prefix)
	var cols []HeaderColumn
	for _, col := range m.columns {
		if strings.HasPrefix(col.Normalized, normPrefix) {
			cols = append(cols, col)
		}
	}
	return cols
}

// Columns returns all header columns in order.
func (m HeaderMap) Columns() []HeaderColumn {
	cp := make([]HeaderColumn, len(m.columns))
	copy(cp, m.columns)
	return cp
}

// NormalizeHeader normalizes a CSV header string by trimming spaces/BOM,
// lowercasing, stripping diacritics, and replacing separators (-, _, /, .) with
// collapsed single spaces.
func NormalizeHeader(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\uFEFF"))
	if s == "" {
		return ""
	}
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	stripped, _, err := transform.String(t, s)
	if err != nil {
		stripped = s
	}
	stripped = strings.ToLower(stripped)

	var b strings.Builder
	b.Grow(len(stripped))
	lastSpace := true
	for _, r := range stripped {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '%' {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// ParseBoolBR parses Brazilian boolean strings such as "Sim", "Não", "S", "N",
// "true", "false", "1", "0".
func ParseBoolBR(s string) (bool, bool) {
	switch NormalizeHeader(s) {
	case "sim", "s", "true", "1", "yes", "y":
		return true, true
	case "nao", "n", "false", "0", "no":
		return false, true
	default:
		return false, false
	}
}

// DigitsOnly returns only ASCII digits from s (useful for CNPJ, CEP, EAN, etc.).
func DigitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
