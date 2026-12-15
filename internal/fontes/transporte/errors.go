package transporte

import "errors"

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("transporte: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("transporte: callback must not be nil")

	// ErrInvalidParams indicates invalid query, period, or filter parameters.
	ErrInvalidParams = errors.New("transporte: invalid parameters")

	// ErrPackageUnavailable indicates that the requested dataset endpoint returned HTTP 404.
	ErrPackageUnavailable = errors.New("transporte: dataset unavailable (HTTP 404)")

	// ErrUnsupportedFormat indicates a malformed or unsupported CSV or ZIP payload.
	ErrUnsupportedFormat = errors.New("transporte: unsupported or malformed payload format")

	// ErrNoDataEntry indicates that a ZIP archive contained no CSV or TXT data files.
	ErrNoDataEntry = errors.New("transporte: no CSV or TXT entry found in ZIP archive")

	// ErrUnexpectedHTML indicates that an HTML payload was returned instead of tabular data.
	ErrUnexpectedHTML = errors.New("transporte: unexpected HTML response")
)
