package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/db"
)

// MetricsRecorder persists token/latency telemetry for every Ollama execution.
type MetricsRecorder interface {
	RecordIAExecucao(ctx context.Context, in db.IAExecucaoInput) error
}

// Client talks to a local Ollama daemon over HTTP and records token telemetry.
type Client struct {
	baseURL    string
	httpClient *http.Client
	recorder   MetricsRecorder
}

// NewClient creates an Ollama HTTP client.
func NewClient(baseURL string, recorder MetricsRecorder) *Client {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 90 * time.Second,
		},
		recorder: recorder,
	}
}

// HealthStatus summarizes Ollama availability and installed models.
type HealthStatus struct {
	Available bool     `json:"available"`
	Models    []string `json:"models,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// Health checks GET /api/tags on the local Ollama server.
func (c *Client) Health(ctx context.Context) HealthStatus {
	if c == nil {
		return HealthStatus{Available: false, Error: "ollama client not configured"}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return HealthStatus{Available: false, Error: err.Error()}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return HealthStatus{Available: false, Error: err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return HealthStatus{Available: false, Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	var payload struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return HealthStatus{Available: false, Error: err.Error()}
	}
	models := make([]string, 0, len(payload.Models))
	for _, m := range payload.Models {
		models = append(models, m.Name)
	}
	return HealthStatus{Available: true, Models: models}
}

// GenerateRequest configures a structured JSON generation call.
type GenerateRequest struct {
	Tarefa         string
	Model          string
	System         string
	Prompt         string
	Temperature    float64
	ReferenciaTipo string
	ReferenciaID   string
}

// GenerateResponse contains the raw/validated JSON response and token telemetry.
type GenerateResponse struct {
	Raw              string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	DuracaoMs        int64
	TokPerSec        float64
}

type apiGenerateReq struct {
	Model   string         `json:"model"`
	System  string         `json:"system,omitempty"`
	Prompt  string         `json:"prompt"`
	Format  string         `json:"format"`
	Stream  bool           `json:"stream"`
	Options map[string]any `json:"options,omitempty"`
}

type apiGenerateResp struct {
	Response        string `json:"response"`
	PromptEvalCount int    `json:"prompt_eval_count"`
	EvalCount       int    `json:"eval_count"`
	EvalDuration    int64  `json:"eval_duration"`
	TotalDuration   int64  `json:"total_duration"`
	Error           string `json:"error"`
}

// GenerateJSON invokes Ollama with format=json, unmarshals into out, and logs telemetry.
func (c *Client) GenerateJSON(ctx context.Context, req GenerateRequest, out any) (GenerateResponse, error) {
	if c == nil {
		return GenerateResponse{}, fmt.Errorf("ollama client is nil")
	}
	start := time.Now()
	bodyBytes, err := json.Marshal(apiGenerateReq{
		Model:  req.Model,
		System: req.System,
		Prompt: req.Prompt,
		Format: "json",
		Stream: false,
		Options: map[string]any{
			"temperature": req.Temperature,
		},
	})
	if err != nil {
		return GenerateResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/generate", bytes.NewReader(bodyBytes))
	if err != nil {
		return GenerateResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		c.record(ctx, req, GenerateResponse{DuracaoMs: time.Since(start).Milliseconds()}, false, err.Error())
		return GenerateResponse{}, err
	}
	defer resp.Body.Close()

	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		c.record(ctx, req, GenerateResponse{DuracaoMs: time.Since(start).Milliseconds()}, false, err.Error())
		return GenerateResponse{}, err
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("ollama HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawBody)))
		c.record(ctx, req, GenerateResponse{DuracaoMs: time.Since(start).Milliseconds()}, false, errMsg)
		return GenerateResponse{}, fmt.Errorf("%s", errMsg)
	}

	var apiResp apiGenerateResp
	if err := json.Unmarshal(rawBody, &apiResp); err != nil {
		c.record(ctx, req, GenerateResponse{DuracaoMs: time.Since(start).Milliseconds()}, false, err.Error())
		return GenerateResponse{}, err
	}
	if apiResp.Error != "" {
		c.record(ctx, req, GenerateResponse{DuracaoMs: time.Since(start).Milliseconds()}, false, apiResp.Error)
		return GenerateResponse{}, fmt.Errorf("ollama error: %s", apiResp.Error)
	}

	durMs := time.Since(start).Milliseconds()
	if apiResp.TotalDuration > 0 {
		durMs = apiResp.TotalDuration / int64(time.Millisecond)
	}
	var tokPerSec float64
	if apiResp.EvalDuration > 0 && apiResp.EvalCount > 0 {
		tokPerSec = float64(apiResp.EvalCount) / (float64(apiResp.EvalDuration) / float64(time.Second))
	}

	cleaned := stripJSONFences(apiResp.Response)
	res := GenerateResponse{
		Raw:              cleaned,
		PromptTokens:     apiResp.PromptEvalCount,
		CompletionTokens: apiResp.EvalCount,
		TotalTokens:      apiResp.PromptEvalCount + apiResp.EvalCount,
		DuracaoMs:        durMs,
		TokPerSec:        tokPerSec,
	}

	if err := json.Unmarshal([]byte(cleaned), out); err != nil {
		c.record(ctx, req, res, false, fmt.Sprintf("invalid json: %v", err))
		return res, fmt.Errorf("ollama returned invalid json: %w", err)
	}

	c.record(ctx, req, res, true, "")
	return res, nil
}

// Embed calls POST /api/embed for vector generation (e.g., bge-m3).
func (c *Client) Embed(ctx context.Context, model string, inputs []string) ([][]float32, error) {
	if c == nil {
		return nil, fmt.Errorf("ollama client is nil")
	}
	if len(inputs) == 0 {
		return nil, nil
	}
	payload, err := json.Marshal(map[string]any{
		"model": model,
		"input": inputs,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/embed", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ollama embed HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Embeddings, nil
}

func (c *Client) record(ctx context.Context, req GenerateRequest, res GenerateResponse, parseOK bool, errMsg string) {
	if c.recorder == nil {
		return
	}
	_ = c.recorder.RecordIAExecucao(ctx, db.IAExecucaoInput{
		Tarefa:           req.Tarefa,
		Provedor:         "ollama",
		Modelo:           req.Model,
		PromptTokens:     res.PromptTokens,
		CompletionTokens: res.CompletionTokens,
		TotalTokens:      res.TotalTokens,
		DuracaoMs:        res.DuracaoMs,
		TokPerSec:        res.TokPerSec,
		ParseOK:          parseOK,
		Erro:             errMsg,
		ReferenciaTipo:   req.ReferenciaTipo,
		ReferenciaID:     req.ReferenciaID,
	})
}

func stripJSONFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.IndexByte(s, '\n'); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	return s
}
