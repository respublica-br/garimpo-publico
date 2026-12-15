package web

import (
	"bytes"
	"strings"
	"testing"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

func TestRenderDashboardAndSVGCharts(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	var buf bytes.Buffer
	err = r.RenderDashboard(&buf, DashboardData{
		Stats: db.DBStats{
			DatabaseBytes:    25 * 1024 * 1024,
			Municipios:       5570,
			Empresas:         1200,
			CatalogoCompras:  800,
			ContratacoesPNCP: 150,
		},
		IAMetrics: db.IAMetrics{
			Days:          14,
			TotalChamadas: 3,
			TotalTokens:   450,
			AvgTokPerSec:  32.5,
			ParseOKRate:   1.0,
			PorDia: []db.IADailyStat{
				{Dia: "2026-12-14", Chamadas: 3, TotalTokens: 450},
			},
			PorTarefa: []db.IATaskStat{
				{Tarefa: "classificar_catalogo", Chamadas: 3, TotalTokens: 450, AvgTokPerSec: 32.5, ParseOKRate: 1.0},
			},
		},
		Ollama: ollama.HealthStatus{Available: true, Models: []string{"qwen2.5:7b"}},
	})
	if err != nil {
		t.Fatalf("RenderDashboard: %v", err)
	}

	out := buf.String()
	for _, want := range []string{"Garimpo Publico", "25.0 MB", "<svg", "5.570", "450", "classificar_catalogo"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in rendered dashboard HTML", want)
		}
	}

	if got := FormatBRL(123456789); got != "R$ 1.234.567,89" {
		t.Fatalf("unexpected FormatBRL: %q", got)
	}
	if got := Initials("Arthur Lira"); got != "AL" {
		t.Fatalf("unexpected Initials: %q", got)
	}
}
