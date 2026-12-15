package pncp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
)

func TestContratacoesPorPublicacaoPaginationAndQuery(t *testing.T) {
	var seenQueries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/contratacoes/publicacao" {
			http.NotFound(w, r)
			return
		}
		seenQueries = append(seenQueries, r.URL.RawQuery)
		q := r.URL.Query()
		if q.Get("dataInicial") != "20250101" || q.Get("dataFinal") != "20250131" {
			t.Fatalf("unexpected dates: %v", q)
		}
		if q.Get("codigoModalidadeContratacao") != "6" || q.Get("uf") != "RS" || q.Get("cnpj") != "00394494000136" {
			t.Fatalf("unexpected filter params: %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 3,
				"totalPaginas": 2,
				"numeroPagina": 1,
				"paginasRestantes": 1,
				"empty": false,
				"data": [
					{
						"numeroControlePNCP": "00394494000136-1-000001/2025",
						"anoCompra": 2025,
						"sequencialCompra": 1,
						"objetoCompra": "Aquisição de equipamentos",
						"valorTotalEstimado": 15000.50,
						"orgaoEntidade": {"cnpj": "00394494000136", "razaoSocial": "União Federal"},
						"unidadeOrgao": {"codigoUnidade": "1001", "nomeUnidade": "UASG 1001", "ufSigla": "RS"}
					},
					{
						"numeroControlePNCP": "00394494000136-1-000002/2025",
						"anoCompra": 2025,
						"sequencialCompra": 2,
						"objetoCompra": "Serviços de TI",
						"orgaoEntidade": {"cnpj": "00394494000136", "razaoSocial": "União Federal"},
						"unidadeOrgao": {"codigoUnidade": "1001", "nomeUnidade": "UASG 1001", "ufSigla": "RS"}
					}
				]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"totalRegistros": 3,
				"totalPaginas": 2,
				"numeroPagina": 2,
				"paginasRestantes": 0,
				"empty": false,
				"data": [
					{
						"numeroControlePNCP": "00394494000136-1-000003/2025",
						"anoCompra": 2025,
						"sequencialCompra": 3,
						"objetoCompra": "Material de consumo",
						"orgaoEntidade": {"cnpj": "00394494000136", "razaoSocial": "União Federal"},
						"unidadeOrgao": {"codigoUnidade": "1001", "nomeUnidade": "UASG 1001", "ufSigla": "RS"}
					}
				]
			}`))
		default:
			t.Fatalf("unexpected page %q", q.Get("pagina"))
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))
	res, err := client.ContratacoesPorPublicacao(context.Background(), pncp.ContratacoesParams{
		DataInicial:                 "2025-01-01",
		DataFinal:                   "2025-01-31",
		CodigoModalidadeContratacao: 6,
		UF:                          "rs",
		CNPJ:                        "00.394.494/0001-36",
		TamanhoPagina:               2,
	})
	if err != nil {
		t.Fatalf("ContratacoesPorPublicacao: %v", err)
	}
	if len(res.Contratacoes) != 3 {
		t.Fatalf("got %d contratacoes, want 3", len(res.Contratacoes))
	}
	if res.TotalRegistros != 3 || res.TotalPaginas != 2 || res.NoContent {
		t.Fatalf("unexpected result metadata: %+v", res)
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("got %d manifests, want 2", len(res.Manifests))
	}
	if len(seenQueries) != 2 {
		t.Fatalf("got %d requests, want 2", len(seenQueries))
	}
	if res.Contratacoes[0].SourceRecord != "00394494000136-1-000001/2025" || res.Contratacoes[0].SourceURL == "" {
		t.Fatalf("missing provenance on first contratacao: %+v", res.Contratacoes[0])
	}
}

func TestContratacoesPorPublicacao204NoContent(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/contratacoes/publicacao": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))
	res, err := client.ContratacoesPorPublicacao(context.Background(), pncp.ContratacoesParams{
		DataInicial:                 "20250201",
		DataFinal:                   "20250202",
		CodigoModalidadeContratacao: 6,
	})
	if err != nil {
		t.Fatalf("expected nil error on HTTP 204, got %v", err)
	}
	if !res.NoContent || len(res.Contratacoes) != 0 {
		t.Fatalf("expected NoContent empty result, got %+v", res)
	}
	if len(res.Manifests) != 1 || res.Manifests[0].HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 manifest preserved, got %+v", res.Manifests)
	}
}

func TestContratacoesPorPublicacao204OnSecondPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("pagina") {
		case "1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"totalRegistros": 1,
				"totalPaginas": 2,
				"numeroPagina": 1,
				"paginasRestantes": 1,
				"data": [{"numeroControlePNCP":"00394494000136-1-000001/2025","anoCompra":2025,"sequencialCompra":1,"orgaoEntidade":{"cnpj":"00394494000136"}}]
			}`))
		case "2":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))
	res, err := client.ContratacoesPorPublicacao(context.Background(), pncp.ContratacoesParams{
		DataInicial:                 "20250101",
		DataFinal:                   "20250102",
		CodigoModalidadeContratacao: 6,
		TamanhoPagina:               1,
	})
	if err != nil {
		t.Fatalf("expected nil error when page 2 returns 204, got %v", err)
	}
	if res.NoContent || len(res.Contratacoes) != 1 || len(res.Manifests) != 2 {
		t.Fatalf("unexpected result on page-2 204: %+v", res)
	}
	if res.Manifests[1].HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected second manifest status 204, got %+v", res.Manifests[1])
	}
}

func TestContratacoesPorAtualizacaoAndValidation(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/contratacoes/atualizacao": {
			Body: []byte(`{
				"totalRegistros": 1,
				"totalPaginas": 1,
				"numeroPagina": 1,
				"paginasRestantes": 0,
				"data": [{"numeroControlePNCP":"00394494000136-1-000009/2025","anoCompra":2025,"sequencialCompra":9,"orgaoEntidade":{"cnpj":"00394494000136"}}]
			}`),
			ContentType: "application/json",
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))

	if _, err := client.ContratacoesPorAtualizacao(context.Background(), pncp.ContratacoesParams{
		DataInicial:                 "2025-02-10",
		DataFinal:                   "2025-02-01",
		CodigoModalidadeContratacao: 6,
	}); !errors.Is(err, pncp.ErrInvalidDateRange) {
		t.Fatalf("got err=%v, want ErrInvalidDateRange", err)
	}

	if _, err := client.ContratacoesPorPublicacao(context.Background(), pncp.ContratacoesParams{
		DataInicial: "20250201",
		DataFinal:   "20250202",
	}); !errors.Is(err, pncp.ErrInvalidParams) {
		t.Fatalf("got err=%v, want ErrInvalidParams", err)
	}

	res, err := client.ContratacoesPorAtualizacao(context.Background(), pncp.ContratacoesParams{
		DataInicial:                 "20250201",
		DataFinal:                   "20250202",
		CodigoModalidadeContratacao: 6,
	})
	if err != nil {
		t.Fatalf("ContratacoesPorAtualizacao: %v", err)
	}
	if len(res.Contratacoes) != 1 || len(res.Manifests) != 1 {
		t.Fatalf("unexpected atualizacao result: %+v", res)
	}
}

func TestContratacaoSingleAndNotFound(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/10": {
			Body: []byte(`{
				"numeroControlePNCP": "00394494000136-1-000010/2025",
				"anoCompra": 2025,
				"sequencialCompra": 10,
				"objetoCompra": "Contratação de serviço",
				"srp": true,
				"orgaoEntidade": {"cnpj": "00394494000136", "razaoSocial": "Ministério"},
				"unidadeOrgao": {"codigoUnidade": "2001", "nomeUnidade": "Coordenação"}
			}`),
			ContentType: "application/json",
		},
		"/orgaos/00394494000136/compras/2025/11": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithConsultaBaseURL(srv.URL))

	res, err := client.Contratacao(context.Background(), pncp.CompraRef{
		CNPJ:       "00394494000136",
		Ano:        2025,
		Sequencial: 10,
	}, 0)
	if err != nil {
		t.Fatalf("Contratacao: %v", err)
	}
	if res.Contratacao == nil || res.Contratacao.NumeroControlePNCP != "00394494000136-1-000010/2025" {
		t.Fatalf("unexpected contratacao: %+v", res)
	}
	if res.Manifest.HTTPStatus != http.StatusOK || res.Contratacao.SourceRecord == "" {
		t.Fatalf("unexpected manifest/provenance: %+v", res)
	}

	res204, err := client.Contratacao(context.Background(), pncp.CompraRef{
		CNPJ:       "00394494000136",
		Ano:        2025,
		Sequencial: 11,
	}, 0)
	if err != nil {
		t.Fatalf("Contratacao 204: %v", err)
	}
	if !res204.NoContent || res204.Manifest.HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 result, got %+v", res204)
	}

	_, err = client.Contratacao(context.Background(), pncp.CompraRef{
		CNPJ:       "00394494000136",
		Ano:        2025,
		Sequencial: 999,
	}, 0)
	if !coleta.IsNotFound(err) {
		t.Fatalf("expected 404 NotFound, got %v", err)
	}
}
