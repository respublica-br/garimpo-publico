package educacao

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

func (d *decodingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(d.pending) == 0 {
		if d.readErr != nil {
			err := d.readErr
			d.readErr = nil
			return 0, err
		}
		if d.eof {
			return 0, io.EOF
		}

		line, err := d.br.ReadBytes('\n')
		if err == io.EOF {
			d.eof = true
		} else if err != nil {
			if len(line) == 0 {
				return 0, err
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
			d.pending = line
		case EncodingLatin1:
			d.pending = decodeLatin1Line(line)
		default: // EncodingAuto
			if utf8.Valid(line) {
				d.pending = line
			} else {
				d.pending = decodeLatin1Line(line)
			}
		}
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

// CleanField trims whitespace and normalizes INEP/FNDE sentinel placeholders
// (".", "-", "--", "#NULO#", "#NE#", "NA", "N/A", "null", "Sem informação", etc.)
// to the empty string.
func CleanField(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || isMonetarySentinel(trimmed) {
		return ""
	}
	return trimmed
}

// CSVRow represents a single parsed semicolon-delimited CSV record with
// case-insensitive header-indexed lookup.
type CSVRow struct {
	fields []string
	index  map[string]int
}

// FirstField returns the first non-empty cleaned value among the given column
// names (matched case-insensitively).
func FirstField(row CSVRow, names ...string) string {
	for _, name := range names {
		idx, ok := row.index[strings.ToUpper(strings.TrimSpace(name))]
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

func newCSVRowReader(r io.Reader, enc Encoding) (*csvRowReader, error) {
	cr := csv.NewReader(newDecodingReader(r, enc))
	cr.Comma = ';'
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

	index := make(map[string]int, len(header))
	for i, col := range header {
		if i == 0 {
			col = strings.TrimPrefix(col, "\ufeff")
		}
		norm := strings.ToUpper(strings.TrimSpace(col))
		if norm != "" {
			if _, exists := index[norm]; !exists {
				index[norm] = i
			}
		}
	}

	return &csvRowReader{cr: cr, index: index}, nil
}

func (r *csvRowReader) Next() (CSVRow, bool, error) {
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

func normalizeCNPJ(raw string) string {
	cleaned := CleanField(raw)
	if cleaned == "" {
		return ""
	}
	digits := digitsOnly(cleaned)
	if len(digits) == 14 {
		return digits
	}
	return cleaned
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
		// Handle integer values exported as "123.0" or "123.00".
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

func selectZIPCSVEntries(zr *zip.Reader, preferredPrefixes []string) []*zip.File {
	var allCSVs []*zip.File
	var preferred []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		lowerName := strings.ToLower(f.Name)
		if strings.HasPrefix(lowerName, "__macosx/") || !strings.HasSuffix(lowerName, ".csv") {
			continue
		}
		allCSVs = append(allCSVs, f)
		base := lowerName
		if slash := strings.LastIndexByte(lowerName, '/'); slash >= 0 {
			base = lowerName[slash+1:]
		}
		for _, prefix := range preferredPrefixes {
			if strings.HasPrefix(base, prefix) {
				preferred = append(preferred, f)
				break
			}
		}
	}
	if len(preferred) > 0 {
		return preferred
	}
	return allCSVs
}

func streamZIPFiles(zr *zip.Reader, preferredPrefixes []string, fn func(entryName string, r io.Reader) error) error {
	entries := selectZIPCSVEntries(zr, preferredPrefixes)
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
