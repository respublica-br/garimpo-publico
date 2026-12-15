package senado

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RawNumber unmarshals a JSON number or string without going through float64.
type RawNumber string

// UnmarshalJSON implements json.Unmarshaler for RawNumber.
func (r *RawNumber) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*r = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*r = RawNumber(strings.TrimSpace(s))
		return nil
	}
	// Reject booleans, objects, and arrays.
	if trimmed[0] == '{' || trimmed[0] == '[' || bytes.Equal(trimmed, []byte("true")) || bytes.Equal(trimmed, []byte("false")) {
		return fmt.Errorf("senado: invalid monetary value %s", string(trimmed))
	}
	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return fmt.Errorf("senado: invalid monetary number %s: %w", string(trimmed), err)
	}
	*r = RawNumber(num.String())
	return nil
}

// parseCents converts a decimal monetary string into exact integer cents (int64)
// without any float64 conversion, preserving negative values (estornos).
// When brazilian is true, "." is stripped as thousands separator and "," is
// treated as the decimal separator.
func parseCents(raw string, brazilian bool) (int64, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, fmt.Errorf("senado: empty monetary value")
	}

	neg := false
	switch text[0] {
	case '-':
		neg = true
		text = text[1:]
	case '+':
		text = text[1:]
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, fmt.Errorf("senado: invalid monetary value %q", raw)
	}

	if brazilian {
		text = strings.ReplaceAll(text, ".", "")
		text = strings.ReplaceAll(text, ",", ".")
	}

	// Reject scientific notation or non-numeric characters explicitly.
	parts := strings.Split(text, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("senado: invalid monetary value %q", raw)
	}

	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
	}
	if intPart == "" && fracPart == "" {
		return 0, fmt.Errorf("senado: invalid monetary value %q", raw)
	}
	if intPart == "" {
		intPart = "0"
	}

	if !isASCIIDigits(intPart) || (fracPart != "" && !isASCIIDigits(fracPart)) {
		return 0, fmt.Errorf("senado: invalid monetary value %q", raw)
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
		// Allow trailing zeros beyond 2 decimal places, reject sub-cent precision.
		for i := 2; i < len(fracPart); i++ {
			if fracPart[i] != '0' {
				return 0, fmt.Errorf("senado: sub-cent precision in %q", raw)
			}
		}
		fracVal = int64(fracPart[0]-'0')*10 + int64(fracPart[1]-'0')
	}

	intVal, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("senado: monetary overflow %q: %w", raw, err)
	}

	if intVal > (math.MaxInt64-fracVal)/100 {
		return 0, fmt.Errorf("senado: monetary overflow %q", raw)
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
