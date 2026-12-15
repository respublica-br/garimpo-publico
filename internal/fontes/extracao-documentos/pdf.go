package extracaodocumentos

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	defaultMinNativeTextRunes = 10
	maxPDFStreamBytes         = 20 << 20 // 20 MiB per decompressed stream
)

var (
	pdfVersionRegexp   = regexp.MustCompile(`^%PDF-(\d+\.\d+)`)
	pdfPagesDictRegexp = regexp.MustCompile(`(?s)<<[^>]*?/Type\s*/Pages\b[^>]*?>>`)
	pdfCountRegexp     = regexp.MustCompile(`/Count\s+(\d+)`)
	pdfSinglePageRx    = regexp.MustCompile(`/Type\s*/Page(?:[^A-Za-z0-9]|$)`)
	pdfImageRx         = regexp.MustCompile(`/Subtype\s*/Image\b`)
	pdfFlateRx         = regexp.MustCompile(`/FlateDecode\b`)
	pdfObjStmRx        = regexp.MustCompile(`/Type\s*/ObjStm\b`)
)

// InspectPDF performs a pure-Go structural inspection of a PDF payload:
// validating the %PDF- header, estimating page count, detecting images vs
// native text layers, and extracting readable native text when present.
func InspectPDF(data []byte) (PDFInfo, error) {
	return inspectPDFWithOptions(data, defaultMaxBytes, defaultMinNativeTextRunes)
}

func inspectPDFWithOptions(data []byte, maxBytes int64, minNativeTextRunes int) (PDFInfo, error) {
	if len(data) == 0 {
		return PDFInfo{}, ErrInvalidPDF
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	if minNativeTextRunes <= 0 {
		minNativeTextRunes = defaultMinNativeTextRunes
	}

	trimmed := bytes.TrimPrefix(data, utf8BOM)
	if !bytes.HasPrefix(trimmed, pdfMagic) {
		return PDFInfo{}, ErrInvalidPDF
	}

	var info PDFInfo
	if m := pdfVersionRegexp.FindSubmatch(trimmed); len(m) == 2 {
		info.Version = string(m[1])
	}

	tailStart := len(trimmed) - 1024
	if tailStart < 0 {
		tailStart = 0
	}
	info.HasEOF = bytes.Contains(trimmed[tailStart:], []byte("%%EOF"))

	var textParts []string
	var decompressedTotal int64
	var objStmData []byte

	// Walk streams to avoid mistaking image binary payloads for PDF syntax and
	// to decompress FlateDecode content/object streams safely.
	nonStreamBuf := make([]byte, 0, len(trimmed))
	pos := 0
	for pos < len(trimmed) {
		streamIdx := bytes.Index(trimmed[pos:], []byte("stream"))
		if streamIdx < 0 {
			nonStreamBuf = append(nonStreamBuf, trimmed[pos:]...)
			break
		}
		absStream := pos + streamIdx

		// Verify "stream" is a keyword followed by CRLF or LF (per ISO 32000-1).
		afterKeyword := absStream + len("stream")
		dataStart := -1
		if afterKeyword+1 < len(trimmed) && trimmed[afterKeyword] == '\r' && trimmed[afterKeyword+1] == '\n' {
			dataStart = afterKeyword + 2
		} else if afterKeyword < len(trimmed) && trimmed[afterKeyword] == '\n' {
			dataStart = afterKeyword + 1
		}

		// Ensure "stream" is not part of an identifier such as "endstream" or "/MyStream".
		validPrev := absStream == 0 || isPDFDelimiterOrSpace(trimmed[absStream-1])
		if !validPrev || dataStart < 0 {
			nonStreamBuf = append(nonStreamBuf, trimmed[pos:absStream+len("stream")]...)
			pos = absStream + len("stream")
			continue
		}

		dictStart := findPrecedingPDFDictStart(trimmed, absStream)
		var dict []byte
		if dictStart >= pos {
			nonStreamBuf = append(nonStreamBuf, trimmed[pos:absStream]...)
			dict = trimmed[dictStart:absStream]
		} else {
			nonStreamBuf = append(nonStreamBuf, trimmed[pos:absStream]...)
			if dictStart >= 0 {
				dict = trimmed[dictStart:absStream]
			}
		}

		endIdx := bytes.Index(trimmed[dataStart:], []byte("endstream"))
		if endIdx < 0 {
			pos = dataStart
			break
		}

		// Strip only the single EOL immediately preceding "endstream" so we don't
		// corrupt binary FlateDecode streams whose checksum ends in 0x0A/0x0D.
		rawStream := trimmed[dataStart : dataStart+endIdx]
		if bytes.HasSuffix(rawStream, []byte("\r\n")) {
			rawStream = rawStream[:len(rawStream)-2]
		} else if bytes.HasSuffix(rawStream, []byte("\n")) || bytes.HasSuffix(rawStream, []byte("\r")) {
			rawStream = rawStream[:len(rawStream)-1]
		}
		pos = dataStart + endIdx + len("endstream")

		if pdfImageRx.Match(dict) {
			info.HasImages = true
			continue
		}

		streamContent := rawStream
		if pdfFlateRx.Match(dict) {
			remaining := maxBytes - decompressedTotal
			if remaining <= 0 {
				return PDFInfo{}, fmt.Errorf("%w: decompressed PDF streams exceed %d bytes", ErrSizeLimitExceeded, maxBytes)
			}
			limit := maxPDFStreamBytes
			if int64(limit) > remaining {
				limit = int(remaining)
			}
			dec, err := decompressZlib(rawStream, int64(limit))
			if err != nil {
				// Skip unreadable compressed streams without failing header inspection.
				continue
			}
			decompressedTotal += int64(len(dec))
			streamContent = dec
		}

		if pdfObjStmRx.Match(dict) {
			objStmData = append(objStmData, streamContent...)
			objStmData = append(objStmData, '\n')
			continue
		}

		if txt := extractPDFStreamText(streamContent); txt != "" {
			textParts = append(textParts, txt)
		}
	}

	if pdfImageRx.Match(nonStreamBuf) {
		info.HasImages = true
	}

	info.PageCount = estimatePDFPageCount(nonStreamBuf, objStmData)
	info.NativeText = normalizeExtractedText(strings.Join(textParts, "\n"))

	alnumCount := countAlnumRunes(info.NativeText)
	if info.HasImages {
		info.HasNativeText = alnumCount >= minNativeTextRunes
	} else {
		info.HasNativeText = alnumCount > 0
	}
	info.NeedsOCR = !info.HasNativeText

	return info, nil
}

func estimatePDFPageCount(chunks ...[]byte) int {
	maxCount := 0
	directPages := 0

	for _, chunk := range chunks {
		if len(chunk) == 0 {
			continue
		}
		for _, dict := range pdfPagesDictRegexp.FindAll(chunk, -1) {
			if m := pdfCountRegexp.FindSubmatch(dict); len(m) == 2 {
				if n, err := strconv.Atoi(string(m[1])); err == nil && n > maxCount {
					maxCount = n
				}
			}
		}
		directPages += len(pdfSinglePageRx.FindAllIndex(chunk, -1))
	}

	if maxCount > directPages {
		return maxCount
	}
	return directPages
}

func findPrecedingPDFDictStart(data []byte, streamPos int) int {
	searchStart := streamPos - 4096
	if searchStart < 0 {
		searchStart = 0
	}
	window := data[searchStart:streamPos]
	endDict := bytes.LastIndex(window, []byte(">>"))
	if endDict < 0 {
		return -1
	}
	// Walk backward matching nested << >> dictionaries (endDict points to first '>' of ">>").
	depth := 0
	for i := endDict + 1; i >= 1; i-- {
		if window[i-1] == '>' && window[i] == '>' {
			depth++
			i--
			continue
		}
		if window[i-1] == '<' && window[i] == '<' {
			depth--
			if depth == 0 {
				return searchStart + i - 1
			}
			i--
		}
	}
	return -1
}

func isPDFDelimiterOrSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '\f', 0, '>', '<', ']', '[', '}', '{', ')', '(', '/', '%':
		return true
	default:
		return false
	}
}

func decompressZlib(raw []byte, limit int64) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer r.Close()

	out, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	if int64(len(out)) > limit {
		return nil, ErrSizeLimitExceeded
	}
	return out, nil
}

type pdfOperand struct {
	kind string // "str", "arr", "num", "other"
	str  string
	arr  []pdfOperand
	num  float64
}

func extractPDFStreamText(stream []byte) string {
	if !bytes.Contains(stream, []byte("BT")) {
		return ""
	}

	var out strings.Builder
	var stack []pdfOperand
	inText := false
	hasTextOp := false

	push := func(op pdfOperand) {
		if len(stack) > 64 {
			stack = stack[1:]
		}
		stack = append(stack, op)
	}

	appendLineBreak := func() {
		s := out.String()
		if len(s) > 0 && s[len(s)-1] != '\n' {
			out.WriteByte('\n')
		}
	}

	appendSpace := func() {
		s := out.String()
		if len(s) > 0 && s[len(s)-1] != ' ' && s[len(s)-1] != '\n' {
			out.WriteByte(' ')
		}
	}

	i := 0
	for i < len(stream) {
		b := stream[i]

		// Skip whitespace.
		if isPDFSpace(b) {
			i++
			continue
		}

		// Skip PDF comment until end of line.
		if b == '%' {
			for i < len(stream) && stream[i] != '\n' && stream[i] != '\r' {
				i++
			}
			continue
		}

		// Literal string (...).
		if b == '(' {
			s, next := readPDFLiteralString(stream, i)
			push(pdfOperand{kind: "str", str: s})
			i = next
			continue
		}

		// Dictionary << ... >> (skip) vs hex string <...>.
		if b == '<' {
			if i+1 < len(stream) && stream[i+1] == '<' {
				i += 2
				push(pdfOperand{kind: "other"})
				continue
			}
			s, next := readPDFHexString(stream, i)
			push(pdfOperand{kind: "str", str: s})
			i = next
			continue
		}

		if b == '>' {
			if i+1 < len(stream) && stream[i+1] == '>' {
				i += 2
			} else {
				i++
			}
			continue
		}

		// Array [ ... ].
		if b == '[' {
			arr, next := readPDFArray(stream, i)
			push(pdfOperand{kind: "arr", arr: arr})
			i = next
			continue
		}

		// Name /Foo.
		if b == '/' {
			i++
			for i < len(stream) && !isPDFDelimiterOrSpace(stream[i]) {
				i++
			}
			push(pdfOperand{kind: "other"})
			continue
		}

		// Number or keyword/operator.
		start := i
		for i < len(stream) && !isPDFDelimiterOrSpace(stream[i]) {
			i++
		}
		if start == i {
			i++
			continue
		}
		tok := string(stream[start:i])

		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			push(pdfOperand{kind: "num", num: v})
			continue
		}

		switch tok {
		case "BT":
			inText = true
			stack = stack[:0]
		case "ET":
			if inText {
				appendLineBreak()
			}
			inText = false
			stack = stack[:0]
		case "Tj":
			if inText && len(stack) >= 1 && stack[len(stack)-1].kind == "str" {
				out.WriteString(stack[len(stack)-1].str)
				hasTextOp = true
			}
			stack = stack[:0]
		case "TJ":
			if inText && len(stack) >= 1 && stack[len(stack)-1].kind == "arr" {
				for _, item := range stack[len(stack)-1].arr {
					switch item.kind {
					case "str":
						out.WriteString(item.str)
						hasTextOp = true
					case "num":
						if item.num < -120 {
							appendSpace()
						}
					}
				}
			}
			stack = stack[:0]
		case "'":
			if inText && len(stack) >= 1 && stack[len(stack)-1].kind == "str" {
				appendLineBreak()
				out.WriteString(stack[len(stack)-1].str)
				hasTextOp = true
			}
			stack = stack[:0]
		case `"`:
			if inText && len(stack) >= 1 && stack[len(stack)-1].kind == "str" {
				appendLineBreak()
				out.WriteString(stack[len(stack)-1].str)
				hasTextOp = true
			}
			stack = stack[:0]
		case "T*":
			if inText {
				appendLineBreak()
			}
			stack = stack[:0]
		case "Td", "TD":
			if inText && len(stack) >= 2 && stack[len(stack)-2].kind == "num" && stack[len(stack)-1].kind == "num" {
				tx := stack[len(stack)-2].num
				ty := stack[len(stack)-1].num
				if ty != 0 {
					appendLineBreak()
				} else if tx > 0 {
					appendSpace()
				}
			}
			stack = stack[:0]
		case "Tm":
			if inText {
				appendSpace()
			}
			stack = stack[:0]
		default:
			stack = stack[:0]
		}
	}

	if !hasTextOp {
		return ""
	}
	return normalizeExtractedText(out.String())
}

func isPDFSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\f' || b == 0
}

func readPDFArray(stream []byte, start int) ([]pdfOperand, int) {
	var items []pdfOperand
	i := start + 1
	for i < len(stream) {
		b := stream[i]
		if isPDFSpace(b) {
			i++
			continue
		}
		if b == ']' {
			return items, i + 1
		}
		if b == '(' {
			s, next := readPDFLiteralString(stream, i)
			items = append(items, pdfOperand{kind: "str", str: s})
			i = next
			continue
		}
		if b == '<' && (i+1 >= len(stream) || stream[i+1] != '<') {
			s, next := readPDFHexString(stream, i)
			items = append(items, pdfOperand{kind: "str", str: s})
			i = next
			continue
		}
		if b == '%' {
			for i < len(stream) && stream[i] != '\n' && stream[i] != '\r' {
				i++
			}
			continue
		}
		tokStart := i
		for i < len(stream) && !isPDFDelimiterOrSpace(stream[i]) {
			i++
		}
		if tokStart == i {
			i++
			continue
		}
		if v, err := strconv.ParseFloat(string(stream[tokStart:i]), 64); err == nil {
			items = append(items, pdfOperand{kind: "num", num: v})
		}
	}
	return items, i
}

func readPDFLiteralString(stream []byte, start int) (string, int) {
	var raw []byte
	depth := 1
	i := start + 1

	for i < len(stream) && depth > 0 {
		c := stream[i]
		if c == '\\' {
			i++
			if i >= len(stream) {
				break
			}
			esc := stream[i]
			switch esc {
			case 'n':
				raw = append(raw, '\n')
			case 'r':
				raw = append(raw, '\r')
			case 't':
				raw = append(raw, '\t')
			case 'b':
				raw = append(raw, '\b')
			case 'f':
				raw = append(raw, '\f')
			case '(', ')', '\\':
				raw = append(raw, esc)
			case '\r':
				if i+1 < len(stream) && stream[i+1] == '\n' {
					i++
				}
			case '\n':
				// Line continuation.
			default:
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for k := 0; k < 2 && i+1 < len(stream); k++ {
						next := stream[i+1]
						if next < '0' || next > '7' {
							break
						}
						val = val*8 + int(next-'0')
						i++
					}
					raw = append(raw, byte(val&0xFF))
				} else {
					raw = append(raw, esc)
				}
			}
			i++
			continue
		}
		if c == '(' {
			depth++
			raw = append(raw, c)
			i++
			continue
		}
		if c == ')' {
			depth--
			if depth == 0 {
				i++
				break
			}
			raw = append(raw, c)
			i++
			continue
		}
		raw = append(raw, c)
		i++
	}

	return decodePDFStringBytes(raw), i
}

func readPDFHexString(stream []byte, start int) (string, int) {
	var hexDigits []byte
	i := start + 1
	for i < len(stream) {
		c := stream[i]
		if c == '>' {
			i++
			break
		}
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			hexDigits = append(hexDigits, c)
		}
		i++
	}

	if len(hexDigits)%2 == 1 {
		hexDigits = append(hexDigits, '0')
	}

	raw := make([]byte, len(hexDigits)/2)
	for j := 0; j < len(raw); j++ {
		hi := hexVal(hexDigits[j*2])
		lo := hexVal(hexDigits[j*2+1])
		raw[j] = (hi << 4) | lo
	}

	return decodePDFStringBytes(raw), i
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	default:
		return 0
	}
}

func decodePDFStringBytes(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// UTF-16BE BOM.
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		body := raw[2:]
		u16 := make([]uint16, 0, len(body)/2)
		for i := 0; i+1 < len(body); i += 2 {
			u16 = append(u16, (uint16(body[i])<<8)|uint16(body[i+1]))
		}
		return string(utf16.Decode(u16))
	}
	if utf8.Valid(raw) {
		return sanitizePDFText(string(raw))
	}
	// Fallback: interpret single bytes as ISO-8859-1 / WinAnsi-compatible runes.
	var b strings.Builder
	b.Grow(len(raw))
	for _, c := range raw {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' {
			continue
		}
		b.WriteRune(rune(c))
	}
	return b.String()
}

func sanitizePDFText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func countAlnumRunes(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
