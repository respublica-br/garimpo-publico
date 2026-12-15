package tcers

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
	"github.com/respublica-br/garimpo-publico/internal/fontes/tribunais-de-contas"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	c, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithUserAgent("tribunais-de-contas-test/1.0"),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return c
}

func TestNewClientAndCoverage(t *testing.T) {
	if _, err := NewClient(nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient(nil) err = %v, want ErrInvalidConfig", err)
	}

	hc := newTestColetaClient(t)
	c, err := NewClient(hc)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.BaseURL() != DefaultBaseURL {
		t.Fatalf("BaseURL() = %q, want %q", c.BaseURL(), DefaultBaseURL)
	}
	if c.CKAN() == nil {
		t.Fatal("CKAN() returned nil")
	}

	if _, err := NewClient(hc, WithBaseURL("://invalid")); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewClient with bad URL err = %v, want ErrInvalidConfig", err)
	}

	cov := Coverage()
	if cov.Code != "TCE-RS" || !cov.Implemented || cov.Status != tces.CoveragePartial {
		t.Fatalf("unexpected Coverage(): %+v", cov)
	}
	if cov.MunicipalityCount != 497 {
		t.Fatalf("MunicipalityCount = %d, want 497", cov.MunicipalityCount)
	}
}

func TestSearchDatasetsAndPagination(t *testing.T) {
	var seenQueries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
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
							ID:   "pkg-2024-1",
							Name: "licitacoes-2024-part1",
							Resources: []ckan.Resource{
								{ID: "res-1", PackageID: "pkg-2024-1", Name: "licitacao.csv", Format: "CSV", URL: "http://example.invalid/licitacao.csv"},
							},
						},
					},
				}
			} else {
				result = ckan.PackageSearchResult{
					Count: 2,
					Results: []ckan.Package{
						{
							ID:   "pkg-2024-2",
							Name: "licitacoes-2024-part2",
							Resources: []ckan.Resource{
								{ID: "res-2", PackageID: "pkg-2024-2", Name: "licitacao_2.csv", Format: "CSV", URL: "http://example.invalid/licitacao_2.csv"},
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
					Title: "Contratos 2024",
					Resources: []ckan.Resource{
						{ID: "res-c1", Name: "contrato.csv", Format: "CSV", URL: "http://example.invalid/contrato.csv"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client, err := NewClient(hc, WithBaseURL(srv.URL), WithPageSize(1))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	res, err := client.SearchLicitacoes(ctx, 2024, coleta.FetchOptions{CacheDays: 1})
	if err != nil {
		t.Fatalf("SearchLicitacoes: %v", err)
	}
	if res.Count != 2 || len(res.Packages) != 2 {
		t.Fatalf("SearchLicitacoes got count=%d len=%d, want 2/2", res.Count, len(res.Packages))
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("Manifests len = %d, want 2", len(res.Manifests))
	}
	if len(seenQueries) != 2 || !strings.Contains(seenQueries[0], "q=licitacoes+2024") {
		t.Fatalf("unexpected package_search queries: %v", seenQueries)
	}

	var iterated []string
	for pkg, err := range client.IterDatasets(ctx, SearchParams{Kind: KindLicitacoes, Year: 2024}) {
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

	if _, err := client.SearchLicitacoes(ctx, -1); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("SearchLicitacoes(-1) err = %v, want ErrInvalidParams", err)
	}
	if _, err := client.SearchDatasets(ctx, SearchParams{Kind: "invalid"}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("SearchDatasets(invalid) err = %v, want ErrInvalidParams", err)
	}
}

func TestFindResources(t *testing.T) {
	pkg := ckan.Package{
		ID:   "pkg-1",
		Name: "licitacon-2024",
		Resources: []ckan.Resource{
			{ID: "r1", Name: "licitacao.csv", Format: "CSV", URL: "https://example.invalid/licitacao.csv"},
			{ID: "r2", Name: "licitante.csv", Format: "CSV", URL: "https://example.invalid/licitante.csv"},
			{ID: "r3", Name: "item.csv", Format: "CSV", URL: "https://example.invalid/item.csv"},
			{ID: "r4", Name: "contrato.csv", Format: "CSV", URL: "https://example.invalid/contrato.csv"},
			{ID: "r5", Name: "alteracao_contratual.csv", Format: "CSV", URL: "https://example.invalid/alteracao_contratual.csv"},
			{ID: "r6", Name: "dicionario.pdf", Format: "PDF", URL: "https://example.invalid/dicionario.pdf"},
		},
	}

	lic := FindLicitacaoResources(pkg)
	if len(lic) != 1 || lic[0].ID != "r1" {
		t.Fatalf("FindLicitacaoResources = %+v, want [r1]", lic)
	}

	con := FindContratoResources(pkg)
	if len(con) != 1 || con[0].ID != "r4" {
		t.Fatalf("FindContratoResources = %+v, want [r4]", con)
	}

	allCSV := FindCSVResources(pkg)
	if len(allCSV) != 5 {
		t.Fatalf("FindCSVResources len = %d, want 5", len(allCSV))
	}

	zipPkg := ckan.Package{
		ID:   "pkg-zip",
		Name: "licitacon-2023",
		Resources: []ckan.Resource{
			{ID: "z1", Name: "LicitaCon 2023", Format: "ZIP", URL: "https://example.invalid/licitacon-2023.zip"},
		},
	}
	if got := FindLicitacaoResources(zipPkg); len(got) != 1 || got[0].ID != "z1" {
		t.Fatalf("FindLicitacaoResources(zipPkg) = %+v, want [z1]", got)
	}
}

func TestParseLicitacoesLatin1BOMAndProvenance(t *testing.T) {
	// Latin-1 / Windows-1252 bytes: "Pregão Eletrônico" (0xe3, 0xf4) and "Serviços" (0xe7)
	header := "\xef\xbb\xbfCD_ORGAO;NM_ORGAO;CD_MUNICIPIO_IBGE;NM_MUNICIPIO;ANO_LICITACAO;NR_LICITACAO;DS_MODALIDADE;DS_OBJETO;VL_LICITACAO;VL_HOMOLOGADO;NR_DOCUMENTO_VENCEDOR;NM_VENCEDOR;OBSERVACAO_EXTRA\n"
	row1 := "431490;Prefeitura Municipal de Porto Alegre;4314902;Porto Alegre;2024;001/2024;Preg\xe3o Eletr\xf4nico;Servi\xe7os de sa\xfade;1.234.567,89;1.100.000,00;12.345.678/0001-90;Empresa Alpha Ltda;Registro OK\n"
	row2 := "430510;Prefeitura de Caxias do Sul;4305108;Caxias do Sul;2024;002/2024;Dispensa;Compra direta;R$ 500,00;;;\n"

	var buf bytes.Buffer
	buf.WriteString(header)
	buf.WriteString(row1)
	buf.WriteString(row2)

	var got []Licitacao
	err := ParseLicitacoes(
		&buf,
		func(l Licitacao) error {
			got = append(got, l)
			return nil
		},
		WithDatasetID("ds-2024"),
		WithResourceID("res-2024"),
		WithResourceName("licitacao.csv"),
		WithSourceURL("https://dados.tce.rs.gov.br/dataset/ds-2024/resource/res-2024/download/licitacao.csv"),
	)
	if err != nil {
		t.Fatalf("ParseLicitacoes: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d records, want 2", len(got))
	}

	first := got[0]
	if first.Modalidade != "Pregão Eletrônico" {
		t.Fatalf("Modalidade = %q, want %q", first.Modalidade, "Pregão Eletrônico")
	}
	if first.Objeto != "Serviços de saúde" {
		t.Fatalf("Objeto = %q, want %q", first.Objeto, "Serviços de saúde")
	}
	if !first.HasValorEstimado || first.ValorEstimadoCents != 123456789 || first.ValorEstimadoTexto != "1.234.567,89" {
		t.Fatalf("unexpected ValorEstimado: cents=%d has=%v text=%q", first.ValorEstimadoCents, first.HasValorEstimado, first.ValorEstimadoTexto)
	}
	if !first.HasValorHomologado || first.ValorHomologadoCents != 110000000 {
		t.Fatalf("unexpected ValorHomologado: cents=%d has=%v", first.ValorHomologadoCents, first.HasValorHomologado)
	}
	if first.DatasetID != "ds-2024" || first.ResourceID != "res-2024" || first.SourceRecord != "row:2" {
		t.Fatalf("unexpected provenance: %+v", first)
	}
	if first.Extras["OBSERVACAO_EXTRA"] != "Registro OK" {
		t.Fatalf("unexpected Extras: %+v", first.Extras)
	}

	second := got[1]
	if second.ValorEstimadoCents != 50000 || !second.HasValorEstimado {
		t.Fatalf("second ValorEstimado = %d (%v), want 50000 (true)", second.ValorEstimadoCents, second.HasValorEstimado)
	}
	if second.HasValorHomologado || second.ValorHomologadoCents != 0 {
		t.Fatalf("second ValorHomologado should be absent: %d (%v)", second.ValorHomologadoCents, second.HasValorHomologado)
	}
	if second.Extras != nil {
		t.Fatalf("expected nil Extras for empty extra col, got %+v", second.Extras)
	}
}

func TestParseLicitacoesErrors(t *testing.T) {
	if err := ParseLicitacoes(strings.NewReader(""), func(Licitacao) error { return nil }); !errors.Is(err, ErrEmptyCSV) {
		t.Fatalf("empty CSV err = %v, want ErrEmptyCSV", err)
	}
	if err := ParseLicitacoes(strings.NewReader("CD_ORGAO\n1\n"), nil); !errors.Is(err, ErrNilCallback) {
		t.Fatalf("nil callback err = %v, want ErrNilCallback", err)
	}

	badMoney := "CD_ORGAO,VL_LICITACAO\n1,nao-numerico\n"
	err := ParseLicitacoes(strings.NewReader(badMoney), func(Licitacao) error { return nil })
	if !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("badMoney err = %v, want ErrInvalidCSV", err)
	}

	stopErr := errors.New("stop early")
	csvData := "CD_ORGAO;VL_LICITACAO\n1;10,00\n2;20,00\n"
	count := 0
	err = ParseLicitacoes(strings.NewReader(csvData), func(Licitacao) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("callback stop err=%v count=%d, want stopErr/1", err, count)
	}
}

func TestStreamResourcesAndZIPViaFixtureServer(t *testing.T) {
	csvLicitacoes := strings.Join([]string{
		"CD_ORGAO;NM_ORGAO;ANO_LICITACAO;NR_LICITACAO;DS_OBJETO;VL_LICITACAO;VL_HOMOLOGADO",
		"100;Prefeitura de Pelotas;2024;10/2024;Pavimentação urbana;250.000,00;240.500,50",
	}, "\n")

	csvContratos := strings.Join([]string{
		"CD_ORGAO;NM_ORGAO;NR_CONTRATO;ANO_CONTRATO;NR_LICITACAO;ANO_LICITACAO;NR_DOCUMENTO_CONTRATADO;NM_CONTRATADO;DT_INICIO_VIGENCIA;DT_FINAL_VIGENCIA;VL_CONTRATO;VL_ATUALIZADO",
		"100;Prefeitura de Pelotas;42/2024;2024;10/2024;2024;98.765.432/0001-10;Construtora Sul SA;2024-03-01;2025-03-01;240.500,50;260.000,00",
	}, "\n")

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w1, err := zw.Create("2024/contrato.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w1.Write([]byte(csvContratos))
	w2, err := zw.Create("2024/item_contrato.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w2.Write([]byte("NR_CONTRATO;DS_ITEM\n42/2024;Asfalto\n"))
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
		case "licitacoes-2024":
			pkg = ckan.Package{
				ID:   "pkg-lic",
				Name: "licitacoes-2024",
				Resources: []ckan.Resource{
					{ID: "res-lic", PackageID: "pkg-lic", Name: "licitacao.csv", Format: "CSV", URL: srvURL + "/files/licitacao.csv"},
					{ID: "res-item", PackageID: "pkg-lic", Name: "item.csv", Format: "CSV", URL: srvURL + "/files/item.csv"},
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
		"/files/licitacao.csv": {
			Body:        []byte(csvLicitacoes),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"lic-v1"`,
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
	client, err := NewClient(hc, WithBaseURL(apiSrv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	ctx := context.Background()
	licPkg, err := client.PackageShow(ctx, "licitacoes-2024")
	if err != nil {
		t.Fatalf("PackageShow licitacoes-2024: %v", err)
	}

	var lics []Licitacao
	licManifests, err := client.StreamLicitacoesDataset(ctx, *licPkg, func(l Licitacao) error {
		lics = append(lics, l)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamLicitacoesDataset: %v", err)
	}
	if len(licManifests) != 1 || licManifests[0].SHA256 == "" {
		t.Fatalf("unexpected licManifests: %+v", licManifests)
	}
	if len(lics) != 1 || lics[0].ValorHomologadoCents != 24050050 || lics[0].ResourceID != "res-lic" {
		t.Fatalf("unexpected lics: %+v", lics)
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
	if c.NumeroContrato != "42/2024" || c.AnoContrato != 2024 || c.ContratadoNome != "Construtora Sul SA" {
		t.Fatalf("unexpected contrato fields: %+v", c)
	}
	if c.ValorContratoCents != 24050050 || c.ValorAtualizadoCents != 26000000 {
		t.Fatalf("unexpected contrato values: %d / %d", c.ValorContratoCents, c.ValorAtualizadoCents)
	}
	if c.SourceRecord != "2024/contrato.csv:row:2" || c.SourceURL != srvURL+"/files/contratos-2024.zip" {
		t.Fatalf("unexpected contrato provenance: %+v", c)
	}
}
