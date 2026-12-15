// Package extracaodocumentos provides pure-Go file format detection, native
// text extraction (TXT, HTML, DOCX, PDF), pluggable OCR delegation for scanned
// documents, Unicode script detection, and deterministic extraction of
// Brazilian administrative entities.
package extracaodocumentos

import "errors"

var (
	// ErrEmptyInput indicates an empty or nil document payload.
	ErrEmptyInput = errors.New("extracaodocumentos: empty input")

	// ErrUnsupportedFormat indicates a payload whose format could not be
	// identified or does not support text extraction (e.g., generic ZIP or unknown binary).
	ErrUnsupportedFormat = errors.New("extracaodocumentos: unsupported format")

	// ErrInvalidPDF indicates a malformed or non-PDF payload.
	ErrInvalidPDF = errors.New("extracaodocumentos: invalid PDF")

	// ErrInvalidDOCX indicates a corrupted ZIP archive or missing word/document.xml.
	ErrInvalidDOCX = errors.New("extracaodocumentos: invalid DOCX")

	// ErrInvalidEncoding indicates invalid UTF-8 or disallowed binary control bytes in text input.
	ErrInvalidEncoding = errors.New("extracaodocumentos: invalid text encoding")

	// ErrOCRRequired indicates a scanned PDF or image that requires an OCRBackend,
	// when no OCRBackend was configured.
	ErrOCRRequired = errors.New("extracaodocumentos: OCR backend required")

	// ErrSizeLimitExceeded indicates a document or decompressed entry exceeded MaxBytes.
	ErrSizeLimitExceeded = errors.New("extracaodocumentos: size limit exceeded")
)
