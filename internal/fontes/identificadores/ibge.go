package identificadores

import "strings"

// IBGE represents a validated 7-digit IBGE Brazilian municipality code
// (UUNNNND).
type IBGE string

var ibgeUFCodes = map[string]string{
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

// ParseIBGE validates and normalizes a 7-digit IBGE municipality code.
//
// It requires exactly 7 ASCII digits (6-digit DATASUS codes and proprietary
// RFB/TSE codes are rejected), a valid 2-digit UF prefix, a non-zero
// municipality sequence (positions 3..6 != "0000"), and a valid IBGE modulo-10
// check digit (or one of the official historical IBGE exceptions).
func ParseIBGE(raw string) (IBGE, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmpty
	}

	if len(trimmed) != 7 || !allASCIIDigits(trimmed) {
		return "", ErrInvalidIBGE
	}

	if _, ok := ibgeUFCodes[trimmed[:2]]; !ok {
		return "", ErrInvalidIBGE
	}

	if trimmed[2:6] == "0000" {
		return "", ErrInvalidIBGE
	}

	if _, ok := ibgeCheckDigitExceptions[trimmed]; !ok {
		if int(trimmed[6]-'0') != ibgeCheckDigit(trimmed[:6]) {
			return "", ErrInvalidIBGE
		}
	}

	return IBGE(trimmed), nil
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

// String returns the 7-digit IBGE municipality code.
func (m IBGE) String() string {
	return string(m)
}

// IsZero reports whether the IBGE code is empty.
func (m IBGE) IsZero() bool {
	return m == ""
}

// UFCode returns the 2-digit IBGE state code (positions 1..2).
func (m IBGE) UFCode() string {
	if len(m) != 7 {
		return ""
	}
	return string(m[:2])
}

// UF returns the 2-letter Brazilian state abbreviation (e.g., "SP", "DF").
func (m IBGE) UF() string {
	if len(m) != 7 {
		return ""
	}
	return ibgeUFCodes[string(m[:2])]
}

// Code6 returns the 6-digit prefix used by legacy systems such as DATASUS.
func (m IBGE) Code6() string {
	if len(m) != 7 {
		return ""
	}
	return string(m[:6])
}
