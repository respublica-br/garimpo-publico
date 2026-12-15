package transparenciaestadual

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

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	c, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithUserAgent("transparencia-estadual-test/1.0"),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return c
}

func TestCatalogLookupAndSummary(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != 27 {
		t.Fatalf("Catalog() len = %d, want 27 UFs", len(catalog))
	}

	// Ensure defensive copies are returned.
	origUF := catalog[0].UF
	catalog[0].UF = "XX"
	fresh := Catalog()
	if fresh[0].UF != origUF {
		t.Fatalf("Catalog() did not return defensive copy: got %q want %q", fresh[0].UF, origUF)
	}

	for _, uf := range []string{"BA", "SC", "ES", "MG"} {
		cov, ok := Lookup(uf)
		if !ok {
			t.Fatalf("Lookup(%q) failed", uf)
		}
		if !cov.Implemented || !cov.SupportsCKAN() || !cov.SupportsBulkCollection() {
			t.Fatalf("UF %s should be implemented CKAN: %+v", uf, cov)
		}
		if cov.CKANBaseURL == "" {
			t.Fatalf("UF %s missing CKANBaseURL", uf)
		}
	}

	es, ok := Lookup("espírito santo")
	if !ok || es.UF != "ES" || es.Status != CoverageComplete {
		t.Fatalf("Lookup(\"espírito santo\") = (%+v, %v), want ES COMPLETE", es, ok)
	}

	se, ok := Lookup("se")
	if !ok || se.AccessMethod != AccessAPI || se.Implemented || se.SupportsCKAN() {
		t.Fatalf("unexpected SE coverage: %+v", se)
	}
	if !se.HasGap() {
		t.Fatal("SE should report HasGap() == true")
	}

	rs, ok := Lookup("RS")
	if !ok || rs.AccessMethod != AccessBulkDownload || rs.Implemented || rs.PortalURL == "" {
		t.Fatalf("unexpected RS coverage: %+v, ok=%v", rs, ok)
	}

	rj, ok := Lookup("RJ")
	if !ok || rj.License != "PDDL" || rj.AccessMethod != AccessCKAN || rj.Implemented {
		t.Fatalf("unexpected RJ coverage: %+v, ok=%v", rj, ok)
	}

	for _, uf := range []string{"SP", "PR"} {
		cov, ok := Lookup(uf)
		if !ok || cov.Implemented || cov.Status != CoveragePartial || cov.LAIPath == "" {
			t.Fatalf("unexpected %s coverage: %+v", uf, cov)
		}
	}

	ac, ok := Lookup("AC")
	if !ok || ac.Status != CoverageUnavailable || ac.SupportsBulkCollection() || ac.LAIPath == "" {
		t.Fatalf("unexpected AC coverage: %+v, ok=%v", ac, ok)
	}

	if _, ok := Lookup("ZZ"); ok {
		t.Fatal("expected Lookup(\"ZZ\") to return false")
	}

	ckanStates := CKANStates()
	if len(ckanStates) != 4 {
		t.Fatalf("CKANStates() len = %d, want 4 (BA, SC, ES, MG)", len(ckanStates))
	}

	apiStates := ByAccessMethod(AccessAPI)
	if len(apiStates) != 1 || apiStates[0].UF != "SE" {
		t.Fatalf("ByAccessMethod(AccessAPI) = %+v, want [SE]", apiStates)
	}

	summary := Summarize(fresh)
	if summary.TotalStates != 27 || summary.Implemented != 4 || summary.CKANSupported != 4 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if summary.Unavailable == 0 || summary.Partial == 0 || summary.Complete == 0 {
		t.Fatalf("unexpected summary status breakdown: %+v", summary)
	}
}

func TestParseCentavos(t *testing.T) {
	tests := []struct {
		raw  string
		want int64
	}{
		{"0", 0},
		{"0,00", 0},
		{"100", 10000},
		{"1.234,56", 123456},
		{"R$ 1.234,56", 123456},
		{"-R$ 50,5", -5050},
		{"R$ -10,25", -1025},
		{"1234.56", 123456},
		{"1.234.567", 123456700},
		{"5,899", 590},
		{"5,894", 589},
		{",50", 50},
	}

	for _, tc := range tests {
		got, err := ParseCentavos(tc.raw)
		if err != nil {
			t.Fatalf("ParseCentavos(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ParseCentavos(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	invalid := []string{"", "   ", "R$", "abc", "1,2,3", "1,2.3", "99999999999999999999"}
	for _, raw := range invalid {
		if _, err := ParseCentavos(raw); !errors.Is(err, ErrInvalidMoney) {
			t.Fatalf("ParseCentavos(%q) err = %v, want ErrInvalidMoney", raw, err)
		}
	}

	for _, empty := range []string{"", "  ", "-", "NULL", "n/a"} {
		cents, ok, err := ParseOptionalCentavos(empty)
		if err != nil || ok || cents != 0 {
			t.Fatalf("ParseOptionalCentavos(%q) = (%d, %v, %v), want (0, false, nil)", empty, cents, ok, err)
		}
	}
}

func TestNewClientAndOptions(t *testing.T) {
	if _, err := NewClient(nil, WithBaseURL("https://dados.ba.gov.br")); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient(nil) err = %v, want ErrInvalidConfig", err)
	}

	hc := newTestColetaClient(t)
	if _, err := NewClient(hc); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient without baseURL/UF err = %v, want ErrInvalidConfig", err)
	}

	ba, err := NewClientForUF(hc, "ba")
	if err != nil {
		t.Fatalf("NewClientForUF(ba): %v", err)
	}
	if ba.UF() != "BA" || ba.BaseURL() != "https://dados.ba.gov.br" || ba.CKAN() == nil {
		t.Fatalf("unexpected BA client: uf=%q url=%q ckan=%v", ba.UF(), ba.BaseURL(), ba.CKAN())
	}
	cov, ok := ba.Coverage()
	if !ok || cov.UF != "BA" {
		t.Fatalf("Coverage() = (%+v, %v), want BA", cov, ok)
	}

	if _, err := NewClientForUF(hc, "SE"); !errors.Is(err, ErrUnsupportedUF) {
		t.Fatalf("NewClientForUF(SE) err = %v, want ErrUnsupportedUF", err)
	}
	if _, err := NewClientForUF(hc, "RS"); !errors.Is(err, ErrUnsupportedUF) {
		t.Fatalf("NewClientForUF(RS) err = %v, want ErrUnsupportedUF", err)
	}
	if _, err := NewClientForUF(hc, "XX"); !errors.Is(err, ErrUnsupportedUF) {
		t.Fatalf("NewClientForUF(XX) err = %v, want ErrUnsupportedUF", err)
	}
	if _, err := NewClient(hc, WithBaseURL("://bad-url")); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient(bad-url) err = %v, want ErrInvalidConfig", err)
	}
}

func TestListAndSearchDatasetsPagination(t *testing.T) {
	var seenQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/3/action/package_list":
			_ = json.NewEncoder(w).Encode(ckan.Envelope[[]string]{
				Success: true,
				Result:  []string{"despesas-2024", "contratos-2024"},
			})
		case "/api/3/action/package_search":
			q := r.URL.Query()
			seenQueries = append(seenQueries, q.Encode())
			start := q.Get("start")
			var result ckan.PackageSearchResult
			if start == "" || start == "0" {
				result = ckan.PackageSearchResult{
					Count: 2,
					Results: []ckan.Package{
						{
							ID:   "pkg-desp-1",
							Name: "despesas-2024-q1",
							Resources: []ckan.Resource{
								{ID: "res-1", PackageID: "pkg-desp-1", Name: "despesas_2024.csv", Format: "CSV", URL: "http://example.invalid/despesas_2024.csv"},
							},
						},
					},
				}
			} else {
				result = ckan.PackageSearchResult{
					Count: 2,
					Results: []ckan.Package{
						{
							ID:   "pkg-desp-2",
							Name: "despesas-2024-q2",
							Resources: []ckan.Resource{
								{ID: "res-2", PackageID: "pkg-desp-2", Name: "despesas_2024_q2.csv", Format: "CSV", URL: "http://example.invalid/despesas_2024_q2.csv"},
							},
						},
					},
				}
			}
			_ = json.NewEncoder(w).Encode(ckan.Envelope[ckan.PackageSearchResult]{
				Success: true,
				Result:  result,
			})
		case "/api/3/action/package_show":
			_ = json.NewEncoder(w).Encode(ckan.Envelope[ckan.Package]{
				Success: true,
				Result: ckan.Package{
					ID:    "pkg-contratos-2024",
					Name:  "contratos-2024",
					Title: "Contratos Estaduais 2024",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client, err := NewClientForUF(hc, "MG", WithBaseURL(srv.URL), WithPageSize(1))
	if err != nil {
		t.Fatalf("NewClientForUF: %v", err)
	}

	ctx := context.Background()
	names, err := client.ListDatasets(ctx)
	if err != nil {
		t.Fatalf("ListDatasets: %v", err)
	}
	if len(names) != 2 || names[0] != "despesas-2024" {
		t.Fatalf("ListDatasets = %v, want 2 items", names)
	}

	res, err := client.SearchDespesas(ctx, 2024, coleta.FetchOptions{CacheDays: 1})
	if err != nil {
		t.Fatalf("SearchDespesas: %v", err)
	}
	if res.UF != "MG" || res.Count != 2 || len(res.Packages) != 2 || len(res.Manifests) != 2 {
		t.Fatalf("unexpected SearchDespesas result: %+v", res)
	}
	if len(seenQueries) != 2 || !strings.Contains(seenQueries[0], "q=despesas+2024") {
		t.Fatalf("unexpected package_search queries: %v", seenQueries)
	}

	var iterated []string
	for pkg, err := range client.IterDatasets(ctx, SearchParams{Kind: KindDespesas, Year: 2024}) {
		if err != nil {
			t.Fatalf("IterDatasets: %v", err)
		}
		iterated = append(iterated, pkg.ID)
	}
	if len(iterated) != 2 {
		t.Fatalf("IterDatasets yielded %d packages, want 2", len(iterated))
	}

	pkg, err := client.PackageShow(ctx, "contratos-2024")
	if err != nil {
		t.Fatalf("PackageShow: %v", err)
	}
	if pkg.ID != "pkg-contratos-2024" {
		t.Fatalf("PackageShow ID = %q, want pkg-contratos-2024", pkg.ID)
	}

	if _, err := client.SearchDespesas(ctx, -1); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("SearchDespesas(-1) err = %v, want ErrInvalidParams", err)
	}
	if _, err := client.SearchContratos(ctx, -1); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("SearchContratos(-1) err = %v, want ErrInvalidParams", err)
	}
	if _, err := client.SearchDatasets(ctx, SearchParams{Kind: "invalid"}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("SearchDatasets(invalid) err = %v, want ErrInvalidParams", err)
	}
}

func TestFindResources(t *testing.T) {
	pkg := ckan.Package{
		ID:   "pkg-1",
		Name: "execucao-2024",
		Resources: []ckan.Resource{
			{ID: "r1", Name: "despesas_empenhos.csv", Format: "CSV", URL: "https://example.invalid/despesas_empenhos.csv"},
			{ID: "r2", Name: "dicionario_despesas.csv", Format: "CSV", URL: "https://example.invalid/dicionario_despesas.csv"},
			{ID: "r3", Name: "contratos_vigentes.csv", Format: "CSV", URL: "https://example.invalid/contratos_vigentes.csv"},
			{ID: "r4", Name: "aditivos_contrato.csv", Format: "CSV", URL: "https://example.invalid/aditivos_contrato.csv"},
			{ID: "r5", Name: "notas.pdf", Format: "PDF", URL: "https://example.invalid/notas.pdf"},
		},
	}

	desp := FindDespesaResources(pkg)
	if len(desp) != 1 || desp[0].ID != "r1" {
		t.Fatalf("FindDespesaResources = %+v, want [r1]", desp)
	}

	con := FindContratoResources(pkg)
	if len(con) != 1 || con[0].ID != "r3" {
		t.Fatalf("FindContratoResources = %+v, want [r3]", con)
	}

	allCSV := FindCSVResources(pkg)
	if len(allCSV) != 4 {
		t.Fatalf("FindCSVResources len = %d, want 4", len(allCSV))
	}

	zipPkg := ckan.Package{
		ID:   "pkg-zip",
		Name: "despesas-2023",
		Resources: []ckan.Resource{
			{ID: "z1", Name: "Despesas 2023", Format: "ZIP", URL: "https://example.invalid/despesas-2023.zip"},
		},
	}
	if got := FindDespesaResources(zipPkg); len(got) != 1 || got[0].ID != "z1" {
		t.Fatalf("FindDespesaResources(zipPkg) = %+v, want [z1]", got)
	}
}

func TestParseDespesasLatin1BOMAndProvenance(t *testing.T) {
	// Latin-1 / Windows-1252 bytes: "Saúde" (0xfa), "Construção" (0xe7, 0xe3)
	header := "\xef\xbb\xbfEXERCICIO;CD_ORGAO;NM_ORGAO;NR_EMPENHO;DT_EMPENHO;CPF_CNPJ_FAVORECIDO;NM_FAVORECIDO;HISTORICO;VL_EMPENHADO;VL_LIQUIDADO;VL_PAGO;PROGRAMA_GOVERNO\n"
	row1 := "2024;2001;Secretaria de Sa\xfade;2024NE0001;2024-02-10;12.345.678/0001-90;Construtora Alpha Ltda;Constru\xe7\xe3o de UBS;1.500.000,00;750.000,25;500.000,10;Sa\xfade Mais\n"
	row2 := "2024;2002;Secretaria de Educa\xe7\xe3o;2024NE0002;2024-03-01;98.765.432/0001-00;Editora Beta;Livros;R$ 300,00;-;0,00;\n"

	var buf bytes.Buffer
	buf.WriteString(header)
	buf.WriteString(row1)
	buf.WriteString(row2)

	var got []Despesa
	err := ParseDespesas(
		&buf,
		func(d Despesa) error {
			got = append(got, d)
			return nil
		},
		WithRecordUF("BA"),
		WithDatasetID("ds-desp-ba"),
		WithResourceID("res-desp-2024"),
		WithResourceName("despesas_2024.csv"),
		WithSourceURL("https://dados.ba.gov.br/dataset/ds-desp-ba/resource/res-desp-2024/download/despesas_2024.csv"),
	)
	if err != nil {
		t.Fatalf("ParseDespesas: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d records, want 2", len(got))
	}

	first := got[0]
	if first.UF != "BA" || first.Exercicio != 2024 {
		t.Fatalf("unexpected UF/Exercicio: %+v", first)
	}
	if first.NomeOrgao != "Secretaria de Saúde" || first.Historico != "Construção de UBS" {
		t.Fatalf("unexpected normalized strings: orgao=%q hist=%q", first.NomeOrgao, first.Historico)
	}
	if !first.HasValorEmpenhado || first.ValorEmpenhadoCents != 150000000 {
		t.Fatalf("ValorEmpenhado = %d (%v), want 150000000", first.ValorEmpenhadoCents, first.HasValorEmpenhado)
	}
	if !first.HasValorLiquidado || first.ValorLiquidadoCents != 75000025 {
		t.Fatalf("ValorLiquidado = %d (%v), want 75000025", first.ValorLiquidadoCents, first.HasValorLiquidado)
	}
	if !first.HasValorPago || first.ValorPagoCents != 50000010 {
		t.Fatalf("ValorPago = %d (%v), want 50000010", first.ValorPagoCents, first.HasValorPago)
	}
	if first.DatasetID != "ds-desp-ba" || first.ResourceID != "res-desp-2024" || first.SourceRecord != "row:2" || first.RowNumber != 2 {
		t.Fatalf("unexpected provenance: %+v", first)
	}
	if first.Extras["PROGRAMA_GOVERNO"] != "Saúde Mais" {
		t.Fatalf("unexpected Extras: %+v", first.Extras)
	}

	second := got[1]
	if second.ValorEmpenhadoCents != 30000 || !second.HasValorEmpenhado {
		t.Fatalf("second ValorEmpenhado = %d (%v), want 30000 (true)", second.ValorEmpenhadoCents, second.HasValorEmpenhado)
	}
	if second.HasValorLiquidado {
		t.Fatalf("second ValorLiquidado should be absent for '-', got %d", second.ValorLiquidadoCents)
	}
	if !second.HasValorPago || second.ValorPagoCents != 0 {
		t.Fatalf("second ValorPago = %d (%v), want 0 (true)", second.ValorPagoCents, second.HasValorPago)
	}
	if second.Extras != nil {
		t.Fatalf("expected nil Extras for empty extra col, got %+v", second.Extras)
	}
}

func TestParseErrorsAndCallbackStop(t *testing.T) {
	if err := ParseDespesas(strings.NewReader(""), func(Despesa) error { return nil }); !errors.Is(err, ErrEmptyCSV) {
		t.Fatalf("empty CSV err = %v, want ErrEmptyCSV", err)
	}
	if err := ParseContratos(strings.NewReader("NR_CONTRATO\n1\n"), nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("nil callback err = %v, want ErrNilCallback", err)
	}

	badMoney := "NR_EMPENHO,VALOR_PAGO\n1,nao-numerico\n"
	if err := ParseDespesas(strings.NewReader(badMoney), func(Despesa) error { return nil }); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("badMoney err = %v, want ErrInvalidCSV", err)
	}

	stopErr := errors.New("stop early")
	csvData := "NR_EMPENHO;VALOR\n1;10,00\n2;20,00\n"
	count := 0
	err := ParseDespesas(strings.NewReader(csvData), func(Despesa) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("callback stop err=%v count=%d, want stopErr/1", err, count)
	}
}

func TestStreamResourcesAndZIPViaFixtureServer(t *testing.T) {
	csvDespesas := strings.Join([]string{
		"EXERCICIO,NM_ORGAO,NR_EMPENHO,CPF_CNPJ_FAVORECIDO,NM_FAVORECIDO,VALOR",
		"2024,Secretaria da Fazenda,2024NE0100,11.222.333/0001-44,Empresa Tech SC,125000.50",
	}, "\n")

	csvContratos := strings.Join([]string{
		"ANO_CONTRATO;NM_ORGAO;NR_CONTRATO;CNPJ_CONTRATADO;NM_CONTRATADO;DATA_INICIO_VIGENCIA;DATA_FIM_VIGENCIA;VL_CONTRATO;VL_ATUALIZADO",
		"2024;Secretaria de Infraestrutura;042/2024;98.765.432/0001-10;Construtora Sul SA;2024-03-01;2025-03-01;240.500,50;260.000,00",
	}, "\n")

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w1, err := zw.Create("2024/contratos_estado.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w1.Write([]byte(csvContratos))
	w2, err := zw.Create("2024/aditivo_contrato.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w2.Write([]byte("NR_CONTRATO;DS_ADITIVO\n042/2024;Prazo\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/3/action/package_show", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		var pkg ckan.Package
		switch id {
		case "despesas-2024":
			pkg = ckan.Package{
				ID:   "pkg-desp",
				Name: "despesas-2024",
				Resources: []ckan.Resource{
					{ID: "res-desp", PackageID: "pkg-desp", Name: "despesas.csv", Format: "CSV", URL: srvURL + "/files/despesas.csv"},
					{ID: "res-dic", PackageID: "pkg-desp", Name: "dicionario_despesas.csv", Format: "CSV", URL: srvURL + "/files/dicionario_despesas.csv"},
				},
			}
		case "contratos-2024":
			pkg = ckan.Package{
				ID:   "pkg-con",
				Name: "contratos-2024",
				Resources: []ckan.Resource{
					{ID: "res-con-zip", PackageID: "pkg-con", Name: "contratos-2024.zip", Format: "ZIP", URL: srvURL + "/files/contratos-2024.zip"},
				},
			}
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(ckan.Envelope[ckan.Package]{
			Success: true,
			Result:  pkg,
		})
	})

	fileSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/files/despesas.csv": {
			Body:        []byte(csvDespesas),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"desp-v1"`,
		},
		"/files/contratos-2024.zip": {
			Body:        zipBuf.Bytes(),
			ContentType: "application/zip",
			ETag:        `"con-v1"`,
		},
	})
	mux.Handle("/files/", fileSrv.Config.Handler)

	apiSrv := httptest.NewServer(mux)
	defer apiSrv.Close()
	srvURL = apiSrv.URL

	hc := newTestColetaClient(t)
	client, err := NewClientForUF(hc, "SC", WithBaseURL(apiSrv.URL))
	if err != nil {
		t.Fatalf("NewClientForUF: %v", err)
	}

	ctx := context.Background()
	despPkg, err := client.PackageShow(ctx, "despesas-2024")
	if err != nil {
		t.Fatalf("PackageShow despesas-2024: %v", err)
	}

	var despesas []Despesa
	despManifests, err := client.StreamDespesasDataset(ctx, *despPkg, func(d Despesa) error {
		despesas = append(despesas, d)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamDespesasDataset: %v", err)
	}
	if len(despManifests) != 1 || despManifests[0].SHA256 == "" {
		t.Fatalf("unexpected despManifests: %+v", despManifests)
	}
	if len(despesas) != 1 || despesas[0].UF != "SC" || despesas[0].ValorCents != 12500050 || !despesas[0].HasValor || despesas[0].ResourceID != "res-desp" {
		t.Fatalf("unexpected despesas: %+v", despesas)
	}

	conPkg, err := client.PackageShow(ctx, "contratos-2024")
	if err != nil {
		t.Fatalf("PackageShow contratos-2024: %v", err)
	}

	var contratos []Contrato
	conManifests, err := client.StreamContratosDataset(ctx, *conPkg, func(c Contrato) error {
		contratos = append(contratos, c)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamContratosDataset: %v", err)
	}
	if len(conManifests) != 1 || conManifests[0].SHA256 == "" {
		t.Fatalf("unexpected conManifests: %+v", conManifests)
	}
	if len(contratos) != 1 {
		t.Fatalf("got %d contratos, want 1", len(contratos))
	}
	c := contratos[0]
	if c.UF != "SC" || c.NumeroContrato != "042/2024" || c.Exercicio != 2024 || c.ContratadoNome != "Construtora Sul SA" {
		t.Fatalf("unexpected contrato fields: %+v", c)
	}
	if c.ValorInicialCents != 24050050 || c.ValorAtualizadoCents != 26000000 {
		t.Fatalf("unexpected contrato values: %d / %d", c.ValorInicialCents, c.ValorAtualizadoCents)
	}
	if c.SourceRecord != "2024/contratos_estado.csv:row:2" || c.SourceURL != srvURL+"/files/contratos-2024.zip" {
		t.Fatalf("unexpected contrato provenance: %+v", c)
	}
}
