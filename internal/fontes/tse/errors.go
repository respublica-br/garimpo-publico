package tse

import "errors"

var (
	// ErrPackageUnavailable indicates that a TSE data package returned HTTP 404
	// and is not published on the CDN. Callers must never treat this as zero.
	ErrPackageUnavailable = errors.New("tse: package unavailable (HTTP 404)")

	// ErrNilClient indicates that NewClient was called with a nil *coleta.Client.
	ErrNilClient = errors.New("tse: coleta client must not be nil")

	// ErrUnsupportedZIP indicates a malformed ZIP header or unsupported compression method.
	ErrUnsupportedZIP = errors.New("tse: unsupported zip structure or compression method")

	// ErrNoMatchingCSV indicates that no target CSV/TXT entry was found in the ZIP archive.
	ErrNoMatchingCSV = errors.New("tse: no matching CSV entry in zip package")

	// ErrInvalidPhoto indicates a candidate photo entry failed size, CRC32, or JPEG validation.
	ErrInvalidPhoto = errors.New("tse: invalid or corrupted candidate photo")
)
