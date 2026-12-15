package lexml_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/lexml"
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

const sampleSRUXML = `<?xml version="1.0" encoding="UTF-8"?>
<srw:searchRetrieveResponse xmlns:srw="http://www.loc.gov/zing/srw/">
  <srw:version>1.1</srw:version>
  <srw:numberOfRecords>2</srw:numberOfRecords>
  <srw:records>
    <srw:record>
      <srw:recordSchema>info:srw/schema/1/dc-v1.1</srw:recordSchema>
      <srw:recordPacking>xml</srw:recordPacking>
      <srw:recordData>
        <srw_dc:dc xmlns:srw_dc="info:srw/schema/1/dc-v1.1" xmlns:dc="http://purl.org/dc/elements/1.1/">
          <dc:title>Lei nº 14.133, de 1º de abril de 2021</dc:title>
          <dc:date>2021-04-01</dc:date>
          <dc:type>Legislação</dc:type>
          <dc:type>Lei</dc:type>
          <dc:description>Lei de Licitações e Contratos Administrativos.</dc:description>
          <dc:identifier>14133</dc:identifier>
          <dc:identifier>urn:lex:br:federal:lei:2021-04-01;14133</dc:identifier>
          <dc:subject>Licitação</dc:subject>
          <dc:subject>Contrato administrativo</dc:subject>
          <dc:creator>Brasil</dc:creator>
          <dc:publisher>Presidência da República</dc:publisher>
          <dc:language>pt-BR</dc:language>
          <urn>urn:lex:br:federal:lei:2021-04-01;14133</urn>
          <tipoDocumento>Lei</tipoDocumento>
          <localidade>Brasil</localidade>
          <autoridade>Federal</autoridade>
        </srw_dc:dc>
      </srw:recordData>
      <srw:recordPosition>1</srw:recordPosition>
    </srw:record>
    <srw:record>
      <srw:recordSchema>info:srw/schema/1/dc-v1.1</srw:recordSchema>
      <srw:recordPacking>xml</srw:recordPacking>
      <srw:recordData>
        <srw_dc:dc xmlns:srw_dc="info:srw/schema/1/dc-v1.1" xmlns:dc="http://purl.org/dc/elements/1.1/">
          <dc:title>Lei nº 8.666, de 21 de junho de 1993</dc:title>
          <dc:date>1993-06-21</dc:date>
          <dc:identifier>urn:lex:br:federal:lei:1993-06-21;8666</dc:identifier>
          <tipoDocumento>Lei</tipoDocumento>
        </srw_dc:dc>
      </srw:recordData>
      <srw:recordPosition>2</srw:recordPosition>
    </srw:record>
  </srw:records>
  <srw:nextRecordPosition>3</srw:nextRecordPosition>
</srw:searchRetrieveResponse>`

func TestSearchSuccessAndCaching(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/busca/SRU" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		if got := q.Get("operation"); got != "searchRetrieve" {
			t.Errorf("operation = %q, want searchRetrieve", got)
		}
		if got := q.Get("version"); got != "1.1" {
			t.Errorf("version = %q, want 1.1", got)
		}
		if got := q.Get("query"); got != `titulo = "licitações"` {
			t.Errorf("query = %q", got)
		}
		if got := q.Get("startRecord"); got != "1" {
			t.Errorf("startRecord = %q, want 1", got)
		}
		if got := q.Get("maximumRecords"); got != "10" {
			t.Errorf("maximumRecords = %q, want 10", got)
		}
		if got := q.Get("recordSchema"); got != "info:srw/schema/1/dc-v1.1" {
			t.Errorf("recordSchema = %q", got)
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write([]byte(sampleSRUXML))
	}))
	t.Cleanup(srv.Close)

	client := lexml.NewClient(
		newTestColetaClient(t),
		lexml.WithBaseURL(srv.URL+"/busca/SRU/"),
		lexml.WithFetchOptions(coleta.FetchOptions{
			License:   "Domínio Público",
			Frequency: "diária",
		}),
	)

	if got := client.BaseURL(); got != srv.URL+"/busca/SRU" {
		t.Fatalf("BaseURL() = %q, want %q", got, srv.URL+"/busca/SRU")
	}

	params := lexml.SearchParams{
		Query:          `titulo = "licitações"`,
		StartRecord:    1,
		MaximumRecords: 10,
		RecordSchema:   "info:srw/schema/1/dc-v1.1",
		CacheDays:      7,
	}

	res, err := client.Search(ctx, params)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	if res.Version != "1.1" {
		t.Errorf("Version = %q, want 1.1", res.Version)
	}
	if res.NumberOfRecords != 2 {
		t.Errorf("NumberOfRecords = %d, want 2", res.NumberOfRecords)
	}
	if res.NextRecordPosition != 3 {
		t.Errorf("NextRecordPosition = %d, want 3", res.NextRecordPosition)
	}
	if len(res.Records) != 2 {
		t.Fatalf("len(Records) = %d, want 2", len(res.Records))
	}

	first := res.Records[0]
	if first.Position != 1 || first.Title != "Lei nº 14.133, de 1º de abril de 2021" {
		t.Errorf("first record mismatch: %+v", first)
	}
	if first.URN != "urn:lex:br:federal:lei:2021-04-01;14133" {
		t.Errorf("first.URN = %q", first.URN)
	}
	if first.Date != "2021-04-01" || first.TipoDocumento != "Lei" || first.Localidade != "Brasil" || first.Autoridade != "Federal" {
		t.Errorf("first LexML metadata mismatch: %+v", first)
	}
	if len(first.Subjects) != 2 || first.Subjects[0] != "Licitação" || first.Subjects[1] != "Contrato administrativo" {
		t.Errorf("first.Subjects = %v", first.Subjects)
	}
	if len(first.Types) != 2 || first.Type != "Legislação" {
		t.Errorf("first.Types = %v, first.Type = %q", first.Types, first.Type)
	}
	if first.Publisher != "Presidência da República" || first.Language != "pt-BR" {
		t.Errorf("first publisher/language = %q / %q", first.Publisher, first.Language)
	}

	parsed, err := first.ParseURN()
	if err != nil {
		t.Fatalf("first.ParseURN() error: %v", err)
	}
	if parsed.Number != "14133" || parsed.DocumentType != "lei" {
		t.Errorf("parsed URN = %+v", parsed)
	}

	// Second record has no <urn> tag, so URN should fall back to dc:identifier.
	second := res.Records[1]
	if second.URN != "urn:lex:br:federal:lei:1993-06-21;8666" {
		t.Errorf("second.URN fallback = %q", second.URN)
	}

	if res.Manifest.SHA256 == "" || res.Manifest.HTTPStatus != 200 {
		t.Errorf("Manifest missing provenance: %+v", res.Manifest)
	}
	if res.Manifest.License != "Domínio Público" || res.Manifest.Frequency != "diária" {
		t.Errorf("Manifest metadata = %+v", res.Manifest)
	}
	if res.SourceURL == "" || res.Manifest.URL != res.SourceURL {
		t.Errorf("SourceURL = %q, Manifest.URL = %q", res.SourceURL, res.Manifest.URL)
	}

	// Second call with CacheDays=7 must hit local coleta cache without hitting HTTP server.
	res2, err := client.Search(ctx, params)
	if err != nil {
		t.Fatalf("cached Search failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("expected 1 HTTP call due to CacheDays=7, got %d", calls.Load())
	}
	if !res2.Manifest.CacheReused {
		t.Errorf("expected res2.Manifest.CacheReused = true")
	}
}

func TestSearchVariantsAndFixtures(t *testing.T) {
	ctx := context.Background()

	t.Run("zero results without diagnostics", func(t *testing.T) {
		xmlBody := `<?xml version="1.0" encoding="UTF-8"?>
<searchRetrieveResponse xmlns="http://www.loc.gov/zing/srw/">
  <version>1.1</version>
  <numberOfRecords>0</numberOfRecords>
</searchRetrieveResponse>`
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/busca/SRU": {Body: []byte(xmlBody), ContentType: "application/xml"},
		})
		client := lexml.NewClient(newTestColetaClient(t), lexml.WithBaseURL(srv.URL+"/busca/SRU"))
		res, err := client.Search(ctx, lexml.SearchParams{Query: `titulo = "inexistente"`})
		if err != nil {
			t.Fatalf("unexpected error on empty result: %v", err)
		}
		if res.NumberOfRecords != 0 || len(res.Records) != 0 {
			t.Errorf("expected 0 records, got %+v", res)
		}
	})

	t.Run("direct recordData and inline markup and ISO-8859-1", func(t *testing.T) {
		// "Constituição" in ISO-8859-1: Constitui\xe7\xe3o
		latin1XML := append(
			[]byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?>\n<srw:searchRetrieveResponse xmlns:srw=\"http://www.loc.gov/zing/srw/\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\"><srw:version>1.1</srw:version><srw:numberOfRecords>1</srw:numberOfRecords><srw:records><srw:record><srw:recordPosition>1</srw:recordPosition><srw:recordData><dc:title><b>Constitui"),
			[]byte{0xe7, 0xe3}...,
		)
		latin1XML = append(latin1XML, []byte("o</b> Federal</dc:title><urn>urn:lex:br:federal:constituicao:1988-10-05;1988</urn></srw:recordData></srw:record></srw:records></srw:searchRetrieveResponse>")...)

		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/busca/SRU": {Body: latin1XML, ContentType: "application/xml"},
		})
		client := lexml.NewClient(newTestColetaClient(t), lexml.WithBaseURL(srv.URL+"/busca/SRU"))
		res, err := client.Search(ctx, lexml.SearchParams{Query: "constituicao"})
		if err != nil {
			t.Fatalf("Search failed on ISO-8859-1 XML: %v", err)
		}
		if len(res.Records) != 1 {
			t.Fatalf("len(Records) = %d, want 1", len(res.Records))
		}
		if res.Records[0].Title != "Constituição Federal" {
			t.Errorf("Title = %q, want %q", res.Records[0].Title, "Constituição Federal")
		}
		if res.Records[0].URN != "urn:lex:br:federal:constituicao:1988-10-05;1988" {
			t.Errorf("URN = %q", res.Records[0].URN)
		}
	})

	t.Run("SRU diagnostic returns DiagnosticError", func(t *testing.T) {
		diagXML := `<?xml version="1.0" encoding="UTF-8"?>
<srw:searchRetrieveResponse xmlns:srw="http://www.loc.gov/zing/srw/" xmlns:diag="http://www.loc.gov/zing/srw/diagnostic/">
  <srw:version>1.1</srw:version>
  <srw:numberOfRecords>0</srw:numberOfRecords>
  <srw:diagnostics>
    <diag:diagnostic>
      <diag:uri>info:srw/diagnostic/1/10</diag:uri>
      <diag:details>invalid CQL syntax</diag:details>
      <diag:message>Query syntax error</diag:message>
    </diag:diagnostic>
  </srw:diagnostics>
</srw:searchRetrieveResponse>`
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/busca/SRU": {Body: []byte(diagXML), ContentType: "application/xml"},
		})
		client := lexml.NewClient(newTestColetaClient(t), lexml.WithBaseURL(srv.URL+"/busca/SRU"))
		_, err := client.Search(ctx, lexml.SearchParams{Query: "bad ==="})
		if !errors.Is(err, lexml.ErrSRUDiagnostic) {
			t.Fatalf("expected ErrSRUDiagnostic, got %v", err)
		}
		var diagErr *lexml.DiagnosticError
		if !errors.As(err, &diagErr) || len(diagErr.Diagnostics) != 1 {
			t.Fatalf("expected *DiagnosticError with 1 diagnostic, got %v", err)
		}
		if diagErr.Manifest.SHA256 == "" {
			t.Errorf("DiagnosticError missing Manifest provenance")
		}
	})

	t.Run("rejects HTML-with-200 error page", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/busca/SRU": {
				Body:        []byte(`<html><body><h1>Manutenção</h1></body></html>`),
				ContentType: "text/html",
			},
		})
		client := lexml.NewClient(newTestColetaClient(t), lexml.WithBaseURL(srv.URL+"/busca/SRU"))
		_, err := client.Search(ctx, lexml.SearchParams{Query: "lei"})
		if !errors.Is(err, lexml.ErrUnexpectedResponse) {
			t.Fatalf("expected ErrUnexpectedResponse, got %v", err)
		}
	})

	t.Run("rejects empty or malformed XML", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/empty":     {Body: []byte("   "), ContentType: "application/xml"},
			"/malformed": {Body: []byte("<srw:searchRetrieveResponse><broken>"), ContentType: "application/xml"},
		})
		hc := newTestColetaClient(t)

		c1 := lexml.NewClient(hc, lexml.WithBaseURL(srv.URL+"/empty"))
		if _, err := c1.Search(ctx, lexml.SearchParams{Query: "lei"}); !errors.Is(err, lexml.ErrUnexpectedResponse) {
			t.Errorf("empty body: expected ErrUnexpectedResponse, got %v", err)
		}

		c2 := lexml.NewClient(hc, lexml.WithBaseURL(srv.URL+"/malformed"))
		if _, err := c2.Search(ctx, lexml.SearchParams{Query: "lei"}); !errors.Is(err, lexml.ErrUnexpectedResponse) {
			t.Errorf("malformed xml: expected ErrUnexpectedResponse, got %v", err)
		}
	})

	t.Run("propagates HTTP 404 from coleta", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/busca/SRU": {Status: http.StatusNotFound, Body: []byte("not found")},
		})
		client := lexml.NewClient(newTestColetaClient(t), lexml.WithBaseURL(srv.URL+"/busca/SRU"))
		_, err := client.Search(ctx, lexml.SearchParams{Query: "lei"})
		if !coleta.IsNotFound(err) {
			t.Fatalf("expected coleta 404 error, got %v", err)
		}
	})
}

func TestSearchValidation(t *testing.T) {
	ctx := context.Background()

	var nilClient *lexml.Client
	if _, err := nilClient.Search(ctx, lexml.SearchParams{Query: "lei"}); err == nil {
		t.Fatal("expected error for nil *lexml.Client")
	}

	withoutHTTP := lexml.NewClient(nil)
	if _, err := withoutHTTP.Search(ctx, lexml.SearchParams{Query: "lei"}); err == nil {
		t.Fatal("expected error for nil *coleta.Client")
	}

	client := lexml.NewClient(newTestColetaClient(t))
	if _, err := client.Search(ctx, lexml.SearchParams{Query: "   "}); !errors.Is(err, lexml.ErrInvalidParams) {
		t.Errorf("empty query: expected ErrInvalidParams, got %v", err)
	}
	if _, err := client.Search(ctx, lexml.SearchParams{Query: "lei", StartRecord: -1}); !errors.Is(err, lexml.ErrInvalidParams) {
		t.Errorf("negative startRecord: expected ErrInvalidParams, got %v", err)
	}
	if _, err := client.Search(ctx, lexml.SearchParams{Query: "lei", MaximumRecords: -5}); !errors.Is(err, lexml.ErrInvalidParams) {
		t.Errorf("negative maximumRecords: expected ErrInvalidParams, got %v", err)
	}
}
