package judiciario_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
	"github.com/respublica-br/garimpo-publico/internal/fontes/judiciario"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	return hc
}

func TestSearchByCNJ(t *testing.T) {
	t.Parallel()

	var gotMethod, gotPath, gotAuth, gotContentType string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")

		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Fatalf("unmarshal request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"took": 15,
			"timed_out": false,
			"hits": {
				"total": {"value": 1, "relation": "eq"},
				"hits": [{
					"_index": "api_publica_trf1",
					"_id": "TRF1_10010518720254013201_G1",
					"_source": {
						"numeroProcesso": "10010518720254013201",
						"tribunal": "TRF1",
						"grau": "G1",
						"nivelSigilo": 0,
						"dataAjuizamento": "2025-02-01T10:00:00.000Z",
						"dataHoraUltimaAtualizacao": "2025-03-10T18:30:00.000Z",
						"@timestamp": "2025-03-11T01:00:00.000Z",
						"classe": {"codigo": 7, "nome": "Procedimento Comum Cível"},
						"sistema": {"codigo": 1, "nome": "PJe"},
						"formato": {"codigo": 1, "nome": "Eletrônico"},
						"orgaoJulgador": {
							"codigo": 3201,
							"nome": "1ª Vara Federal Cível da SJAM",
							"codigoMunicipioIBGE": 1302603
						},
						"assuntos": [
							{"codigo": 10433, "nome": "Contratos Administrativos"}
						],
						"movimentos": [{
							"codigo": 26,
							"nome": "Distribuição",
							"dataHora": "2025-02-01T10:05:00.000Z",
							"complementosTabelados": [{
								"codigo": 2,
								"valor": 1,
								"nome": "tipo_de_distribuicao_redistribuicao",
								"descricao": "sorteio"
							}],
							"orgaoJulgador": {
								"codigoOrgao": 3201,
								"nomeOrgao": "1ª Vara Federal Cível da SJAM"
							}
						}]
					},
					"sort": [1741654800000]
				}]
			}
		}`)
	}))
	t.Cleanup(srv.Close)

	fixedNow := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	hc := newTestColetaClient(t)
	client := judiciario.NewClient(
		hc,
		judiciario.WithBaseURL(srv.URL),
		judiciario.WithAPIKey("test-public-key"),
		judiciario.WithClock(func() time.Time { return fixedNow }),
		judiciario.WithFetchOptions(coleta.FetchOptions{
			License:   "CNJ-DataJud-Termos",
			Frequency: "daily",
		}),
	)

	proc, manifest, err := client.SearchByCNJ(context.Background(), "TRF1", "1001051-87.2025.4.01.3201")
	if err != nil {
		t.Fatalf("SearchByCNJ: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/api_publica_trf1/_search" {
		t.Errorf("path = %q, want /api_publica_trf1/_search", gotPath)
	}
	if gotAuth != "APIKey test-public-key" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "APIKey test-public-key")
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}

	queryMap, _ := gotBody["query"].(map[string]any)
	matchMap, _ := queryMap["match"].(map[string]any)
	if matchMap["numeroProcesso"] != "10010518720254013201" {
		t.Errorf("query numeroProcesso = %v, want 10010518720254013201", matchMap["numeroProcesso"])
	}

	if proc.ID != "TRF1_10010518720254013201_G1" || proc.Tribunal != "TRF1" || proc.Grau != "G1" {
		t.Fatalf("unexpected processo metadata: %+v", proc)
	}
	if proc.Classe == nil || proc.Classe.Codigo != 7 || proc.Classe.Nome != "Procedimento Comum Cível" {
		t.Errorf("unexpected classe: %+v", proc.Classe)
	}
	if proc.OrgaoJulgador == nil || proc.OrgaoJulgador.CodigoMunicipioIBGE != 1302603 {
		t.Errorf("unexpected orgaoJulgador: %+v", proc.OrgaoJulgador)
	}
	if len(proc.Assuntos) != 1 || proc.Assuntos[0].Codigo != 10433 {
		t.Errorf("unexpected assuntos: %+v", proc.Assuntos)
	}
	if len(proc.Movimentos) != 1 || proc.Movimentos[0].Codigo != 26 || len(proc.Movimentos[0].ComplementosTabelados) != 1 {
		t.Errorf("unexpected movimentos: %+v", proc.Movimentos)
	}

	cnj, err := proc.CNJ()
	if err != nil {
		t.Fatalf("proc.CNJ(): %v", err)
	}
	if cnj.Formatted() != "1001051-87.2025.4.01.3201" {
		t.Errorf("CNJ formatted = %q", cnj.Formatted())
	}

	if manifest.HTTPStatus != http.StatusOK || manifest.SHA256 == "" || manifest.FetchedAt != "2026-12-14T15:00:00Z" {
		t.Errorf("unexpected manifest: %+v", manifest)
	}
	if manifest.License != "CNJ-DataJud-Termos" || manifest.Frequency != "daily" {
		t.Errorf("unexpected manifest provenance: %+v", manifest)
	}
	sources := hc.Sources()
	if _, ok := sources[srv.URL+"/api_publica_trf1/_search"]; !ok {
		t.Errorf("expected source manifest recorded in coleta.Client.Sources()")
	}
}

func TestSearchByCNJ_NotFoundAndInvalid(t *testing.T) {
	t.Parallel()

	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api_publica_tjsp/_search": {
			ContentType: "application/json",
			Body:        []byte(`{"took":1,"hits":{"total":{"value":0,"relation":"eq"},"hits":[]}}`),
		},
	})

	hc := newTestColetaClient(t)
	client := judiciario.NewClient(
		hc,
		judiciario.WithBaseURL(srv.URL),
		judiciario.WithAPIKey("APIKey custom-key"),
	)

	_, manifest, err := client.SearchByCNJ(context.Background(), "tjsp", "5064043-74.2025.8.21.7000")
	if !errors.Is(err, judiciario.ErrProcessoNotFound) {
		t.Fatalf("expected ErrProcessoNotFound, got %v", err)
	}
	if manifest.SHA256 == "" {
		t.Errorf("expected manifest even when 0 hits returned")
	}

	_, _, err = client.SearchByCNJ(context.Background(), "tjsp", "1001051-88.2025.4.01.3201")
	if !errors.Is(err, judiciario.ErrInvalidCNJ) || !errors.Is(err, identificadores.ErrInvalidCNJ) {
		t.Fatalf("expected ErrInvalidCNJ wrapping identificadores.ErrInvalidCNJ, got %v", err)
	}
}

func TestSearch_ByClasseAssuntoAndFilters(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &captured); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"hits": {
				"total": {"value": 1, "relation": "eq"},
				"hits": [{
					"_index": "api_publica_tjsp",
					"_id": "TJSP_1",
					"_source": {
						"numeroProcesso": "50640437420258217000",
						"tribunal": "TJSP",
						"grau": "G1",
						"classe": {"codigo": 1116, "nome": "Execução Fiscal"},
						"assuntos": [{"codigo": 5946, "nome": "Dívida Ativa"}]
					},
					"sort": [1740000000000]
				}]
			}
		}`)
	}))
	t.Cleanup(srv.Close)

	client := judiciario.NewClient(
		newTestColetaClient(t),
		judiciario.WithBaseURL(srv.URL),
		judiciario.WithAPIKey("k"),
	)

	res, err := client.Search(context.Background(), judiciario.SearchParams{
		Tribunal:            "tjsp",
		ClasseCodigo:        1116,
		AssuntoCodigo:       5946,
		OrgaoJulgadorCodigo: 1234,
		Grau:                "G1",
		AjuizamentoDesde:    "2025-01-01",
		AjuizamentoAte:      "2025-12-31",
		Size:                25,
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(res.Processos) != 1 || res.Processos[0].Classe.Codigo != 1116 {
		t.Fatalf("unexpected search result: %+v", res)
	}

	if captured["size"] != float64(25) {
		t.Errorf("size = %v, want 25", captured["size"])
	}
	q, _ := captured["query"].(map[string]any)
	boolQ, _ := q["bool"].(map[string]any)
	must, _ := boolQ["must"].([]any)
	if len(must) != 5 {
		t.Fatalf("expected 5 bool.must clauses, got %d (%v)", len(must), must)
	}
}

func TestSearch_PaginationWithSearchAfterAndIter(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		var body struct {
			Size        int               `json:"size"`
			SearchAfter []json.RawMessage `json:"search_after"`
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("unmarshal body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		switch n {
		case 1:
			if len(body.SearchAfter) != 0 {
				t.Errorf("page 1 unexpected search_after: %v", body.SearchAfter)
			}
			_, _ = io.WriteString(w, `{
				"hits": {
					"total": {"value": 3, "relation": "eq"},
					"hits": [
						{"_id": "1", "_source": {"numeroProcesso": "10010518720254013201", "tribunal": "TJRS"}, "sort": [1700000000001]},
						{"_id": "2", "_source": {"numeroProcesso": "10004389020265020042", "tribunal": "TJRS"}, "sort": [1700000000002]}
					]
				}
			}`)
		case 2:
			if string(body.SearchAfter[0]) != "1700000000002" {
				t.Errorf("page 2 search_after = %s, want 1700000000002", string(body.SearchAfter[0]))
			}
			_, _ = io.WriteString(w, `{
				"hits": {
					"total": {"value": 3, "relation": "eq"},
					"hits": [
						{"_id": "3", "_source": {"numeroProcesso": "50640437420258217000", "tribunal": "TJRS"}, "sort": [1700000000003]}
					]
				}
			}`)
		default:
			t.Fatalf("unexpected extra page request #%d", n)
		}
	}))
	t.Cleanup(srv.Close)

	client := judiciario.NewClient(
		newTestColetaClient(t),
		judiciario.WithBaseURL(srv.URL),
		judiciario.WithAPIKey("k"),
		judiciario.WithPageSize(2),
	)

	res, err := client.Search(context.Background(), judiciario.SearchParams{
		Tribunal:     "tjrs",
		ClasseCodigo: 7,
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(res.Processos) != 3 {
		t.Fatalf("got %d processos, want 3", len(res.Processos))
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("got %d manifests, want 2", len(res.Manifests))
	}

	requests.Store(0)
	var iterated []string
	for proc, err := range client.IterSearch(context.Background(), judiciario.SearchParams{
		Tribunal: "tjrs",
		MatchAll: true,
	}) {
		if err != nil {
			t.Fatalf("IterSearch error: %v", err)
		}
		iterated = append(iterated, proc.ID)
	}
	if len(iterated) != 3 || iterated[0] != "1" || iterated[2] != "3" {
		t.Errorf("unexpected iterated IDs: %v", iterated)
	}
}

func TestSearch_PaginationCycleDetected(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"hits": {
				"total": {"value": 10, "relation": "eq"},
				"hits": [
					{"_id": "1", "_source": {"numeroProcesso": "10010518720254013201"}, "sort": [999]}
				]
			}
		}`)
	}))
	t.Cleanup(srv.Close)

	client := judiciario.NewClient(
		newTestColetaClient(t),
		judiciario.WithBaseURL(srv.URL),
		judiciario.WithAPIKey("k"),
	)

	_, err := client.Search(context.Background(), judiciario.SearchParams{
		Tribunal: "tjsp",
		MatchAll: true,
		Size:     1,
	})
	if !errors.Is(err, judiciario.ErrPaginationCycle) {
		t.Fatalf("expected ErrPaginationCycle, got %v", err)
	}
}

func TestClient_RetriesAndErrors(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	retrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"hits":{"total":{"value":0,"relation":"eq"},"hits":[]}}`)
	}))
	t.Cleanup(retrySrv.Close)

	client := judiciario.NewClient(
		newTestColetaClient(t),
		judiciario.WithBaseURL(retrySrv.URL),
		judiciario.WithAPIKey("k"),
		judiciario.WithMaxAttempts(3),
		judiciario.WithBaseDelay(time.Millisecond),
	)

	res, err := client.SearchPage(context.Background(), judiciario.SearchParams{
		Tribunal: "stj",
		MatchAll: true,
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if attempts.Load() != 2 || res.Total != 0 {
		t.Errorf("attempts=%d total=%d", attempts.Load(), res.Total)
	}

	errSrv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/api_publica_tjsp/_search": {
			Status: http.StatusUnauthorized,
			Body:   []byte(`{"error":"unauthorized"}`),
		},
		"/api_publica_tjmg/_search": {
			Status: http.StatusOK,
			Body:   []byte(`<!doctype html><html><body>WAF</body></html>`),
		},
	})

	errClient := judiciario.NewClient(
		newTestColetaClient(t),
		judiciario.WithBaseURL(errSrv.URL),
		judiciario.WithAPIKey("bad-key"),
		judiciario.WithMaxAttempts(1),
	)

	_, err = errClient.SearchPage(context.Background(), judiciario.SearchParams{Tribunal: "tjsp", MatchAll: true})
	var httpErr *coleta.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected *coleta.HTTPError 401, got %v", err)
	}

	_, err = errClient.SearchPage(context.Background(), judiciario.SearchParams{Tribunal: "tjmg", MatchAll: true})
	if !errors.Is(err, coleta.ErrUnexpectedHTML) {
		t.Fatalf("expected ErrUnexpectedHTML, got %v", err)
	}

	_, err = errClient.SearchPage(context.Background(), judiciario.SearchParams{Tribunal: "missing", MatchAll: true})
	if !coleta.IsNotFound(err) {
		t.Fatalf("expected coleta.IsNotFound on 404, got %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	nilColeta := judiciario.NewClient(nil, judiciario.WithAPIKey("k"))
	if _, err := nilColeta.SearchPage(ctx, judiciario.SearchParams{Tribunal: "tjsp", MatchAll: true}); !errors.Is(err, judiciario.ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for nil coleta client, got %v", err)
	}

	noKey := judiciario.NewClient(newTestColetaClient(t))
	if _, err := noKey.SearchPage(ctx, judiciario.SearchParams{Tribunal: "tjsp", MatchAll: true}); !errors.Is(err, judiciario.ErrMissingAPIKey) {
		t.Errorf("expected ErrMissingAPIKey, got %v", err)
	}

	valid := judiciario.NewClient(newTestColetaClient(t), judiciario.WithAPIKey("k"))

	invalidCases := []struct {
		name   string
		params judiciario.SearchParams
	}{
		{name: "empty tribunal", params: judiciario.SearchParams{MatchAll: true}},
		{name: "invalid tribunal chars", params: judiciario.SearchParams{Tribunal: "tj/sp", MatchAll: true}},
		{name: "no filter", params: judiciario.SearchParams{Tribunal: "tjsp"}},
		{name: "negative size", params: judiciario.SearchParams{Tribunal: "tjsp", MatchAll: true, Size: -1}},
		{name: "oversize", params: judiciario.SearchParams{Tribunal: "tjsp", MatchAll: true, Size: 10001}},
		{name: "inverted date", params: judiciario.SearchParams{Tribunal: "tjsp", AjuizamentoDesde: "2025-05-01", AjuizamentoAte: "2025-01-01"}},
		{name: "bad date", params: judiciario.SearchParams{Tribunal: "tjsp", AtualizacaoDesde: "31/01/2025"}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := valid.Search(ctx, tc.params); !errors.Is(err, judiciario.ErrInvalidParams) {
				t.Errorf("%s: got %v, want ErrInvalidParams", tc.name, err)
			}
		})
	}
}
