package tces

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrInvalidMoney indicates a string could not be parsed as a monetary amount in BRL centavos.
var ErrInvalidMoney = errors.New("tces: invalid monetary value")

// ParseCentavos parses a Brazilian or dot-decimal monetary string into exact
// integer centavos (1/100 BRL) without floating-point intermediates.
//
// Supported formats include:
//   - Brazilian decimal comma with optional dot thousands: "1.234,56", "R$ 10,5", "-R$ 50,00"
//   - Dot decimal when no comma is present and at most one dot appears: "1234.56", "0.99"
//   - Multiple dots without comma as integer thousands: "1.234.567"
//   - Plain integers: "100"
//
// If more than 2 fractional digits are present, non-zero digits beyond the
// second decimal place cause half-away-from-zero rounding only if not strictly
// forbidden — here ParseCentavos rounds half-away-from-zero to nearest centavo
// when sub-centavo digits exist.
func ParseCentavos(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%w: empty input", ErrInvalidMoney)
	}

	neg := false
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
		if s[0] == '-' {
			neg = !neg
			s = s[1:]
			continue
		}
		if s[0] == '+' {
			s = s[1:]
			continue
		}
		if strings.HasPrefix(strings.ToUpper(s), "R$") {
			s = s[2:]
			continue
		}
		break
	}

	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}

	var intPartStr, fracPartStr string
	if commaIdx := strings.IndexByte(s, ','); commaIdx >= 0 {
		intPartStr = s[:commaIdx]
		fracPartStr = s[commaIdx+1:]
		if strings.IndexByte(fracPartStr, ',') >= 0 || strings.IndexByte(fracPartStr, '.') >= 0 {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
	} else {
		switch strings.Count(s, ".") {
		case 0:
			intPartStr = s
		case 1:
			dotIdx := strings.IndexByte(s, '.')
			intPartStr = s[:dotIdx]
			fracPartStr = s[dotIdx+1:]
		default:
			intPartStr = s
		}
	}

	var intPart int64
	var hasDigits bool
	for i := 0; i < len(intPartStr); i++ {
		ch := intPartStr[i]
		if ch == '.' || ch == ' ' {
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
		}
		hasDigits = true
		d := int64(ch - '0')
		if intPart > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
		}
		intPart = intPart*10 + d
	}

	var fracPart int64
	var roundUp bool
	if fracPartStr != "" {
		for i := 0; i < len(fracPartStr); i++ {
			ch := fracPartStr[i]
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
			}
			hasDigits = true
			d := int64(ch - '0')
			switch i {
			case 0:
				fracPart += d * 10
			case 1:
				fracPart += d
			case 2:
				if d >= 5 {
					roundUp = true
				}
			}
		}
	}

	if !hasDigits {
		return 0, fmt.Errorf("%w: %q", ErrInvalidMoney, raw)
	}
	if intPart > (math.MaxInt64-100)/100 {
		return 0, fmt.Errorf("%w: overflow %q", ErrInvalidMoney, raw)
	}
	cents := intPart*100 + fracPart
	if roundUp {
		cents++
	}
	if neg {
		return -cents, nil
	}
	return cents, nil
}

// ParseOptionalCentavos parses raw into centavos, treating empty strings and
// common null placeholders ("-", "NULL", "N/A") as absent (0, false, nil).
func ParseOptionalCentavos(raw string) (int64, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false, nil
	}
	switch strings.ToUpper(trimmed) {
	case "-", "--", "NULL", "N/A", "NA":
		return 0, false, nil
	}
	cents, err := ParseCentavos(trimmed)
	if err != nil {
		return 0, false, err
	}
	return cents, true, nil
}
