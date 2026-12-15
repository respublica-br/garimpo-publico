// Package precosreferencia provides shared primitives for Brazilian public
// reference price series: exact centavo monetary parsing (preserving raw text
// on sub-centavo precision) and flexible streaming CSV reading ("," or ";",
// UTF-8 with BOM or Latin-1/Windows-1252).
package precosreferencia

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ErrInvalidMoney indicates a string could not be parsed as a Brazilian monetary amount.
var ErrInvalidMoney = errors.New("precosreferencia: invalid monetary value")

// Money represents a parsed Brazilian monetary amount stored in centavos (1/100 BRL).
// When the input has sub-centavo precision (non-zero digits beyond the second
// decimal place, such as fuel prices like "5,899" or unit medicine prices like
// "0,0145"), Centavos holds the value rounded half-away-from-zero to the nearest
// centavo, HasSubCentavos is true, and Raw preserves the trimmed original text.
type Money struct {
	Centavos       int64  `json:"centavos"`
	Raw            string `json:"raw,omitempty"`
	HasSubCentavos bool   `json:"hasSubCentavos,omitempty"`
}

// Float64 returns the rounded value in BRL (Reais) as a float64 for display.
func (m Money) Float64() float64 {
	return float64(m.Centavos) / 100.0
}

// String formats the amount in Brazilian notation (preserving Raw when sub-centavo).
func (m Money) String() string {
	if m.HasSubCentavos && m.Raw != "" {
		return m.Raw
	}
	neg := m.Centavos < 0
	abs := m.Centavos
	if neg {
		abs = -abs
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%sR$ %d,%02d", sign, abs/100, abs%100)
}

// ParseMoney parses a Brazilian monetary string into Money (centavos).
//
// Supported formats include:
//   - Brazilian decimal comma with optional dot thousands: "1.234,56", "R$ 5,899", "-10,5"
//   - Dot decimal when no comma is present and at most one dot appears: "1234.56", "5.899", "0.99"
//   - Multiple dots without comma as integer thousands: "1.234.567"
//   - Plain integers: "100"
//
// Arithmetic uses exact digit parsing (no float64 intermediate) and rounds half
// away from zero when sub-centavo digits are present.
func ParseMoney(s string) (Money, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return Money{}, fmt.Errorf("%w: empty input", ErrInvalidMoney)
	}

	cleaned := trimmed
	neg := false

	// Accept leading sign before or after currency prefix (e.g. "-R$ 10,50" or "R$ -10,50").
	cleaned, neg = stripSignAndCurrency(cleaned)
	if cleaned == "" {
		return Money{}, fmt.Errorf("%w: %q", ErrInvalidMoney, s)
	}

	intPart, fracPart, err := splitNumericParts(cleaned, s)
	if err != nil {
		return Money{}, err
	}

	if intPart == "" {
		intPart = "0"
	}
	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return Money{}, fmt.Errorf("%w: %q: %v", ErrInvalidMoney, s, err)
	}
	if intVal > (math.MaxInt64-100)/100 {
		return Money{}, fmt.Errorf("%w: %q: overflow", ErrInvalidMoney, s)
	}

	var fracCentavos int64
	hasSubCentavos := false
	roundUp := false

	switch len(fracPart) {
	case 0:
		fracCentavos = 0
	case 1:
		fracCentavos = int64(fracPart[0]-'0') * 10
	case 2:
		fracCentavos = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
	default:
		fracCentavos = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
		if fracPart[2] >= '5' {
			roundUp = true
		}
		if strings.TrimRight(fracPart[2:], "0") != "" {
			hasSubCentavos = true
		}
	}

	total := intVal*100 + fracCentavos
	if roundUp {
		total++
	}
	if neg {
		total = -total
	}

	out := Money{
		Centavos:       total,
		HasSubCentavos: hasSubCentavos,
	}
	if hasSubCentavos {
		out.Raw = trimmed
	}
	return out, nil
}

// ParseOptionalMoney parses s as Money, returning (nil, nil) when s is empty or
// a known absence placeholder ("-", "--", "NA", "N/A", "NI", "ND", "*").
func ParseOptionalMoney(s string) (*Money, error) {
	trimmed := strings.TrimSpace(s)
	if isMissingValue(trimmed) {
		return nil, nil
	}
	m, err := ParseMoney(trimmed)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ParseFloatBR parses a Brazilian or dot-decimal numeric string (such as quantities).
func ParseFloatBR(s string) (float64, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: empty float input", ErrInvalidMoney)
	}
	cleaned, neg := stripSignAndCurrency(trimmed)
	intPart, fracPart, err := splitNumericParts(cleaned, s)
	if err != nil {
		return 0, err
	}
	norm := intPart
	if norm == "" {
		norm = "0"
	}
	if fracPart != "" {
		norm += "." + fracPart
	}
	if neg {
		norm = "-" + norm
	}
	v, err := strconv.ParseFloat(norm, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q: %v", ErrInvalidMoney, s, err)
	}
	return v, nil
}

func isMissingValue(trimmed string) bool {
	if trimmed == "" {
		return true
	}
	switch strings.ToLower(trimmed) {
	case "-", "--", "---", "*", "na", "n/a", "ni", "nd", "null", "nao informado", "não informado", "nao se aplica", "não se aplica", "sem informacao", "sem informação":
		return true
	default:
		return false
	}
}

func stripSignAndCurrency(s string) (string, bool) {
	neg := false
	cur := strings.TrimSpace(s)
	for {
		switch {
		case strings.HasPrefix(cur, "-"):
			neg = !neg
			cur = strings.TrimSpace(cur[1:])
		case strings.HasPrefix(cur, "+"):
			cur = strings.TrimSpace(cur[1:])
		case len(cur) >= 2 && strings.EqualFold(cur[:2], "R$"):
			cur = strings.TrimSpace(cur[2:])
		case len(cur) >= 3 && strings.EqualFold(cur[:3], "BRL"):
			cur = strings.TrimSpace(cur[3:])
		default:
			return cur, neg
		}
	}
}

func splitNumericParts(cleaned, orig string) (intPart, fracPart string, err error) {
	if cleaned == "" {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
	}
	commaCount := strings.Count(cleaned, ",")
	dotCount := strings.Count(cleaned, ".")

	switch {
	case commaCount > 1:
		return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
	case commaCount == 1:
		parts := strings.SplitN(cleaned, ",", 2)
		if strings.Contains(parts[1], ".") {
			return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
		}
		intPart = strings.ReplaceAll(parts[0], ".", "")
		fracPart = parts[1]
		if fracPart == "" {
			return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
		}
	case dotCount == 1:
		parts := strings.SplitN(cleaned, ".", 2)
		intPart = parts[0]
		fracPart = parts[1]
		if fracPart == "" {
			return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
		}
	default:
		// Zero dots or >1 dots without comma (e.g. "1.234.567").
		intPart = strings.ReplaceAll(cleaned, ".", "")
		fracPart = ""
	}

	if intPart == "" && fracPart == "" {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
	}
	if !allASCII(intPart) || !allASCII(fracPart) {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidMoney, orig)
	}
	return intPart, fracPart, nil
}

func allASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
