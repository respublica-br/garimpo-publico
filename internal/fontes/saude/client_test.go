package saude

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T, opts ...coleta.Option) *coleta.Client {
	t.Helper()
	baseOpts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
		coleta.WithBaseDelay(0),
	}
	baseOpts = append(baseOpts, opts...)
	hc, err := coleta.NewClient(baseOpts...)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestNilClientErrors(t *testing.T) {
	ctx := context.Background()

	var nilClient *Client
	if _, err := nilClient.EstabelecimentosPorUF(ctx, "SP", coleta.FetchOptions{}); !errors.Is(err, ErrNilClient) {
		t.Fatalf("nil Client err = %v, want ErrNilClient", err)
	}

	c := NewClient(nil)
	if _, err := c.EstabelecimentoPorCNES(ctx, "2077485", coleta.FetchOptions{}); !errors.Is(err, ErrNilClient) {
		t.Fatalf("nil httpClient err = %v, want ErrNilClient", err)
	}
	if _, err := c.FetchEstabelecimentosCSV(ctx, "http://example.invalid/a.csv", coleta.FetchOptions{}, func(Estabelecimento) error { return nil }); !errors.Is(err, ErrNilClient) {
		t.Fatalf("FetchEstabelecimentosCSV nil httpClient err = %v, want ErrNilClient", err)
	}
}

func TestEstabelecimentosPaginationAndIBGEPreservation(t *testing.T) {
	var seenQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cnes/estabelecimentos" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		seenQueries = append(seenQueries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")

		switch q.Get("offset") {
		case "0":
			_, _ = w.Write([]byte(`{
				"estabelecimentos": [
					{
						"codigo_cnes": 2077485,
						"nome_razao_social": "MUNICIPIO DE SAO PAULO",
						"nome_fantasia": "UBS SE",
						"numero_cnpj_entidade": "46395000000139",
						"codigo_uf": 35,
						"codigo_municipio": 355030,
						"codigo_tipo_unidade": 2,
						"estabelecimento_faz_atendimento_sus": "SIM"
					},
					{
						"codigo_cnes": "12345",
						"nome_fantasia": "HOSPITAL MUNICIPAL",
						"codigo_uf": "35",
						"codigo_municipio": "3550308"
					}
				]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"estabelecimentos": [
					{
						"codigo_cnes": "9876543",
						"nome_fantasia": "UPA CENTRO",
						"codigo_municipio": "355030"
					}
				]
			}`))
		default:
			_, _ = w.Write([]byte(`{"estabelecimentos": []}`))
		}
	}))
	t.Cleanup(srv.Close)

	hc := newTestColetaClient(t, coleta.WithLicense("CC BY-ND 3.0"))
	client := NewClient(hc, WithBaseURL(srv.URL+"/"), WithPageSize(2))

	res, err := client.Estabelecimentos(context.Background(), EstabelecimentosParams{
		CodigoIBGE:        "3550308",
		CodigoTipoUnidade: 2,
	})
	if err != nil {
		t.Fatalf("Estabelecimentos error: %v", err)
	}

	if len(seenQueries) != 2 {
		t.Fatalf("expected 2 paginated requests, got %d (%v)", len(seenQueries), seenQueries)
	}
	if len(res.Estabelecimentos) != 3 {
		t.Fatalf("expected 3 establishments, got %d", len(res.Estabelecimentos))
	}
	if len(res.Manifests) != 2 || len(res.SourceURLs) != 2 {
		t.Fatalf("expected 2 manifests and source URLs, got %d / %d", len(res.Manifests), len(res.SourceURLs))
	}

	first := res.Estabelecimentos[0]
	if first.CodigoCNES != "2077485" {
		t.Fatalf("first.CodigoCNES = %q, want 2077485", first.CodigoCNES)
	}
	if first.CodigoIBGE6 != "355030" || first.CodigoIBGE7 != "" {
		t.Fatalf("first IBGE = (%q, %q), want (355030, \"\")", first.CodigoIBGE6, first.CodigoIBGE7)
	}
	if first.CodigoUF != "35" || first.SiglaUF != "SP" {
		t.Fatalf("first UF = (%q, %q), want (35, SP)", first.CodigoUF, first.SiglaUF)
	}
	if first.Manifest == nil || first.Manifest.SHA256 == "" || first.Manifest.License != "CC BY-ND 3.0" {
		t.Fatalf("first.Manifest incomplete: %+v", first.Manifest)
	}

	second := res.Estabelecimentos[1]
	if second.CodigoCNES != "0012345" {
		t.Fatalf("second.CodigoCNES = %q, want 0012345", second.CodigoCNES)
	}
	if second.CodigoIBGE6 != "355030" || second.CodigoIBGE7 != "3550308" {
		t.Fatalf("second IBGE = (%q, %q), want (355030, 3550308)", second.CodigoIBGE6, second.CodigoIBGE7)
	}

	// Verify MaxPages caps pagination and PreserveIBGE7Query passes 7 digits.
	var lastQuery string
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.Query().Get("codigo_municipio")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"codigo_cnes":"2077485","codigo_municipio":"3550308"}]`))
	}))
	t.Cleanup(srv2.Close)

	client2 := NewClient(newTestColetaClient(t), WithBaseURL(srv2.URL))
	res2, err := client2.Estabelecimentos(context.Background(), EstabelecimentosParams{
		CodigoIBGE:         "3550308",
		PreserveIBGE7Query: true,
		Limit:              1,
		MaxPages:           1,
	})
	if err != nil {
		t.Fatalf("Estabelecimentos MaxPages=1 error: %v", err)
	}
	if lastQuery != "3550308" {
		t.Fatalf("codigo_municipio query = %q, want 3550308", lastQuery)
	}
	if len(res2.Estabelecimentos) != 1 || len(res2.Manifests) != 1 {
		t.Fatalf("unexpected MaxPages=1 result count: %d / %d", len(res2.Estabelecimentos), len(res2.Manifests))
	}
}

func TestEstabelecimentosPorUFAndPorCNESWithColetatest(t *testing.T) {
	lastMod := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cnes/estabelecimentos": {
			ContentType:  "application/json",
			ETag:         `"v1-uf-35"`,
			LastModified: lastMod,
			Body: []byte(`{
				"estabelecimentos": [
					{
						"codigo_cnes": "2077485",
						"nome_fantasia": "HOSPITAL DAS CLINICAS",
						"codigo_uf": "35",
						"codigo_municipio": "355030"
					}
				]
			}`),
		},
		"/cnes/estabelecimentos/0012345": {
			ContentType:  "application/json",
			ETag:         `"v1-cnes-0012345"`,
			LastModified: lastMod,
			Body: []byte(`{
				"estabelecimento": {
					"codigo_cnes": "12345",
					"nome_razao_social": "FUNDAÇÃO SAÚDE",
					"codigo_municipio": "3550308",
					"indicador_estabelecimento_faz_atendimento_sus": "SIM"
				}
			}`),
		},
	})

	cacheDir := t.TempDir()
	hc := newTestColetaClient(t, coleta.WithCacheDir(cacheDir))
	client := NewClient(hc, WithBaseURL(srv.URL))

	ufRes, err := client.EstabelecimentosPorUF(context.Background(), "SP", coleta.FetchOptions{License: "CC BY-ND 3.0"})
	if err != nil {
		t.Fatalf("EstabelecimentosPorUF error: %v", err)
	}
	if len(ufRes.Estabelecimentos) != 1 || ufRes.Estabelecimentos[0].SiglaUF != "SP" {
		t.Fatalf("unexpected EstabelecimentosPorUF result: %+v", ufRes.Estabelecimentos)
	}

	cnesRes, err := client.EstabelecimentoPorCNES(context.Background(), "12345", coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("EstabelecimentoPorCNES error: %v", err)
	}
	if cnesRes.Estabelecimento.CodigoCNES != "0012345" {
		t.Fatalf("CodigoCNES = %q, want 0012345", cnesRes.Estabelecimento.CodigoCNES)
	}
	if cnesRes.Estabelecimento.EstabelecimentoFazAtendimentoSUS != "SIM" {
		t.Fatalf("EstabelecimentoFazAtendimentoSUS = %q, want SIM", cnesRes.Estabelecimento.EstabelecimentoFazAtendimentoSUS)
	}
	if cnesRes.Estabelecimento.CodigoUF != "35" || cnesRes.Estabelecimento.SiglaUF != "SP" {
		t.Fatalf("UF inferred from IBGE failed: (%q, %q)", cnesRes.Estabelecimento.CodigoUF, cnesRes.Estabelecimento.SiglaUF)
	}
	if cnesRes.Manifest.ETag != `"v1-cnes-0012345"` || cnesRes.Manifest.CacheReused {
		t.Fatalf("unexpected manifest on first fetch: %+v", cnesRes.Manifest)
	}

	// Offline client pointing at the same cacheDir must serve the cached CNES entry.
	offlineHC := newTestColetaClient(t, coleta.WithCacheDir(cacheDir), coleta.WithOffline(true))
	offlineClient := NewClient(offlineHC, WithBaseURL(srv.URL))
	cachedRes, err := offlineClient.EstabelecimentoPorCNES(context.Background(), "12345", coleta.FetchOptions{})
	if err != nil {
		t.Fatalf("offline EstabelecimentoPorCNES error: %v", err)
	}
	if !cachedRes.Manifest.CacheReused || cachedRes.Manifest.SHA256 != cnesRes.Manifest.SHA256 {
		t.Fatalf("expected cached manifest reuse, got %+v", cachedRes.Manifest)
	}

	// Missing CNES should surface coleta.IsNotFound.
	_, err = client.EstabelecimentoPorCNES(context.Background(), "9999999", coleta.FetchOptions{})
	if !coleta.IsNotFound(err) {
		t.Fatalf("expected 404 IsNotFound error, got %v", err)
	}
}

func TestClientValidationAndErrorResponses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/html/cnes/estabelecimentos":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Maintenance</body></html>"))
		case "/err/cnes/estabelecimentos":
			http.Error(w, "upstream failure", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL))
	ctx := context.Background()

	if _, err := client.Estabelecimentos(ctx, EstabelecimentosParams{}); !errors.Is(err, ErrEmptyFilter) {
		t.Fatalf("empty filter err = %v, want ErrEmptyFilter", err)
	}
	if _, err := client.EstabelecimentosPorMunicipio(ctx, "123", coleta.FetchOptions{}); !errors.Is(err, ErrInvalidIBGE) {
		t.Fatalf("invalid IBGE err = %v, want ErrInvalidIBGE", err)
	}
	if _, err := client.EstabelecimentosPorUF(ctx, "ZZ", coleta.FetchOptions{}); !errors.Is(err, ErrInvalidUF) {
		t.Fatalf("invalid UF err = %v, want ErrInvalidUF", err)
	}
	if _, err := client.EstabelecimentoPorCNES(ctx, "invalid", coleta.FetchOptions{}); !errors.Is(err, ErrInvalidCNES) {
		t.Fatalf("invalid CNES err = %v, want ErrInvalidCNES", err)
	}

	htmlClient := NewClient(hc, WithBaseURL(srv.URL+"/html"))
	if _, err := htmlClient.EstabelecimentosPorUF(ctx, "SP", coleta.FetchOptions{}); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("HTML payload err = %v, want ErrUnexpectedHTML", err)
	}

	errClient := NewClient(hc, WithBaseURL(srv.URL+"/err"))
	_, err := errClient.EstabelecimentosPorUF(ctx, "SP", coleta.FetchOptions{})
	var httpErr *coleta.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("500 err = %v, want *coleta.HTTPError 500", err)
	}

	// Ensure FlexString handles null and booleans cleanly.
	var probe struct {
		A FlexString `json:"a"`
		B FlexString `json:"b"`
		C FlexString `json:"c"`
	}
	if err := json.Unmarshal([]byte(`{"a":null,"b":true,"c":1234}`), &probe); err != nil {
		t.Fatalf("FlexString unmarshal: %v", err)
	}
	if probe.A != "" || probe.B != "true" || probe.C != "1234" {
		t.Fatalf("FlexString decoded = %+v", probe)
	}
}
