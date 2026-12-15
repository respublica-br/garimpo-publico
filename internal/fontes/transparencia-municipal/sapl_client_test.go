package transparenciamunicipal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T, opts ...coleta.Option) *coleta.Client {
	t.Helper()
	baseOpts := []coleta.Option{
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(1),
		coleta.WithBaseDelay(0),
	}
	baseOpts = append(baseOpts, opts...)
	c, err := coleta.NewClient(baseOpts...)
	if err != nil {
		t.Fatalf("coleta.NewClient error: %v", err)
	}
	return c
}

func TestSAPLClientConfiguration(t *testing.T) {
	t.Parallel()

	hc := newTestColetaClient(t)

	// Missing base URL fails gracefully on call.
	noURL := NewSAPLClient(hc)
	if _, err := noURL.ListParlamentares(context.Background(), ParlamentaresParams{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig without BaseURL, got %v", err)
	}

	// Nil coleta.Client fails gracefully.
	nilHTTP := NewSAPLClient(nil, WithBaseURL("https://sapl.exemplo.leg.br"))
	if _, err := nilHTTP.ListMaterias(context.Background(), MateriasParams{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig with nil *coleta.Client, got %v", err)
	}

	// Invalid IBGE code fails gracefully.
	badIBGE := NewSAPLClient(hc, WithBaseURL("https://sapl.exemplo.leg.br"), WithCodigoIBGE("123"))
	if _, err := badIBGE.ListSessoes(context.Background(), SessoesParams{}); !errors.Is(err, ErrInvalidCodigoIBGE) {
		t.Fatalf("expected ErrInvalidCodigoIBGE, got %v", err)
	}

	// Trailing slash and /api suffix are normalized.
	inst := InstanciaMunicipal{
		CodigoIBGE:      "3509502",
		Municipio:       "Campinas",
		UF:              "SP",
		Fornecedor:      FornecedorSAPL,
		BaseURL:         "https://sapl.campinas.sp.leg.br/api/",
		StatusCobertura: CoberturaConfirmada,
	}
	client := NewSAPLClient(hc, WithInstancia(inst), WithPageSize(25))
	if client.BaseURL() != "https://sapl.campinas.sp.leg.br" {
		t.Fatalf("BaseURL() = %q, want %q", client.BaseURL(), "https://sapl.campinas.sp.leg.br")
	}
	if client.CodigoIBGE() != "3509502" {
		t.Fatalf("CodigoIBGE() = %q, want %q", client.CodigoIBGE(), "3509502")
	}
}

func TestSAPLParlamentaresDRFPaginationAndIter(t *testing.T) {
	t.Parallel()

	var srvURL string
	var requests atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != SAPLPathParlamentares {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("ativo"); got != "true" {
			t.Errorf("query ativo = %q, want true", got)
		}
		w.Header().Set("Content-Type", "application/json")

		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":    3,
				"next":     srvURL + SAPLPathParlamentares + "?ativo=true&page=2&page_size=2",
				"previous": nil,
				"results": []map[string]any{
					{"id": 1, "nome_completo": "Ana Maria Silva", "nome_parlamentar": "Ana Silva", "ativo": true},
					{"id": 2, "nome_completo": "Bruno Costa", "nome_parlamentar": "Bruno Costa", "ativo": true},
				},
			})
		case "2":
			// Test relative next=null on final page.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":    3,
				"next":     nil,
				"previous": srvURL + SAPLPathParlamentares + "?ativo=true&page=1&page_size=2",
				"results": []map[string]any{
					{"id": 3, "nome_completo": "Carla Mendes", "nome_parlamentar": "Carla Mendes", "ativo": true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	hc := newTestColetaClient(t)
	client := NewSAPLClient(hc,
		WithBaseURL(srv.URL),
		WithCodigoIBGE("3550308"),
		WithPageSize(2),
	)

	ativo := true
	res, err := client.ListParlamentares(context.Background(), ParlamentaresParams{
		Ativo: &ativo,
	})
	if err != nil {
		t.Fatalf("ListParlamentares error: %v", err)
	}
	if res.Count != 3 {
		t.Fatalf("Count = %d, want 3", res.Count)
	}
	if len(res.Results) != 3 {
		t.Fatalf("len(Results) = %d, want 3", len(res.Results))
	}
	if res.HasMore {
		t.Fatalf("HasMore = true, want false")
	}
	if len(res.Manifests) != 2 || len(res.SourceURLs) != 2 {
		t.Fatalf("Manifests=%d SourceURLs=%d, want 2 each", len(res.Manifests), len(res.SourceURLs))
	}
	for _, p := range res.Results {
		if p.CodigoIBGE != "3550308" {
			t.Fatalf("parlamentar %d CodigoIBGE = %q, want 3550308", p.ID, p.CodigoIBGE)
		}
		if p.SourceURL == "" {
			t.Fatalf("parlamentar %d missing SourceURL", p.ID)
		}
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("HTTP requests = %d, want 2", got)
	}

	// Test MaxPages=1 stops cleanly after first page and reports HasMore=true.
	hc2 := newTestColetaClient(t)
	client2 := NewSAPLClient(hc2, WithBaseURL(srv.URL), WithPageSize(2))
	partial, err := client2.ListParlamentares(context.Background(), ParlamentaresParams{
		SAPLPaginationParams: SAPLPaginationParams{MaxPages: 1},
		Ativo:                &ativo,
	})
	if err != nil {
		t.Fatalf("ListParlamentares(MaxPages=1) error: %v", err)
	}
	if !partial.HasMore || partial.NextURL == "" || len(partial.Results) != 2 {
		t.Fatalf("partial result = %+v", partial)
	}

	// Test IterParlamentares with early break after first item (only page 1 fetched).
	requests.Store(0)
	hc3 := newTestColetaClient(t)
	client3 := NewSAPLClient(hc3, WithBaseURL(srv.URL), WithPageSize(2))
	var yielded []int64
	for p, err := range client3.IterParlamentares(context.Background(), ParlamentaresParams{Ativo: &ativo}) {
		if err != nil {
			t.Fatalf("IterParlamentares error: %v", err)
		}
		yielded = append(yielded, p.ID)
		break
	}
	if len(yielded) != 1 || yielded[0] != 1 {
		t.Fatalf("yielded = %v, want [1]", yielded)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("early break fetched %d pages, want 1", got)
	}
}

func TestSAPLMateriasAndSessoesRelativeNextAndFilters(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case SAPLPathMaterias:
			if r.URL.Query().Get("ano") != "2026" {
				t.Errorf("materias ano = %q, want 2026", r.URL.Query().Get("ano"))
			}
			if r.URL.Query().Get("data_apresentacao__gte") != "2026-01-01" {
				t.Errorf("data_apresentacao__gte = %q", r.URL.Query().Get("data_apresentacao__gte"))
			}
			if r.URL.Query().Get("page") == "2" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"pagination": map[string]any{
						"links":         map[string]any{"next": nil, "previous": "?ano=2026&page=1"},
						"total_entries": 2,
					},
					"results": []map[string]any{
						{"id": 102, "tipo": 1, "numero": 11, "ano": 2026, "ementa": "Projeto B", "em_tramitacao": false},
					},
				})
				return
			}
			// Relative next link ("?...") inside SAPL pagination envelope.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"pagination": map[string]any{
					"links":         map[string]any{"next": "?ano=2026&data_apresentacao__gte=2026-01-01&data_apresentacao__lte=2026-12-31&page=2", "previous": nil},
					"total_entries": 2,
				},
				"results": []map[string]any{
					{"id": 101, "tipo": 1, "numero": 10, "ano": 2026, "ementa": "Projeto A", "em_tramitacao": true},
				},
			})

		case SAPLPathSessoes:
			if r.URL.Query().Get("legislatura") != "19" || r.URL.Query().Get("finalizada") != "true" {
				t.Errorf("unexpected sessoes query: %s", r.URL.RawQuery)
			}
			if r.URL.Query().Get("page") == "2" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"count": 2,
					"next":  nil,
					"results": []map[string]any{
						{"id": 202, "legislatura": 19, "numero": 2, "data_inicio": "2026-02-12", "iniciada": true, "finalizada": true},
					},
				})
				return
			}
			// Root-relative next link.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 2,
				"next":  SAPLPathSessoes + "?finalizada=true&legislatura=19&page=2",
				"results": []map[string]any{
					{"id": 201, "legislatura": 19, "numero": 1, "data_inicio": "2026-02-05", "iniciada": true, "finalizada": true},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client := NewSAPLClient(hc, WithBaseURL(srv.URL), WithCodigoIBGE("4205407"))

	materias, err := client.ListMaterias(context.Background(), MateriasParams{
		Ano:                    2026,
		DataApresentacaoInicio: "2026-01-01",
		DataApresentacaoFim:    "2026-12-31",
	})
	if err != nil {
		t.Fatalf("ListMaterias error: %v", err)
	}
	if materias.Count != 2 || len(materias.Results) != 2 || materias.Results[1].Numero != 11 {
		t.Fatalf("materias = %+v", materias)
	}

	finalizada := true
	var sessaoIDs []int64
	for s, err := range client.IterSessoes(context.Background(), SessoesParams{
		Legislatura: 19,
		Finalizada:  &finalizada,
	}) {
		if err != nil {
			t.Fatalf("IterSessoes error: %v", err)
		}
		sessaoIDs = append(sessaoIDs, s.ID)
	}
	if len(sessaoIDs) != 2 || sessaoIDs[0] != 201 || sessaoIDs[1] != 202 {
		t.Fatalf("sessaoIDs = %v, want [201 202]", sessaoIDs)
	}
}

func TestSAPLPaginationCycleAndCrossOriginGuard(t *testing.T) {
	t.Parallel()

	t.Run("self-referencing next triggers ErrPaginationCycle", func(t *testing.T) {
		t.Parallel()
		var srvURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   1,
				"next":    srvURL + r.URL.RequestURI(),
				"results": []map[string]any{{"id": 1, "nome_completo": "Loop", "nome_parlamentar": "Loop"}},
			})
		}))
		defer srv.Close()
		srvURL = srv.URL

		client := NewSAPLClient(newTestColetaClient(t), WithBaseURL(srv.URL))
		_, err := client.ListParlamentares(context.Background(), ParlamentaresParams{})
		if !errors.Is(err, ErrPaginationCycle) {
			t.Fatalf("expected ErrPaginationCycle, got %v", err)
		}
	})

	t.Run("multi-hop cycle triggers ErrPaginationCycle", func(t *testing.T) {
		t.Parallel()
		var srvURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("page") == "2" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"count":   2,
					"next":    srvURL + SAPLPathParlamentares + "?page_size=50",
					"results": []map[string]any{{"id": 2, "nome_completo": "P2", "nome_parlamentar": "P2"}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   2,
				"next":    srvURL + SAPLPathParlamentares + "?page=2",
				"results": []map[string]any{{"id": 1, "nome_completo": "P1", "nome_parlamentar": "P1"}},
			})
		}))
		defer srv.Close()
		srvURL = srv.URL

		client := NewSAPLClient(newTestColetaClient(t), WithBaseURL(srv.URL))
		_, err := client.ListParlamentares(context.Background(), ParlamentaresParams{})
		if !errors.Is(err, ErrPaginationCycle) {
			t.Fatalf("expected ErrPaginationCycle on 2-hop loop, got %v", err)
		}
	})

	t.Run("cross-origin next URL is rejected", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count":   2,
				"next":    "https://evil.example.com/api/parlamentares/parlamentar/?page=2",
				"results": []map[string]any{{"id": 1, "nome_completo": "P1", "nome_parlamentar": "P1"}},
			})
		}))
		defer srv.Close()

		client := NewSAPLClient(newTestColetaClient(t), WithBaseURL(srv.URL))
		_, err := client.ListParlamentares(context.Background(), ParlamentaresParams{})
		if !errors.Is(err, ErrPaginationCycle) {
			t.Fatalf("expected ErrPaginationCycle for cross-origin next, got %v", err)
		}
	})
}

func TestSAPLWithColetatestFixturesAndOfflineCache(t *testing.T) {
	t.Parallel()

	parlPayload := []byte(`{
		"count": 1,
		"next": null,
		"previous": null,
		"results": [
			{"id": 7, "nome_completo": "Joana D'Arc", "nome_parlamentar": "Joana", "ativo": true}
		]
	}`)
	sessPayload := []byte(`<html><body>Manutenção SAPL</body></html>`)

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		SAPLPathParlamentares: {
			Body:         parlPayload,
			ContentType:  "application/json",
			ETag:         `"sapl-parl-v1"`,
			LastModified: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		},
		SAPLPathMaterias: {
			Status: http.StatusNotFound,
			Body:   []byte(`{"detail":"Not found."}`),
		},
		SAPLPathSessoes: {
			Body:        sessPayload,
			ContentType: "text/html",
		},
	})

	cacheDir := t.TempDir()
	hc := newTestColetaClient(t, coleta.WithCacheDir(cacheDir))
	client := NewSAPLClient(hc,
		WithBaseURL(srv.URL),
		WithCodigoIBGE("3106200"),
		WithFetchOptions(coleta.FetchOptions{
			License:   "LAI/Dados Abertos",
			Frequency: "diaria",
		}),
	)

	page, err := client.ListParlamentaresPage(context.Background(), ParlamentaresParams{
		SAPLPaginationParams: SAPLPaginationParams{Page: 1},
	})
	if err != nil {
		t.Fatalf("ListParlamentaresPage error: %v", err)
	}
	if len(page.Results) != 1 || page.Results[0].NomeParlamentar != "Joana" || page.Results[0].CodigoIBGE != "3106200" {
		t.Fatalf("unexpected page: %+v", page)
	}
	if page.Manifest.License != "LAI/Dados Abertos" {
		t.Fatalf("Manifest.License = %q, want LAI/Dados Abertos", page.Manifest.License)
	}

	// Verify 404 maps to both ErrEndpointUnavailable and coleta.IsNotFound.
	_, err = client.ListMateriasPage(context.Background(), MateriasParams{})
	if !errors.Is(err, ErrEndpointUnavailable) || !coleta.IsNotFound(err) {
		t.Fatalf("ListMateriasPage error = %v, want ErrEndpointUnavailable & 404", err)
	}

	// Verify HTML-with-200 is rejected via coleta.ErrUnexpectedHTML.
	_, err = client.ListSessoesPage(context.Background(), SessoesParams{})
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("ListSessoesPage error = %v, want coleta.ErrUnexpectedHTML", err)
	}

	// Verify offline cache replay works without hitting the server.
	srv.Close()
	offlineHC := newTestColetaClient(t, coleta.WithCacheDir(cacheDir), coleta.WithOffline(true))
	offlineClient := NewSAPLClient(offlineHC, WithBaseURL(srv.URL), WithCodigoIBGE("3106200"))
	cachedPage, err := offlineClient.ListParlamentaresPage(context.Background(), ParlamentaresParams{
		SAPLPaginationParams: SAPLPaginationParams{Page: 1},
	})
	if err != nil {
		t.Fatalf("offline ListParlamentaresPage error: %v", err)
	}
	if !cachedPage.Manifest.CacheReused || len(cachedPage.Results) != 1 {
		t.Fatalf("expected cached replay, got %+v", cachedPage)
	}
}

func TestSAPLParamValidation(t *testing.T) {
	t.Parallel()

	client := NewSAPLClient(newTestColetaClient(t), WithBaseURL("https://sapl.exemplo.leg.br"))

	cases := []struct {
		name string
		fn   func() error
	}{
		{
			name: "negative page",
			fn: func() error {
				_, err := client.ListParlamentaresPage(context.Background(), ParlamentaresParams{
					SAPLPaginationParams: SAPLPaginationParams{Page: -1},
				})
				return err
			},
		},
		{
			name: "invalid date format",
			fn: func() error {
				_, err := client.ListMaterias(context.Background(), MateriasParams{
					DataApresentacaoInicio: "01/01/2026",
				})
				return err
			},
		},
		{
			name: "inverted date range",
			fn: func() error {
				_, err := client.ListSessoes(context.Background(), SessoesParams{
					DataInicio: "2026-12-31",
					DataFim:    "2026-01-01",
				})
				return err
			},
		},
		{
			name: "negative ano",
			fn: func() error {
				_, err := client.ListMateriasPage(context.Background(), MateriasParams{Ano: -2026})
				return err
			},
		},
	}

	for _, tc := range cases {
		if err := tc.fn(); !errors.Is(err, ErrInvalidParams) {
			t.Fatalf("%s: got err=%v, want ErrInvalidParams", tc.name, err)
		}
	}
}

func TestSAPLBenchmarkFriendlyLargePagination(t *testing.T) {
	t.Parallel()

	totalPages := 4
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		pageNum := 1
		if p := r.URL.Query().Get("page"); p != "" {
			_, _ = fmt.Sscanf(p, "%d", &pageNum)
		}
		var next any
		if pageNum < totalPages {
			next = fmt.Sprintf("%s%s?page=%d", srvURL, SAPLPathSessoes, pageNum+1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"count": totalPages,
			"next":  next,
			"results": []map[string]any{
				{"id": pageNum, "legislatura": 1, "numero": pageNum, "iniciada": true, "finalizada": true},
			},
		})
	}))
	defer srv.Close()
	srvURL = srv.URL

	client := NewSAPLClient(newTestColetaClient(t), WithBaseURL(srv.URL))
	res, err := client.ListSessoes(context.Background(), SessoesParams{})
	if err != nil {
		t.Fatalf("ListSessoes error: %v", err)
	}
	if len(res.Results) != totalPages {
		t.Fatalf("len(Results) = %d, want %d", len(res.Results), totalPages)
	}
}
