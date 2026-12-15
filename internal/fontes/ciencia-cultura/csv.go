package cienciacultura

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

var win1252Map = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

type decodingReader struct {
	br        *bufio.Reader
	encoding  Encoding
	firstLine bool
	pending   []byte
	eof       bool
	readErr   error
}

func newDecodingReader(r io.Reader, enc Encoding) *decodingReader {
	return &decodingReader{
		br:        bufio.NewReaderSize(r, 32*1024),
		encoding:  enc,
		firstLine: true,
	}
}

func (d *decodingReader) nextDecodedLine() ([]byte, error) {
	for {
		if d.readErr != nil {
			err := d.readErr
			d.readErr = nil
			return nil, err
		}
		if d.eof {
			return nil, io.EOF
		}

		line, err := d.br.ReadBytes('\n')
		if err == io.EOF {
			d.eof = true
		} else if err != nil {
			if len(line) == 0 {
				return nil, err
			}
			d.readErr = err
		}
		if len(line) == 0 {
			continue
		}

		if d.firstLine {
			d.firstLine = false
			line = bytes.TrimPrefix(line, utf8BOM)
		}
		line = stripNULBytes(line)
		if len(line) == 0 {
			continue
		}

		switch d.encoding {
		case EncodingUTF8:
			return line, nil
		case EncodingLatin1:
			return decodeLatin1Line(line), nil
		default: // EncodingAuto
			if utf8.Valid(line) {
				return line, nil
			}
			return decodeLatin1Line(line), nil
		}
	}
}

func (d *decodingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(d.pending) == 0 {
		line, err := d.nextDecodedLine()
		if err != nil {
			return 0, err
		}
		d.pending = line
	}

	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}

func stripNULBytes(b []byte) []byte {
	if bytes.IndexByte(b, 0) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if c != 0 {
			out = append(out, c)
		}
	}
	return out
}

func decodeLatin1Line(b []byte) []byte {
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		if c == 0 {
			continue
		}
		if c < 0x80 {
			out = append(out, c)
			continue
		}
		r := rune(c)
		if c >= 0x80 && c <= 0x9F {
			r = win1252Map[c-0x80]
		}
		out = utf8.AppendRune(out, r)
	}
	return out
}

// CleanField trims whitespace and normalizes common public-data sentinel placeholders
// (".", "-", "--", "#NULO#", "#NE#", "NA", "N/A", "null", "Sem informação", etc.)
// to the empty string.
func CleanField(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || isSentinel(trimmed) {
		return ""
	}
	return trimmed
}

// CSVRow represents a single parsed CSV record with case- and accent-insensitive
// header-indexed lookup.
type CSVRow struct {
	fields []string
	index  map[string]int
}

// FirstField returns the first non-empty cleaned value among the given column
// names (matched case-insensitively and tolerating Portuguese accents).
func FirstField(row CSVRow, names ...string) string {
	for _, name := range names {
		key := strings.ToUpper(strings.TrimSpace(name))
		idx, ok := row.index[key]
		if !ok {
			idx, ok = row.index[foldHeaderKey(name)]
		}
		if !ok || idx >= len(row.fields) {
			continue
		}
		if cleaned := CleanField(row.fields[idx]); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

type csvRowReader struct {
	cr    *csv.Reader
	index map[string]int
}

func newCSVRowReader(r io.Reader, enc Encoding, delim rune) (*csvRowReader, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: reader must not be nil", ErrInvalidCSV)
	}

	dr := newDecodingReader(r, enc)
	var firstNonBlank []byte
	for {
		line, err := dr.nextDecodedLine()
		if err == io.EOF {
			return &csvRowReader{index: map[string]int{}}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: read header: %v", ErrInvalidCSV, err)
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		firstNonBlank = line
		break
	}

	if delim == 0 {
		delim = detectDelimiter(string(firstNonBlank))
	}

	stream := io.MultiReader(bytes.NewReader(firstNonBlank), dr)
	cr := csv.NewReader(stream)
	cr.Comma = delim
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	var header []string
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return &csvRowReader{cr: cr, index: map[string]int{}}, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: read header: %v", ErrInvalidCSV, err)
		}
		if isBlankRecord(rec) {
			continue
		}
		header = make([]string, len(rec))
		copy(header, rec)
		break
	}

	index := make(map[string]int, len(header)*2)
	for i, col := range header {
		if i == 0 {
			col = strings.TrimPrefix(col, "\ufeff")
		}
		exact := strings.ToUpper(strings.TrimSpace(col))
		if exact != "" {
			if _, exists := index[exact]; !exists {
				index[exact] = i
			}
			folded := foldHeaderKey(col)
			if folded != "" {
				if _, exists := index[folded]; !exists {
					index[folded] = i
				}
			}
		}
	}

	return &csvRowReader{cr: cr, index: index}, nil
}

func (r *csvRowReader) Next() (CSVRow, bool, error) {
	if r.cr == nil {
		return CSVRow{}, false, nil
	}
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return CSVRow{}, false, nil
		}
		if err != nil {
			return CSVRow{}, false, fmt.Errorf("%w: read row: %v", ErrInvalidCSV, err)
		}
		if isBlankRecord(rec) {
			continue
		}
		return CSVRow{fields: rec, index: r.index}, true, nil
	}
}

func detectDelimiter(headerLine string) rune {
	semi := countUnquotedRune(headerLine, ';')
	comma := countUnquotedRune(headerLine, ',')
	if semi == 0 && comma > 0 {
		return ','
	}
	if comma > semi {
		return ','
	}
	return ';'
}

func countUnquotedRune(s string, target rune) int {
	inQuotes := false
	count := 0
	for _, r := range s {
		if r == '"' {
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && r == target {
			count++
		}
	}
	return count
}

func foldHeaderKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToUpper(s) {
		switch r {
		case 'Á', 'À', 'Â', 'Ã', 'Ä':
			b.WriteByte('A')
		case 'É', 'È', 'Ê', 'Ë':
			b.WriteByte('E')
		case 'Í', 'Ì', 'Î', 'Ï':
			b.WriteByte('I')
		case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
			b.WriteByte('O')
		case 'Ú', 'Ù', 'Û', 'Ü':
			b.WriteByte('U')
		case 'Ç':
			b.WriteByte('C')
		case ' ', '-', '/':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isBlankRecord(rec []string) bool {
	if len(rec) == 0 {
		return true
	}
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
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

func normalizeDocument(raw string) string {
	cleaned := CleanField(raw)
	if cleaned == "" {
		return ""
	}
	if strings.ContainsAny(cleaned, "*xX") {
		return cleaned
	}
	digits := digitsOnly(cleaned)
	if len(digits) == 11 || len(digits) == 14 {
		return digits
	}
	return cleaned
}

func parseCPF(raw string) (cpf string, masked bool) {
	cleaned := CleanField(raw)
	if cleaned == "" {
		return "", false
	}
	if strings.ContainsAny(cleaned, "*xX") {
		return cleaned, true
	}
	digits := digitsOnly(cleaned)
	if len(digits) == 11 {
		return digits, false
	}
	return cleaned, true
}

func normalizeCodigoIBGE(raw string) string {
	cleaned := CleanField(raw)
	if cleaned == "" {
		return ""
	}
	digits := digitsOnly(cleaned)
	if digits != "" {
		return digits
	}
	return cleaned
}

func parseOptionalInt(raw string) int {
	cleaned := CleanField(raw)
	if cleaned == "" {
		return 0
	}
	if dot := strings.IndexByte(cleaned, '.'); dot > 0 {
		frac := cleaned[dot+1:]
		allZero := frac != ""
		for i := 0; i < len(frac); i++ {
			if frac[i] != '0' {
				allZero = false
				break
			}
		}
		if allZero {
			cleaned = cleaned[:dot]
		}
	}
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	n, err := strconv.Atoi(cleaned)
	if err != nil {
		return 0
	}
	return n
}

func looksLikeZIP(data []byte) bool {
	return bytes.HasPrefix(data, []byte("PK\x03\x04")) || bytes.HasPrefix(data, []byte("PK\x05\x06"))
}

func selectZIPCSVEntries(zr *zip.Reader) []*zip.File {
	var entries []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		lowerName := strings.ToLower(f.Name)
		if strings.HasPrefix(lowerName, "__macosx/") || !strings.HasSuffix(lowerName, ".csv") {
			continue
		}
		entries = append(entries, f)
	}
	return entries
}

func streamZIPFiles(zr *zip.Reader, fn func(entryName string, r io.Reader) error) error {
	entries := selectZIPCSVEntries(zr)
	if len(entries) == 0 {
		return fmt.Errorf("%w: no CSV entry found inside ZIP archive", ErrInvalidCSV)
	}
	for _, entry := range entries {
		rc, err := entry.Open()
		if err != nil {
			return fmt.Errorf("%w: open ZIP entry %q: %v", ErrInvalidCSV, entry.Name, err)
		}
		callErr := fn(entry.Name, rc)
		closeErr := rc.Close()
		if callErr != nil {
			return callErr
		}
		if closeErr != nil {
			return fmt.Errorf("%w: close ZIP entry %q: %v", ErrInvalidCSV, entry.Name, closeErr)
		}
	}
	return nil
}
