package transferegov

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money represents a monetary value stored as exact integer cents (int64)
// without floating-point conversion, while preserving the original raw text.
type Money struct {
	Cents int64  `json:"cents"`
	Raw   string `json:"raw,omitempty"`
	Valid bool   `json:"valid,omitempty"`
}

// String returns a human-readable BRL decimal representation (e.g. "1234.56")
// when Valid is true, or "" when invalid.
func (m Money) String() string {
	if !m.Valid {
		return ""
	}
	return FormatCents(m.Cents)
}

// FormatCents formats exact integer cents as a dot-decimal string (e.g. 123456 -> "1234.56").
func FormatCents(cents int64) string {
	neg := cents < 0
	abs := cents
	if neg {
		if cents == math.MinInt64 {
			return "-92233720368547758.08"
		}
		abs = -cents
	}
	whole := abs / 100
	frac := abs % 100
	if neg {
		return fmt.Sprintf("-%d.%02d", whole, frac)
	}
	return fmt.Sprintf("%d.%02d", whole, frac)
}

// UnmarshalJSON parses a Brazilian-formatted string (e.g. "1.234,56"),
// a dot-decimal string (e.g. "1234.56"), a JSON number (decoded via json.Number
// without float64), null, or sentinel empty strings.
func (m *Money) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*m = Money{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		parsed, err := ParseMoney(s)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' || bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
		return fmt.Errorf("transferegov: invalid monetary value %s", string(trimmed))
	}

	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return fmt.Errorf("transferegov: invalid monetary number %s: %w", string(trimmed), err)
	}
	raw := num.String()
	cents, err := ParseDecimalCents(raw)
	if err != nil {
		return err
	}
	*m = Money{
		Cents: cents,
		Raw:   raw,
		Valid: true,
	}
	return nil
}

// ParseMoney parses a raw monetary string (Brazilian format or dot-decimal)
// into Money, treating empty strings and common public-data sentinel placeholders
// ("-", "--", "Sem informação", "Não informado", "Não se aplica", "N/A") as Valid: false.
func ParseMoney(raw string) (Money, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isMonetarySentinel(trimmed) {
		return Money{Raw: trimmed, Valid: false}, nil
	}

	var cents int64
	var err error
	if looksLikeDecimalString(trimmed) {
		cents, err = ParseDecimalCents(trimmed)
	} else {
		cents, err = ParseBrazilianCents(trimmed)
	}
	if err != nil {
		return Money{}, err
	}
	return Money{
		Cents: cents,
		Raw:   trimmed,
		Valid: true,
	}, nil
}

// ParseBrazilianCents converts a Brazilian-formatted monetary string
// (e.g. "1.234,56", "R$ 1.234,56", "-500,00") into exact integer cents.
func ParseBrazilianCents(raw string) (int64, error) {
	return parseCents(raw, true)
}

// ParseDecimalCents converts a dot-decimal monetary string (e.g. "1234.56")
// into exact integer cents.
func ParseDecimalCents(raw string) (int64, error) {
	return parseCents(raw, false)
}

func addValidMoney(vals ...Money) Money {
	var total int64
	var anyValid bool
	for _, v := range vals {
		if !v.Valid {
			continue
		}
		anyValid = true
		total += v.Cents
	}
	if !anyValid {
		return Money{}
	}
	return Money{
		Cents: total,
		Raw:   FormatCents(total),
		Valid: true,
	}
}

func isMonetarySentinel(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "-", "--", "sem informação", "sem informacao", "não se aplica", "nao se aplica", "não informado", "nao informado", "n/a", "null":
		return true
	default:
		return false
	}
}

func looksLikeDecimalString(s string) bool {
	clean := stripCurrencyAndSign(s)
	if strings.ContainsRune(clean, ',') {
		return false
	}
	dotIdx := strings.IndexByte(clean, '.')
	if dotIdx < 0 || strings.Count(clean, ".") != 1 {
		return false
	}
	frac := clean[dotIdx+1:]
	// Treat single dot with 1, 2, or >=4 fractional digits (e.g. "1234.50", "10.5", "10.1200")
	// as dot-decimal; 3 digits (e.g. "1.000") stays BR thousands.
	return len(frac) != 3 && len(frac) > 0
}

func stripCurrencyAndSign(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		prev := s
		s = strings.TrimSpace(strings.TrimPrefix(s, "R$"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "-"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "+"))
		if s == prev {
			break
		}
	}
	return s
}

func parseCents(raw string, brazilian bool) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, fmt.Errorf("transferegov: empty monetary value")
	}

	neg := false
	for {
		prev := text
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "R$") {
			text = text[2:]
			continue
		}
		if strings.HasPrefix(text, "-") {
			neg = !neg
			text = text[1:]
			continue
		}
		if strings.HasPrefix(text, "+") {
			text = text[1:]
			continue
		}
		if text == prev {
			break
		}
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("transferegov: invalid monetary value %q", raw)
	}

	if brazilian {
		if strings.Count(text, ",") > 1 {
			return 0, fmt.Errorf("transferegov: invalid monetary value %q", raw)
		}
		text = strings.ReplaceAll(text, ".", "")
		text = strings.ReplaceAll(text, ",", ".")
	}

	parts := strings.Split(text, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("transferegov: invalid monetary value %q", raw)
	}

	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("transferegov: invalid monetary value %q", raw)
	}
	if intPart == "" {
		intPart = "0"
	}

	if !isASCIIDigits(intPart) || (fracPart != "" && !isASCIIDigits(fracPart)) {
		return 0, fmt.Errorf("transferegov: invalid monetary value %q", raw)
	}

	var fracVal int64
	switch len(fracPart) {
	case 0:
		fracVal = 0
	case 1:
		fracVal = int64(fracPart[0]-'0') * 10
	case 2:
		fracVal = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
	default:
		for i := 2; i < len(fracPart); i++ {
			if fracPart[i] != '0' {
				return 0, fmt.Errorf("transferegov: sub-cent precision in %q", raw)
			}
		}
		fracVal = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
	}

	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("transferegov: monetary overflow %q: %w", raw, err)
	}
	if intVal > (math.MaxInt64-fracVal)/100 {
		return 0, fmt.Errorf("transferegov: monetary overflow %q", raw)
	}
	total := intVal*100 + fracVal
	if neg {
		return -total, nil
	}
	return total, nil
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
