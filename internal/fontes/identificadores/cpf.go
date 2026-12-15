package identificadores

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"git.sr.ht/~paemuri/brdoc/v5"
)

// CPFStatus classifies the validation outcome of a raw CPF input.
type CPFStatus uint8

const (
	// CPFValid indicates a valid 11-digit CPF.
	CPFValid CPFStatus = iota
	// CPFEmpty indicates an empty or whitespace-only input.
	CPFEmpty
	// CPFMasked indicates a partially or fully masked CPF (e.g., "***123456**").
	CPFMasked
	// CPFSentinel indicates a public-dataset placeholder such as "-4" or "#NULO#".
	CPFSentinel
	// CPFInvalid indicates a malformed CPF, repeated digits, or bad check digits.
	CPFInvalid
)

// String returns a human-readable label for the CPF classification status.
func (s CPFStatus) String() string {
	switch s {
	case CPFValid:
		return "valid"
	case CPFEmpty:
		return "empty"
	case CPFMasked:
		return "masked"
	case CPFSentinel:
		return "sentinel"
	case CPFInvalid:
		return "invalid"
	default:
		return "unknown"
	}
}

// CPF represents a validated, normalized 11-digit Brazilian CPF without
// punctuation.
type CPF string

// ParseCPF validates and normalizes a CPF string.
//
// It classifies and rejects empty inputs (ErrEmpty), masked CPFs such as
// "***123456**" or "XXX.123.456-XX" (ErrMaskedCPF), source sentinels such as
// "-4" or "#NULO#" (ErrSentinelCPF), and malformed or check-digit-invalid
// CPFs (ErrInvalidCPF). It never invents or completes masked digits.
func ParseCPF(raw string) (CPF, error) {
	cpf, _, err := ClassifyCPF(raw)
	return cpf, err
}

// ClassifyCPF parses raw and returns both the normalized CPF (when valid) and
// its explicit CPFStatus classification alongside the matching sentinel error.
func ClassifyCPF(raw string) (CPF, CPFStatus, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", CPFEmpty, ErrEmpty
	}

	if isSentinelCPF(trimmed) {
		return "", CPFSentinel, ErrSentinelCPF
	}

	if isMaskedCPF(trimmed) {
		return "", CPFMasked, ErrMaskedCPF
	}

	if !brdoc.IsCPF(trimmed) {
		return "", CPFInvalid, ErrInvalidCPF
	}

	return CPF(stripPunctuation(trimmed)), CPFValid, nil
}

func isSentinelCPF(trimmed string) bool {
	switch strings.ToUpper(trimmed) {
	case "-1", "-3", "-4", "#NULO", "#NULO#", "#NE", "#NE#":
		return true
	default:
		return false
	}
}

func isMaskedCPF(trimmed string) bool {
	if strings.ContainsAny(trimmed, "*•●?#") {
		return true
	}

	// Detect 'X'/'x'-masked CPFs such as "XXX.123.456-XX" or "XXX123456XX"
	// without falsely classifying arbitrary non-CPF words like "alex".
	hasX := false
	nonSep := 0
	for _, r := range trimmed {
		switch {
		case r == '.' || r == '-' || r == ' ':
			continue
		case r == 'x' || r == 'X':
			hasX = true
			nonSep++
		case r >= '0' && r <= '9':
			nonSep++
		default:
			return false
		}
	}
	return hasX && nonSep == 11
}

// String returns the normalized 11-digit CPF without punctuation.
func (c CPF) String() string {
	return string(c)
}

// IsZero reports whether the CPF is empty.
func (c CPF) IsZero() bool {
	return c == ""
}

// Formatted returns the CPF formatted as "XXX.XXX.XXX-XX".
func (c CPF) Formatted() string {
	if len(c) != 11 {
		return string(c)
	}
	s := string(c)
	return s[:3] + "." + s[3:6] + "." + s[6:9] + "-" + s[9:11]
}

// Masked returns a publication-safe masked representation ("***.XXX.XXX-**")
// preserving only the 6 middle digits, matching the Receita Federal / CGU convention.
func (c CPF) Masked() string {
	if len(c) != 11 {
		return ""
	}
	s := string(c)
	return "***." + s[3:6] + "." + s[6:9] + "-**"
}

// NamespacedKey derives a deterministic SHA-256 hex digest over
// "<namespace>:<cpf>" so callers can join or deduplicate records without
// exposing the raw CPF. Returns empty if c is zero.
func (c CPF) NamespacedKey(namespace string) string {
	if c == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(namespace + ":" + string(c)))
	return hex.EncodeToString(sum[:])
}
