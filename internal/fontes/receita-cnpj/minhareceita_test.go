package receitacnpj

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func TestLookupCNPJ(t *testing.T) {
	ctx := context.Background()
	sampleJSON := []byte(`{
		"cnpj": "00000000000191",
		"identificador_matriz_filial": 1,
		"descricao_identificador_matriz_filial": "MATRIZ",
		"nome_fantasia": "BANCO DO BRASIL",
		"situacao_cadastral": 2,
		"descricao_situacao_cadastral": "ATIVA",
		"data_situacao_cadastral": "2005-11-03",
		"cnae_fiscal": 6422100,
		"cnae_fiscal_descricao": "Bancos múltiplos, com carteira comercial",
		"cnaes_secundarios": [{"codigo": 6499999, "descricao": "Outras atividades"}],
		"uf": "DF",
		"codigo_municipio": 9701,
		"codigo_municipio_ibge": 5300108,
		"municipio": "BRASILIA",
		"razao_social": "BANCO DO BRASIL SA",
		"codigo_natureza_juridica": 2038,
		"natureza_juridica": "Sociedade de Economia Mista",
		"capital_social": 120000000.5,
		"porte": "DEMAIS",
		"codigo_porte": 5,
		"qsa": [
			{
				"identificador_de_socio": 2,
				"nome_socio": "FULANO DE TAL",
				"cnpj_cpf_do_socio": "***123456**",
				"codigo_qualificacao_socio": 10,
				"qualificacao_socio": "Diretor",
				"data_entrada_sociedade": "2023-01-10"
			}
		]
	}`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/00000000000191": {
			Body:        sampleJSON,
			ContentType: "application/json",
			ETag:        `"bb-v1"`,
		},
		"/11222333000181": {
			Body:        []byte(`<!doctype html><html><body>maintenance</body></html>`),
			ContentType: "text/html",
			Status:      http.StatusOK,
		},
	})

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithMinhaReceitaBaseURL(srv.URL))

	res, manifest, err := client.LookupCNPJ(ctx, "00.000.000/0001-91")
	if err != nil {
		t.Fatalf("LookupCNPJ: %v", err)
	}
	if res.CNPJ != "00000000000191" || res.RazaoSocial != "BANCO DO BRASIL SA" {
		t.Errorf("unexpected lookup result: %+v", res)
	}
	if res.CodigoMunicipioIBGE != 5300108 || len(res.QSA) != 1 || res.QSA[0].CNPJCPFDoSocio != "***123456**" {
		t.Errorf("unexpected QSA/IBGE: %+v", res)
	}
	if manifest.SHA256 == "" || manifest.License != DataLicense || manifest.Frequency != DataFrequency {
		t.Errorf("unexpected manifest: %+v", manifest)
	}

	// 404 returns ErrCNPJNotFound.
	if _, _, err := client.LookupCNPJ(ctx, "33.000.167/0001-01"); !errors.Is(err, ErrCNPJNotFound) {
		t.Errorf("404 LookupCNPJ err = %v, want ErrCNPJNotFound", err)
	}

	// HTML-with-200 is rejected via coleta.ErrUnexpectedHTML.
	if _, _, err := client.LookupCNPJ(ctx, "11222333000181"); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Errorf("HTML-200 LookupCNPJ err = %v, want ErrUnexpectedHTML", err)
	}

	// 8-char root or invalid check digit must fail with ErrInvalidCNPJ.
	for _, bad := range []string{"", "00000000", "00.000.000/0001-99"} {
		if _, _, err := client.LookupCNPJ(ctx, bad); !errors.Is(err, ErrInvalidCNPJ) {
			t.Errorf("LookupCNPJ(%q) err = %v, want ErrInvalidCNPJ", bad, err)
		}
	}

	if _, _, err := NewClient(nil).LookupCNPJ(ctx, "00000000000191"); !errors.Is(err, ErrNilClient) {
		t.Errorf("nil client err = %v, want ErrNilClient", err)
	}
}
