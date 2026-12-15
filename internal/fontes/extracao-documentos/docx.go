package extracaodocumentos

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

const defaultMaxBytes int64 = 50 << 20 // 50 MiB

// ExtractDOCX extracts plain text from an OOXML DOCX archive by reading
// word/document.xml using archive/zip and encoding/xml from the Go stdlib.
func ExtractDOCX(data []byte) (string, error) {
	return extractDOCXWithLimit(data, defaultMaxBytes)
}

func extractDOCXWithLimit(data []byte, maxBytes int64) (string, error) {
	if len(data) == 0 {
		return "", ErrInvalidDOCX
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDOCX, err)
	}

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", fmt.Errorf("%w: missing word/document.xml", ErrInvalidDOCX)
	}

	if docFile.UncompressedSize64 > uint64(maxBytes) {
		return "", fmt.Errorf("%w: word/document.xml exceeds %d bytes", ErrSizeLimitExceeded, maxBytes)
	}

	rc, err := docFile.Open()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDOCX, err)
	}
	defer rc.Close()

	xmlBytes, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidDOCX, err)
	}
	if int64(len(xmlBytes)) > maxBytes {
		return "", fmt.Errorf("%w: word/document.xml exceeds %d bytes", ErrSizeLimitExceeded, maxBytes)
	}

	return parseWordDocumentXML(xmlBytes)
}

func parseWordDocumentXML(xmlBytes []byte) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))

	var out strings.Builder
	skipDepth := 0
	textDepth := 0
	cellHasText := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalidDOCX, err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			switch local {
			case "instrText", "delText":
				skipDepth = 1
			case "t":
				textDepth++
			case "tab":
				out.WriteByte(' ')
				cellHasText = true
			case "br", "cr":
				out.WriteByte('\n')
			case "tc":
				cellHasText = false
			}
		case xml.EndElement:
			local := t.Name.Local
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			switch local {
			case "t":
				if textDepth > 0 {
					textDepth--
				}
			case "tc":
				if cellHasText {
					out.WriteByte(' ')
					cellHasText = false
				}
			case "p", "tr":
				out.WriteByte('\n')
			}
		case xml.CharData:
			if skipDepth == 0 && textDepth > 0 {
				out.Write(t)
				cellHasText = true
			}
		}
	}

	return normalizeExtractedText(out.String()), nil
}
