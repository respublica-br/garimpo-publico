package ambiente

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ParseCentavos parses a Brazilian or dot-decimal monetary string into exact
// integer cents (int64) without floating-point intermediates.
func ParseCentavos(raw string) (int64, error) {
	cents, valid, err := parseMoneyString(raw, false)
	if err != nil {
		return 0, err
	}
	if !valid {
		return 0, fmt.Errorf("%w: empty or sentinel input %q", ErrInvalidMoney, raw)
	}
	return cents, nil
}

// ParseOptionalCentavos parses raw into exact integer cents, treating empty
// strings and standard Brazilian open-data placeholders ("-", "Sem informação",
// "Não informado", "Não se aplica", "N/A", "null") as absent (0, false, nil).
func ParseOptionalCentavos(raw string) (int64, bool, error) {
	return parseMoneyString(raw, false)
}

func parseMoneyField(raw string, fromJSONNumber bool) (int64, string, bool, error) {
	trimmed := strings.TrimSpace(raw)
	cents, valid, err := parseMoneyString(trimmed, fromJSONNumber)
	if err != nil {
		return 0, "", false, err
	}
	if !valid {
		return 0, trimmed, false, nil
	}
	return cents, trimmed, true, nil
}

func parseMoneyString(raw string, fromJSONNumber bool) (int64, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isSentinelValue(trimmed) {
		return 0, false, nil
	}

	if fromJSONNumber {
		if strings.ContainsAny(trimmed, "eE") {
			expanded, err := expandScientificDecimal(trimmed)
			if err != nil {
				return 0, false, err
			}
			cents, err := parseCents(expanded, false)
			return cents, err == nil, err
		}
		cents, err := parseCents(trimmed, false)
		return cents, err == nil, err
	}

	if looksLikeDecimalString(trimmed) {
		cents, err := parseCents(trimmed, false)
		return cents, err == nil, err
	}
	cents, err := parseCents(trimmed, true)
	return cents, err == nil, err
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
	// Treat a single dot with 1 or 2 fractional digits (e.g. "1234.50", "10.5")
	// as dot-decimal; 3 digits (e.g. "1.000") stays Brazilian thousands.
	return len(frac) == 1 || len(frac) == 2
}

func stripCurrencyAndSign(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		before := s
		s = strings.TrimSpace(s)
		if len(s) >= 2 && strings.EqualFold(s[:2], "R$") {
			s = s[2:]
		} else if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
			s = s[1:]
		}
		if s == before {
			break
		}
	}
	return strings.TrimSpace(s)
}

func parseCents(raw string, brazilian bool) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, fmt.Errorf("%w: empty monetary value", ErrInvalidMoney)
	}

	neg := false
	for {
		before := text
		text = strings.TrimSpace(text)
		if len(text) >= 2 && strings.EqualFold(text[:2], "R$") {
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
		if text == before {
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
		return 0, fmt.Errorf("%w: overflow %q: %v", ErrInvalidMoney, raw, err)
	}
	if intVal > (math.MaxInt64-fracVal)/100 {
		return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
	}
	total := intVal*100 + fracVal
	if neg {
		return -total, nil
	}
	return total, nil
}

func expandScientificDecimal(raw string) (string, error) {
	idx := strings.IndexAny(raw, "eE")
	if idx < 0 {
		return raw, nil
	}
	mantissa := raw[:idx]
	expStr := raw[idx+1:]
	exp, err := strconv.Atoi(expStr)
	if err != nil || exp < -20 || exp > 20 {
		return "", fmt.Errorf("%w: invalid exponent in %q", ErrInvalidMoney, raw)
	}

	neg := false
	if strings.HasPrefix(mantissa, "-") {
		neg = true
		mantissa = mantissa[1:]
	} else if strings.HasPrefix(mantissa, "+") {
		mantissa = mantissa[1:]
	}

	dotIdx := strings.IndexByte(mantissa, '.')
	var digits string
	fracLen := 0
	if dotIdx < 0 {
		digits = mantissa
	} else {
		digits = mantissa[:dotIdx] + mantissa[dotIdx+1:]
		fracLen = len(mantissa) - dotIdx - 1
	}
	if !isASCIIDigits(digits) {
		return "", fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}

	// New decimal point position from left of digits: len(digits) - fracLen + exp
	pos := len(digits) - fracLen + exp
	var res string
	switch {
	case pos <= 0:
		res = "0." + strings.Repeat("0", -pos) + digits
	case pos >= len(digits):
		res = digits + strings.Repeat("0", pos-len(digits))
	default:
		res = digits[:pos] + "." + digits[pos:]
	}
	if neg {
		return "-" + res, nil
	}
	return res, nil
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
