package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/respublica-br/garimpo-publico/internal/classificador"
	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/cep"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	extracaodocumentos "github.com/respublica-br/garimpo-publico/internal/fontes/extracao-documentos"
	"github.com/respublica-br/garimpo-publico/internal/ingest"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
	"github.com/respublica-br/garimpo-publico/internal/web"
)

// Server wires the REST API and local operational web UI over chi.
type Server struct {
	store      db.Store
	ollama     *ollama.Client
	classifier *classificador.Classifier
	runner     *ingest.Runner
	renderer   *web.Renderer
}

// New creates the HTTP handler for garimpo-publico.
func New(store db.Store, ollamaClient *ollama.Client, clf *classificador.Classifier, runner *ingest.Runner) (http.Handler, error) {
	rend, err := web.NewRenderer()
	if err != nil {
		return nil, err
	}
	s := &Server{
		store:      store,
		ollama:     ollamaClient,
		classifier: clf,
		runner:     runner,
		renderer:   rend,
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ui", http.StatusFound)
	})

	// Web UI: data-first portal + operational console
	r.Get("/ui", s.uiOverview)
	r.Get("/ui/busca", s.uiBusca)
	r.Get("/ui/sobre", s.uiSobre)
	r.Get("/ui/operacao", s.uiDashboard)
	r.Get("/ui/pessoas", s.uiPessoas)
	r.Get("/ui/pessoas/{casa}/{id}", s.uiPessoaDetalhe)
	r.Get("/ui/empresas", s.uiEmpresas)
	r.Get("/ui/empresas/{doc}", s.uiEmpresaDetalhe)
	r.Get("/ui/licitacoes", s.uiLicitacoes)
	r.Get("/ui/licitacoes/{controle}", s.uiLicitacaoDetalhe)
	r.Get("/ui/coletas", s.uiColetas)
	r.Post("/ui/coletas/{fonte}", s.uiStartColeta)
	r.Post("/ui/admin/reset", s.uiResetDB)
	r.Get("/ui/dados", s.uiDados)
	r.Get("/ui/classificador", s.uiClassificador)
	r.Post("/ui/classificador", s.uiClassificadorPost)
	r.Get("/ui/revisao", s.uiRevisao)
	r.Post("/ui/revisao/{id}/decisao", s.uiRevisaoDecisao)

	// REST API v1
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/health", s.apiHealth)
		api.Get("/stats", s.apiStats)
		api.Post("/admin/reset", s.apiResetDB)
		api.Get("/pessoas/{casa}/{id}", s.apiPessoaDetalhe)
		api.Get("/empresas/{doc}", s.apiEmpresaDetalhe)
		api.Get("/coletas", s.apiListColetas)
		api.Get("/coletas/stream", s.apiStreamColetas)
		api.Post("/coletas/{fonte}", s.apiStartColeta)
		api.Get("/ia/metricas", s.apiIAMetrics)
		api.Get("/ia/eta", s.apiIAETA)
		api.Post("/classificar", s.apiClassificar)
		api.Get("/dados", s.apiDados)
		api.Get("/revisao", s.apiListRevisao)
		api.Post("/revisao/{id}/decisao", s.apiDecideRevisao)
		api.Get("/cep/{cep}", s.apiCEP)
		api.Post("/documentos/extrair", s.apiExtrairDocumento)
	})

	return r, nil
}

// parallel executa fns independentes em goroutines e bloqueia ate todas terminarem.
func parallel(fns ...func()) {
	var wg sync.WaitGroup
	wg.Add(len(fns))
	for _, fn := range fns {
		go func(fn func()) {
			defer wg.Done()
			fn()
		}(fn)
	}
	wg.Wait()
}

func (s *Server) apiHealth(w http.ResponseWriter, r *http.Request) {
	var dbErr error
	var ollStatus ollama.HealthStatus
	parallel(
		func() { dbErr = s.store.Health(r.Context()) },
		func() { ollStatus = s.ollama.Health(r.Context()) },
	)
	status := "ok"
	code := http.StatusOK
	if dbErr != nil {
		status = "degraded"
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"status": status,
		"db_ok":  dbErr == nil,
		"ollama": ollStatus,
	})
}

func (s *Server) apiStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Stats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) apiListColetas(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListColetas(r.Context(), 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"coletas":   items,
		"ativas":    s.runner.ActiveSources(),
		"progresso": s.runner.ProgressSnapshot(),
		"logs":      s.runner.LogsSnapshot(),
	})
}

func (s *Server) apiStreamColetas(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func() {
		payload, _ := json.Marshal(map[string]any{
			"ativas":    s.runner.ActiveSources(),
			"progresso": s.runner.ProgressSnapshot(),
			"logs":      s.runner.LogsSnapshot(),
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		flusher.Flush()
	}

	send()
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func (s *Server) apiStartColeta(w http.ResponseWriter, r *http.Request) {
	fonte := chi.URLParam(r, "fonte")
	if err := s.runner.StartAsync(fonte); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status": "started",
		"fonte":  fonte,
	})
}

func (s *Server) apiIAMetrics(w http.ResponseWriter, r *http.Request) {
	days := 14
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			days = n
		}
	}
	m, err := s.store.IAMetrics(r.Context(), days)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) apiIAETA(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.IAEnrichmentForecast(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"previsao": items})
}

func (s *Server) apiClassificar(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tipo      string `json:"tipo"`
		Descricao string `json:"descricao"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.classifier.Classify(r.Context(), body.Tipo, body.Descricao)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) apiDados(w http.ResponseWriter, r *http.Request) {
	cat := r.URL.Query().Get("categoria")
	q := r.URL.Query().Get("q")
	items, err := s.store.SearchDados(r.Context(), cat, q, 40)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": items})
}

func (s *Server) apiListRevisao(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	items, err := s.store.ListRevisaoMatches(r.Context(), status, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": items})
}

func (s *Server) apiDecideRevisao(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Status string `json:"status"`
		Nota   string `json:"nota"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.DecideRevisaoMatch(r.Context(), id, body.Status, body.Nota); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": body.Status})
}

func (s *Server) apiCEP(w http.ResponseWriter, r *http.Request) {
	col, err := coleta.NewClient()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	addr, man, err := cep.NewClient(col).Lookup(r.Context(), chi.URLParam(r, "cep"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"endereco": addr, "manifesto": man})
}

func (s *Server) apiExtrairDocumento(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := extracaodocumentos.Extract(r.Context(), data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) apiResetDB(w http.ResponseWriter, r *http.Request) {
	if len(s.runner.ActiveSources()) > 0 {
		writeErr(w, http.StatusConflict, fmt.Errorf("ha coletas em execucao no momento"))
		return
	}
	if err := s.store.ResetAllData(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset_ok"})
}

func (s *Server) uiResetDB(w http.ResponseWriter, r *http.Request) {
	msg := "Banco de dados limpo com sucesso."
	if len(s.runner.ActiveSources()) > 0 {
		msg = "Aviso: aguarde as coletas ativas terminarem antes de limpar o banco."
	} else if err := s.store.ResetAllData(r.Context()); err != nil {
		msg = "Erro ao limpar banco: " + err.Error()
	}
	http.Redirect(w, r, "/ui/coletas?msg="+strings.ReplaceAll(msg, " ", "+"), http.StatusSeeOther)
}

func (s *Server) apiPessoaDetalhe(w http.ResponseWriter, r *http.Request) {
	casa := chi.URLParam(r, "casa")
	id := chi.URLParam(r, "id")
	ano, _ := strconv.Atoi(r.URL.Query().Get("ano"))
	prof, err := s.store.GetParlamentarProfile(r.Context(), casa, id, ano)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

func (s *Server) apiEmpresaDetalhe(w http.ResponseWriter, r *http.Request) {
	doc := chi.URLParam(r, "doc")
	prof, err := s.store.GetEmpresaProfile(r.Context(), doc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, prof)
}

func (s *Server) uiPessoas(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	casa := r.URL.Query().Get("casa")
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	sortBy := r.URL.Query().Get("sort")
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	items, _ := s.store.ListParlamentaresSummary(r.Context(), q, casa, uf, sortBy, 90, offset)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderPessoas(w, web.PessoasData{
		Query:   q,
		Casa:    casa,
		UF:      uf,
		Sort:    sortBy,
		Offset:  offset,
		HasMore: len(items) == 90,
		Items:   items,
	})
}

func (s *Server) uiPessoaDetalhe(w http.ResponseWriter, r *http.Request) {
	casa := chi.URLParam(r, "casa")
	id := chi.URLParam(r, "id")
	ano, _ := strconv.Atoi(r.URL.Query().Get("ano"))
	prof, err := s.store.GetParlamentarProfile(r.Context(), casa, id, ano)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderPessoaDetalhe(w, web.PessoaDetalheData{Profile: prof})
}

func (s *Server) uiEmpresas(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	aba := r.URL.Query().Get("aba")
	if aba != "sancoes" {
		aba = "empresas"
	}
	q := r.URL.Query().Get("q")
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}

	var results []db.SearchResultItem
	var empresas []db.EmpresaResumo
	var sancoes []db.SancaoItem
	var stats db.DBStats
	pageSize := 50

	if strings.TrimSpace(q) != "" {
		parallel(
			func() { results, _ = s.store.SearchDados(ctx, aba, q, 50) },
			func() { stats, _ = s.store.Stats(ctx) },
		)
	} else if aba == "sancoes" {
		parallel(
			func() { sancoes, _ = s.store.ListSancoes(ctx, "", "", pageSize, offset) },
			func() { stats, _ = s.store.Stats(ctx) },
		)
	} else {
		pageSize = 30
		parallel(
			func() { empresas, _ = s.store.ListEmpresas(ctx, "", pageSize, offset) },
			func() { stats, _ = s.store.Stats(ctx) },
		)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderEmpresas(w, web.EmpresasData{
		Aba:      aba,
		Query:    q,
		Offset:   offset,
		HasMore:  len(empresas) == pageSize || len(sancoes) == pageSize,
		Stats:    stats,
		Results:  results,
		Empresas: empresas,
		Sancoes:  sancoes,
	})
}

func (s *Server) uiEmpresaDetalhe(w http.ResponseWriter, r *http.Request) {
	doc := chi.URLParam(r, "doc")
	prof, err := s.store.GetEmpresaProfile(r.Context(), doc)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderEmpresaDetalhe(w, web.EmpresaDetalheData{Profile: prof})
}

func (s *Server) uiLicitacoes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query().Get("q")
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	var items []db.ContratacaoPNCPItem
	var resumo db.LicitacoesResumo
	parallel(
		func() { items, _ = s.store.ListContratacoesPNCP(ctx, q, uf, 50, offset) },
		func() { resumo, _ = s.store.LicitacoesResumo(ctx) },
	)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderLicitacoes(w, web.LicitacoesData{
		Query:   q,
		UF:      uf,
		Offset:  offset,
		HasMore: len(items) == 50,
		Resumo:  resumo,
		Items:   items,
	})
}

func (s *Server) uiLicitacaoDetalhe(w http.ResponseWriter, r *http.Request) {
	controle := chi.URLParam(r, "controle")
	prof, err := s.store.GetContratacaoProfile(r.Context(), controle)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderLicitacaoDetalhe(w, web.LicitacaoDetalheData{Profile: prof})
}

// uiOverview renders the data-first home page: live indicators, curated
// rankings and recent records, all visible before any search.
func (s *Server) uiOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var stats db.DBStats
	var topParl []db.ParlamentarSummary
	var licitacoes []db.ContratacaoPNCPItem
	var resumo db.LicitacoesResumo
	var sancoes []db.SancaoItem
	var empresas []db.EmpresaResumo
	var ufs []db.UFGasto
	var ollHealth ollama.HealthStatus

	parallel(
		func() { stats, _ = s.store.Stats(ctx) },
		func() { topParl, _ = s.store.ListParlamentaresSummary(ctx, "", "", "", "gasto", 8, 0) },
		func() { licitacoes, _ = s.store.ListContratacoesPNCP(ctx, "", "", 6, 0) },
		func() { resumo, _ = s.store.LicitacoesResumo(ctx) },
		func() { sancoes, _ = s.store.ListSancoes(ctx, "", "", 6, 0) },
		func() { empresas, _ = s.store.ListEmpresas(ctx, "", 6, 0) },
		func() { ufs, _ = s.store.GastosPorUF(ctx, 10) },
		func() { ollHealth = s.ollama.Health(ctx) },
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderOverview(w, web.OverviewData{
		Stats:             stats,
		TopParlamentares:  topParl,
		UltimasLicitacoes: licitacoes,
		Licitacoes:        resumo,
		Sancoes:           sancoes,
		Empresas:          empresas,
		UFs:               ufs,
		Ollama:            ollHealth,
	})
}

// buscaCategorias lists the sources the global search covers, in display order.
var buscaCategorias = []struct{ Categoria, Rotulo string }{
	{"parlamentares", "Parlamentares"},
	{"empresas", "Empresas"},
	{"sancoes", "Sanções"},
	{"pncp", "Licitações (PNCP)"},
	{"catalogo", "Catálogo de compras"},
	{"municipios", "Municípios"},
	{"candidaturas", "Candidaturas (TSE)"},
}

// uiBusca runs the global search across every source and groups the results.
func (s *Server) uiBusca(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := strings.TrimSpace(r.URL.Query().Get("q"))

	var stats db.DBStats
	results := make([][]db.SearchResultItem, len(buscaCategorias))

	fns := []func(){func() { stats, _ = s.store.Stats(ctx) }}
	for i, cat := range buscaCategorias {
		i, cat := i, cat
		fns = append(fns, func() {
			items, _ := s.store.SearchDados(ctx, cat.Categoria, q, 8)
			results[i] = items
		})
	}
	parallel(fns...)

	total := int64(0)
	naoVazios := make([]web.BuscaGrupo, 0, len(buscaCategorias))
	for i, cat := range buscaCategorias {
		total += int64(len(results[i]))
		if len(results[i]) == 0 {
			continue
		}
		naoVazios = append(naoVazios, web.BuscaGrupo{Categoria: cat.Categoria, Rotulo: cat.Rotulo, Items: results[i]})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderBusca(w, web.BuscaData{
		Query:  q,
		Stats:  stats,
		Grupos: naoVazios,
		Total:  total,
	})
}

// uiSobre explains provenance, method and the available ingestion sources.
func (s *Server) uiSobre(w http.ResponseWriter, r *http.Request) {
	stats, _ := s.store.Stats(r.Context())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderSobre(w, web.SobreData{
		Stats:   stats,
		Sources: ingest.SupportedSources(),
	})
}

func (s *Server) uiDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var stats db.DBStats
	var iaMetrics db.IAMetrics
	var iaForecast []db.IAForecastItem
	var coletas []db.ColetaRecord
	var ollHealth ollama.HealthStatus
	parallel(
		func() { stats, _ = s.store.Stats(ctx) },
		func() { iaMetrics, _ = s.store.IAMetrics(ctx, 14) },
		func() { iaForecast, _ = s.store.IAEnrichmentForecast(ctx) },
		func() { coletas, _ = s.store.ListColetas(ctx, 10) },
		func() { ollHealth = s.ollama.Health(ctx) },
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderDashboard(w, web.DashboardData{
		Stats:      stats,
		IAMetrics:  iaMetrics,
		IAForecast: iaForecast,
		Ollama:     ollHealth,
		Coletas:    coletas,
	})
}

func (s *Server) uiColetas(w http.ResponseWriter, r *http.Request) {
	var coletas []db.ColetaRecord
	var cps []db.CheckpointRecord
	parallel(
		func() { coletas, _ = s.store.ListColetas(r.Context(), 30) },
		func() { cps, _ = s.store.ListCheckpoints(r.Context(), 40) },
	)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderColetas(w, web.ColetasData{
		Sources:     ingest.SupportedSources(),
		Coletas:     coletas,
		Checkpoints: cps,
		Message:     r.URL.Query().Get("msg"),
	})
}

func (s *Server) uiStartColeta(w http.ResponseWriter, r *http.Request) {
	fonte := chi.URLParam(r, "fonte")
	msg := "Coleta iniciada em segundo plano: " + fonte
	if err := s.runner.StartAsync(fonte); err != nil {
		msg = "Aviso: " + err.Error()
	}
	http.Redirect(w, r, "/ui/coletas?msg="+strings.ReplaceAll(msg, " ", "+"), http.StatusSeeOther)
}

func (s *Server) uiDados(w http.ResponseWriter, r *http.Request) {
	cat := r.URL.Query().Get("categoria")
	if cat == "" {
		cat = "pncp"
	}
	q := r.URL.Query().Get("q")
	var stats db.DBStats
	var results []db.SearchResultItem
	fns := []func(){func() { stats, _ = s.store.Stats(r.Context()) }}
	if strings.TrimSpace(q) != "" {
		fns = append(fns, func() { results, _ = s.store.SearchDados(r.Context(), cat, q, 40) })
	}
	parallel(fns...)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderDados(w, web.DadosData{
		Categoria: cat,
		Query:     q,
		Stats:     stats,
		Results:   results,
	})
}

func (s *Server) uiClassificador(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderClassificador(w, web.ClassificadorData{})
}

func (s *Server) uiClassificadorPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	tipo := r.FormValue("tipo")
	desc := r.FormValue("descricao")
	data := web.ClassificadorData{Tipo: tipo, Descricao: desc}
	res, err := s.classifier.Classify(r.Context(), tipo, desc)
	if err != nil {
		data.Error = err.Error()
	} else {
		data.HasResult = true
		data.Result = res
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderClassificador(w, data)
}

func (s *Server) uiRevisao(w http.ResponseWriter, r *http.Request) {
	matches, _ := s.store.ListRevisaoMatches(r.Context(), "pending", 30)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = s.renderer.RenderRevisao(w, web.RevisaoData{Matches: matches})
}

func (s *Server) uiRevisaoDecisao(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err == nil {
		_ = r.ParseForm()
		_ = s.store.DecideRevisaoMatch(r.Context(), id, r.FormValue("status"), "")
	}
	http.Redirect(w, r, "/ui/revisao", http.StatusSeeOther)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
