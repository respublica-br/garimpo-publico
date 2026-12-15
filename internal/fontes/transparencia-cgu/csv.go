package transparenciacgu

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// win1252Extra maps Windows-1252 bytes 0x80..0x9F to Unicode runes.
var win1252Extra = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

type textEncodingMode uint8

const (
	encDetecting textEncodingMode = iota
	encUTF8
	encWin1252
)

// cguTextReader streams UTF-8 text from an underlying reader that may be UTF-8
// (with or without BOM) or Windows-1252 / ISO-8859-1, stripping NUL bytes.
type cguTextReader struct {
	r          io.Reader
	mode       textEncodingMode
	checkedBOM bool
	pending    []byte
	out        []byte
	eof        bool
}

func newCGUTextReader(r io.Reader) *cguTextReader {
	return &cguTextReader{r: r}
}

func (tr *cguTextReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if len(tr.out) > 0 {
			n := copy(p, tr.out)
			tr.out = tr.out[n:]
			return n, nil
		}
		if tr.eof && len(tr.pending) == 0 {
			return 0, io.EOF
		}

		if !tr.eof && len(tr.pending) < 4096 {
			var buf [4096]byte
			m, err := tr.r.Read(buf[:])
			if m > 0 {
				for i := 0; i < m; i++ {
					if buf[i] != 0 {
						tr.pending = append(tr.pending, buf[i])
					}
				}
			}
			if err == io.EOF {
				tr.eof = true
			} else if err != nil && m == 0 {
				return 0, err
			}
		}

		if len(tr.pending) == 0 {
			if tr.eof {
				return 0, io.EOF
			}
			continue
		}

		if !tr.checkedBOM {
			if len(tr.pending) < 3 && !tr.eof {
				continue
			}
			tr.checkedBOM = true
			if len(tr.pending) >= 3 && tr.pending[0] == 0xEF && tr.pending[1] == 0xBB && tr.pending[2] == 0xBF {
				tr.pending = tr.pending[3:]
				tr.mode = encUTF8
			}
		}

		if tr.mode == encDetecting {
			nonASCIIIdx := -1
			for i, b := range tr.pending {
				if b >= 0x80 {
					nonASCIIIdx = i
					break
				}
			}
			if nonASCIIIdx < 0 {
				tr.out = append(tr.out, tr.pending...)
				tr.pending = tr.pending[:0]
				continue
			}
			// Emit pure ASCII prefix before the first non-ASCII byte.
			if nonASCIIIdx > 0 {
				tr.out = append(tr.out, tr.pending[:nonASCIIIdx]...)
				tr.pending = tr.pending[nonASCIIIdx:]
			}
			// Ensure we have enough bytes to inspect the UTF-8 sequence.
			if len(tr.pending) < 4 && !tr.eof {
				continue
			}
			if isValidUTF8Prefix(tr.pending, tr.eof) {
				tr.mode = encUTF8
			} else {
				tr.mode = encWin1252
			}
		}

		switch tr.mode {
		case encUTF8:
			tr.out = append(tr.out, tr.pending...)
			tr.pending = tr.pending[:0]
		case encWin1252:
			for _, b := range tr.pending {
				tr.out = utf8.AppendRune(tr.out, decodeWin1252Byte(b))
			}
			tr.pending = tr.pending[:0]
		}
	}
}

func isValidUTF8Prefix(data []byte, eof bool) bool {
	i := 0
	for i < len(data) {
		if data[i] < 0x80 {
			i++
			continue
		}
		if !eof && !utf8.FullRune(data[i:]) {
			// Incomplete rune at boundary, previous sequences were valid.
			return i > 0
		}
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		i += size
	}
	return true
}

func decodeWin1252Byte(b byte) rune {
	if b < 0x80 || b >= 0xA0 {
		return rune(b)
	}
	return win1252Extra[b-0x80]
}

type csvRow struct {
	headers   []string
	fields    []string
	normIndex map[string]int
}

func (r csvRow) get(aliases ...string) string {
	for _, alias := range aliases {
		norm := normalizeHeaderKey(alias)
		idx, ok := r.normIndex[norm]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if v := cleanCSVValue(r.fields[idx]); v != "" {
			return v
		}
	}
	return ""
}

func (r csvRow) rawMap() map[string]string {
	m := make(map[string]string, len(r.headers))
	for i, h := range r.headers {
		if h == "" || i >= len(r.fields) {
			continue
		}
		if v := strings.TrimSpace(r.fields[i]); v != "" {
			m[h] = v
		}
	}
	return m
}

type csvRowReader struct {
	cr        *csv.Reader
	headers   []string
	normIndex map[string]int
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	cr := csv.NewReader(newCGUTextReader(r))
	cr.Comma = ';'
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	var header []string
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil, fmt.Errorf("%w: empty CSV stream", ErrUnexpectedCSVContract)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: read CSV header: %v", ErrUnexpectedCSVContract, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		header = make([]string, len(rec))
		copy(header, rec)
		break
	}

	normIndex := make(map[string]int, len(header))
	for i, col := range header {
		if i == 0 {
			col = strings.TrimPrefix(col, "\ufeff")
		}
		col = strings.TrimSpace(col)
		header[i] = col
		if col == "" {
			continue
		}
		norm := normalizeHeaderKey(col)
		if _, exists := normIndex[norm]; !exists {
			normIndex[norm] = i
		}
	}
	if len(normIndex) == 0 {
		return nil, fmt.Errorf("%w: CSV header has no columns", ErrUnexpectedCSVContract)
	}

	return &csvRowReader{
		cr:        cr,
		headers:   header,
		normIndex: normIndex,
	}, nil
}

func (r *csvRowReader) Next() (csvRow, bool, error) {
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return csvRow{}, false, nil
		}
		if err != nil {
			return csvRow{}, false, fmt.Errorf("%w: read CSV row: %v", ErrUnexpectedCSVContract, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		return csvRow{
			headers:   r.headers,
			fields:    rec,
			normIndex: r.normIndex,
		}, true, nil
	}
}

func cleanCSVValue(s string) string {
	trimmed := strings.TrimSpace(s)
	switch strings.ToLower(trimmed) {
	case "", "sem informação", "sem informacao", "não informado", "nao informado":
		return ""
	default:
		return trimmed
	}
}

func normalizeHeaderKey(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		r = stripPortugueseAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func stripPortugueseAccent(r rune) rune {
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
