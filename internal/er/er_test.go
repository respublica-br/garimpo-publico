package er

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

func TestCompareStrongKeyAndVeto(t *testing.T) {
	m := NewMatcher(nil, "")

	// Valid CPFs equal -> auto_merge
	res := m.Compare(context.Background(),
		PersonRecord{Fonte: "camara", RegistroID: "1", Nome: "Joao Silva", CPF: "52998224725"},
		PersonRecord{Fonte: "tse", RegistroID: "2", Nome: "JOAO DA SILVA", CPF: "529.982.247-25"},
	)
	if res.Decision != DecisionAutoMerge || res.Method != "chave_forte" || res.Score != 1.0 {
		t.Fatalf("expected auto_merge by CPF, got %+v", res)
	}

	// Valid CPFs different -> primary veto reject
	resVeto := m.Compare(context.Background(),
		PersonRecord{Fonte: "camara", RegistroID: "1", Nome: "Joao Silva", CPF: "52998224725"},
		PersonRecord{Fonte: "tse", RegistroID: "2", Nome: "Joao Silva", CPF: "11144477735"},
	)
	if resVeto.Decision != DecisionReject || !resVeto.PrimaryVeto {
		t.Fatalf("expected primary veto reject, got %+v", resVeto)
	}
}

func TestCompareGrayZoneWithOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response":          `{"mesma_pessoa":true,"confianca":0.82,"justificativa":"Mesmo nome, UF e digitos centrais compativeis"}`,
			"prompt_eval_count": 90,
			"eval_count":        20,
		})
	}))
	defer srv.Close()

	m := NewMatcher(ollama.NewClient(srv.URL, nil), "qwen2.5:7b")
	res := m.Compare(context.Background(),
		PersonRecord{Fonte: "senado", RegistroID: "50", Nome: "MARIA OLIVEIRA SOUZA", UF: "PR"},
		PersonRecord{Fonte: "tse", RegistroID: "900", Nome: "MARIA OLIVEIRA SOUZA", UF: "PR", CPFMascarado: "***456789**"},
	)
	if res.Decision != DecisionReview || res.Method != "ollama" || res.LLM == nil || !res.LLM.MesmaPessoa {
		t.Fatalf("expected review with ollama signal, got %+v", res)
	}
}
