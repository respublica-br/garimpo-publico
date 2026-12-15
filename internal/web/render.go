package web

import (
	"embed"
	"fmt"
	"html"
	"html/template"
	"io"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/classificador"
	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/ingest"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

//go:embed templates/*.html
var templateFS embed.FS

// Renderer compiles and renders embedded server-side HTML templates and SVG charts.
type Renderer struct {
	pages map[string]*template.Template
}

// NewRenderer parses all embedded templates.
func NewRenderer() (*Renderer, error) {
	funcs := template.FuncMap{
		"mul100": func(v float64) float64 { return v * 100 },
		"formatInt": func(n int64) string {
			s := fmt.Sprintf("%d", n)
			if len(s) <= 3 {
				return s
			}
			var out []byte
			for i, c := range s {
				if i > 0 && (len(s)-i)%3 == 0 {
					out = append(out, '.')
				}
				out = append(out, byte(c))
			}
			return string(out)
		},
		"formatBRL": FormatBRL,
		"initials":  Initials,
		"digitsOnly": func(s string) string {
			var sb strings.Builder
			for _, r := range s {
				if r >= '0' && r <= '9' {
					sb.WriteRune(r)
				}
			}
			return sb.String()
		},
		"formatDuration": func(ms int64) string {
			if ms < 1000 {
				return fmt.Sprintf("%d ms", ms)
			}
			sec := float64(ms) / 1000.0
			if sec < 60 {
				return fmt.Sprintf("%.1f s", sec)
			}
			return fmt.Sprintf("%.1f min", sec/60.0)
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int {
			if a < b {
				return 0
			}
			return a - b
		},
	}

	pageNames := []string{
		"overview.html",
		"dashboard.html",
		"coletas.html",
		"busca.html",
		"dados.html",
		"classificador.html",
		"revisao.html",
		"pessoas.html",
		"pessoa_detalhe.html",
		"empresas.html",
		"empresa_detalhe.html",
		"licitacoes.html",
		"licitacao_detalhe.html",
		"sobre.html",
	}
	pages := make(map[string]*template.Template, len(pageNames))
	for _, p := range pageNames {
		t, err := template.New("layout").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/"+p)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", p, err)
		}
		pages[p] = t
	}
	return &Renderer{pages: pages}, nil
}

// DashboardData holds view data for /ui.
type DashboardData struct {
	Title          string
	ActiveNav      string
	Stats          db.DBStats
	DBSizeHuman    string
	IAMetrics      db.IAMetrics
	IAForecast     []db.IAForecastItem
	Ollama         ollama.HealthStatus
	Coletas        []db.ColetaRecord
	TokensChartSVG template.HTML
	DBChartSVG     template.HTML
}

// RenderDashboard renders the operational dashboard.
func (r *Renderer) RenderDashboard(w io.Writer, d DashboardData) error {
	d.Title = "Painel"
	d.ActiveNav = "dashboard"
	d.DBSizeHuman = FormatBytes(d.Stats.DatabaseBytes)
	d.TokensChartSVG = template.HTML(BuildTokensSVG(d.IAMetrics.PorDia))
	d.DBChartSVG = template.HTML(BuildDBVolumeSVG(d.Stats))
	return r.pages["dashboard.html"].ExecuteTemplate(w, "layout", d)
}

// OverviewData holds the data-first home page: curated entry points, live
// indicators and highlighted records — content is visible before any search.
type OverviewData struct {
	Title             string
	ActiveNav         string
	Query             string
	Stats             db.DBStats
	DBSizeHuman       string
	HasData           bool
	TopParlamentares  []db.ParlamentarSummary
	UltimasLicitacoes []db.ContratacaoPNCPItem
	Licitacoes        db.LicitacoesResumo
	Sancoes           []db.SancaoItem
	Empresas          []db.EmpresaResumo
	UFs               []db.UFGasto
	UFChartSVG        template.HTML
	Ollama            ollama.HealthStatus
}

// RenderOverview renders the explore-first home page.
func (r *Renderer) RenderOverview(w io.Writer, d OverviewData) error {
	d.Title = "Visão geral"
	d.ActiveNav = "overview"
	d.DBSizeHuman = FormatBytes(d.Stats.DatabaseBytes)
	d.UFChartSVG = template.HTML(BuildUFGastoSVG(d.UFs))
	d.HasData = d.Stats.Parlamentares > 0 || d.Stats.Empresas > 0 || d.Stats.ContratacoesPNCP > 0 ||
		d.Stats.Sancoes > 0 || d.Stats.CandidaturasTSE > 0 || d.Stats.Municipios > 0
	return r.pages["overview.html"].ExecuteTemplate(w, "layout", d)
}

// BuscaGrupo is one category block on the global search page.
type BuscaGrupo struct {
	Categoria string
	Rotulo    string
	Items     []db.SearchResultItem
}

// BuscaData holds view data for /ui/busca (global search).
type BuscaData struct {
	Title     string
	ActiveNav string
	Query     string
	Categoria string
	Stats     db.DBStats
	Results   []db.SearchResultItem
	Grupos    []BuscaGrupo
	Total     int64
}

// RenderBusca renders the global search page.
func (r *Renderer) RenderBusca(w io.Writer, d BuscaData) error {
	d.Title = "Busca"
	d.ActiveNav = "busca"
	return r.pages["busca.html"].ExecuteTemplate(w, "layout", d)
}

// SobreData holds view data for /ui/sobre (sources and method).
type SobreData struct {
	Title       string
	ActiveNav   string
	Stats       db.DBStats
	DBSizeHuman string
	Sources     []ingest.SourceInfo
}

// RenderSobre renders the sources & method page.
func (r *Renderer) RenderSobre(w io.Writer, d SobreData) error {
	d.Title = "Fontes e método"
	d.ActiveNav = "sobre"
	d.DBSizeHuman = FormatBytes(d.Stats.DatabaseBytes)
	return r.pages["sobre.html"].ExecuteTemplate(w, "layout", d)
}

// ColetasData holds view data for /ui/coletas.
type ColetasData struct {
	Title       string
	ActiveNav   string
	Sources     []ingest.SourceInfo
	Coletas     []db.ColetaRecord
	Checkpoints []db.CheckpointRecord
	Message     string
}

// RenderColetas renders the ingestion control page.
func (r *Renderer) RenderColetas(w io.Writer, d ColetasData) error {
	d.Title = "Coletas"
	d.ActiveNav = "coletas"
	return r.pages["coletas.html"].ExecuteTemplate(w, "layout", d)
}

// DadosData holds view data for /ui/dados.
type DadosData struct {
	Title     string
	ActiveNav string
	Categoria string
	Query     string
	Stats     db.DBStats
	Results   []db.SearchResultItem
}

// RenderDados renders the data exploration page.
func (r *Renderer) RenderDados(w io.Writer, d DadosData) error {
	d.Title = "Explorar Dados"
	d.ActiveNav = "dados"
	return r.pages["dados.html"].ExecuteTemplate(w, "layout", d)
}

// ClassificadorData holds view data for /ui/classificador.
type ClassificadorData struct {
	Title     string
	ActiveNav string
	Tipo      string
	Descricao string
	HasResult bool
	Result    classificador.ClassifyResult
	Error     string
}

// RenderClassificador renders the CATMAT/CATSER classification test page.
func (r *Renderer) RenderClassificador(w io.Writer, d ClassificadorData) error {
	d.Title = "Classificador IA"
	d.ActiveNav = "classificador"
	return r.pages["classificador.html"].ExecuteTemplate(w, "layout", d)
}

// RevisaoData holds view data for /ui/revisao.
type RevisaoData struct {
	Title     string
	ActiveNav string
	Matches   []db.RevisaoMatch
}

// RenderRevisao renders the entity-resolution review queue page.
func (r *Renderer) RenderRevisao(w io.Writer, d RevisaoData) error {
	d.Title = "Revisao de Matches"
	d.ActiveNav = "revisao"
	return r.pages["revisao.html"].ExecuteTemplate(w, "layout", d)
}

// PessoasData holds view data for /ui/pessoas.
type PessoasData struct {
	Title     string
	ActiveNav string
	Query     string
	Casa      string
	UF        string
	Sort      string
	Offset    int
	HasMore   bool
	Items     []db.ParlamentarSummary
}

func (r *Renderer) RenderPessoas(w io.Writer, d PessoasData) error {
	d.Title = "Pessoas e Parlamentares"
	d.ActiveNav = "pessoas"
	return r.pages["pessoas.html"].ExecuteTemplate(w, "layout", d)
}

// PessoaDetalheData holds view data for /ui/pessoas/{casa}/{id}.
type PessoaDetalheData struct {
	Title          string
	ActiveNav      string
	Profile        *db.ParlamentarProfile
	YearlyChartSVG template.HTML
}

func (r *Renderer) RenderPessoaDetalhe(w io.Writer, d PessoaDetalheData) error {
	d.Title = d.Profile.Parlamentar.Nome
	d.ActiveNav = "pessoas"
	d.YearlyChartSVG = template.HTML(BuildYearlyExpenseSVG(d.Profile.GastosPorAno))
	return r.pages["pessoa_detalhe.html"].ExecuteTemplate(w, "layout", d)
}

// EmpresasData holds view data for /ui/empresas.
type EmpresasData struct {
	Title     string
	ActiveNav string
	Aba       string
	Query     string
	Tipo      string
	Offset    int
	HasMore   bool
	Stats     db.DBStats
	Results   []db.SearchResultItem
	Empresas  []db.EmpresaResumo
	Sancoes   []db.SancaoItem
}

func (r *Renderer) RenderEmpresas(w io.Writer, d EmpresasData) error {
	d.Title = "Empresas e Sancoes"
	d.ActiveNav = "empresas"
	return r.pages["empresas.html"].ExecuteTemplate(w, "layout", d)
}

// EmpresaDetalheData holds view data for /ui/empresas/{doc}.
type EmpresaDetalheData struct {
	Title     string
	ActiveNav string
	Profile   *db.EmpresaProfile
}

func (r *Renderer) RenderEmpresaDetalhe(w io.Writer, d EmpresaDetalheData) error {
	d.Title = "Empresa " + d.Profile.Documento
	d.ActiveNav = "empresas"
	return r.pages["empresa_detalhe.html"].ExecuteTemplate(w, "layout", d)
}

// LicitacoesData holds view data for /ui/licitacoes.
type LicitacoesData struct {
	Title     string
	ActiveNav string
	Query     string
	UF        string
	Offset    int
	HasMore   bool
	Resumo    db.LicitacoesResumo
	Items     []db.ContratacaoPNCPItem
}

func (r *Renderer) RenderLicitacoes(w io.Writer, d LicitacoesData) error {
	d.Title = "Licitacoes PNCP"
	d.ActiveNav = "licitacoes"
	return r.pages["licitacoes.html"].ExecuteTemplate(w, "layout", d)
}

// LicitacaoDetalheData holds view data for /ui/licitacoes/{controle}.
type LicitacaoDetalheData struct {
	Title     string
	ActiveNav string
	Profile   *db.ContratacaoProfile
}

func (r *Renderer) RenderLicitacaoDetalhe(w io.Writer, d LicitacaoDetalheData) error {
	d.Title = d.Profile.Contratacao.NumeroControlePNCP
	d.ActiveNav = "licitacoes"
	return r.pages["licitacao_detalhe.html"].ExecuteTemplate(w, "layout", d)
}

// BuildYearlyExpenseSVG renders a clean vertical bar SVG chart of parliamentary expenses per year.
func BuildYearlyExpenseSVG(years []db.YearlyExpense) string {
	if len(years) == 0 {
		return `<div class="muted" style="padding:18px 0;">Sem despesas anuais registradas.</div>`
	}
	var maxVal int64 = 1
	for _, y := range years {
		if y.ValorCentavos > maxVal {
			maxVal = y.ValorCentavos
		}
	}
	const width = 520
	const height = 165
	const padBottom = 26
	const padTop = 18
	chartH := height - padBottom - padTop
	barW := (width - 24) / len(years)
	if barW > 46 {
		barW = 46
	}
	if barW < 14 {
		barW = 14
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %d %d" style="width:100%%;height:auto;display:block;">`, width, height)
	fmt.Fprintf(&sb, `<line x1="10" y1="%d" x2="%d" y2="%d" stroke="#e2e8f0" stroke-width="1"/>`, padTop+chartH, width-10, padTop+chartH)
	for i, y := range years {
		x := 14 + i*(barW+6)
		if x+barW > width-10 {
			break
		}
		val := y.ValorCentavos
		if val < 0 {
			val = 0
		}
		h := int(float64(val) / float64(maxVal) * float64(chartH))
		if val > 0 && h < 3 {
			h = 3
		}
		top := padTop + chartH - h
		fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="#0f5c4d"><title>%d: %s (%d notas)</title></rect>`,
			x, top, barW, h, y.Ano, html.EscapeString(FormatBRL(y.ValorCentavos)), y.Qtd)
		fmt.Fprintf(&sb, `<text x="%d" y="%d" font-size="10" fill="#64748b" text-anchor="middle">%d</text>`,
			x+barW/2, height-8, y.Ano)
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}

// BuildUFGastoSVG renders a horizontal bar chart of parliamentary expenses by state.
func BuildUFGastoSVG(ufs []db.UFGasto) string {
	if len(ufs) == 0 {
		return `<div class="empty-inline">Sem despesas parlamentares por UF ainda. Rode a coleta da Câmara ou do Senado.</div>`
	}
	var maxVal int64 = 1
	for _, u := range ufs {
		if u.TotalCentavos > maxVal {
			maxVal = u.TotalCentavos
		}
	}
	const width = 520
	const rowH = 30
	const barMaxW = 300
	const labelX = 34
	const valueX = 500
	height := len(ufs)*rowH + 6

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %d %d" role="img" aria-label="Despesas parlamentares por estado" style="width:100%%;height:auto;display:block;">`, width, height)
	for i, u := range ufs {
		y := 6 + i*rowH
		w := int(float64(u.TotalCentavos) / float64(maxVal) * barMaxW)
		if u.TotalCentavos > 0 && w < 4 {
			w = 4
		}
		fmt.Fprintf(&sb, `<text x="0" y="%d" font-size="11" font-weight="600" fill="currentColor">%s</text>`,
			y+13, html.EscapeString(u.UF))
		fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="14" rx="4" fill="currentColor" opacity="0.10"/>`, labelX, y+2, barMaxW)
		fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="14" rx="4" fill="currentColor" opacity="0.85"><title>%s: %s em %d lançamentos</title></rect>`,
			labelX, y+2, w, html.EscapeString(u.UF), html.EscapeString(FormatBRL(u.TotalCentavos)), u.QtdDespesas)
		fmt.Fprintf(&sb, `<text x="%d" y="%d" font-size="11" text-anchor="end" fill="currentColor" opacity="0.7">%s</text>`,
			valueX, y+13, html.EscapeString(shortBRL(u.TotalCentavos)))
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}

// shortBRL compresses cents into "R$ 1,2 mi" / "R$ 340 mil" for chart axes.
func shortBRL(cents int64) string {
	if cents >= 100_000_000_00 {
		return fmt.Sprintf("R$ %.1f mi", float64(cents)/100_000_000_00)
	}
	if cents >= 1_000_00 {
		return fmt.Sprintf("R$ %.0f mil", float64(cents)/1_000_00)
	}
	return FormatBRL(cents)
}

// FormatBRL formats integer cents as Brazilian Real (e.g., R$ 1.234,56) without floats.
func FormatBRL(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	reais := cents / 100
	rem := cents % 100
	s := fmt.Sprintf("%d", reais)
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	prefix := "R$ "
	if neg {
		prefix = "-R$ "
	}
	return fmt.Sprintf("%s%s,%02d", prefix, string(out), rem)
}

// Initials returns up to 2 uppercase initials for avatar fallbacks.
func Initials(name string) string {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "?"
	}
	if len(parts) == 1 {
		r := []rune(parts[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return strings.ToUpper(parts[0])
	}
	first := []rune(parts[0])
	last := []rune(parts[len(parts)-1])
	return strings.ToUpper(string(first[0]) + string(last[0]))
}

// BuildTokensSVG generates a clean inline SVG bar chart for daily AI token usage.
func BuildTokensSVG(days []db.IADailyStat) string {
	if len(days) == 0 {
		return `<div class="muted" style="padding:24px 0;">Sem dados de tokens ainda.</div>`
	}
	var maxTok int64 = 1
	for _, d := range days {
		if d.TotalTokens > maxTok {
			maxTok = d.TotalTokens
		}
	}

	const width = 500
	const height = 170
	const padBottom = 26
	const padTop = 18
	chartH := height - padBottom - padTop
	barW := (width - 20) / len(days)
	if barW > 46 {
		barW = 46
	}
	if barW < 12 {
		barW = 12
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %d %d" style="width:100%%;height:auto;display:block;">`, width, height)
	fmt.Fprintf(&sb, `<line x1="10" y1="%d" x2="%d" y2="%d" stroke="#dfe3e8" stroke-width="1"/>`, padTop+chartH, width-10, padTop+chartH)

	for i, d := range days {
		x := 14 + i*(barW+6)
		if x+barW > width-10 {
			break
		}
		h := int(float64(d.TotalTokens) / float64(maxTok) * float64(chartH))
		if d.TotalTokens > 0 && h < 3 {
			h = 3
		}
		y := padTop + chartH - h
		label := d.Dia
		if len(label) >= 10 {
			label = label[5:10]
		}
		fmt.Fprintf(&sb, `<rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="#0f5c4d"><title>%s: %d tokens</title></rect>`,
			x, y, barW, h, html.EscapeString(d.Dia), d.TotalTokens)
		fmt.Fprintf(&sb, `<text x="%d" y="%d" font-size="10" fill="#5c6773" text-anchor="middle">%s</text>`,
			x+barW/2, height-8, html.EscapeString(label))
		fmt.Fprintf(&sb, `<text x="%d" y="%d" font-size="10" fill="#1c2430" text-anchor="middle">%d</text>`,
			x+barW/2, y-4, d.TotalTokens)
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}

// BuildDBVolumeSVG generates a clean horizontal bar SVG for table row counts.
func BuildDBVolumeSVG(st db.DBStats) string {
	items := []struct {
		Label string
		Count int64
	}{
		{"Municipios", st.Municipios},
		{"Empresas", st.Empresas},
		{"Catalogo", st.CatalogoCompras},
		{"PNCP", st.ContratacoesPNCP},
		{"Sancoes", st.Sancoes},
		{"Pessoas", st.Pessoas},
	}

	var maxVal int64 = 1
	for _, it := range items {
		if it.Count > maxVal {
			maxVal = it.Count
		}
	}

	const width = 500
	const rowH = 26
	height := len(items)*rowH + 10

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg viewBox="0 0 %d %d" style="width:100%%;height:auto;display:block;">`, width, height)
	for i, it := range items {
		y := 6 + i*rowH
		barMaxW := 280
		w := int(float64(it.Count) / float64(maxVal) * float64(barMaxW))
		if it.Count > 0 && w < 3 {
			w = 3
		}
		fmt.Fprintf(&sb, `<text x="4" y="%d" font-size="12" fill="#1c2430">%s</text>`, y+14, html.EscapeString(it.Label))
		fmt.Fprintf(&sb, `<rect x="105" y="%d" width="%d" height="16" rx="3" fill="#e6f2ef"/>`, y+2, barMaxW)
		fmt.Fprintf(&sb, `<rect x="105" y="%d" width="%d" height="16" rx="3" fill="#0f5c4d"/>`, y+2, w)
		fmt.Fprintf(&sb, `<text x="395" y="%d" font-size="12" fill="#5c6773">%d</text>`, y+14, it.Count)
	}
	sb.WriteString(`</svg>`)
	return sb.String()
}

// FormatBytes formats a byte count into KB/MB/GB.
func FormatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
