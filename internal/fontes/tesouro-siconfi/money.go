package siconfi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Valor represents a numeric or monetary value returned by the SICONFI API.
// When the value can be expressed in exact centavos (at most two fractional
// decimal digits and within int64 range), Cents holds the integer cents and
// ExactCents is true. When the value has sub-cent decimal precision (such as
// LRF percentages and ratios in RREO/RGF) or overflows int64 cents, ExactCents
// is false and Raw preserves the original decimal string without float64 loss.
type Valor struct {
	Cents      int64  `json:"cents"`
	ExactCents bool   `json:"exactCents"`
	Raw        string `json:"raw,omitempty"`
	Valid      bool   `json:"valid,omitempty"`
}

// String returns the original raw string representation of the value.
func (v Valor) String() string {
	return v.Raw
}

// Int64Cents returns the exact integer centavos value and true when the value
// fits in int64 centavos with at most two decimal places.
func (v Valor) Int64Cents() (int64, bool) {
	if !v.Valid || !v.ExactCents {
		return 0, false
	}
	return v.Cents, true
}

// UnmarshalJSON parses a JSON number, JSON string, or null into Valor without
// intermediate float64 conversion.
func (v *Valor) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*v = Valor{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		parsed, err := ParseValor(s)
		if err != nil {
			return err
		}
		*v = parsed
		return nil
	}
	if trimmed[0] == '{' || trimmed[0] == '[' || bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
		return fmt.Errorf("siconfi: invalid numeric value %s", string(trimmed))
	}

	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return fmt.Errorf("siconfi: invalid numeric value %s: %w", string(trimmed), err)
	}
	parsed, err := ParseValor(num.String())
	if err != nil {
		return err
	}
	*v = parsed
	return nil
}

// ParseValor parses a raw decimal or Brazilian-formatted numeric string into Valor.
// Empty strings and sentinel placeholders ("-", "--", "N/A", "null") produce Valid: false.
// Exact values with up to 2 significant fractional digits are converted to int64 centavos;
// higher-precision decimals (or int64 overflows) preserve Raw with ExactCents: false.
func ParseValor(raw string) (Valor, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || isSentinel(trimmed) {
		return Valor{Raw: trimmed, Valid: false}, nil
	}

	normalized, err := normalizeNumericText(trimmed)
	if err != nil {
		return Valor{}, fmt.Errorf("siconfi: invalid valor %q: %w", raw, err)
	}

	cents, exact, err := parseDecimalToCents(normalized)
	if err != nil {
		return Valor{}, fmt.Errorf("siconfi: invalid valor %q: %w", raw, err)
	}

	return Valor{
		Cents:      cents,
		ExactCents: exact,
		Raw:        trimmed,
		Valid:      true,
	}, nil
}

func isSentinel(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "-", "--", "n/a", "null", "sem informação", "sem informacao", "não se aplica", "nao se aplica":
		return true
	default:
		return false
	}
}

// normalizeNumericText converts Brazilian-formatted strings (e.g. "R$ 1.234,56")
// or dot-decimal / scientific strings into canonical ASCII decimal form (+/-digits[.digits]).
func normalizeNumericText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	neg := false
	for {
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
		break
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("empty number")
	}

	// Handle scientific notation if present (e.g. 1.5e6 or 1.23E-4).
	if strings.ContainsAny(text, "eE") && !strings.ContainsRune(text, ',') {
		expanded, err := expandScientific(text)
		if err != nil {
			return "", err
		}
		if neg {
			return "-" + expanded, nil
		}
		return expanded, nil
	}

	// Brazilian format with comma decimal separator (and optional dot thousands).
	if strings.ContainsRune(text, ',') {
		if strings.Count(text, ",") > 1 {
			return "", fmt.Errorf("multiple commas")
		}
		text = strings.ReplaceAll(text, ".", "")
		text = strings.ReplaceAll(text, ",", ".")
	} else if strings.Count(text, ".") > 1 {
		// Multiple dots without comma -> Brazilian thousands grouping (e.g. "1.000.000").
		text = strings.ReplaceAll(text, ".", "")
	}

	parts := strings.Split(text, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("multiple decimal separators")
	}
	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if intPart == "" && fracPart == "" {
		return "", fmt.Errorf("missing digits")
	}
	if intPart == "" {
		intPart = "0"
	}
	if !isASCIIDigits(intPart) || (fracPart != "" && !isASCIIDigits(fracPart)) {
		return "", fmt.Errorf("non-digit characters")
	}

	if neg {
		return "-" + intPart + dotIfNonEmpty(fracPart), nil
	}
	return intPart + dotIfNonEmpty(fracPart), nil
}

func dotIfNonEmpty(frac string) string {
	if frac == "" {
		return ""
	}
	return "." + frac
}

func expandScientific(text string) (string, error) {
	idx := strings.IndexAny(text, "eE")
	mantissa := text[:idx]
	expStr := text[idx+1:]
	if mantissa == "" || expStr == "" {
		return "", fmt.Errorf("malformed exponent")
	}
	exp, err := strconv.Atoi(expStr)
	if err != nil {
		return "", err
	}
	if exp > 1000 || exp < -1000 {
		return "", fmt.Errorf("exponent out of range: %d", exp)
	}
	parts := strings.Split(mantissa, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("invalid mantissa")
	}
	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if intPart == "" {
		intPart = "0"
	}
	if !isASCIIDigits(intPart) || (fracPart != "" && !isASCIIDigits(fracPart)) {
		return "", fmt.Errorf("invalid mantissa digits")
	}
	digits := intPart + fracPart
	decimalPos := len(intPart) + exp
	if decimalPos <= 0 {
		return "0." + strings.Repeat("0", -decimalPos) + digits, nil
	}
	if decimalPos >= len(digits) {
		return digits + strings.Repeat("0", decimalPos-len(digits)), nil
	}
	return digits[:decimalPos] + "." + digits[decimalPos:], nil
}

func parseDecimalToCents(canonical string) (cents int64, exact bool, err error) {
	neg := false
	s := canonical
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}

	parts := strings.SplitN(s, ".", 2)
	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}

	// Trim trailing zeros in fractional part to check whether precision exceeds 2 decimal places.
	sigFrac := strings.TrimRight(fracPart, "0")
	if len(sigFrac) > 2 {
		return 0, false, nil
	}

	var fracVal int64
	switch len(sigFrac) {
	case 0:
		fracVal = 0
	case 1:
		fracVal = int64(sigFrac[0]-'0') * 10
	case 2:
		fracVal = int64(sigFrac[0]-'0')*10 + int64(sigFrac[1]-'0')
	}

	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		// Overflow for int64 integer part: preserve raw string without failing.
		return 0, false, nil
	}
	if intVal > (math.MaxInt64-fracVal)/100 {
		return 0, false, nil
	}
	total := intVal*100 + fracVal
	if neg {
		return -total, true, nil
	}
	return total, true, nil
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
