package comprasgov_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/comprasgov"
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
		if m.HTTPStatus != http.StatusOK {
			t.Fatalf("manifest[%d].HTTPStatus = %d, want 200", i, m.HTTPStatus)
		}
		if m.SHA256 == "" {
			t.Fatalf("manifest[%d].SHA256 is empty", i)
		}
	}
}

func TestNewClientPanicsOnNilHTTPClient(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when httpClient is nil")
		}
	}()
	comprasgov.NewClient(nil)
}

func TestCATMATRequiresFilterAndGuardsUnfilteredDump(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))

	_, _, err := client.CATMAT(context.Background(), comprasgov.CATMATParams{})
	if !errors.Is(err, comprasgov.ErrUnfilteredCATMAT) {
		t.Fatalf("got err=%v, want ErrUnfilteredCATMAT", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests without filter, got %d", hits.Load())
	}

	// Server ignores filter and reports ~340k records.
	dumpSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/modulo-material/4_consultarItemMaterial": {
			ContentType: "application/json",
			Body: []byte(`{
				"resultado": [{"codigoItem": 46736, "descricaoItem": "CANETA", "statusItem": true}],
				"totalRegistros": 340000,
				"totalPaginas": 3400,
				"paginasRestantes": 3399
			}`),
		},
	})
	dumpClient := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(dumpSrv.URL))
	_, manifests, err := dumpClient.CATMAT(context.Background(), comprasgov.CATMATParams{
		DescricaoItem: "CANETA",
	})
	if !errors.Is(err, comprasgov.ErrUnfilteredCATMAT) {
		t.Fatalf("got err=%v, want ErrUnfilteredCATMAT on 340k dump", err)
	}
	assertManifestsValid(t, manifests, 1)

	// Server omits totalRegistros but exceeds MaxResults cap.
	smallCapClient := comprasgov.NewClient(
		newTestColetaClient(t),
		comprasgov.WithBaseURL(dumpSrv.URL),
		comprasgov.WithMaxCATMATResults(0),
	)
	_, _, err = smallCapClient.CATMAT(context.Background(), comprasgov.CATMATParams{
		CodigoItem: 46736,
		MaxResults: 0, // falls back to client maxCATMATResults (0 = disabled unless positive)
		MaxPages:   1,
	})
	if err != nil {
		t.Fatalf("unexpected err when cap disabled: %v", err)
	}

	capSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/modulo-material/4_consultarItemMaterial": {
			ContentType: "application/json",
			Body: []byte(`{
				"resultado": [
					{"codigoItem": 1, "descricaoItem": "A", "statusItem": true},
					{"codigoItem": 2, "descricaoItem": "B", "statusItem": true},
					{"codigoItem": 3, "descricaoItem": "C", "statusItem": true}
				],
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`),
		},
	})
	capClient := comprasgov.NewClient(
		newTestColetaClient(t),
		comprasgov.WithBaseURL(capSrv.URL),
		comprasgov.WithMaxCATMATResults(2),
	)
	_, _, err = capClient.CATMAT(context.Background(), comprasgov.CATMATParams{CodigoGrupo: 16})
	if !errors.Is(err, comprasgov.ErrUnfilteredCATMAT) {
		t.Fatalf("got err=%v, want ErrUnfilteredCATMAT when item count exceeds cap", err)
	}

	// Explicit AllowUnfiltered bypasses both guards.
	items, manifests, err := capClient.CATMAT(context.Background(), comprasgov.CATMATParams{
		AllowUnfiltered: true,
	})
	if err != nil {
		t.Fatalf("AllowUnfiltered CATMAT: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	assertManifestsValid(t, manifests, 1)
}

func TestCATMATPaginationAndCacheReuse(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/modulo-material/4_consultarItemMaterial" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if q.Get("codigoGrupo") != "16" || q.Get("tamanhoPagina") != "2" || q.Get("statusItem") != "true" {
			t.Fatalf("unexpected query params: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("pagina") {
		case "1":
			_, _ = w.Write([]byte(`{
				"resultado": [
					{"codigoGrupo": 16, "codigoItem": 101, "descricaoItem": "PARAFUSO", "statusItem": true},
					{"codigoGrupo": 16, "codigoItem": 102, "descricaoItem": "PORCA", "statusItem": true}
				],
				"totalRegistros": 3,
				"totalPaginas": 2,
				"paginasRestantes": 1
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"resultado": [
					{"codigoGrupo": 16, "codigoItem": 103, "descricaoItem": "ARRUELA", "statusItem": true}
				],
				"totalRegistros": 3,
				"totalPaginas": 2,
				"paginasRestantes": 0
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(
		newTestColetaClient(t),
		comprasgov.WithBaseURL(srv.URL),
		comprasgov.WithPageSize(2),
	)

	items, manifests, err := client.CATMAT(context.Background(), comprasgov.CATMATParams{
		CodigoGrupo: 16,
		StatusItem:  comprasgov.Bool(true),
		CacheDays:   7,
	})
	if err != nil {
		t.Fatalf("CATMAT: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	assertManifestsValid(t, manifests, 2)
	if items[0].SourceRecord != "101" || items[2].SourceRecord != "103" {
		t.Fatalf("unexpected source records: %+v, %+v", items[0], items[2])
	}
	if items[0].SourceURL == items[2].SourceURL {
		t.Fatalf("expected distinct page SourceURLs, got %q", items[0].SourceURL)
	}

	// Second call within CacheDays must reuse cache (no extra HTTP hits).
	items2, manifests2, err := client.CATMAT(context.Background(), comprasgov.CATMATParams{
		CodigoGrupo: 16,
		StatusItem:  comprasgov.Bool(true),
		CacheDays:   7,
	})
	if err != nil {
		t.Fatalf("cached CATMAT: %v", err)
	}
	if len(items2) != 3 {
		t.Fatalf("got %d cached items, want 3", len(items2))
	}
	if requests.Load() != 2 {
		t.Fatalf("expected 2 total HTTP requests (cache hit on second call), got %d", requests.Load())
	}
	if !manifests2[0].CacheReused || !manifests2[1].CacheReused {
		t.Fatalf("expected CacheReused=true on both manifests: %+v", manifests2)
	}
}

func TestCATSER(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/modulo-servico/6_consultarItemServico" {
			http.NotFound(w, r)
			return
		}
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"resultado": [{
				"codigoSecao": 1,
				"nomeSecao": "SERVICOS",
				"codigoServico": 1627,
				"nomeServico": "MANUTENCAO DE EQUIPAMENTOS",
				"codigoCpc": 871,
				"exclusivoCentralCompras": false,
				"statusServico": true
			}],
			"totalRegistros": 1,
			"totalPaginas": 1,
			"paginasRestantes": 0
		}`))
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))
	items, manifests, err := client.CATSER(context.Background(), comprasgov.CATSERParams{
		CodigoServico:           1627,
		ExclusivoCentralCompras: comprasgov.Bool(false),
		StatusServico:           comprasgov.Bool(true),
	})
	if err != nil {
		t.Fatalf("CATSER: %v", err)
	}
	if len(items) != 1 || items[0].CodigoServico != 1627 || items[0].SourceRecord != "1627" {
		t.Fatalf("unexpected CATSER items: %+v", items)
	}
	if gotQuery.Get("codigoServico") != "1627" || gotQuery.Get("statusServico") != "true" || gotQuery.Get("exclusivoCentralCompras") != "false" {
		t.Fatalf("unexpected query: %v", gotQuery)
	}
	assertManifestsValid(t, manifests, 1)
}

func TestPesquisaPrecos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/modulo-pesquisa-preco/1_consultarMaterial":
			if r.URL.Query().Get("codigoItemCatalogo") != "471850" || r.URL.Query().Get("estado") != "RS" {
				t.Fatalf("unexpected material query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"idCompra": "15304905000012025",
					"idItemCompra": 998877,
					"codigoItemCatalogo": 471850,
					"descricaoItem": "PAPEL A4",
					"quantidade": 100,
					"precoUnitario": 24.50,
					"codigoUasg": "153049",
					"estado": "RS",
					"niFornecedor": "12345678000199"
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		case "/modulo-pesquisa-preco/3_consultarServico":
			if r.URL.Query().Get("codigoItemCatalogo") != "1627" {
				t.Fatalf("unexpected servico query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"idCompra": "20000505000022025",
					"codigoItemCatalogo": 1627,
					"descricaoItem": "MANUTENCAO",
					"precoUnitario": 1500.00
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))

	if _, _, err := client.PesquisaPrecos(context.Background(), comprasgov.PesquisaPrecosParams{}); !errors.Is(err, comprasgov.ErrMissingCatalogCode) {
		t.Fatalf("got err=%v, want ErrMissingCatalogCode", err)
	}
	if _, _, err := client.PesquisaPrecos(context.Background(), comprasgov.PesquisaPrecosParams{
		Tipo:               "outro",
		CodigoItemCatalogo: 471850,
	}); !errors.Is(err, comprasgov.ErrInvalidPesquisaTipo) {
		t.Fatalf("got err=%v, want ErrInvalidPesquisaTipo", err)
	}

	mat, manifests, err := client.PesquisaPrecos(context.Background(), comprasgov.PesquisaPrecosParams{
		CodigoItemCatalogo: 471850,
		Estado:             "rs",
	})
	if err != nil {
		t.Fatalf("PesquisaPrecos material: %v", err)
	}
	if len(mat) != 1 || mat[0].PrecoUnitario != 24.50 || mat[0].SourceRecord != "998877" {
		t.Fatalf("unexpected material prices: %+v", mat)
	}
	assertManifestsValid(t, manifests, 1)

	svc, manifestsSvc, err := client.PesquisaPrecos(context.Background(), comprasgov.PesquisaPrecosParams{
		Tipo:               comprasgov.TipoServico,
		CodigoItemCatalogo: 1627,
	})
	if err != nil {
		t.Fatalf("PesquisaPrecos servico: %v", err)
	}
	if len(svc) != 1 || svc[0].SourceRecord != "20000505000022025" {
		t.Fatalf("unexpected service prices: %+v", svc)
	}
	assertManifestsValid(t, manifestsSvc, 1)
}

func TestARPsWindowValidationAndItensARP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/modulo-arp/1_consultarARP":
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"numeroAtaRegistroPreco": "00001/2025",
					"codigoUnidadeGerenciadora": "153049",
					"numeroControlePncpAta": "00394544000185-1-000001/2025",
					"dataVigenciaInicial": "2025-01-01",
					"dataVigenciaFinal": "2025-12-31",
					"valorTotal": 50000.0
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		case "/modulo-arp/2_consultarARPItem":
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"numeroAtaRegistroPreco": "00001/2025",
					"codigoUnidadeGerenciadora": "153049",
					"numeroItem": "00001",
					"codigoItem": 471850,
					"valorUnitario": 22.0,
					"niFornecedor": "12345678000199"
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))

	invalidCases := []struct {
		name   string
		params comprasgov.ARPsParams
	}{
		{"missing_both", comprasgov.ARPsParams{}},
		{"missing_max", comprasgov.ARPsParams{DataVigenciaInicialMin: "2025-01-01"}},
		{"missing_min", comprasgov.ARPsParams{DataVigenciaInicialMax: "2025-06-01"}},
		{"bad_format", comprasgov.ARPsParams{DataVigenciaInicialMin: "01/01/2025", DataVigenciaInicialMax: "2025-06-01"}},
		{"inverted", comprasgov.ARPsParams{DataVigenciaInicialMin: "2025-06-01", DataVigenciaInicialMax: "2025-01-01"}},
		{"over_365_days", comprasgov.ARPsParams{DataVigenciaInicialMin: "2025-01-01", DataVigenciaInicialMax: "2026-01-02"}},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := client.ARPs(context.Background(), tc.params); !errors.Is(err, comprasgov.ErrInvalidARPWindow) {
				t.Fatalf("got err=%v, want ErrInvalidARPWindow", err)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests on invalid ARP windows, got %d", hits.Load())
	}

	// Exact 365-day boundary is valid.
	atas, manifests, err := client.ARPs(context.Background(), comprasgov.ARPsParams{
		DataVigenciaInicialMin: "2025-01-01",
		DataVigenciaInicialMax: "2026-01-01",
	})
	if err != nil {
		t.Fatalf("ARPs 365 days: %v", err)
	}
	if len(atas) != 1 || atas[0].SourceRecord != "00394544000185-1-000001/2025" {
		t.Fatalf("unexpected ARPs: %+v", atas)
	}
	assertManifestsValid(t, manifests, 1)

	// ItensARP rejects partial/over-365 date window, succeeds without dates when filtering by ata.
	if _, _, err := client.ItensARP(context.Background(), comprasgov.ItensARPParams{
		DataVigenciaInicialMin: "2025-01-01",
		DataVigenciaInicialMax: "2026-01-02",
	}); !errors.Is(err, comprasgov.ErrInvalidARPWindow) {
		t.Fatalf("ItensARP >365 days: got err=%v, want ErrInvalidARPWindow", err)
	}

	itens, itemManifests, err := client.ItensARP(context.Background(), comprasgov.ItensARPParams{
		NumeroAtaRegistroPreco:    "00001/2025",
		CodigoUnidadeGerenciadora: "153049",
	})
	if err != nil {
		t.Fatalf("ItensARP: %v", err)
	}
	if len(itens) != 1 || itens[0].SourceRecord != "00001/2025:00001" {
		t.Fatalf("unexpected ItensARP: %+v", itens)
	}
	assertManifestsValid(t, itemManifests, 1)
}

func TestUASGsAndOrgaosRequireStatusParam(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/modulo-uasg/1_consultarUasg":
			if r.URL.Query().Get("statusUasg") == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"codigoUasg": "153049",
					"nomeUasg": "UFRGS",
					"codigoOrgao": 26244,
					"siglaUf": "RS",
					"statusUasg": true
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		case "/modulo-uasg/2_consultarOrgao":
			if r.URL.Query().Get("statusOrgao") == "" {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(`{
				"resultado": [{
					"codigoOrgao": 26244,
					"nomeOrgao": "UNIVERSIDADE FEDERAL DO RIO GRANDE DO SUL",
					"cnpjCpfOrgao": "92969856000198",
					"statusOrgao": false
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))

	if _, _, err := client.UASGs(context.Background(), comprasgov.UASGsParams{CodigoUASG: "153049"}); !errors.Is(err, comprasgov.ErrMissingStatusParam) {
		t.Fatalf("UASGs without statusUasg: got err=%v, want ErrMissingStatusParam", err)
	}
	if _, _, err := client.Orgaos(context.Background(), comprasgov.OrgaosParams{CodigoOrgao: 26244}); !errors.Is(err, comprasgov.ErrMissingStatusParam) {
		t.Fatalf("Orgaos without statusOrgao: got err=%v, want ErrMissingStatusParam", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests when status param missing, got %d", hits.Load())
	}

	uasgs, uasgManifests, err := client.UASGs(context.Background(), comprasgov.UASGsParams{
		StatusUASG: comprasgov.Bool(true),
		CodigoUASG: "153049",
	})
	if err != nil {
		t.Fatalf("UASGs: %v", err)
	}
	if len(uasgs) != 1 || uasgs[0].SourceRecord != "153049" {
		t.Fatalf("unexpected UASGs: %+v", uasgs)
	}
	assertManifestsValid(t, uasgManifests, 1)

	orgaos, orgaoManifests, err := client.Orgaos(context.Background(), comprasgov.OrgaosParams{
		StatusOrgao: comprasgov.Bool(false),
		CodigoOrgao: 26244,
	})
	if err != nil {
		t.Fatalf("Orgaos: %v", err)
	}
	if len(orgaos) != 1 || orgaos[0].SourceRecord != "26244" || orgaos[0].StatusOrgao {
		t.Fatalf("unexpected Orgaos: %+v", orgaos)
	}
	assertManifestsValid(t, orgaoManifests, 1)
}

func TestFornecedoresAndPGC(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/modulo-fornecedor/1_consultarFornecedor": {
			ContentType: "application/json",
			Body: []byte(`{
				"resultado": [{
					"idFornecedor": 55,
					"niFornecedor": "12345678000199",
					"nomeFornecedor": "EXEMPLO LTDA",
					"uf": "RS",
					"ativo": true
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`),
		},
		"/modulo-pgc/1_consultarPgcDetalhe": {
			ContentType: "application/json",
			Body: []byte(`{
				"resultado": [{
					"idContratacaoPncp": "00394452000103-0-000001/2025",
					"orgao": "00394452000103",
					"codigoUasg": "160001",
					"anoPcaProjetoCompra": 2025,
					"codigoItem": 471850,
					"valorTotalEstimado": 12000.50
				}],
				"totalRegistros": 1,
				"totalPaginas": 1,
				"paginasRestantes": 0
			}`),
		},
	})

	client := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(srv.URL))

	forns, fornManifests, err := client.Fornecedores(context.Background(), comprasgov.FornecedoresParams{
		NIFornecedor: "12345678000199",
		Ativo:        comprasgov.Bool(true),
	})
	if err != nil {
		t.Fatalf("Fornecedores: %v", err)
	}
	if len(forns) != 1 || forns[0].SourceRecord != "12345678000199" {
		t.Fatalf("unexpected Fornecedores: %+v", forns)
	}
	assertManifestsValid(t, fornManifests, 1)

	pgcItems, pgcManifests, err := client.PGC(context.Background(), comprasgov.PGCParams{
		Orgao:               "00394452000103",
		AnoPCAProjetoCompra: 2025,
	})
	if err != nil {
		t.Fatalf("PGC: %v", err)
	}
	if len(pgcItems) != 1 || pgcItems[0].SourceRecord != "00394452000103-0-000001/2025" {
		t.Fatalf("unexpected PGC items: %+v", pgcItems)
	}
	assertManifestsValid(t, pgcManifests, 1)
}

func TestPaginationStalledAndMaxPagesAndNotFound(t *testing.T) {
	stalledSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/modulo-servico/6_consultarItemServico": {
			ContentType: "application/json",
			Body: []byte(`{
				"resultado": [],
				"totalRegistros": 10,
				"totalPaginas": 2,
				"paginasRestantes": 1
			}`),
		},
	})
	stalledClient := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(stalledSrv.URL))
	_, manifests, err := stalledClient.CATSER(context.Background(), comprasgov.CATSERParams{CodigoSecao: 1})
	if !errors.Is(err, comprasgov.ErrPaginationStalled) {
		t.Fatalf("got err=%v, want ErrPaginationStalled", err)
	}
	assertManifestsValid(t, manifests, 1)

	// MaxPages caps pagination at 1 page even when more pages remain.
	multiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("pagina"))
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"resultado": []map[string]any{{
				"codigoServico": page,
				"nomeServico":   "SERVICO",
			}},
			"totalRegistros":   3,
			"totalPaginas":     3,
			"paginasRestantes": 3 - page,
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(multiSrv.Close)

	multiClient := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(multiSrv.URL))
	items, maxManifests, err := multiClient.CATSER(context.Background(), comprasgov.CATSERParams{
		Pagina:   2,
		MaxPages: 1,
	})
	if err != nil {
		t.Fatalf("CATSER MaxPages: %v", err)
	}
	if len(items) != 1 || items[0].CodigoServico != 2 {
		t.Fatalf("unexpected MaxPages items: %+v", items)
	}
	assertManifestsValid(t, maxManifests, 1)

	// HTTP 404 propagates coleta.IsNotFound.
	notFoundSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{})
	notFoundClient := comprasgov.NewClient(newTestColetaClient(t), comprasgov.WithBaseURL(notFoundSrv.URL))
	_, _, err = notFoundClient.Fornecedores(context.Background(), comprasgov.FornecedoresParams{NIFornecedor: "000"})
	if !coleta.IsNotFound(err) {
		t.Fatalf("got err=%v, want coleta.IsNotFound", err)
	}
}
