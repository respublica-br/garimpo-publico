package ambiente

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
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

func (r csvRow) getMoney(aliases ...string) (fieldValue, bool) {
	for _, alias := range aliases {
		idx, ok := r.normIndex[normalizeKey(alias)]
		if !ok || idx >= len(r.fields) {
			continue
		}
		raw := strings.TrimSpace(r.fields[idx])
		if raw != "" {
			return fieldValue{raw: raw}, true
		}
	}
	return fieldValue{}, false
}

type csvRowReader struct {
	cr        *csv.Reader
	normIndex map[string]int
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	norm := bufio.NewReaderSize(newUTF8NormalizeReader(r), 32*1024)

	var firstLine []byte
	for {
		line, err := norm.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			if looksLikeHTML(trimmed) {
				return nil, fmt.Errorf("%w: unexpected HTML payload", coleta.ErrUnexpectedHTML)
			}
			firstLine = line
			break
		}
		if err == io.EOF {
			return nil, fmt.Errorf("%w: empty CSV stream", ErrUnsupportedFormat)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: read CSV header: %v", ErrUnsupportedFormat, err)
		}
	}

	delim := detectCSVDelimiter(firstLine)
	cr := csv.NewReader(io.MultiReader(bytes.NewReader(firstLine), norm))
	cr.Comma = delim
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	headerRec, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("%w: parse CSV header: %v", ErrUnsupportedFormat, err)
	}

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
		normIndex: normIndex,
	}, nil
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
