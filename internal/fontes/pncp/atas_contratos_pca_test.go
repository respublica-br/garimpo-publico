package pncp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
)

func TestAtasPaginationAnd204(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/atas" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("cnpj") != "00394494000136" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 2,
				"totalPaginas": 2,
				"numeroPagina": 1,
				"paginasRestantes": 1,
				"data": [{
					"numeroControlePNCPAta": "00394494000136-1-000001/2025-000001",
					"numeroAtaRegistroPreco": "10/2025",
					"anoAta": 2025,
					"dataVigenciaInicio": "2025-01-01",
					"dataVigenciaFim": "2025-12-31",
					"cnpjOrgao": "00394494000136"
				}]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 2,
				"totalPaginas": 2,
				"numeroPagina": 2,
				"paginasRestantes": 0,
				"data": [{
					"numeroControlePNCPAta": "00394494000136-1-000002/2025-000001",
					"numeroAtaRegistroPreco": "11/2025",
					"anoAta": 2025,
					"cnpjOrgao": "00394494000136"
				}]
			}`))
		default:
			t.Fatalf("unexpected page %q", q.Get("pagina"))
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))

	res, err := client.Atas(context.Background(), pncp.AtasParams{
		DataInicial:   "2025-01-01",
		DataFinal:     "2025-12-31",
		CNPJ:          "00.394.494/0001-36",
		TamanhoPagina: 1,
	})
	if err != nil {
		t.Fatalf("Atas: %v", err)
	}
	if len(res.Atas) != 2 || len(res.Manifests) != 2 || res.NoContent {
		t.Fatalf("unexpected atas result: %+v", res)
	}
	if res.Atas[0].SourceRecord != "00394494000136-1-000001/2025-000001" {
		t.Fatalf("unexpected ata provenance: %+v", res.Atas[0])
	}

	emptyRes, err := client.Atas(context.Background(), pncp.AtasParams{
		DataInicial: "20250101",
		DataFinal:   "20250102",
	})
	if err != nil || !emptyRes.NoContent || len(emptyRes.Manifests) != 1 || emptyRes.Manifests[0].HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 empty atas, got %+v, err=%v", emptyRes, err)
	}
}

func TestContratosPaginationAnd204(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/contratos" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("cnpjOrgao") == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if q.Get("cnpjOrgao") != "00394494000136" {
			t.Fatalf("unexpected cnpjOrgao: %q", q.Get("cnpjOrgao"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"totalRegistros": 1,
			"totalPaginas": 1,
			"numeroPagina": 1,
			"paginasRestantes": 0,
			"data": [{
				"numeroControlePNCP": "00394494000136-2-000001/2025",
				"numeroContratoEmpenho": "123/2025",
				"anoContrato": 2025,
				"niFornecedor": "11222333000181",
				"valorGlobal": 150000.00,
				"orgaoEntidade": {"cnpj": "00394494000136", "razaoSocial": "União"}
			}]
		}`))
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))

	res, err := client.Contratos(context.Background(), pncp.ContratosParams{
		DataInicial: "2025-01-01",
		DataFinal:   "2025-01-31",
		CNPJOrgao:   "00394494000136",
	})
	if err != nil {
		t.Fatalf("Contratos: %v", err)
	}
	if len(res.Contratos) != 1 || res.Contratos[0].ValorGlobal == nil || *res.Contratos[0].ValorGlobal != 150000.0 {
		t.Fatalf("unexpected contratos result: %+v", res)
	}
	if len(res.Manifests) != 1 || res.Contratos[0].SourceRecord != "00394494000136-2-000001/2025" {
		t.Fatalf("unexpected contratos provenance: %+v", res)
	}

	emptyRes, err := client.Contratos(context.Background(), pncp.ContratosParams{
		DataInicial: "20250101",
		DataFinal:   "20250102",
	})
	if err != nil || !emptyRes.NoContent || emptyRes.Manifests[0].HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 empty contratos, got %+v, err=%v", emptyRes, err)
	}
}

func TestPCAAndUserRouteAnd204(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/pca/": {
			Body: []byte(`{
				"totalRegistros": 1,
				"totalPaginas": 1,
				"numeroPagina": 1,
				"paginasRestantes": 0,
				"data": [{
					"idPcaPncp": "00394494000136-0-000001/2025",
					"anoPca": 2025,
					"orgaoEntidadeCnpj": "00394494000136",
					"codigoUnidade": "1001",
					"Lista": [{
						"numeroItem": 1,
						"descricaoItem": "Computadores",
						"quantidadeEstimada": 20,
						"valorTotal": 80000.0
					}]
				}]
			}`),
			ContentType: "application/json",
		},
		"/pca/usuario": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))

	if _, err := client.PCA(context.Background(), pncp.PCAParams{}); !errors.Is(err, pncp.ErrInvalidParams) {
		t.Fatalf("got err=%v, want ErrInvalidParams", err)
	}

	res, err := client.PCA(context.Background(), pncp.PCAParams{
		AnoPCA:                      2025,
		CodigoClassificacaoSuperior: "1",
	})
	if err != nil {
		t.Fatalf("PCA: %v", err)
	}
	if len(res.PCAs) != 1 || len(res.PCAs[0].Itens) != 1 || res.PCAs[0].Itens[0].DescricaoItem != "Computadores" {
		t.Fatalf("unexpected PCA result: %+v", res)
	}
	if len(res.Manifests) != 1 || res.PCAs[0].SourceRecord != "00394494000136-0-000001/2025" {
		t.Fatalf("unexpected PCA provenance: %+v", res)
	}

	res204, err := client.PCA(context.Background(), pncp.PCAParams{
		AnoPCA:    2025,
		IDUsuario: 99,
	})
	if err != nil || !res204.NoContent || res204.Manifests[0].HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 PCA usuario, got %+v, err=%v", res204, err)
	}
}
