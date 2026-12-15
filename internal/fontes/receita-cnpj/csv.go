package receitacnpj

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

type rfbByteReader struct {
	r            io.Reader
	bomChecked   bool
	pending      [3]byte
	pendingStart int
	pendingEnd   int
	pendingErr   error
}

func (b *rfbByteReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if !b.bomChecked {
		b.bomChecked = true
		var hdr [3]byte
		var n int
		var readErr error
		for n < 3 {
			var tmp [1]byte
			m, err := b.r.Read(tmp[:])
			if m > 0 && tmp[0] != 0 {
				hdr[n] = tmp[0]
				n++
			}
			if err != nil {
				readErr = err
				break
			}
		}
		if !(n == 3 && hdr[0] == 0xEF && hdr[1] == 0xBB && hdr[2] == 0xBF) {
			copy(b.pending[:], hdr[:n])
			b.pendingEnd = n
		}
		b.pendingErr = readErr
	}

	if b.pendingStart < b.pendingEnd {
		copied := copy(p, b.pending[b.pendingStart:b.pendingEnd])
		b.pendingStart += copied
		if b.pendingStart == b.pendingEnd && b.pendingErr != nil {
			err := b.pendingErr
			b.pendingErr = nil
			return copied, err
		}
		return copied, nil
	}
	if b.pendingErr != nil {
		err := b.pendingErr
		b.pendingErr = nil
		return 0, err
	}

	for {
		m, err := b.r.Read(p)
		if m > 0 {
			w := 0
			for i := 0; i < m; i++ {
				if p[i] != 0 {
					p[w] = p[i]
					w++
				}
			}
			if w > 0 {
				return w, err
			}
			if err != nil {
				return 0, err
			}
			continue
		}
		return 0, err
	}
}

func newRFBCSVReader(r io.Reader) *csv.Reader {
	decoded := charmap.Windows1252.NewDecoder().Reader(&rfbByteReader{r: r})
	cr := csv.NewReader(decoded)
	cr.Comma = ';'
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	return cr
}

func streamPositionalCSV(r io.Reader, minCols int, fn func([]string) error) error {
	cr := newRFBCSVReader(r)
	firstNonEmpty := true
	rowNum := 0

	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("receitacnpj: read CSV row %d: %w", rowNum+1, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		rowNum++
		if firstNonEmpty {
			firstNonEmpty = false
			rec[0] = strings.TrimPrefix(rec[0], "\ufeff")
		}
		if len(rec) < minCols {
			return fmt.Errorf("%w: row %d has %d columns, want at least %d", ErrMalformedRecord, rowNum, len(rec), minCols)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
}

func field(rec []string, idx int) string {
	if idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}

func cleanDate(raw string) string {
	s := strings.TrimSpace(raw)
	switch s {
	case "", "0", "00000000":
		return ""
	default:
		return s
	}
}

func splitCNAEs(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseOptionalCents(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	v, err := ParseBrazilianCents(raw)
	if err != nil {
		return 0, err
	}
	return v, nil
}

// ParseBrazilianCents parses a Brazilian-formatted monetary string (e.g. "1.234,56"
// or "1000,00") into exact integer cents without using floating-point arithmetic.
func ParseBrazilianCents(value string) (int64, error) {
	s := strings.TrimSpace(value)
	if s == "" {
		return 0, fmt.Errorf("%w: empty value", ErrInvalidMonetaryValue)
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
		return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
	}

	commaIdx := strings.IndexByte(s, ',')
	var intPartStr, fracPartStr string
	if commaIdx >= 0 {
		intPartStr = s[:commaIdx]
		fracPartStr = s[commaIdx+1:]
		if strings.IndexByte(fracPartStr, ',') >= 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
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
			return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
		}
		hasDigits = true
		d := int64(ch - '0')
		if intPart > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMonetaryValue, value)
		}
		intPart = intPart*10 + d
	}

	var fracPart int64
	if commaIdx >= 0 {
		if len(fracPartStr) == 0 && !hasDigits {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
		}
		for i := 0; i < len(fracPartStr); i++ {
			ch := fracPartStr[i]
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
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
					return 0, fmt.Errorf("%w: exceeds 2 decimal places %q", ErrInvalidMonetaryValue, value)
				}
			}
		}
	}

	if !hasDigits {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMonetaryValue, value)
	}

	if intPart > math.MaxInt64/100 {
		return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMonetaryValue, value)
	}
	cents := intPart * 100
	if cents > math.MaxInt64-fracPart {
		return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMonetaryValue, value)
	}
	cents += fracPart

	if neg {
		return -cents, nil
	}
	return cents, nil
}
