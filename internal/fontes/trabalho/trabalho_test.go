package trabalho_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/trabalho"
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

func assertManifestOK(t *testing.T, m coleta.Manifest) {
	t.Helper()
	if m.URL == "" {
		t.Fatal("manifest URL is empty")
	}
	if m.HTTPStatus != http.StatusOK {
		t.Fatalf("manifest HTTPStatus = %d, want 200", m.HTTPStatus)
	}
	if m.SHA256 == "" {
		t.Fatal("manifest SHA256 is empty")
	}
	if m.FetchedAt == "" {
		t.Fatal("manifest FetchedAt is empty")
	}
}

func TestListaSujaAndCEACStreamingAndFilters(t *testing.T) {
	listaSujaCSV := "\xef\xbb\xbf# Snapshot: 2024-10-05\n" +
		"ID;Ano;UF;Município;Empregador;CNPJ/CPF;Estabelecimento;CNAE;Trabalhadores envolvidos;Decisão administrativa de procedência;Inclusão no Cadastro de Empregadores\n" +
		"1;2024;PA;São Félix do Xingu;AGROPECUARIA XINGU LTDA;12.345.678/0001-90;Fazenda Esperança;0151-2/01;42;10/06/2024;05/10/2024\n" +
		"2;2023;MG;Paracatu;JOÃO DA SILVA;***.111.222-**;Carvoaria São José;0210-1/08;15;12/08/2023;05/10/2023\n" +
		";;;;Total;;;;57;;\n"

	// Latin-1 encoded CEAC CSV with comma delimiter and preamble date banner.
	ceacCSV := []byte("Cadastro de Empregadores em Ajustamento de Conduta - Atualizado em 10/10/2024\n" +
		"ID,Ano,UF,Munic\xedpio,Empregador,CNPJ/CPF,Estabelecimento,CNAE,Trabalhadores envolvidos\n" +
		"10,2024,MT,Sorriso,FAZENDA S\xc3O PEDRO S/A,98.765.432/0001-10,Fazenda S\xe3o Pedro,0115-6/00,18\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cadastro_de_empregadores.csv": {
			Body:        []byte(listaSujaCSV),
			ContentType: "text/csv; charset=utf-8",
			ETag:        `"lista-suja-2024-10"`,
		},
		"/ceac.csv": {
			Body:        ceacCSV,
			ContentType: "text/csv; charset=windows-1252",
		},
	})

	client := trabalho.NewClient(newTestColetaClient(t), trabalho.WithBaseURL(srv.URL))
	ctx := context.Background()

	var principal []trabalho.EmpregadorListaSuja
	m1, err := client.StreamListaSuja(ctx, func(e trabalho.EmpregadorListaSuja) error {
		principal = append(principal, e)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamListaSuja: %v", err)
	}
	assertManifestOK(t, m1)
	if len(principal) != 2 {
		t.Fatalf("got %d principal records, want 2 (footer must be skipped)", len(principal))
	}

	first := principal[0]
	if first.Cadastro != trabalho.CadastroPrincipal {
		t.Fatalf("Cadastro = %q, want %q", first.Cadastro, trabalho.CadastroPrincipal)
	}
	if first.SnapshotAt != "2024-10-05" {
		t.Fatalf("SnapshotAt = %q, want 2024-10-05", first.SnapshotAt)
	}
	if first.CNPJCPF != "12.345.678/0001-90" || first.UF != "PA" || first.Municipio != "São Félix do Xingu" {
		t.Fatalf("unexpected identity/location: %+v", first)
	}
	if first.Empregador != "AGROPECUARIA XINGU LTDA" || first.TrabalhadoresEnvolvidos != 42 {
		t.Fatalf("unexpected employer/workers: %+v", first)
	}
	if first.SourceURL == "" || first.SourceRecord == "" {
		t.Fatalf("missing provenance on record: %+v", first)
	}

	// Filtered query matching normalized CNPJ digits and accent-insensitive municipality.
	filtered, m2, err := client.ListaSuja(ctx, trabalho.ListaSujaParams{
		CPFCNPJ:          "12345678000190",
		UF:               "pa",
		Municipio:        "sao felix",
		MinTrabalhadores: 20,
	})
	if err != nil {
		t.Fatalf("ListaSuja filtered: %v", err)
	}
	assertManifestOK(t, m2)
	if len(filtered) != 1 || filtered[0].ID != "1" {
		t.Fatalf("unexpected filtered ListaSuja: %+v", filtered)
	}

	// CEAC remains strictly separated from CadastroPrincipal.
	ceacRows, m3, err := client.CEAC(ctx, trabalho.ListaSujaParams{UF: "MT"})
	if err != nil {
		t.Fatalf("CEAC: %v", err)
	}
	assertManifestOK(t, m3)
	if len(ceacRows) != 1 {
		t.Fatalf("got %d CEAC rows, want 1", len(ceacRows))
	}
	if ceacRows[0].Cadastro != trabalho.CadastroCEAC {
		t.Fatalf("CEAC Cadastro = %q, want %q", ceacRows[0].Cadastro, trabalho.CadastroCEAC)
	}
	if ceacRows[0].SnapshotAt != "2024-10-10" {
		t.Fatalf("CEAC SnapshotAt = %q, want 2024-10-10", ceacRows[0].SnapshotAt)
	}
	if ceacRows[0].Municipio != "Sorriso" || ceacRows[0].TrabalhadoresEnvolvidos != 18 {
		t.Fatalf("unexpected CEAC row: %+v", ceacRows[0])
	}
	if !strings.Contains(ceacRows[0].Empregador, "SÃO PEDRO") {
		t.Fatalf("expected Latin-1 decoded Empregador, got %q", ceacRows[0].Empregador)
	}
}

func TestNovoCAGEDStreamingZIPAndFilters(t *testing.T) {
	monthlyCSV := "\xef\xbb\xbfcompetência;uf;código_município_ibge;município;cnae_2_subclasse;admissões;desligamentos\n" +
		"202401;35;3550308;São Paulo;4711-3/02;1250;1100\n" +
		"202401;;1501402;Belém;0151-2/01;80;95\n"

	annualSP := []byte("competencia;codigo_municipio;nome_municipio;cnae;admissoes;desligamentos;saldo\n" +
		"202312;3509502;Campinas;6201-5/01;300;250;50\n")
	annualRJ := []byte("competencia;codigo_municipio;nome_municipio;cnae;admissoes;desligamentos;saldo\n" +
		"202312;3304557;Rio de Janeiro;4711-3/02;500;520;-20\n")

	annualZIP := makeZIPBytes(t, map[string][]byte{
		"LEIA_ME.txt":  []byte("Documentação Novo CAGED"),
		"caged_rj.csv": annualRJ,
		"caged_sp.csv": annualSP,
	})

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/novo-caged-2024-01.csv": {Body: []byte(monthlyCSV), ContentType: "text/csv"},
		"/novo-caged-2023.csv":    {Body: annualZIP, ContentType: "application/zip"},
	})

	client := trabalho.NewClient(newTestColetaClient(t), trabalho.WithBaseURL(srv.URL))
	ctx := context.Background()

	var monthly []trabalho.SerieNovoCAGED
	m1, err := client.StreamNovoCAGED(ctx, 2024, 1, func(s trabalho.SerieNovoCAGED) error {
		monthly = append(monthly, s)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamNovoCAGED monthly: %v", err)
	}
	assertManifestOK(t, m1)
	if len(monthly) != 2 {
		t.Fatalf("got %d monthly records, want 2", len(monthly))
	}

	sp := monthly[0]
	if sp.Competencia != "2024-01" || sp.Ano != 2024 || sp.Mes != 1 {
		t.Fatalf("unexpected competence: %+v", sp)
	}
	if sp.UF != "SP" || sp.MunicipioIBGE != "3550308" || sp.Municipio != "São Paulo" {
		t.Fatalf("unexpected geo: %+v", sp)
	}
	if sp.Admissoes != 1250 || sp.Desligamentos != 1100 || sp.Saldo != 150 {
		t.Fatalf("unexpected counts/saldo: %+v", sp)
	}

	pa := monthly[1]
	if pa.UF != "PA" || pa.Saldo != -15 {
		t.Fatalf("expected inferred UF=PA and negative Saldo=-15, got %+v", pa)
	}

	// Annual ZIP with CNAE normalization filter ("4711302" matches "4711-3/02").
	filtered, m2, err := client.NovoCAGED(ctx, trabalho.NovoCAGEDParams{
		Ano:  2023,
		CNAE: "4711302",
	})
	if err != nil {
		t.Fatalf("NovoCAGED annual filtered: %v", err)
	}
	assertManifestOK(t, m2)
	if len(filtered) != 1 || filtered[0].MunicipioIBGE != "3304557" || filtered[0].Saldo != -20 {
		t.Fatalf("unexpected filtered annual records: %+v", filtered)
	}
}

func TestJSONStreamingAndDirectReaders(t *testing.T) {
	listaJSON := `{
		"snapshotAt": "2024-11-01",
		"registros": [
			{
				"uf": "ba",
				"municipio": "Barreiras",
				"empregador": "FAZENDA MODELO LTDA",
				"cnpjCpf": "11.222.333/0001-44",
				"trabalhadoresEnvolvidos": 27
			}
		]
	}`

	var lista []trabalho.EmpregadorListaSuja
	if err := trabalho.ParseListaSuja(strings.NewReader(listaJSON), func(e trabalho.EmpregadorListaSuja) error {
		lista = append(lista, e)
		return nil
	}); err != nil {
		t.Fatalf("ParseListaSuja JSON: %v", err)
	}
	if len(lista) != 1 {
		t.Fatalf("got %d lista records, want 1", len(lista))
	}
	if lista[0].SnapshotAt != "2024-11-01" || lista[0].UF != "BA" || lista[0].Cadastro != trabalho.CadastroPrincipal {
		t.Fatalf("unexpected lista JSON item: %+v", lista[0])
	}

	cagedJSON := `[
		{
			"competencia": "02/2024",
			"municipioIbge": "4106902",
			"municipio": "Curitiba",
			"cnae": "6201501",
			"admissoes": 410,
			"desligamentos": 380
		}
	]`

	var caged []trabalho.SerieNovoCAGED
	if err := trabalho.ParseNovoCAGED(strings.NewReader(cagedJSON), func(s trabalho.SerieNovoCAGED) error {
		caged = append(caged, s)
		return nil
	}); err != nil {
		t.Fatalf("ParseNovoCAGED JSON: %v", err)
	}
	if len(caged) != 1 {
		t.Fatalf("got %d caged records, want 1", len(caged))
	}
	if caged[0].Competencia != "2024-02" || caged[0].Ano != 2024 || caged[0].Mes != 2 || caged[0].UF != "PR" || caged[0].Saldo != 30 {
		t.Fatalf("unexpected caged JSON item: %+v", caged[0])
	}
}

func TestWithSeparateBaseURLsAndConditionalCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ls/cadastro_de_empregadores.csv":
			hits.Add(1)
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte("UF;Município;Empregador;CNPJ/CPF;Trabalhadores envolvidos\nGO;Rio Verde;EMPRESA TESTE;00.000.000/0001-00;9\n"))
		case "/caged/novo-caged-2024-05.csv":
			w.Header().Set("Content-Type", "text/csv")
			_, _ = w.Write([]byte("competencia,municipio_ibge,cnae,admissoes,desligamentos\n2024-05,5218805,0111302,12,8\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := trabalho.NewClient(
		newTestColetaClient(t),
		trabalho.WithListaSujaBaseURL(srv.URL+"/ls"),
		trabalho.WithCAGEDBaseURL(srv.URL+"/caged"),
	)
	ctx := context.Background()

	rows1, m1, err := client.ListaSuja(ctx, trabalho.ListaSujaParams{})
	if err != nil {
		t.Fatalf("first ListaSuja: %v", err)
	}
	assertManifestOK(t, m1)
	if len(rows1) != 1 || rows1[0].TrabalhadoresEnvolvidos != 9 {
		t.Fatalf("unexpected first rows: %+v", rows1)
	}

	// Second call revalidates with If-None-Match and uses cached payload on 304.
	rows2, m2, err := client.ListaSuja(ctx, trabalho.ListaSujaParams{})
	if err != nil {
		t.Fatalf("second ListaSuja: %v", err)
	}
	if len(rows2) != 1 || m2.ETag != `"v1"` {
		t.Fatalf("unexpected second rows/manifest: rows=%+v manifest=%+v", rows2, m2)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 conditional HTTP hits, got %d", hits.Load())
	}

	cagedRows, m3, err := client.NovoCAGED(ctx, trabalho.NovoCAGEDParams{Ano: 2024, Mes: 5})
	if err != nil {
		t.Fatalf("NovoCAGED: %v", err)
	}
	assertManifestOK(t, m3)
	if len(cagedRows) != 1 || cagedRows[0].UF != "GO" || cagedRows[0].Saldo != 4 {
		t.Fatalf("unexpected cagedRows: %+v", cagedRows)
	}
}

func TestErrorHandlingAndValidation(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/html/cadastro_de_empregadores.csv": {
			Body:        []byte("<!doctype html><html><body>Manutenção</body></html>"),
			ContentType: "text/html",
		},
		"/pdf/cadastro_de_empregadores.csv": {
			Body:        []byte("%PDF-1.7\n..."),
			ContentType: "application/pdf",
		},
	})

	hc := newTestColetaClient(t)
	ctx := context.Background()

	// Nil coleta.Client
	nilClient := trabalho.NewClient(nil)
	if _, err := nilClient.StreamListaSuja(ctx, func(trabalho.EmpregadorListaSuja) error { return nil }); !errors.Is(err, trabalho.ErrNilClient) {
		t.Fatalf("expected ErrNilClient, got %v", err)
	}

	// Nil callback
	c404 := trabalho.NewClient(hc, trabalho.WithBaseURL(srv.URL))
	if _, err := c404.StreamListaSuja(ctx, nil); !errors.Is(err, trabalho.ErrNilCallback) {
		t.Fatalf("expected ErrNilCallback, got %v", err)
	}

	// 404 -> ErrDatasetUnavailable
	if _, err := c404.StreamListaSuja(ctx, func(trabalho.EmpregadorListaSuja) error { return nil }); !errors.Is(err, trabalho.ErrDatasetUnavailable) {
		t.Fatalf("expected ErrDatasetUnavailable, got %v", err)
	}
	if _, err := c404.StreamNovoCAGED(ctx, 2024, 3, func(trabalho.SerieNovoCAGED) error { return nil }); !errors.Is(err, trabalho.ErrDatasetUnavailable) {
		t.Fatalf("expected ErrDatasetUnavailable for CAGED, got %v", err)
	}

	// Invalid period
	if _, err := c404.StreamNovoCAGED(ctx, 2024, 13, func(trabalho.SerieNovoCAGED) error { return nil }); !errors.Is(err, trabalho.ErrInvalidPeriod) {
		t.Fatalf("expected ErrInvalidPeriod for month 13, got %v", err)
	}
	if _, _, err := c404.NovoCAGED(ctx, trabalho.NovoCAGEDParams{Ano: 0}); !errors.Is(err, trabalho.ErrInvalidPeriod) {
		t.Fatalf("expected ErrInvalidPeriod for year 0, got %v", err)
	}

	// HTML -> ErrUnexpectedHTML
	cHTML := trabalho.NewClient(hc, trabalho.WithBaseURL(srv.URL+"/html"))
	if _, err := cHTML.StreamListaSuja(ctx, func(trabalho.EmpregadorListaSuja) error { return nil }); !errors.Is(err, trabalho.ErrUnexpectedHTML) {
		t.Fatalf("expected ErrUnexpectedHTML, got %v", err)
	}

	// Raw PDF -> ErrUnsupportedFormat
	cPDF := trabalho.NewClient(hc, trabalho.WithBaseURL(srv.URL+"/pdf"))
	if _, err := cPDF.StreamListaSuja(ctx, func(trabalho.EmpregadorListaSuja) error { return nil }); !errors.Is(err, trabalho.ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat for raw PDF, got %v", err)
	}

	// Callback error propagation stops streaming early
	stopErr := errors.New("stop early")
	csvData := "UF;Município;Empregador;CNPJ/CPF;Trabalhadores envolvidos\nPA;Belém;A;1;5\nPA;Ananindeua;B;2;6\n"
	count := 0
	err := trabalho.ParseListaSuja(strings.NewReader(csvData), func(trabalho.EmpregadorListaSuja) error {
		count++
		return stopErr
	})
	if !errors.Is(err, stopErr) || count != 1 {
		t.Fatalf("expected early stopErr after 1 record, got err=%v count=%d", err, count)
	}
}
