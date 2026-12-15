package coleta

// Manifest records auditable provenance metadata for a fetched or cached resource.
type Manifest struct {
	URL           string `json:"url"`
	HTTPStatus    int    `json:"httpStatus"`
	FetchedAt     string `json:"fetchedAt"`
	SHA256        string `json:"sha256"`
	ETag          string `json:"etag,omitempty"`
	LastModified  string `json:"lastModified,omitempty"`
	License       string `json:"license,omitempty"`
	Frequency     string `json:"frequency,omitempty"`
	CacheReused   bool   `json:"cacheReused,omitempty"`
	ContentLength int64  `json:"contentLength"`
}

// FetchOptions configures per-request caching, headers, and provenance metadata.
type FetchOptions struct {
	CacheDays int
	Accept    string
	Headers   map[string]string
	License   string
	Frequency string
}

// Response pairs the raw response payload with its auditable Manifest.
type Response struct {
	Body     []byte
	Manifest Manifest
}

// HeadMeta holds metadata returned by an HTTP HEAD request.
type HeadMeta struct {
	URL           string `json:"url"`
	HTTPStatus    int    `json:"httpStatus"`
	ContentLength int64  `json:"contentLength"`
	AcceptRanges  string `json:"acceptRanges,omitempty"`
	ETag          string `json:"etag,omitempty"`
	LastModified  string `json:"lastModified,omitempty"`
	FetchedAt     string `json:"fetchedAt"`
}
