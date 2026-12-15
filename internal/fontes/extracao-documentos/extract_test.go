package extracaodocumentos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
)

type stubOCRBackend struct {
	calls  int
	last   DocumentMeta
	result OCRResult
	err    error
}

func (s *stubOCRBackend) ExtractOCR(_ context.Context, _ []byte, meta DocumentMeta) (OCRResult, error) {
	s.calls++
	s.last = meta
	return s.result, s.err
}

func TestExtractor_TXT_HTML_DOCX(t *testing.T) {
	ctx := context.Background()

	t.Run("txt", func(t *testing.T) {
		payload := []byte("Portaria 10/2026 - CNPJ 26.637.142/0001-58 - R$ 9.800,00 em 10/03/2026")
		res, err := Extract(ctx, payload)
		if err != nil {
			t.Fatalf("Extract(txt) error: %v", err)
		}
		sum := sha256.Sum256(payload)
		if res.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("SHA256 mismatch: got %s", res.SHA256)
		}
		if res.Format != FormatTXT || res.Metodo != MetodoTXT || res.Confianca != 1.0 {
			t.Errorf("unexpected metadata: %+v", res)
		}
		if len(res.Entities.CNPJs) != 1 || res.Entities.CNPJs[0] != "26637142000158" {
			t.Errorf("CNPJs = %v", res.Entities.CNPJs)
		}
		if len(res.Entities.Valores) != 1 || res.Entities.Valores[0].Centavos != 980000 {
			t.Errorf("Valores = %+v", res.Entities.Valores)
		}
		if len(res.Entities.Datas) != 1 || res.Entities.Datas[0].ISO != "2026-03-10" {
			t.Errorf("Datas = %+v", res.Entities.Datas)
		}
	})

	t.Run("html", func(t *testing.T) {
		payload := []byte("<html><body><p>Processo 1001051-87.2025.4.01.3201</p><p>CPF 123.456.789-09</p></body></html>")
		res, err := Extract(ctx, payload)
		if err != nil {
			t.Fatalf("Extract(html) error: %v", err)
		}
		if res.Format != FormatHTML || res.Metodo != MetodoHTML {
			t.Errorf("Format=%q Metodo=%q, want html/html", res.Format, res.Metodo)
		}
		if !reflect.DeepEqual(res.Entities.CNJs, []identificadores.CNJ{"10010518720254013201"}) {
			t.Errorf("CNJs = %v", res.Entities.CNJs)
		}
		if !reflect.DeepEqual(res.Entities.CPFs, []identificadores.CPF{"12345678909"}) {
			t.Errorf("CPFs = %v", res.Entities.CPFs)
		}
	})

	t.Run("docx", func(t *testing.T) {
		docxBytes := buildZipBytes(t, map[string]string{
			"[Content_Types].xml": `<Types/>`,
			"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
				`<w:body><w:p><w:r><w:t>Edital 02/2026 — Empresa АВС Ltda</w:t></w:r></w:p>` +
				`<w:p><w:r><w:t>Valor R$ 100.000,00 em 5 de agosto de 2026</w:t></w:r></w:p></w:body></w:document>`,
		})
		res, err := Extract(ctx, docxBytes)
		if err != nil {
			t.Fatalf("Extract(docx) error: %v", err)
		}
		if res.Format != FormatDOCX || res.Metodo != MetodoDOCX {
			t.Errorf("Format=%q Metodo=%q, want docx/docx", res.Format, res.Metodo)
		}
		if !reflect.DeepEqual(res.Scripts, []string{"Cyrillic", "Latin"}) {
			t.Errorf("Scripts = %v, want [Cyrillic Latin]", res.Scripts)
		}
		if len(res.Entities.Valores) != 1 || res.Entities.Valores[0].Centavos != 10000000 {
			t.Errorf("Valores = %+v", res.Entities.Valores)
		}
		if len(res.Entities.Datas) != 1 || res.Entities.Datas[0].ISO != "2026-08-05" {
			t.Errorf("Datas = %+v", res.Entities.Datas)
		}
	})
}

func TestExtractor_PDFNativeAndScannedOCR(t *testing.T) {
	ctx := context.Background()

	nativePDF := buildSyntheticPDF(t, 1, [][]byte{
		[]byte("BT\n(CNPJ 74.221.325/0001-30 - R$ 45.000,00) Tj\nET"),
	}, false)

	ocrStub := &stubOCRBackend{
		result: OCRResult{
			Text:      "Extrato escaneado CNPJ 00.000.000/0001-91 valor R$ 12.345,67 em 14/12/2026",
			Metodo:    MetodoOCRmyPDF,
			Confianca: 0.94,
			Pages: []PageResult{
				{Number: 1, Text: "Extrato escaneado CNPJ 00.000.000/0001-91", Confianca: 0.95},
				{Number: 2, Text: "valor R$ 12.345,67 em 14/12/2026", Metodo: MetodoOCRmyPDF, Confianca: 0.93},
			},
		},
	}

	ext := NewExtractor(WithOCRBackend(ocrStub))

	// Native PDF must skip OCR backend and record MetodoTextoNativo.
	nativeRes, err := ext.Extract(ctx, nativePDF)
	if err != nil {
		t.Fatalf("Extract(native PDF) error: %v", err)
	}
	if ocrStub.calls != 0 {
		t.Errorf("expected 0 OCR calls for native PDF, got %d", ocrStub.calls)
	}
	if nativeRes.Metodo != MetodoTextoNativo || nativeRes.NeedsOCR {
		t.Errorf("Metodo=%q NeedsOCR=%v, want texto_nativo/false", nativeRes.Metodo, nativeRes.NeedsOCR)
	}
	if len(nativeRes.Entities.CNPJs) != 1 || nativeRes.Entities.CNPJs[0] != "74221325000130" {
		t.Errorf("CNPJs = %v", nativeRes.Entities.CNPJs)
	}

	// Scanned PDF without OCR backend returns ErrOCRRequired with PDF metadata preserved.
	scannedPDF := buildSyntheticPDF(t, 2, nil, true)
	partial, err := Extract(ctx, scannedPDF)
	if !errors.Is(err, ErrOCRRequired) {
		t.Fatalf("Extract(scanned PDF without OCR) err = %v, want ErrOCRRequired", err)
	}
	if partial.Format != FormatPDF || partial.PageCount != 2 || !partial.NeedsOCR {
		t.Errorf("unexpected partial metadata: %+v", partial)
	}

	// Scanned PDF with OCR backend delegates and records MetodoOCRmyPDF.
	scannedRes, err := ext.Extract(ctx, scannedPDF)
	if err != nil {
		t.Fatalf("Extract(scanned PDF with OCR) error: %v", err)
	}
	if ocrStub.calls != 1 {
		t.Errorf("expected 1 OCR call, got %d", ocrStub.calls)
	}
	if ocrStub.last.Format != FormatPDF || ocrStub.last.PageCount != 2 || !ocrStub.last.HasImages {
		t.Errorf("unexpected DocumentMeta passed to OCRBackend: %+v", ocrStub.last)
	}
	if scannedRes.Metodo != MetodoOCRmyPDF || scannedRes.Confianca != 0.94 {
		t.Errorf("Metodo=%q Confianca=%v, want ocrmypdf/0.94", scannedRes.Metodo, scannedRes.Confianca)
	}
	if len(scannedRes.Pages) != 2 || scannedRes.Pages[0].Metodo != MetodoOCRmyPDF {
		t.Errorf("Pages = %+v", scannedRes.Pages)
	}
	if len(scannedRes.Entities.CNPJs) != 1 || scannedRes.Entities.CNPJs[0] != "00000000000191" {
		t.Errorf("CNPJs = %v", scannedRes.Entities.CNPJs)
	}
	if len(scannedRes.Entities.Valores) != 1 || scannedRes.Entities.Valores[0].Centavos != 1234567 {
		t.Errorf("Valores = %+v", scannedRes.Entities.Valores)
	}
}

func TestExtractor_ImageAndErrors(t *testing.T) {
	ctx := context.Background()
	pngPayload := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0x00, 0x01}

	if _, err := Extract(ctx, nil); !errors.Is(err, ErrEmptyInput) {
		t.Errorf("Extract(nil) err = %v, want ErrEmptyInput", err)
	}
	if _, err := Extract(ctx, []byte{0x00, 0x01, 0x02}); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("Extract(unknown) err = %v, want ErrUnsupportedFormat", err)
	}
	if _, err := Extract(ctx, pngPayload); !errors.Is(err, ErrOCRRequired) {
		t.Errorf("Extract(png without OCR) err = %v, want ErrOCRRequired", err)
	}

	ext := NewExtractor(WithOCRBackend(&stubOCRBackend{
		result: OCRResult{Text: "Documento imagem CPF 123.456.789-09", Confianca: 0.88},
	}))
	res, err := ext.Extract(ctx, pngPayload)
	if err != nil {
		t.Fatalf("Extract(png with OCR) error: %v", err)
	}
	if res.Metodo != MetodoOCR {
		t.Errorf("Metodo = %q, want %q when backend omits Metodo", res.Metodo, MetodoOCR)
	}
	if !reflect.DeepEqual(res.Entities.CPFs, []identificadores.CPF{"12345678909"}) {
		t.Errorf("CPFs = %v", res.Entities.CPFs)
	}

	if _, err := Extract(ctx, []byte("texto longo"), WithMaxBytes(4)); !errors.Is(err, ErrSizeLimitExceeded) {
		t.Errorf("Extract(exceeds maxBytes) err = %v, want ErrSizeLimitExceeded", err)
	}
}
