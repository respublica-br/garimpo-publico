package ingest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/ibge"
)

type memStore struct {
	db.Store
	coletaFinished db.ColetaFinish
	ufs            []db.UFItem
	municipios     []db.MunicipioItem
}

func (m *memStore) CreateColeta(_ context.Context, _, _ string) (int64, error) {
	return 1, nil
}
func (m *memStore) FinishColeta(_ context.Context, _ int64, fin db.ColetaFinish) error {
	m.coletaFinished = fin
	return nil
}
func (m *memStore) UpsertUFs(_ context.Context, items []db.UFItem) (int64, error) {
	m.ufs = append(m.ufs, items...)
	return int64(len(items)), nil
}
func (m *memStore) UpsertMunicipios(_ context.Context, items []db.MunicipioItem) (int64, error) {
	m.municipios = append(m.municipios, items...)
	return int64(len(items)), nil
}

func TestRunIBGEWithMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/localidades/estados":
			_, _ = w.Write([]byte(`[{"id":41,"sigla":"PR","nome":"Parana","regiao":{"id":4,"sigla":"S","nome":"Sul"}}]`))
		case "/api/v1/localidades/municipios":
			_, _ = w.Write([]byte(`[{"id":4106902,"nome":"Curitiba","microrregiao":{"id":41019,"nome":"Curitiba","mesorregiao":{"id":4110,"nome":"Metropolitana","UF":{"id":41,"sigla":"PR","nome":"Parana","regiao":{"id":4,"sigla":"S","nome":"Sul"}}}}}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	col, err := coleta.NewClient(coleta.WithCacheDir(t.TempDir()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	store := &memStore{}
	runner := NewRunner(store, col, "")
	runner.ibgeClient = ibge.NewClient(col, ibge.WithLocalidadesBaseURL(srv.URL+"/api/v1/localidades"))

	if err := runner.Run(context.Background(), "ibge"); err != nil {
		t.Fatalf("Run ibge error: %v", err)
	}
	if len(store.ufs) != 1 || len(store.municipios) != 1 {
		t.Fatalf("expected 1 UF and 1 municipio, got %d / %d", len(store.ufs), len(store.municipios))
	}
	if store.coletaFinished.Status != "success" || store.coletaFinished.RegistrosGravados != 2 {
		t.Fatalf("unexpected coleta finish: %+v", store.coletaFinished)
	}
}
