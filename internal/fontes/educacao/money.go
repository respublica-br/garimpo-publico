package educacao

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseCents parses a Brazilian-formatted ("1.234,56", "R$ 1.234,56", "-500,00")
// or dot-decimal ("1234.56") monetary string into exact integer centavos (int64)
// without using floating-point arithmetic. Empty strings and common public-data
// sentinel placeholders return (0, false, nil).
func ParseCents(raw string) (cents int64, valid bool, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isMonetarySentinel(trimmed) {
		return 0, false, nil
	}

	if looksLikeDecimalString(trimmed) {
		cents, err = parseCentsWithMode(trimmed, false)
	} else {
		cents, err = parseCentsWithMode(trimmed, true)
	}
	if err != nil {
		return 0, false, err
	}
	return cents, true, nil
}

// FormatCents formats exact integer centavos as a dot-decimal string (e.g. 123456 -> "1234.56").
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

func isMonetarySentinel(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "-", "--", ".", "#nulo", "#nulo#", "#ne", "#ne#",
		"n/a", "na", "null",
		"sem informação", "sem informacao",
		"não informado", "nao informado",
		"não se aplica", "nao se aplica":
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
	// Single dot with 1, 2, or >=4 fractional digits is dot-decimal (e.g. "1234.56", "10.5");
	// 3 digits (e.g. "1.000") is treated as Brazilian thousands grouping.
	return len(frac) != 3 && len(frac) > 0
}

func stripCurrencyAndSign(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		prev := s
		s = strings.TrimSpace(strings.TrimPrefix(s, "R$"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "r$"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "-"))
		s = strings.TrimSpace(strings.TrimPrefix(s, "+"))
		if s == prev {
			break
		}
	}
	return s
}

func parseCentsWithMode(raw string, brazilian bool) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, fmt.Errorf("%w: empty value", ErrInvalidMoney)
	}

	neg := false
	for {
		prev := text
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "R$") || strings.HasPrefix(text, "r$") {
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
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}

	if brazilian {
		if strings.Count(text, ",") > 1 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
		text = strings.ReplaceAll(text, ".", "")
		text = strings.ReplaceAll(text, ",", ".")
	}

	parts := strings.Split(text, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}

	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}
	if intPart == "" {
		intPart = "0"
	}

	if !isASCIIDigits(intPart) || (fracPart != "" && !isASCIIDigits(fracPart)) {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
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
				return 0, fmt.Errorf("%w: sub-cent precision in %q", ErrInvalidMoney, raw)
			}
		}
		fracVal = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
	}

	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: overflow in %q: %v", ErrInvalidMoney, raw, err)
	}
	if intVal > (math.MaxInt64-fracVal)/100 {
		return 0, fmt.Errorf("%w: overflow in %q", ErrInvalidMoney, raw)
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
