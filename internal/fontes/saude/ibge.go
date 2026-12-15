package saude

import (
	"fmt"
	"strings"
)

var ufCodeToSigla = map[string]string{
	"11": "RO",
	"12": "AC",
	"13": "AM",
	"14": "RR",
	"15": "PA",
	"16": "AP",
	"17": "TO",
	"21": "MA",
	"22": "PI",
	"23": "CE",
	"24": "RN",
	"25": "PB",
	"26": "PE",
	"27": "AL",
	"28": "SE",
	"29": "BA",
	"31": "MG",
	"32": "ES",
	"33": "RJ",
	"35": "SP",
	"41": "PR",
	"42": "SC",
	"43": "RS",
	"50": "MS",
	"51": "MT",
	"52": "GO",
	"53": "DF",
}

var ufSiglaToCode = func() map[string]string {
	m := make(map[string]string, len(ufCodeToSigla))
	for code, sigla := range ufCodeToSigla {
		m[sigla] = code
	}
	return m
}()

// Historical official IBGE municipality codes whose 7th digit diverges from the
// standard modulo-10 formula due to legacy territorial renumbering.
var ibgeCheckDigitExceptions = map[string]struct{}{
	"2201919": {},
	"2201988": {},
	"2202251": {},
	"2611533": {},
	"3117836": {},
	"3152131": {},
	"4305871": {},
	"5203939": {},
	"5203962": {},
}

// NormalizeUF accepts a 2-letter Brazilian state abbreviation (e.g. "SP") or a
// 2-digit IBGE state code (e.g. "35") and returns (code, sigla).
func NormalizeUF(uf string) (code string, sigla string, err error) {
	trimmed := strings.ToUpper(strings.TrimSpace(uf))
	if trimmed == "" {
		return "", "", ErrInvalidUF
	}
	if s, ok := ufCodeToSigla[trimmed]; ok {
		return trimmed, s, nil
	}
	if c, ok := ufSiglaToCode[trimmed]; ok {
		return c, trimmed, nil
	}
	return "", "", fmt.Errorf("%w: %q", ErrInvalidUF, uf)
}

// NormalizeIBGE validates a 6-digit DATASUS or 7-digit IBGE municipality code
// and returns both representations without fabricating a check digit when only
// 6 digits are supplied.
func NormalizeIBGE(raw string) (code6 string, code7 string, err error) {
	trimmed := strings.TrimSpace(raw)
	if (len(trimmed) != 6 && len(trimmed) != 7) || !allASCIIDigits(trimmed) {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidIBGE, raw)
	}
	if _, ok := ufCodeToSigla[trimmed[:2]]; !ok {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidIBGE, raw)
	}
	if trimmed[2:6] == "0000" {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidIBGE, raw)
	}
	if len(trimmed) == 6 {
		return trimmed, "", nil
	}
	if _, ok := ibgeCheckDigitExceptions[trimmed]; !ok {
		if int(trimmed[6]-'0') != ibgeCheckDigit(trimmed[:6]) {
			return "", "", fmt.Errorf("%w: %q", ErrInvalidIBGE, raw)
		}
	}
	return trimmed[:6], trimmed, nil
}

// IBGE7To6 converts a validated 7-digit IBGE municipality code into its 6-digit
// DATASUS prefix.
func IBGE7To6(code7 string) (string, error) {
	c6, c7, err := NormalizeIBGE(code7)
	if err != nil {
		return "", err
	}
	if c7 == "" {
		return "", fmt.Errorf("%w: expected 7 digits, got %q", ErrInvalidIBGE, code7)
	}
	return c6, nil
}

// NormalizeCNES validates and zero-pads a CNES establishment code to 7 digits.
func NormalizeCNES(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 7 || !allASCIIDigits(trimmed) {
		return "", fmt.Errorf("%w: %q", ErrInvalidCNES, raw)
	}
	allZero := true
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != '0' {
			allZero = false
			break
		}
	}
	if allZero {
		return "", fmt.Errorf("%w: %q", ErrInvalidCNES, raw)
	}
	if len(trimmed) < 7 {
		return strings.Repeat("0", 7-len(trimmed)) + trimmed, nil
	}
	return trimmed, nil
}

func ibgeCheckDigit(prefix6 string) int {
	sum := 0
	for i := 0; i < 6; i++ {
		d := int(prefix6[i] - '0')
		if i%2 == 1 {
			d *= 2
			if d >= 10 {
				d = d/10 + d%10
			}
		}
		sum += d
	}
	rem := sum % 10
	if rem == 0 {
		return 0
	}
	return 10 - rem
}

func allASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
