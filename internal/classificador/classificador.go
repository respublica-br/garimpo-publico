package classificador

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

// CandidateStore retrieves official CATMAT/CATSER candidates from the database.
type CandidateStore interface {
	SearchCatalogoLexico(ctx context.Context, tipo, query string, limit int) ([]db.CatalogoItem, error)
}

// Prediction represents one ranked CATMAT/CATSER suggestion.
type Prediction struct {
	Tipo          string  `json:"tipo"`
	Codigo        string  `json:"codigo"`
	Descricao     string  `json:"descricao"`
	Confianca     float64 `json:"confianca"`
	Justificativa string  `json:"justificativa,omitempty"`
}

// ClassifyResult returns top-3 official candidates plus method and token cost.
type ClassifyResult struct {
	Query        string       `json:"query"`
	Tipo         string       `json:"tipo"`
	Metodo       string       `json:"metodo"`
	Sugestoes    []Prediction `json:"sugestoes"`
	TokensUsados int          `json:"tokens_usados"`
}

// Classifier implements the Licitei-inspired cascade: lexical lookup -> local Ollama rerank.
type Classifier struct {
	store     CandidateStore
	ollama    *ollama.Client
	chatModel string
}

// NewClassifier creates a CATMAT/CATSER cascade classifier.
func NewClassifier(store CandidateStore, ollamaClient *ollama.Client, chatModel string) *Classifier {
	return &Classifier{
		store:     store,
		ollama:    ollamaClient,
		chatModel: chatModel,
	}
}

// Classify returns up to 3 grounded CATMAT/CATSER suggestions for a procurement item description.
func (c *Classifier) Classify(ctx context.Context, tipo, descricao string) (ClassifyResult, error) {
	q := strings.TrimSpace(descricao)
	if q == "" {
		return ClassifyResult{}, fmt.Errorf("descricao vazia")
	}
	tipo = strings.ToUpper(strings.TrimSpace(tipo))
	res := ClassifyResult{Query: q, Tipo: tipo}

	candidates, err := c.store.SearchCatalogoLexico(ctx, tipo, q, 15)
	if err != nil {
		return res, err
	}
	if len(candidates) == 0 {
		res.Metodo = "sem_candidatos"
		return res, nil
	}

	// Fast deterministic path when top lexical candidate is clearly dominant.
	top1 := candidates[0]
	margin := top1.Score
	if len(candidates) > 1 {
		margin = top1.Score - candidates[1].Score
	}
	if top1.Score >= 0.85 && margin >= 0.15 {
		res.Metodo = "lexico"
		res.Sugestoes = toPredictions(candidates, 3)
		return res, nil
	}

	// Ambiguous case: ask local Ollama to pick only among grounded official candidates.
	if c.ollama != nil && c.chatModel != "" {
		validByCode := make(map[string]db.CatalogoItem, len(candidates))
		var sb strings.Builder
		for i, cand := range candidates {
			key := cand.Tipo + ":" + cand.Codigo
			validByCode[cand.Codigo] = cand
			validByCode[key] = cand
			fmt.Fprintf(&sb, "%d) [%s %s] %s\n", i+1, cand.Tipo, cand.Codigo, cand.Descricao)
		}

		prompt := fmt.Sprintf(
			"Item da licitacao: %q\n\nCandidatos oficiais:\n%s\nEscolha os 3 melhores codigos EXISTENTES acima e responda em JSON: {\"top3\": [{\"codigo\": \"...\", \"confianca\": 0..1, \"justificativa\": \"...\"}]}.",
			q, sb.String(),
		)
		var llmOut struct {
			Top3 []struct {
				Codigo        string  `json:"codigo"`
				Confianca     float64 `json:"confianca"`
				Justificativa string  `json:"justificativa"`
			} `json:"top3"`
		}
		ollResp, ollErr := c.ollama.GenerateJSON(ctx, ollama.GenerateRequest{
			Tarefa:         "classificar_catalogo",
			Model:          c.chatModel,
			System:         "Voce classifica itens de licitacao brasileira no catalogo CATMAT/CATSER. Nunca invente codigo: use exclusivamente codigos listados nos candidatos.",
			Prompt:         prompt,
			Temperature:    0.0,
			ReferenciaTipo: "catalogo_query",
			ReferenciaID:   truncate(q, 80),
		}, &llmOut)
		if ollErr == nil {
			res.TokensUsados = ollResp.TotalTokens
			var grounded []Prediction
			for _, pick := range llmOut.Top3 {
				if item, ok := validByCode[strings.TrimSpace(pick.Codigo)]; ok {
					grounded = append(grounded, Prediction{
						Tipo:          item.Tipo,
						Codigo:        item.Codigo,
						Descricao:     item.Descricao,
						Confianca:     pick.Confianca,
						Justificativa: pick.Justificativa,
					})
				}
			}
			if len(grounded) > 0 {
				res.Metodo = "ollama"
				res.Sugestoes = grounded
				return res, nil
			}
		}
	}

	res.Metodo = "lexico_fallback"
	res.Sugestoes = toPredictions(candidates, 3)
	return res, nil
}

func toPredictions(items []db.CatalogoItem, max int) []Prediction {
	if len(items) < max {
		max = len(items)
	}
	out := make([]Prediction, 0, max)
	for i := 0; i < max; i++ {
		out = append(out, Prediction{
			Tipo:      items[i].Tipo,
			Codigo:    items[i].Codigo,
			Descricao: items[i].Descricao,
			Confianca: items[i].Score,
		})
	}
	return out
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

var _ = json.Marshal
