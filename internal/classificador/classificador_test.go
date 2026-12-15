package classificador

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

type stubStore struct {
	items []db.CatalogoItem
}

func (s *stubStore) SearchCatalogoLexico(_ context.Context, _, _ string, _ int) ([]db.CatalogoItem, error) {
	return s.items, nil
}

func TestClassifyLexicalFastPath(t *testing.T) {
	c := NewClassifier(&stubStore{items: []db.CatalogoItem{
		{Tipo: "CATMAT", Codigo: "461510", Descricao: "Papel A4 75g branco", Score: 0.92},
		{Tipo: "CATMAT", Codigo: "461511", Descricao: "Papel A3 75g", Score: 0.50},
	}}, nil, "")

	res, err := c.Classify(context.Background(), "CATMAT", "Papel A4 75g")
	if err != nil {
		t.Fatalf("Classify error: %v", err)
	}
	if res.Metodo != "lexico" || len(res.Sugestoes) != 2 || res.Sugestoes[0].Codigo != "461510" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestClassifyOllamaGroundedRejectsHallucinatedCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response":          `{"top3":[{"codigo":"999999","confianca":0.99,"justificativa":"inventado"},{"codigo":"150120","confianca":0.87,"justificativa":"correto"}]}`,
			"prompt_eval_count": 100,
			"eval_count":        35,
		})
	}))
	defer srv.Close()

	c := NewClassifier(&stubStore{items: []db.CatalogoItem{
		{Tipo: "CATMAT", Codigo: "150120", Descricao: "Caneta esferografica azul", Score: 0.55},
		{Tipo: "CATMAT", Codigo: "150121", Descricao: "Caneta marca texto", Score: 0.52},
	}}, ollama.NewClient(srv.URL, nil), "qwen2.5:7b")

	res, err := c.Classify(context.Background(), "CATMAT", "Caneta azul ponta media")
	if err != nil {
		t.Fatalf("Classify error: %v", err)
	}
	if res.Metodo != "ollama" || len(res.Sugestoes) != 1 || res.Sugestoes[0].Codigo != "150120" || res.TokensUsados != 135 {
		t.Fatalf("unexpected grounded result: %+v", res)
	}
}
