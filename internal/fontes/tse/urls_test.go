package tse

import (
	"slices"
	"testing"
)

func TestURLBuilders(t *testing.T) {
	if got, want := CandidatesURL(2022), DefaultCDNBaseURL+"/consulta_cand/consulta_cand_2022.zip"; got != want {
		t.Fatalf("CandidatesURL(2022) = %q, want %q", got, want)
	}
	if got, want := AssetsURL(2022), DefaultCDNBaseURL+"/bem_candidato/bem_candidato_2022.zip"; got != want {
		t.Fatalf("AssetsURL(2022) = %q, want %q", got, want)
	}
	if got, want := ResultsURL(2022), DefaultCDNBaseURL+"/votacao_candidato_munzona/votacao_candidato_munzona_2022.zip"; got != want {
		t.Fatalf("ResultsURL(2022) = %q, want %q", got, want)
	}
	if got, want := ElectorateURL(2022), DefaultCDNBaseURL+"/perfil_eleitorado/perfil_eleitorado_2022.zip"; got != want {
		t.Fatalf("ElectorateURL(2022) = %q, want %q", got, want)
	}
	if got, want := MunicipalityCrosswalkURL(), DefaultCDNBaseURL+"/municipio_tse_ibge/municipio_tse_ibge.zip"; got != want {
		t.Fatalf("MunicipalityCrosswalkURL() = %q, want %q", got, want)
	}
	if got, want := PhotosURL(2022, "sp"), DefaultPhotosBaseURL+"/eleicoes/eleicoes2022/fotos/foto_cand2022_SP_div.zip"; got != want {
		t.Fatalf("PhotosURL(2022, \"sp\") = %q, want %q", got, want)
	}
	customClient := NewClient(nil, WithPhotosBaseURL("https://example.com/sead/"))
	if got, want := customClient.PhotosURL(2022, " SP "), "https://example.com/sead/eleicoes/eleicoes2022/fotos/foto_cand2022_SP_div.zip"; got != want {
		t.Fatalf("customClient.PhotosURL(2022, \" SP \") = %q, want %q", got, want)
	}
}

func TestAccountsCandidateURLs(t *testing.T) {
	cases := []struct {
		year int
		want []string
	}{
		{
			year: 2010,
			want: []string{
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_contas_2010.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_2010.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_final_2010.zip",
			},
		},
		{
			year: 2014,
			want: []string{
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_final_2014.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_2014.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_contas_2014.zip",
			},
		},
		{
			year: 2022,
			want: []string{
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_de_contas_eleitorais_candidatos_2022.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_final_2022.zip",
				DefaultCDNBaseURL + "/prestacao_contas/prestacao_contas_2022.zip",
			},
		},
	}

	for _, tc := range cases {
		got := AccountsCandidateURLs(tc.year)
		if !slices.Equal(got, tc.want) {
			t.Errorf("AccountsCandidateURLs(%d) = %v, want %v", tc.year, got, tc.want)
		}
	}
}
