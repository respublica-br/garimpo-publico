package economia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestBCBSGSSeriesAndProvenance(t *testing.T) {
	t.Parallel()

	ipcaBody := []byte(`[
		{"data":"01/01/2024","valor":"0.42"},
		{"data":"01/02/2024","valor":"0.83"}
	]`)
	selicBody := []byte(`[
		{"data":"02/01/2024","valor":"0.043739"},
		{"data":"03/01/2024","valor":"0.043739"}
	]`)
	cdiBody := []byte(`[
		{"data":"02/01/2024","valor":"0.043381"}
	]`)
	ptaxBody := []byte(`[
		{"data":"02/01/2024","valor":"4.8916"},
		{"data":"03/01/2024","valor":""}
	]`)
	metaBody := []byte(`[
		{"data":"01/02/2024","valor":11.25}
	]`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados/serie/bcdata.sgs.433/dados": {
			Body:        ipcaBody,
			ContentType: "application/json",
			ETag:        `"ipca-v1"`,
		},
		"/dados/serie/bcdata.sgs.11/dados": {
			Body:        selicBody,
			ContentType: "application/json",
		},
		"/dados/serie/bcdata.sgs.12/dados": {
			Body:        cdiBody,
			ContentType: "application/json",
		},
		"/dados/serie/bcdata.sgs.1/dados": {
			Body:        ptaxBody,
			ContentType: "application/json",
		},
		"/dados/serie/bcdata.sgs.432/dados/ultimos/1": {
			Body:        metaBody,
			ContentType: "application/json",
		},
	})

	client := NewClient(newTestColetaClient(t), WithBaseURL(srv.URL+"/"))
	ctx := context.Background()

	// IPCA (433) + Manifest & cache reuse verification.
	res, err := client.IPCA(ctx, SerieQuery{CacheDays: 7})
	if err != nil {
		t.Fatalf("IPCA: %v", err)
	}
	if res.Codigo != SerieIPCA {
		t.Fatalf("got codigo %d, want %d", res.Codigo, SerieIPCA)
	}
	if len(res.Pontos) != 2 {
		t.Fatalf("got %d pontos, want 2", len(res.Pontos))
	}
	wantDate := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if !res.Pontos[0].Data.Equal(wantDate) {
		t.Fatalf("got data %v, want %v", res.Pontos[0].Data, wantDate)
	}
	if res.Pontos[0].Valor != 0.42 || !res.Pontos[0].Valid {
		t.Fatalf("got ponto[0] = %+v, want 0.42 valid", res.Pontos[0])
	}
	if res.Pontos[1].Valor != 0.83 {
		t.Fatalf("got ponto[1].Valor = %v, want 0.83", res.Pontos[1].Valor)
	}

	sum := sha256.Sum256(ipcaBody)
	wantHash := hex.EncodeToString(sum[:])
	if res.Manifest.SHA256 != wantHash {
		t.Fatalf("got manifest sha256 %q, want %q", res.Manifest.SHA256, wantHash)
	}
	if res.Manifest.ETag != `"ipca-v1"` {
		t.Fatalf("got manifest ETag %q, want %q", res.Manifest.ETag, `"ipca-v1"`)
	}
	if res.Manifest.CacheReused {
		t.Fatal("expected CacheReused=false on first fetch")
	}

	resCached, err := client.IPCA(ctx, SerieQuery{CacheDays: 7})
	if err != nil {
		t.Fatalf("IPCA cached: %v", err)
	}
	if !resCached.Manifest.CacheReused {
		t.Fatal("expected CacheReused=true on second fetch within CacheDays")
	}

	// SELIC (11)
	selicRes, err := client.SELIC(ctx, SerieQuery{})
	if err != nil {
		t.Fatalf("SELIC: %v", err)
	}
	if selicRes.Codigo != SerieSELIC || len(selicRes.Pontos) != 2 || selicRes.Pontos[0].Valor != 0.043739 {
		t.Fatalf("unexpected SELIC result: %+v", selicRes)
	}

	// CDI (12)
	cdiRes, err := client.CDI(ctx, SerieQuery{})
	if err != nil {
		t.Fatalf("CDI: %v", err)
	}
	if cdiRes.Codigo != SerieCDI || len(cdiRes.Pontos) != 1 || cdiRes.Pontos[0].Valor != 0.043381 {
		t.Fatalf("unexpected CDI result: %+v", cdiRes)
	}

	// PTAX (1) including empty sentinel point
	ptaxRes, err := client.PTAX(ctx, SerieQuery{})
	if err != nil {
		t.Fatalf("PTAX: %v", err)
	}
	if len(ptaxRes.Pontos) != 2 {
		t.Fatalf("got %d PTAX points, want 2", len(ptaxRes.Pontos))
	}
	if !ptaxRes.Pontos[0].Valid || ptaxRes.Pontos[0].Valor != 4.8916 {
		t.Fatalf("unexpected PTAX[0]: %+v", ptaxRes.Pontos[0])
	}
	if ptaxRes.Pontos[1].Valid {
		t.Fatalf("expected PTAX[1] with empty valor to have Valid=false: %+v", ptaxRes.Pontos[1])
	}

	// Generic Serie with Ultimos and numeric JSON valor
	metaRes, err := client.Serie(ctx, SerieQuery{Codigo: SerieSELICMeta, Ultimos: 1})
	if err != nil {
		t.Fatalf("Serie(SELICMeta): %v", err)
	}
	if len(metaRes.Pontos) != 1 || metaRes.Pontos[0].Valor != 11.25 {
		t.Fatalf("unexpected SELICMeta result: %+v", metaRes)
	}
}

func TestBCBSGSQueryParameters(t *testing.T) {
	t.Parallel()

	var gotPath, gotFormato, gotInicio, gotFim string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		q := r.URL.Query()
		gotFormato = q.Get("formato")
		gotInicio = q.Get("dataInicial")
		gotFim = q.Get("dataFinal")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"data":"15/03/2024","valor":"4.9850"}]`))
	}))
	t.Cleanup(srv.Close)

	client := NewClient(newTestColetaClient(t), WithBaseURL(srv.URL))
	res, err := client.Serie(context.Background(), SerieQuery{
		Codigo:      SeriePTAXCompra,
		DataInicial: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC),
		DataFinal:   time.Date(2024, 3, 31, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Serie: %v", err)
	}
	if gotPath != "/dados/serie/bcdata.sgs.10813/dados" {
		t.Fatalf("got path %q", gotPath)
	}
	if gotFormato != "json" || gotInicio != "01/03/2024" || gotFim != "31/03/2024" {
		t.Fatalf("unexpected query params formato=%q dataInicial=%q dataFinal=%q", gotFormato, gotInicio, gotFim)
	}
	if len(res.Pontos) != 1 || res.Pontos[0].Valor != 4.985 {
		t.Fatalf("unexpected pontos: %+v", res.Pontos)
	}
}

func TestBCBSGSErrors(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados/serie/bcdata.sgs.999/dados": {
			Status: http.StatusNotFound,
			Body:   []byte(`{"error":"not found"}`),
		},
		"/dados/serie/bcdata.sgs.433/dados": {
			Status:      http.StatusOK,
			ContentType: "text/html",
			Body:        []byte(`<!DOCTYPE html><html><body>WAF block</body></html>`),
		},
		"/dados/serie/bcdata.sgs.11/dados": {
			Status:      http.StatusOK,
			ContentType: "application/json",
			Body:        []byte(`[{"data":"invalid-date","valor":"0.1"}]`),
		},
		"/dados/serie/bcdata.sgs.12/dados": {
			Status:      http.StatusOK,
			ContentType: "application/json",
			Body:        []byte(`[{"data":"01/01/2024","valor":"not-a-number"}]`),
		},
	})

	ctx := context.Background()

	// Nil coleta client
	var nilClient *Client
	if _, err := nilClient.IPCA(ctx, SerieQuery{}); err == nil {
		t.Fatal("expected error for nil Client")
	}

	client := NewClient(newTestColetaClient(t), WithBaseURL(srv.URL))

	// Validation errors
	cases := []SerieQuery{
		{Codigo: 0},
		{Codigo: -1},
		{Codigo: SerieIPCA, Ultimos: -2},
		{Codigo: SerieIPCA, Ultimos: 5, DataInicial: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
		{
			Codigo:      SerieIPCA,
			DataInicial: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC),
			DataFinal:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	for _, tc := range cases {
		if _, err := client.Serie(ctx, tc); !errors.Is(err, ErrInvalidParams) {
			t.Fatalf("Serie(%+v): got err %v, want ErrInvalidParams", tc, err)
		}
	}

	// 404
	if _, err := client.Serie(ctx, SerieQuery{Codigo: 999}); !coleta.IsNotFound(err) {
		t.Fatalf("got err %v, want 404", err)
	}

	// HTML with 200
	if _, err := client.IPCA(ctx, SerieQuery{}); !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("got err %v, want ErrUnexpectedHTML", err)
	}

	// Bad date
	if _, err := client.SELIC(ctx, SerieQuery{}); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("got err %v, want ErrInvalidRecord for bad date", err)
	}

	// Bad number
	if _, err := client.CDI(ctx, SerieQuery{}); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("got err %v, want ErrInvalidRecord for bad float", err)
	}
}
