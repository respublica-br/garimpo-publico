package identificadores

import (
	"regexp"
	"strings"

	"git.sr.ht/~paemuri/brdoc/v5"
)

var (
	cnpjRootPlainRegexp     = regexp.MustCompile(`^[0-9A-Z]{8}$`)
	cnpjRootFormattedRegexp = regexp.MustCompile(`^[0-9A-Z]{2}\.[0-9A-Z]{3}\.[0-9A-Z]{3}$`)
)

// CNPJ represents a normalized Brazilian CNPJ identifier in uppercase ASCII
// without punctuation: either a 14-character full CNPJ (numeric or
// alphanumeric per IN RFB 2.119/2022) or an 8-character CNPJ root (raiz/base).
type CNPJ string

// CNPJRoot represents a normalized 8-character Brazilian CNPJ root (raiz/base)
// in uppercase ASCII without punctuation.
type CNPJRoot string

// ParseCNPJ validates and normalizes a CNPJ string, accepting:
//   - 14-character numeric or alphanumeric CNPJs (formatted or unformatted),
//     validated against IN RFB 2.119/2022 via brdoc.IsCNPJ;
//   - 8-character numeric or alphanumeric CNPJ roots (formatted "XX.XXX.XXX"
//     or unformatted "XXXXXXXX"), including "00000000" (e.g., Banco do Brasil).
func ParseCNPJ(raw string) (CNPJ, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmpty
	}

	upper := strings.ToUpper(trimmed)

	if root, ok := parseRootString(upper); ok {
		return CNPJ(root), nil
	}

	if !brdoc.IsCNPJ(upper) {
		return "", ErrInvalidCNPJ
	}

	return CNPJ(stripPunctuation(upper)), nil
}

// ParseFullCNPJ validates and normalizes a complete 14-character numeric or
// alphanumeric CNPJ. Unlike ParseCNPJ, 8-character roots are rejected.
func ParseFullCNPJ(raw string) (CNPJ, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmpty
	}

	upper := strings.ToUpper(trimmed)
	if !brdoc.IsCNPJ(upper) {
		return "", ErrInvalidCNPJ
	}

	return CNPJ(stripPunctuation(upper)), nil
}

// ParseCNPJRoot validates and normalizes an 8-character CNPJ root (numeric or
// alphanumeric, formatted "XX.XXX.XXX" or unformatted "XXXXXXXX").
func ParseCNPJRoot(raw string) (CNPJRoot, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrEmpty
	}

	upper := strings.ToUpper(trimmed)
	root, ok := parseRootString(upper)
	if !ok {
		return "", ErrInvalidCNPJ
	}
	return root, nil
}

func parseRootString(upper string) (CNPJRoot, bool) {
	if !cnpjRootPlainRegexp.MatchString(upper) && !cnpjRootFormattedRegexp.MatchString(upper) {
		return "", false
	}
	return CNPJRoot(strings.ReplaceAll(upper, ".", "")), true
}

func stripPunctuation(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '.' && c != '/' && c != '-' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// String returns the normalized unformatted CNPJ (14 or 8 characters).
func (c CNPJ) String() string {
	return string(c)
}

// IsZero reports whether the CNPJ is empty.
func (c CNPJ) IsZero() bool {
	return c == ""
}

// IsRoot reports whether the value holds only an 8-character CNPJ root.
func (c CNPJ) IsRoot() bool {
	return len(c) == 8
}

// IsFull reports whether the value holds a complete 14-character CNPJ.
func (c CNPJ) IsFull() bool {
	return len(c) == 14
}

// Root returns the 8-character CNPJ root, or empty if c is zero.
func (c CNPJ) Root() CNPJRoot {
	if len(c) < 8 {
		return ""
	}
	return CNPJRoot(c[:8])
}

// Order returns the 4-character branch/establishment order (positions 9..12) for
// a full 14-character CNPJ, or empty for a root or zero value.
func (c CNPJ) Order() string {
	if len(c) != 14 {
		return ""
	}
	return string(c[8:12])
}

// CheckDigits returns the 2-digit check suffix for a full 14-character CNPJ,
// or empty for a root or zero value.
func (c CNPJ) CheckDigits() string {
	if len(c) != 14 {
		return ""
	}
	return string(c[12:14])
}

// IsMatriz reports whether c is a full CNPJ with establishment order "0001".
func (c CNPJ) IsMatriz() bool {
	return len(c) == 14 && c[8:12] == "0001"
}

// IsAlphanumeric reports whether c contains any ASCII letter A-Z.
func (c CNPJ) IsAlphanumeric() bool {
	return hasASCIILetter(string(c))
}

// Formatted returns the CNPJ with standard Receita Federal punctuation
// ("XX.XXX.XXX/XXXX-XX" for 14 characters, "XX.XXX.XXX" for 8 characters).
func (c CNPJ) Formatted() string {
	switch len(c) {
	case 14:
		s := string(c)
		return s[:2] + "." + s[2:5] + "." + s[5:8] + "/" + s[8:12] + "-" + s[12:14]
	case 8:
		return CNPJRoot(c).Formatted()
	default:
		return string(c)
	}
}

// String returns the normalized unformatted 8-character CNPJ root.
func (r CNPJRoot) String() string {
	return string(r)
}

// IsZero reports whether the CNPJ root is empty.
func (r CNPJRoot) IsZero() bool {
	return r == ""
}

// IsAlphanumeric reports whether r contains any ASCII letter A-Z.
func (r CNPJRoot) IsAlphanumeric() bool {
	return hasASCIILetter(string(r))
}

// Formatted returns the root formatted as "XX.XXX.XXX".
func (r CNPJRoot) Formatted() string {
	if len(r) != 8 {
		return string(r)
	}
	s := string(r)
	return s[:2] + "." + s[2:5] + "." + s[5:8]
}

func hasASCIILetter(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			return true
		}
	}
	return false
}
