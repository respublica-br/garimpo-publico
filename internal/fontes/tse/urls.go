package tse

import (
	"fmt"
	"strings"
)

// DefaultCDNBaseURL is the base URL for TSE open data ZIP packages.
const DefaultCDNBaseURL = "https://cdn.tse.jus.br/estatistica/sead/odsele"

// DefaultPhotosBaseURL is the base URL for TSE candidate photo ZIP packages.
const DefaultPhotosBaseURL = "https://cdn.tse.jus.br/estatistica/sead"

// DataLicense is the license declared by the TSE open data portal.
const DataLicense = "CC BY"

// CandidatesURL returns the TSE CDN URL for candidate registration data for year.
func (c *Client) CandidatesURL(year int) string {
	return candidatesURL(c.cdnBaseURL, year)
}

// CandidatesURL returns the default TSE CDN URL for candidate registration data for year.
func CandidatesURL(year int) string {
	return candidatesURL(DefaultCDNBaseURL, year)
}

func candidatesURL(base string, year int) string {
	return fmt.Sprintf("%s/consulta_cand/consulta_cand_%d.zip", base, year)
}

// AssetsURL returns the TSE CDN URL for candidate declared assets for year.
func (c *Client) AssetsURL(year int) string {
	return assetsURL(c.cdnBaseURL, year)
}

// AssetsURL returns the default TSE CDN URL for candidate declared assets for year.
func AssetsURL(year int) string {
	return assetsURL(DefaultCDNBaseURL, year)
}

func assetsURL(base string, year int) string {
	return fmt.Sprintf("%s/bem_candidato/bem_candidato_%d.zip", base, year)
}

// AccountsCandidateURLs returns the ordered candidate campaign accounts URLs for year,
// starting with the year-specific naming convention followed by historical fallbacks.
func (c *Client) AccountsCandidateURLs(year int) []string {
	return accountsCandidateURLs(c.cdnBaseURL, year)
}

// AccountsCandidateURLs returns the ordered candidate campaign accounts URLs for year
// using DefaultCDNBaseURL.
func AccountsCandidateURLs(year int) []string {
	return accountsCandidateURLs(DefaultCDNBaseURL, year)
}

func accountsPrimaryURL(base string, year int) string {
	switch year {
	case 2008, 2010, 2016:
		return fmt.Sprintf("%s/prestacao_contas/prestacao_contas_%d.zip", base, year)
	case 2012, 2014:
		return fmt.Sprintf("%s/prestacao_contas/prestacao_final_%d.zip", base, year)
	default:
		return fmt.Sprintf("%s/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_%d.zip", base, year)
	}
}

func accountsCandidateURLs(base string, year int) []string {
	primary := accountsPrimaryURL(base, year)
	candidates := []string{
		fmt.Sprintf("%s/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_%d.zip", base, year),
		fmt.Sprintf("%s/prestacao_contas/prestacao_final_%d.zip", base, year),
		fmt.Sprintf("%s/prestacao_contas/prestacao_contas_%d.zip", base, year),
	}
	urls := make([]string, 0, len(candidates))
	urls = append(urls, primary)
	for _, u := range candidates {
		if u != primary {
			urls = append(urls, u)
		}
	}
	return urls
}

// ResultsURL returns the TSE CDN URL for voting results by municipality/zone for year.
func (c *Client) ResultsURL(year int) string {
	return resultsURL(c.cdnBaseURL, year)
}

// ResultsURL returns the default TSE CDN URL for voting results by municipality/zone for year.
func ResultsURL(year int) string {
	return resultsURL(DefaultCDNBaseURL, year)
}

func resultsURL(base string, year int) string {
	return fmt.Sprintf("%s/votacao_candidato_munzona/votacao_candidato_munzona_%d.zip", base, year)
}

// ElectorateURL returns the TSE CDN URL for electorate profile data for year.
func (c *Client) ElectorateURL(year int) string {
	return electorateURL(c.cdnBaseURL, year)
}

// ElectorateURL returns the default TSE CDN URL for electorate profile data for year.
func ElectorateURL(year int) string {
	return electorateURL(DefaultCDNBaseURL, year)
}

func electorateURL(base string, year int) string {
	return fmt.Sprintf("%s/perfil_eleitorado/perfil_eleitorado_%d.zip", base, year)
}

// MunicipalityCrosswalkURL returns the TSE CDN URL for the TSE x IBGE municipality crosswalk.
func (c *Client) MunicipalityCrosswalkURL() string {
	return municipalityCrosswalkURL(c.cdnBaseURL)
}

// MunicipalityCrosswalkURL returns the default TSE CDN URL for the TSE x IBGE municipality crosswalk.
func MunicipalityCrosswalkURL() string {
	return municipalityCrosswalkURL(DefaultCDNBaseURL)
}

func municipalityCrosswalkURL(base string) string {
	return strings.TrimRight(base, "/") + "/municipio_tse_ibge/municipio_tse_ibge.zip"
}

// PhotosURL returns the TSE CDN URL for candidate photo archives for year and UF.
func (c *Client) PhotosURL(year int, uf string) string {
	return photosURL(c.photosBaseURL, year, uf)
}

// PhotosURL returns the default TSE CDN URL for candidate photo archives for year and UF.
func PhotosURL(year int, uf string) string {
	return photosURL(DefaultPhotosBaseURL, year, uf)
}

func photosURL(base string, year int, uf string) string {
	cleanUF := strings.ToUpper(strings.TrimSpace(uf))
	return fmt.Sprintf("%s/eleicoes/eleicoes%d/fotos/foto_cand%d_%s_div.zip", strings.TrimRight(base, "/"), year, year, cleanUF)
}
