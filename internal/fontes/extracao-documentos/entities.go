package extracaodocumentos

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

// MonetaryValue represents a Brazilian monetary amount parsed from text with
// exact integer cents (Centavos) to prevent floating-point rounding errors.
type MonetaryValue struct {
	Raw      string `json:"raw"`
	Centavos int64  `json:"centavos"`
}

// DateBR represents a Brazilian date parsed from text and normalized to ISO-8601.
type DateBR struct {
	Raw string `json:"raw"`
	ISO string `json:"iso"`
}

// Entities holds deterministic administrative entities extracted from text.
type Entities struct {
	CNPJs   []identificadores.CNPJ `json:"cnpjs,omitempty"`
	CPFs    []identificadores.CPF  `json:"cpfs,omitempty"`
	CNJs    []identificadores.CNJ  `json:"cnjs,omitempty"`
	Valores []MonetaryValue        `json:"valores,omitempty"`
	Datas   []DateBR               `json:"datas,omitempty"`
}

var (
	cnpjRegex = regexp.MustCompile(
		`[0-9A-Za-z]{2}\.[0-9A-Za-z]{3}\.[0-9A-Za-z]{3}/[0-9A-Za-z]{4}-[0-9]{2}` +
			`|[0-9A-Za-z]{8}/[0-9A-Za-z]{4}-[0-9]{2}` +
			`|[0-9A-Za-z]{12}[0-9]{2}`,
	)

	cpfRegex = regexp.MustCompile(
		`[0-9]{3}\.[0-9]{3}\.[0-9]{3}-[0-9]{2}` +
			`|[0-9]{9}-[0-9]{2}` +
			`|[0-9]{11}`,
	)

	cnjRegex = regexp.MustCompile(
		`[0-9]{7}-[0-9]{2}\.[0-9]{4}\.[0-9]\.[0-9]{2}\.[0-9]{4}` +
			`|[0-9]{20}`,
	)

	// Matches R$ amounts with optional leading/inner negative sign and optional scale words.
	brlPrefixedRegex = regexp.MustCompile(
		`(?i)(?:-R\$|R\$\s*-?)\s*(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,6}))?(?:\s+(milh(?:ão|ões|ao|oes)|bilh(?:ão|ões|ao|oes)|mil)\b)?`,
	)

	// Matches "<amount> [scale] reais" without an R$ prefix.
	brlSuffixedRegex = regexp.MustCompile(
		`(?i)(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,6}))?(?:\s+(milh(?:ão|ões|ao|oes)|bilh(?:ão|ões|ao|oes)|mil))?\s+reais\b`,
	)

	dateNumericRegex = regexp.MustCompile(`\b(\d{1,2})([/.-])(\d{1,2})([/.-])(\d{4})\b`)

	dateTextualRegex = regexp.MustCompile(
		`(?i)\b(\d{1,2})(?:º|°)?\s+de\s+(janeiro|fevereiro|mar[çc]o|abril|maio|junho|julho|agosto|setembro|outubro|novembro|dezembro)\s+de\s+(\d{4})\b`,
	)
)

var ptMonthMap = map[string]int{
	"janeiro":   1,
	"fevereiro": 2,
	"março":     3,
	"marco":     3,
	"abril":     4,
	"maio":      5,
	"junho":     6,
	"julho":     7,
	"agosto":    8,
	"setembro":  9,
	"outubro":   10,
	"novembro":  11,
	"dezembro":  12,
}

// ExtractEntities deterministically extracts validated CNPJs (via
// identificadores.ParseFullCNPJ), CPFs, CNJ judicial process numbers, BRL
// monetary values in integer centavos, and Brazilian dates from administrative text.
// Results in each slice are deduplicated by canonical value, preserving first-seen order.
func ExtractEntities(text string) Entities {
	if text == "" {
		return Entities{}
	}
	return Entities{
		CNPJs:   extractValidCNPJs(text),
		CPFs:    extractValidCPFs(text),
		CNJs:    extractValidCNJs(text),
		Valores: extractMonetaryValues(text),
		Datas:   extractDatesBR(text),
	}
}

func extractValidCNPJs(text string) []identificadores.CNPJ {
	indices := cnpjRegex.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return nil
	}

	seen := make(map[identificadores.CNPJ]struct{}, len(indices))
	var out []identificadores.CNPJ

	for _, loc := range indices {
		start, end := loc[0], loc[1]
		raw := text[start:end]
		isPlain := len(raw) == 14 && !strings.ContainsAny(raw, "./-")

		if !validIdentBoundary(text, start, end, isPlain) {
			continue
		}

		cnpj, err := identificadores.ParseFullCNPJ(raw)
		if err != nil {
			continue
		}
		if _, exists := seen[cnpj]; exists {
			continue
		}
		seen[cnpj] = struct{}{}
		out = append(out, cnpj)
	}
	return out
}

func extractValidCPFs(text string) []identificadores.CPF {
	indices := cpfRegex.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return nil
	}

	seen := make(map[identificadores.CPF]struct{}, len(indices))
	var out []identificadores.CPF

	for _, loc := range indices {
		start, end := loc[0], loc[1]
		raw := text[start:end]
		isPlain := len(raw) == 11 && !strings.ContainsAny(raw, ".-")

		if !validIdentBoundary(text, start, end, isPlain) {
			continue
		}

		cpf, err := identificadores.ParseCPF(raw)
		if err != nil {
			continue
		}
		if _, exists := seen[cpf]; exists {
			continue
		}
		seen[cpf] = struct{}{}
		out = append(out, cpf)
	}
	return out
}

func extractValidCNJs(text string) []identificadores.CNJ {
	indices := cnjRegex.FindAllStringIndex(text, -1)
	if len(indices) == 0 {
		return nil
	}

	seen := make(map[identificadores.CNJ]struct{}, len(indices))
	var out []identificadores.CNJ

	for _, loc := range indices {
		start, end := loc[0], loc[1]
		raw := text[start:end]
		isPlain := len(raw) == 20 && !strings.ContainsAny(raw, ".-")

		if !validIdentBoundary(text, start, end, isPlain) {
			continue
		}

		cnj, err := identificadores.ParseCNJ(raw)
		if err != nil {
			continue
		}
		if _, exists := seen[cnj]; exists {
			continue
		}
		seen[cnj] = struct{}{}
		out = append(out, cnj)
	}
	return out
}

type spanMatch[T any] struct {
	start int
	end   int
	value T
}

func extractMonetaryValues(text string) []MonetaryValue {
	var matches []spanMatch[MonetaryValue]

	for _, sub := range brlPrefixedRegex.FindAllStringSubmatchIndex(text, -1) {
		start, end := sub[0], sub[1]
		if !validMoneyBoundary(text, start, end) {
			continue
		}
		raw := text[start:end]
		intPart := subGroup(text, sub[2], sub[3])
		fracPart := subGroup(text, sub[4], sub[5])
		scaleWord := subGroup(text, sub[6], sub[7])

		if scaleWord == "" && len(fracPart) > 2 {
			continue
		}
		neg := strings.HasPrefix(raw, "-") || strings.Contains(raw[:min(len(raw), 6)], "-")
		centavos, ok := computeCentavos(neg, intPart, fracPart, scaleWord)
		if !ok {
			continue
		}
		matches = append(matches, spanMatch[MonetaryValue]{
			start: start,
			end:   end,
			value: MonetaryValue{Raw: strings.TrimSpace(raw), Centavos: centavos},
		})
	}

	for _, sub := range brlSuffixedRegex.FindAllStringSubmatchIndex(text, -1) {
		start, end := sub[0], sub[1]
		if overlapsAny(matches, start, end) || !validMoneyBoundary(text, start, end) {
			continue
		}
		raw := text[start:end]
		intPart := subGroup(text, sub[2], sub[3])
		fracPart := subGroup(text, sub[4], sub[5])
		scaleWord := subGroup(text, sub[6], sub[7])

		if scaleWord == "" && len(fracPart) > 2 {
			continue
		}
		centavos, ok := computeCentavos(false, intPart, fracPart, scaleWord)
		if !ok {
			continue
		}
		matches = append(matches, spanMatch[MonetaryValue]{
			start: start,
			end:   end,
			value: MonetaryValue{Raw: strings.TrimSpace(raw), Centavos: centavos},
		})
	}

	if len(matches) == 0 {
		return nil
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].start < matches[j].start
	})

	seen := make(map[int64]struct{}, len(matches))
	out := make([]MonetaryValue, 0, len(matches))
	for _, m := range matches {
		if _, exists := seen[m.value.Centavos]; exists {
			continue
		}
		seen[m.value.Centavos] = struct{}{}
		out = append(out, m.value)
	}
	return out
}

func computeCentavos(negative bool, intStr, fracStr, scaleWord string) (int64, bool) {
	cleanInt := strings.ReplaceAll(intStr, ".", "")
	intVal, err := strconv.ParseInt(cleanInt, 10, 64)
	if err != nil {
		return 0, false
	}

	var mult int64 = 1
	switch strings.ToLower(strings.TrimSpace(scaleWord)) {
	case "":
		mult = 1
	case "mil":
		mult = 1_000
	case "milhão", "milhões", "milhao", "milhoes":
		mult = 1_000_000
	case "bilhão", "bilhões", "bilhao", "bilhoes":
		mult = 1_000_000_000
	default:
		return 0, false
	}

	centavosPerUnit := int64(100) * mult
	if intVal > math.MaxInt64/centavosPerUnit {
		return 0, false
	}
	total := intVal * centavosPerUnit

	if fracStr != "" {
		place := centavosPerUnit / 10
		for i := 0; i < len(fracStr); i++ {
			if place == 0 {
				return 0, false
			}
			d := int64(fracStr[i] - '0')
			add := d * place
			if total > math.MaxInt64-add {
				return 0, false
			}
			total += add
			place /= 10
		}
	}

	if negative {
		total = -total
	}
	return total, true
}

func extractDatesBR(text string) []DateBR {
	var matches []spanMatch[DateBR]

	for _, sub := range dateNumericRegex.FindAllStringSubmatchIndex(text, -1) {
		start, end := sub[0], sub[1]
		if !validDateBoundary(text, start, end) {
			continue
		}
		sep1 := subGroup(text, sub[4], sub[5])
		sep2 := subGroup(text, sub[8], sub[9])
		if sep1 != sep2 {
			continue
		}

		day, err1 := strconv.Atoi(subGroup(text, sub[2], sub[3]))
		month, err2 := strconv.Atoi(subGroup(text, sub[6], sub[7]))
		year, err3 := strconv.Atoi(subGroup(text, sub[10], sub[11]))
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}

		iso, ok := formatValidBRDate(day, month, year)
		if !ok {
			continue
		}
		matches = append(matches, spanMatch[DateBR]{
			start: start,
			end:   end,
			value: DateBR{Raw: text[start:end], ISO: iso},
		})
	}

	for _, sub := range dateTextualRegex.FindAllStringSubmatchIndex(text, -1) {
		start, end := sub[0], sub[1]
		if !validDateBoundary(text, start, end) {
			continue
		}
		day, err1 := strconv.Atoi(subGroup(text, sub[2], sub[3]))
		monthName := strings.ToLower(subGroup(text, sub[4], sub[5]))
		month, okMonth := ptMonthMap[monthName]
		year, err2 := strconv.Atoi(subGroup(text, sub[6], sub[7]))
		if err1 != nil || !okMonth || err2 != nil {
			continue
		}

		iso, ok := formatValidBRDate(day, month, year)
		if !ok {
			continue
		}
		matches = append(matches, spanMatch[DateBR]{
			start: start,
			end:   end,
			value: DateBR{Raw: text[start:end], ISO: iso},
		})
	}

	if len(matches) == 0 {
		return nil
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].start < matches[j].start
	})

	seen := make(map[string]struct{}, len(matches))
	out := make([]DateBR, 0, len(matches))
	for _, m := range matches {
		if _, exists := seen[m.value.ISO]; exists {
			continue
		}
		seen[m.value.ISO] = struct{}{}
		out = append(out, m.value)
	}
	return out
}

func formatValidBRDate(day, month, year int) (string, bool) {
	if year < 1900 || year > 2100 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || int(t.Month()) != month || t.Day() != day {
		return "", false
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day), true
}

func validIdentBoundary(text string, start, end int, isPlain bool) bool {
	if start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsDigit(prev) || unicode.IsLetter(prev) {
			return false
		}
		if isPlain && (prev == '/' || prev == '-' || prev == '.' || prev == ',') {
			return false
		}
	}
	if end < len(text) {
		next, size := utf8.DecodeRuneInString(text[end:])
		if unicode.IsDigit(next) || unicode.IsLetter(next) {
			return false
		}
		if isPlain {
			if next == '/' || next == '-' {
				return false
			}
			if (next == '.' || next == ',') && followedByAlnum(text[end+size:]) {
				return false
			}
		}
	}
	return true
}

func validMoneyBoundary(text string, start, end int) bool {
	if start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsDigit(prev) || unicode.IsLetter(prev) {
			return false
		}
	}
	if end < len(text) {
		next, size := utf8.DecodeRuneInString(text[end:])
		if unicode.IsDigit(next) || unicode.IsLetter(next) {
			return false
		}
		if (next == ',' || next == '.') && followedByAlnum(text[end+size:]) {
			return false
		}
	}
	return true
}

func validDateBoundary(text string, start, end int) bool {
	if start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if unicode.IsDigit(prev) || unicode.IsLetter(prev) || prev == '/' || prev == '-' || prev == '.' {
			return false
		}
	}
	if end < len(text) {
		next, size := utf8.DecodeRuneInString(text[end:])
		if unicode.IsDigit(next) || unicode.IsLetter(next) || next == '/' || next == '-' {
			return false
		}
		if next == '.' && followedByAlnum(text[end+size:]) {
			return false
		}
	}
	return true
}

func followedByAlnum(rest string) bool {
	if rest == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsDigit(r) || unicode.IsLetter(r)
}

func overlapsAny[T any](matches []spanMatch[T], start, end int) bool {
	for _, m := range matches {
		if start < m.end && end > m.start {
			return true
		}
	}
	return false
}

func subGroup(text string, start, end int) string {
	if start < 0 || end < 0 || start > end {
		return ""
	}
	return text[start:end]
}
