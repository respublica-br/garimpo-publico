package queridodiario_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	queridodiario "github.com/respublica-br/garimpo-publico/internal/fontes/querido-diario"
)

func TestGazettesFiltersAndAutoPagination(t *testing.T) {
	var seenQueries []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gazettes" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		seenQueries = append(seenQueries, q)

		w.Header().Set("Content-Type", "application/json")
		offset := q.Get("offset")
		switch offset {
		case "0":
			_, _ = w.Write([]byte(`{
				"total_gazettes": 5,
				"gazettes": [
					{
						"territory_id": "3550308",
						"territory_name": "São Paulo",
						"state_code": "SP",
						"date": "2024-05-10",
						"scraped_at": "2024-05-10T21:15:00",
						"url": "https://cdn.example.org/sp-1.pdf",
						"txt_url": "https://cdn.example.org/sp-1.txt",
						"excerpts": ["Contrato <b>licitação</b> 01/2024"],
						"edition": "101",
						"is_extra_edition": false,
						"power": "executive",
						"file_checksum": "abc123"
					},
					{
						"territory_id": "3304557",
						"territory_name": "Rio de Janeiro",
						"state_code": "RJ",
						"date": "2024-05-11",
						"url": "https://cdn.example.org/rj-2.pdf",
						"file_raw_txt": "https://cdn.example.org/rj-2.txt",
						"excerpts": ["Dispensa <b>licitação</b> 02/2024"],
						"is_extra_edition": true
					}
				]
			}`))
		case "2":
			_, _ = w.Write([]byte(`{
				"total_gazettes": 5,
				"gazettes": [
					{"territory_id": "3550308", "territory_name": "São Paulo", "state_code": "SP", "date": "2024-05-12", "url": "https://cdn.example.org/sp-3.pdf"},
					{"territory_id": "3550308", "territory_name": "São Paulo", "state_code": "SP", "date": "2024-05-13", "url": "https://cdn.example.org/sp-4.pdf"}
				]
			}`))
		case "4":
			_, _ = w.Write([]byte(`{
				"total_gazettes": 5,
				"gazettes": [
					{"territory_id": "3550308", "territory_name": "São Paulo", "state_code": "SP", "date": "2024-05-14", "url": "https://cdn.example.org/sp-5.pdf"}
				]
			}`))
		default:
			t.Fatalf("unexpected offset %q", offset)
		}
	}))
	defer srv.Close()

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL))

	res, err := c.Gazettes(context.Background(), queridodiario.GazettesQuery{
		TerritoryIDs:     []string{"3550308", "3304557"},
		PublishedSince:   "2024-05-01",
		PublishedUntil:   "2024-05-31",
		ScrapedSince:     "2024-05-01T00:00:00Z",
		ScrapedUntil:     "2024-06-01T00:00:00Z",
		QueryString:      "licitação",
		ExcerptSize:      300,
		NumberOfExcerpts: 2,
		PreTags:          []string{"<b>"},
		PostTags:         []string{"</b>"},
		SortBy:           queridodiario.SortByDescendingDate,
		Size:             2,
		CacheDays:        7,
	})
	if err != nil {
		t.Fatalf("Gazettes: %v", err)
	}

	if res.TotalGazettes != 5 {
		t.Errorf("TotalGazettes = %d, want 5", res.TotalGazettes)
	}
	if len(res.Gazettes) != 5 {
		t.Fatalf("len(Gazettes) = %d, want 5", len(res.Gazettes))
	}
	if len(res.Manifests) != 3 || len(res.SourceURLs) != 3 {
		t.Errorf("Manifests=%d SourceURLs=%d, want 3 each", len(res.Manifests), len(res.SourceURLs))
	}

	// Verify query parameters sent on first page.
	first := seenQueries[0]
	if !slices.Equal(first["territory_ids"], []string{"3550308", "3304557"}) {
		t.Errorf("territory_ids = %v", first["territory_ids"])
	}
	if first.Get("published_since") != "2024-05-01" || first.Get("published_until") != "2024-05-31" {
		t.Errorf("published range = %q..%q", first.Get("published_since"), first.Get("published_until"))
	}
	if first.Get("querystring") != "licitação" || first.Get("excerpt_size") != "300" || first.Get("number_of_excerpts") != "2" {
		t.Errorf("search params = %v", first)
	}
	if first.Get("sort_by") != "descending_date" || first.Get("size") != "2" {
		t.Errorf("sort/size params = %v", first)
	}

	// Verify TextURL helper handles both txt_url and file_raw_txt.
	if got := res.Gazettes[0].TextURL(); got != "https://cdn.example.org/sp-1.txt" {
		t.Errorf("Gazettes[0].TextURL() = %q", got)
	}
	if got := res.Gazettes[1].TextURL(); got != "https://cdn.example.org/rj-2.txt" {
		t.Errorf("Gazettes[1].TextURL() = %q", got)
	}
	if res.Gazettes[0].SourceURL != res.SourceURLs[0] {
		t.Errorf("Gazettes[0].SourceURL = %q, want %q", res.Gazettes[0].SourceURL, res.SourceURLs[0])
	}

	// Second call with CacheDays=7 reuses cache with zero extra HTTP requests.
	prevCalls := len(seenQueries)
	cached, err := c.Gazettes(context.Background(), queridodiario.GazettesQuery{
		TerritoryIDs:     []string{"3550308", "3304557"},
		PublishedSince:   "2024-05-01",
		PublishedUntil:   "2024-05-31",
		ScrapedSince:     "2024-05-01T00:00:00Z",
		ScrapedUntil:     "2024-06-01T00:00:00Z",
		QueryString:      "licitação",
		ExcerptSize:      300,
		NumberOfExcerpts: 2,
		PreTags:          []string{"<b>"},
		PostTags:         []string{"</b>"},
		SortBy:           queridodiario.SortByDescendingDate,
		Size:             2,
		CacheDays:        7,
	})
	if err != nil {
		t.Fatalf("cached Gazettes: %v", err)
	}
	if len(seenQueries) != prevCalls {
		t.Errorf("expected cached call not to hit server, got %d new requests", len(seenQueries)-prevCalls)
	}
	for i, m := range cached.Manifests {
		if !m.CacheReused {
			t.Errorf("cached Manifests[%d].CacheReused = false, want true", i)
		}
	}
}

func TestGazettesPageAndEmptyAndIterEarlyStop(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		offset := r.URL.Query().Get("offset")
		if r.URL.Query().Get("querystring") == "inexistente" {
			_, _ = w.Write([]byte(`{"total_gazettes":0,"gazettes":[]}`))
			return
		}
		switch offset {
		case "0":
			_, _ = w.Write([]byte(`{"total_gazettes":6,"gazettes":[
				{"territory_id":"3550308","date":"2024-01-01","url":"https://e.org/1.pdf"},
				{"territory_id":"3550308","date":"2024-01-02","url":"https://e.org/2.pdf"}
			]}`))
		case "2":
			_, _ = w.Write([]byte(`{"total_gazettes":6,"gazettes":[
				{"territory_id":"3550308","date":"2024-01-03","url":"https://e.org/3.pdf"},
				{"territory_id":"3550308","date":"2024-01-04","url":"https://e.org/4.pdf"}
			]}`))
		default:
			t.Fatalf("unexpected page request at offset=%s", offset)
		}
	}))
	defer srv.Close()

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL), queridodiario.WithPageSize(2))

	// Empty result
	empty, err := c.Gazettes(context.Background(), queridodiario.GazettesQuery{QueryString: "inexistente"})
	if err != nil {
		t.Fatalf("empty Gazettes: %v", err)
	}
	if empty.TotalGazettes != 0 || len(empty.Gazettes) != 0 {
		t.Errorf("expected empty result, got %+v", empty)
	}

	// Single page at offset=2
	requests = 0
	page, err := c.GazettesPage(context.Background(), queridodiario.GazettesQuery{Offset: 2, Size: 2})
	if err != nil {
		t.Fatalf("GazettesPage: %v", err)
	}
	if requests != 1 || len(page.Gazettes) != 2 || page.Gazettes[0].Date != "2024-01-03" {
		t.Errorf("unexpected GazettesPage result: requests=%d, page=%+v", requests, page)
	}

	// Iterator early break stops after page 1 (must not fetch page 2 when breaking on item 2)
	requests = 0
	var count int
	for g, iterErr := range c.IterGazettes(context.Background(), queridodiario.GazettesQuery{Offset: 0, Size: 2}) {
		if iterErr != nil {
			t.Fatalf("IterGazettes: %v", iterErr)
		}
		if g.SourceURL == "" {
			t.Errorf("expected SourceURL on iterated Gazette")
		}
		count++
		if count == 2 {
			break
		}
	}
	if requests != 1 {
		t.Errorf("expected IterGazettes early break to fetch 1 page, fetched %d", requests)
	}
}

func TestDownloadGazetteTextAndFileWithColetaTest(t *testing.T) {
	txtPayload := []byte("PREFEITURA MUNICIPAL DE SÃO PAULO\nExtrato de Contrato 001/2026\n")
	pdfPayload := []byte("%PDF-1.4\n%mock-gazette-content\n")

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/files/diario-2026.txt": {
			Body:         txtPayload,
			ContentType:  "text/plain; charset=utf-8",
			ETag:         `"txt-v1"`,
			LastModified: time.Date(2026, 5, 10, 18, 0, 0, 0, time.UTC),
		},
		"/files/diario-2026.pdf": {
			Body:         pdfPayload,
			ContentType:  "application/pdf",
			ETag:         `"pdf-v1"`,
			LastModified: time.Date(2026, 5, 10, 18, 0, 0, 0, time.UTC),
		},
	})

	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL(srv.URL))
	g := queridodiario.Gazette{
		TerritoryID: "3550308",
		Date:        "2026-05-10",
		URL:         srv.URL + "/files/diario-2026.pdf",
		TxtURL:      srv.URL + "/files/diario-2026.txt",
	}

	txtRes, err := c.DownloadGazetteText(context.Background(), g)
	if err != nil {
		t.Fatalf("DownloadGazetteText: %v", err)
	}
	if txtRes.Text != string(txtPayload) {
		t.Errorf("Text = %q, want %q", txtRes.Text, string(txtPayload))
	}
	if txtRes.Manifest.SHA256 == "" || txtRes.Manifest.ETag != `"txt-v1"` {
		t.Errorf("unexpected text manifest: %+v", txtRes.Manifest)
	}

	// Second download with ETag revalidation (304 Not Modified)
	txtRes2, err := c.DownloadGazetteText(context.Background(), g)
	if err != nil {
		t.Fatalf("DownloadGazetteText revalidated: %v", err)
	}
	if txtRes2.Manifest.SHA256 != txtRes.Manifest.SHA256 {
		t.Errorf("SHA256 mismatch after 304: %q vs %q", txtRes2.Manifest.SHA256, txtRes.Manifest.SHA256)
	}

	// Original file download (PDF)
	fileRes, err := c.DownloadGazetteFile(context.Background(), g, coleta.FetchOptions{CacheDays: 30})
	if err != nil {
		t.Fatalf("DownloadGazetteFile: %v", err)
	}
	if !bytes.Equal(fileRes.Body, pdfPayload) {
		t.Errorf("PDF body mismatch: got %q", fileRes.Body)
	}
	if fileRes.Manifest.ContentLength != int64(len(pdfPayload)) {
		t.Errorf("ContentLength = %d, want %d", fileRes.Manifest.ContentLength, len(pdfPayload))
	}

	// Ensure JSON marshal of Gazette omits SourceURL
	encoded, err := json.Marshal(g)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if bytes.Contains(encoded, []byte("SourceURL")) {
		t.Errorf("SourceURL should not be serialized: %s", encoded)
	}
}
