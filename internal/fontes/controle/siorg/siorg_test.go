package siorg_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/siorg"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithBaseDelay(0),
		coleta.WithMaxDelay(0),
		coleta.WithMaxAttempts(2),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestSIORGEndpointsAndDePara(t *testing.T) {
	unidadeJSON := `{
		"servico": {"codigoErro": 0, "mensagem": "Sucesso", "versaoServico": "1.0"},
		"unidade": {
			"codigoUnidade": "https://estruturaorganizacional.dados.gov.br/id/unidade-organizacional/26",
			"codigoOrgaoEntidade": "https://estruturaorganizacional.dados.gov.br/id/orgao-entidade/26",
			"codigoUnidadePai": "",
			"nome": "Ministério da Gestão e da Inovação em Serviços Públicos",
			"sigla": "MGI",
			"cnpj": "00.489.828/0001-55",
			"codigoSiafi": "46000",
			"codigoUasg": "170607",
			"codigoUg": "170607",
			"esfera": "Federal",
			"poder": "Executivo",
			"naturezaJuridica": "Administração Direta",
			"tipoUnidade": "Órgão",
			"situacao": "ATIVA",
			"dataInicioVigencia": "2023-01-01",
			"atoNormativo": "MP 1.154/2023",
			"uf": "DF",
			"municipio": "Brasília",
			"codigoIbgeMunicipio": 5300108
		}
	}`

	estruturaCompletaJSON := `{
		"servico": {"codigoErro": 0},
		"unidades": [
			{
				"codigoUnidade": 26,
				"codigoOrgaoEntidade": 26,
				"codigoUnidadePai": null,
				"nome": "Ministério da Gestão e da Inovação em Serviços Públicos",
				"sigla": "MGI",
				"cnpj": "00.489.828/0001-55",
				"codigoSiafi": "46000",
				"codigoUasg": "170607",
				"codigoUg": "170607",
				"esfera": "Federal",
				"poder": "Executivo",
				"tipoUnidade": "Órgão",
				"situacao": "ATIVA",
				"dataInicioVigencia": "2023-01-01"
			},
			{
				"codigoUnidade": 2401,
				"codigoOrgaoEntidade": 26,
				"codigoUnidadePai": 26,
				"nome": "Secretaria de Gestão e Inovação",
				"sigla": "SEGES",
				"cnpj": "00.489.828/0002-36",
				"codigoSiafi": "46001",
				"codigoUasg": "201057",
				"codigoUg": "201057",
				"esfera": "Federal",
				"poder": "Executivo",
				"tipoUnidade": "Unidade Administrativa",
				"situacao": "ATIVA",
				"dataInicioVigencia": "2023-01-01"
			}
		]
	}`

	esferasJSON := `{"servico": {"codigoErro": 0}, "esferas": [{"codigoEsfera": 1, "nome": "Federal"}]}`
	poderesJSON := `{"servico": {"codigoErro": 0}, "poderes": [{"codigoPoder": 1, "nome": "Executivo"}]}`
	tiposJSON := `{"servico": {"codigoErro": 0}, "tiposUnidade": [{"codigoTipoUnidade": 1, "nome": "Órgão"}]}`
	naturezasJSON := `{"servico": {"codigoErro": 0}, "naturezasJuridicas": [{"codigoNaturezaJuridica": 1, "nome": "Administração Direta"}]}`

	var seenQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/doc/unidade-organizacional/26":
			_, _ = w.Write([]byte(unidadeJSON))
		case "/doc/estrutura-organizacional/completa", "/doc/estrutura-organizacional/resumida":
			seenQuery = r.URL.RawQuery
			_, _ = w.Write([]byte(estruturaCompletaJSON))
		case "/doc/esfera":
			_, _ = w.Write([]byte(esferasJSON))
		case "/doc/poder":
			_, _ = w.Write([]byte(poderesJSON))
		case "/doc/tipo-unidade":
			_, _ = w.Write([]byte(tiposJSON))
		case "/doc/natureza-juridica":
			_, _ = w.Write([]byte(naturezasJSON))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := siorg.NewClient(newTestColetaClient(t), siorg.WithBaseURL(srv.URL))
	ctx := context.Background()

	u, m1, err := client.Unidade(ctx, "26")
	if err != nil {
		t.Fatalf("Unidade: %v", err)
	}
	if m1.HTTPStatus != http.StatusOK || m1.SHA256 == "" {
		t.Fatalf("invalid manifest: %+v", m1)
	}
	if u.CodigoSIORG != "26" || u.URI == "" || u.CodigoSIAFI != "46000" || u.CodigoUASG != "170607" || u.CodigoIBGEMunicipio != "5300108" {
		t.Fatalf("unexpected unidade: %+v", u)
	}

	orgaos, m2, err := client.Orgaos(ctx, siorg.OrgaosParams{CodigoPoder: "1", CodigoEsfera: "1"})
	if err != nil {
		t.Fatalf("Orgaos: %v", err)
	}
	if m2.HTTPStatus != http.StatusOK || !strings.Contains(seenQuery, "codigoPoder=1") {
		t.Fatalf("unexpected query=%q manifest=%+v", seenQuery, m2)
	}
	if len(orgaos) != 1 || orgaos[0].Sigla != "MGI" {
		t.Fatalf("expected 1 top-level orgao (MGI), got %+v", orgaos)
	}

	orgaosAll, _, err := client.Orgaos(ctx, siorg.OrgaosParams{IncluirSubunidades: true, Detalhado: true})
	if err != nil {
		t.Fatalf("Orgaos(IncluirSubunidades): %v", err)
	}
	if len(orgaosAll) != 2 {
		t.Fatalf("got %d items with IncluirSubunidades, want 2", len(orgaosAll))
	}

	dePara, m3, err := client.DePara(ctx, siorg.EstruturaParams{DataReferencia: "2024-06-01"})
	if err != nil {
		t.Fatalf("DePara: %v", err)
	}
	if m3.HTTPStatus != http.StatusOK || len(dePara) != 2 {
		t.Fatalf("unexpected DePara: len=%d manifest=%+v", len(dePara), m3)
	}
	if dePara[1].CodigoSIORG != "2401" || dePara[1].CodigoSIAFI != "46001" || dePara[1].CodigoUASG != "201057" || dePara[1].CNPJ != "00.489.828/0002-36" || dePara[1].DataInicioVigencia != "2023-01-01" {
		t.Fatalf("unexpected DePara[1]: %+v", dePara[1])
	}

	esferas, _, err := client.Esferas(ctx)
	if err != nil || len(esferas) != 1 || esferas[0].Nome != "Federal" {
		t.Fatalf("Esferas: err=%v items=%+v", err, esferas)
	}
	poderes, _, err := client.Poderes(ctx)
	if err != nil || len(poderes) != 1 || poderes[0].Nome != "Executivo" {
		t.Fatalf("Poderes: err=%v items=%+v", err, poderes)
	}
	tipos, _, err := client.TiposUnidade(ctx)
	if err != nil || len(tipos) != 1 || tipos[0].Nome != "Órgão" {
		t.Fatalf("TiposUnidade: err=%v items=%+v", err, tipos)
	}
	naturezas, _, err := client.NaturezasJuridicas(ctx)
	if err != nil || len(naturezas) != 1 || naturezas[0].Nome != "Administração Direta" {
		t.Fatalf("NaturezasJuridicas: err=%v items=%+v", err, naturezas)
	}

	// Direct io.Reader parsing tests.
	parsedUnit, err := siorg.ParseUnidade(strings.NewReader(unidadeJSON))
	if err != nil || parsedUnit.Sigla != "MGI" {
		t.Fatalf("ParseUnidade: err=%v unit=%+v", err, parsedUnit)
	}
	var parsedAll []siorg.UnidadeOrganizacional
	if err := siorg.ParseEstrutura(strings.NewReader(estruturaCompletaJSON), func(item siorg.UnidadeOrganizacional) error {
		parsedAll = append(parsedAll, item)
		return nil
	}); err != nil || len(parsedAll) != 2 {
		t.Fatalf("ParseEstrutura: err=%v len=%d", err, len(parsedAll))
	}
	var parsedOrgaos []siorg.Orgao
	if err := siorg.ParseOrgaos(strings.NewReader(estruturaCompletaJSON), func(o siorg.Orgao) error {
		parsedOrgaos = append(parsedOrgaos, o)
		return nil
	}); err != nil || len(parsedOrgaos) != 1 {
		t.Fatalf("ParseOrgaos: err=%v len=%d", err, len(parsedOrgaos))
	}
}

func TestSIORGErrors(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/doc/unidade-organizacional/999": {
			ContentType: "application/json",
			Body:        []byte(`{"servico": {"codigoErro": 12, "mensagem": "Unidade não encontrada"}}`),
		},
		"/doc/unidade-organizacional/html": {
			ContentType: "text/html",
			Body:        []byte(`<!doctype html><html><body>Erro</body></html>`),
		},
	})

	nilClient := siorg.NewClient(nil)
	if _, _, err := nilClient.Unidade(context.Background(), "26"); !errors.Is(err, siorg.ErrNilClient) {
		t.Fatalf("got err=%v, want ErrNilClient", err)
	}

	client := siorg.NewClient(newTestColetaClient(t), siorg.WithBaseURL(srv.URL))
	if _, _, err := client.Unidade(context.Background(), "  "); !errors.Is(err, siorg.ErrInvalidCode) {
		t.Fatalf("got err=%v, want ErrInvalidCode", err)
	}

	_, _, err := client.Unidade(context.Background(), "999")
	if !errors.Is(err, siorg.ErrAPIError) {
		t.Fatalf("got err=%v, want ErrAPIError", err)
	}
	var apiErr *siorg.APIError
	if !errors.As(err, &apiErr) || apiErr.CodigoErro != 12 {
		t.Fatalf("unexpected APIError: %v", err)
	}

	if _, _, err := client.Unidade(context.Background(), "html"); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("got err=%v, want ErrUnexpectedHTML", err)
	}
	if _, _, err := client.Unidade(context.Background(), "404"); !coleta.IsNotFound(err) {
		t.Fatalf("got err=%v, want IsNotFound", err)
	}
}
