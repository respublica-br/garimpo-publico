package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/db"
)

type stubRecorder struct {
	items []db.IAExecucaoInput
}

func (s *stubRecorder) RecordIAExecucao(_ context.Context, in db.IAExecucaoInput) error {
	s.items = append(s.items, in)
	return nil
}

func TestHealthAndGenerateJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": []map[string]string{{"name": "qwen2.5:7b"}, {"name": "bge-m3"}},
			})
		case "/api/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"response":          "```json\n{\"ok\":true,\"motivo\":\"mesma pessoa\"}\n```",
				"prompt_eval_count": 120,
				"eval_count":        24,
				"eval_duration":     1_000_000_000,
				"total_duration":    1_200_000_000,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rec := &stubRecorder{}
	client := NewClient(srv.URL, rec)

	h := client.Health(context.Background())
	if !h.Available || len(h.Models) != 2 {
		t.Fatalf("unexpected health: %+v", h)
	}

	var out struct {
		OK     bool   `json:"ok"`
		Motivo string `json:"motivo"`
	}
	res, err := client.GenerateJSON(context.Background(), GenerateRequest{
		Tarefa: "er_match",
		Model:  "qwen2.5:7b",
		Prompt: "teste",
	}, &out)
	if err != nil {
		t.Fatalf("GenerateJSON error: %v", err)
	}
	if !out.OK || res.TotalTokens != 144 || res.TokPerSec < 23.9 {
		t.Fatalf("unexpected response: out=%+v res=%+v", out, res)
	}
	if len(rec.items) != 1 || !rec.items[0].ParseOK || rec.items[0].TotalTokens != 144 {
		t.Fatalf("telemetry not recorded properly: %+v", rec.items)
	}
}

func TestGenerateJSONInvalidLogsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response":          "nao e json",
			"prompt_eval_count": 50,
			"eval_count":        10,
		})
	}))
	defer srv.Close()

	rec := &stubRecorder{}
	client := NewClient(srv.URL, rec)

	var out map[string]any
	_, err := client.GenerateJSON(context.Background(), GenerateRequest{
		Tarefa: "catmat",
		Model:  "qwen2.5:7b",
		Prompt: "teste",
	}, &out)
	if err == nil {
		t.Fatal("expected error for invalid json")
	}
	if len(rec.items) != 1 || rec.items[0].ParseOK {
		t.Fatalf("expected parse_ok=false telemetry, got %+v", rec.items)
	}
}
