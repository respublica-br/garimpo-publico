package camara_test

import (
	"context"
	"errors"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/fontes/camara"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta/coletatest"
)

func TestProposicoesAndVotacoes(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/proposicoes": {
			File:        "testdata/proposicoes_page1.json",
			ContentType: "application/json",
		},
		"/proposicoes-page-2": {
			File:        "testdata/proposicoes_page2.json",
			ContentType: "application/json",
		},
		"/votacoes": {
			File:        "testdata/votacoes_page1.json",
			ContentType: "application/json",
		},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithBaseURL(srv.URL))

	props, pManifests, err := client.Proposicoes(context.Background(), camara.ProposicoesParams{
		Ano:       []int{2023},
		SiglaTipo: []string{"PL", "PEC"},
	})
	if err != nil {
		t.Fatalf("Proposicoes: %v", err)
	}
	if len(props) != 2 || len(pManifests) != 2 {
		t.Fatalf("got %d props, %d manifests; want 2, 2", len(props), len(pManifests))
	}
	if props[0].SiglaTipo != "PL" || props[0].Numero != 100 || props[0].SourceRecord != "2345678" {
		t.Fatalf("unexpected first proposicao: %+v", props[0])
	}
	if props[1].SiglaTipo != "PEC" || props[1].SourceURL != srv.URL+"/proposicoes-page-2" {
		t.Fatalf("unexpected second proposicao: %+v", props[1])
	}

	vots, vManifests, err := client.Votacoes(context.Background(), camara.VotacoesParams{
		DataInicio: "2023-05-01",
		DataFim:    "2023-05-31",
	})
	if err != nil {
		t.Fatalf("Votacoes: %v", err)
	}
	if len(vots) != 1 || len(vManifests) != 1 {
		t.Fatalf("got %d votacoes, %d manifests; want 1, 1", len(vots), len(vManifests))
	}
	if vots[0].ID != "2345678-12" || vots[0].Aprovacao == nil || *vots[0].Aprovacao != 1 {
		t.Fatalf("unexpected votacao: %+v", vots[0])
	}
	if vots[0].SourceRecord != "2345678-12" || vots[0].SourceURL == "" {
		t.Fatalf("unexpected votacao provenance: %+v", vots[0])
	}
}

func TestProposicoesCycleDetection(t *testing.T) {
	srv := coletatest.NewFixtureServer(t, map[string]coletatest.Fixture{
		"/proposicoes": {
			Body: []byte(`{"dados":[{"id":1,"siglaTipo":"PL","numero":1,"ano":2023}],"links":[{"rel":"next","href":"/proposicoes?itens=100"}]}`),
		},
	})

	client := camara.NewClient(newTestColetaClient(t), camara.WithBaseURL(srv.URL))
	_, _, err := client.Proposicoes(context.Background(), camara.ProposicoesParams{})
	if !errors.Is(err, camara.ErrPaginationCycle) {
		t.Fatalf("got err=%v, want ErrPaginationCycle", err)
	}
}
