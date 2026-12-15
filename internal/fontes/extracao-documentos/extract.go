package extracaodocumentos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Extractor runs the format-detection, native-text extraction, optional OCR
// delegation, script analysis, and entity-extraction pipeline.
type Extractor struct {
	ocrBackend         OCRBackend
	maxBytes           int64
	minNativeTextRunes int
}

// NewExtractor constructs an Extractor configured with functional options.
func NewExtractor(opts ...Option) *Extractor {
	e := &Extractor{
		maxBytes:           defaultMaxBytes,
		minNativeTextRunes: defaultMinNativeTextRunes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	return e
}

// Extract is a convenience wrapper around NewExtractor(opts...).Extract(ctx, data).
func Extract(ctx context.Context, data []byte, opts ...Option) (Result, error) {
	return NewExtractor(opts...).Extract(ctx, data)
}

// Extract inspects data, extracts text using the appropriate pure-Go parser or
// delegates scanned PDFs and raster images to the configured OCRBackend, always
// recording SHA256, MetodoExtracao, Unicode Scripts, and extracted Entities.
func (e *Extractor) Extract(ctx context.Context, data []byte) (Result, error) {
	if len(data) == 0 {
		return Result{}, ErrEmptyInput
	}
	if int64(len(data)) > e.maxBytes {
		return Result{}, fmt.Errorf("%w: input exceeds %d bytes", ErrSizeLimitExceeded, e.maxBytes)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	sum := sha256.Sum256(data)
	res := Result{
		Format: DetectFormat(data),
		SHA256: hex.EncodeToString(sum[:]),
	}

	switch res.Format {
	case FormatTXT:
		txt, err := ExtractTXT(data)
		if err != nil {
			return res, err
		}
		res.Metodo = MetodoTXT
		res.Confianca = 1.0
		res.HasNativeText = true
		res.Text = txt

	case FormatHTML:
		txt, err := ExtractHTML(data)
		if err != nil {
			return res, err
		}
		res.Metodo = MetodoHTML
		res.Confianca = 1.0
		res.HasNativeText = true
		res.Text = txt

	case FormatDOCX:
		txt, err := extractDOCXWithLimit(data, e.maxBytes)
		if err != nil {
			return res, err
		}
		res.Metodo = MetodoDOCX
		res.Confianca = 1.0
		res.HasNativeText = true
		res.Text = txt

	case FormatPDF:
		info, err := inspectPDFWithOptions(data, e.maxBytes, e.minNativeTextRunes)
		if err != nil {
			return res, err
		}
		res.PageCount = info.PageCount
		res.HasNativeText = info.HasNativeText
		res.HasImages = info.HasImages
		res.NeedsOCR = info.NeedsOCR

		if !info.NeedsOCR {
			res.Metodo = MetodoTextoNativo
			res.Confianca = 1.0
			res.Text = info.NativeText
			break
		}

		if err := e.delegateOCR(ctx, data, &res); err != nil {
			return res, err
		}

	case FormatPNG, FormatJPEG:
		res.HasImages = true
		res.NeedsOCR = true
		if err := e.delegateOCR(ctx, data, &res); err != nil {
			return res, err
		}

	default:
		return res, fmt.Errorf("%w: %s", ErrUnsupportedFormat, res.Format)
	}

	res.Scripts = DetectScripts(res.Text)
	res.Entities = ExtractEntities(res.Text)
	return res, nil
}

func (e *Extractor) delegateOCR(ctx context.Context, data []byte, res *Result) error {
	if e.ocrBackend == nil {
		return ErrOCRRequired
	}
	ocrRes, err := e.ocrBackend.ExtractOCR(ctx, data, DocumentMeta{
		Format:    res.Format,
		SHA256:    res.SHA256,
		PageCount: res.PageCount,
		HasImages: res.HasImages,
	})
	if err != nil {
		return err
	}

	metodo := ocrRes.Metodo
	if metodo == "" {
		metodo = MetodoOCR
	}

	res.Metodo = metodo
	res.Confianca = ocrRes.Confianca
	res.Text = normalizeExtractedText(ocrRes.Text)
	if len(ocrRes.Pages) > 0 {
		pages := make([]PageResult, len(ocrRes.Pages))
		copy(pages, ocrRes.Pages)
		for i := range pages {
			if pages[i].Metodo == "" {
				pages[i].Metodo = metodo
			}
		}
		res.Pages = pages
	}
	return nil
}
