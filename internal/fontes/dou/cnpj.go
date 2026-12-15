package dou

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var cnpjCandidateRegexp = regexp.MustCompile(
	`[0-9A-Za-z]{2}\.[0-9A-Za-z]{3}\.[0-9A-Za-z]{3}/[0-9A-Za-z]{4}-[0-9]{2}` +
		`|[0-9]{8}/[0-9]{4}-[0-9]{2}` +
		`|[0-9]{14}`,
)

// CleanCNPJ strips CNPJ punctuation ('.', '/', '-'), trims whitespace, and
// normalizes letters to uppercase ASCII.
func CleanCNPJ(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == '.' || c == '/' || c == '-' {
			continue
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// ExtractCNPJs deterministically extracts unique 14-character CNPJs from text
// using regex matching, boundary checks, and punctuation cleaning, preserving
// first-seen order.
func ExtractCNPJs(text string) []string {
	if text == "" {
		return nil
	}

	indices := cnpjCandidateRegexp.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(indices))
	var out []string

	for _, loc := range indices {
		start, end := loc[0], loc[1]
		raw := text[start:end]
		isPlain := len(raw) == 14 && !strings.ContainsAny(raw, "./-")

		if !validCNPJBoundary(text, start, end, isPlain) {
			continue
		}

		cleaned := CleanCNPJ(raw)
		if len(cleaned) != 14 || !hasASCIIDigit(cleaned) {
			continue
		}

		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		out = append(out, cleaned)
	}

	return out
}

func validCNPJBoundary(text string, start, end int, isPlain bool) bool {
	if start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsDigit(prev) || unicode.IsLetter(prev) {
			return false
		}
		if isPlain && (prev == '/' || prev == '-' || prev == '.') {
			return false
		}
	}
	if end < len(text) {
		next, _ := utf8.DecodeRuneInString(text[end:])
		if unicode.IsDigit(next) || unicode.IsLetter(next) {
			return false
		}
		if isPlain && (next == '/' || next == '-') {
			return false
		}
	}
	return true
}

func hasASCIIDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}
