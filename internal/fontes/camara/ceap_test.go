package camara_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/camara"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func buildCEAPZip(t *testing.T, filename string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(filename)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestStreamCEAPAndFetchCEAP(t *testing.T) {
	csvBody := "\xef\xbb\xbf" + strings.Join([]string{
		"ideCadastro;nuDeputadoId;numAno;numMes;vlrLiquido;vlrDocumento;vlrGlosa;vlrRestituicao;datPagamentoRestituicao;ideDocumento;txtDescricao;numSubCota;sgPartido;sgUF;txtFornecedor;txtCNPJCPF;datEmissao;txtNumero;indTipoDocumento;urlDocumento;numParcela;numLote;numRessarcimento",
		// Row 2: attributed, sub-cent fraction in vlrDocumento
		"204554;3456;2023;5;100.50;100.505;0.00;;;998877;PASSAGEM AÉREA;999;PL;MT;CIA AÉREA;12345678000199;2023-05-10T00:00:00;123;0;http://www.camara.leg.br/doc/1;0;10;0",
		// Row 3: duplicate ideDocumento and identical content -> must produce unique IDs (:1 and :2)
		"204554;3456;2023;5;100.50;100.505;0.00;;;998877;PASSAGEM AÉREA;999;PL;MT;CIA AÉREA;12345678000199;2023-05-10T00:00:00;123;0;http://www.camara.leg.br/doc/1;0;10;0",
		// Row 4: unattributed (leadership expense without ideCadastro)
		";1001;2023;5;250.00;250.00;0.00;;;555111;DIVULGAÇÃO;5;PT;DF;GRAFICA;99887766000100;2023-05-12;456;0;;0;11;0",
	}, "\n")

	zipBytes := buildCEAPZip(t, "Ano-2023.csv", []byte(csvBody))

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cotas/Ano-2023.csv.zip": {
			Body:        zipBytes,
			ContentType: "application/zip",
		},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithCotasBaseURL(srv.URL+"/cotas"))

	records, summary, err := client.FetchCEAP(context.Background(), 2023)
	if err != nil {
		t.Fatalf("FetchCEAP: %v", err)
	}

	if summary.TotalRows != 3 || summary.AttributedRecords != 2 || summary.AttributedCents != 20100 {
		t.Fatalf("unexpected summary totals: %+v", summary)
	}
	if summary.Unattributed.Records != 1 || summary.Unattributed.Cents != 25000 {
		t.Fatalf("unexpected unattributed summary: %+v", summary.Unattributed)
	}
	if summary.Manifest.URL != srv.URL+"/cotas/Ano-2023.csv.zip" {
		t.Fatalf("unexpected manifest URL: %+v", summary.Manifest)
	}
	if len(records) != 2 {
		t.Fatalf("got %d records, want 2", len(records))
	}

	// Deterministic unique IDs for duplicate ideDocumento / identical rows
	if records[0].ID == records[1].ID {
		t.Fatalf("expected unique IDs for duplicate rows, both got %q", records[0].ID)
	}
	if !strings.HasSuffix(records[0].ID, ":1") || !strings.HasSuffix(records[1].ID, ":2") {
		t.Fatalf("unexpected occurrence suffixes: %q, %q", records[0].ID, records[1].ID)
	}

	// Sub-cent fraction preserved as string, GrossCents is nil
	r0 := records[0]
	if r0.Cents != 10050 {
		t.Fatalf("got Cents=%d, want 10050", r0.Cents)
	}
	if r0.GrossCents != nil || r0.GrossAmountOriginal != "100.505" {
		t.Fatalf("expected nil GrossCents and preserved original string, got %v %q", r0.GrossCents, r0.GrossAmountOriginal)
	}
	if r0.DisallowedCents == nil || *r0.DisallowedCents != 0 {
		t.Fatalf("expected DisallowedCents=0, got %v", r0.DisallowedCents)
	}
	if r0.PartyReported != "PL" {
		t.Fatalf("expected PartyReported=PL, got %q", r0.PartyReported)
	}
	if r0.DocumentURL != "https://www.camara.leg.br/doc/1" {
		t.Fatalf("expected upgraded HTTPS DocumentURL, got %q", r0.DocumentURL)
	}
	if r0.SourceRecord != "2" || records[1].SourceRecord != "3" {
		t.Fatalf("unexpected SourceRecord values: %q, %q", r0.SourceRecord, records[1].SourceRecord)
	}
}

func TestCEAPContractChanged(t *testing.T) {
	csvBody := "ideCadastro;numAno;numMes;vlrLiquido\n204554;2023;5;10.00\n"
	zipBytes := buildCEAPZip(t, "Ano-2023.csv", []byte(csvBody))

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cotas/Ano-2023.csv.zip": {Body: zipBytes},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithCotasBaseURL(srv.URL+"/cotas"))
	_, err := client.StreamCEAP(context.Background(), 2023, nil)
	if !errors.Is(err, camara.ErrCEAPContract) {
		t.Fatalf("got err=%v, want ErrCEAPContract", err)
	}
}

func TestCEAPEmptyCSV(t *testing.T) {
	headerOnly := "ideCadastro;nuDeputadoId;numAno;numMes;vlrLiquido;ideDocumento;txtDescricao\n"
	zipBytes := buildCEAPZip(t, "Ano-2023.csv", []byte(headerOnly))

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cotas/Ano-2023.csv.zip": {Body: zipBytes},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithCotasBaseURL(srv.URL+"/cotas"))
	_, err := client.StreamCEAP(context.Background(), 2023, nil)
	if !errors.Is(err, camara.ErrEmptyCEAP) {
		t.Fatalf("got err=%v, want ErrEmptyCEAP", err)
	}
}

func TestCEAPInvalidCompetence(t *testing.T) {
	csvBody := "ideCadastro;nuDeputadoId;numAno;numMes;vlrLiquido;ideDocumento;txtDescricao\n" +
		"204554;3456;2022;5;10.00;1;DESC\n"
	zipBytes := buildCEAPZip(t, "Ano-2023.csv", []byte(csvBody))

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cotas/Ano-2023.csv.zip": {Body: zipBytes},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithCotasBaseURL(srv.URL+"/cotas"))
	_, err := client.StreamCEAP(context.Background(), 2023, nil)
	if !errors.Is(err, camara.ErrInvalidCompetence) {
		t.Fatalf("got err=%v, want ErrInvalidCompetence", err)
	}
}

func TestCEAPHTTPError(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/cotas/Ano-2023.csv.zip": {
			Status: http.StatusNotFound,
			Body:   []byte("not found"),
		},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithCotasBaseURL(srv.URL+"/cotas"))
	recs, summary, err := client.FetchCEAP(context.Background(), 2023)
	if err == nil {
		t.Fatal("expected HTTP error, got nil")
	}
	if len(recs) != 0 || summary != nil {
		t.Fatalf("expected nil records and summary on HTTP error, got %d %+v", len(recs), summary)
	}
}

func TestExpensePortalURLAndMoney(t *testing.T) {
	rawURL, err := camara.ExpensePortalURL("3456", "987", 2023, 5)
	if err != nil {
		t.Fatalf("ExpensePortalURL: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	q := parsed.Query()
	if q.Get("nuDeputadoId") != "3456" || q.Get("numDocumento") != "987" || q.Get("dataInicio") != "5/2023" {
		t.Fatalf("unexpected portal URL query: %s", rawURL)
	}

	if _, err := camara.ExpensePortalURL("abc", "987", 2023, 5); err == nil {
		t.Fatal("expected error for non-digit nuDeputadoId")
	}

	c, err := camara.ParseCents("-123.45")
	if err != nil || c != -12345 {
		t.Fatalf("ParseCents(-123.45) = %d, %v", c, err)
	}
	if _, err := camara.ParseCents("10.125"); err == nil {
		t.Fatal("expected error for sub-cent precision in ParseCents")
	}
	aux, err := camara.ParseAuxiliaryCents("10.125")
	if err != nil || aux != nil {
		t.Fatalf("ParseAuxiliaryCents(10.125) = %v, %v; want nil, nil", aux, err)
	}
}
