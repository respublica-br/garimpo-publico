package extracaodocumentos

import "context"

// Format identifies a detected document or image format.
type Format string

const (
	// FormatUnknown indicates an unrecognized or binary format.
	FormatUnknown Format = "unknown"
	// FormatPDF indicates a PDF document (%PDF-).
	FormatPDF Format = "pdf"
	// FormatDOCX indicates an OOXML Word document (ZIP containing word/document.xml).
	FormatDOCX Format = "docx"
	// FormatZIP indicates a generic ZIP archive without word/document.xml.
	FormatZIP Format = "zip"
	// FormatHTML indicates an HTML document or fragment.
	FormatHTML Format = "html"
	// FormatTXT indicates a plain UTF-8 text document.
	FormatTXT Format = "txt"
	// FormatPNG indicates a PNG image.
	FormatPNG Format = "png"
	// FormatJPEG indicates a JPEG image.
	FormatJPEG Format = "jpeg"
)

// MetodoExtracao identifies the extraction method recorded on every result
// so callers can distinguish native text from OCR or structure sidecars.
type MetodoExtracao string

const (
	// MetodoTextoNativo indicates text extracted directly from a PDF native text layer.
	MetodoTextoNativo MetodoExtracao = "texto_nativo"
	// MetodoHTML indicates text extracted from HTML markup.
	MetodoHTML MetodoExtracao = "html"
	// MetodoTXT indicates plain text read directly.
	MetodoTXT MetodoExtracao = "txt"
	// MetodoDOCX indicates text extracted from a DOCX word/document.xml archive.
	MetodoDOCX MetodoExtracao = "docx"
	// MetodoOCR indicates generic OCR sidecar extraction.
	MetodoOCR MetodoExtracao = "ocr"
	// MetodoOCRmyPDF indicates OCR via an OCRmyPDF + Tesseract sidecar.
	MetodoOCRmyPDF MetodoExtracao = "ocrmypdf"
	// MetodoRapidOCR indicates OCR via a RapidOCR sidecar.
	MetodoRapidOCR MetodoExtracao = "rapidocr"
	// MetodoDocling indicates structure/text extraction via a Docling sidecar.
	MetodoDocling MetodoExtracao = "docling"
	// MetodoVisao indicates exception-path extraction via a local vision model.
	MetodoVisao MetodoExtracao = "visao"
)

// PageResult holds per-page extracted text and provenance when available.
type PageResult struct {
	Number    int            `json:"number"`
	Text      string         `json:"text"`
	Metodo    MetodoExtracao `json:"metodo"`
	Confianca float64        `json:"confianca,omitempty"`
}

// DocumentMeta carries document-level metadata passed to an OCRBackend.
type DocumentMeta struct {
	Format    Format `json:"format"`
	SHA256    string `json:"sha256"`
	PageCount int    `json:"pageCount,omitempty"`
	HasImages bool   `json:"hasImages"`
}

// OCRResult holds text and extraction provenance returned by an OCRBackend.
type OCRResult struct {
	Text      string
	Metodo    MetodoExtracao
	Confianca float64
	Pages     []PageResult
}

// OCRBackend delegates scanned PDFs and raster images (PNG/JPEG) to an
// external OCR or structure-extraction sidecar (e.g., OCRmyPDF, RapidOCR, Docling).
type OCRBackend interface {
	ExtractOCR(ctx context.Context, data []byte, meta DocumentMeta) (OCRResult, error)
}

// PDFInfo summarizes structural validation and native-text vs scan signals
// obtained from a pure-Go inspection of a PDF payload.
type PDFInfo struct {
	Version       string `json:"version,omitempty"`
	PageCount     int    `json:"pageCount"`
	HasEOF        bool   `json:"hasEof"`
	HasNativeText bool   `json:"hasNativeText"`
	HasImages     bool   `json:"hasImages"`
	NeedsOCR      bool   `json:"needsOcr"`
	NativeText    string `json:"nativeText,omitempty"`
}

// Result represents the full outcome of a document extraction pipeline run,
// including deduplication SHA-256, recorded extraction method, confidence,
// detected Unicode scripts, and deterministic administrative entities.
type Result struct {
	Format        Format         `json:"format"`
	SHA256        string         `json:"sha256"`
	Metodo        MetodoExtracao `json:"metodo"`
	Confianca     float64        `json:"confianca"`
	PageCount     int            `json:"pageCount,omitempty"`
	HasNativeText bool           `json:"hasNativeText"`
	HasImages     bool           `json:"hasImages"`
	NeedsOCR      bool           `json:"needsOcr"`
	Text          string         `json:"text"`
	Pages         []PageResult   `json:"pages,omitempty"`
	Scripts       []string       `json:"scripts,omitempty"`
	Entities      Entities       `json:"entities,omitempty"`
}

// Option configures an Extractor.
type Option func(*Extractor)

// WithOCRBackend configures an external OCRBackend used for scanned PDFs and images.
func WithOCRBackend(backend OCRBackend) Option {
	return func(e *Extractor) {
		e.ocrBackend = backend
	}
}

// WithMaxBytes sets the maximum allowed payload or decompressed stream size in bytes.
// Defaults to 50 MiB when <= 0.
func WithMaxBytes(maxBytes int64) Option {
	return func(e *Extractor) {
		if maxBytes > 0 {
			e.maxBytes = maxBytes
		}
	}
}

// WithMinNativeTextRunes sets the minimum number of alphanumeric runes required
// to consider a PDF containing images as having a usable native text layer.
// Defaults to 10 when <= 0.
func WithMinNativeTextRunes(minRunes int) Option {
	return func(e *Extractor) {
		if minRunes > 0 {
			e.minNativeTextRunes = minRunes
		}
	}
}
