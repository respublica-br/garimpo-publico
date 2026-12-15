package cienciacultura

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func newTestColetaClient(t *testing.T) *coleta.Client {
	t.Helper()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(t.TempDir()),
		coleta.WithMaxAttempts(2),
		coleta.WithBaseDelay(time.Millisecond),
		coleta.WithMaxDelay(2*time.Millisecond),
	)
	if err != nil {
		t.Fatalf("coleta.NewClient failed: %v", err)
	}
	return hc
}

func TestSALICProjetosPaginationAndProvenance(t *testing.T) {
	var serverURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/projetos":
			offset := r.URL.Query().Get("offset")
			if r.URL.Query().Get("UF") != "SP" {
				t.Errorf("expected UF=SP, got %q", r.URL.Query().Get("UF"))
			}
			if offset == "" || offset == "0" {
				_, _ = w.Write([]byte(`{
					"total": 3,
					"count": 2,
					"_links": {
						"self": "` + serverURL + `/v1/projetos?UF=SP&limit=2",
						"next": {"href": "/v1/projetos?UF=SP&limit=2&offset=2"}
					},
					"_embedded": {
						"projetos": [
							{
								"PRONAC": "240001",
								"nome": "Mostra Cultural Paulista",
								"proponente": "Instituto Paulista",
								"cgccpf": "12.345.678/0001-90",
								"UF": "sp",
								"municipio": "São Paulo",
								"area": "Artes Cênicas",
								"segmento": "Teatro",
								"mecanismo": "Incentivo a Projetos Culturais",
								"enquadramento": "Artigo 18",
								"situacao": "Autorizado a captar",
								"ano_projeto": "2024",
								"data_inicio": "2024-03-01",
								"data_termino": "2024-12-31",
								"valor_solicitado": 500000.50,
								"valor_aprovado": "450.000,25",
								"valor_captado": 120000.10,
								"valor_projeto": 450000.25,
								"valor_proposta": "500000.50"
							},
							{
								"PRONAC": "240002",
								"nome": "Festival do Interior",
								"proponente": "Associação Cultural",
								"cgccpf": "98765432000111",
								"UF": "SP",
								"municipio": "Campinas",
								"ano_projeto": 2024,
								"valor_solicitado": 100000,
								"valor_aprovado": 80000,
								"valor_captado": 0
							}
						]
					}
				}`))
				return
			}
			if offset == "2" {
				_, _ = w.Write([]byte(`{
					"total": 3,
					"count": 1,
					"_links": {
						"self": "` + serverURL + `/v1/projetos?UF=SP&limit=2&offset=2"
					},
					"_embedded": {
						"projetos": [
							{
								"PRONAC": "240003",
								"nome": "Orquestra Jovem",
								"proponente": "Fundação Música",
								"cgccpf": "11222333000144",
								"UF": "SP",
								"municipio": "Santos",
								"ano_projeto": 2024,
								"valor_solicitado": 300000.00,
								"valor_aprovado": 250000.00,
								"valor_captado": 250000.00
							}
						]
					}
				}`))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	serverURL = srv.URL

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithBaseURL(srv.URL+"/v1"))

	res, err := client.Projetos(context.Background(), ProjetosQuery{
		UF:    "sp",
		Limit: 2,
	})
	if err != nil {
		t.Fatalf("Projetos failed: %v", err)
	}
	if res.Total != 3 {
		t.Fatalf("Total = %d, want 3", res.Total)
	}
	if len(res.Projetos) != 3 {
		t.Fatalf("len(Projetos) = %d, want 3", len(res.Projetos))
	}
	if len(res.Manifests) != 2 {
		t.Fatalf("len(Manifests) = %d, want 2", len(res.Manifests))
	}

	p0 := res.Projetos[0]
	if p0.PRONAC != "240001" || p0.CGCCPF != "12345678000190" || p0.UF != "SP" {
		t.Fatalf("unexpected project[0]: %+v", p0)
	}
	if p0.AnoProjeto != 2024 {
		t.Fatalf("AnoProjeto = %d, want 2024", p0.AnoProjeto)
	}
	if p0.ValorSolicitadoCents != 50000050 {
		t.Fatalf("ValorSolicitadoCents = %d, want 50000050", p0.ValorSolicitadoCents)
	}
	if p0.ValorAprovadoCents != 45000025 {
		t.Fatalf("ValorAprovadoCents = %d, want 45000025", p0.ValorAprovadoCents)
	}
	if p0.ValorCaptadoCents != 12000010 {
		t.Fatalf("ValorCaptadoCents = %d, want 12000010", p0.ValorCaptadoCents)
	}
	if p0.Proveniencia.Fonte != string(FonteSALIC) || p0.Proveniencia.Manifest == nil || p0.Proveniencia.Manifest.SHA256 == "" {
		t.Fatalf("missing provenance on project[0]: %+v", p0.Proveniencia)
	}
	if res.Projetos[2].Proveniencia.Manifest.URL == p0.Proveniencia.Manifest.URL {
		t.Fatalf("expected different page manifest URLs for page 1 and page 2")
	}
}

func TestSALICIncentivadoresOffsetFallbackAndSingleProjeto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/incentivadores":
			// Simulate API without _links.next, relying on total + offset + count
			if r.URL.Query().Get("offset") == "" {
				_, _ = w.Write([]byte(`{
					"total": 2,
					"count": 1,
					"_links": {},
					"_embedded": {
						"incentivadores": [
							{
								"cgccpf": "00.000.000/0001-91",
								"nome": "Banco Exemplo S.A.",
								"tipo_pessoa": "Juridica",
								"UF": "rj",
								"municipio": "Rio de Janeiro",
								"responsavel": "Maria Silva",
								"total_doado": 1500000.75
							}
						]
					}
				}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"total": 2,
				"count": 1,
				"_links": {},
				"_embedded": {
					"incentivadores": [
						{
							"cgccpf": "123.456.789-01",
							"nome": "João Incentivador",
							"tipo_pessoa": "Fisica",
							"UF": "MG",
							"municipio": "Belo Horizonte",
							"total_doado": "2.500,00"
						}
					]
				}
			}`))
		case "/v1/projetos/240099":
			_, _ = w.Write([]byte(`{
				"PRONAC": "240099",
				"nome": "Museu Aberto",
				"UF": "BA",
				"ano_projeto": 2024,
				"valor_aprovado": 90000.50,
				"valor_captado": 45000.25
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	hc := newTestColetaClient(t)
	client := NewClient(hc, WithSALICBaseURL(srv.URL+"/v1"))

	res, err := client.Incentivadores(context.Background(), IncentivadoresQuery{Limit: 1})
	if err != nil {
		t.Fatalf("Incentivadores failed: %v", err)
	}
	if len(res.Incentivadores) != 2 || len(res.Manifests) != 2 {
		t.Fatalf("got %d incentivadores across %d manifests, want 2 and 2", len(res.Incentivadores), len(res.Manifests))
	}
	if res.Incentivadores[0].TotalDoadoCents != 150000075 || res.Incentivadores[0].TipoPessoa != "juridica" {
		t.Fatalf("unexpected incentivador[0]: %+v", res.Incentivadores[0])
	}
	if res.Incentivadores[1].CGCCPF != "12345678901" || res.Incentivadores[1].TotalDoadoCents != 250000 {
		t.Fatalf("unexpected incentivador[1]: %+v", res.Incentivadores[1])
	}

	proj, manifest, err := client.Projeto(context.Background(), "240099")
	if err != nil {
		t.Fatalf("Projeto failed: %v", err)
	}
	if proj.PRONAC != "240099" || proj.ValorAprovadoCents != 9000050 || proj.ValorCaptadoCents != 4500025 {
		t.Fatalf("unexpected single project: %+v", proj)
	}
	if manifest.SHA256 == "" || proj.Proveniencia.Manifest == nil {
		t.Fatalf("expected manifest on single project")
	}
}

func TestSALICPaginationCycleAndErrors(t *testing.T) {
	t.Run("pagination cycle", func(t *testing.T) {
		var srvURL string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"total": 2,
				"_links": {"next": "` + srvURL + `/v1/projetos?limit=100"},
				"_embedded": {"projetos": [{"PRONAC": "1", "nome": "Loop"}]}
			}`))
		}))
		defer srv.Close()
		srvURL = srv.URL

		client := NewClient(newTestColetaClient(t), WithBaseURL(srv.URL+"/v1"))
		_, err := client.Projetos(context.Background(), ProjetosQuery{})
		if !errors.Is(err, ErrPaginationCycle) {
			t.Fatalf("expected ErrPaginationCycle, got %v", err)
		}
	})

	t.Run("not found and html rejection via coletatest", func(t *testing.T) {
		srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
			"/v1/projetos": {
				Status:      http.StatusOK,
				ContentType: "text/html",
				Body:        []byte("<!doctype html><html><body>WAF block</body></html>"),
			},
		})
		client := NewClient(newTestColetaClient(t), WithBaseURL(srv.URL+"/v1"))

		if _, err := client.Projetos(context.Background(), ProjetosQuery{}); !errors.Is(err, coleta.ErrUnexpectedHTML) {
			t.Fatalf("expected ErrUnexpectedHTML, got %v", err)
		}

		if _, _, err := client.Projeto(context.Background(), "999999"); !errors.Is(err, ErrPackageUnavailable) || !coleta.IsNotFound(err) {
			t.Fatalf("expected ErrPackageUnavailable wrapping 404, got %v", err)
		}
	})

	t.Run("nil client and invalid params", func(t *testing.T) {
		var nilClient *Client
		if _, err := nilClient.Projetos(context.Background(), ProjetosQuery{}); !errors.Is(err, ErrNilClient) {
			t.Fatalf("expected ErrNilClient, got %v", err)
		}

		client := NewClient(newTestColetaClient(t))
		if _, err := client.StreamProjetos(context.Background(), ProjetosQuery{}, nil); !errors.Is(err, ErrInvalidParams) {
			t.Fatalf("expected ErrInvalidParams for nil callback, got %v", err)
		}
		if _, err := client.Projetos(context.Background(), ProjetosQuery{Limit: -1}); !errors.Is(err, ErrInvalidParams) {
			t.Fatalf("expected ErrInvalidParams for negative limit, got %v", err)
		}
	})
}
