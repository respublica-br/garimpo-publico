package transporte

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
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

// utf8NormalizeReader streams UTF-8 lines from an underlying reader that may be
// UTF-8 (with or without BOM) or Windows-1252 / ISO-8859-1, stripping NUL bytes.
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
	fields    []string
	headers   []string
	normIndex map[string]int
}

func (r csvRow) get(aliases ...string) string {
	for _, alias := range aliases {
		idx, ok := r.normIndex[normalizeKey(alias)]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if v := cleanValue(r.fields[idx]); v != "" {
			return v
		}
	}
	return ""
}

func (r csvRow) getRaw(aliases ...string) string {
	for _, alias := range aliases {
		idx, ok := r.normIndex[normalizeKey(alias)]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if v := strings.TrimSpace(r.fields[idx]); v != "" {
			return v
		}
	}
	return ""
}

type csvRowReader struct {
	cr        *csv.Reader
	headers   []string
	normIndex map[string]int
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	norm := bufio.NewReaderSize(newUTF8NormalizeReader(r), 32*1024)

	firstLine, err := readNextNonBlankLine(norm)
	if err != nil {
		return nil, err
	}
	if looksLikeHTML(firstLine) {
		return nil, fmt.Errorf("%w: %w", ErrUnexpectedHTML, coleta.ErrUnexpectedHTML)
	}

	var extraReader io.Reader = norm
	if isMetadataPreamble(firstLine) {
		if secondLine, err2 := readNextNonBlankLine(norm); err2 == nil && countDelimiters(secondLine) > 0 {
			firstLine = secondLine
		} else if err2 == nil {
			extraReader = io.MultiReader(bytes.NewReader(secondLine), norm)
		}
	}

	delim := detectCSVDelimiter(firstLine)
	cr := csv.NewReader(io.MultiReader(bytes.NewReader(firstLine), extraReader))
	cr.Comma = delim
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	headerRec, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: parse CSV header: %v", ErrUnsupportedFormat, err)
	}

	headers := make([]string, len(headerRec))
	normIndex := make(map[string]int, len(headerRec))
	for i, col := range headerRec {
		if i == 0 {
			col = strings.TrimPrefix(col, "\ufeff")
		}
		col = strings.TrimSpace(col)
		if col == "" {
			continue
		}
		k := normalizeKey(col)
		headers[i] = k
		if k == "" {
			continue
		}
		if _, exists := normIndex[k]; !exists {
			normIndex[k] = i
		}
	}
	if len(normIndex) == 0 {
		return nil, fmt.Errorf("%w: CSV header has no columns", ErrUnsupportedFormat)
	}

	return &csvRowReader{
		cr:        cr,
		headers:   headers,
		normIndex: normIndex,
	}, nil
}

func readNextNonBlankLine(br *bufio.Reader) ([]byte, error) {
	for {
		line, err := br.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			return line, nil
		}
		if err == io.EOF {
			return nil, fmt.Errorf("%w: empty CSV stream", ErrUnsupportedFormat)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: read CSV header: %v", ErrUnsupportedFormat, err)
		}
	}
}

func isMetadataPreamble(line []byte) bool {
	if countDelimiters(line) > 0 {
		return false
	}
	norm := normalizeKey(string(line))
	return strings.HasPrefix(norm, "ATUALIZADO") ||
		strings.HasPrefix(norm, "DATA DE ATUALIZACAO") ||
		strings.HasPrefix(norm, "GERADO EM")
}

func countDelimiters(line []byte) int {
	var count int
	inQuotes := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		if ch == ';' || ch == ',' || ch == '\t' {
			count++
		}
	}
	return count
}

func (r *csvRowReader) next() (csvRow, bool, error) {
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return csvRow{}, false, nil
		}
		if err != nil {
			return csvRow{}, false, fmt.Errorf("%w: read CSV row: %v", ErrUnsupportedFormat, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		return csvRow{
			fields:    rec,
			headers:   r.headers,
			normIndex: r.normIndex,
		}, true, nil
	}
}

func detectCSVDelimiter(headerLine []byte) rune {
	var semis, commas, tabs int
	inQuotes := false
	for i := 0; i < len(headerLine); i++ {
		ch := headerLine[i]
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			continue
		}
		switch ch {
		case ';':
			semis++
		case ',':
			commas++
		case '\t':
			tabs++
		}
	}
	switch {
	case tabs > semis && tabs > commas:
		return '\t'
	case commas > semis:
		return ','
	default:
		return ';'
	}
}

var zipMagic = []byte{0x50, 0x4b, 0x03, 0x04}

func streamBytesOrZIP(body []byte, parseEntry func(io.Reader, string) error) error {
	if len(body) >= 4 && bytes.Equal(body[:4], zipMagic) {
		return streamZIPReader(bytes.NewReader(body), int64(len(body)), parseEntry)
	}
	if looksLikeHTML(body) {
		return fmt.Errorf("%w: %w", ErrUnexpectedHTML, coleta.ErrUnexpectedHTML)
	}
	return parseEntry(bytes.NewReader(body), "")
}

func streamReaderOrZIP(r io.Reader, parseEntry func(io.Reader, string) error) error {
	if r == nil {
		return fmt.Errorf("%w: nil reader", ErrUnsupportedFormat)
	}
	if ra, ok := r.(io.ReaderAt); ok {
		if rs, ok2 := r.(io.Seeker); ok2 {
			var magic [4]byte
			n, err := ra.ReadAt(magic[:], 0)
			if err != nil && err != io.EOF {
				return fmt.Errorf("%w: read stream header: %v", ErrUnsupportedFormat, err)
			}
			if n == 4 && bytes.Equal(magic[:], zipMagic) {
				size, seekErr := rs.Seek(0, io.SeekEnd)
				if seekErr != nil {
					return fmt.Errorf("%w: determine ZIP size: %v", ErrUnsupportedFormat, seekErr)
				}
				return streamZIPReader(ra, size, parseEntry)
			}
			if _, seekErr := rs.Seek(0, io.SeekStart); seekErr != nil {
				return fmt.Errorf("%w: rewind stream: %v", ErrUnsupportedFormat, seekErr)
			}
			return parseEntry(r, "")
		}
	}

	br := bufio.NewReaderSize(r, 32*1024)
	magic, err := br.Peek(4)
	if err != nil && err != io.EOF {
		return fmt.Errorf("%w: peek stream header: %v", ErrUnsupportedFormat, err)
	}
	if len(magic) == 4 && bytes.Equal(magic, zipMagic) {
		data, readErr := io.ReadAll(br)
		if readErr != nil {
			return fmt.Errorf("%w: read ZIP stream: %v", ErrUnsupportedFormat, readErr)
		}
		return streamZIPReader(bytes.NewReader(data), int64(len(data)), parseEntry)
	}
	return parseEntry(br, "")
}

func streamZIPReader(r io.ReaderAt, size int64, parseEntry func(io.Reader, string) error) error {
	if r == nil {
		return fmt.Errorf("%w: nil ZIP reader", ErrUnsupportedFormat)
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: open ZIP archive: %v", ErrUnsupportedFormat, err)
	}
	var entries []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		switch strings.ToLower(path.Ext(f.Name)) {
		case ".csv", ".txt":
			entries = append(entries, f)
		}
	}
	if len(entries) == 0 {
		return ErrNoDataEntry
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	for _, entry := range entries {
		rc, err := entry.Open()
		if err != nil {
			return fmt.Errorf("%w: open ZIP entry %q: %v", ErrUnsupportedFormat, entry.Name, err)
		}
		err = parseEntry(rc, entry.Name)
		closeErr := rc.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("%w: close ZIP entry %q: %v", ErrUnsupportedFormat, entry.Name, closeErr)
		}
	}
	return nil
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
