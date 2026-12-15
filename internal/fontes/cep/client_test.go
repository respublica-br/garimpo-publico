package cep_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/cep"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
		coleta.WithMaxDelay(5*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestClientGuardsAndInvalidCEP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	nilClient := cep.NewClient(nil)
	if _, _, err := nilClient.Lookup(ctx, "01001000"); !errors.Is(err, cep.ErrNilClient) {
		t.Fatalf("Lookup with nil coleta client: got %v, want %v", err, cep.ErrNilClient)
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(srv.URL),
		cep.WithViaCEPBaseURL(srv.URL),
	)

	if _, _, err := client.Lookup(ctx, "invalid"); !errors.Is(err, cep.ErrInvalidCEP) {
		t.Fatalf("Lookup invalid CEP: got %v, want %v", err, cep.ErrInvalidCEP)
	}
	if _, _, err := client.Lookup(ctx, "   "); !errors.Is(err, cep.ErrEmptyCEP) {
		t.Fatalf("Lookup empty CEP: got %v, want %v", err, cep.ErrEmptyCEP)
	}
	if hits.Load() != 0 {
		t.Fatalf("invalid CEP triggered %d HTTP requests, want 0", hits.Load())
	}

	noProv := cep.NewClient(newTestColetaClient(t), cep.WithProviders())
	if _, _, err := noProv.Lookup(ctx, "01001000"); !errors.Is(err, cep.ErrNoProviders) {
		t.Fatalf("Lookup with no providers: got %v, want %v", err, cep.ErrNoProviders)
	}

	badProv := cep.NewClient(newTestColetaClient(t), cep.WithProviders(cep.Provider("unknown")))
	if _, _, err := badProv.Lookup(ctx, "01001000"); err == nil {
		t.Fatal("expected error for unsupported provider")
	}
}

func TestLookupBrasilAPIPrimary(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	brasilBody := []byte(`{
		"cep": "01001000",
		"state": "SP",
		"city": "São Paulo",
		"neighborhood": "Sé",
		"street": "Praça da Sé",
		"service": "open-cep",
		"location": {
			"type": "Point",
			"coordinates": {
				"longitude": "-46.6342173",
				"latitude": "-23.5503099"
			}
		}
	}`)
	numericBody := []byte(`{
		"cep": "20040-020",
		"state": "rj",
		"city": "Rio de Janeiro",
		"neighborhood": "Centro",
		"street": "Avenida Rio Branco",
		"location": {
			"type": "Point",
			"coordinates": {
				"longitude": -43.1779,
				"latitude": -22.9056
			}
		}
	}`)
	noCoordBody := []byte(`{
		"cep": "70040010",
		"state": "DF",
		"city": "Brasília",
		"neighborhood": "Asa Norte",
		"street": "Quadra SBN Quadra 1",
		"location": {"type": "Point", "coordinates": {}}
	}`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api/cep/v2/01001000": {Body: brasilBody, ContentType: "application/json"},
		"/api/cep/v2/20040020": {Body: numericBody, ContentType: "application/json"},
		"/api/cep/v2/70040010": {Body: noCoordBody, ContentType: "application/json"},
	})

	var viaCEPHits atomic.Int32
	viaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viaCEPHits.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(viaSrv.Close)

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(srv.URL),
		cep.WithViaCEPBaseURL(viaSrv.URL),
	)

	addr, manifest, err := client.Lookup(ctx, "01001-000")
	if err != nil {
		t.Fatalf("Lookup(01001-000): %v", err)
	}
	if addr.CEP != "01001000" || addr.Logradouro != "Praça da Sé" || addr.Bairro != "Sé" || addr.Cidade != "São Paulo" || addr.UF != "SP" {
		t.Fatalf("unexpected address: %+v", addr)
	}
	if addr.Provider != cep.ProviderBrasilAPI {
		t.Fatalf("Provider = %q, want %q", addr.Provider, cep.ProviderBrasilAPI)
	}
	if !addr.HasCoordinates() || *addr.Latitude != -23.5503099 || *addr.Longitude != -46.6342173 {
		t.Fatalf("unexpected coordinates: lat=%v lon=%v", addr.Latitude, addr.Longitude)
	}
	if manifest.HTTPStatus != http.StatusOK || manifest.SHA256 == "" || manifest.CacheReused {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if viaCEPHits.Load() != 0 {
		t.Fatalf("ViaCEP hit %d times when BrasilAPI succeeded", viaCEPHits.Load())
	}

	addrNum, _, err := client.Lookup(ctx, "20040.020")
	if err != nil {
		t.Fatalf("Lookup(20040.020): %v", err)
	}
	if addrNum.CEP != "20040020" || addrNum.UF != "RJ" || !addrNum.HasCoordinates() || *addrNum.Latitude != -22.9056 {
		t.Fatalf("unexpected numeric coords address: %+v", addrNum)
	}

	addrNoCoord, _, err := client.Lookup(ctx, "70040010")
	if err != nil {
		t.Fatalf("Lookup(70040010): %v", err)
	}
	if addrNoCoord.HasCoordinates() {
		t.Fatalf("expected nil coordinates, got lat=%v lon=%v", addrNoCoord.Latitude, addrNoCoord.Longitude)
	}
}

func TestLookupFallbackToViaCEP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	viaCEPBody := []byte(`{
		"cep": "01001-000",
		"logradouro": "Praça da Sé",
		"complemento": "lado ímpar",
		"bairro": "Sé",
		"localidade": "São Paulo",
		"uf": "SP",
		"ibge": "3550308",
		"ddd": "11"
	}`)

	brasilSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api/cep/v2/01001000": {Status: http.StatusInternalServerError, Body: []byte("upstream down")},
		"/api/cep/v2/01310100": {Status: http.StatusNotFound, Body: []byte(`{"message":"not found"}`)},
		"/api/cep/v2/30140071": {Status: http.StatusOK, Body: []byte(`<html><body>maintenance</body></html>`), ContentType: "text/html"},
	})
	viaSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/ws/01001000/json/": {Body: viaCEPBody, ContentType: "application/json"},
		"/ws/01310100/json/": {Body: []byte(`{"cep":"01310-100","logradouro":"Avenida Paulista","bairro":"Bela Vista","localidade":"São Paulo","uf":"SP","ibge":"3550308"}`), ContentType: "application/json"},
		"/ws/30140071/json/": {Body: []byte(`{"cep":"30140-071","logradouro":"Rua dos Aimorés","bairro":"Funcionários","localidade":"Belo Horizonte","uf":"MG","ibge":"3106200"}`), ContentType: "application/json"},
	})

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(brasilSrv.URL),
		cep.WithViaCEPBaseURL(viaSrv.URL),
	)

	// 1) Fallback on 500
	addr, manifest, err := client.Lookup(ctx, "01001000")
	if err != nil {
		t.Fatalf("Lookup fallback on 500: %v", err)
	}
	if addr.Provider != cep.ProviderViaCEP || addr.IBGE != "3550308" || addr.DDD != "11" || addr.Complemento != "lado ímpar" {
		t.Fatalf("unexpected fallback address: %+v", addr)
	}
	if manifest.URL != viaSrv.URL+"/ws/01001000/json/" {
		t.Fatalf("unexpected manifest URL: %q", manifest.URL)
	}

	// 2) Fallback on 404
	addr404, _, err := client.Lookup(ctx, "01310100")
	if err != nil {
		t.Fatalf("Lookup fallback on 404: %v", err)
	}
	if addr404.Provider != cep.ProviderViaCEP || addr404.Logradouro != "Avenida Paulista" {
		t.Fatalf("unexpected 404 fallback address: %+v", addr404)
	}

	// 3) Fallback on HTML-with-200
	addrHTML, _, err := client.Lookup(ctx, "30140071")
	if err != nil {
		t.Fatalf("Lookup fallback on HTML-with-200: %v", err)
	}
	if addrHTML.Provider != cep.ProviderViaCEP || addrHTML.UF != "MG" {
		t.Fatalf("unexpected HTML fallback address: %+v", addrHTML)
	}
}

func TestLookupNotFoundAndErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	brasilSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api/cep/v2/99999999": {Status: http.StatusNotFound, Body: []byte(`{"message":"CEP nao encontrado"}`)},
		"/api/cep/v2/88888888": {Status: http.StatusNotFound, Body: []byte(`{"message":"CEP nao encontrado"}`)},
		"/api/cep/v2/77777777": {Status: http.StatusNotFound, Body: []byte(`{"message":"CEP nao encontrado"}`)},
	})
	viaSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/ws/99999999/json/": {Body: []byte(`{"erro": true}`), ContentType: "application/json"},
		"/ws/88888888/json/": {Body: []byte(`{"erro": "true"}`), ContentType: "application/json"},
		"/ws/77777777/json/": {Status: http.StatusInternalServerError, Body: []byte("error")},
	})

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(brasilSrv.URL),
		cep.WithViaCEPBaseURL(viaSrv.URL),
	)

	if _, _, err := client.Lookup(ctx, "99999999"); !errors.Is(err, cep.ErrCEPNotFound) {
		t.Fatalf("ViaCEP erro:true -> got %v, want %v", err, cep.ErrCEPNotFound)
	}
	if _, _, err := client.Lookup(ctx, "88888888"); !errors.Is(err, cep.ErrCEPNotFound) {
		t.Fatalf("ViaCEP erro:\"true\" -> got %v, want %v", err, cep.ErrCEPNotFound)
	}

	_, _, err := client.Lookup(ctx, "77777777")
	if err == nil {
		t.Fatal("expected error when fallback fails with HTTP 500")
	}
	if errors.Is(err, cep.ErrCEPNotFound) {
		t.Fatalf("mixed 404 + 500 should not report ErrCEPNotFound, got %v", err)
	}
}

func TestLookupConfigurableOrderAndCache(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var brasilHits, viaHits atomic.Int32

	brasilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		brasilHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cep":"01001000","state":"SP","city":"São Paulo","neighborhood":"Sé","street":"Praça da Sé"}`))
	}))
	t.Cleanup(brasilSrv.Close)

	viaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viaHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cep":"01001-000","logradouro":"Praça da Sé","bairro":"Sé","localidade":"São Paulo","uf":"SP","ibge":"3550308"}`))
	}))
	t.Cleanup(viaSrv.Close)

	// Custom order: ViaCEP first, then BrasilAPI.
	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(brasilSrv.URL),
		cep.WithViaCEPBaseURL(viaSrv.URL),
		cep.WithProviders(cep.ProviderViaCEP, cep.ProviderBrasilAPI),
	)

	addr1, m1, err := client.Lookup(ctx, "01001000")
	if err != nil {
		t.Fatalf("first Lookup: %v", err)
	}
	if addr1.Provider != cep.ProviderViaCEP || m1.CacheReused {
		t.Fatalf("unexpected first lookup: addr=%+v manifest=%+v", addr1, m1)
	}
	if viaHits.Load() != 1 || brasilHits.Load() != 0 {
		t.Fatalf("unexpected hit counts: via=%d brasil=%d", viaHits.Load(), brasilHits.Load())
	}

	// Second call hits coleta cache without hitting HTTP server again.
	addr2, m2, err := client.Lookup(ctx, "01001-000")
	if err != nil {
		t.Fatalf("second Lookup (cached): %v", err)
	}
	if !m2.CacheReused || addr2.IBGE != "3550308" {
		t.Fatalf("expected cache reuse on second lookup, got addr=%+v manifest=%+v", addr2, m2)
	}
	if viaHits.Load() != 1 || brasilHits.Load() != 0 {
		t.Fatalf("cache miss on second lookup: via=%d brasil=%d", viaHits.Load(), brasilHits.Load())
	}
}

func TestLookupConditionalRevalidationWithZeroCacheDays(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api/cep/v2/01001000": {
			Body:        []byte(`{"cep":"01001000","state":"SP","city":"São Paulo","neighborhood":"Sé","street":"Praça da Sé"}`),
			ContentType: "application/json",
			ETag:        `"cep-v1"`,
		},
	})

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(srv.URL),
		cep.WithProviders(cep.ProviderBrasilAPI),
		cep.WithCacheDays(0),
	)

	_, m1, err := client.Lookup(ctx, "01001000")
	if err != nil {
		t.Fatalf("first Lookup: %v", err)
	}
	if m1.ETag != `"cep-v1"` {
		t.Fatalf("ETag = %q, want %q", m1.ETag, `"cep-v1"`)
	}

	addr2, m2, err := client.Lookup(ctx, "01001000")
	if err != nil {
		t.Fatalf("revalidated Lookup: %v", err)
	}
	if m2.CacheReused || m2.SHA256 != m1.SHA256 || addr2.Logradouro != "Praça da Sé" {
		t.Fatalf("unexpected revalidated result: addr=%+v m2=%+v", addr2, m2)
	}
}

func TestLookupContextCanceled(t *testing.T) {
	t.Parallel()

	var viaHits atomic.Int32
	brasilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(brasilSrv.Close)

	viaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		viaHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(viaSrv.Close)

	client := cep.NewClient(
		newTestColetaClient(t),
		cep.WithBrasilAPIBaseURL(brasilSrv.URL),
		cep.WithViaCEPBaseURL(viaSrv.URL),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()

	_, _, err := client.Lookup(ctx, "01001000")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if viaHits.Load() != 0 {
		t.Fatalf("fallback ViaCEP should not be called after context cancellation, got %d hits", viaHits.Load())
	}
}
