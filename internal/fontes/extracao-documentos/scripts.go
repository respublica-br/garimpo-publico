package extracaodocumentos

import (
	"sort"
	"unicode"
)

var priorityScripts = []struct {
	name  string
	table *unicode.RangeTable
}{
	{"Latin", unicode.Latin},
	{"Cyrillic", unicode.Cyrillic},
	{"Greek", unicode.Greek},
	{"Arabic", unicode.Arabic},
	{"Hebrew", unicode.Hebrew},
	{"Han", unicode.Han},
	{"Hiragana", unicode.Hiragana},
	{"Katakana", unicode.Katakana},
	{"Hangul", unicode.Hangul},
}

// DetectScripts returns the sorted list of non-Common, non-Inherited Unicode
// script names present in text (e.g., ["Latin"] or ["Cyrillic", "Latin"]).
func DetectScripts(text string) []string {
	if text == "" {
		return nil
	}

	seen := make(map[string]struct{}, 4)

	for _, r := range text {
		if r < 0x80 {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				seen["Latin"] = struct{}{}
			}
			continue
		}

		matched := false
		for _, ps := range priorityScripts {
			if unicode.Is(ps.table, r) {
				seen[ps.name] = struct{}{}
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		if unicode.Is(unicode.Common, r) || unicode.Is(unicode.Inherited, r) {
			continue
		}

		for name, table := range unicode.Scripts {
			if name == "Common" || name == "Inherited" {
				continue
			}
			if _, ok := seen[name]; ok {
				if unicode.Is(table, r) {
					break
				}
				continue
			}
			if unicode.Is(table, r) {
				seen[name] = struct{}{}
				break
			}
		}
	}

	if len(seen) == 0 {
		return nil
	}

	scripts := make([]string, 0, len(seen))
	for name := range seen {
		scripts = append(scripts, name)
	}
	sort.Strings(scripts)
	return scripts
}
