package reguladoras

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T, opts ...coleta.Option) *coleta.Client {
	t.Helper()
	baseOpts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(0),
	}
	baseOpts = append(baseOpts, opts...)
	hc, err := coleta.NewClient(baseOpts...)
	if err != nil {
		t.Fatalf("NewClient coleta: %v", err)
	}
	return hc
}

func makeZIPBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestCatalogAndLookup(t *testing.T) {
	expected := []AgencyCode{ANEEL, ANATEL, ANS, ANVISA, ANP, ANTT, ANTAQ, ANAC, ANA}
	cat := Catalog()
	if len(cat) != len(expected) {
		t.Fatalf("Catalog() len = %d, want %d", len(cat), len(expected))
	}

	seen := make(map[AgencyCode]bool, len(cat))
	for _, info := range cat {
		seen[info.Code] = true
		if info.Name == "" || info.Sector == "" || info.PortalURL == "" {
			t.Errorf("agency %s missing required metadata: %+v", info.Code, info)
		}
		if !info.SupportsKind(KindOutorga) || !info.SupportsKind(KindSancao) || !info.SupportsKind(KindTarifa) {
			t.Errorf("agency %s should document outorga/sancao/tarifa kinds", info.Code)
		}
	}
	for _, code := range expected {
		if !seen[code] {
			t.Errorf("missing agency %s from Catalog()", code)
		}
	}

	// LookupAgency is case-insensitive and returns a defensive copy.
	aneel, ok := LookupAgency(" aneel ")
	if !ok || aneel.Code != ANEEL {
		t.Fatalf("LookupAgency(aneel) = %+v, %v", aneel, ok)
	}
	aneel.RecordKinds[0] = KindSancao
	aneel2, _ := LookupAgency(ANEEL)
	if aneel2.RecordKinds[0] != KindOutorga {
		t.Fatalf("LookupAgency mutated underlying catalog slice")
	}

	if _, err := ParseAgencyCode("invalid"); !errors.Is(err, ErrUnknownAgency) {
		t.Fatalf("ParseAgencyCode(invalid) error = %v, want ErrUnknownAgency", err)
	}
	if _, err := ParseAgencyCode("  "); !errors.Is(err, ErrUnknownAgency) {
		t.Fatalf("ParseAgencyCode(empty) error = %v, want ErrUnknownAgency", err)
	}

	ckanList := CKANAgencies()
	if len(ckanList) < 3 {
		t.Fatalf("CKANAgencies() len = %d, expected at least ANEEL, ANS, ANTT", len(ckanList))
	}
}

func TestClientConfigurationAndBaseURL(t *testing.T) {
	if _, err := NewClient(nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient(nil) error = %v, want ErrInvalidConfig", err)
	}

	hc := newTestColetaClient(t)
	client, err := NewClient(hc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	u, err := client.BaseURL(ANEEL)
	if err != nil || u != "https://dadosabertos.aneel.gov.br" {
		t.Fatalf("BaseURL(ANEEL) = %q, %v", u, err)
	}

	if _, err := client.BaseURL(ANTAQ); !errors.Is(err, ErrCKANUnavailable) {
		t.Fatalf("BaseURL(ANTAQ) error = %v, want ErrCKANUnavailable", err)
	}
	if _, err := client.CKANClient("UNKNOWN"); !errors.Is(err, ErrUnknownAgency) {
		t.Fatalf("CKANClient(UNKNOWN) error = %v, want ErrUnknownAgency", err)
	}

	overrideClient, err := NewClient(
		hc,
		WithBaseURL("http://127.0.0.1:9000/"),
		WithAgencyBaseURL(ANVISA, "http://127.0.0.1:9001/"),
		WithPageSize(25),
		WithAPIKey("secret"),
		WithFetchOptions(coleta.FetchOptions{CacheDays: 3}),
	)
	if err != nil {
		t.Fatalf("NewClient with overrides: %v", err)
	}
	if got, err := overrideClient.BaseURL(ANTAQ); err != nil || got != "http://127.0.0.1:9000" {
		t.Fatalf("BaseURL(ANTAQ) with WithBaseURL = %q, %v", got, err)
	}
	if got, err := overrideClient.BaseURL(ANVISA); err != nil || got != "http://127.0.0.1:9001" {
		t.Fatalf("BaseURL(ANVISA) with WithAgencyBaseURL = %q, %v", got, err)
	}
}

func TestDiscoverDatasetsAndPagination(t *testing.T) {
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/api/3/action/package_search":
			start := r.URL.Query().Get("start")
			var payload map[string]any
			if start == "" || start == "0" {
				payload = map[string]any{
					"help":    "package_search",
					"success": true,
					"result": map[string]any{
						"count": 2,
						"results": []map[string]any{
							{
								"id":         "pkg-outorgas",
								"name":       "outorgas-geracao",
								"title":      "Outorgas de Geração",
								"license_id": "odbl",
								"resources": []map[string]any{
									{
										"id":         "res-csv-1",
										"package_id": "pkg-outorgas",
										"name":       "Outorgas SIGA CSV",
										"format":     "CSV",
										"url":        "http://" + r.Host + "/files/outorgas.csv",
									},
									{
										"id":         "res-pdf-1",
										"package_id": "pkg-outorgas",
										"name":       "Manual PDF",
										"format":     "PDF",
										"url":        "http://" + r.Host + "/files/manual.pdf",
									},
								},
							},
						},
					},
				}
			} else {
				payload = map[string]any{
					"help":    "package_search",
					"success": true,
					"result": map[string]any{
						"count": 2,
						"results": []map[string]any{
							{
								"id":         "pkg-sancoes",
								"name":       "autos-infracao-multas",
								"title":      "Autos de Infração e Sanções",
								"license_id": "odbl",
								"resources": []map[string]any{
									{
										"id":         "res-csv-2",
										"package_id": "pkg-sancoes",
										"name":       "Multas Aplicadas",
										"format":     "CSV",
										"url":        "http://" + r.Host + "/files/sancoes.csv",
									},
								},
							},
						},
					},
				}
			}
			_ = json.NewEncoder(w).Encode(payload)
		case "/api/3/action/package_show":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"help":    "package_show",
				"success": true,
				"result": map[string]any{
					"id":    "pkg-outorgas",
					"name":  "outorgas-geracao",
					"title": "Outorgas de Geração",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client, err := NewClient(hc, WithBaseURL(srv.URL), WithAPIKey("token-123"), WithPageSize(1))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	res, err := client.DiscoverDatasets(ctx, ANEEL, DiscoveryParams{
		AllPages: true,
		Rows:     1,
	})
	if err != nil {
		t.Fatalf("DiscoverDatasets: %v", err)
	}
	if seenAuth != "token-123" {
		t.Errorf("Authorization header = %q, want token-123", seenAuth)
	}
	if res.Agency.Code != ANEEL || res.Count != 2 || len(res.Packages) != 2 {
		t.Fatalf("unexpected discovery result: agency=%s count=%d packages=%d", res.Agency.Code, res.Count, len(res.Packages))
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("Manifests len = %d, want 2", len(res.Manifests))
	}
	if len(res.Resources) != 3 {
		t.Fatalf("Resources len = %d, want 3", len(res.Resources))
	}
	if res.Resources[0].Kind != KindOutorga {
		t.Errorf("resource[0].Kind = %q, want OUTORGA", res.Resources[0].Kind)
	}
	if res.Resources[2].Kind != KindSancao {
		t.Errorf("resource[2].Kind = %q, want SANCAO", res.Resources[2].Kind)
	}

	csvRes := FindCSVResources(res.Packages[0])
	if len(csvRes) != 1 || csvRes[0].ID != "res-csv-1" {
		t.Fatalf("FindCSVResources = %+v", csvRes)
	}

	// Kind filter on DiscoverDatasets
	filtered, err := client.DiscoverDatasets(ctx, ANEEL, DiscoveryParams{
		AllPages: true,
		Rows:     1,
		Kind:     KindOutorga,
	})
	if err != nil {
		t.Fatalf("DiscoverDatasets filtered: %v", err)
	}
	for _, r := range filtered.Resources {
		if r.Kind != KindOutorga {
			t.Errorf("filtered resource had kind %q, want OUTORGA", r.Kind)
		}
	}

	// IterDatasets early stop
	iterCount := 0
	for pkg, err := range client.IterDatasets(ctx, ANEEL, DiscoveryParams{Rows: 1}) {
		if err != nil {
			t.Fatalf("IterDatasets: %v", err)
		}
		if pkg.ID == "" {
			t.Fatalf("IterDatasets returned empty package ID")
		}
		iterCount++
		break
	}
	if iterCount != 1 {
		t.Fatalf("iterCount = %d, want 1", iterCount)
	}

	pkg, err := client.PackageShow(ctx, ANEEL, "outorgas-geracao")
	if err != nil || pkg.ID != "pkg-outorgas" {
		t.Fatalf("PackageShow = %+v, %v", pkg, err)
	}
}

func TestEndToEndCKANAndFixtureStreaming(t *testing.T) {
	outorgasCSV := "\xef\xbb\xbfNumCPFCNPJ;NomRazaoSocial;Tipo_Ato;Numero_Ato;Data_Ato;Processo;Codigo_CEG;Nom_Empreendimento;Situacao;UF;Municipio\n" +
		"02.429.144/0001-93;CPFL Geração S.A.;Resolução Autorizativa;12345/2024;2024-03-15;48500.001234/2024-11;UHE.PH.SP.000001-1.01;Usina Teste;Operação;SP;Campinas\n"

	sancoesCSV := "cnpj_autuado,razao_social,auto_infracao,processo,tipo_sancao,motivo,valor_multa,situacao,uf\n" +
		"33.000.167/0001-01,Concessionária Via Sul S.A.,AI-998/2024,50500.010203/2024-99,Multa,Atraso em obra rodoviária,\"R$ 125.430,75\",Ativa,RS\n"

	tarifasCSV := "cnpj;concessionaria;ato_tarifario;data_ato;tipo_tarifa;categoria;unidade;valor_tarifa;vigencia_inicio\n" +
		"17.155.730/0001-64;Operadora Saúde Brasil;REH 450/2024;2024-06-01;Reajuste Anual;Plano Individual;BRL/mes;1450.90;2024-07-01\n"

	anatelZIP := makeZIPBytes(t, map[string][]byte{
		"prestadoras.csv": []byte("nu_cnpj_prestadora;razao_social;ato;processo_sei;servico;fistel;uf\n02.558.157/0001-62;Telefônica Brasil S.A.;Ato 5100/2023;53500.000111/2023-00;SCM;50401234567;SP\n"),
	})

	var srv *httptest.Server
	packageSearchBody := func(host string) []byte {
		body, _ := json.Marshal(map[string]any{
			"help":    "package_search",
			"success": true,
			"result": map[string]any{
				"count": 1,
				"results": []map[string]any{
					{
						"id":         "aneel-outorgas",
						"name":       "outorgas-aneel",
						"title":      "Outorgas ANEEL",
						"license_id": "odbl",
						"resources": []map[string]any{
							{
								"id":         "res-outorga-1",
								"package_id": "aneel-outorgas",
								"name":       "Outorgas 2024",
								"format":     "CSV",
								"url":        "http://" + host + "/dados/outorgas.csv",
							},
						},
					},
				},
			},
		})
		return body
	}

	// Build a coletatest fixture server for static routes and wrap package_search dynamically.
	fixtureSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/dados/outorgas.csv": {
			Body:        []byte(outorgasCSV),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"v1-outorgas"`,
		},
		"/dados/sancoes.csv": {
			Body:        []byte(sancoesCSV),
			ContentType: "text/csv; charset=utf-8",
		},
		"/dados/tarifas.csv": {
			Body:        []byte(tarifasCSV),
			ContentType: "text/csv; charset=utf-8",
		},
		"/dados/prestadoras.zip": {
			Body:         anatelZIP,
			ContentType:  "application/zip",
			LastModified: time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC),
		},
		"/dados/blocked.csv": {
			Body:        []byte("<!doctype html><html><body>Request Rejected</body></html>"),
			ContentType: "text/html",
		},
	})

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/3/action/package_search" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(packageSearchBody(strings.TrimPrefix(fixtureSrv.URL, "http://")))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client, err := NewClient(hc, WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	disc, err := client.DiscoverDatasets(ctx, ANEEL, DiscoveryParams{Kind: KindOutorga})
	if err != nil {
		t.Fatalf("DiscoverDatasets: %v", err)
	}
	if len(disc.Resources) != 1 {
		t.Fatalf("Resources len = %d, want 1", len(disc.Resources))
	}

	var outorgas []Outorga
	m1, err := client.StreamOutorgasResource(ctx, ANEEL, disc.Resources[0].Resource, func(o Outorga) error {
		outorgas = append(outorgas, o)
		return nil
	}, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("StreamOutorgasResource: %v", err)
	}
	if m1.SHA256 == "" || m1.CacheReused {
		t.Fatalf("unexpected manifest on first fetch: %+v", m1)
	}
	if len(outorgas) != 1 {
		t.Fatalf("outorgas len = %d, want 1", len(outorgas))
	}
	gotO := outorgas[0]
	if gotO.Agency != ANEEL || gotO.CNPJ != "02429144000193" || gotO.CNPJRaw != "02.429.144/0001-93" {
		t.Errorf("unexpected outorga agency/cnpj: %+v", gotO)
	}
	if gotO.Ato != "Resolução Autorizativa 12345/2024" || gotO.Processo != "48500.001234/2024-11" {
		t.Errorf("unexpected outorga ato/processo: %+v", gotO)
	}
	if gotO.CodigoOutorga != "UHE.PH.SP.000001-1.01" || gotO.Empreendimento != "Usina Teste" {
		t.Errorf("unexpected outorga codigo/empreendimento: %+v", gotO)
	}
	if gotO.Provenance.DatasetID != "aneel-outorgas" || gotO.Provenance.ResourceID != "res-outorga-1" || gotO.Provenance.RowNumber != 1 || gotO.Provenance.Manifest == nil || gotO.Provenance.Manifest.SHA256 != m1.SHA256 {
		t.Errorf("unexpected outorga provenance: %+v", gotO.Provenance)
	}

	// Second call with CacheDays=7 reuses local cache.
	m2, err := client.StreamOutorgasResource(ctx, ANEEL, disc.Resources[0].Resource, func(o Outorga) error {
		return nil
	}, coleta.FetchOptions{CacheDays: 7})
	if err != nil || !m2.CacheReused {
		t.Fatalf("expected CacheReused=true, got %+v (err=%v)", m2, err)
	}

	// Stream sanctions via direct URL
	var sancoes []Sancao
	if _, err := client.StreamSancoesURL(ctx, ANTT, fixtureSrv.URL+"/dados/sancoes.csv", func(s Sancao) error {
		sancoes = append(sancoes, s)
		return nil
	}); err != nil {
		t.Fatalf("StreamSancoesURL: %v", err)
	}
	if len(sancoes) != 1 || sancoes[0].Agency != ANTT || sancoes[0].CNPJ != "33000167000101" || sancoes[0].Ato != "AI-998/2024" {
		t.Fatalf("unexpected sancao: %+v", sancoes)
	}
	if sancoes[0].ValorMultaCents == nil || *sancoes[0].ValorMultaCents != 12543075 {
		t.Fatalf("ValorMultaCents = %v, want 12543075", sancoes[0].ValorMultaCents)
	}

	// Stream tariffs via direct URL
	var tarifas []Tarifa
	if _, err := client.StreamTarifasURL(ctx, ANS, fixtureSrv.URL+"/dados/tarifas.csv", func(tf Tarifa) error {
		tarifas = append(tarifas, tf)
		return nil
	}); err != nil {
		t.Fatalf("StreamTarifasURL: %v", err)
	}
	if len(tarifas) != 1 || tarifas[0].Agency != ANS || tarifas[0].Ato != "REH 450/2024" {
		t.Fatalf("unexpected tarifa: %+v", tarifas)
	}
	if tarifas[0].ValorTarifaCents == nil || *tarifas[0].ValorTarifaCents != 145090 || tarifas[0].Moeda != "BRL" {
		t.Fatalf("ValorTarifaCents = %v, Moeda = %q", tarifas[0].ValorTarifaCents, tarifas[0].Moeda)
	}

	// Stream ZIP resource (ANATEL prestadoras.zip)
	var zipOutorgas []Outorga
	if _, err := client.StreamOutorgasURL(ctx, ANATEL, fixtureSrv.URL+"/dados/prestadoras.zip", func(o Outorga) error {
		zipOutorgas = append(zipOutorgas, o)
		return nil
	}); err != nil {
		t.Fatalf("StreamOutorgasURL(zip): %v", err)
	}
	if len(zipOutorgas) != 1 || zipOutorgas[0].Agency != ANATEL || zipOutorgas[0].CNPJ != "02558157000162" || zipOutorgas[0].CodigoOutorga != "50401234567" {
		t.Fatalf("unexpected zip outorga: %+v", zipOutorgas)
	}

	// HTML WAF page must fail cleanly with ErrUnsupportedFormat
	if _, err := client.StreamOutorgasURL(ctx, ANTT, fixtureSrv.URL+"/dados/blocked.csv", func(Outorga) error {
		return nil
	}); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat for HTML payload, got %v", err)
	}

	// OpenResource works even for non-CKAN agency with direct URL
	rc, openManifest, err := client.OpenResource(ctx, ANVISA, ckan.Resource{URL: fixtureSrv.URL + "/dados/outorgas.csv"})
	if err != nil {
		t.Fatalf("OpenResource(ANVISA): %v", err)
	}
	_ = rc.Close()
	if openManifest.SHA256 == "" {
		t.Fatalf("expected non-empty manifest SHA256")
	}
}

func TestCSVParsersEncodingDelimitersAndErrors(t *testing.T) {
	// Windows-1252 bytes: "Concessão", "Geração", "São Paulo", NUL byte
	win1252 := []byte("agencia;cpf_cnpj;razao_social;tipo_ato;numero_ato;municipio\n" +
		"ANAC;123.456.789-01;Avi\xe3o T\xe1xi A\xe9reo;Portaria;77/2025;S\xe3o Paulo\x00\n")

	var out []Outorga
	err := ParseOutorgas(bytes.NewReader(win1252), ParseOptions{SourceURL: "local://test"}, func(o Outorga) error {
		out = append(out, o)
		return nil
	})
	if err != nil {
		t.Fatalf("ParseOutorgas win1252: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("len = %d, want 1", len(out))
	}
	if out[0].Agency != ANAC {
		t.Errorf("inferred Agency = %q, want ANAC", out[0].Agency)
	}
	if out[0].CNPJ != "" || out[0].CPFCNPJ != "12345678901" {
		t.Errorf("CPF should populate CPFCNPJ only: cnpj=%q cpfCnpj=%q", out[0].CNPJ, out[0].CPFCNPJ)
	}
	if out[0].RazaoSocial != "Avião Táxi Aéreo" || out[0].Municipio != "São Paulo" || out[0].Ato != "Portaria 77/2025" {
		t.Errorf("unexpected decoded fields: %+v", out[0])
	}

	// ZIP helpers directly
	zipPayload := makeZIPBytes(t, map[string][]byte{
		"readme.md":   []byte("ignore me"),
		"sancoes.csv": []byte("cnpj;nome;ato;valor_multa\n11222333000181;Empresa X;Auto 1;1.234,56\n"),
		"tarifas.csv": []byte("cnpj;nome;ato;valor_tarifa\n11222333000181;Empresa X;Res 2;0.456\n"),
	})
	var sancs []Sancao
	if err := ParseSancoesZIP(bytes.NewReader(zipPayload), int64(len(zipPayload)), ParseOptions{Agency: ANP}, func(s Sancao) error {
		if s.ValorMultaRaw == "1.234,56" {
			sancs = append(sancs, s)
		}
		return nil
	}); err != nil {
		t.Fatalf("ParseSancoesZIP: %v", err)
	}
	if len(sancs) != 1 || *sancs[0].ValorMultaCents != 123456 {
		t.Fatalf("ParseSancoesZIP result = %+v", sancs)
	}

	// Callback error stops streaming immediately
	sentinel := errors.New("stop early")
	csvMulti := "cnpj;ato\n11222333000181;Ato 1\n11222333000181;Ato 2\n"
	count := 0
	err = ParseOutorgas(strings.NewReader(csvMulti), ParseOptions{Agency: ANA}, func(o Outorga) error {
		count++
		return sentinel
	})
	if !errors.Is(err, sentinel) || count != 1 {
		t.Fatalf("early stop err=%v count=%d, want sentinel and 1", err, count)
	}

	// Validation & error cases
	if err := ParseOutorgas(strings.NewReader(""), ParseOptions{}, func(Outorga) error { return nil }); !errors.Is(err, ErrEmptyCSV) {
		t.Fatalf("empty CSV err = %v, want ErrEmptyCSV", err)
	}
	if err := ParseSancoes(strings.NewReader("cnpj;valor_multa\n11222333000181;invalido\n"), ParseOptions{Agency: ANEEL}, func(Sancao) error { return nil }); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("invalid money CSV err = %v, want ErrInvalidCSV", err)
	}
	if err := ParseTarifas(strings.NewReader("cnpj;ato\n"), ParseOptions{}, nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("nil callback err = %v, want ErrNilCallback", err)
	}
	noCSVZip := makeZIPBytes(t, map[string][]byte{"info.json": []byte("{}")})
	if err := ParseTarifasZIP(bytes.NewReader(noCSVZip), int64(len(noCSVZip)), ParseOptions{}, func(Tarifa) error { return nil }); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("zip without csv err = %v, want ErrUnsupportedFormat", err)
	}
}
