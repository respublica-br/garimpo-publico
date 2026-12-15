package receitacnpj

import "errors"

var (
	// ErrNilClient indicates that a client method was called with a nil *coleta.Client.
	ErrNilClient = errors.New("receitacnpj: coleta client must not be nil")

	// ErrNilCallback indicates that a streaming method was called with a nil callback.
	ErrNilCallback = errors.New("receitacnpj: callback must not be nil")

	// ErrInvalidSnapshot indicates that a snapshot identifier is not in YYYY-MM format.
	ErrInvalidSnapshot = errors.New("receitacnpj: invalid monthly snapshot (expected YYYY-MM)")

	// ErrInvalidShard indicates that a shard index is outside the valid 0..9 range.
	ErrInvalidShard = errors.New("receitacnpj: invalid shard index (expected 0..9)")

	// ErrInvalidDominio indicates an unsupported domain table kind.
	ErrInvalidDominio = errors.New("receitacnpj: invalid domain table kind")

	// ErrPackageUnavailable indicates that an RFB archive or directory returned HTTP 404.
	// Callers must never treat unavailable packages as empty datasets.
	ErrPackageUnavailable = errors.New("receitacnpj: package unavailable (HTTP 404)")

	// ErrNoSnapshots indicates that no YYYY-MM snapshot directories were found during discovery.
	ErrNoSnapshots = errors.New("receitacnpj: no monthly snapshots found")

	// ErrUnsupportedZIP indicates a malformed ZIP header or unsupported compression method.
	ErrUnsupportedZIP = errors.New("receitacnpj: unsupported zip structure or compression method")

	// ErrNoMatchingEntry indicates that no data file entry was found in the ZIP archive.
	ErrNoMatchingEntry = errors.New("receitacnpj: no data entry in zip archive")

	// ErrMalformedRecord indicates that a CSV row has fewer columns than required by the RFB layout.
	ErrMalformedRecord = errors.New("receitacnpj: malformed CSV record")

	// ErrInvalidMonetaryValue indicates that a Brazilian monetary field could not be parsed.
	ErrInvalidMonetaryValue = errors.New("receitacnpj: invalid monetary value")

	// ErrInvalidCNPJ indicates that a CNPJ supplied for point lookup is invalid.
	ErrInvalidCNPJ = errors.New("receitacnpj: invalid CNPJ")

	// ErrCNPJNotFound indicates that a CNPJ returned HTTP 404 on the point-lookup API.
	ErrCNPJNotFound = errors.New("receitacnpj: CNPJ not found")
)
