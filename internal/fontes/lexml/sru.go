package lexml

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Search executes an SRU searchRetrieve query against LexML Brasil and returns
// the parsed records together with the auditable coleta.Manifest.
func (c *Client) Search(ctx context.Context, params SearchParams) (*SearchResult, error) {
	if err := c.ensureReady(); err != nil {
		return nil, err
	}

	query := strings.TrimSpace(params.Query)
	if query == "" {
		return nil, fmt.Errorf("%w: query must not be empty", ErrInvalidParams)
	}
	if params.StartRecord < 0 {
		return nil, fmt.Errorf("%w: startRecord must be >= 0", ErrInvalidParams)
	}
	if params.MaximumRecords < 0 {
		return nil, fmt.Errorf("%w: maximumRecords must be >= 0", ErrInvalidParams)
	}

	rawURL, err := c.buildSearchURL(query, params)
	if err != nil {
		return nil, err
	}

	fetchOpts := cloneFetchOptions(c.fetchOptions)
	if fetchOpts.Accept == "" {
		fetchOpts.Accept = "application/xml, text/xml"
	}
	if params.CacheDays > 0 {
		fetchOpts.CacheDays = params.CacheDays
	}

	resp, err := c.httpClient.Get(ctx, rawURL, fetchOpts)
	if err != nil {
		return nil, err
	}

	result, err := parseSRUResponse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w (%s): %v", ErrUnexpectedResponse, rawURL, err)
	}
	result.SourceURL = rawURL
	result.Manifest = resp.Manifest

	if len(result.Diagnostics) > 0 && len(result.Records) == 0 {
		return nil, &DiagnosticError{
			URL:         rawURL,
			Diagnostics: result.Diagnostics,
			Manifest:    resp.Manifest,
		}
	}

	return result, nil
}

func (c *Client) buildSearchURL(query string, params SearchParams) (string, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("%w: invalid baseURL %q: %v", ErrInvalidParams, c.baseURL, err)
	}

	q := parsed.Query()
	q.Set("operation", "searchRetrieve")
	q.Set("version", DefaultSRUVersion)
	q.Set("query", query)
	if params.StartRecord > 0 {
		q.Set("startRecord", strconv.Itoa(params.StartRecord))
	}
	if params.MaximumRecords > 0 {
		q.Set("maximumRecords", strconv.Itoa(params.MaximumRecords))
	}
	if schema := strings.TrimSpace(params.RecordSchema); schema != "" {
		q.Set("recordSchema", schema)
	}
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

func parseSRUResponse(body []byte) (*SearchResult, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty payload")
	}

	decoder := xml.NewDecoder(bytes.NewReader(trimmed))
	decoder.CharsetReader = charsetReader

	root, err := nextStartElement(decoder)
	if err != nil {
		return nil, err
	}
	if root.Name.Local != "searchRetrieveResponse" {
		return nil, fmt.Errorf("unexpected root element <%s>", root.Name.Local)
	}

	result := &SearchResult{}
	for {
		tok, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "version":
				val, err := decodeText(decoder, el)
				if err != nil {
					return nil, err
				}
				result.Version = val
			case "numberOfRecords":
				val, err := decodeText(decoder, el)
				if err != nil {
					return nil, err
				}
				if val != "" {
					n, err := strconv.Atoi(val)
					if err != nil {
						return nil, fmt.Errorf("invalid numberOfRecords %q: %w", val, err)
					}
					result.NumberOfRecords = n
				}
			case "nextRecordPosition":
				val, err := decodeText(decoder, el)
				if err != nil {
					return nil, err
				}
				if val != "" {
					n, err := strconv.Atoi(val)
					if err != nil {
						return nil, fmt.Errorf("invalid nextRecordPosition %q: %w", val, err)
					}
					result.NextRecordPosition = n
				}
			case "records":
				records, err := decodeRecords(decoder, el.Name)
				if err != nil {
					return nil, err
				}
				result.Records = append(result.Records, records...)
			case "diagnostics":
				diags, err := decodeDiagnostics(decoder, el.Name)
				if err != nil {
					return nil, err
				}
				result.Diagnostics = append(result.Diagnostics, diags...)
			default:
				if err := decoder.Skip(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if el.Name == root.Name {
				return result, nil
			}
		}
	}
}

func decodeRecords(decoder *xml.Decoder, endName xml.Name) ([]Record, error) {
	var records []Record
	for {
		tok, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "record" {
				rec, err := decodeRecord(decoder, el.Name)
				if err != nil {
					return nil, err
				}
				records = append(records, rec)
			} else if err := decoder.Skip(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if el.Name == endName {
				return records, nil
			}
		}
	}
}

func decodeRecord(decoder *xml.Decoder, endName xml.Name) (Record, error) {
	var rec Record
	for {
		tok, err := decoder.Token()
		if err != nil {
			return Record{}, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "recordSchema":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Record{}, err
				}
				rec.Schema = val
			case "recordPacking":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Record{}, err
				}
				rec.Packing = val
			case "recordPosition":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Record{}, err
				}
				if val != "" {
					pos, err := strconv.Atoi(val)
					if err != nil {
						return Record{}, fmt.Errorf("invalid recordPosition %q: %w", val, err)
					}
					rec.Position = pos
				}
			case "recordData":
				if err := decodeRecordFields(decoder, el.Name, &rec); err != nil {
					return Record{}, err
				}
			default:
				if err := decoder.Skip(); err != nil {
					return Record{}, err
				}
			}
		case xml.EndElement:
			if el.Name == endName {
				if rec.URN == "" {
					for _, id := range rec.Identifiers {
						if strings.HasPrefix(strings.ToLower(id), "urn:lex:") {
							rec.URN = id
							break
						}
					}
				}
				return rec, nil
			}
		}
	}
}

func decodeRecordFields(decoder *xml.Decoder, endName xml.Name, rec *Record) error {
	for {
		tok, err := decoder.Token()
		if err != nil {
			return err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			local := strings.ToLower(el.Name.Local)
			if local == "dc" || local == "lexml" || local == "item" || local == "metadata" {
				if err := decodeRecordFields(decoder, el.Name, rec); err != nil {
					return err
				}
				continue
			}
			val, err := decodeText(decoder, el)
			if err != nil {
				return err
			}
			if val == "" {
				continue
			}
			assignRecordField(rec, local, val)
		case xml.EndElement:
			if el.Name == endName {
				return nil
			}
		}
	}
}

func assignRecordField(rec *Record, field, val string) {
	switch field {
	case "urn":
		if rec.URN == "" {
			rec.URN = val
		}
	case "title":
		if rec.Title == "" {
			rec.Title = val
		}
	case "date":
		if rec.Date == "" {
			rec.Date = val
		}
	case "type":
		rec.Types = append(rec.Types, val)
		if rec.Type == "" {
			rec.Type = val
		}
	case "description":
		if rec.Description == "" {
			rec.Description = val
		}
	case "identifier":
		rec.Identifiers = append(rec.Identifiers, val)
		if rec.Identifier == "" {
			rec.Identifier = val
		}
	case "subject":
		rec.Subjects = append(rec.Subjects, val)
	case "creator":
		rec.Creators = append(rec.Creators, val)
	case "publisher":
		if rec.Publisher == "" {
			rec.Publisher = val
		}
	case "language":
		if rec.Language == "" {
			rec.Language = val
		}
	case "source":
		if rec.Source == "" {
			rec.Source = val
		}
	case "relation":
		if rec.Relation == "" {
			rec.Relation = val
		}
	case "coverage":
		if rec.Coverage == "" {
			rec.Coverage = val
		}
	case "rights":
		if rec.Rights == "" {
			rec.Rights = val
		}
	case "tipodocumento":
		if rec.TipoDocumento == "" {
			rec.TipoDocumento = val
		}
	case "localidade":
		if rec.Localidade == "" {
			rec.Localidade = val
		}
	case "autoridade":
		if rec.Autoridade == "" {
			rec.Autoridade = val
		}
	}
}

func decodeDiagnostics(decoder *xml.Decoder, endName xml.Name) ([]Diagnostic, error) {
	var diags []Diagnostic
	for {
		tok, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if el.Name.Local == "diagnostic" {
				d, err := decodeDiagnostic(decoder, el.Name)
				if err != nil {
					return nil, err
				}
				diags = append(diags, d)
			} else if err := decoder.Skip(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if el.Name == endName {
				return diags, nil
			}
		}
	}
}

func decodeDiagnostic(decoder *xml.Decoder, endName xml.Name) (Diagnostic, error) {
	var d Diagnostic
	for {
		tok, err := decoder.Token()
		if err != nil {
			return Diagnostic{}, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(el.Name.Local) {
			case "uri":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Diagnostic{}, err
				}
				d.URI = val
			case "details":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Diagnostic{}, err
				}
				d.Details = val
			case "message":
				val, err := decodeText(decoder, el)
				if err != nil {
					return Diagnostic{}, err
				}
				d.Message = val
			default:
				if err := decoder.Skip(); err != nil {
					return Diagnostic{}, err
				}
			}
		case xml.EndElement:
			if el.Name == endName {
				return d, nil
			}
		}
	}
}

func nextStartElement(decoder *xml.Decoder) (xml.StartElement, error) {
	for {
		tok, err := decoder.Token()
		if err != nil {
			return xml.StartElement{}, err
		}
		if el, ok := tok.(xml.StartElement); ok {
			return el, nil
		}
	}
}

func decodeText(decoder *xml.Decoder, _ xml.StartElement) (string, error) {
	var b strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			b.Write(t)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToUpper(strings.TrimSpace(charset)) {
	case "ISO-8859-1", "LATIN1", "LATIN-1", "ISO_8859-1":
		return &latin1Reader{r: input}, nil
	default:
		return nil, fmt.Errorf("unsupported XML charset %q", charset)
	}
}

type latin1Reader struct {
	r   io.Reader
	buf bytes.Buffer
}

func (l *latin1Reader) Read(p []byte) (int, error) {
	if l.buf.Len() == 0 {
		raw := make([]byte, 1024)
		n, err := l.r.Read(raw)
		if n > 0 {
			var utf8Buf [utf8.UTFMax]byte
			for _, b := range raw[:n] {
				size := utf8.EncodeRune(utf8Buf[:], rune(b))
				l.buf.Write(utf8Buf[:size])
			}
		}
		if err != nil && l.buf.Len() == 0 {
			return 0, err
		}
	}
	return l.buf.Read(p)
}
