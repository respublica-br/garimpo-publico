package transferegov_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
)

func TestPlanosAcaoEspeciaisAndDerivedTotal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/especiais/planos-acao-especiais":
			if r.URL.Query().Get("id_plano_acao") == "PA-99" {
				_, _ = w.Write([]byte(`{"id_plano_acao":"PA-99","codigo_plano_acao":"09032025-0099","valor_custeio_plano_acao":"200.000,00","valor_investimento_plano_acao":300000.50}`))
				return
			}
			if r.URL.Query().Get("codigo_ibge") != "3550308" {
				t.Fatalf("unexpected codigo_ibge query: %v", r.URL.Query())
			}
			_, _ = w.Write([]byte(`{
				"totalRegistros": 2,
				"totalPaginas": 1,
				"paginasRestantes": 0,
				"data": [
					{
						"id_plano_acao": "PA-1",
						"codigo_plano_acao": "09032025-0001",
						"cnpj_beneficiario": "46.395.000/0001-39",
						"nome_beneficiario": "Município de São Paulo",
						"codigo_ibge": "3550308",
						"uf": "SP",
						"ano_emenda_parlamentar": 2025,
						"numero_emenda": "202512340001",
						"nome_parlamentar": "Deputado Exemplo",
						"situacao_plano_acao": "Ciente",
						"valor_custeio_plano_acao": "100.000,25",
						"valor_investimento_plano_acao": "250.000,75"
					},
					{
						"id_plano_acao": "PA-2",
						"codigo_plano_acao": "09032025-0002",
						"cnpj_beneficiario": "46395000000139",
						"codigo_ibge": "3550308",
						"uf": "SP",
						"ano_emenda_parlamentar": 2025,
						"valor_total_plano_acao": 500000.00
					}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	res, err := client.PlanosAcaoEspeciais(ctx, transferegov.PlanosAcaoParams{
		CodigoIBGE: "3550308",
		Ano:        2025,
	})
	if err != nil {
		t.Fatalf("PlanosAcaoEspeciais: %v", err)
	}
	if len(res.PlanosAcao) != 2 || !res.Complete {
		t.Fatalf("unexpected result: %+v", res)
	}
	assertManifestsValid(t, res.Manifests, 1)

	pa := res.PlanosAcao[0]
	if pa.ValorCusteio.Cents != 10000025 || pa.ValorInvestimento.Cents != 25000075 || pa.ValorTotal.Cents != 35000100 {
		t.Fatalf("unexpected centavos: custeio=%+v inv=%+v total=%+v", pa.ValorCusteio, pa.ValorInvestimento, pa.ValorTotal)
	}
	if pa.SourceRecord != "especiais:plano_acao:09032025-0001" {
		t.Fatalf("unexpected SourceRecord: %q", pa.SourceRecord)
	}

	single, err := client.PlanoAcaoEspecialPorID(ctx, "PA-99", 0)
	if err != nil || single.PlanoAcao == nil || single.PlanoAcao.ValorTotal.Cents != 50000050 {
		t.Fatalf("PlanoAcaoEspecialPorID got (%+v, %v)", single, err)
	}
}

func TestEmendasEspeciaisLinksNextPaginationAndStreamStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/especiais/emendas-especiais" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"data": [
					{"id_emenda": "E1", "numero_emenda": "20250001", "ano_emenda": 2025, "nome_parlamentar": "Senador A", "valor_custeio": 100000.00, "valor_investimento": 50000.00}
				],
				"links": {"next": "/especiais/emendas-especiais?pagina=2"}
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"data": [
					{"id_emenda": "E2", "numero_emenda": "20250002", "ano_emenda": 2025, "nome_parlamentar": "Deputado B", "valor_indicado": "200.000,00"}
				],
				"links": {"next": ""}
			}`))
		default:
			t.Fatalf("unexpected page %q", r.URL.Query().Get("pagina"))
		}
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	res, err := client.EmendasEspeciais(ctx, transferegov.EmendasEspeciaisParams{
		AnoEmenda: 2025,
	})
	if err != nil {
		t.Fatalf("EmendasEspeciais: %v", err)
	}
	if len(res.Emendas) != 2 || !res.Complete || res.PagesFetched != 2 {
		t.Fatalf("unexpected emendas result: %+v", res)
	}
	if res.Emendas[0].ValorIndicado.Cents != 15000000 || res.Emendas[1].ValorIndicado.Cents != 20000000 {
		t.Fatalf("unexpected emenda centavos: %+v", res.Emendas)
	}

	stopErr := errors.New("stop early")
	cov, err := client.StreamEmendasEspeciais(ctx, transferegov.EmendasEspeciaisParams{AnoEmenda: 2025}, func(e transferegov.EmendaEspecial) error {
		return stopErr
	})
	if !errors.Is(err, stopErr) || cov == nil || cov.Retrieved != 0 {
		t.Fatalf("expected stopErr with cov.Retrieved=0, got cov=%+v err=%v", cov, err)
	}
}
