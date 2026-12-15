package pncp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
)

func makeTestItemsJSON(start, count int) []byte {
	items := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		num := start + i
		items = append(items, map[string]any{
			"numeroItem":            num,
			"descricao":             fmt.Sprintf("Item %d", num),
			"materialOuServico":     "M",
			"quantidade":            10.0,
			"unidadeMedida":         "UN",
			"valorUnitarioEstimado": 12.5,
			"valorTotal":            125.0,
		})
	}
	b, _ := json.Marshal(items)
	return b
}

func TestItensExplicitTamanhoPagina500AndCountValidation(t *testing.T) {
	var seenTamanho []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/orgaos/00394494000136/compras/2025/1/itens/quantidade":
			_, _ = w.Write([]byte("525"))
		case "/orgaos/00394494000136/compras/2025/1/itens":
			q := r.URL.Query()
			seenTamanho = append(seenTamanho, q.Get("tamanhoPagina"))
			if q.Get("tamanhoPagina") != "500" {
				t.Fatalf("expected explicit tamanhoPagina=500, got %q", q.Get("tamanhoPagina"))
			}
			switch q.Get("pagina") {
			case "1":
				_, _ = w.Write(makeTestItemsJSON(1, 500))
			case "2":
				_, _ = w.Write(makeTestItemsJSON(501, 25))
			default:
				t.Fatalf("unexpected page %q", q.Get("pagina"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithPNCPBaseURL(srv.URL))
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 1}

	res, err := client.Itens(context.Background(), ref, pncp.ItensParams{})
	if err != nil {
		t.Fatalf("Itens: %v", err)
	}
	if res.Partial || !res.CountVerified || res.ExpectedCount == nil || *res.ExpectedCount != 525 {
		t.Fatalf("unexpected count validation state: %+v", res)
	}
	if res.RetrievedCount != 525 || len(res.Itens) != 525 {
		t.Fatalf("got %d items, want 525", len(res.Itens))
	}
	if len(res.Manifests) != 3 {
		t.Fatalf("got %d manifests, want 3 (quantidade + 2 pages)", len(res.Manifests))
	}
	if len(seenTamanho) != 2 {
		t.Fatalf("got %d page requests, want 2", len(seenTamanho))
	}
	if res.Itens[524].NumeroItem != 525 || res.Itens[524].SourceRecord != "00394494000136/2025/1#525" {
		t.Fatalf("unexpected last item: %+v", res.Itens[524])
	}
}

func TestItensCountMismatchSignalsPartial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/orgaos/00394494000136/compras/2025/2/itens/quantidade":
			_, _ = w.Write([]byte("15"))
		case "/orgaos/00394494000136/compras/2025/2/itens":
			if r.URL.Query().Get("pagina") == "1" {
				// Simulates silent 10-item truncation even with tamanhoPagina=500.
				_, _ = w.Write(makeTestItemsJSON(1, 10))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithPNCPBaseURL(srv.URL))
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 2}

	res, err := client.Itens(context.Background(), ref, pncp.ItensParams{})
	if !errors.Is(err, pncp.ErrPartialCoverage) || !errors.Is(err, pncp.ErrItemCountMismatch) {
		t.Fatalf("got err=%v, want ErrPartialCoverage wrapping ErrItemCountMismatch", err)
	}
	if res == nil || !res.Partial || res.RetrievedCount != 10 || *res.ExpectedCount != 15 {
		t.Fatalf("unexpected partial result: %+v", res)
	}
}

func TestItensIntermittent403And404RetriesAndSucceeds(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/orgaos/00394494000136/compras/2025/3/itens/quantidade":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("2"))
		case "/orgaos/00394494000136/compras/2025/3/itens":
			n := attempts.Add(1)
			if n == 1 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if n == 2 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(makeTestItemsJSON(1, 2))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(
		newTestColetaClient(t),
		pncp.WithPNCPBaseURL(srv.URL),
		pncp.WithItemRetryAttempts(2),
		pncp.WithItemRetryDelay(0),
	)
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 3}

	res, err := client.Itens(context.Background(), ref, pncp.ItensParams{CacheDays: 7})
	if err != nil {
		t.Fatalf("expected retry to recover from intermittent 403/404, got %v", err)
	}
	if res.Partial || len(res.Itens) != 2 || attempts.Load() != 3 {
		t.Fatalf("unexpected result=%+v attempts=%d", res, attempts.Load())
	}
}

func TestItensPersistent403And404WithParent200NeverSilentEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/orgaos/00394494000136/compras/2025/4":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"numeroControlePNCP":"00394494000136-1-000004/2025","anoCompra":2025,"sequencialCompra":4,"orgaoEntidade":{"cnpj":"00394494000136"}}`))
		case "/orgaos/00394494000136/compras/2025/4/itens/quantidade":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("5"))
		case "/orgaos/00394494000136/compras/2025/4/itens":
			w.WriteHeader(http.StatusNotFound)
		case "/orgaos/00394494000136/compras/2025/5/itens/quantidade":
			w.WriteHeader(http.StatusForbidden)
		case "/orgaos/00394494000136/compras/2025/5/itens":
			w.WriteHeader(http.StatusForbidden)
		case "/orgaos/00394494000136/compras/2025/6/itens/quantidade":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("3"))
		case "/orgaos/00394494000136/compras/2025/6/itens":
			if r.URL.Query().Get("pagina") == "1" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(makeTestItemsJSON(1, 2))
				return
			}
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := pncp.NewClient(
		newTestColetaClient(t),
		pncp.WithConsultaBaseURL(srv.URL),
		pncp.WithPNCPBaseURL(srv.URL),
		pncp.WithItemRetryAttempts(1),
		pncp.WithItemRetryDelay(0),
	)

	// Parent 200, /itens persistent 404.
	ref4 := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 4}
	parent, err := client.Contratacao(context.Background(), ref4, 0)
	if err != nil || parent.Contratacao == nil {
		t.Fatalf("expected parent 200, got %+v, err=%v", parent, err)
	}
	res4, err := client.Itens(context.Background(), ref4, pncp.ItensParams{})
	if !errors.Is(err, pncp.ErrPartialCoverage) || !coleta.IsNotFound(err) {
		t.Fatalf("expected ErrPartialCoverage wrapping 404, got %v", err)
	}
	if res4 == nil || !res4.Partial || res4.PartialStatusCode != http.StatusNotFound {
		t.Fatalf("expected partial=true status=404, got %+v", res4)
	}
	if len(res4.Manifests) < 2 {
		t.Fatalf("expected quantidade + 404 manifests preserved, got %+v", res4.Manifests)
	}

	// Persistent 403 on page 1.
	ref5 := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 5}
	res5, err := client.Itens(context.Background(), ref5, pncp.ItensParams{})
	var httpErr *coleta.HTTPError
	if !errors.Is(err, pncp.ErrPartialCoverage) || !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected ErrPartialCoverage wrapping 403, got %v", err)
	}
	if res5 == nil || !res5.Partial || res5.PartialStatusCode != http.StatusForbidden {
		t.Fatalf("expected partial=true status=403, got %+v", res5)
	}

	// Page 1 returns 2 items, page 2 fails with 403 -> partial items preserved.
	ref6 := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 6}
	res6, err := client.Itens(context.Background(), ref6, pncp.ItensParams{TamanhoPagina: 2})
	if !errors.Is(err, pncp.ErrPartialCoverage) {
		t.Fatalf("expected ErrPartialCoverage on page 2 403, got %v", err)
	}
	if res6 == nil || !res6.Partial || len(res6.Itens) != 2 || res6.RetrievedCount != 2 {
		t.Fatalf("expected 2 partial items preserved, got %+v", res6)
	}
}

func TestItensLegitimate204WhenExpectedZero(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/7/itens/quantidade": {
			Body:        []byte("0"),
			ContentType: "application/json",
		},
		"/orgaos/00394494000136/compras/2025/7/itens": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithPNCPBaseURL(srv.URL))
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 7}
	res, err := client.Itens(context.Background(), ref, pncp.ItensParams{})
	if err != nil {
		t.Fatalf("expected nil err for legitimate 0 items + 204, got %v", err)
	}
	if res.Partial || !res.NoContent || !res.CountVerified || len(res.Itens) != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("expected 2 manifests, got %d", len(res.Manifests))
	}
}

func TestItensPaginationCycleDetection(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/8/itens/quantidade": {
			Body:        []byte("4"),
			ContentType: "application/json",
		},
		"/orgaos/00394494000136/compras/2025/8/itens": {
			Body:        makeTestItemsJSON(1, 2),
			ContentType: "application/json",
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithPNCPBaseURL(srv.URL))
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 8}
	_, err := client.Itens(context.Background(), ref, pncp.ItensParams{TamanhoPagina: 2})
	if !errors.Is(err, pncp.ErrPaginationCycle) {
		t.Fatalf("got err=%v, want ErrPaginationCycle", err)
	}
}

func TestResultadosAndArquivos(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/1/itens/1/resultados": {
			Body: []byte(`[{
				"numeroItem": 1,
				"sequencialResultado": 1,
				"niFornecedor": "11222333000181",
				"nomeRazaoSocialFornecedor": "Fornecedor Teste LTDA",
				"quantidadeHomologada": 10,
				"valorUnitarioHomologado": 11.0,
				"valorTotalHomologado": 110.0,
				"dataResultado": "2025-01-20"
			}]`),
			ContentType: "application/json",
		},
		"/orgaos/00394494000136/compras/2025/1/itens/2/resultados": {
			Status: http.StatusNoContent,
		},
		"/orgaos/00394494000136/compras/2025/1/arquivos": {
			Body: []byte(`{
				"documentos": [{
					"sequencialDocumento": 1,
					"titulo": "Edital.pdf",
					"tipoDocumentoId": 2,
					"tipoDocumentoNome": "Edital",
					"url": "https://pncp.gov.br/api/pncp/v1/orgaos/00394494000136/compras/2025/1/arquivos/1"
				}]
			}`),
			ContentType: "application/json",
		},
		"/orgaos/00394494000136/compras/2025/2/arquivos": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(newTestColetaClient(t), pncp.WithPNCPBaseURL(srv.URL))
	ref1 := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 1}
	ref2 := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 2}

	res, err := client.Resultados(context.Background(), ref1, 1, pncp.ResultadosParams{})
	if err != nil {
		t.Fatalf("Resultados: %v", err)
	}
	if len(res.Resultados) != 1 || res.Resultados[0].NIFornecedor != "11222333000181" {
		t.Fatalf("unexpected resultados: %+v", res)
	}
	if res.Manifest.HTTPStatus != http.StatusOK || res.Resultados[0].SourceRecord != "00394494000136/2025/1#1:1" {
		t.Fatalf("unexpected provenance: %+v", res)
	}

	res204, err := client.Resultados(context.Background(), ref1, 2, pncp.ResultadosParams{})
	if err != nil || !res204.NoContent || res204.Manifest.HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 resultados, got %+v, err=%v", res204, err)
	}

	arq, err := client.Arquivos(context.Background(), ref1, pncp.ArquivosParams{})
	if err != nil {
		t.Fatalf("Arquivos: %v", err)
	}
	if len(arq.Arquivos) != 1 || arq.Arquivos[0].Titulo != "Edital.pdf" || arq.Arquivos[0].SourceRecord != "00394494000136/2025/1/arquivos/1" {
		t.Fatalf("unexpected arquivos: %+v", arq)
	}

	arq204, err := client.Arquivos(context.Background(), ref2, pncp.ArquivosParams{})
	if err != nil || !arq204.NoContent || arq204.Manifest.HTTPStatus != http.StatusNoContent {
		t.Fatalf("expected 204 arquivos, got %+v, err=%v", arq204, err)
	}

	if _, err := client.Resultados(context.Background(), ref1, 0, pncp.ResultadosParams{}); !errors.Is(err, pncp.ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for numeroItem=0, got %v", err)
	}
	if _, err := client.Arquivos(context.Background(), pncp.CompraRef{CNPJ: "123", Ano: 2025, Sequencial: 1}, pncp.ArquivosParams{}); !errors.Is(err, pncp.ErrInvalidKey) {
		t.Fatalf("expected ErrInvalidKey for invalid CNPJ, got %v", err)
	}
}

func TestItensCount403WithItens204MarksPartial(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/orgaos/00394494000136/compras/2025/9/itens/quantidade": {
			Status: http.StatusForbidden,
		},
		"/orgaos/00394494000136/compras/2025/9/itens": {
			Status: http.StatusNoContent,
		},
	})

	client := pncp.NewClient(
		newTestColetaClient(t),
		pncp.WithPNCPBaseURL(srv.URL),
		pncp.WithItemRetryAttempts(0),
	)
	ref := pncp.CompraRef{CNPJ: "00394494000136", Ano: 2025, Sequencial: 9}
	res, err := client.Itens(context.Background(), ref, pncp.ItensParams{})
	if !errors.Is(err, pncp.ErrPartialCoverage) {
		t.Fatalf("expected ErrPartialCoverage when quantidade is 403 and itens is 204, got %v", err)
	}
	if res == nil || !res.Partial || res.PartialStatusCode != http.StatusForbidden {
		t.Fatalf("expected partial=true status=403, got %+v", res)
	}
}
