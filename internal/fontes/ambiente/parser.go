package ambiente

import (
	"archive/zip"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

// ParseAutosInfracao streams AutoInfracao records from r, automatically
// detecting CSV or JSON (including GeoJSON FeatureCollection and CKAN wrappers).
// If orgao is non-empty it must be valid ("IBAMA" or "ICMBIO") and acts as the
// default agency when rows do not include an agency column.
func ParseAutosInfracao(r io.Reader, orgao Orgao, fn func(AutoInfracao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return parseAutosInfracaoStream(r, normOrgao, "", nil, fn)
}

// ParseAutosInfracaoCSV streams AutoInfracao records directly from a CSV reader.
func ParseAutosInfracaoCSV(r io.Reader, orgao Orgao, fn func(AutoInfracao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return streamCSVAutos(r, normOrgao, "", nil, fn)
}

// ParseAutosInfracaoJSON streams AutoInfracao records directly from a JSON reader.
func ParseAutosInfracaoJSON(r io.Reader, orgao Orgao, fn func(AutoInfracao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return streamJSONAutos(r, normOrgao, "", nil, fn)
}

// ParseAreasEmbargadas streams AreaEmbargada records from r, automatically
// detecting CSV or JSON (including GeoJSON FeatureCollection and CKAN wrappers).
func ParseAreasEmbargadas(r io.Reader, orgao Orgao, fn func(AreaEmbargada) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return parseAreasEmbargadasStream(r, normOrgao, "", nil, fn)
}

// ParseAreasEmbargadasCSV streams AreaEmbargada records directly from a CSV reader.
func ParseAreasEmbargadasCSV(r io.Reader, orgao Orgao, fn func(AreaEmbargada) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return streamCSVEmbargos(r, normOrgao, "", nil, fn)
}

// ParseAreasEmbargadasJSON streams AreaEmbargada records directly from a JSON reader.
func ParseAreasEmbargadasJSON(r io.Reader, orgao Orgao, fn func(AreaEmbargada) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	normOrgao, err := normalizeOptionalOrgao(orgao)
	if err != nil {
		return err
	}
	return streamJSONEmbargos(r, normOrgao, "", nil, fn)
}

func normalizeOptionalOrgao(orgao Orgao) (Orgao, error) {
	if strings.TrimSpace(string(orgao)) == "" {
		return "", nil
	}
	return ParseOrgao(string(orgao))
}

type streamFormat uint8

const (
	formatCSV streamFormat = iota
	formatJSON
)

func detectStreamFormat(r io.Reader) (io.Reader, streamFormat, error) {
	br := bufio.NewReaderSize(r, 32*1024)

	// Skip UTF-8 BOM if present.
	if bom, err := br.Peek(3); err == nil && bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}

	// Skip leading ASCII whitespace so JSON detection works on indented payloads.
	for {
		b, err := br.Peek(1)
		if len(b) == 0 {
			if err == io.EOF {
				return nil, formatCSV, fmt.Errorf("%w: empty payload", ErrUnsupportedFormat)
			}
			return nil, formatCSV, fmt.Errorf("%w: read payload: %v", ErrUnsupportedFormat, err)
		}
		if b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n' {
			_, _ = br.Discard(1)
			continue
		}
		if b[0] == '<' {
			sample, _ := br.Peek(64)
			if looksLikeHTML(sample) {
				return nil, formatCSV, fmt.Errorf("%w: unexpected HTML payload", coleta.ErrUnexpectedHTML)
			}
		}
		if b[0] == '[' || b[0] == '{' {
			return br, formatJSON, nil
		}
		return br, formatCSV, nil
	}
}

func parseAutosInfracaoStream(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AutoInfracao) error) error {
	stream, format, err := detectStreamFormat(r)
	if err != nil {
		return err
	}
	if format == formatJSON {
		return streamJSONAutos(stream, orgao, sourceURL, manifest, fn)
	}
	return streamCSVAutos(stream, orgao, sourceURL, manifest, fn)
}

func parseAreasEmbargadasStream(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AreaEmbargada) error) error {
	stream, format, err := detectStreamFormat(r)
	if err != nil {
		return err
	}
	if format == formatJSON {
		return streamJSONEmbargos(stream, orgao, sourceURL, manifest, fn)
	}
	return streamCSVEmbargos(stream, orgao, sourceURL, manifest, fn)
}

func streamCSVAutos(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AutoInfracao) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		item, err := mapToAutoInfracao(row, orgao, sourceURL, rowIdx)
		if err != nil {
			return err
		}
		if manifest != nil {
			item.Manifest = *manifest
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func streamJSONAutos(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AutoInfracao) error) error {
	rowIdx := 0
	return streamJSONRecords(r, func(src fieldSource, _, _, _ string) error {
		rowIdx++
		item, err := mapToAutoInfracao(src, orgao, sourceURL, rowIdx)
		if err != nil {
			return err
		}
		if manifest != nil {
			item.Manifest = *manifest
		}
		return fn(item)
	})
}

func streamCSVEmbargos(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AreaEmbargada) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++
		item, err := mapToAreaEmbargada(row, orgao, sourceURL, rowIdx, "", "", "")
		if err != nil {
			return err
		}
		if manifest != nil {
			item.Manifest = *manifest
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func streamJSONEmbargos(r io.Reader, orgao Orgao, sourceURL string, manifest *coleta.Manifest, fn func(AreaEmbargada) error) error {
	rowIdx := 0
	return streamJSONRecords(r, func(src fieldSource, geom, ptLat, ptLon string) error {
		rowIdx++
		item, err := mapToAreaEmbargada(src, orgao, sourceURL, rowIdx, geom, ptLat, ptLon)
		if err != nil {
			return err
		}
		if manifest != nil {
			item.Manifest = *manifest
		}
		return fn(item)
	})
}

func streamBytesOrZIP(body []byte, parseEntry func(io.Reader) error) error {
	if len(body) >= 4 && bytes.Equal(body[:4], []byte{0x50, 0x4b, 0x03, 0x04}) {
		zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return fmt.Errorf("%w: open ZIP archive: %v", ErrUnsupportedFormat, err)
		}
		var entries []*zip.File
		for _, f := range zr.File {
			if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") {
				continue
			}
			ext := strings.ToLower(path.Ext(f.Name))
			switch ext {
			case ".csv", ".txt", ".json", ".geojson":
				entries = append(entries, f)
			}
		}
		if len(entries) == 0 {
			return ErrNoDataEntry
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Name < entries[j].Name
		})
		for _, entry := range entries {
			rc, err := entry.Open()
			if err != nil {
				return fmt.Errorf("%w: open ZIP entry %q: %v", ErrUnsupportedFormat, entry.Name, err)
			}
			err = parseEntry(rc)
			closeErr := rc.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return fmt.Errorf("%w: close ZIP entry %q: %v", ErrUnsupportedFormat, entry.Name, closeErr)
			}
		}
		return nil
	}
	return parseEntry(bytes.NewReader(body))
}

var htmlPrefixes = [][]byte{
	[]byte("<!doctype"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
	[]byte("<title"),
	[]byte("<script"),
	[]byte("<style"),
	[]byte("<div"),
	[]byte("<span"),
	[]byte("<p>"),
	[]byte("<h1"),
	[]byte("<!--"),
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := bytes.ToLower(trimmed)
	for _, prefix := range htmlPrefixes {
		if bytes.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
