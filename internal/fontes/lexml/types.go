package lexml

import "github.com/respublica-br/garimpo-publico/internal/fontes/coleta"

// SearchParams configures an SRU searchRetrieve query against LexML Brasil.
type SearchParams struct {
	Query          string
	StartRecord    int
	MaximumRecords int
	RecordSchema   string
	CacheDays      int
}

// SearchResult holds the parsed SRU response, records, diagnostics, and provenance.
type SearchResult struct {
	Version            string
	NumberOfRecords    int
	NextRecordPosition int
	Records            []Record
	Diagnostics        []Diagnostic
	SourceURL          string
	Manifest           coleta.Manifest
}

// Record represents a single bibliographic/normative entry from an SRU searchRetrieveResponse.
type Record struct {
	Position      int
	Schema        string
	Packing       string
	URN           string
	Title         string
	Date          string
	Type          string
	Types         []string
	Description   string
	Identifier    string
	Identifiers   []string
	Subjects      []string
	Creators      []string
	Publisher     string
	Language      string
	Source        string
	Relation      string
	Coverage      string
	Rights        string
	TipoDocumento string
	Localidade    string
	Autoridade    string
}

// ParseURN decomposes the record's URN into its structured LexML components.
func (r Record) ParseURN() (URN, error) {
	return ParseURN(r.URN)
}

// Diagnostic represents an SRU protocol diagnostic message.
type Diagnostic struct {
	URI     string
	Details string
	Message string
}

// URN holds the decomposed components of a LexML URN (urn:lex:...).
type URN struct {
	Raw          string
	Country      string
	State        string
	Municipality string
	Jurisdiction string
	Sphere       string
	Authority    string
	DocumentType string
	Date         string
	Number       string
	Version      string
	Component    string
}
