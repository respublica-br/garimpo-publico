package extracaodocumentos

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func buildSyntheticPDF(t *testing.T, pageCount int, streams [][]byte, includeImage bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	buf.WriteString(fmt.Sprintf("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"))
	buf.WriteString(fmt.Sprintf("2 0 obj\n<< /Type /Pages /Count %d /Kids [", pageCount))
	for i := 0; i < pageCount; i++ {
		fmt.Fprintf(&buf, "%d 0 R ", 3+i)
	}
	buf.WriteString("] >>\nendobj\n")

	nextObj := 3 + pageCount
	for i := 0; i < pageCount; i++ {
		buf.WriteString(fmt.Sprintf("%d 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\n", 3+i))
	}

	if includeImage {
		buf.WriteString(fmt.Sprintf("%d 0 obj\n<< /Type /XObject /Subtype /Image /Width 800 /Height 600 /Length 8 >>\nstream\n\xFF\xD8\xFF\xE0\x00\x10JF\nendstream\nendobj\n", nextObj))
		nextObj++
	}

	for _, st := range streams {
		buf.WriteString(fmt.Sprintf("%d 0 obj\n<< /Length %d >>\nstream\n", nextObj, len(st)))
		buf.Write(st)
		buf.WriteString("\nendstream\nendobj\n")
		nextObj++
	}

	buf.WriteString("%%EOF\n")
	return buf.Bytes()
}

func compressFlate(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buf.Bytes()
}

func TestInspectPDF_NativeText(t *testing.T) {
	stream1 := []byte("BT\n/F1 12 Tf\n(Contrato \\(01/2026\\)) Tj\nT*\n[(CNPJ) -250 (26.637.142/0001-58)] TJ\nET")
	stream2 := []byte("BT\n(Valor R$ 1.500,00) Tj\nET")
	pdf := buildSyntheticPDF(t, 2, [][]byte{stream1, stream2}, false)

	info, err := InspectPDF(pdf)
	if err != nil {
		t.Fatalf("InspectPDF unexpected error: %v", err)
	}
	if info.Version != "1.4" {
		t.Errorf("Version = %q, want 1.4", info.Version)
	}
	if info.PageCount != 2 {
		t.Errorf("PageCount = %d, want 2", info.PageCount)
	}
	if !info.HasEOF {
		t.Errorf("HasEOF = false, want true")
	}
	if !info.HasNativeText || info.NeedsOCR {
		t.Errorf("HasNativeText=%v NeedsOCR=%v, want true/false", info.HasNativeText, info.NeedsOCR)
	}
	if info.HasImages {
		t.Errorf("HasImages = true, want false")
	}
	if !strings.Contains(info.NativeText, "Contrato (01/2026)") {
		t.Errorf("NativeText missing expected line: %q", info.NativeText)
	}
	if !strings.Contains(info.NativeText, "CNPJ 26.637.142/0001-58") {
		t.Errorf("NativeText missing TJ content: %q", info.NativeText)
	}
	if !strings.Contains(info.NativeText, "Valor R$ 1.500,00") {
		t.Errorf("NativeText missing page 2 text: %q", info.NativeText)
	}
}

func TestInspectPDF_FlateDecodeAndUTF16BE(t *testing.T) {
	// "Edital nº 5" in UTF-16BE with BOM FEFF:
	// E(0045) d(0064) i(0069) t(0074) a(0061) l(006C) ' '(0020) n(006E) º(00BA) ' '(0020) 5(0035)
	hexUTF16 := "<FEFF00450064006900740061006C0020006E00BA00200035>"
	rawStream := []byte("BT\n/F1 12 Tf\n" + hexUTF16 + " Tj\nET")
	compressed := compressFlate(t, rawStream)

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.7\n")
	pdf.WriteString("1 0 obj\n<< /Type /Pages /Count 1 >>\nendobj\n")
	pdf.WriteString(fmt.Sprintf("2 0 obj\n<< /Filter /FlateDecode /Length %d >>\nstream\n", len(compressed)))
	pdf.Write(compressed)
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")

	info, err := InspectPDF(pdf.Bytes())
	if err != nil {
		t.Fatalf("InspectPDF(FlateDecode) unexpected error: %v", err)
	}
	if info.Version != "1.7" || info.PageCount != 1 {
		t.Errorf("Version=%q PageCount=%d, want 1.7 / 1", info.Version, info.PageCount)
	}
	if !info.HasNativeText || info.NeedsOCR {
		t.Errorf("HasNativeText=%v NeedsOCR=%v, want true/false", info.HasNativeText, info.NeedsOCR)
	}
	if info.NativeText != "Edital nº 5" {
		t.Errorf("NativeText = %q, want %q", info.NativeText, "Edital nº 5")
	}
}

func TestInspectPDF_ScannedVsHybrid(t *testing.T) {
	scannedPDF := buildSyntheticPDF(t, 3, nil, true)
	info, err := InspectPDF(scannedPDF)
	if err != nil {
		t.Fatalf("InspectPDF(scanned) unexpected error: %v", err)
	}
	if info.PageCount != 3 {
		t.Errorf("PageCount = %d, want 3", info.PageCount)
	}
	if !info.HasImages || info.HasNativeText || !info.NeedsOCR {
		t.Errorf("scanned flags: HasImages=%v HasNativeText=%v NeedsOCR=%v, want true/false/true",
			info.HasImages, info.HasNativeText, info.NeedsOCR)
	}

	hybridStream := []byte("BT\n(Termo de Referência Completo - Pregão 10/2026) Tj\nET")
	hybridPDF := buildSyntheticPDF(t, 1, [][]byte{hybridStream}, true)
	hybridInfo, err := InspectPDF(hybridPDF)
	if err != nil {
		t.Fatalf("InspectPDF(hybrid) unexpected error: %v", err)
	}
	if !hybridInfo.HasImages || !hybridInfo.HasNativeText || hybridInfo.NeedsOCR {
		t.Errorf("hybrid flags: HasImages=%v HasNativeText=%v NeedsOCR=%v, want true/true/false",
			hybridInfo.HasImages, hybridInfo.HasNativeText, hybridInfo.NeedsOCR)
	}
}

func TestInspectPDF_Invalid(t *testing.T) {
	if _, err := InspectPDF(nil); !errors.Is(err, ErrInvalidPDF) {
		t.Errorf("InspectPDF(nil) err = %v, want ErrInvalidPDF", err)
	}
	if _, err := InspectPDF([]byte("<html>not a pdf</html>")); !errors.Is(err, ErrInvalidPDF) {
		t.Errorf("InspectPDF(html) err = %v, want ErrInvalidPDF", err)
	}
}
