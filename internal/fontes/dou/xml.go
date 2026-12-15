package dou

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	scriptBlockRegexp = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	styleBlockRegexp  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	identificaPRegexp = regexp.MustCompile(`(?is)<p\b[^>]*class=["']?identifica["']?[^>]*>(.*?)</p>`)
)

// ParseXML streams DOU <article> elements from r, invoking fn for each parsed
// Article. Parsing stops immediately if fn returns a non-nil error.
func ParseXML(r io.Reader, fn func(Article) error) error {
	if r == nil {
		return ErrNilReader
	}
	if fn == nil {
		return ErrNilCallback
	}

	dec := xml.NewDecoder(r)
	dec.CharsetReader = charsetReader

	checkedRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("dou: decode XML: %w", err)
		}

		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}

		if !checkedRoot {
			checkedRoot = true
			if strings.EqualFold(se.Name.Local, "html") {
				return ErrUnexpectedHTML
			}
		}

		if strings.EqualFold(se.Name.Local, "article") {
			var raw rawArticle
			if err := dec.DecodeElement(&raw, &se); err != nil {
				return fmt.Errorf("dou: decode article: %w", err)
			}
			art := raw.toArticle()
			if err := fn(art); err != nil {
				return err
			}
		}
	}
}

// ParseXMLAll parses all DOU <article> elements from r into a slice.
func ParseXMLAll(r io.Reader) ([]Article, error) {
	var articles []Article
	err := ParseXML(r, func(a Article) error {
		articles = append(articles, a)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return articles, nil
}

type rawArticle struct {
	// Official INLABS <article> attributes.
	AttrID            string `xml:"id,attr"`
	AttrName          string `xml:"name,attr"`
	AttrIDOficio      string `xml:"idOficio,attr"`
	AttrIDMateria     string `xml:"idMateria,attr"`
	AttrPubName       string `xml:"pubName,attr"`
	AttrArtType       string `xml:"artType,attr"`
	AttrPubDate       string `xml:"pubDate,attr"`
	AttrArtCategory   string `xml:"artCategory,attr"`
	AttrNumberPage    string `xml:"numberPage,attr"`
	AttrPDFPage       string `xml:"pdfPage,attr"`
	AttrEditionNumber string `xml:"editionNumber,attr"`

	// Child-element fallbacks for simplified or alternative XML representations.
	ElemID            string `xml:"id"`
	ElemIDOficio      string `xml:"idOficio"`
	ElemIDMateria     string `xml:"idMateria"`
	ElemPubName       string `xml:"pubName"`
	ElemArtType       string `xml:"artType"`
	ElemPubDate       string `xml:"pubDate"`
	ElemArtCategory   string `xml:"artCategory"`
	ElemNumberPage    string `xml:"numberPage"`
	ElemPDFPage       string `xml:"pdfPage"`
	ElemEditionNumber string `xml:"editionNumber"`

	ElemIdentifica rawHTMLField `xml:"Identifica"`
	ElemData       rawHTMLField `xml:"Data"`
	ElemEmenta     rawHTMLField `xml:"Ementa"`
	ElemTitulo     rawHTMLField `xml:"Titulo"`
	ElemSubTitulo  rawHTMLField `xml:"SubTitulo"`
	ElemTexto      rawHTMLField `xml:"Texto"`

	Body rawBody `xml:"body"`
}

type rawBody struct {
	Identifica rawHTMLField `xml:"Identifica"`
	Data       rawHTMLField `xml:"Data"`
	Ementa     rawHTMLField `xml:"Ementa"`
	Titulo     rawHTMLField `xml:"Titulo"`
	SubTitulo  rawHTMLField `xml:"SubTitulo"`
	Texto      rawHTMLField `xml:"Texto"`
}

type rawHTMLField struct {
	Value string
}

func (f *rawHTMLField) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var charBuf strings.Builder
	var htmlBuf strings.Builder
	hasChild := false
	depth := 1

	for depth > 0 {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			hasChild = true
			depth++
			htmlBuf.WriteByte('<')
			htmlBuf.WriteString(t.Name.Local)
			for _, attr := range t.Attr {
				htmlBuf.WriteByte(' ')
				htmlBuf.WriteString(attr.Name.Local)
				htmlBuf.WriteString(`="`)
				htmlBuf.WriteString(html.EscapeString(attr.Value))
				htmlBuf.WriteByte('"')
			}
			htmlBuf.WriteByte('>')
		case xml.EndElement:
			depth--
			if depth > 0 {
				htmlBuf.WriteString("</")
				htmlBuf.WriteString(t.Name.Local)
				htmlBuf.WriteByte('>')
			}
		case xml.CharData:
			charBuf.Write(t)
			htmlBuf.Write(t)
		}
	}

	if hasChild {
		f.Value = strings.TrimSpace(htmlBuf.String())
	} else {
		f.Value = strings.TrimSpace(charBuf.String())
	}
	return nil
}

func (r rawArticle) toArticle() Article {
	rawSection := strings.ToUpper(strings.TrimSpace(firstNonEmpty(r.AttrPubName, r.ElemPubName)))
	rawPubDate := firstNonEmpty(r.AttrPubDate, r.ElemPubDate)
	bodyHTML := strings.TrimSpace(firstNonEmpty(r.Body.Texto.Value, r.ElemTexto.Value))
	bodyText := CleanHTMLText(bodyHTML)

	rawIdentifica := firstNonEmpty(r.Body.Identifica.Value, r.ElemIdentifica.Value)
	identifica := CleanHTMLText(rawIdentifica)
	if identifica == "" && bodyHTML != "" {
		if m := identificaPRegexp.FindStringSubmatch(bodyHTML); len(m) == 2 {
			identifica = CleanHTMLText(m[1])
		}
	}
	if identifica == "" {
		identifica = strings.TrimSpace(r.AttrName)
	}

	actDate := CleanHTMLText(firstNonEmpty(r.Body.Data.Value, r.ElemData.Value))
	ementa := CleanHTMLText(firstNonEmpty(r.Body.Ementa.Value, r.ElemEmenta.Value))
	title := CleanHTMLText(firstNonEmpty(r.Body.Titulo.Value, r.ElemTitulo.Value))
	subtitle := CleanHTMLText(firstNonEmpty(r.Body.SubTitulo.Value, r.ElemSubTitulo.Value))

	art := Article{
		ID:         strings.TrimSpace(firstNonEmpty(r.AttrID, r.ElemID)),
		IDOficio:   strings.TrimSpace(firstNonEmpty(r.AttrIDOficio, r.ElemIDOficio)),
		IDMateria:  strings.TrimSpace(firstNonEmpty(r.AttrIDMateria, r.ElemIDMateria)),
		Section:    Section(rawSection),
		PubDate:    normalizePubDate(rawPubDate),
		Edition:    strings.TrimSpace(firstNonEmpty(r.AttrEditionNumber, r.ElemEditionNumber)),
		Page:       strings.TrimSpace(firstNonEmpty(r.AttrNumberPage, r.ElemNumberPage)),
		PDFPage:    strings.TrimSpace(firstNonEmpty(r.AttrPDFPage, r.ElemPDFPage)),
		Organ:      strings.TrimSpace(firstNonEmpty(r.AttrArtCategory, r.ElemArtCategory)),
		ActType:    strings.TrimSpace(firstNonEmpty(r.AttrArtType, r.ElemArtType)),
		Identifica: identifica,
		ActDate:    actDate,
		Ementa:     ementa,
		Title:      title,
		Subtitle:   subtitle,
		BodyHTML:   bodyHTML,
		BodyText:   bodyText,
	}

	combined := strings.Join([]string{art.Identifica, art.Ementa, art.Title, art.Subtitle, art.BodyText}, "\n")
	art.CNPJs = ExtractCNPJs(combined)
	return art
}

// CleanHTMLText strips HTML tags, decodes HTML entities, and normalizes
// whitespace into clean plain text while preserving block-level line breaks.
func CleanHTMLText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	s = scriptBlockRegexp.ReplaceAllString(s, " ")
	s = styleBlockRegexp.ReplaceAllString(s, " ")

	var b strings.Builder
	b.Grow(len(s))

	for i := 0; i < len(s); {
		if s[i] == '<' {
			end := findTagEnd(s, i+1)
			if end != -1 && looksLikeTag(s[i+1:end]) {
				tagName := extractTagName(s[i+1 : end])
				if isBlockTag(tagName) {
					b.WriteByte('\n')
				} else if tagName == "td" || tagName == "th" {
					b.WriteByte(' ')
				}
				i = end + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}

	unescaped := html.UnescapeString(b.String())
	unescaped = strings.ReplaceAll(unescaped, "\u00a0", " ")
	unescaped = strings.ReplaceAll(unescaped, "\r\n", "\n")
	unescaped = strings.ReplaceAll(unescaped, "\r", "\n")

	lines := strings.Split(unescaped, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		cleaned = append(cleaned, strings.Join(fields, " "))
	}
	return strings.Join(cleaned, "\n")
}

func findTagEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == '<' {
			return -1
		}
		if s[i] == '>' {
			return i
		}
	}
	return -1
}

func looksLikeTag(inner string) bool {
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" {
		return false
	}
	c := trimmed[0]
	if c == '/' {
		if len(trimmed) < 2 {
			return false
		}
		c = trimmed[1]
	}
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '!' || c == '?'
}

func extractTagName(inner string) string {
	trimmed := strings.TrimSpace(inner)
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

func isBlockTag(name string) bool {
	switch name {
	case "p", "div", "br", "li", "ul", "ol", "tr", "table", "thead", "tbody", "tfoot",
		"h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "hr",
		"section", "article", "header", "footer":
		return true
	default:
		return false
	}
}

func normalizePubDate(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	for _, layout := range []string{"02/01/2006", "2006-01-02", "02-01-2006", "20060102"} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return trimmed
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8":
		return input, nil
	case "iso-8859-1", "latin1", "latin-1", "windows-1252":
		return &latin1Reader{r: input}, nil
	default:
		return nil, fmt.Errorf("dou: unsupported XML charset %q", charset)
	}
}

var win1252Extras = map[byte]rune{
	0x80: '€', 0x82: '‚', 0x83: 'ƒ', 0x84: '„', 0x85: '…', 0x86: '†', 0x87: '‡',
	0x88: 'ˆ', 0x89: '‰', 0x8A: 'Š', 0x8B: '‹', 0x8C: 'Œ', 0x8E: 'Ž',
	0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”', 0x95: '•', 0x96: '–', 0x97: '—',
	0x98: '˜', 0x99: '™', 0x9A: 'š', 0x9B: '›', 0x9C: 'œ', 0x9E: 'ž', 0x9F: 'Ÿ',
}

type latin1Reader struct {
	r       io.Reader
	pending bytes.Buffer
	buf     [4096]byte
}

func (l *latin1Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if l.pending.Len() == 0 {
		n, err := l.r.Read(l.buf[:])
		if n > 0 {
			var tmp [utf8.UTFMax]byte
			for _, b := range l.buf[:n] {
				if b < 0x80 {
					l.pending.WriteByte(b)
					continue
				}
				r := rune(b)
				if mapped, ok := win1252Extras[b]; ok {
					r = mapped
				}
				rn := utf8.EncodeRune(tmp[:], r)
				l.pending.Write(tmp[:rn])
			}
		}
		if l.pending.Len() == 0 {
			return 0, err
		}
		nCopied, _ := l.pending.Read(p)
		if err == io.EOF && l.pending.Len() > 0 {
			return nCopied, nil
		}
		return nCopied, err
	}
	return l.pending.Read(p)
}
