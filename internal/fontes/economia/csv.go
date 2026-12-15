package economia

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// CSVEncoding controls character encoding detection when streaming CSV inputs.
type CSVEncoding int

const (
	// EncodingAuto strips a UTF-8 BOM if present and transparently falls back
	// to Windows-1252 / Latin-1 if any non-UTF-8 byte sequence is encountered.
	EncodingAuto CSVEncoding = iota
	// EncodingUTF8 forces UTF-8 decoding (still stripping a leading UTF-8 BOM).
	EncodingUTF8
	// EncodingWindows1252 forces Windows-1252 / Latin-1 decoding to UTF-8.
	EncodingWindows1252
)

// CSVOption configures NewCSVReader and StreamCSV.
type CSVOption func(*csvConfig)

type csvConfig struct {
	delimiter  rune
	encoding   CSVEncoding
	lazyQuotes *bool
}

// WithDelimiter forces a specific CSV field delimiter instead of auto-detecting
// between ';' and ','.
func WithDelimiter(comma rune) CSVOption {
	return func(c *csvConfig) {
		if comma != 0 {
			c.delimiter = comma
		}
	}
}

// WithEncoding sets the character encoding mode for streaming CSV inputs.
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

// CSVReader is a streaming CSV reader supporting UTF-8 (with or without BOM),
// Windows-1252 / Latin-1 decoding, automatic ';' vs ',' delimiter detection,
// and case/accent-insensitive column lookup.
type CSVReader struct {
	reader    *csv.Reader
	delimiter rune
	header    []string
	colIndex  map[string]int
	line      int
}

// NewCSVReader wraps r in a streaming encoding normalizer, detects the delimiter
// (unless configured via WithDelimiter), reads the header row, and prepares the
// reader for row-by-row streaming via Next.
func NewCSVReader(r io.Reader, opts ...CSVOption) (*CSVReader, error) {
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
			return nil, fmt.Errorf("economia: peek CSV header: %w", err)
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
			return nil, fmt.Errorf("economia: read CSV header: %w", err)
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

	return &CSVReader{
		reader:    cr,
		delimiter: delim,
		header:    header,
		colIndex:  colIndex,
		line:      lineNum,
	}, nil
}

// Delimiter returns the active CSV field delimiter rune.
func (r *CSVReader) Delimiter() rune {
	return r.delimiter
}

// Header returns a copy of the CSV header column names.
func (r *CSVReader) Header() []string {
	out := make([]string, len(r.header))
	copy(out, r.header)
	return out
}

// HasColumn reports whether any of cols is present in the CSV header
// (matching case-insensitively and ignoring accents).
func (r *CSVReader) HasColumn(cols ...string) bool {
	for _, col := range cols {
		if _, ok := r.colIndex[normalizeColumnName(col)]; ok {
			return true
		}
	}
	return false
}

// Next reads and returns the next non-blank CSV row. It returns io.EOF when
// all rows have been consumed.
func (r *CSVReader) Next() (CSVRow, error) {
	for {
		rec, err := r.reader.Read()
		if err != nil {
			if err == io.EOF {
				return CSVRow{}, io.EOF
			}
			return CSVRow{}, fmt.Errorf("economia: read CSV line %d: %w", r.line+1, err)
		}
		r.line++
		if isBlankRecord(rec) {
			continue
		}
		return CSVRow{
			fields:   rec,
			colIndex: r.colIndex,
			line:     r.line,
		}, nil
	}
}

// StreamCSV streams every row of r to fn without buffering the entire CSV in
// memory, respecting ctx cancellation.
func StreamCSV(ctx context.Context, r io.Reader, fn func(CSVRow) error, opts ...CSVOption) error {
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

// FetchCSV downloads rawURL via the auditable *coleta.Client, streams its CSV
// rows to fn, and returns the coleta.Manifest provenance record.
func (c *Client) FetchCSV(ctx context.Context, rawURL string, cacheDays int, fn func(CSVRow) error, opts ...CSVOption) (coleta.Manifest, error) {
	if err := c.ensureReady(); err != nil {
		return coleta.Manifest{}, err
	}
	if strings.TrimSpace(rawURL) == "" {
		return coleta.Manifest{}, fmt.Errorf("%w: URL must not be empty", ErrInvalidParams)
	}
	resp, err := c.httpClient.Get(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays})
	if err != nil {
		return coleta.Manifest{}, err
	}
	if err := StreamCSV(ctx, bytes.NewReader(resp.Body), fn, opts...); err != nil {
		return resp.Manifest, err
	}
	return resp.Manifest, nil
}

// CSVRow represents a single streamed CSV data row with normalized column accessors.
type CSVRow struct {
	fields   []string
	colIndex map[string]int
	line     int
}

// Line returns the 1-based physical record index of this row in the CSV stream.
func (r CSVRow) Line() int {
	return r.line
}

// Fields returns a copy of the raw slice of fields in this row.
func (r CSVRow) Fields() []string {
	out := make([]string, len(r.fields))
	copy(out, r.fields)
	return out
}

// Has reports whether col exists in the header.
func (r CSVRow) Has(col string) bool {
	_, ok := r.colIndex[normalizeColumnName(col)]
	return ok
}

// Get returns the trimmed value of col, or "" if the column is missing.
func (r CSVRow) Get(col string) string {
	idx, ok := r.colIndex[normalizeColumnName(col)]
	if !ok || idx < 0 || idx >= len(r.fields) {
		return ""
	}
	return strings.TrimSpace(r.fields[idx])
}

// GetAny returns the first non-empty trimmed value among the candidate column
// names in order.
func (r CSVRow) GetAny(cols ...string) string {
	for _, col := range cols {
		if idx, ok := r.colIndex[normalizeColumnName(col)]; ok && idx >= 0 && idx < len(r.fields) {
			if v := strings.TrimSpace(r.fields[idx]); v != "" {
				return v
			}
		}
	}
	return ""
}

// GetFloat parses the first non-empty matching column as a float64, supporting
// both Brazilian ("1.234,56") and international ("1,234.56" / "1234.56") decimals.
func (r CSVRow) GetFloat(cols ...string) (float64, bool, error) {
	raw := r.GetAny(cols...)
	if raw == "" {
		return 0, false, nil
	}
	return parseFlexibleFloat(raw)
}

// GetInt64 parses the first non-empty matching column as an int64.
func (r CSVRow) GetInt64(cols ...string) (int64, bool, error) {
	raw := r.GetAny(cols...)
	if isSentinelValue(raw) {
		return 0, false, nil
	}
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), ".", "")
	cleaned = strings.ReplaceAll(cleaned, ",", "")
	v, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("%w: invalid int64 %q: %v", ErrInvalidRecord, raw, err)
	}
	return v, true, nil
}

// GetDate parses the first non-empty matching column into a UTC date.
func (r CSVRow) GetDate(cols ...string) (time.Time, bool, error) {
	raw := r.GetAny(cols...)
	if isSentinelValue(raw) {
		return time.Time{}, false, nil
	}
	t, err := parseFlexibleDate(raw)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}
	return t, true, nil
}

func isBlankRecord(rec []string) bool {
	if len(rec) == 0 {
		return true
	}
	for _, f := range rec {
		if strings.TrimSpace(strings.TrimPrefix(f, "\ufeff")) != "" {
			return false
		}
	}
	return true
}

func detectDelimiter(sample []byte) rune {
	// Inspect the first non-empty line without entering quoted fields.
	lines := bytes.Split(sample, []byte{'\n'})
	for _, line := range lines {
		trimmed := bytes.TrimSpace(bytes.TrimPrefix(line, utf8BOM))
		if len(trimmed) == 0 {
			continue
		}
		var semis, commas int
		inQuotes := false
		for _, b := range trimmed {
			switch b {
			case '"':
				inQuotes = !inQuotes
			case ';':
				if !inQuotes {
					semis++
				}
			case ',':
				if !inQuotes {
					commas++
				}
			}
		}
		if semis > 0 && semis >= commas {
			return ';'
		}
		if commas > 0 {
			return ','
		}
		break
	}
	return ';'
}

func normalizeColumnName(name string) string {
	s := strings.TrimSpace(strings.TrimPrefix(name, "\ufeff"))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := false
	for _, r := range strings.ToLower(s) {
		r = foldLatinAccent(r)
		if unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		lastSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func foldLatinAccent(r rune) rune {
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
	case 'ý', 'ÿ':
		return 'y'
	default:
		return r
	}
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

type lineDecoderReader struct {
	br      *bufio.Reader
	mode    CSVEncoding
	started bool
	pending []byte
	eof     bool
}

func newLineDecoderReader(r io.Reader, mode CSVEncoding) *lineDecoderReader {
	return &lineDecoderReader{
		br:   bufio.NewReaderSize(r, 64*1024),
		mode: mode,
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
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if errors.Is(err, io.EOF) {
			l.eof = true
		}
		if len(line) == 0 && l.eof {
			return 0, io.EOF
		}

		if !l.started {
			l.started = true
			if bytes.HasPrefix(line, utf8BOM) {
				line = bytes.TrimPrefix(line, utf8BOM)
				if l.mode == EncodingAuto {
					l.mode = EncodingUTF8
				}
			}
		}

		if l.mode == EncodingAuto && !utf8.Valid(line) {
			l.mode = EncodingWindows1252
		}
		if l.mode == EncodingWindows1252 && len(line) > 0 {
			line = decodeWindows1252(line)
		}
		l.pending = line
	}

	n := copy(p, l.pending)
	l.pending = l.pending[n:]
	return n, nil
}

// win1252Table maps bytes 0x80..0x9F to their Unicode code points.
var win1252Table = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

func decodeWindows1252(src []byte) []byte {
	var buf bytes.Buffer
	buf.Grow(len(src) + len(src)/8)
	for _, b := range src {
		switch {
		case b < 0x80:
			buf.WriteByte(b)
		case b < 0xA0:
			buf.WriteRune(win1252Table[b-0x80])
		default:
			buf.WriteRune(rune(b))
		}
	}
	return buf.Bytes()
}
