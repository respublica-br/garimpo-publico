package tse

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// decodeLatin1Bytes converts ISO-8859-1 bytes to a UTF-8 string.
func decodeLatin1Bytes(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		if c == 0 {
			continue
		}
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

// latin1Reader decodes an ISO-8859-1 byte stream to UTF-8 on the fly while
// stripping NUL (\x00) bytes.
type latin1Reader struct {
	r        io.Reader
	inBuf    [4096]byte
	outBuf   [8192]byte
	outStart int
	outEnd   int
	eof      bool
}

func newLatin1Reader(r io.Reader) *latin1Reader {
	return &latin1Reader{r: r}
}

func (l *latin1Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if l.outStart < l.outEnd {
			n := copy(p, l.outBuf[l.outStart:l.outEnd])
			l.outStart += n
			return n, nil
		}
		if l.eof {
			return 0, io.EOF
		}

		m, err := l.r.Read(l.inBuf[:])
		if err == io.EOF {
			l.eof = true
		} else if err != nil && m == 0 {
			return 0, err
		}

		l.outStart = 0
		l.outEnd = 0
		for i := 0; i < m; i++ {
			b := l.inBuf[i]
			if b == 0 {
				continue
			}
			if b < 0x80 {
				l.outBuf[l.outEnd] = b
				l.outEnd++
			} else {
				l.outBuf[l.outEnd] = 0xC0 | (b >> 6)
				l.outBuf[l.outEnd+1] = 0x80 | (b & 0x3F)
				l.outEnd += 2
			}
		}

		if l.outEnd > 0 {
			n := copy(p, l.outBuf[l.outStart:l.outEnd])
			l.outStart += n
			if err != nil && err != io.EOF {
				return n, err
			}
			return n, nil
		}
		if err != nil && err != io.EOF {
			return 0, err
		}
	}
}

// CleanField trims whitespace and normalizes TSE sentinel values
// (#NULO, #NULO#, #NE, #NE#, -1, -3, -4) to the empty string.
func CleanField(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "", "#NULO", "#NULO#", "#NE", "#NE#", "-1", "-3", "-4":
		return ""
	default:
		return trimmed
	}
}

// CSVRow represents a single parsed TSE CSV record with header-indexed access.
type CSVRow struct {
	fields []string
	index  map[string]int
}

// FirstField returns the first non-empty cleaned value among the given column
// aliases in row.
func FirstField(row CSVRow, names ...string) string {
	for _, name := range names {
		idx, ok := row.index[name]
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

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	cr := csv.NewReader(newLatin1Reader(r))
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
			return nil, fmt.Errorf("tse: read CSV header: %w", err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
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
		col = strings.TrimSpace(col)
		if col != "" {
			if _, exists := index[col]; !exists {
				index[col] = i
			}
		}
	}

	return &csvRowReader{
		cr:    cr,
		index: index,
	}, nil
}

func (r *csvRowReader) Next() (CSVRow, bool, error) {
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return CSVRow{}, false, nil
		}
		if err != nil {
			return CSVRow{}, false, fmt.Errorf("tse: read CSV row: %w", err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		return CSVRow{fields: rec, index: r.index}, true, nil
	}
}

// ParseBrazilianCents parses a Brazilian-formatted monetary string (e.g. "1.234,56")
// into exact integer cents without using floating-point arithmetic.
func ParseBrazilianCents(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, errors.New("tse: empty monetary value")
	}

	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("tse: invalid monetary value %q", value)
	}

	commaIdx := strings.IndexByte(s, ',')
	var intPartStr, fracPartStr string
	if commaIdx >= 0 {
		intPartStr = s[:commaIdx]
		fracPartStr = s[commaIdx+1:]
		if strings.IndexByte(fracPartStr, ',') >= 0 {
			return 0, fmt.Errorf("tse: invalid monetary value %q", value)
		}
	} else {
		intPartStr = s
	}

	var intPart int64
	var hasDigits bool
	for i := 0; i < len(intPartStr); i++ {
		ch := intPartStr[i]
		if ch == '.' {
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("tse: invalid monetary value %q", value)
		}
		hasDigits = true
		d := int64(ch - '0')
		if intPart > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("tse: monetary value overflow %q", value)
		}
		intPart = intPart*10 + d
	}

	var fracPart int64
	if commaIdx >= 0 {
		if len(fracPartStr) == 0 && !hasDigits {
			return 0, fmt.Errorf("tse: invalid monetary value %q", value)
		}
		for i := 0; i < len(fracPartStr); i++ {
			ch := fracPartStr[i]
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("tse: invalid monetary value %q", value)
			}
			hasDigits = true
			d := int64(ch - '0')
			switch i {
			case 0:
				fracPart += d * 10
			case 1:
				fracPart += d
			default:
				if d != 0 {
					return 0, fmt.Errorf("tse: monetary value exceeds 2 decimal places %q", value)
				}
			}
		}
	}

	if !hasDigits {
		return 0, fmt.Errorf("tse: invalid monetary value %q", value)
	}

	if intPart > math.MaxInt64/100 {
		return 0, fmt.Errorf("tse: monetary value overflow %q", value)
	}
	cents := intPart * 100
	if cents > math.MaxInt64-fracPart {
		return 0, fmt.Errorf("tse: monetary value overflow %q", value)
	}
	cents += fracPart

	if neg {
		return -cents, nil
	}
	return cents, nil
}

// ClassifyRevenue classifies a campaign revenue row into one of the standard
// buckets (FEFC, FundoPartidario, PessoaFisica, RecursosProprios, Outros).
func ClassifyRevenue(origin, source string) RevenueClass {
	originUpper := strings.ToUpper(CleanField(origin))
	sourceUpper := strings.ToUpper(CleanField(source))

	if strings.Contains(sourceUpper, "FUNDO ESPECIAL") ||
		strings.Contains(originUpper, "FUNDO ESPECIAL") ||
		strings.Contains(sourceUpper, "FEFC") ||
		strings.Contains(originUpper, "FEFC") {
		return RevenueFEFC
	}
	if strings.Contains(sourceUpper, "FUNDO PARTID") ||
		strings.Contains(originUpper, "FUNDO PARTID") {
		return RevenueFundoPartidario
	}
	if strings.Contains(originUpper, "PESSOAS FÍSICAS") ||
		strings.Contains(originUpper, "PESSOAS FISICAS") ||
		strings.Contains(originUpper, "FINANCIAMENTO COLETIVO") ||
		strings.Contains(originUpper, "PESSOA FÍSICA") ||
		strings.Contains(originUpper, "PESSOA FISICA") {
		return RevenuePessoaFisica
	}
	if strings.Contains(originUpper, "RECURSOS PRÓPRIOS") ||
		strings.Contains(originUpper, "RECURSOS PROPRIOS") {
		return RevenueRecursosProprios
	}
	return RevenueOutros
}

func parseOptionalInt(s string) int {
	if s == "" {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return v
}

func parseOptionalInt64(s string) int64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}
