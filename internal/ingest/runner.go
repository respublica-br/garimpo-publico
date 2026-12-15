package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/classificador"
	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/er"
	"github.com/respublica-br/garimpo-publico/internal/fontes/camara"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/comprasgov"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/tcu"
	"github.com/respublica-br/garimpo-publico/internal/fontes/ibge"
	"github.com/respublica-br/garimpo-publico/internal/fontes/identificadores"
	"github.com/respublica-br/garimpo-publico/internal/fontes/pncp"
	receitacnpj "github.com/respublica-br/garimpo-publico/internal/fontes/receita-cnpj"
	"github.com/respublica-br/garimpo-publico/internal/fontes/senado"
	transparenciacgu "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-cgu"
	"github.com/respublica-br/garimpo-publico/internal/fontes/tse"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

const defaultRFBWebDAVBaseURL = "https://arquivos.receitafederal.gov.br/public.php/dav/files/YggdBLfdninEJX9"

// mapConcurrent aplica fn a cada item com no maximo `workers` downloads
// simultaneos, preservando a ordem de entrada na saida (resultados[i]
// corresponde a items[i]). Erros sao devolvidos por indice em errs[i],
// sem interromper os demais itens — quem chama decide a semantica
// (ex.: tolerar falha de uma modalidade, mas nao de todas).
// O limite de concorrencia e a cortesia com as APIs: nunca abrir
// rajadas ilimitadas contra um endpoint governamental.
func mapConcurrent[T, R any](ctx context.Context, items []T, workers int, fn func(context.Context, T) (R, error)) ([]R, []error) {
	results := make([]R, len(items))
	errs := make([]error, len(items))
	if len(items) == 0 {
		return results, errs
	}
	if workers <= 0 {
		workers = 4
	}
	if workers > len(items) {
		workers = len(items)
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func(i int, item T) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				errs[i] = ctx.Err()
				return
			}
			defer func() { <-sem }()
			results[i], errs[i] = fn(ctx, item)
		}(i, item)
	}
	wg.Wait()
	return results, errs
}

// SourceInfo describes an available ingestion connector.
type SourceInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ProgressInfo tracks live execution progress for an active ingestion job.
type ProgressInfo struct {
	Fonte          string    `json:"fonte"`
	Etapa          string    `json:"etapa"`
	Requisicoes    int64     `json:"requisicoes"`
	RegistrosLidos int64     `json:"registros_lidos"`
	TotalItens     int64     `json:"total_itens,omitempty"`
	Processados    int64     `json:"processados,omitempty"`
	TempoMedioMs   float64   `json:"tempo_medio_ms,omitempty"`
	ETASegundos    int64     `json:"eta_segundos,omitempty"`
	ETAHumano      string    `json:"eta_humano,omitempty"`
	AtualizadoEm   time.Time `json:"atualizado_em"`
}

// SupportedSources lists all built-in ingestion and enrichment jobs.
func SupportedSources() []SourceInfo {
	return []SourceInfo{
		{Name: "tudo-base", Description: "Baixa toda a base (IBGE, CGU, SIORG, SICONFI, Economia, CATMAT/CATSER, Camara, Senado, TSE, RFB)"},
		{Name: "enriquecer-tudo", Description: "Enriquecimento de entidades e textos com IA (Pessoas + Atos Oficiais)"},
		{Name: "enriquecer-pessoas", Description: "Cruza parlamentares (Camara/Senado) x TSE com Entity Resolution + Ollama"},
		{Name: "enriquecer-atos", Description: "Classifica e resume atos oficiais (DOU/Diarios) com Ollama"},
		{Name: "licitacoes-completo", Description: "Backfill completo PNCP homologadas + classificacao de todos os itens"},
		{Name: "siorg", Description: "Orgaos federais (SIORG / controle)"},
		{Name: "siconfi", Description: "Entes federados (Tesouro SICONFI)"},
		{Name: "economia-bcb", Description: "Series BCB SGS (IPCA, SELIC, CDI, PTAX)"},
		{Name: "querido-diario", Description: "Diarios oficiais municipais (Querido Diario + extracao CNPJ)"},
		{Name: "lexml", Description: "Normas e leis federais (LexML -> acervo_legal)"},
		{Name: "tcers", Description: "Datasets de licitacoes TCE-RS (CKAN)"},
		{Name: "saude-cnes", Description: "Estabelecimentos de saude CNES (OpenDataSUS)"},
		{Name: "educacao-fnde", Description: "Repasses FNDE PNAE (educacao)"},
		{Name: "ambiente-ibama", Description: "Autos de infracao ambiental IBAMA (ambiente)"},
		{Name: "trabalho-lista-suja", Description: "Cadastro de Empregadores Lista Suja (trabalho)"},
		{Name: "ciencia-salic", Description: "Projetos culturais SALIC/Rouanet (ciencia-cultura)"},
		{Name: "reguladoras-ckan", Description: "Datasets de agencias reguladoras via CKAN (ANEEL)"},
		{Name: "transparencia-estadual", Description: "Datasets CKAN estaduais (BA/SC/ES/MG)"},
		{Name: "transparencia-municipal", Description: "Parlamentares SAPL municipal (SAPL_BASE_URL)"},
		{Name: "transporte-rab", Description: "Registro Aeronautico Brasileiro ANAC RAB (transporte)"},
		{Name: "judiciario-datajud", Description: "Processos DataJud/CNJ (requer DATAJUD_API_KEY)"},
		{Name: "controle-pgfn", Description: "Divida Ativa PGFN nao previdenciaria (controle/pgfn)"},
		{Name: "precos-anp", Description: "Revendedores de combustiveis ANP (precos-referencia)"},
		{Name: "transferegov", Description: "Emendas especiais e transferencias (Transferegov)"},
		{Name: "ibge", Description: "UFs e Municipios oficiais (IBGE Localidades)"},
		{Name: "cgu-sancoes", Description: "CEIS e CNEP em massa (S3/CloudFront CGU, sem chave)"},
		{Name: "controle-tcu", Description: "Inidoneos, Inabilitados e CADIRREG do TCU (separados)"},
		{Name: "catmat", Description: "Catalogo completo CATMAT (Compras.gov.br)"},
		{Name: "catser", Description: "Catalogo completo CATSER (Compras.gov.br)"},
		{Name: "pncp", Description: "Contratacoes homologadas recentes (PNCP 7 dias + itens)"},
		{Name: "pncp-historico", Description: "Backfill completo PNCP homologadas (2021-08 -> hoje, com checkpoint)"},
		{Name: "classificar-itens-pncp", Description: "Classifica itens_pncp pendentes no catalogo CATMAT/CATSER (Lexico + Ollama)"},
		{Name: "camara", Description: "Deputados (legislaturas 53..57, 2007->hoje) + CEAP anual (2009->hoje)"},
		{Name: "senado", Description: "Senadores atuais e historicos + CEAPS anual (2008->hoje)"},
		{Name: "tse", Description: "Candidaturas TSE (2008..2024, com checkpoint)"},
		{Name: "receita-cnpj", Description: "Empresas RFB (shard 0 do snapshot mais recente)"},
		{Name: "receita-cnpj-completo", Description: "RFB completo (shards 0..9 de Empresas, Estabelecimentos e Socios)"},
	}
}

// Runner orchestrates asynchronous and synchronous source ingestions.
type Runner struct {
	store      db.Store
	coleta     *coleta.Client
	classifier *classificador.Classifier
	matcher    *er.Matcher
	ollama     *ollama.Client
	chatModel  string

	ibgeClient       *ibge.Client
	cguClient        *transparenciacgu.Client
	comprasgovClient *comprasgov.Client
	pncpClient       *pncp.Client
	rfbClient        *receitacnpj.Client
	camaraClient     *camara.Client
	senadoClient     *senado.Client
	tseClient        *tse.Client
	tcuClient        *tcu.Client

	mu       sync.Mutex
	active   map[string]bool
	progress map[string]ProgressInfo
	logs     []string
}

// NewRunner creates an ingestion runner using the provided coleta.Client and Store.
func NewRunner(store db.Store, coletaClient *coleta.Client, cguAPIKey string, clf ...*classificador.Classifier) *Runner {
	var cguOpts []transparenciacgu.Option
	if strings.TrimSpace(cguAPIKey) != "" {
		cguOpts = append(cguOpts, transparenciacgu.WithAPIKey(cguAPIKey))
	}
	rfbBase := strings.TrimSpace(os.Getenv("RFB_BASE_URL"))
	if rfbBase == "" {
		rfbBase = defaultRFBWebDAVBaseURL
	}
	var c *classificador.Classifier
	if len(clf) > 0 {
		c = clf[0]
	}
	rfbCol, rfbColErr := coleta.NewClient(
		coleta.WithHTTPClient(&http.Client{Timeout: 45 * time.Minute}),
	)
	if rfbColErr != nil {
		rfbCol = coletaClient
	}
	return &Runner{
		store:            store,
		coleta:           coletaClient,
		classifier:       c,
		matcher:          er.NewMatcher(nil, ""),
		ibgeClient:       ibge.NewClient(coletaClient),
		cguClient:        transparenciacgu.NewClient(coletaClient, cguOpts...),
		comprasgovClient: comprasgov.NewClient(coletaClient),
		pncpClient:       pncp.NewClient(coletaClient),
		rfbClient:        receitacnpj.NewClient(rfbCol, receitacnpj.WithBaseURL(rfbBase)),
		camaraClient:     camara.NewClient(coletaClient),
		senadoClient:     senado.NewClient(coletaClient),
		tseClient:        tse.NewClient(coletaClient),
		tcuClient:        tcu.NewClient(coletaClient),
		active:           make(map[string]bool),
		progress:         make(map[string]ProgressInfo),
	}
}

// SetMatcher configures the Entity Resolution matcher (with optional Ollama client).
func (r *Runner) SetMatcher(m *er.Matcher) {
	if m != nil {
		r.matcher = m
	}
}

// SetOllama configures the Ollama client and chat model used by enrichment jobs.
func (r *Runner) SetOllama(client *ollama.Client, chatModel string) {
	r.ollama = client
	r.chatModel = chatModel
}

// IsActive reports whether a source ingestion is currently running in background.
func (r *Runner) IsActive(fonte string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active[fonte]
}

// ActiveSources returns the names of currently running jobs.
func (r *Runner) ActiveSources() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.active))
	for k, v := range r.active {
		if v {
			out = append(out, k)
		}
	}
	return out
}

// ProgressSnapshot returns live progress for all currently running jobs.
func (r *Runner) ProgressSnapshot() []ProgressInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ProgressInfo, 0, len(r.progress))
	for _, p := range r.progress {
		out = append(out, p)
	}
	return out
}

// LogsSnapshot returns the last activity log lines in chronological order.
func (r *Runner) LogsSnapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.logs))
	copy(out, r.logs)
	return out
}

func (r *Runner) appendLogLocked(fonte, etapa string, reqs, lidos int64) {
	line := fmt.Sprintf("%s [%s] %s (req=%d, lidos=%d)", time.Now().Format("15:04:05"), fonte, etapa, reqs, lidos)
	r.logs = append(r.logs, line)
	if len(r.logs) > 25 {
		r.logs = r.logs[len(r.logs)-25:]
	}
}

func (r *Runner) setProgress(fonte, etapa string, reqs, lidos int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progress[fonte] = ProgressInfo{
		Fonte:          fonte,
		Etapa:          etapa,
		Requisicoes:    reqs,
		RegistrosLidos: lidos,
		AtualizadoEm:   time.Now(),
	}
	r.appendLogLocked(fonte, etapa, reqs, lidos)
}

func (r *Runner) clearProgress(fonte string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.progress, fonte)
}

// StartAsync launches a source ingestion in the background if not already running.
func (r *Runner) StartAsync(fonte string) error {
	if !isSupported(fonte) {
		return fmt.Errorf("fonte desconhecida: %s", fonte)
	}
	r.mu.Lock()
	if r.active[fonte] {
		r.mu.Unlock()
		return fmt.Errorf("coleta %s ja esta em execucao", fonte)
	}
	r.active[fonte] = true
	r.mu.Unlock()

	go func() {
		defer func() {
			r.mu.Lock()
			delete(r.active, fonte)
			r.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
		defer cancel()
		_ = r.Run(ctx, fonte)
	}()
	return nil
}

// Run executes a single source ingestion synchronously and logs its coleta record.
func (r *Runner) Run(ctx context.Context, fonte string) error {
	if !isSupported(fonte) {
		return fmt.Errorf("fonte desconhecida: %s", fonte)
	}

	coletaID, err := r.store.CreateColeta(ctx, fonte, "default")
	if err != nil {
		return fmt.Errorf("create coleta: %w", err)
	}

	start := time.Now()
	r.setProgress(fonte, "Iniciando "+fonte, 0, 0)
	defer r.clearProgress(fonte)
	var fin db.ColetaFinish

	switch fonte {
	case "tudo-base":
		fin, err = r.runTudoBase(ctx)
	case "enriquecer-tudo":
		fin, err = r.runEnriquecerTudo(ctx)
	case "enriquecer-pessoas":
		fin, err = r.runEnriquecerPessoas(ctx)
	case "enriquecer-atos":
		fin, err = r.runEnriquecerAtos(ctx)
	case "licitacoes-completo":
		fin, err = r.runLicitacoesCompleto(ctx, coletaID)
	case "siorg":
		fin, err = r.runSIORG(ctx, coletaID)
	case "siconfi":
		fin, err = r.runSICONFI(ctx, coletaID)
	case "economia-bcb":
		fin, err = r.runEconomiaBCB(ctx, coletaID)
	case "querido-diario":
		fin, err = r.runQueridoDiario(ctx, coletaID)
	case "lexml":
		fin, err = r.runLexML(ctx, coletaID)
	case "tcers":
		fin, err = r.runTCERS(ctx, coletaID)
	case "saude-cnes":
		fin, err = r.runSaudeCNES(ctx, coletaID)
	case "educacao-fnde":
		fin, err = r.runEducacaoFNDE(ctx, coletaID)
	case "ambiente-ibama":
		fin, err = r.runAmbienteIBAMA(ctx, coletaID)
	case "trabalho-lista-suja":
		fin, err = r.runTrabalhoListaSuja(ctx, coletaID)
	case "ciencia-salic":
		fin, err = r.runCienciaSALIC(ctx, coletaID)
	case "reguladoras-ckan":
		fin, err = r.runReguladorasCKAN(ctx, coletaID)
	case "transparencia-estadual":
		fin, err = r.runTransparenciaEstadual(ctx, coletaID)
	case "transparencia-municipal":
		fin, err = r.runTransparenciaMunicipal(ctx, coletaID)
	case "transporte-rab":
		fin, err = r.runTransporteRAB(ctx, coletaID)
	case "judiciario-datajud":
		fin, err = r.runJudiciarioDataJud(ctx, coletaID)
	case "controle-pgfn":
		fin, err = r.runControlePGFN(ctx, coletaID)
	case "precos-anp":
		fin, err = r.runPrecosANP(ctx, coletaID)
	case "transferegov":
		fin, err = r.runTransferegov(ctx, coletaID)
	case "ibge":
		fin, err = r.runIBGE(ctx, coletaID)
	case "cgu-sancoes":
		fin, err = r.runCGUSancoes(ctx, coletaID)
	case "controle-tcu":
		fin, err = r.runControleTCU(ctx, coletaID)
	case "catmat":
		fin, err = r.runCATMAT(ctx, coletaID)
	case "catser":
		fin, err = r.runCATSER(ctx, coletaID)
	case "pncp":
		fin, err = r.runPNCPWindow(ctx, coletaID, time.Now().AddDate(0, 0, -30), time.Now(), false)
	case "pncp-historico":
		fin, err = r.runPNCPHistorico(ctx, coletaID)
	case "classificar-itens-pncp":
		fin, err = r.runClassificarItensPNCP(ctx)
	case "camara":
		fin, err = r.runCamara(ctx, coletaID)
	case "senado":
		fin, err = r.runSenado(ctx, coletaID)
	case "tse":
		fin, err = r.runTSE(ctx, coletaID)
	case "receita-cnpj":
		fin, err = r.runReceitaCNPJShard0(ctx, coletaID)
	case "receita-cnpj-completo":
		fin, err = r.runReceitaCNPJCompleto(ctx, coletaID)
	}

	fin.DuracaoMs = time.Since(start).Milliseconds()
	if err != nil {
		fin.Status = "error"
		fin.ResumoErro = err.Error()
		fin.ErrosCount++
	} else if fin.Status == "" {
		fin.Status = "success"
	}

	_ = r.store.FinishColeta(context.Background(), coletaID, fin)
	return err
}

func (r *Runner) runIBGE(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	// UFs e Municipios sao downloads independentes: em paralelo.
	type ibgeFetch[T any] struct {
		res T
		err error
	}
	ufsCh := make(chan ibgeFetch[*ibge.UFsResult], 1)
	munCh := make(chan ibgeFetch[*ibge.MunicipiosResult], 1)
	go func() {
		res, err := r.ibgeClient.UFs(ctx)
		ufsCh <- ibgeFetch[*ibge.UFsResult]{res, err}
	}()
	go func() {
		res, err := r.ibgeClient.Municipios(ctx)
		munCh <- ibgeFetch[*ibge.MunicipiosResult]{res, err}
	}()
	ufsGot := <-ufsCh
	munGot := <-munCh
	if ufsGot.err != nil {
		return db.ColetaFinish{}, ufsGot.err
	}
	ufsRes := ufsGot.res
	ufItems := make([]db.UFItem, 0, len(ufsRes.UFs))
	for _, u := range ufsRes.UFs {
		ufItems = append(ufItems, db.UFItem{
			CodigoIBGE: u.ID,
			Sigla:      u.Sigla,
			Nome:       u.Nome,
			Regiao:     u.Regiao.Nome,
			ColetaID:   coletaID,
		})
	}
	ufWritten, err := r.store.UpsertUFs(ctx, ufItems)
	if err != nil {
		return db.ColetaFinish{}, err
	}

	if munGot.err != nil {
		return db.ColetaFinish{}, munGot.err
	}
	munRes := munGot.res
	munItems := make([]db.MunicipioItem, 0, len(munRes.Municipios))
	for _, m := range munRes.Municipios {
		sigla := ""
		if uf, ok := m.UF(); ok {
			sigla = uf.Sigla
		}
		munItems = append(munItems, db.MunicipioItem{
			CodigoIBGE:      m.ID,
			Nome:            m.Nome,
			NomeNormalizado: identificadores.NormalizeName(m.Nome),
			UFSigla:         sigla,
			ColetaID:        coletaID,
		})
	}
	munWritten, err := r.store.UpsertMunicipios(ctx, munItems)
	if err != nil {
		return db.ColetaFinish{}, err
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(ufsRes.UFs) + len(munRes.Municipios)),
		RegistrosGravados: ufWritten + munWritten,
		URLOrigem:         munRes.Manifest.URL,
		SHA256:            munRes.Manifest.SHA256,
		ETag:              munRes.Manifest.ETag,
		Licenca:           munRes.Manifest.License,
	}, nil
}

func (r *Runner) runCGUSancoes(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	var batch []db.SancaoItem
	var totalRead, totalWritten int64
	var reqs int64

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.UpsertSancoes(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}

	var metaCEIS *transparenciacgu.SnapshotMeta
	var errCEIS error
	for offset := 0; offset <= 5; offset++ {
		day := time.Now().AddDate(0, 0, -offset).Format("20060102")
		reqs++
		r.setProgress("cgu-sancoes", "Baixando CEIS "+day, reqs, totalRead)
		metaCEIS, errCEIS = r.cguClient.StreamCEIS(ctx, transparenciacgu.SnapshotOptions{
			Date: day,
		}, func(rec transparenciacgu.CEISRecord) error {
			totalRead++
			if totalRead%1000 == 0 {
				r.setProgress("cgu-sancoes", "Processando CEIS "+day, reqs, totalRead)
			}
			doc := rec.CPFCNPJDigits
			if doc == "" {
				doc = rec.CPFCNPJ
			}
			batch = append(batch, db.SancaoItem{
				Cadastro:         "CEIS",
				Documento:        doc,
				Nome:             rec.Nome,
				OrgaoSancionador: rec.OrgaoSancionador,
				TipoSancao:       rec.TipoSancao,
				DataInicio:       rec.DataInicioSancao,
				DataFim:          rec.DataFinalSancao,
				SnapshotData:     rec.SnapshotDate,
				ColetaID:         coletaID,
			})
			if len(batch) >= 500 {
				return flush()
			}
			return nil
		})
		if errCEIS == nil {
			break
		}
	}
	if errCEIS != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, errCEIS
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}

	var errCNEP error
	for offset := 0; offset <= 5; offset++ {
		day := time.Now().AddDate(0, 0, -offset).Format("20060102")
		_, errCNEP = r.cguClient.StreamCNEP(ctx, transparenciacgu.SnapshotOptions{
			Date: day,
		}, func(rec transparenciacgu.CNEPRecord) error {
			totalRead++
			doc := rec.CPFCNPJDigits
			if doc == "" {
				doc = rec.CPFCNPJ
			}
			batch = append(batch, db.SancaoItem{
				Cadastro:         "CNEP",
				Documento:        doc,
				Nome:             rec.Nome,
				OrgaoSancionador: rec.OrgaoSancionador,
				TipoSancao:       rec.TipoSancao,
				DataInicio:       rec.DataInicioSancao,
				DataFim:          rec.DataFinalSancao,
				SnapshotData:     rec.SnapshotDate,
				ColetaID:         coletaID,
			})
			if len(batch) >= 500 {
				return flush()
			}
			return nil
		})
		if errCNEP == nil {
			break
		}
	}
	if errCNEP != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, errCNEP
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}

	fin := db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	}
	if metaCEIS != nil {
		fin.URLOrigem = metaCEIS.Manifest.URL
		fin.SHA256 = metaCEIS.Manifest.SHA256
		fin.ETag = metaCEIS.Manifest.ETag
		fin.Licenca = metaCEIS.Manifest.License
	}
	return fin, nil
}

func (r *Runner) runControleTCU(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	var batch []db.SancaoItem
	var totalRead, totalWritten int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.UpsertSancoes(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}

	man, err := r.tcuClient.StreamLicitantesInidoneos(ctx, func(it tcu.LicitanteInidoneo) error {
		totalRead++
		batch = append(batch, db.SancaoItem{
			Cadastro:         "TCU_INIDONEOS",
			Documento:        it.CPFCNPJ,
			Nome:             it.Nome,
			OrgaoSancionador: "TCU",
			TipoSancao:       "Licitante Inidoneo (Art. 46 Lei 8.443/92)",
			DataInicio:       it.DataInicio,
			DataFim:          it.DataFinal,
			SnapshotData:     it.SnapshotAt,
			ColetaID:         coletaID,
		})
		if len(batch) >= 500 {
			return flush()
		}
		return nil
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{}, err
	}

	if _, err := r.tcuClient.StreamInabilitados(ctx, func(it tcu.Inabilitado) error {
		totalRead++
		batch = append(batch, db.SancaoItem{
			Cadastro:         "TCU_INABILITADOS",
			Documento:        it.CPF,
			Nome:             it.Nome,
			OrgaoSancionador: "TCU",
			TipoSancao:       "Inabilitado Cargo Comissao (Art. 60 Lei 8.443/92)",
			DataInicio:       it.DataInicio,
			DataFim:          it.DataFinal,
			SnapshotData:     it.SnapshotAt,
			ColetaID:         coletaID,
		})
		if len(batch) >= 500 {
			return flush()
		}
		return nil
	}); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{}, err
	}

	if _, err := r.tcuClient.StreamContasIrregulares(ctx, func(it tcu.ContaIrregular) error {
		totalRead++
		batch = append(batch, db.SancaoItem{
			Cadastro:         "TCU_CADIRREG",
			Documento:        it.CPFCNPJ,
			Nome:             it.Nome,
			OrgaoSancionador: "TCU",
			TipoSancao:       "Contas Irregulares (CADIRREG)",
			DataInicio:       it.DataJulgamento,
			DataFim:          it.DataFinal,
			SnapshotData:     it.SnapshotAt,
			ColetaID:         coletaID,
		})
		if len(batch) >= 500 {
			return flush()
		}
		return nil
	}); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{}, err
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         man.URL,
		SHA256:            man.SHA256,
		Licenca:           man.License,
	}, nil
}

func (r *Runner) runCATMAT(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	janela := time.Now().Format("2006-01")
	if done, _ := r.store.IsCheckpointDone(ctx, "catmat", janela); done {
		r.setProgress("catmat", "CATMAT ja atualizado neste mes ("+janela+")", 0, 0)
		return db.ColetaFinish{Status: "success"}, nil
	}

	status := true
	var totalRead, totalWritten int64
	var firstURL, firstSHA, firstLic string

	for page := 1; ; page++ {
		r.setProgress("catmat", fmt.Sprintf("CATMAT pagina %d", page), int64(page), totalRead)
		items, manifests, err := r.comprasgovClient.CATMAT(ctx, comprasgov.CATMATParams{
			StatusItem:      &status,
			Pagina:          page,
			TamanhoPagina:   500,
			MaxPages:        1,
			AllowUnfiltered: true,
			CacheDays:       30,
		})
		if err != nil {
			if totalWritten > 0 {
				break
			}
			return db.ColetaFinish{}, err
		}
		if len(items) == 0 {
			break
		}
		if firstURL == "" && len(manifests) > 0 {
			firstURL = manifests[0].URL
			firstSHA = manifests[0].SHA256
			firstLic = manifests[0].License
		}
		rows := make([]db.CatalogoItem, 0, len(items))
		for _, it := range items {
			rows = append(rows, db.CatalogoItem{
				Tipo:                 "CATMAT",
				Codigo:               strconv.Itoa(it.CodigoItem),
				Descricao:            it.DescricaoItem,
				DescricaoNormalizada: identificadores.NormalizeName(it.DescricaoItem),
				Grupo:                it.NomeGrupo,
				Classe:               it.NomeClasse,
				PDM:                  it.NomePDM,
				Ativo:                it.StatusItem,
				ColetaID:             coletaID,
			})
		}
		written, err := r.store.UpsertCatalogoItems(ctx, rows)
		if err != nil {
			return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
		}
		totalRead += int64(len(items))
		totalWritten += written
		if len(items) < 500 {
			break
		}
	}

	_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
		Fonte:             "catmat",
		Janela:            janela,
		Status:            "done",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	})
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         firstURL,
		SHA256:            firstSHA,
		Licenca:           firstLic,
	}, nil
}

func (r *Runner) runCATSER(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	janela := time.Now().Format("2006-01")
	if done, _ := r.store.IsCheckpointDone(ctx, "catser", janela); done {
		r.setProgress("catser", "CATSER ja atualizado neste mes ("+janela+")", 0, 0)
		return db.ColetaFinish{Status: "success"}, nil
	}

	status := true
	var totalRead, totalWritten int64
	var firstURL, firstSHA, firstLic string

	for page := 1; ; page++ {
		r.setProgress("catser", fmt.Sprintf("CATSER pagina %d", page), int64(page), totalRead)
		items, manifests, err := r.comprasgovClient.CATSER(ctx, comprasgov.CATSERParams{
			StatusServico: &status,
			Pagina:        page,
			TamanhoPagina: 500,
			MaxPages:      1,
			CacheDays:     30,
		})
		if err != nil {
			if totalWritten > 0 {
				break
			}
			return db.ColetaFinish{}, err
		}
		if len(items) == 0 {
			break
		}
		if firstURL == "" && len(manifests) > 0 {
			firstURL = manifests[0].URL
			firstSHA = manifests[0].SHA256
			firstLic = manifests[0].License
		}
		rows := make([]db.CatalogoItem, 0, len(items))
		for _, it := range items {
			rows = append(rows, db.CatalogoItem{
				Tipo:                 "CATSER",
				Codigo:               strconv.Itoa(it.CodigoServico),
				Descricao:            it.NomeServico,
				DescricaoNormalizada: identificadores.NormalizeName(it.NomeServico),
				Grupo:                it.NomeGrupo,
				Classe:               it.NomeClasse,
				PDM:                  it.NomeSubclasse,
				Ativo:                it.StatusServico,
				ColetaID:             coletaID,
			})
		}
		written, err := r.store.UpsertCatalogoItems(ctx, rows)
		if err != nil {
			return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
		}
		totalRead += int64(len(items))
		totalWritten += written
		if len(items) < 500 {
			break
		}
	}

	_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
		Fonte:             "catser",
		Janela:            janela,
		Status:            "done",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	})
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         firstURL,
		SHA256:            firstSHA,
		Licenca:           firstLic,
	}, nil
}

// runPNCPWindow fetches only contracted/homologated procurements and their separate items.
func (r *Runner) runPNCPWindow(ctx context.Context, coletaID int64, start, end time.Time, fullScan bool) (db.ColetaFinish, error) {
	modalidades := []int{6, 8, 9, 4, 7, 5, 1, 12}
	maxPages := 3
	if fullScan {
		maxPages = 0
	}

	var totalRead, totalWritten int64
	var firstURL, firstSHA, firstLic string
	var successes int
	var reqs int64
	var lastErr error

	// Fase 1 (paralela, max. 4 downloads simultaneos): baixa todas as
	// modalidades. As modalidades sao consultas independentes entre si.
	r.setProgress("pncp", fmt.Sprintf("PNCP %s..%s baixando %d modalidades em paralelo", start.Format("2006-01-02"), end.Format("2006-01-02"), len(modalidades)), 0, 0)
	type modFetch struct {
		res *pncp.ContratacoesResult
		err error
	}
	fetched, _ := mapConcurrent(ctx, modalidades, 4, func(ctx context.Context, mod int) (modFetch, error) {
		res, err := r.pncpClient.ContratacoesPorPublicacao(ctx, pncp.ContratacoesParams{
			DataInicial:                 start.Format("20060102"),
			DataFinal:                   end.Format("20060102"),
			CodigoModalidadeContratacao: mod,
			TamanhoPagina:               500,
			MaxPages:                    maxPages,
		})
		return modFetch{res: res, err: err}, nil
	})
	reqs = int64(len(modalidades))

	// Fase 2 (sequencial, ordem deterministica das modalidades): grava as
	// contratacoes e acumula as homologadas aceitas para a fase de itens.
	var accepted []pncp.Contratacao
	for _, f := range fetched {
		if f.err != nil {
			lastErr = f.err
			continue
		}
		res := f.res
		successes++
		if firstURL == "" && len(res.Manifests) > 0 {
			firstURL = res.Manifests[0].URL
			firstSHA = res.Manifests[0].SHA256
			firstLic = res.Manifests[0].License
		}

		var contratacoesRows []db.ContratacaoPNCPItem
		var acceptedMod []pncp.Contratacao
		for _, c := range res.Contratacoes {
			totalRead++
			if c.ValorTotalHomologado == nil || *c.ValorTotalHomologado <= 0 {
				continue
			}
			acceptedMod = append(acceptedMod, c)

			var estCents int64
			if c.ValorTotalEstimado != nil {
				estCents = int64(math.Round(*c.ValorTotalEstimado * 100))
			}
			homCents := int64(math.Round(*c.ValorTotalHomologado * 100))
			var munIBGE *int
			if n, convErr := strconv.Atoi(strings.TrimSpace(c.UnidadeOrgao.CodigoIBGE)); convErr == nil && n > 0 {
				munIBGE = &n
			}
			var pubTime *time.Time
			if c.DataPublicacaoPNCP != "" {
				if t, parseErr := time.Parse("2006-01-02T15:04:05", c.DataPublicacaoPNCP); parseErr == nil {
					pubTime = &t
				}
			}
			contratacoesRows = append(contratacoesRows, db.ContratacaoPNCPItem{
				NumeroControlePNCP:      c.NumeroControlePNCP,
				CNPJOrgao:               c.OrgaoEntidade.CNPJ,
				NomeOrgao:               c.OrgaoEntidade.RazaoSocial,
				UF:                      c.UnidadeOrgao.UFSigla,
				MunicipioIBGE:           munIBGE,
				Modalidade:              c.ModalidadeNome,
				Objeto:                  c.ObjetoCompra,
				DataPublicacao:          pubTime,
				ValorEstimadoCentavos:   estCents,
				ValorHomologadoCentavos: homCents,
				ColetaID:                coletaID,
			})
		}

		if len(contratacoesRows) > 0 {
			w, err := r.store.UpsertContratacoesPNCP(ctx, contratacoesRows)
			if err != nil {
				return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
			}
			totalWritten += w
		}
		accepted = append(accepted, acceptedMod...)
	}

	// Fase 3 (paralela, max. 8 downloads simultaneos): baixa os itens de
	// cada contratacao aceita. Antes isso era um loop sequencial de uma
	// requisicao por contratacao (o N+1 desta fonte). A gravacao continua
	// sequencial, na ordem das contratacoes.
	r.setProgress("pncp", fmt.Sprintf("PNCP baixando itens de %d contratacoes em paralelo", len(accepted)), reqs, totalRead)
	itensPorContratacao, _ := mapConcurrent(ctx, accepted, 8, func(ctx context.Context, c pncp.Contratacao) ([]db.ItemPNCPInput, error) {
		ref, refErr := c.Ref()
		if refErr != nil {
			return nil, nil
		}
		itRes, itErr := r.pncpClient.Itens(ctx, ref, pncp.ItensParams{TamanhoPagina: 500})
		if itErr != nil || len(itRes.Itens) == 0 {
			return nil, nil
		}
		itemRows := make([]db.ItemPNCPInput, 0, len(itRes.Itens))
		for _, it := range itRes.Itens {
			var qty float64
			if it.Quantidade != nil {
				qty = *it.Quantidade
			}
			var unitCents, totCents int64
			if it.ValorUnitarioEstimado != nil {
				unitCents = int64(math.Round(*it.ValorUnitarioEstimado * 100))
			}
			if it.ValorTotal != nil {
				totCents = int64(math.Round(*it.ValorTotal * 100))
			}
			itemRows = append(itemRows, db.ItemPNCPInput{
				NumeroControlePNCP:    c.NumeroControlePNCP,
				NumeroItem:            it.NumeroItem,
				Descricao:             it.Descricao,
				Unidade:               it.UnidadeMedida,
				Quantidade:            qty,
				ValorUnitarioCentavos: unitCents,
				ValorTotalCentavos:    totCents,
				CodigoCatalogo:        it.CatalogoCodigo,
				TipoCatalogo:          it.MaterialOuServico,
				ColetaID:              coletaID,
			})
		}
		return itemRows, nil
	})
	reqs += int64(len(accepted))
	for _, itemRows := range itensPorContratacao {
		if len(itemRows) == 0 {
			continue
		}
		if w, err := r.store.UpsertItensPNCP(ctx, itemRows); err == nil {
			totalWritten += w
		}
	}

	if successes == 0 && lastErr != nil {
		return db.ColetaFinish{}, lastErr
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         firstURL,
		SHA256:            firstSHA,
		Licenca:           firstLic,
	}, nil
}

func (r *Runner) runTudoBase(ctx context.Context) (db.ColetaFinish, error) {
	steps := []string{
		"ibge", "siorg", "siconfi", "economia-bcb", "cgu-sancoes",
		"catmat", "catser", "camara", "senado", "tse",
		"querido-diario", "transferegov", "saude-cnes", "ciencia-salic",
		"reguladoras-ckan", "transparencia-estadual", "precos-anp", "receita-cnpj",
	}
	// As etapas sao fontes independentes (APIs e tabelas distintas na
	// maioria): executar ate 4 ao mesmo tempo em vez de uma por vez.
	// O limite contem a pressao conjunta sobre as APIs e sobre o banco.
	const workers = 4
	r.setProgress("tudo-base", fmt.Sprintf("Executando %d etapas com ate %d em paralelo", len(steps), workers), 0, 0)
	type stepResult struct {
		step string
		err  error
	}
	jobs := make(chan string)
	results := make(chan stepResult, len(steps))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for step := range jobs {
				results <- stepResult{step: step, err: r.Run(ctx, step)}
			}
		}()
	}
	go func() {
		for _, step := range steps {
			if ctx.Err() != nil {
				break
			}
			jobs <- step
		}
		close(jobs)
	}()
	go func() {
		wg.Wait()
		close(results)
	}()
	var errs []string
	var okCount int64
	for res := range results {
		if res.err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", res.step, res.err))
		} else {
			okCount++
		}
		r.setProgress("tudo-base", fmt.Sprintf("Etapas concluidas: %d/%d (ultima: %s)", okCount+int64(len(errs)), len(steps), res.step), okCount+int64(len(errs)), okCount)
	}
	status := "success"
	if len(errs) > 0 && okCount > 0 {
		status = "partial"
	} else if len(errs) > 0 {
		return db.ColetaFinish{ErrosCount: int64(len(errs))}, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return db.ColetaFinish{
		Status:            status,
		RegistrosLidos:    int64(len(steps)),
		RegistrosGravados: okCount,
		ErrosCount:        int64(len(errs)),
		ResumoErro:        strings.Join(errs, "; "),
	}, nil
}

func (r *Runner) runLicitacoesCompleto(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	finHist, err := r.runPNCPHistorico(ctx, coletaID)
	if err != nil {
		return finHist, err
	}
	finCls, clsErr := r.runClassificarItensPNCP(ctx)
	if clsErr != nil {
		finHist.Status = "partial"
		finHist.ResumoErro = clsErr.Error()
		return finHist, nil
	}
	finHist.RegistrosLidos += finCls.RegistrosLidos
	finHist.RegistrosGravados += finCls.RegistrosGravados
	return finHist, nil
}

func (r *Runner) runEnriquecerPessoas(ctx context.Context) (db.ColetaFinish, error) {
	parls, err := r.store.ListParlamentares(ctx, 2000)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	start := time.Now()
	totalParls := int64(len(parls))
	var lidos, gravados int64
	for _, p := range parls {
		lidos++
		r.setEnrichProgress("enriquecer-pessoas", "Cruzando "+p.Nome, lidos, totalParls, start)
		_ = r.store.UpsertPessoaVinculo(ctx, p.Nome, p.NomeNormalizado, p.CPFHash, p.UF, p.Casa, p.IDCasa, "cadastro_oficial", 1.0)
		gravados++

		cands, err := r.store.ListCandidaturasPorNomeUF(ctx, p.NomeNormalizado, p.UF, 5)
		if err != nil || len(cands) == 0 {
			continue
		}
		recA := er.PersonRecord{
			Fonte:      p.Casa,
			RegistroID: p.IDCasa,
			Nome:       p.Nome,
			UF:         p.UF,
			Partido:    p.Partido,
		}
		for _, c := range cands {
			recB := er.PersonRecord{
				Fonte:      fmt.Sprintf("tse_%d", c.Ano),
				RegistroID: c.SQCandidato,
				Nome:       c.Nome,
				UF:         c.UF,
				Partido:    c.Partido,
			}
			m := r.matcher.Compare(ctx, recA, recB)
			if m.Decision == er.DecisionReject {
				continue
			}
			if m.Decision == er.DecisionAutoMerge && p.CPFHash != "" && p.CPFHash == c.CPFHash {
				_ = r.store.UpsertPessoaVinculo(ctx, c.Nome, p.NomeNormalizado, c.CPFHash, c.UF, recB.Fonte, c.SQCandidato, "chave_forte", 1.0)
				gravados++
				continue
			}
			dadosA, _ := json.Marshal(recA)
			dadosB, _ := json.Marshal(recB)
			sinais, _ := json.Marshal(m.Signals)
			sug, _ := json.Marshal(m.LLM)
			if _, revErr := r.store.CreateRevisaoMatch(ctx, db.RevisaoMatchInput{
				EntidadeTipo: "pessoa",
				OrigemA:      recA.Fonte + ":" + recA.RegistroID,
				OrigemB:      recB.Fonte + ":" + recB.RegistroID,
				DadosA:       dadosA,
				DadosB:       dadosB,
				Score:        m.Score,
				Sinais:       sinais,
				SugestaoIA:   sug,
			}); revErr == nil {
				gravados++
			}
		}
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    lidos,
		RegistrosGravados: gravados,
	}, nil
}

func (r *Runner) runPNCPHistorico(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	cur := time.Date(2021, 8, 1, 0, 0, 0, 0, time.UTC)
	now := time.Now().UTC()
	var totalRead, totalWritten int64

	for !cur.After(now) {
		janela := cur.Format("2006-01")
		done, err := r.store.IsCheckpointDone(ctx, "pncp-historico", janela)
		if err == nil && done {
			cur = cur.AddDate(0, 1, 0)
			continue
		}
		monthEnd := cur.AddDate(0, 1, -1)
		if monthEnd.After(now) {
			monthEnd = now
		}

		fin, winErr := r.runPNCPWindow(ctx, coletaID, cur, monthEnd, true)
		totalRead += fin.RegistrosLidos
		totalWritten += fin.RegistrosGravados

		cpStatus := "done"
		cpErr := ""
		if winErr != nil {
			cpStatus = "error"
			cpErr = winErr.Error()
		}
		_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
			Fonte:             "pncp-historico",
			Janela:            janela,
			Status:            cpStatus,
			RegistrosLidos:    fin.RegistrosLidos,
			RegistrosGravados: fin.RegistrosGravados,
			Erro:              cpErr,
		})
		cur = cur.AddDate(0, 1, 0)
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	}, nil
}

func (r *Runner) runClassificarItensPNCP(ctx context.Context) (db.ColetaFinish, error) {
	if r.classifier == nil {
		return db.ColetaFinish{}, fmt.Errorf("classificador nao configurado")
	}
	start := time.Now()
	var totalRead, totalUpdated int64
	for {
		pending, err := r.store.ListItensPNCPNaoClassificados(ctx, 200)
		if err != nil {
			return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalUpdated}, err
		}
		if len(pending) == 0 {
			break
		}
		totalEst := totalRead + int64(len(pending))
		for _, it := range pending {
			totalRead++
			r.setEnrichProgress("classificar-itens-pncp", fmt.Sprintf("Classificando item #%d", it.ID), totalRead, totalEst, start)
			res, clsErr := r.classifier.Classify(ctx, "", it.Descricao)
			if clsErr != nil {
				continue
			}
			codigo := "SEM_MATCH"
			var conf float64
			if len(res.Sugestoes) > 0 {
				codigo = res.Sugestoes[0].Tipo + ":" + res.Sugestoes[0].Codigo
				conf = res.Sugestoes[0].Confianca
			}
			if err := r.store.UpdateItemPNCPClassificacao(ctx, it.ID, codigo, conf, res.Metodo); err == nil {
				totalUpdated++
			}
		}
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalUpdated,
	}, nil
}

func (r *Runner) runCamara(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	var totalRead, totalWritten int64
	var firstManifest coleta.Manifest
	seenDep := make(map[string]bool)

	// 1. Legislaturas 53..57 (2007-2027) via API v2 paginada sobre coleta.Client
	for leg := 53; leg <= 57; leg++ {
		r.setProgress("camara", fmt.Sprintf("Camara legislatura %d", leg), int64(leg-52), totalRead)
		nextURL := fmt.Sprintf("https://dadosabertos.camara.leg.br/api/v2/deputados?idLegislatura=%d&itens=100", leg)
		var batch []db.ParlamentarItem
		visited := make(map[string]bool)
		for nextURL != "" && !visited[nextURL] {
			visited[nextURL] = true
			var page struct {
				Dados []camara.Deputado `json:"dados"`
				Links []struct {
					Rel  string `json:"rel"`
					Href string `json:"href"`
				} `json:"links"`
			}
			man, err := r.coleta.GetJSON(ctx, nextURL, coleta.FetchOptions{CacheDays: 7}, &page)
			if err != nil {
				break
			}
			if firstManifest.URL == "" {
				firstManifest = man
			}
			for _, d := range page.Dados {
				idStr := strconv.Itoa(d.ID)
				if seenDep[idStr] {
					continue
				}
				seenDep[idStr] = true
				totalRead++
				batch = append(batch, db.ParlamentarItem{
					Casa:            "camara",
					IDCasa:          idStr,
					Nome:            d.Nome,
					NomeNormalizado: identificadores.NormalizeName(d.Nome),
					Partido:         d.SiglaPartido,
					UF:              d.SiglaUF,
					URLFoto:         d.URLFoto,
					ColetaID:        coletaID,
				})
			}
			nextURL = ""
			for _, l := range page.Links {
				if l.Rel == "next" && l.Href != "" {
					nextURL = l.Href
					break
				}
			}
		}
		if len(batch) > 0 {
			if w, err := r.store.UpsertParlamentares(ctx, batch); err == nil {
				totalWritten += w
			}
		}
	}

	// 2. CEAP anual desde 2009 (ano inicial disponivel na Camara)
	currentYear := time.Now().Year()
	for year := 2009; year <= currentYear; year++ {
		janela := strconv.Itoa(year)
		if done, _ := r.store.IsCheckpointDone(ctx, "camara-ceap", janela); done && year < currentYear {
			continue
		}
		r.setProgress("camara", fmt.Sprintf("Camara CEAP %d", year), int64(year-2008), totalRead)
		var batch []db.DespesaParlamentarItem
		var yRead, yWritten int64
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			n, err := r.store.UpsertDespesasParlamentares(ctx, batch)
			yWritten += n
			batch = batch[:0]
			return err
		}

		_, ceapErr := r.camaraClient.StreamCEAP(ctx, year, func(rec camara.CEAPRecord) error {
			yRead++
			if yRead%5000 == 0 {
				r.setProgress("camara", fmt.Sprintf("Camara CEAP %d", year), int64(year-2008), totalRead+yRead)
			}
			idCasa := rec.IdeCadastro
			if idCasa == "" {
				idCasa = "lideranca"
			}
			batch = append(batch, db.DespesaParlamentarItem{
				Casa:           "camara",
				IDCasa:         idCasa,
				Ano:            rec.Year,
				Mes:            rec.Month,
				FornecedorNome: rec.Supplier,
				FornecedorDoc:  rec.SupplierID,
				Categoria:      rec.Category,
				ValorCentavos:  rec.Cents,
				ValorBruto:     rec.GrossAmountOriginal,
				DocumentoHash:  rec.ID,
				ColetaID:       coletaID,
			})
			if len(batch) >= 500 {
				return flush()
			}
			return nil
		})
		_ = flush()
		totalRead += yRead
		totalWritten += yWritten

		st := "done"
		errMsg := ""
		if ceapErr != nil {
			st = "error"
			errMsg = ceapErr.Error()
		}
		_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
			Fonte:             "camara-ceap",
			Janela:            janela,
			Status:            st,
			RegistrosLidos:    yRead,
			RegistrosGravados: yWritten,
			Erro:              errMsg,
		})
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         firstManifest.URL,
		SHA256:            firstManifest.SHA256,
		Licenca:           firstManifest.License,
	}, nil
}

func (r *Runner) runSenado(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	r.setProgress("senado", "Senadores atuais", 1, 0)
	res, err := r.senadoClient.SenadoresAtuais(ctx)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	seenSen := make(map[string]bool)
	parl := make([]db.ParlamentarItem, 0, len(res.Senadores))
	for _, s := range res.Senadores {
		id := s.IdentificacaoParlamentar
		nome := id.NomeCompletoParlamentar
		if nome == "" {
			nome = id.NomeParlamentar
		}
		seenSen[id.CodigoParlamentar] = true
		parl = append(parl, db.ParlamentarItem{
			Casa:            "senado",
			IDCasa:          id.CodigoParlamentar,
			Nome:            nome,
			NomeNormalizado: identificadores.NormalizeName(nome),
			Partido:         id.SiglaPartidoParlamentar,
			UF:              id.UfParlamentar,
			URLFoto:         id.UrlFotoParlamentar,
			ColetaID:        coletaID,
		})
	}
	written, err := r.store.UpsertParlamentares(ctx, parl)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	totalRead := int64(len(res.Senadores))
	totalWritten := written

	currentYear := time.Now().Year()
	for year := 2008; year <= currentYear; year++ {
		janela := strconv.Itoa(year)
		if done, _ := r.store.IsCheckpointDone(ctx, "senado-ceaps", janela); done && year < currentYear {
			continue
		}
		r.setProgress("senado", fmt.Sprintf("Senado CEAPS %d", year), int64(year-2007), totalRead)
		ceaps, ceapsErr := r.senadoClient.DespesasCEAPS(ctx, year)
		var yRead, yWritten int64
		if ceapsErr == nil && len(ceaps.Despesas) > 0 {
			yRead = int64(len(ceaps.Despesas))
			var histSen []db.ParlamentarItem
			rows := make([]db.DespesaParlamentarItem, 0, len(ceaps.Despesas))
			for _, d := range ceaps.Despesas {
				if d.CodSenador != "" && !seenSen[d.CodSenador] && d.Senador != "" {
					seenSen[d.CodSenador] = true
					histSen = append(histSen, db.ParlamentarItem{
						Casa:            "senado",
						IDCasa:          d.CodSenador,
						Nome:            d.Senador,
						NomeNormalizado: identificadores.NormalizeName(d.Senador),
						ColetaID:        coletaID,
					})
				}
				rows = append(rows, db.DespesaParlamentarItem{
					Casa:           "senado",
					IDCasa:         d.CodSenador,
					Ano:            d.Ano,
					Mes:            d.Mes,
					FornecedorNome: d.Fornecedor,
					FornecedorDoc:  d.CpfCnpj,
					Categoria:      d.TipoDespesa,
					ValorCentavos:  d.ValorReembolsadoCents,
					DocumentoHash:  hashString(fmt.Sprintf("%s|%d|%d|%s|%d|%s", d.CodSenador, d.Ano, d.Mes, d.Documento, d.ValorReembolsadoCents, d.ID)),
					ColetaID:       coletaID,
				})
			}
			if len(histSen) > 0 {
				_, _ = r.store.UpsertParlamentares(ctx, histSen)
			}
			yWritten, _ = r.store.UpsertDespesasParlamentares(ctx, rows)
		}
		totalRead += yRead
		totalWritten += yWritten

		st := "done"
		errMsg := ""
		if ceapsErr != nil {
			st = "error"
			errMsg = ceapsErr.Error()
		}
		_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
			Fonte:             "senado-ceaps",
			Janela:            janela,
			Status:            st,
			RegistrosLidos:    yRead,
			RegistrosGravados: yWritten,
			Erro:              errMsg,
		})
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         res.Manifest.URL,
		SHA256:            res.Manifest.SHA256,
		Licenca:           res.Manifest.License,
	}, nil
}

func (r *Runner) runTSE(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	years := []int{2008, 2010, 2012, 2014, 2016, 2018, 2020, 2022, 2024}
	var totalRead, totalWritten int64
	for idx, year := range years {
		janela := strconv.Itoa(year)
		if done, _ := r.store.IsCheckpointDone(ctx, "tse-candidatos", janela); done {
			continue
		}
		r.setProgress("tse", fmt.Sprintf("TSE Candidatos %d", year), int64(idx+1), totalRead)
		var batch []db.CandidaturaTSEItem
		var yRead, yWritten int64
		flush := func() error {
			if len(batch) == 0 {
				return nil
			}
			n, err := r.store.UpsertCandidaturasTSE(ctx, batch)
			yWritten += n
			batch = batch[:0]
			return err
		}
		err := r.tseClient.StreamCandidatos(ctx, year, func(c tse.Candidato) error {
			yRead++
			if yRead%10000 == 0 {
				r.setProgress("tse", fmt.Sprintf("TSE Candidatos %d", year), int64(idx+1), totalRead+yRead)
			}
			var cpfHash string
			if cpf, cpfErr := identificadores.ParseCPF(c.CPF); cpfErr == nil {
				cpfHash = cpf.NamespacedKey("respublica-br")
			}
			batch = append(batch, db.CandidaturaTSEItem{
				Ano:         c.Year,
				SQCandidato: c.SQCandidato,
				UF:          c.UF,
				Cargo:       c.Cargo,
				Nome:        c.Nome,
				NomeUrna:    c.NomeUrna,
				Partido:     c.Partido,
				CPFHash:     cpfHash,
				Situacao:    c.SituacaoCandidatura,
				ColetaID:    coletaID,
			})
			if len(batch) >= 500 {
				return flush()
			}
			return nil
		})
		_ = flush()
		totalRead += yRead
		totalWritten += yWritten

		st := "done"
		errMsg := ""
		if err != nil {
			st = "error"
			errMsg = err.Error()
		}
		_ = r.store.SaveCheckpoint(ctx, db.CheckpointRecord{
			Fonte:             "tse-candidatos",
			Janela:            janela,
			Status:            st,
			RegistrosLidos:    yRead,
			RegistrosGravados: yWritten,
			Erro:              errMsg,
		})
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	}, nil
}

func (r *Runner) resolveRFBSnapshot(ctx context.Context) (string, error) {
	if snap, err := r.rfbClient.LatestSnapshot(ctx); err == nil && snap != "" {
		return snap, nil
	}
	now := time.Now().UTC()
	for i := 0; i < 6; i++ {
		snap := now.AddDate(0, -i, 0).Format("2006-01")
		url, err := r.rfbClient.EmpresasURL(snap, 0)
		if err != nil {
			continue
		}
		hCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		head, headErr := r.coleta.Head(hCtx, url, coleta.FetchOptions{})
		cancel()
		if headErr == nil && head.HTTPStatus >= 200 && head.HTTPStatus < 400 {
			return snap, nil
		}
	}
	return "", fmt.Errorf("nao foi possivel localizar snapshot RFB ativo (verifique RFB_BASE_URL)")
}

func (r *Runner) runReceitaCNPJShard0(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	snapshot, err := r.resolveRFBSnapshot(ctx)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	return r.ingestEmpresasShard(ctx, coletaID, snapshot, 0)
}

func (r *Runner) runReceitaCNPJCompleto(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	snapshot, err := r.resolveRFBSnapshot(ctx)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	var totalRead, totalWritten int64
	saveCP := func(janela string, fin db.ColetaFinish, err error) {
		cp := db.CheckpointRecord{
			Fonte:             "receita-cnpj-completo",
			Janela:            janela,
			Status:            "done",
			RegistrosLidos:    fin.RegistrosLidos,
			RegistrosGravados: fin.RegistrosGravados,
		}
		if err != nil {
			cp.Status = "error"
			cp.Erro = err.Error()
		}
		_ = r.store.SaveCheckpoint(ctx, cp)
	}

	for shard := 0; shard < 10; shard++ {
		jEmp := fmt.Sprintf("%s:empresas:%d", snapshot, shard)
		if done, _ := r.store.IsCheckpointDone(ctx, "receita-cnpj-completo", jEmp); !done {
			fin, err := r.ingestEmpresasShard(ctx, coletaID, snapshot, shard)
			totalRead += fin.RegistrosLidos
			totalWritten += fin.RegistrosGravados
			saveCP(jEmp, fin, err)
		}
		jEst := fmt.Sprintf("%s:estabelecimentos:%d", snapshot, shard)
		if done, _ := r.store.IsCheckpointDone(ctx, "receita-cnpj-completo", jEst); !done {
			fin, err := r.ingestEstabelecimentosShard(ctx, coletaID, snapshot, shard)
			totalRead += fin.RegistrosLidos
			totalWritten += fin.RegistrosGravados
			saveCP(jEst, fin, err)
		}
		jSoc := fmt.Sprintf("%s:socios:%d", snapshot, shard)
		if done, _ := r.store.IsCheckpointDone(ctx, "receita-cnpj-completo", jSoc); !done {
			fin, err := r.ingestSociosShard(ctx, coletaID, snapshot, shard)
			totalRead += fin.RegistrosLidos
			totalWritten += fin.RegistrosGravados
			saveCP(jSoc, fin, err)
		}
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	}, nil
}

func (r *Runner) ingestEmpresasShard(ctx context.Context, coletaID int64, snapshot string, shard int) (db.ColetaFinish, error) {
	var batch []db.EmpresaItem
	var totalRead, totalWritten int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.UpsertEmpresas(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}

	var err error
	for attempt := 1; attempt <= 2; attempt++ {
		batch = batch[:0]
		totalRead = 0
		r.setProgress("receita-cnpj", fmt.Sprintf("RFB %s Empresas shard %d (tentativa %d/2)", snapshot, shard, attempt), int64(attempt), totalRead)
		err = r.rfbClient.StreamEmpresasShard(ctx, snapshot, shard, func(e receitacnpj.Empresa) error {
			totalRead++
			if totalRead%5000 == 0 {
				r.setProgress("receita-cnpj", fmt.Sprintf("RFB %s Empresas shard %d", snapshot, shard), int64(attempt), totalRead)
			}
			batch = append(batch, db.EmpresaItem{
				CNPJRaiz:              e.CNPJBasico,
				RazaoSocial:           e.RazaoSocial,
				RazaoNormalizada:      identificadores.NormalizeName(e.RazaoSocial),
				NaturezaJuridica:      e.NaturezaJuridica,
				Porte:                 e.Porte,
				CapitalSocialCentavos: e.CapitalSocialCents,
				CapitalSocialBruto:    e.CapitalSocialRaw,
				Snapshot:              e.Snapshot,
				ColetaID:              coletaID,
			})
			if len(batch) >= 1000 {
				return flush()
			}
			return nil
		})
		if err == nil {
			break
		}
	}
	if err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}

	url, _ := r.rfbClient.EmpresasURL(snapshot, shard)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         url,
	}, nil
}

func (r *Runner) ingestEstabelecimentosShard(ctx context.Context, coletaID int64, snapshot string, shard int) (db.ColetaFinish, error) {
	var batch []db.EstabelecimentoItem
	var totalRead, totalWritten int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.UpsertEstabelecimentos(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}

	err := r.rfbClient.StreamEstabelecimentosShard(ctx, snapshot, shard, func(e receitacnpj.Estabelecimento) error {
		totalRead++
		batch = append(batch, db.EstabelecimentoItem{
			CNPJ:              e.CNPJ,
			CNPJRaiz:          e.CNPJBasico,
			Matriz:            e.IsMatriz(),
			NomeFantasia:      e.NomeFantasia,
			SituacaoCadastral: e.SituacaoCadastral,
			CNAEPrincipal:     e.CNAEFiscalPrincipal,
			UF:                e.UF,
			MunicipioRFB:      e.MunicipioRFB,
			Snapshot:          e.Snapshot,
			ColetaID:          coletaID,
		})
		if len(batch) >= 1000 {
			return flush()
		}
		return nil
	})
	if err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	return db.ColetaFinish{Status: "success", RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, nil
}

func (r *Runner) ingestSociosShard(ctx context.Context, coletaID int64, snapshot string, shard int) (db.ColetaFinish, error) {
	var batch []db.SocioItem
	var totalRead, totalWritten int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.InsertSocios(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}

	err := r.rfbClient.StreamSociosShard(ctx, snapshot, shard, func(s receitacnpj.Socio) error {
		totalRead++
		batch = append(batch, db.SocioItem{
			CNPJRaiz:           s.CNPJBasico,
			Nome:               s.NomeSocio,
			DocumentoMascarado: s.CPFCNPJSocio,
			Qualificacao:       s.QualificacaoSocio,
			FaixaEtaria:        s.FaixaEtaria,
			DataEntrada:        s.DataEntradaSociedade,
			Snapshot:           s.Snapshot,
			ColetaID:           coletaID,
		})
		if len(batch) >= 1000 {
			return flush()
		}
		return nil
	})
	if err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	if err := flush(); err != nil {
		return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
	}
	return db.ColetaFinish{Status: "success", RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, nil
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func isSupported(fonte string) bool {
	for _, s := range SupportedSources() {
		if s.Name == fonte {
			return true
		}
	}
	return false
}
