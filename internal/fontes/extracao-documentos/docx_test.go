package extracaodocumentos

import (
	"errors"
	"testing"
)

func TestExtractDOCX(t *testing.T) {
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:r><w:t>TERMO DE CONTRATO Nº 42/2026</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>Contratada: </w:t></w:r>
      <w:r><w:t>Empresa Modelo S.A.</w:t></w:r>
      <w:r><w:br/><w:t>CNPJ: 26.637.142/0001-58</w:t></w:r>
      <w:r><w:instrText>HYPERLINK "https://exemplo.gov.br"</w:instrText></w:r>
      <w:r><w:delText>texto removido</w:delText></w:r>
    </w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Valor global</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>R$ 350.000,00</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`

	docxBytes := buildZipBytes(t, map[string]string{
		"[Content_Types].xml": `<Types/>`,
		"word/document.xml":   docXML,
	})

	got, err := ExtractDOCX(docxBytes)
	if err != nil {
		t.Fatalf("ExtractDOCX unexpected error: %v", err)
	}

	want := "TERMO DE CONTRATO Nº 42/2026\nContratada: Empresa Modelo S.A.\nCNPJ: 26.637.142/0001-58\nValor global\nR$ 350.000,00"
	if got != want {
		t.Errorf("ExtractDOCX() =\n%q\nwant:\n%q", got, want)
	}
}

func TestExtractDOCX_Errors(t *testing.T) {
	if _, err := ExtractDOCX(nil); !errors.Is(err, ErrInvalidDOCX) {
		t.Errorf("ExtractDOCX(nil) err = %v, want ErrInvalidDOCX", err)
	}

	notDocxZip := buildZipBytes(t, map[string]string{"readme.txt": "hello"})
	if _, err := ExtractDOCX(notDocxZip); !errors.Is(err, ErrInvalidDOCX) {
		t.Errorf("ExtractDOCX(zip without document.xml) err = %v, want ErrInvalidDOCX", err)
	}

	corruptXML := buildZipBytes(t, map[string]string{"word/document.xml": "<w:document><unclosed>"})
	if _, err := ExtractDOCX(corruptXML); !errors.Is(err, ErrInvalidDOCX) {
		t.Errorf("ExtractDOCX(corrupt xml) err = %v, want ErrInvalidDOCX", err)
	}

	validDocx := buildZipBytes(t, map[string]string{"word/document.xml": "<w:document><w:p><w:r><w:t>Texto longo suficiente</w:t></w:r></w:p></w:document>"})
	if _, err := extractDOCXWithLimit(validDocx, 10); !errors.Is(err, ErrSizeLimitExceeded) {
		t.Errorf("extractDOCXWithLimit(10) err = %v, want ErrSizeLimitExceeded", err)
	}
}
