package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/classificador"
	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/ingest"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

type fakeStore struct {
	db.Store
}

func (f *fakeStore) Health(context.Context) error { return nil }
func (f *fakeStore) Stats(context.Context) (db.DBStats, error) {
	return db.DBStats{DatabaseBytes: 1024 * 1024, Municipios: 5570}, nil
}
func (f *fakeStore) IAMetrics(context.Context, int) (db.IAMetrics, error) {
	return db.IAMetrics{Days: 14, TotalTokens: 120}, nil
}
func (f *fakeStore) IAEnrichmentForecast(context.Context) ([]db.IAForecastItem, error) {
	return nil, nil
}
func (f *fakeStore) ListColetas(context.Context, int) ([]db.ColetaRecord, error) {
	return nil, nil
}
func (f *fakeStore) ListRevisaoMatches(context.Context, string, int) ([]db.RevisaoMatch, error) {
	return nil, nil
}
func (f *fakeStore) SearchCatalogoLexico(context.Context, string, string, int) ([]db.CatalogoItem, error) {
	return []db.CatalogoItem{{Tipo: "CATMAT", Codigo: "461510", Descricao: "Papel A4", Score: 0.91}}, nil
}
func (f *fakeStore) ListParlamentaresSummary(context.Context, string, string, string, string, int, int) ([]db.ParlamentarSummary, error) {
	return nil, nil
}
func (f *fakeStore) ListContratacoesPNCP(context.Context, string, string, int, int) ([]db.ContratacaoPNCPItem, error) {
	return nil, nil
}
func (f *fakeStore) LicitacoesResumo(context.Context) (db.LicitacoesResumo, error) {
	return db.LicitacoesResumo{}, nil
}
func (f *fakeStore) ListSancoes(context.Context, string, string, int, int) ([]db.SancaoItem, error) {
	return nil, nil
}
func (f *fakeStore) ListEmpresas(context.Context, string, int, int) ([]db.EmpresaResumo, error) {
	return nil, nil
}
func (f *fakeStore) GastosPorUF(context.Context, int) ([]db.UFGasto, error) {
	return nil, nil
}

func TestServerRoutes(t *testing.T) {
	col, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("coleta.NewClient: %v", err)
	}
	store := &fakeStore{}
	oll := ollama.NewClient("http://127.0.0.1:1", store)
	clf := classificador.NewClassifier(store, oll, "qwen2.5:7b")
	runner := ingest.NewRunner(store, col, "")

	h, err := New(store, oll, clf, runner)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	// API health
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"db_ok":true`) {
		t.Fatalf("unexpected health response: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// UI dashboard
	recUI := httptest.NewRecorder()
	h.ServeHTTP(recUI, httptest.NewRequest(http.MethodGet, "/ui", nil))
	if recUI.Code != http.StatusOK || !strings.Contains(recUI.Body.String(), "5.570") {
		t.Fatalf("unexpected ui response: code=%d body=%s", recUI.Code, recUI.Body.String())
	}

	// API classify
	body, _ := json.Marshal(map[string]string{"tipo": "CATMAT", "descricao": "Papel A4"})
	recClf := httptest.NewRecorder()
	h.ServeHTTP(recClf, httptest.NewRequest(http.MethodPost, "/api/v1/classificar", bytes.NewReader(body)))
	if recClf.Code != http.StatusOK || !strings.Contains(recClf.Body.String(), "461510") {
		t.Fatalf("unexpected classify response: code=%d body=%s", recClf.Code, recClf.Body.String())
	}
}
