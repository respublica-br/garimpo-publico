package identificadores

import (
	"strings"
	"unicode"
)

// NormalizeName normalizes a person or organization name for deterministic
// blocking and search. It folds Portuguese and common Latin diacritics to ASCII,
// uppercases letters, replaces punctuation and non-alphanumeric separators with
// single ASCII spaces, and trims leading/trailing whitespace.
//
// Normalized names must never be used as a standalone entity-join key.
func NormalizeName(s string) string {
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s))
	needSpace := false

	for _, r := range s {
		// Skip combining diacritical marks (handles NFD-decomposed UTF-8).
		if unicode.Is(unicode.Mn, r) {
			continue
		}

		if folded, ok := foldLatinToASCII(r); ok {
			if needSpace && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(folded)
			needSpace = false
			continue
		}

		if r >= 'a' && r <= 'z' {
			r = r - 'a' + 'A'
		}

		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if needSpace && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			needSpace = false
		} else if b.Len() > 0 {
			needSpace = true
		}
	}

	return b.String()
}

func foldLatinToASCII(r rune) (string, bool) {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä', 'Å', 'á', 'à', 'â', 'ã', 'ä', 'å':
		return "A", true
	case 'Æ', 'æ':
		return "AE", true
	case 'Ç', 'ç', 'Ć', 'ć', 'Č', 'č':
		return "C", true
	case 'Ď', 'ď', 'Đ', 'đ', 'Ð', 'ð':
		return "D", true
	case 'É', 'È', 'Ê', 'Ë', 'é', 'è', 'ê', 'ë', 'Ě', 'ě':
		return "E", true
	case 'Í', 'Ì', 'Î', 'Ï', 'í', 'ì', 'î', 'ï':
		return "I", true
	case 'Ł', 'ł':
		return "L", true
	case 'Ñ', 'ñ', 'Ń', 'ń', 'Ň', 'ň':
		return "N", true
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö', 'Ø', 'ó', 'ò', 'ô', 'õ', 'ö', 'ø':
		return "O", true
	case 'Œ', 'œ':
		return "OE", true
	case 'Ř', 'ř':
		return "R", true
	case 'Ś', 'ś', 'Š', 'š':
		return "S", true
	case 'ß':
		return "SS", true
	case 'Ť', 'ť':
		return "T", true
	case 'Ú', 'Ù', 'Û', 'Ü', 'ú', 'ù', 'û', 'ü', 'Ů', 'ů':
		return "U", true
	case 'Ý', 'Ÿ', 'ý', 'ÿ':
		return "Y", true
	case 'Ź', 'ź', 'Ż', 'ż', 'Ž', 'ž':
		return "Z", true
	default:
		return "", false
	}
}
