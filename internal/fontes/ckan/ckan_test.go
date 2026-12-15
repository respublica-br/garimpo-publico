package ckan_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/ckan"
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

func TestNewAndNormalizeBaseURL(t *testing.T) {
	hc := newTestColetaClient(t)

	if _, err := ckan.New(nil, "https://dados.gov.br"); !errors.Is(err, ckan.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for nil coleta client, got %v", err)
	}

	badURLs := []string{
		"",
		"   ",
		"dados.gov.br",
		"ftp://dados.gov.br",
		"https://",
		"https://dados.gov.br?foo=bar",
		"https://dados.gov.br#frag",
	}
	for _, raw := range badURLs {
		if _, err := ckan.New(hc, raw); !errors.Is(err, ckan.ErrInvalidConfig) {
			t.Errorf("New(%q) expected ErrInvalidConfig, got %v", raw, err)
		}
	}

	cases := []struct {
		in   string
		want string
	}{
		{"https://dados.ba.gov.br", "https://dados.ba.gov.br/api/3/action"},
		{"https://dados.ba.gov.br/", "https://dados.ba.gov.br/api/3/action"},
		{"https://dados.ba.gov.br/portal/", "https://dados.ba.gov.br/portal/api/3/action"},
		{"https://dados.ba.gov.br/api/3", "https://dados.ba.gov.br/api/3/action"},
		{"https://dados.ba.gov.br/api/3/", "https://dados.ba.gov.br/api/3/action"},
		{"https://dados.ba.gov.br/api/3/action", "https://dados.ba.gov.br/api/3/action"},
		{"https://dados.ba.gov.br/api/3/action/", "https://dados.ba.gov.br/api/3/action"},
		{"  http://localhost:8080/ckan/api/3/action/  ", "http://localhost:8080/ckan/api/3/action"},
	}
	for _, tc := range cases {
		client, err := ckan.New(hc, tc.in)
		if err != nil {
			t.Fatalf("New(%q) unexpected error: %v", tc.in, err)
		}
		if got := client.ActionBaseURL(); got != tc.want {
			t.Errorf("New(%q).ActionBaseURL() = %q, want %q", tc.in, got, tc.want)
		}
	}

	var zeroClient ckan.Client
	if _, err := zeroClient.PackageShow(context.Background(), "abc"); !errors.Is(err, ckan.ErrInvalidConfig) {
		t.Fatalf("zero Client expected ErrInvalidConfig, got %v", err)
	}
}

func TestAPIKeyAndOriginIsolation(t *testing.T) {
	ctx := context.Background()

	var portalAuthSeen string
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/3/action/package_list":
			portalAuthSeen = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"help":"ok","success":true,"result":["ds-1"]}`))
		case "/dataset/file.csv":
			portalAuthSeen = r.Header.Get("Authorization")
			_, _ = w.Write([]byte("id,nome\n1,A\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer portal.Close()

	var externalAuthSeen string
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		externalAuthSeen = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("col\nval\n"))
	}))
	defer external.Close()

	client, err := ckan.New(newTestColetaClient(t), portal.URL, ckan.WithAPIKey("my-secret-key"))
	if err != nil {
		t.Fatalf("ckan.New: %v", err)
	}

	names, err := client.PackageList(ctx)
	if err != nil {
		t.Fatalf("PackageList: %v", err)
	}
	if len(names) != 1 || names[0] != "ds-1" {
		t.Fatalf("unexpected PackageList: %v", names)
	}
	if portalAuthSeen != "my-secret-key" {
		t.Fatalf("expected API key on Action API, got %q", portalAuthSeen)
	}

	portalAuthSeen = ""
	if _, err := client.DownloadResource(ctx, ckan.Resource{ID: "r1", URL: portal.URL + "/dataset/file.csv"}); err != nil {
		t.Fatalf("DownloadResource same-origin: %v", err)
	}
	if portalAuthSeen != "my-secret-key" {
		t.Fatalf("expected API key on same-origin resource, got %q", portalAuthSeen)
	}

	if _, err := client.DownloadResource(ctx, ckan.Resource{ID: "r2", URL: external.URL + "/ext.csv"}); err != nil {
		t.Fatalf("DownloadResource external: %v", err)
	}
	if externalAuthSeen != "" {
		t.Fatalf("API key leaked to external origin: %q", externalAuthSeen)
	}
}

func TestAPIErrorHandling(t *testing.T) {
	ctx := context.Background()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		switch id {
		case "not-found-404":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{
				"help": "https://portal/api/3/action/help_show?name=package_show",
				"success": false,
				"error": {"__type": "Not Found Error", "message": "Not found"}
			}`))
		case "validation-200":
			_, _ = w.Write([]byte(`{
				"help": "help",
				"success": false,
				"error": {"__type": "Validation Error", "id": ["Missing value"]}
			}`))
		case "string-err-200":
			_, _ = w.Write([]byte(`{
				"help": "help",
				"success": false,
				"error": "access denied"
			}`))
		case "html-200":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>Login</body></html>`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`internal error`))
		}
	}))
	defer srv.Close()

	client, err := ckan.New(newTestColetaClient(t), srv.URL)
	if err != nil {
		t.Fatalf("ckan.New: %v", err)
	}

	t.Run("NotFound404Envelope", func(t *testing.T) {
		_, err := client.PackageShow(ctx, "not-found-404")
		if err == nil {
			t.Fatal("expected error")
		}
		var apiErr *ckan.APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *ckan.APIError, got %T: %v", err, err)
		}
		if apiErr.StatusCode != http.StatusNotFound || apiErr.Type != "Not Found Error" || apiErr.Message != "Not found" {
			t.Fatalf("unexpected APIError: %+v", apiErr)
		}
		if !ckan.IsNotFound(err) {
			t.Error("expected ckan.IsNotFound(err) == true")
		}
		if !coleta.IsNotFound(err) {
			t.Error("expected coleta.IsNotFound(err) == true via Unwrap")
		}
	})

	t.Run("Validation200WithoutMessage", func(t *testing.T) {
		_, err := client.PackageShow(ctx, "validation-200")
		var apiErr *ckan.APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *ckan.APIError, got %v", err)
		}
		if apiErr.Type != "Validation Error" || apiErr.Details["id"] == nil {
			t.Fatalf("unexpected APIError: %+v", apiErr)
		}
		if !strings.Contains(apiErr.Error(), "Validation Error") || !strings.Contains(apiErr.Error(), "Missing value") {
			t.Errorf("unexpected error string: %q", apiErr.Error())
		}
	})

	t.Run("StringError200", func(t *testing.T) {
		_, err := client.PackageShow(ctx, "string-err-200")
		var apiErr *ckan.APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *ckan.APIError, got %v", err)
		}
		if apiErr.Message != "access denied" {
			t.Fatalf("expected message 'access denied', got %+v", apiErr)
		}
	})

	t.Run("HTML200RejectedByColeta", func(t *testing.T) {
		_, err := client.PackageShow(ctx, "html-200")
		if !errors.Is(err, coleta.ErrUnexpectedHTML) {
			t.Fatalf("expected ErrUnexpectedHTML, got %v", err)
		}
	})
}

func TestPackageSearchAndPagination(t *testing.T) {
	ctx := context.Background()

	allPackages := []ckan.Package{
		{ID: "p1", Name: "orcamento-2023", Title: "Orçamento 2023"},
		{ID: "p2", Name: "orcamento-2024", Title: "Orçamento 2024"},
		{ID: "p3", Name: "contratos-2024", Title: "Contratos 2024"},
		{ID: "p4", Name: "licitacoes-2024", Title: "Licitações 2024"},
		{ID: "p5", Name: "folha-2024", Title: "Folha 2024"},
	}

	var calls atomic.Int32
	var lastQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/3/action/package_search" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		lastQuery = r.URL.RawQuery

		q := r.URL.Query()
		start, _ := strconv.Atoi(q.Get("start"))
		rows, _ := strconv.Atoi(q.Get("rows"))
		if rows <= 0 {
			rows = 10
		}

		end := start + rows
		if start > len(allPackages) {
			start = len(allPackages)
		}
		if end > len(allPackages) {
			end = len(allPackages)
		}

		resp := map[string]any{
			"help":    "help",
			"success": true,
			"result": map[string]any{
				"count":   len(allPackages),
				"sort":    q.Get("sort"),
				"results": allPackages[start:end],
				"facets": map[string]map[string]int{
					"organization": {"sefaz": 5},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client, err := ckan.New(newTestColetaClient(t), srv.URL, ckan.WithPageSize(2))
	if err != nil {
		t.Fatalf("ckan.New: %v", err)
	}

	t.Run("SingleSearch", func(t *testing.T) {
		res, err := client.PackageSearch(ctx, ckan.PackageSearchParams{
			Q:              "orcamento",
			FQ:             "organization:sefaz AND res_format:CSV",
			Rows:           2,
			Start:          0,
			Sort:           "metadata_modified desc",
			IncludePrivate: true,
			FacetFields:    []string{"organization", "tags"},
			FacetLimit:     10,
		})
		if err != nil {
			t.Fatalf("PackageSearch: %v", err)
		}
		if res.Count != 5 || len(res.Results) != 2 || !res.HasNext() {
			t.Fatalf("unexpected search result: count=%d len=%d hasNext=%v", res.Count, len(res.Results), res.HasNext())
		}
		if res.Facets["organization"]["sefaz"] != 5 {
			t.Errorf("expected facets, got %+v", res.Facets)
		}
		if res.Manifest.SHA256 == "" || !strings.Contains(res.SourceURL, "package_search") {
			t.Errorf("missing provenance: %+v %q", res.Manifest, res.SourceURL)
		}
		for _, wantParam := range []string{"q=orcamento", "fq=organization", "rows=2", "sort=metadata_modified+desc", "include_private=true", "facet.field=", "facet.limit=10"} {
			if !strings.Contains(lastQuery, wantParam) {
				t.Errorf("expected query %q to contain %q", lastQuery, wantParam)
			}
		}
	})

	t.Run("SearchAllPackages", func(t *testing.T) {
		calls.Store(0)
		res, err := client.SearchAllPackages(ctx, ckan.PackageSearchParams{Q: "all"})
		if err != nil {
			t.Fatalf("SearchAllPackages: %v", err)
		}
		if len(res.Results) != 5 {
			t.Fatalf("expected 5 packages, got %d", len(res.Results))
		}
		if len(res.Manifests) != 3 {
			t.Fatalf("expected 3 page manifests, got %d", len(res.Manifests))
		}
		if calls.Load() != 3 {
			t.Fatalf("expected 3 HTTP calls, got %d", calls.Load())
		}
		if res.Results[4].ID != "p5" {
			t.Errorf("unexpected last package: %+v", res.Results[4])
		}
	})

	t.Run("IterPackagesEarlyBreak", func(t *testing.T) {
		// Use a fresh cache client so requests hit the server counter cleanly.
		c2, err := ckan.New(newTestColetaClient(t), srv.URL, ckan.WithPageSize(2))
		if err != nil {
			t.Fatalf("ckan.New: %v", err)
		}
		calls.Store(0)
		var got []string
		for pkg, err := range c2.IterPackages(ctx, ckan.PackageSearchParams{Q: "iter"}) {
			if err != nil {
				t.Fatalf("IterPackages error: %v", err)
			}
			got = append(got, pkg.ID)
			if len(got) == 3 {
				break
			}
		}
		if len(got) != 3 || got[0] != "p1" || got[2] != "p3" {
			t.Fatalf("unexpected iterated packages: %v", got)
		}
		// Page 1 (p1, p2) + Page 2 (p3, p4) = 2 calls; Page 3 must NOT be fetched.
		if calls.Load() != 2 {
			t.Fatalf("expected 2 HTTP calls before break, got %d", calls.Load())
		}
	})

	t.Run("InvalidParams", func(t *testing.T) {
		if _, err := client.PackageSearch(ctx, ckan.PackageSearchParams{Rows: -1}); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for negative rows, got %v", err)
		}
		if _, err := client.PackageSearch(ctx, ckan.PackageSearchParams{Start: -1}); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for negative start, got %v", err)
		}
	})
}

func TestPackageShowResourceAndDownloadOpen(t *testing.T) {
	ctx := context.Background()

	csvPayload := []byte("municipio,valor\nSalvador,1000\nFeira de Santana,500\n")
	lastMod := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	var srvURL string
	mux := http.NewServeMux()

	var downloadHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
	}))
	defer srv.Close()
	srvURL = srv.URL

	mux.HandleFunc("/api/3/action/package_show", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "despesas-ba" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"success":false,"error":{"__type":"Not Found Error","message":"Not found"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"help": "help",
			"success": true,
			"result": {
				"id": "pkg-1",
				"name": "despesas-ba",
				"title": "Despesas Públicas BA",
				"license_id": "cc-by",
				"organization": {
					"id": "org-1",
					"name": "sefaz-ba",
					"title": "SEFAZ Bahia",
					"is_organization": true
				},
				"tags": [
					{"id": "t1", "name": "despesas", "display_name": "Despesas"}
				],
				"extras": [
					{"key": "periodicidade", "value": "mensal"},
					{"key": "ano_base", "value": 2026}
				],
				"resources": [
					{
						"id": "res-1",
						"package_id": "pkg-1",
						"name": "Despesas CSV",
						"format": "CSV",
						"url": "` + srvURL + `/files/despesas.csv",
						"size": "48",
						"datastore_active": true
					},
					{
						"id": "res-2",
						"package_id": "pkg-1",
						"name": "Metadados",
						"format": "JSON",
						"url": "` + srvURL + `/files/meta.json",
						"size": null
					}
				]
			}
		}`))
	})

	mux.HandleFunc("/api/3/action/resource_show", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"help": "help",
			"success": true,
			"result": {
				"id": "res-1",
				"package_id": "pkg-1",
				"name": "Despesas CSV",
				"format": "CSV",
				"url": "` + srvURL + `/files/despesas.csv",
				"size": 48,
				"datastore_active": true
			}
		}`))
	})

	mux.HandleFunc("/files/despesas.csv", func(w http.ResponseWriter, r *http.Request) {
		downloadHits.Add(1)
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("ETag", `"csv-v1"`)
		if r.Header.Get("If-None-Match") == `"csv-v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", lastMod.Format(http.TimeFormat))
		_, _ = w.Write(csvPayload)
	})

	hc := newTestColetaClient(t)
	client, err := ckan.New(hc, srv.URL)
	if err != nil {
		t.Fatalf("ckan.New: %v", err)
	}

	pkg, err := client.PackageShow(ctx, "despesas-ba")
	if err != nil {
		t.Fatalf("PackageShow: %v", err)
	}
	if pkg.ID != "pkg-1" || pkg.Organization == nil || pkg.Organization.Name != "sefaz-ba" {
		t.Fatalf("unexpected PackageShow: %+v", pkg)
	}
	if len(pkg.Tags) != 1 || pkg.Tags[0].Name != "despesas" {
		t.Errorf("unexpected Tags: %+v", pkg.Tags)
	}
	if len(pkg.Extras) != 2 || pkg.Extras[0].Value != "mensal" || pkg.Extras[1].Value != "2026" {
		t.Errorf("unexpected Extras: %+v", pkg.Extras)
	}
	if len(pkg.Resources) != 2 || pkg.Resources[0].Size == nil || *pkg.Resources[0].Size != 48 || pkg.Resources[1].Size != nil {
		t.Errorf("unexpected Resources/Sizes: %+v", pkg.Resources)
	}
	if pkg.Manifest.SHA256 == "" || pkg.SourceURL == "" {
		t.Errorf("missing Package provenance: %+v", pkg.Manifest)
	}

	res, err := client.ResourceShow(ctx, "res-1")
	if err != nil {
		t.Fatalf("ResourceShow: %v", err)
	}
	if !res.DatastoreActive || res.Size == nil || *res.Size != 48 {
		t.Fatalf("unexpected ResourceShow: %+v", res)
	}

	// First download hits server and records manifest + license.
	resp, err := client.DownloadResource(ctx, *res, coleta.FetchOptions{
		CacheDays: 7,
		License:   pkg.LicenseID,
		Frequency: "monthly",
	})
	if err != nil {
		t.Fatalf("DownloadResource: %v", err)
	}
	if string(resp.Body) != string(csvPayload) {
		t.Fatalf("unexpected payload: %q", string(resp.Body))
	}
	if resp.Manifest.CacheReused || resp.Manifest.License != "cc-by" || resp.Manifest.SHA256 == "" {
		t.Fatalf("unexpected manifest: %+v", resp.Manifest)
	}

	// OpenResource within CacheDays reuses cache without hitting server again.
	rc, manifest, err := client.OpenResource(ctx, *res, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		t.Fatalf("OpenResource: %v", err)
	}
	defer rc.Close()
	streamed, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll(OpenResource): %v", err)
	}
	if string(streamed) != string(csvPayload) {
		t.Fatalf("streamed mismatch: %q", string(streamed))
	}
	if !manifest.CacheReused || manifest.SHA256 != resp.Manifest.SHA256 {
		t.Fatalf("expected cached reuse with matching SHA256, got %+v", manifest)
	}
	if downloadHits.Load() != 1 {
		t.Fatalf("expected 1 HTTP hit due to cache reuse, got %d", downloadHits.Load())
	}

	// Force conditional revalidation (CacheDays: 0) -> 304 Not Modified via coleta.
	resp2, err := client.DownloadResource(ctx, *res)
	if err != nil {
		t.Fatalf("DownloadResource revalidate: %v", err)
	}
	if string(resp2.Body) != string(csvPayload) || resp2.Manifest.SHA256 != resp.Manifest.SHA256 {
		t.Fatalf("unexpected 304 revalidated response: %+v", resp2.Manifest)
	}
	if downloadHits.Load() != 2 {
		t.Fatalf("expected 2 HTTP hits after revalidation, got %d", downloadHits.Load())
	}

	// Validation guards.
	if _, err := client.PackageShow(ctx, " "); !errors.Is(err, ckan.ErrInvalidParams) {
		t.Errorf("expected ErrInvalidParams for empty package id, got %v", err)
	}
	if _, err := client.ResourceShow(ctx, ""); !errors.Is(err, ckan.ErrInvalidParams) {
		t.Errorf("expected ErrInvalidParams for empty resource id, got %v", err)
	}
	if _, err := client.DownloadResource(ctx, ckan.Resource{ID: "bad"}); !errors.Is(err, ckan.ErrInvalidResourceURL) {
		t.Errorf("expected ErrInvalidResourceURL for empty URL, got %v", err)
	}
	if _, _, err := client.OpenResource(ctx, ckan.Resource{ID: "bad", URL: "ftp://example.com/a.csv"}); !errors.Is(err, ckan.ErrInvalidResourceURL) {
		t.Errorf("expected ErrInvalidResourceURL for ftp scheme, got %v", err)
	}
}

func TestOrganizations(t *testing.T) {
	ctx := context.Background()

	t.Run("ObjectsAndShow", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/api/3/action/organization_list": {
				ContentType: "application/json",
				Body: []byte(`{
					"help": "help",
					"success": true,
					"result": [
						{"id": "o1", "name": "tce-rs", "title": "TCE-RS", "package_count": 42},
						{"id": "o2", "name": "tce-es", "title": "TCE-ES", "package_count": 15}
					]
				}`),
			},
			"/api/3/action/organization_show": {
				ContentType: "application/json",
				Body: []byte(`{
					"help": "help",
					"success": true,
					"result": {
						"id": "o1",
						"name": "tce-rs",
						"title": "Tribunal de Contas do Estado do RS",
						"package_count": 42,
						"extras": [{"key": "uf", "value": "RS"}]
					}
				}`),
			},
		})

		client, err := ckan.New(newTestColetaClient(t), srv.URL)
		if err != nil {
			t.Fatalf("ckan.New: %v", err)
		}

		orgs, err := client.OrganizationList(ctx)
		if err != nil {
			t.Fatalf("OrganizationList: %v", err)
		}
		if len(orgs) != 2 || orgs[0].Name != "tce-rs" || orgs[0].PackageCount != 42 || orgs[0].Manifest.SHA256 == "" {
			t.Fatalf("unexpected OrganizationList: %+v", orgs)
		}

		org, err := client.OrganizationShow(ctx, "tce-rs")
		if err != nil {
			t.Fatalf("OrganizationShow: %v", err)
		}
		if org.ID != "o1" || len(org.Extras) != 1 || org.Extras[0].Value != "RS" || org.Manifest.SHA256 == "" {
			t.Fatalf("unexpected OrganizationShow: %+v", org)
		}

		if _, err := client.OrganizationShow(ctx, ""); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for empty org id, got %v", err)
		}
	})

	t.Run("SlugListFallback", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/api/3/action/organization_list": {
				ContentType: "application/json",
				Body:        []byte(`{"help":"help","success":true,"result":["org-a","org-b"]}`),
			},
		})
		client, err := ckan.New(newTestColetaClient(t), srv.URL)
		if err != nil {
			t.Fatalf("ckan.New: %v", err)
		}
		orgs, err := client.OrganizationList(ctx)
		if err != nil {
			t.Fatalf("OrganizationList fallback: %v", err)
		}
		if len(orgs) != 2 || orgs[0].Name != "org-a" || orgs[1].Name != "org-b" {
			t.Fatalf("unexpected OrganizationList fallback: %+v", orgs)
		}
	})
}

func TestDatastoreSearchAndPagination(t *testing.T) {
	ctx := context.Background()

	records := []map[string]any{
		{"_id": 1, "uf": "SP", "valor": 10.5},
		{"_id": 2, "uf": "RS", "valor": 20.0},
		{"_id": 3, "uf": "BA", "valor": 30.0},
		{"_id": 4, "uf": "ES", "valor": 40.0},
		{"_id": 5, "uf": "MG", "valor": 50.0},
	}

	var calls atomic.Int32
	var lastQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/3/action/datastore_search" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		lastQuery = r.URL.RawQuery
		q := r.URL.Query()

		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 {
			limit = 100
		}

		start := offset
		if start > len(records) {
			start = len(records)
		}
		end := start + limit
		if end > len(records) {
			end = len(records)
		}

		resp := map[string]any{
			"help":    "help",
			"success": true,
			"result": map[string]any{
				"include_total": true,
				"resource_id":   q.Get("resource_id"),
				"fields": []map[string]string{
					{"id": "_id", "type": "int"},
					{"id": "uf", "type": "text"},
					{"id": "valor", "type": "numeric"},
				},
				"records": records[start:end],
				"total":   len(records),
				"limit":   limit,
				"offset":  offset,
				"_links": map[string]string{
					"start": "/api/3/action/datastore_search?resource_id=" + q.Get("resource_id"),
					"next":  "/api/3/action/datastore_search?offset=" + strconv.Itoa(end),
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client, err := ckan.New(newTestColetaClient(t), srv.URL, ckan.WithPageSize(2))
	if err != nil {
		t.Fatalf("ckan.New: %v", err)
	}

	t.Run("SingleDatastoreSearch", func(t *testing.T) {
		res, err := client.DatastoreSearch(ctx, ckan.DatastoreSearchParams{
			ResourceID: "res-ds-1",
			Q:          "SP",
			Filters:    map[string]any{"uf": "SP"},
			Limit:      2,
			Offset:     0,
			Fields:     []string{"_id", "uf", "valor"},
			Sort:       "_id asc",
			Distinct:   true,
		})
		if err != nil {
			t.Fatalf("DatastoreSearch: %v", err)
		}
		if res.Total != 5 || len(res.Records) != 2 || len(res.Fields) != 3 || !res.HasNext() {
			t.Fatalf("unexpected DatastoreSearch: total=%d records=%d fields=%d hasNext=%v", res.Total, len(res.Records), len(res.Fields), res.HasNext())
		}
		if res.Manifest.SHA256 == "" || res.SourceURL == "" {
			t.Errorf("missing provenance: %+v", res.Manifest)
		}
		for _, want := range []string{"resource_id=res-ds-1", "q=SP", "filters=%7B%22uf%22%3A%22SP%22%7D", "limit=2", "fields=_id%2Cuf%2Cvalor", "sort=_id+asc", "distinct=true"} {
			if !strings.Contains(lastQuery, want) {
				t.Errorf("expected query %q to contain %q", lastQuery, want)
			}
		}
	})

	t.Run("DatastoreSearchAll", func(t *testing.T) {
		calls.Store(0)
		res, err := client.DatastoreSearchAll(ctx, ckan.DatastoreSearchParams{ResourceID: "res-ds-1"})
		if err != nil {
			t.Fatalf("DatastoreSearchAll: %v", err)
		}
		if len(res.Records) != 5 || res.Total != 5 || len(res.Manifests) != 3 {
			t.Fatalf("unexpected DatastoreSearchAll: len=%d total=%d manifests=%d", len(res.Records), res.Total, len(res.Manifests))
		}
		if calls.Load() != 3 {
			t.Fatalf("expected 3 HTTP calls, got %d", calls.Load())
		}
	})

	t.Run("IterDatastoreRecordsEarlyBreak", func(t *testing.T) {
		c2, err := ckan.New(newTestColetaClient(t), srv.URL, ckan.WithPageSize(2))
		if err != nil {
			t.Fatalf("ckan.New: %v", err)
		}
		calls.Store(0)
		var ufs []string
		for rec, err := range c2.IterDatastoreRecords(ctx, ckan.DatastoreSearchParams{ResourceID: "res-ds-1"}) {
			if err != nil {
				t.Fatalf("IterDatastoreRecords: %v", err)
			}
			ufs = append(ufs, rec["uf"].(string))
			if len(ufs) == 3 {
				break
			}
		}
		if len(ufs) != 3 || ufs[0] != "SP" || ufs[2] != "BA" {
			t.Fatalf("unexpected iterated records: %v", ufs)
		}
		if calls.Load() != 2 {
			t.Fatalf("expected 2 HTTP calls before break, got %d", calls.Load())
		}
	})

	t.Run("InvalidParams", func(t *testing.T) {
		if _, err := client.DatastoreSearch(ctx, ckan.DatastoreSearchParams{}); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for empty resource_id, got %v", err)
		}
		if _, err := client.DatastoreSearch(ctx, ckan.DatastoreSearchParams{ResourceID: "x", Limit: -1}); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for negative limit, got %v", err)
		}
		if _, err := client.DatastoreSearch(ctx, ckan.DatastoreSearchParams{ResourceID: "x", Offset: -1}); !errors.Is(err, ckan.ErrInvalidParams) {
			t.Errorf("expected ErrInvalidParams for negative offset, got %v", err)
		}
	})
}
