package queridodiario_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	queridodiario "github.com/respublica-br/garimpo-publico/internal/fontes/querido-diario"
)

func newTestColetaClient(t *testing.T, extra ...coleta.Option) *coleta.Client {
	t.Helper()
	opts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
		coleta.WithBaseDelay(0),
	}
	opts = append(opts, extra...)
	hc, err := coleta.NewClient(opts...)
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestNewClientDefaultsAndOptions(t *testing.T) {
	hc := newTestColetaClient(t)

	c := queridodiario.NewClient(hc)
	if got := c.BaseURL(); got != queridodiario.DefaultBaseURL {
		t.Fatalf("BaseURL() = %q, want %q", got, queridodiario.DefaultBaseURL)
	}

	custom := queridodiario.NewClient(
		hc,
		queridodiario.WithBaseURL("  http://localhost:8080/  "),
		queridodiario.WithPageSize(25),
		queridodiario.WithFetchOptions(coleta.FetchOptions{
			License:   "MIT / LAI",
			Frequency: "daily",
			Headers:   map[string]string{"X-Test": "1"},
		}),
	)
	if got := custom.BaseURL(); got != "http://localhost:8080" {
		t.Fatalf("BaseURL() = %q, want %q", got, "http://localhost:8080")
	}
}

func TestNilClientReturnsErrInvalidConfig(t *testing.T) {
	ctx := context.Background()
	c := queridodiario.NewClient(nil)

	checks := []struct {
		name string
		err  error
	}{
		{"Gazettes", func() error { _, err := c.Gazettes(ctx, queridodiario.GazettesQuery{}); return err }()},
		{"GazettesPage", func() error { _, err := c.GazettesPage(ctx, queridodiario.GazettesQuery{}); return err }()},
		{"Cities", func() error { _, err := c.Cities(ctx); return err }()},
		{"City", func() error { _, err := c.City(ctx, "3550308"); return err }()},
		{"Themes", func() error { _, err := c.Themes(ctx); return err }()},
		{"ThemedExcerpts", func() error { _, err := c.ThemedExcerpts(ctx, queridodiario.ThemedExcerptsQuery{}); return err }()},
		{"ThemedExcerptsPage", func() error { _, err := c.ThemedExcerptsPage(ctx, queridodiario.ThemedExcerptsQuery{}); return err }()},
		{"CompanyEntities", func() error { _, err := c.CompanyEntities(ctx, queridodiario.CompanyEntitiesQuery{}); return err }()},
		{"Company", func() error { _, err := c.Company(ctx, "12345678000195"); return err }()},
		{"DownloadGazetteText", func() error {
			_, err := c.DownloadGazetteText(ctx, queridodiario.Gazette{TxtURL: "https://example.com/a.txt"})
			return err
		}()},
		{"DownloadGazetteFile", func() error {
			_, err := c.DownloadGazetteFile(ctx, queridodiario.Gazette{URL: "https://example.com/a.pdf"})
			return err
		}()},
	}

	for _, tc := range checks {
		if !errors.Is(tc.err, queridodiario.ErrInvalidConfig) {
			t.Errorf("%s: got %v, want ErrInvalidConfig", tc.name, tc.err)
		}
	}

	for _, err := range c.IterGazettes(ctx, queridodiario.GazettesQuery{}) {
		if !errors.Is(err, queridodiario.ErrInvalidConfig) {
			t.Errorf("IterGazettes: got %v, want ErrInvalidConfig", err)
		}
	}
	for _, err := range c.IterThemedExcerpts(ctx, queridodiario.ThemedExcerptsQuery{}) {
		if !errors.Is(err, queridodiario.ErrInvalidConfig) {
			t.Errorf("IterThemedExcerpts: got %v, want ErrInvalidConfig", err)
		}
	}
}

func TestInvalidParamsValidation(t *testing.T) {
	ctx := context.Background()
	c := queridodiario.NewClient(newTestColetaClient(t), queridodiario.WithBaseURL("http://127.0.0.1:0"))

	cases := []struct {
		name string
		fn   func() error
	}{
		{"empty territory_id", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{TerritoryIDs: []string{"  "}})
			return err
		}},
		{"non-digit territory_id", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{TerritoryIDs: []string{"../etc"}})
			return err
		}},
		{"invalid published_since", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{PublishedSince: "10/05/2024"})
			return err
		}},
		{"invalid published_until", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{PublishedUntil: "2024-13-01"})
			return err
		}},
		{"inverted published range", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{
				PublishedSince: "2024-06-01",
				PublishedUntil: "2024-05-01",
			})
			return err
		}},
		{"invalid scraped_since", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{ScrapedSince: "not-a-date"})
			return err
		}},
		{"inverted scraped range", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{
				ScrapedSince: "2024-06-02T12:00:00Z",
				ScrapedUntil: "2024-06-01T12:00:00Z",
			})
			return err
		}},
		{"negative offset", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{Offset: -1})
			return err
		}},
		{"negative size", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{Size: -5})
			return err
		}},
		{"negative max_pages", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{MaxPages: -1})
			return err
		}},
		{"negative excerpt_size", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{ExcerptSize: -1})
			return err
		}},
		{"negative number_of_excerpts", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{NumberOfExcerpts: -1})
			return err
		}},
		{"invalid sort_by", func() error {
			_, err := c.Gazettes(ctx, queridodiario.GazettesQuery{SortBy: "random"})
			return err
		}},
		{"City invalid territory_id", func() error {
			_, err := c.City(ctx, "SP")
			return err
		}},
		{"Cities too many queries", func() error {
			_, err := c.Cities(ctx, queridodiario.CitiesQuery{}, queridodiario.CitiesQuery{})
			return err
		}},
		{"Company invalid CNPJ", func() error {
			_, err := c.Company(ctx, "12345")
			return err
		}},
		{"CompanyEntities invalid CNPJ", func() error {
			_, err := c.CompanyEntities(ctx, queridodiario.CompanyEntitiesQuery{CNPJ: "invalid"})
			return err
		}},
		{"DownloadGazetteText missing URL", func() error {
			_, err := c.DownloadGazetteText(ctx, queridodiario.Gazette{})
			return err
		}},
		{"DownloadGazetteFile invalid URL", func() error {
			_, err := c.DownloadGazetteFile(ctx, queridodiario.Gazette{URL: "ftp://example.com/a.pdf"})
			return err
		}},
	}

	for _, tc := range cases {
		err := tc.fn()
		if !errors.Is(err, queridodiario.ErrInvalidParams) {
			t.Errorf("%s: got %v, want ErrInvalidParams", tc.name, err)
		}
	}
}

func TestFetchOptionsPropagationAndHTMLRejection(t *testing.T) {
	var seenHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHeader = r.Header.Get("X-Respublica")
		switch r.URL.Path {
		case "/themes":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"themes":["Educação"]}`))
		case "/cities":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>WAF block</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	hc := newTestColetaClient(t, coleta.WithClock(func() time.Time { return now }))
	c := queridodiario.NewClient(
		hc,
		queridodiario.WithBaseURL(srv.URL),
		queridodiario.WithFetchOptions(coleta.FetchOptions{
			License:   "CC-BY-4.0",
			Frequency: "daily",
			Headers:   map[string]string{"X-Respublica": "ok"},
		}),
	)

	res, err := c.Themes(context.Background())
	if err != nil {
		t.Fatalf("Themes: %v", err)
	}
	if seenHeader != "ok" {
		t.Errorf("X-Respublica header = %q, want %q", seenHeader, "ok")
	}
	if res.Manifest.License != "CC-BY-4.0" || res.Manifest.Frequency != "daily" {
		t.Errorf("unexpected manifest metadata: %+v", res.Manifest)
	}

	_, err = c.Cities(context.Background())
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("Cities HTML-with-200 error = %v, want ErrUnexpectedHTML", err)
	}
}
