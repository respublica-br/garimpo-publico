package transporte

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

func isSentinelValue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "--", "---",
		"sem informação", "sem informacao",
		"não informado", "nao informado",
		"não se aplica", "nao se aplica",
		"n/a", "na", "null", "none", "nil",
		"#nulo", "#nulo#", "#ne", "#ne#",
		"nan", "nd":
		return true
	default:
		return false
	}
}

func cleanValue(s string) string {
	trimmed := strings.TrimSpace(s)
	if isSentinelValue(trimmed) {
		return ""
	}
	return trimmed
}

// normalizeCPFCNPJ preserves masked CPFs/CNPJs with masked=true (never
// fabricating missing digits) and strips standard punctuation from unmasked
// documents.
func normalizeCPFCNPJ(raw string) (doc string, masked bool) {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return "", false
	}
	if isMaskedDocument(cleaned) {
		return cleaned, true
	}

	var b strings.Builder
	b.Grow(len(cleaned))
	for i := 0; i < len(cleaned); i++ {
		ch := cleaned[i]
		switch {
		case ch >= '0' && ch <= '9':
			b.WriteByte(ch)
		case ch >= 'a' && ch <= 'z':
			b.WriteByte(ch - ('a' - 'A'))
		case ch >= 'A' && ch <= 'Z':
			b.WriteByte(ch)
		case ch == '.' || ch == '/' || ch == '-' || ch == ' ':
			continue
		default:
			return cleaned, false
		}
	}
	if b.Len() == 0 {
		return "", false
	}
	return b.String(), false
}

func isMaskedDocument(s string) bool {
	if strings.ContainsAny(s, "*•●?#") {
		return true
	}
	hasX := false
	nonSep := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '.' || ch == '-' || ch == '/' || ch == ' ' {
			continue
		}
		nonSep++
		if ch == 'X' || ch == 'x' {
			hasX = true
		} else if ch < '0' || ch > '9' {
			return false
		}
	}
	return hasX && (nonSep == 11 || nonSep == 14)
}

func normalizeMatricula(raw string) string {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return ""
	}
	return strings.ToUpper(cleaned)
}

func normalizeMatriculaKey(raw string) string {
	s := normalizeMatricula(raw)
	if s == "" {
		return ""
	}
	return strings.NewReplacer("-", "", " ", "").Replace(s)
}

func normalizeMunicipioIBGE(raw string) string {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return ""
	}
	// Strip float export artifacts like "3550308.0" or "3550308.00".
	if dotIdx := strings.IndexByte(cleaned, '.'); dotIdx > 0 {
		frac := cleaned[dotIdx+1:]
		allZero := len(frac) > 0
		for i := 0; i < len(frac); i++ {
			if frac[i] != '0' {
				allZero = false
				break
			}
		}
		if allZero {
			cleaned = cleaned[:dotIdx]
		}
	}
	digits := sanitizeDigits(cleaned)
	if digits == "" || strings.Trim(digits, "0") == "" {
		return ""
	}
	return digits
}

func normalizeUF(raw string) string {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return ""
	}
	return strings.ToUpper(cleaned)
}

func normalizeBR(raw string) string {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return ""
	}
	upper := strings.ToUpper(cleaned)
	upper = strings.TrimPrefix(upper, "BR-")
	upper = strings.TrimPrefix(upper, "BR ")
	upper = strings.TrimPrefix(upper, "BR")
	upper = strings.TrimSpace(upper)
	digits := sanitizeDigits(upper)
	if digits != "" && digits == upper {
		n, err := strconv.Atoi(digits)
		if err == nil {
			return strconv.Itoa(n)
		}
	}
	return upper
}

func normalizeDecimalString(raw string) string {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return ""
	}
	// Convert Brazilian decimal comma (e.g. "-23,5505" or "123,4") when there
	// is no dot or when dots act as thousands separators before a comma.
	if strings.Contains(cleaned, ",") {
		if strings.Contains(cleaned, ".") {
			cleaned = strings.ReplaceAll(cleaned, ".", "")
		}
		cleaned = strings.ReplaceAll(cleaned, ",", ".")
	}
	return cleaned
}

func parseIntFlexible(raw string) (int, bool) {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return 0, false
	}
	// Strip trailing ".0" / ",0" float export artifacts.
	for _, sep := range []byte{'.', ','} {
		if idx := strings.LastIndexByte(cleaned, sep); idx > 0 {
			frac := cleaned[idx+1:]
			if len(frac) > 0 && strings.Trim(frac, "0") == "" {
				// Only strip if it looks like a decimal fraction (1-2 zeros), not thousands like "1.000".
				if len(frac) <= 2 {
					cleaned = cleaned[:idx]
				}
			}
		}
	}
	// Strip thousands separators (e.g. "12.345" or "12,345").
	noSep := strings.NewReplacer(".", "", ",", "", " ", "").Replace(cleaned)
	n, err := strconv.Atoi(noSep)
	if err != nil {
		return 0, false
	}
	return n, true
}

var dateLayouts = []string{
	"2006-01-02",
	"02/01/2006",
	"02-01-2006",
	"2006/01/02",
	time.RFC3339,
	time.RFC3339Nano,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05-07:00",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04",
	"02/01/2006 15:04:05",
	"02/01/2006 15:04",
	"20060102",
}

func normalizeDate(raw string) (iso, orig string) {
	cleaned := cleanValue(raw)
	if cleaned == "" {
		return "", ""
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, cleaned); err == nil {
			return t.Format("2006-01-02"), cleaned
		}
	}
	return "", cleaned
}

func sanitizeDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func normalizeKey(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		r = stripPortugueseAccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func stripPortugueseAccent(r rune) rune {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä':
		return 'A'
	case 'É', 'È', 'Ê', 'Ë':
		return 'E'
	case 'Í', 'Ì', 'Î', 'Ï':
		return 'I'
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
		return 'O'
	case 'Ú', 'Ù', 'Û', 'Ü':
		return 'U'
	case 'Ç':
		return 'C'
	case 'Ñ':
		return 'N'
	default:
		return r
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func matchesDocFilter(filter, value string, masked bool) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	if masked {
		return strings.EqualFold(f, strings.TrimSpace(value))
	}
	fNorm, fMasked := normalizeCPFCNPJ(f)
	if fMasked {
		return false
	}
	return fNorm != "" && strings.EqualFold(fNorm, value)
}

func matchesIBGEFilter(filter, value string) bool {
	if strings.TrimSpace(filter) == "" {
		return true
	}
	f := normalizeMunicipioIBGE(filter)
	return f != "" && f == value
}

func matchesFoldFilter(filter, value string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	return strings.EqualFold(f, strings.TrimSpace(value))
}

func matchesContainsFoldFilter(filter, value string) bool {
	f := strings.TrimSpace(filter)
	if f == "" {
		return true
	}
	return strings.Contains(normalizeKey(value), normalizeKey(f))
}
