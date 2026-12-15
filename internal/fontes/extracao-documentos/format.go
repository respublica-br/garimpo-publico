package extracaodocumentos

import (
	"archive/zip"
	"bytes"
	"strings"
	"unicode/utf8"
)

var (
	utf8BOM    = []byte{0xEF, 0xBB, 0xBF}
	pngMagic   = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}
	jpegMagic  = []byte{0xFF, 0xD8, 0xFF}
	pdfMagic   = []byte("%PDF-")
	zipMagic03 = []byte{'P', 'K', 0x03, 0x04}
	zipMagic05 = []byte{'P', 'K', 0x05, 0x06}
	zipMagic07 = []byte{'P', 'K', 0x07, 0x08}
)

// DetectFormat inspects magic bytes and lightweight structural markers to
// classify a document payload as PDF, DOCX, ZIP, HTML, TXT, PNG, JPEG, or Unknown.
func DetectFormat(data []byte) Format {
	if len(data) == 0 {
		return FormatUnknown
	}

	if bytes.HasPrefix(data, pngMagic) {
		return FormatPNG
	}

	if bytes.HasPrefix(data, jpegMagic) {
		return FormatJPEG
	}

	if hasZIPMagic(data) {
		if isDOCXArchive(data) {
			return FormatDOCX
		}
		return FormatZIP
	}

	trimmed := bytes.TrimPrefix(data, utf8BOM)
	if bytes.HasPrefix(trimmed, pdfMagic) {
		return FormatPDF
	}

	if isLikelyHTML(trimmed) {
		return FormatHTML
	}

	if isValidPlainText(trimmed) {
		return FormatTXT
	}

	return FormatUnknown
}

func hasZIPMagic(data []byte) bool {
	return bytes.HasPrefix(data, zipMagic03) ||
		bytes.HasPrefix(data, zipMagic05) ||
		bytes.HasPrefix(data, zipMagic07)
}

func isDOCXArchive(data []byte) bool {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			return true
		}
	}
	return false
}

func isLikelyHTML(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}

	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	s := strings.TrimSpace(string(head))
	if s == "" || s[0] != '<' {
		return false
	}

	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "<!doctype html") ||
		strings.HasPrefix(lower, "<html") {
		return true
	}

	// Skip leading HTML comments or XML declaration when inspecting the root tag.
	for strings.HasPrefix(lower, "<!--") {
		end := strings.Index(lower, "-->")
		if end < 0 {
			break
		}
		lower = strings.TrimSpace(lower[end+3:])
	}

	if strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html") {
		return true
	}

	htmlStartTags := []string{
		"<head", "<body", "<meta", "<title", "<div", "<p", "<table",
		"<article", "<section", "<header", "<footer", "<main", "<nav",
		"<h1", "<h2", "<h3", "<h4", "<h5", "<h6", "<ul", "<ol", "<span", "<br",
	}
	for _, prefix := range htmlStartTags {
		if strings.HasPrefix(lower, prefix) {
			rest := lower[len(prefix):]
			if rest == "" || rest[0] == '>' || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n' || rest[0] == '\r' || rest[0] == '/' {
				return true
			}
		}
	}
	return false
}

func isValidPlainText(data []byte) bool {
	if len(data) == 0 || !utf8.Valid(data) {
		return false
	}
	for _, b := range data {
		if b == 0x7F {
			return false
		}
		if b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f' {
			return false
		}
	}
	return true
}
