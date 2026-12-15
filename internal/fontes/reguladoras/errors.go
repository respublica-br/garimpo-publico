package reguladoras

import "errors"

var (
	// ErrInvalidConfig indicates invalid client construction parameters such as a nil *coleta.Client or malformed URL.
	ErrInvalidConfig = errors.New("reguladoras: invalid configuration")

	// ErrUnknownAgency indicates an unrecognized regulatory agency code.
	ErrUnknownAgency = errors.New("reguladoras: unknown regulatory agency")

	// ErrCKANUnavailable indicates the agency does not expose a native CKAN v3 portal and no override base URL was configured.
	ErrCKANUnavailable = errors.New("reguladoras: CKAN portal unavailable for agency")

	// ErrInvalidParams indicates invalid query, discovery, or filter parameters.
	ErrInvalidParams = errors.New("reguladoras: invalid parameters")

	// ErrNilCallback indicates a streaming or parsing function received a nil callback.
	ErrNilCallback = errors.New("reguladoras: callback must not be nil")

	// ErrEmptyCSV indicates a CSV stream contained no header or records.
	ErrEmptyCSV = errors.New("reguladoras: empty CSV input")

	// ErrInvalidCSV indicates malformed CSV structure or invalid field values.
	ErrInvalidCSV = errors.New("reguladoras: invalid CSV data")

	// ErrInvalidMoney indicates a string could not be parsed as a monetary amount in centavos.
	ErrInvalidMoney = errors.New("reguladoras: invalid monetary value")

	// ErrUnsupportedFormat indicates an unexpected or unsupported payload format (e.g. HTML or empty ZIP).
	ErrUnsupportedFormat = errors.New("reguladoras: unsupported or malformed payload format")
)
