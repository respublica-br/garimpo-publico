package er

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

// Decision represents the cascade output for a candidate pair.
type Decision string

const (
	DecisionAutoMerge Decision = "auto_merge"
	DecisionReview    Decision = "review"
	DecisionReject    Decision = "reject"
)

// PersonRecord holds minimal public attributes from Câmara, Senado, TSE, or RFB QSA.
type PersonRecord struct {
	Fonte          string `json:"fonte"`
	RegistroID     string `json:"registro_id"`
	Nome           string `json:"nome"`
	CPF            string `json:"cpf,omitempty"`
	CPFMascarado   string `json:"cpf_mascarado,omitempty"`
	DataNascimento string `json:"data_nascimento,omitempty"`
	UF             string `json:"uf,omitempty"`
	Municipio      string `json:"municipio,omitempty"`
	Partido        string `json:"partido,omitempty"`
}

// LLMJudgement captures structured Ollama output for ambiguous pairs.
type LLMJudgement struct {
	MesmaPessoa   bool    `json:"mesma_pessoa"`
	Confianca     float64 `json:"confianca"`
	Justificativa string  `json:"justificativa"`
}

// MatchResult describes the deterministic + optional LLM decision with provenance.
type MatchResult struct {
	Decision    Decision       `json:"decision"`
	Method      string         `json:"method"`
	Score       float64        `json:"score"`
	PrimaryVeto bool           `json:"primary_veto"`
	VetoReason  string         `json:"veto_reason,omitempty"`
	Signals     map[string]any `json:"signals"`
	LLM         *LLMJudgement  `json:"llm,omitempty"`
}

// Matcher resolves person records in cascade: strong key -> deterministic score -> Ollama on gray zone.
type Matcher struct {
	ollama    *ollama.Client
	chatModel string
}

// NewMatcher creates a cascade entity-resolution matcher.
func NewMatcher(ollamaClient *ollama.Client, chatModel string) *Matcher {
	return &Matcher{
		ollama:    ollamaClient,
		chatModel: chatModel,
	}
}

// Compare evaluates whether two PersonRecords represent the same natural person.
func (m *Matcher) Compare(ctx context.Context, a, b PersonRecord) MatchResult {
	signals := map[string]any{}

	// 1. Strong key check: validated full CPF.
	cpfA, errA := identificadores.ParseCPF(a.CPF)
	cpfB, errB := identificadores.ParseCPF(b.CPF)
	if errA == nil && errB == nil {
		if cpfA.String() == cpfB.String() {
			signals["cpf_match"] = true
			return MatchResult{
				Decision: DecisionAutoMerge,
				Method:   "chave_forte",
				Score:    1.0,
				Signals:  signals,
			}
		}
		signals["cpf_conflict"] = true
		return MatchResult{
			Decision:    DecisionReject,
			Method:      "chave_forte",
			Score:       0.0,
			PrimaryVeto: true,
			VetoReason:  "CPFs validados distintos em fonte primaria",
			Signals:     signals,
		}
	}

	// 2. Primary source veto: birth date conflict.
	dobA := strings.TrimSpace(a.DataNascimento)
	dobB := strings.TrimSpace(b.DataNascimento)
	if dobA != "" && dobB != "" && dobA != dobB {
		signals["dob_conflict"] = true
		return MatchResult{
			Decision:    DecisionReject,
			Method:      "deterministico",
			Score:       0.0,
			PrimaryVeto: true,
			VetoReason:  "datas de nascimento divergentes",
			Signals:     signals,
		}
	}

	// 3. Deterministic scoring.
	nameA := identificadores.NormalizeName(a.Nome)
	nameB := identificadores.NormalizeName(b.Nome)
	nameSim := tokenJaccard(nameA, nameB)
	signals["name_similarity"] = nameSim

	score := nameSim * 0.55

	if dobA != "" && dobB != "" && dobA == dobB {
		signals["dob_match"] = true
		score += 0.25
	}
	if midA, okA := maskedMiddle6(a.CPFMascarado, cpfA.String()); okA {
		if midB, okB := maskedMiddle6(b.CPFMascarado, cpfB.String()); okB {
			if midA != midB {
				signals["masked_cpf_conflict"] = true
				return MatchResult{
					Decision:    DecisionReject,
					Method:      "deterministico",
					Score:       0.0,
					PrimaryVeto: true,
					VetoReason:  "digitos centrais do CPF mascarado divergem",
					Signals:     signals,
				}
			}
			signals["masked_cpf_match"] = true
			score += 0.25
		}
	}
	if a.UF != "" && b.UF != "" && strings.EqualFold(strings.TrimSpace(a.UF), strings.TrimSpace(b.UF)) {
		signals["uf_match"] = true
		score += 0.10
	}
	if score > 0.99 {
		score = 0.99
	}

	if score < 0.55 {
		return MatchResult{
			Decision: DecisionReject,
			Method:   "deterministico",
			Score:    score,
			Signals:  signals,
		}
	}

	// Gray zone or high-probability without strong key: never auto-merge natural person without CPF;
	// consult Ollama when available as an additional signal and queue for human review.
	res := MatchResult{
		Decision: DecisionReview,
		Method:   "deterministico",
		Score:    score,
		Signals:  signals,
	}

	if m != nil && m.ollama != nil && m.chatModel != "" && score < 0.90 {
		prompt := fmt.Sprintf(
			"Compare os dois registros publicos abaixo e responda em JSON {\"mesma_pessoa\": bool, \"confianca\": 0..1, \"justificativa\": string}.\nRegistro A: %s\nRegistro B: %s",
			mustJSON(a), mustJSON(b),
		)
		var llmOut LLMJudgement
		_, err := m.ollama.GenerateJSON(ctx, ollama.GenerateRequest{
			Tarefa:         "er_pessoa",
			Model:          m.chatModel,
			System:         "Voce e um auditor de dados publicos. Nunca invente fatos nao presentes nos registros. Se houver duvida ou homonimo possivel, responda mesma_pessoa=false.",
			Prompt:         prompt,
			Temperature:    0.0,
			ReferenciaTipo: "pessoa_pair",
			ReferenciaID:   a.Fonte + ":" + a.RegistroID + "|" + b.Fonte + ":" + b.RegistroID,
		}, &llmOut)
		if err == nil {
			res.Method = "ollama"
			res.LLM = &llmOut
		}
	}

	return res
}

func maskedMiddle6(masked, fullDigits string) (string, bool) {
	if len(fullDigits) == 11 {
		return fullDigits[3:9], true
	}
	var digits strings.Builder
	for _, r := range masked {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	if len(s) == 6 {
		return s, true
	}
	if len(s) == 11 {
		return s[3:9], true
	}
	return "", false
}

func tokenJaccard(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if a == b {
		return 1
	}
	ta := strings.Fields(a)
	tb := strings.Fields(b)
	setA := make(map[string]struct{}, len(ta))
	for _, t := range ta {
		setA[t] = struct{}{}
	}
	setB := make(map[string]struct{}, len(tb))
	for _, t := range tb {
		setB[t] = struct{}{}
	}
	inter := 0
	for t := range setA {
		if _, ok := setB[t]; ok {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
