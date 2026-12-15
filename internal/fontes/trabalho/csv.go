package trabalho

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

var (
	isoDatePattern = regexp.MustCompile(`\b(20\d{2}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?Z?)?)\b`)
	brDatePattern  = regexp.MustCompile(`\b(\d{2})/(\d{2})/(20\d{2})\b`)
)

type utf8NormalizeReader struct {
	br     *bufio.Reader
	buf    []byte
	pos    int
	first  bool
	eofErr error
}

func newUTF8NormalizeReader(r io.Reader) *utf8NormalizeReader {
	if br, ok := r.(*bufio.Reader); ok {
		return &utf8NormalizeReader{
			br:    br,
			first: true,
		}
	}
	return &utf8NormalizeReader{
		br:    bufio.NewReaderSize(r, 64*1024),
		first: true,
	}
}

func (u *utf8NormalizeReader) ReadLine() (string, error) {
	line, err := u.br.ReadBytes('\n')
	if len(line) > 0 {
		if u.first {
			u.first = false
			line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
		}
		line = normalizeLineUTF8(line)
	}
	return string(line), err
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

func (r csvRow) hasAny(aliases ...string) bool {
	for _, alias := range aliases {
		key := normalizeColumnKey(alias)
		if _, ok := r.index[key]; ok {
			return true
		}
	}
	return false
}

type csvRowReader struct {
	reader       *csv.Reader
	index        map[string]int
	snapshotDate string
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	norm := newUTF8NormalizeReader(r)
	var headerLine string
	var snapshotDate string

	for {
		line, err := norm.ReadLine()
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			if strings.HasPrefix(trimmed, "#") {
				if snap := extractSnapshotDate(trimmed); snap != "" && snapshotDate == "" {
					snapshotDate = snap
				}
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, fmt.Errorf("%w: empty CSV header", ErrUnsupportedFormat)
					}
					return nil, fmt.Errorf("trabalho: read CSV header: %w", err)
				}
				continue
			}

			delim := detectDelimiter(trimmed)
			if delim == 0 {
				if snap := extractSnapshotDate(trimmed); snap != "" && snapshotDate == "" {
					snapshotDate = snap
				}
				if err != nil {
					if errors.Is(err, io.EOF) {
						return nil, fmt.Errorf("%w: header delimiter not detected", ErrUnsupportedFormat)
					}
					return nil, fmt.Errorf("trabalho: read CSV header: %w", err)
				}
				continue
			}

			headerLine = line
			break
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("%w: empty CSV stream", ErrUnsupportedFormat)
			}
			return nil, fmt.Errorf("trabalho: read CSV header: %w", err)
		}
	}

	delim := detectDelimiter(headerLine)
	if delim == 0 {
		delim = ';'
	}

	hdrReader := csv.NewReader(strings.NewReader(headerLine))
	hdrReader.Comma = delim
	hdrReader.LazyQuotes = true
	hdrReader.TrimLeadingSpace = true
	headers, err := hdrReader.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: invalid CSV header: %v", ErrUnsupportedFormat, err)
	}

	index := make(map[string]int, len(headers))
	for i, h := range headers {
		key := normalizeColumnKey(h)
		if key == "" {
			continue
		}
		if _, exists := index[key]; !exists {
			index[key] = i
		}
	}
	if len(index) == 0 {
		return nil, fmt.Errorf("%w: CSV header has no columns", ErrUnsupportedFormat)
	}

	cr := csv.NewReader(norm)
	cr.Comma = delim
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.TrimLeadingSpace = true
	cr.ReuseRecord = true

	return &csvRowReader{
		reader:       cr,
		index:        index,
		snapshotDate: snapshotDate,
	}, nil
}

func (c *csvRowReader) next() (csvRow, bool, error) {
	for {
		fields, err := c.reader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return csvRow{}, false, nil
			}
			return csvRow{}, false, fmt.Errorf("%w: malformed CSV row: %v", ErrUnsupportedFormat, err)
		}
		if isEmptyRow(fields) {
			continue
		}
		if len(fields) == 1 && strings.HasPrefix(strings.TrimSpace(fields[0]), "#") {
			continue
		}
		return csvRow{fields: fields, index: c.index}, true, nil
	}
}

func isEmptyRow(fields []string) bool {
	for _, f := range fields {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func detectDelimiter(line string) rune {
	candidates := []rune{';', '|', '\t', ','}
	counts := make(map[rune]int, len(candidates))
	inQuotes := false
	for _, ch := range line {
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		for _, cand := range candidates {
			if ch == cand {
				counts[cand]++
			}
		}
	}
	best := rune(0)
	bestCount := 0
	for _, cand := range candidates {
		if counts[cand] > bestCount {
			best = cand
			bestCount = counts[cand]
		}
	}
	return best
}

func normalizeColumnKey(raw string) string {
	trimmed := strings.TrimSpace(strings.TrimPrefix(raw, "\xef\xbb\xbf"))
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	lastUnderscore := false
	for _, r := range trimmed {
		r = foldAccent(unicode.ToUpper(r))
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func foldAccent(r rune) rune {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä', 'á', 'à', 'â', 'ã', 'ä':
		if unicode.IsLower(r) {
			return 'a'
		}
		return 'A'
	case 'É', 'È', 'Ê', 'Ë', 'é', 'è', 'ê', 'ë':
		if unicode.IsLower(r) {
			return 'e'
		}
		return 'E'
	case 'Í', 'Ì', 'Î', 'Ï', 'í', 'ì', 'î', 'ï':
		if unicode.IsLower(r) {
			return 'i'
		}
		return 'I'
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö', 'ó', 'ò', 'ô', 'õ', 'ö':
		if unicode.IsLower(r) {
			return 'o'
		}
		return 'O'
	case 'Ú', 'Ù', 'Û', 'Ü', 'ú', 'ù', 'û', 'ü':
		if unicode.IsLower(r) {
			return 'u'
		}
		return 'U'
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

func normalizeSearchText(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	lastSpace := false
	for _, r := range trimmed {
		r = foldAccent(unicode.ToUpper(r))
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeCNAECode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.TrimSpace(s) {
		r = unicode.ToUpper(r)
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func extractSnapshotDate(text string) string {
	if m := isoDatePattern.FindStringSubmatch(text); len(m) == 2 {
		return m[1]
	}
	if m := brDatePattern.FindStringSubmatch(text); len(m) == 4 {
		return m[3] + "-" + m[2] + "-" + m[1]
	}
	return ""
}

func parseIntTolerant(raw string) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "-" || strings.EqualFold(trimmed, "NA") || strings.EqualFold(trimmed, "N/A") {
		return 0, false
	}
	sign := 1
	if strings.HasPrefix(trimmed, "-") {
		sign = -1
		trimmed = strings.TrimSpace(trimmed[1:])
	} else if strings.HasPrefix(trimmed, "+") {
		trimmed = strings.TrimSpace(trimmed[1:])
	}
	// Strip Brazilian thousands dots when followed by 3 digits (e.g. "1.234").
	cleaned := strings.ReplaceAll(trimmed, ".", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	if idx := strings.IndexByte(cleaned, ','); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	if cleaned == "" {
		return 0, false
	}
	n, err := strconv.Atoi(cleaned)
	if err != nil {
		return 0, false
	}
	return sign * n, true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type payloadKind int

const (
	payloadCSV payloadKind = iota
	payloadJSON
	payloadZIP
)

func inspectStream(r io.Reader) (payloadKind, *bufio.Reader, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	peek, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return payloadCSV, br, fmt.Errorf("trabalho: read payload header: %w", err)
	}
	if len(peek) == 0 {
		return payloadCSV, br, fmt.Errorf("%w: empty payload", ErrUnsupportedFormat)
	}
	if len(peek) >= 4 && bytes.Equal(peek[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		return payloadZIP, br, nil
	}
	if bytes.HasPrefix(peek, []byte("%PDF-")) {
		return payloadCSV, br, fmt.Errorf("%w: raw PDF payload requires prior tabular extraction", ErrUnsupportedFormat)
	}
	if looksLikeHTML(peek) {
		return payloadCSV, br, fmt.Errorf("%w: HTML payload received", ErrUnexpectedHTML)
	}
	trimmed := bytes.TrimPrefix(peek, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return payloadJSON, br, nil
	}
	return payloadCSV, br, nil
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

func streamZIPReaderAt(r io.ReaderAt, size int64, handleCSV func(io.Reader) error) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: invalid ZIP archive: %v", ErrUnsupportedFormat, err)
	}

	var entries []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(filepath.Base(f.Name))
		if strings.HasPrefix(base, ".") || strings.Contains(base, "leia_me") || strings.Contains(base, "readme") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext == ".csv" || ext == ".txt" || ext == ".tsv" {
			entries = append(entries, f)
		}
	}
	if len(entries) == 0 {
		return fmt.Errorf("%w: ZIP archive contains no CSV/TXT/TSV files", ErrUnsupportedFormat)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	for _, f := range entries {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("trabalho: open ZIP entry %q: %w", f.Name, err)
		}
		err = handleCSV(rc)
		closeErr := rc.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("trabalho: close ZIP entry %q: %w", f.Name, closeErr)
		}
	}
	return nil
}

func isJSONArrayKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "data", "registros", "items", "resultados", "series", "empregadores", "rows":
		return true
	default:
		return false
	}
}

func isJSONSnapshotKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "snapshotat", "snapshot_at", "snapshot", "dataatualizacao", "data_atualizacao", "atualizadoem", "atualizado_em":
		return true
	default:
		return false
	}
}

func streamJSONRecords[T any](r io.Reader, applyEnvelope func(*T, string), fn func(T) error) error {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("%w: invalid JSON stream: %v", ErrUnsupportedFormat, err)
	}

	delim, ok := tok.(json.Delim)
	if !ok {
		return fmt.Errorf("%w: expected JSON array or object", ErrUnsupportedFormat)
	}

	switch delim {
	case '[':
		for dec.More() {
			var item T
			if err := dec.Decode(&item); err != nil {
				return fmt.Errorf("%w: decode JSON item: %v", ErrUnsupportedFormat, err)
			}
			applyEnvelope(&item, "")
			if err := fn(item); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return fmt.Errorf("%w: expected closing JSON array: %v", ErrUnsupportedFormat, err)
		}
		return nil

	case '{':
		var snapshot string
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return fmt.Errorf("%w: read JSON key: %v", ErrUnsupportedFormat, err)
			}
			key, ok := keyTok.(string)
			if !ok {
				return fmt.Errorf("%w: expected JSON object key", ErrUnsupportedFormat)
			}
			if isJSONSnapshotKey(key) {
				var val string
				if err := dec.Decode(&val); err != nil {
					return fmt.Errorf("%w: decode JSON snapshot field: %v", ErrUnsupportedFormat, err)
				}
				if strings.TrimSpace(val) != "" {
					snapshot = strings.TrimSpace(val)
				}
				continue
			}
			if isJSONArrayKey(key) {
				arrTok, err := dec.Token()
				if err != nil {
					return fmt.Errorf("%w: read JSON array token: %v", ErrUnsupportedFormat, err)
				}
				if d, ok := arrTok.(json.Delim); !ok || d != '[' {
					return fmt.Errorf("%w: expected JSON array for key %q", ErrUnsupportedFormat, key)
				}
				for dec.More() {
					var item T
					if err := dec.Decode(&item); err != nil {
						return fmt.Errorf("%w: decode JSON item: %v", ErrUnsupportedFormat, err)
					}
					applyEnvelope(&item, snapshot)
					if err := fn(item); err != nil {
						return err
					}
				}
				if _, err := dec.Token(); err != nil {
					return fmt.Errorf("%w: expected closing JSON array for key %q: %v", ErrUnsupportedFormat, key, err)
				}
				continue
			}
			var discard json.RawMessage
			if err := dec.Decode(&discard); err != nil {
				return fmt.Errorf("%w: skip JSON field %q: %v", ErrUnsupportedFormat, key, err)
			}
		}
		if _, err := dec.Token(); err != nil {
			return fmt.Errorf("%w: expected closing JSON object: %v", ErrUnsupportedFormat, err)
		}
		return nil

	default:
		return fmt.Errorf("%w: unexpected JSON delimiter %v", ErrUnsupportedFormat, delim)
	}
}
