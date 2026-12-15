package ambiente

import "errors"

var (
	// ErrNilClient indicates that a Client method was called without a valid *coleta.Client.
	ErrNilClient = errors.New("ambiente: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("ambiente: callback must not be nil")

	// ErrInvalidOrgao indicates an unrecognized or unsupported environmental agency.
	ErrInvalidOrgao = errors.New("ambiente: invalid orgao (expected IBAMA or ICMBIO)")

	// ErrInvalidParams indicates invalid query or filter parameters.
	ErrInvalidParams = errors.New("ambiente: invalid parameters")

	// ErrPackageUnavailable indicates that the requested dataset endpoint returned HTTP 404.
	ErrPackageUnavailable = errors.New("ambiente: dataset unavailable (HTTP 404)")

	// ErrUnsupportedFormat indicates a malformed or unsupported CSV, JSON, or ZIP payload.
	ErrUnsupportedFormat = errors.New("ambiente: unsupported or malformed payload format")

	// ErrInvalidMoney indicates a malformed monetary amount or sub-cent precision.
	ErrInvalidMoney = errors.New("ambiente: invalid monetary value")

	// ErrNoDataEntry indicates that a ZIP archive contained no CSV or JSON data files.
	ErrNoDataEntry = errors.New("ambiente: no CSV or JSON entry found in ZIP archive")
)
