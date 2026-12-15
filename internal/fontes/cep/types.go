package cep

// Provider identifies an address/CEP data source.
type Provider string

const (
	// ProviderBrasilAPI queries BrasilAPI CEP v2 (/api/cep/v2/{cep}).
	ProviderBrasilAPI Provider = "brasilapi"

	// ProviderViaCEP queries ViaCEP JSON API (/ws/{cep}/json/).
	ProviderViaCEP Provider = "viacep"

	// ProviderCNEFE identifies records parsed from IBGE CNEFE CSV files.
	ProviderCNEFE Provider = "cnefe"
)

// Address represents a normalized Brazilian postal or census address returned
// either by an online CEP provider or by the streaming CNEFE/IBGE CSV parser.
type Address struct {
	CEP             string   `json:"cep,omitempty"`
	Logradouro      string   `json:"logradouro,omitempty"`
	Complemento     string   `json:"complemento,omitempty"`
	Numero          string   `json:"numero,omitempty"`
	Bairro          string   `json:"bairro,omitempty"`
	Cidade          string   `json:"cidade,omitempty"`
	UF              string   `json:"uf,omitempty"`
	IBGE            string   `json:"ibge,omitempty"`
	DDD             string   `json:"ddd,omitempty"`
	SetorCensitario string   `json:"setorCensitario,omitempty"`
	Latitude        *float64 `json:"latitude,omitempty"`
	Longitude       *float64 `json:"longitude,omitempty"`
	Provider        Provider `json:"provider,omitempty"`
	SourceURL       string   `json:"sourceUrl,omitempty"`
}

// FormattedCEP returns the CEP formatted as XXXXX-XXX when valid, or the raw
// CEP string otherwise.
func (a Address) FormattedCEP() string {
	formatted, err := Format(a.CEP)
	if err != nil {
		return a.CEP
	}
	return formatted
}

// HasCoordinates reports whether both Latitude and Longitude are populated.
func (a Address) HasCoordinates() bool {
	return a.Latitude != nil && a.Longitude != nil
}
