package cep

import (
	"fmt"
	"strings"
	"unicode"
)

// Normalize validates and normalizes a Brazilian CEP into 8 ASCII digits
// (e.g., "01001-000" -> "01001000", "01.001-000" -> "01001000").
//
// Only ASCII digits and common formatting separators ('-', '.', and spaces) are
// permitted; any other character causes ErrInvalidCEP.
func Normalize(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmptyCEP
	}

	var buf [8]byte
	n := 0
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			if n >= 8 {
				return "", fmt.Errorf("%w: expected 8 digits in %q", ErrInvalidCEP, raw)
			}
			buf[n] = byte(r)
			n++
			continue
		}
		if r == '-' || r == '.' || unicode.IsSpace(r) {
			continue
		}
		return "", fmt.Errorf("%w: unexpected character %q in %q", ErrInvalidCEP, r, raw)
	}

	if n != 8 {
		return "", fmt.Errorf("%w: expected 8 digits, got %d in %q", ErrInvalidCEP, n, raw)
	}

	return string(buf[:]), nil
}

// Validate checks whether raw is a valid 8-digit Brazilian CEP.
func Validate(raw string) error {
	_, err := Normalize(raw)
	return err
}

// IsValid reports whether raw is a valid 8-digit Brazilian CEP.
func IsValid(raw string) bool {
	return Validate(raw) == nil
}

// Format validates raw and formats it as XXXXX-XXX (e.g., "01001-000").
func Format(raw string) (string, error) {
	norm, err := Normalize(raw)
	if err != nil {
		return "", err
	}
	return norm[:5] + "-" + norm[5:], nil
}
