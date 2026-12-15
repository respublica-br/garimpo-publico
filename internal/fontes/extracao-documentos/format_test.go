package extracaodocumentos

import (
	"archive/zip"
	"bytes"
	"testing"
)

func buildZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestDetectFormat(t *testing.T) {
	docxBytes := buildZipBytes(t, map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"word/document.xml":   `<w:document><w:body><w:p><w:r><w:t>Edital</w:t></w:r></w:p></w:body></w:document>`,
	})
	plainZipBytes := buildZipBytes(t, map[string]string{
		"anexo.txt": "conteudo qualquer",
	})

	tests := []struct {
		name string
		data []byte
		want Format
	}{
		{name: "empty", data: nil, want: FormatUnknown},
		{name: "pdf", data: []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF"), want: FormatPDF},
		{name: "pdf with bom", data: append([]byte{0xEF, 0xBB, 0xBF}, []byte("%PDF-1.4\n%%EOF")...), want: FormatPDF},
		{name: "docx", data: docxBytes, want: FormatDOCX},
		{name: "zip without word/document.xml", data: plainZipBytes, want: FormatZIP},
		{name: "html doctype", data: []byte("  <!DOCTYPE html><html><body><p>Oi</p></body></html>"), want: FormatHTML},
		{name: "html fragment", data: []byte("<div class=\"ato\"><p>Portaria</p></div>"), want: FormatHTML},
		{name: "txt utf8", data: []byte("Contrato administrativo nº 10/2026\nValor: R$ 1.000,00"), want: FormatTXT},
		{name: "txt with bom", data: append([]byte{0xEF, 0xBB, 0xBF}, []byte("Texto com BOM")...), want: FormatTXT},
		{name: "png", data: []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0x00, 0x00}, want: FormatPNG},
		{name: "jpeg", data: []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}, want: FormatJPEG},
		{name: "binary unknown", data: []byte{0x00, 0x01, 0x02, 0xFF, 0xFE, 0x00}, want: FormatUnknown},
		{name: "invalid utf8 unknown", data: []byte{0x80, 0xFF, 0xFE}, want: FormatUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectFormat(tc.data); got != tc.want {
				t.Errorf("DetectFormat() = %q, want %q", got, tc.want)
			}
		})
	}
}
