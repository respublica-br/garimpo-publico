package transferegov_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/transferegov"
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

func assertManifestsValid(t *testing.T, manifests []coleta.Manifest, wantCount int) {
	t.Helper()
	if len(manifests) != wantCount {
		t.Fatalf("got %d manifests, want %d", len(manifests), wantCount)
	}
	for i, m := range manifests {
		if m.URL == "" {
			t.Fatalf("manifest[%d].URL is empty", i)
		}
		if m.SHA256 == "" {
			t.Fatalf("manifest[%d].SHA256 is empty", i)
		}
		if m.HTTPStatus == 0 {
			t.Fatalf("manifest[%d].HTTPStatus is 0", i)
		}
	}
}

func TestNewClientPanicsOnNilColeta(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when httpClient is nil")
		}
	}()
	transferegov.NewClient(nil)
}

func TestRejectsDeprecatedPostgRESTHost(t *testing.T) {
	client := transferegov.NewClient(
		newTestColetaClient(t),
		transferegov.WithBaseURL("https://api.transferegov.gestao.gov.br"),
	)
	_, err := client.PlanosAcaoEspeciais(context.Background(), transferegov.PlanosAcaoParams{
		Ano: 2025,
	})
	if !errors.Is(err, transferegov.ErrDeprecatedHost) {
		t.Fatalf("got err=%v, want ErrDeprecatedHost", err)
	}
}

func TestRejectsHTMLWith200(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/especiais/planos-acao-especiais": {
			Body:        []byte(`<!doctype html><html><body>Manutenção</body></html>`),
			ContentType: "text/html",
		},
	})

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	_, err := client.PlanoAcaoEspecialPorID(context.Background(), "12345", 0)
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("got err=%v, want ErrUnexpectedHTML", err)
	}
}

func TestHandles204NoContent(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/discricionarias/instrumentos": {
			Status: http.StatusNoContent,
		},
	})

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	res, err := client.Instrumentos(context.Background(), transferegov.InstrumentosParams{
		UF: "RS",
	})
	if err != nil {
		t.Fatalf("Instrumentos returned unexpected error on 204: %v", err)
	}
	if !res.NoContent || !res.Complete || res.Partial || len(res.Instrumentos) != 0 {
		t.Fatalf("unexpected 204 result: %+v", res)
	}
	assertManifestsValid(t, res.Manifests, 1)
	if res.Manifests[0].HTTPStatus != http.StatusNoContent {
		t.Fatalf("manifest status=%d, want 204", res.Manifests[0].HTTPStatus)
	}
}

func TestLocalFilterValidationPreventsHTTPRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(newTestColetaClient(t), transferegov.WithBaseURL(srv.URL))
	ctx := context.Background()

	// Unfiltered query blocked by default.
	if _, err := client.Instrumentos(ctx, transferegov.InstrumentosParams{}); !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("unfiltered Instrumentos err=%v, want ErrInvalidParams", err)
	}
	// Invalid CNPJ.
	if _, err := client.Instrumentos(ctx, transferegov.InstrumentosParams{CNPJ: "123"}); !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("invalid CNPJ err=%v, want ErrInvalidParams", err)
	}
	// Invalid IBGE.
	if _, err := client.PlanosAcaoEspeciais(ctx, transferegov.PlanosAcaoParams{CodigoIBGE: "42"}); !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("invalid IBGE err=%v, want ErrInvalidParams", err)
	}
	// Invalid UF.
	if _, err := client.PlanosAcaoEspeciais(ctx, transferegov.PlanosAcaoParams{UF: "BRA"}); !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("invalid UF err=%v, want ErrInvalidParams", err)
	}
	// Invalid year.
	if _, err := client.ProgramasEspeciais(ctx, transferegov.ProgramasEspeciaisParams{Ano: 1800}); !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("invalid Ano err=%v, want ErrInvalidParams", err)
	}
	// Inverted date range.
	if _, err := client.Instrumentos(ctx, transferegov.InstrumentosParams{
		DataAssinaturaInicial: "2025-12-31",
		DataAssinaturaFinal:   "2025-01-01",
	}); !errors.Is(err, transferegov.ErrInvalidDateRange) {
		t.Fatalf("inverted date range err=%v, want ErrInvalidDateRange", err)
	}
	// Unknown extra filter key rejected locally.
	_, err := client.PlanosAcaoEspeciais(ctx, transferegov.PlanosAcaoParams{
		UF:           "SP",
		ExtraFilters: map[string]string{"parametro_inexistente": "abc"},
	})
	if !errors.Is(err, transferegov.ErrUnknownFilter) || !errors.Is(err, transferegov.ErrInvalidParams) {
		t.Fatalf("unknown filter err=%v, want ErrUnknownFilter + ErrInvalidParams", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests on local validation failures, got %d", hits.Load())
	}
}

func TestDetectsUnfilteredFullTableDump(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/especiais/planos-acao-especiais": {
			ContentType: "application/json",
			Body: []byte(`{
				"totalRegistros": 50000,
				"totalPaginas": 250,
				"paginasRestantes": 249,
				"data": [{"id_plano_acao": "1"}]
			}`),
		},
	})

	client := transferegov.NewClient(
		newTestColetaClient(t),
		transferegov.WithBaseURL(srv.URL),
		transferegov.WithMaxResults(500),
	)
	res, err := client.PlanosAcaoEspeciais(context.Background(), transferegov.PlanosAcaoParams{
		UF: "AC",
	})
	if !errors.Is(err, transferegov.ErrUnfilteredDump) {
		t.Fatalf("got err=%v, want ErrUnfilteredDump", err)
	}
	if !res.Partial || res.Complete {
		t.Fatalf("expected Partial=true Complete=false on dump error: %+v", res.Coverage)
	}
	assertManifestsValid(t, res.Manifests, 1)
}

func TestCacheReuseAndOptionsSmoke(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("User-Agent"); got != "custom-agent/1.0" {
			t.Fatalf("User-Agent = %q, want custom-agent/1.0", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id_programa":"1","cod_programa":"PRG1","ano_programa":2025}],"totalRegistros":1,"totalPaginas":1,"paginasRestantes":0}`))
	}))
	t.Cleanup(srv.Close)

	client := transferegov.NewClient(
		newTestColetaClient(t),
		transferegov.WithBaseURL(srv.URL),
		transferegov.WithPageSize(50),
		transferegov.WithBulkPageSize(500),
		transferegov.WithRequireFilter(false),
		transferegov.WithUserAgent("custom-agent/1.0"),
	)

	res1, err := client.ProgramasEspeciais(context.Background(), transferegov.ProgramasEspeciaisParams{
		CacheDays: 7,
	})
	if err != nil {
		t.Fatalf("first ProgramasEspeciais: %v", err)
	}
	if res1.Manifests[0].CacheReused {
		t.Fatal("first request should not be CacheReused")
	}

	res2, err := client.ProgramasEspeciais(context.Background(), transferegov.ProgramasEspeciaisParams{
		CacheDays: 7,
	})
	if err != nil {
		t.Fatalf("second ProgramasEspeciais: %v", err)
	}
	if !res2.Manifests[0].CacheReused {
		t.Fatal("second request should have CacheReused=true")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 server hit due to coleta cache, got %d", hits.Load())
	}
}
