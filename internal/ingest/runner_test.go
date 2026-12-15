package ingest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/ibge"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
)

type memStore struct {
	db.Store
	coletaFinished db.ColetaFinish
	ufs            []db.UFItem
	municipios     []db.MunicipioItem
	contratacoes   []db.ContratacaoPNCPItem
	itens          []db.ItemPNCPInput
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
func (m *memStore) UpsertContratacoesPNCP(_ context.Context, items []db.ContratacaoPNCPItem) (int64, error) {
	m.contratacoes = append(m.contratacoes, items...)
	return int64(len(items)), nil
}
func (m *memStore) UpsertItensPNCP(_ context.Context, items []db.ItemPNCPInput) (int64, error) {
	m.itens = append(m.itens, items...)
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

// TestRunPNCPWindowParallelDownloads prova que as modalidades e os itens
// sao baixados em paralelo (mais de uma requisicao simultanea observada
// no servidor fake) e que os totais gravados batem com o modo sequencial.
func TestRunPNCPWindowParallelDownloads(t *testing.T) {
	var inflight, maxInflight atomic.Int32
	track := func() func() {
		n := inflight.Add(1)
		for {
			m := maxInflight.Load()
			if n <= m || maxInflight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		return func() { inflight.Add(-1) }
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		done := track()
		defer done()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/contratacoes/publicacao":
			mod := r.URL.Query().Get("codigoModalidadeContratacao")
			_, _ = fmt.Fprintf(w, `{"totalRegistros":1,"totalPaginas":1,"numeroPagina":1,"paginasRestantes":0,"empty":false,"data":[{"numeroControlePNCP":"00394494000136-1-00000%s/2025","anoCompra":2025,"sequencialCompra":1,"objetoCompra":"Objeto %s","modalidadeNome":"Modalidade %s","valorTotalEstimado":100.0,"valorTotalHomologado":90.0,"orgaoEntidade":{"cnpj":"00394494000136","razaoSocial":"Uniao Federal"},"unidadeOrgao":{"codigoIbge":"4300108","ufSigla":"RS"}}]}`,
				mod, mod, mod)
		case strings.HasSuffix(r.URL.Path, "/itens/quantidade"):
			_, _ = w.Write([]byte("1"))
		case strings.HasSuffix(r.URL.Path, "/itens"):
			_, _ = w.Write([]byte(`[{"numeroItem":1,"descricao":"Item 1","materialOuServico":"M","quantidade":2.0,"unidadeMedida":"UN","valorUnitarioEstimado":10.0,"valorTotal":20.0}]`))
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
	runner.pncpClient = pncp.NewClient(col, pncp.WithConsultaBaseURL(srv.URL), pncp.WithPNCPBaseURL(srv.URL))

	if err := runner.Run(context.Background(), "pncp"); err != nil {
		t.Fatalf("Run pncp error: %v", err)
	}
	// 8 modalidades x 1 contratacao homologada cada, 1 item por contratacao.
	if len(store.contratacoes) != 8 || len(store.itens) != 8 {
		t.Fatalf("expected 8 contratacoes/8 itens, got %d/%d", len(store.contratacoes), len(store.itens))
	}
	if store.coletaFinished.Status != "success" || store.coletaFinished.RegistrosLidos != 8 || store.coletaFinished.RegistrosGravados != 16 {
		t.Fatalf("unexpected coleta finish: %+v", store.coletaFinished)
	}
	if got := maxInflight.Load(); got < 2 {
		t.Fatalf("downloads nao foram paralelos: max em voo = %d", got)
	}
}
