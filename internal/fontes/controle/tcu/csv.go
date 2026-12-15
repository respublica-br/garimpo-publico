package tcu

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// win1252Extras maps Windows-1252 bytes 0x80..0x9F to Unicode runes.
var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// utf8NormalizeReader reads lines from r, keeping valid UTF-8 lines as-is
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

type csvRowReader struct {
	cr    *csv.Reader
	index map[string]int
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	nr := newUTF8NormalizeReader(r)
	br := bufio.NewReaderSize(nr, 32*1024)

	headerLine, err := readNonEmptyLine(br)
	if err == io.EOF && len(headerLine) == 0 {
		return &csvRowReader{index: map[string]int{}}, nil
	}
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("tcu: read CSV header: %w", err)
	}

	sep := detectDelimiter(headerLine)
	combined := io.MultiReader(bytes.NewReader(headerLine), br)
	cr := csv.NewReader(combined)
	cr.Comma = sep
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	rec, err := cr.Read()
	if err == io.EOF {
		return &csvRowReader{cr: cr, index: map[string]int{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tcu: parse CSV header: %w", err)
	}

	index := make(map[string]int, len(rec))
	for i, col := range rec {
		norm := normalizeColumnKey(col)
		if norm != "" {
			if _, exists := index[norm]; !exists {
				index[norm] = i
			}
		}
	}

	return &csvRowReader{
		cr:    cr,
		index: index,
	}, nil
}

func (r *csvRowReader) next() (csvRow, bool, error) {
	if r.cr == nil {
		return csvRow{}, false, nil
	}
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return csvRow{}, false, nil
		}
		if err != nil {
			return csvRow{}, false, fmt.Errorf("tcu: read CSV row: %w", err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		return csvRow{fields: rec, index: r.index}, true, nil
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
	candidates := []rune{'|', ';', ','}
	counts := make(map[rune]int, len(candidates))
	inQuotes := false
	for _, b := range header {
		switch b {
		case '"':
			inQuotes = !inQuotes
		case '|', ';', ',':
			if !inQuotes {
				counts[rune(b)]++
			}
		}
	}
	best := '|'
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

func parseOptionalInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return v
}

func parseBoolPT(s string) bool {
	norm := normalizeColumnKey(s)
	switch norm {
	case "SIM", "S", "TRUE", "1", "VIGENTE", "ATIVO", "ATIVA":
		return true
	default:
		return false
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func normalizeDocument(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func matchesDocumentFilter(filter, value string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	if strings.EqualFold(f, strings.TrimSpace(value)) {
		return true
	}
	nf := normalizeDocument(f)
	nv := normalizeDocument(value)
	return nf != "" && nf == nv
}

func matchesTextFilter(filter, value string) bool {
	f := normalizeColumnKey(filter)
	if f == "" {
		return true
	}
	return strings.Contains(normalizeColumnKey(value), f)
}

func matchesExactUpperFilter(filter, value string) bool {
	f := strings.ToUpper(strings.TrimSpace(filter))
	if f == "" {
		return true
	}
	return strings.ToUpper(strings.TrimSpace(value)) == f
}

func streamCSVOrZIP(body []byte, fn func(r io.Reader) error) error {
	if len(body) >= 4 && bytes.Equal(body[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return fmt.Errorf("%w: invalid zip archive: %v", ErrUnsupportedFormat, err)
		}
		var csvFiles []*zip.File
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			lower := strings.ToLower(f.Name)
			if strings.HasSuffix(lower, ".csv") || strings.HasSuffix(lower, ".txt") {
				csvFiles = append(csvFiles, f)
			}
		}
		if len(csvFiles) == 0 {
			return fmt.Errorf("%w: zip archive has no CSV entries", ErrUnsupportedFormat)
		}
		sort.Slice(csvFiles, func(i, j int) bool {
			return csvFiles[i].Name < csvFiles[j].Name
		})
		for _, f := range csvFiles {
			rc, err := f.Open()
			if err != nil {
				return fmt.Errorf("tcu: open zip entry %q: %w", f.Name, err)
			}
			callErr := fn(rc)
			closeErr := rc.Close()
			if callErr != nil {
				return callErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
		return nil
	}
	return fn(bytes.NewReader(body))
}
