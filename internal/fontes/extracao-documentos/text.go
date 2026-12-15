package extracaodocumentos

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	htmlCommentRegexp  = regexp.MustCompile(`(?is)<!--.*?-->`)
	htmlScriptRegexp   = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	htmlStyleRegexp    = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	htmlNoScriptRegexp = regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript>`)
	htmlSVGRegexp      = regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg>`)
)

// ExtractTXT validates UTF-8 plain text (stripping an optional UTF-8 BOM) and
// normalizes line endings and outer whitespace.
func ExtractTXT(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	trimmed := bytes.TrimPrefix(data, utf8BOM)
	if !isValidPlainText(trimmed) {
		return "", ErrInvalidEncoding
	}
	return normalizeExtractedText(string(trimmed)), nil
}

// ExtractHTML strips HTML tags, script/style/comment blocks, decodes HTML
// entities, and normalizes whitespace while preserving block-level line breaks.
func ExtractHTML(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	trimmed := bytes.TrimPrefix(data, utf8BOM)
	if !utf8.Valid(trimmed) {
		return "", ErrInvalidEncoding
	}

	s := string(trimmed)
	s = htmlCommentRegexp.ReplaceAllString(s, " ")
	s = htmlScriptRegexp.ReplaceAllString(s, " ")
	s = htmlStyleRegexp.ReplaceAllString(s, " ")
	s = htmlNoScriptRegexp.ReplaceAllString(s, " ")
	s = htmlSVGRegexp.ReplaceAllString(s, " ")

	var out strings.Builder
	out.Grow(len(s))

	var textRun strings.Builder
	var lastWasExplicitBreak bool
	for i := 0; i < len(s); {
		if s[i] == '<' {
			end := findHTMLTagEnd(s, i+1)
			if end != -1 && looksLikeHTMLTag(s[i+1:end]) {
				text := html.UnescapeString(textRun.String())
				textRun.Reset()
				if strings.TrimSpace(text) != "" {
					out.WriteString(text)
					lastWasExplicitBreak = false
				} else if text != "" {
					out.WriteByte(' ')
				}

				inside := s[i+1 : end]
				tagName := extractHTMLTagName(inside)
				isClosing := strings.HasPrefix(strings.TrimSpace(inside), "/")
				if tagName == "br" || tagName == "hr" {
					out.WriteByte('\n')
					lastWasExplicitBreak = true
				} else if isClosing && isHTMLBlockTag(tagName) {
					if !lastWasExplicitBreak {
						out.WriteByte('\n')
						lastWasExplicitBreak = true
					}
				} else if isHTMLBlockTag(tagName) || tagName == "td" || tagName == "th" || tagName == "dt" || tagName == "dd" {
					out.WriteByte(' ')
				}
				i = end + 1
				continue
			}
		}
		// HTML source line breaks are whitespace unless explicitly broken by tags.
		if s[i] == '\n' || s[i] == '\r' {
			textRun.WriteByte(' ')
		} else {
			textRun.WriteByte(s[i])
		}
		i++
	}
	if textRun.Len() > 0 {
		out.WriteString(html.UnescapeString(textRun.String()))
	}

	return normalizeExtractedText(out.String()), nil
}

func findHTMLTagEnd(s string, start int) int {
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

func looksLikeHTMLTag(inside string) bool {
	trimmed := strings.TrimSpace(inside)
	if trimmed == "" {
		return false
	}
	c := trimmed[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '/' || c == '!' || c == '?'
}

func extractHTMLTagName(inside string) string {
	trimmed := strings.TrimSpace(inside)
	trimmed = strings.TrimPrefix(trimmed, "/")
	trimmed = strings.TrimSpace(trimmed)

	end := 0
	for end < len(trimmed) {
		c := trimmed[end]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' {
			break
		}
		end++
	}
	return strings.ToLower(trimmed[:end])
}

func isHTMLBlockTag(tag string) bool {
	switch tag {
	case "title", "p", "div", "br", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6",
		"section", "article", "header", "footer", "nav", "aside", "blockquote",
		"pre", "hr", "table", "ul", "ol", "figure", "figcaption":
		return true
	default:
		return false
	}
}

func normalizeExtractedText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\u00a0", " ")

	lines := strings.Split(s, "\n")
	cleaned := make([]string, 0, len(lines))
	blankRun := 0

	for _, line := range lines {
		norm := collapseHorizontalSpaces(line)
		if norm == "" {
			if len(cleaned) > 0 && blankRun == 0 {
				cleaned = append(cleaned, "")
				blankRun++
			}
			continue
		}
		blankRun = 0
		cleaned = append(cleaned, norm)
	}

	for len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
		cleaned = cleaned[:len(cleaned)-1]
	}

	return strings.Join(cleaned, "\n")
}

func collapseHorizontalSpaces(line string) string {
	var b strings.Builder
	b.Grow(len(line))

	inSpace := false
	for _, r := range line {
		if r == ' ' || r == '\t' || r == '\f' || r == '\v' {
			if b.Len() > 0 {
				inSpace = true
			}
			continue
		}
		if inSpace {
			b.WriteByte(' ')
			inSpace = false
		}
		b.WriteRune(r)
	}
	return b.String()
}
