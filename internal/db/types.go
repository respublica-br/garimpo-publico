package db

import (
	"context"
	"encoding/json"
	"time"
)

// ColetaRecord represents one data ingestion run and its provenance metadata.
type ColetaRecord struct {
	ID                int64           `json:"id"`
	Fonte             string          `json:"fonte"`
	Escopo            string          `json:"escopo"`
	Status            string          `json:"status"`
	IniciadaEm        time.Time       `json:"iniciada_em"`
	FinalizadaEm      *time.Time      `json:"finalizada_em,omitempty"`
	DuracaoMs         int64           `json:"duracao_ms"`
	RegistrosLidos    int64           `json:"registros_lidos"`
	RegistrosGravados int64           `json:"registros_gravados"`
	ErrosCount        int64           `json:"erros_count"`
	URLOrigem         string          `json:"url_origem"`
	SHA256            string          `json:"sha256"`
	ETag              string          `json:"etag"`
	Licenca           string          `json:"licenca"`
	ResumoErro        string          `json:"resumo_erro"`
	Metadados         json.RawMessage `json:"metadados"`
}

// ColetaFinish holds final counters and provenance written when a coleta completes.
type ColetaFinish struct {
	Status            string
	DuracaoMs         int64
	RegistrosLidos    int64
	RegistrosGravados int64
	ErrosCount        int64
	URLOrigem         string
	SHA256            string
	ETag              string
	Licenca           string
	ResumoErro        string
	Metadados         json.RawMessage
}

// IAExecucaoInput records one local/remote LLM execution for token and latency tracking.
type IAExecucaoInput struct {
	Tarefa           string
	Provedor         string
	Modelo           string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	DuracaoMs        int64
	TokPerSec        float64
	ParseOK          bool
	Erro             string
	ReferenciaTipo   string
	ReferenciaID     string
}

// IADailyStat aggregates token usage and performance per day.
type IADailyStat struct {
	Dia              string  `json:"dia"`
	Chamadas         int64   `json:"chamadas"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	AvgDuracaoMs     float64 `json:"avg_duracao_ms"`
}

// IATaskStat aggregates token usage and quality per task.
type IATaskStat struct {
	Tarefa       string  `json:"tarefa"`
	Chamadas     int64   `json:"chamadas"`
	TotalTokens  int64   `json:"total_tokens"`
	AvgDuracaoMs float64 `json:"avg_duracao_ms"`
	AvgTokPerSec float64 `json:"avg_tok_per_sec"`
	ParseOKRate  float64 `json:"parse_ok_rate"`
}

// IAMetrics summarizes AI telemetry over a time window.
type IAMetrics struct {
	Days             int           `json:"days"`
	TotalChamadas    int64         `json:"total_chamadas"`
	TotalTokens      int64         `json:"total_tokens"`
	PromptTokens     int64         `json:"prompt_tokens"`
	CompletionTokens int64         `json:"completion_tokens"`
	AvgTokPerSec     float64       `json:"avg_tok_per_sec"`
	ParseOKRate      float64       `json:"parse_ok_rate"`
	PorDia           []IADailyStat `json:"por_dia"`
	PorTarefa        []IATaskStat  `json:"por_tarefa"`
}

// DBStats summarizes entity counts and database size.
type DBStats struct {
	DatabaseBytes          int64 `json:"database_bytes"`
	UFs                    int64 `json:"ufs"`
	Municipios             int64 `json:"municipios"`
	Empresas               int64 `json:"empresas"`
	Estabelecimentos       int64 `json:"estabelecimentos"`
	Socios                 int64 `json:"socios"`
	Pessoas                int64 `json:"pessoas"`
	CatalogoCompras        int64 `json:"catalogo_compras"`
	ContratacoesPNCP       int64 `json:"contratacoes_pncp"`
	ItensPNCP              int64 `json:"itens_pncp"`
	Sancoes                int64 `json:"sancoes"`
	Parlamentares          int64 `json:"parlamentares"`
	DespesasParlamentares  int64 `json:"despesas_parlamentares"`
	CandidaturasTSE        int64 `json:"candidaturas_tse"`
	OrgaosPublicos         int64 `json:"orgaos_publicos"`
	Transferencias         int64 `json:"transferencias"`
	FinancasPublicas       int64 `json:"financas_publicas"`
	AtosOficiais           int64 `json:"atos_oficiais"`
	LicitacoesSubnacionais int64 `json:"licitacoes_subnacionais"`
	IndicadoresSetoriais   int64 `json:"indicadores_setoriais"`
	AcervoLegal            int64 `json:"acervo_legal"`
	PrecosReferencia       int64 `json:"precos_referencia"`
	CheckpointsConcluidos  int64 `json:"checkpoints_concluidos"`
	RevisoesPendentes      int64 `json:"revisoes_pendentes"`
	ColetasTotal           int64 `json:"coletas_total"`
}

// UFItem represents a Brazilian state row.
type UFItem struct {
	CodigoIBGE int
	Sigla      string
	Nome       string
	Regiao     string
	ColetaID   int64
}

// MunicipioItem represents a Brazilian municipality row.
type MunicipioItem struct {
	CodigoIBGE      int
	CodigoRFB       string
	CodigoTSE       string
	Nome            string
	NomeNormalizado string
	UFSigla         string
	ColetaID        int64
}

// CatalogoItem represents a CATMAT or CATSER item.
type CatalogoItem struct {
	Tipo                 string  `json:"tipo"`
	Codigo               string  `json:"codigo"`
	Descricao            string  `json:"descricao"`
	DescricaoNormalizada string  `json:"descricao_normalizada,omitempty"`
	Grupo                string  `json:"grupo"`
	Classe               string  `json:"classe"`
	PDM                  string  `json:"pdm"`
	Ativo                bool    `json:"ativo"`
	Score                float64 `json:"score,omitempty"`
	ColetaID             int64   `json:"coleta_id,omitempty"`
}

// EmpresaItem represents an RFB root company row.
type EmpresaItem struct {
	CNPJRaiz              string
	RazaoSocial           string
	RazaoNormalizada      string
	NaturezaJuridica      string
	Porte                 string
	CapitalSocialCentavos int64
	CapitalSocialBruto    string
	Snapshot              string
	ColetaID              int64
}

// EstabelecimentoItem represents an RFB establishment row.
type EstabelecimentoItem struct {
	CNPJ              string
	CNPJRaiz          string
	Matriz            bool
	NomeFantasia      string
	SituacaoCadastral string
	CNAEPrincipal     string
	UF                string
	MunicipioRFB      string
	Snapshot          string
	ColetaID          int64
}

// SocioItem represents an RFB partner/shareholder row.
type SocioItem struct {
	CNPJRaiz           string
	Nome               string
	DocumentoMascarado string
	Qualificacao       string
	FaixaEtaria        string
	DataEntrada        string
	Snapshot           string
	ColetaID           int64
}

// CheckpointRecord tracks per-window backfill progress for resumable ingestion.
type CheckpointRecord struct {
	Fonte             string    `json:"fonte"`
	Janela            string    `json:"janela"`
	Status            string    `json:"status"`
	RegistrosLidos    int64     `json:"registros_lidos"`
	RegistrosGravados int64     `json:"registros_gravados"`
	Erro              string    `json:"erro"`
	AtualizadoEm      time.Time `json:"atualizado_em"`
}

// ParlamentarItem represents a federal deputy or senator row.
type ParlamentarItem struct {
	Casa            string
	IDCasa          string
	Nome            string
	NomeNormalizado string
	Partido         string
	UF              string
	CPFHash         string
	URLFoto         string
	ColetaID        int64
}

// DespesaParlamentarItem represents a CEAP or CEAPS expense row.
type DespesaParlamentarItem struct {
	Casa           string
	IDCasa         string
	Ano            int
	Mes            int
	FornecedorNome string
	FornecedorDoc  string
	Categoria      string
	ValorCentavos  int64
	ValorBruto     string
	DocumentoHash  string
	ColetaID       int64
}

// CandidaturaTSEItem represents a TSE candidate row.
type CandidaturaTSEItem struct {
	Ano         int
	SQCandidato string
	UF          string
	Cargo       string
	Nome        string
	NomeUrna    string
	Partido     string
	CPFHash     string
	Situacao    string
	ColetaID    int64
}

// ContratacaoPNCPItem represents a PNCP procurement header row.
type ContratacaoPNCPItem struct {
	NumeroControlePNCP      string
	CNPJOrgao               string
	NomeOrgao               string
	UF                      string
	MunicipioIBGE           *int
	Modalidade              string
	Objeto                  string
	DataPublicacao          *time.Time
	ValorEstimadoCentavos   int64
	ValorHomologadoCentavos int64
	ColetaID                int64
}

// ItemPNCPInput represents a single procurement item row from PNCP.
type ItemPNCPInput struct {
	NumeroControlePNCP    string
	NumeroItem            int
	Descricao             string
	Unidade               string
	Quantidade            float64
	ValorUnitarioCentavos int64
	ValorTotalCentavos    int64
	CodigoCatalogo        string
	TipoCatalogo          string
	ColetaID              int64
}

// ItemPNCPPendente represents an unclassified item row in itens_pncp.
type ItemPNCPPendente struct {
	ID        int64
	Descricao string
}

// SancaoItem represents a CGU sanction row.
type SancaoItem struct {
	Cadastro         string
	Documento        string
	Nome             string
	OrgaoSancionador string
	TipoSancao       string
	DataInicio       string
	DataFim          string
	SnapshotData     string
	ColetaID         int64
}

// RevisaoMatchInput creates a human-review candidate pair.
type RevisaoMatchInput struct {
	EntidadeTipo string
	OrigemA      string
	OrigemB      string
	DadosA       json.RawMessage
	DadosB       json.RawMessage
	Score        float64
	Sinais       json.RawMessage
	SugestaoIA   json.RawMessage
}

// RevisaoMatch represents a row from revisao_matches.
type RevisaoMatch struct {
	ID           int64           `json:"id"`
	EntidadeTipo string          `json:"entidade_tipo"`
	OrigemA      string          `json:"origem_a"`
	OrigemB      string          `json:"origem_b"`
	DadosA       json.RawMessage `json:"dados_a"`
	DadosB       json.RawMessage `json:"dados_b"`
	Score        float64         `json:"score"`
	Sinais       json.RawMessage `json:"sinais"`
	SugestaoIA   json.RawMessage `json:"sugestao_ia"`
	Status       string          `json:"status"`
	Nota         string          `json:"nota"`
	CriadaEm     time.Time       `json:"criada_em"`
	RevisadaEm   *time.Time      `json:"revisada_em,omitempty"`
}

// SearchResultItem is a unified row returned by data exploration searches.
type SearchResultItem struct {
	Categoria string `json:"categoria"`
	Chave     string `json:"chave"`
	Titulo    string `json:"titulo"`
	Subtitulo string `json:"subtitulo"`
	Detalhe   string `json:"detalhe"`
}

// EmpresaResumo is a compact company row for browse listings (no search required).
type EmpresaResumo struct {
	CNPJRaiz              string `json:"cnpj_raiz"`
	RazaoSocial           string `json:"razao_social"`
	NaturezaJuridica      string `json:"natureza_juridica"`
	Porte                 string `json:"porte"`
	CapitalSocialCentavos int64  `json:"capital_social_centavos"`
	QtdEstabelecimentos   int64  `json:"qtd_estabelecimentos"`
}

// UFGasto aggregates parliamentary spending per state.
type UFGasto struct {
	UF            string `json:"uf"`
	TotalCentavos int64  `json:"total_centavos"`
	QtdDespesas   int64  `json:"qtd_despesas"`
	Parlamentares int64  `json:"parlamentares"`
}

// LicitacoesResumo aggregates the PNCP contract base.
type LicitacoesResumo struct {
	Total                  int64 `json:"total"`
	SomaHomologadaCentavos int64 `json:"soma_homologada_centavos"`
	Orgaos                 int64 `json:"orgaos"`
}

// ParlamentarSummary combines a parliamentarian row with aggregated expense totals.
type ParlamentarSummary struct {
	Casa               string `json:"casa"`
	IDCasa             string `json:"id_casa"`
	Nome               string `json:"nome"`
	Partido            string `json:"partido"`
	UF                 string `json:"uf"`
	URLFoto            string `json:"url_foto"`
	TotalGastoCentavos int64  `json:"total_gasto_centavos"`
	QtdDespesas        int64  `json:"qtd_despesas"`
}

// YearlyExpense aggregates parliamentary spending per year.
type YearlyExpense struct {
	Ano           int   `json:"ano"`
	ValorCentavos int64 `json:"valor_centavos"`
	Qtd           int64 `json:"qtd"`
}

// CategoryExpense aggregates parliamentary spending by official category.
type CategoryExpense struct {
	Categoria     string `json:"categoria"`
	ValorCentavos int64  `json:"valor_centavos"`
	Qtd           int64  `json:"qtd"`
}

// SupplierExpense aggregates parliamentary spending per supplier.
type SupplierExpense struct {
	FornecedorNome string `json:"fornecedor_nome"`
	FornecedorDoc  string `json:"fornecedor_doc"`
	ValorCentavos  int64  `json:"valor_centavos"`
	Qtd            int64  `json:"qtd"`
}

// ParlamentarProfile holds the complete factual dossier of a deputy or senator.
type ParlamentarProfile struct {
	Parlamentar        ParlamentarSummary       `json:"parlamentar"`
	GastosPorAno       []YearlyExpense          `json:"gastos_por_ano"`
	GastosPorCategoria []CategoryExpense        `json:"gastos_por_categoria"`
	TopFornecedores    []SupplierExpense        `json:"top_fornecedores"`
	Candidaturas       []CandidaturaTSEItem     `json:"candidaturas"`
	Despesas           []DespesaParlamentarItem `json:"despesas"`
	AnoFiltro          int                      `json:"ano_filtro"`
}

// EmpresaProfile holds the complete factual dossier for a CNPJ/root company.
type EmpresaProfile struct {
	Documento             string                   `json:"documento"`
	CNPJRaiz              string                   `json:"cnpj_raiz"`
	Empresa               *EmpresaItem             `json:"empresa,omitempty"`
	Estabelecimentos      []EstabelecimentoItem    `json:"estabelecimentos"`
	Socios                []SocioItem              `json:"socios"`
	Sancoes               []SancaoItem             `json:"sancoes"`
	RecebimentosParl      []DespesaParlamentarItem `json:"recebimentos_parlamentares"`
	TotalRecebidoCentavos int64                    `json:"total_recebido_centavos"`
}

// ItemPNCPView represents a stored procurement item with classification info.
type ItemPNCPView struct {
	ID                     int64   `json:"id"`
	NumeroItem             int     `json:"numero_item"`
	Descricao              string  `json:"descricao"`
	Unidade                string  `json:"unidade"`
	Quantidade             float64 `json:"quantidade"`
	ValorUnitarioCentavos  int64   `json:"valor_unitario_centavos"`
	ValorTotalCentavos     int64   `json:"valor_total_centavos"`
	CodigoCatalogo         string  `json:"codigo_catalogo"`
	TipoCatalogo           string  `json:"tipo_catalogo"`
	ClassificacaoSugerida  string  `json:"classificacao_sugerida"`
	ClassificacaoConfianca float64 `json:"classificacao_confianca"`
	ClassificacaoMetodo    string  `json:"classificacao_metodo"`
}

// ContratacaoProfile holds a PNCP procurement header and all its separated items.
type ContratacaoProfile struct {
	Contratacao ContratacaoPNCPItem `json:"contratacao"`
	Itens       []ItemPNCPView      `json:"itens"`
}

// OrgaoPublicoItem represents a row in orgaos_publicos.
type OrgaoPublicoItem struct {
	CodigoSIORG string
	CodigoSIAFI string
	UASG        string
	CNPJ        string
	Nome        string
	Sigla       string
	Poder       string
	Esfera      string
	UF          string
	ColetaID    int64
}

// TransferenciaItem represents a row in transferencias.
type TransferenciaItem struct {
	Fonte             string
	NumeroInstrumento string
	Concedente        string
	ConvenenteCNPJ    string
	ConvenenteNome    string
	UF                string
	MunicipioIBGE     *int
	Objeto            string
	ValorCentavos     int64
	Situacao          string
	DataRef           string
	ColetaID          int64
}

// AtoOficialItem represents a row in atos_oficiais (DOU / Querido Diário).
type AtoOficialItem struct {
	ID             int64
	Fonte          string
	Secao          string
	DataPub        string
	TerritorioIBGE *int
	Orgao          string
	Titulo         string
	Texto          string
	URLOrigem      string
	CNPJsExtraidos []string
	ColetaID       int64
}

// IndicadorSetorialItem represents a row in indicadores_setoriais.
type IndicadorSetorialItem struct {
	Dominio       string
	Fonte         string
	ChaveEntidade string
	UF            string
	MunicipioIBGE *int
	Ano           int
	Indicador     string
	ValorNum      float64
	ValorTexto    string
	Metadados     json.RawMessage
	ColetaID      int64
}

// AcervoLegalItem represents a row in acervo_legal.
type AcervoLegalItem struct {
	Fonte         string
	Tipo          string
	Identificador string
	Titulo        string
	Texto         string
	URLOrigem     string
	Metadados     json.RawMessage
	ColetaID      int64
}

// IAForecastItem summarizes queue backlog, average latency, and estimated time remaining.
type IAForecastItem struct {
	Tarefa       string  `json:"tarefa"`
	Descricao    string  `json:"descricao"`
	Pendentes    int64   `json:"pendentes"`
	Processados  int64   `json:"processados"`
	TempoMedioMs float64 `json:"tempo_medio_ms"`
	ETASegundos  int64   `json:"eta_segundos"`
	ETAHumano    string  `json:"eta_humano"`
}

// Store abstracts persistence operations used by API, UI, ingest, and classifiers.
type Store interface {
	Health(ctx context.Context) error
	Stats(ctx context.Context) (DBStats, error)

	CreateColeta(ctx context.Context, fonte, escopo string) (int64, error)
	FinishColeta(ctx context.Context, id int64, fin ColetaFinish) error
	ListColetas(ctx context.Context, limit int) ([]ColetaRecord, error)

	RecordIAExecucao(ctx context.Context, in IAExecucaoInput) error
	IAMetrics(ctx context.Context, days int) (IAMetrics, error)

	UpsertUFs(ctx context.Context, items []UFItem) (int64, error)
	UpsertMunicipios(ctx context.Context, items []MunicipioItem) (int64, error)
	UpsertCatalogoItems(ctx context.Context, items []CatalogoItem) (int64, error)
	UpsertEmpresas(ctx context.Context, items []EmpresaItem) (int64, error)
	UpsertEstabelecimentos(ctx context.Context, items []EstabelecimentoItem) (int64, error)
	InsertSocios(ctx context.Context, items []SocioItem) (int64, error)
	UpsertContratacoesPNCP(ctx context.Context, items []ContratacaoPNCPItem) (int64, error)
	UpsertItensPNCP(ctx context.Context, items []ItemPNCPInput) (int64, error)
	ListItensPNCPNaoClassificados(ctx context.Context, limit int) ([]ItemPNCPPendente, error)
	UpdateItemPNCPClassificacao(ctx context.Context, id int64, codigo string, confianca float64, metodo string) error
	UpsertSancoes(ctx context.Context, items []SancaoItem) (int64, error)
	UpsertParlamentares(ctx context.Context, items []ParlamentarItem) (int64, error)
	ListParlamentares(ctx context.Context, limit int) ([]ParlamentarItem, error)
	UpsertDespesasParlamentares(ctx context.Context, items []DespesaParlamentarItem) (int64, error)
	UpsertCandidaturasTSE(ctx context.Context, items []CandidaturaTSEItem) (int64, error)
	ListCandidaturasPorNomeUF(ctx context.Context, nomeNormalizado, uf string, limit int) ([]CandidaturaTSEItem, error)
	UpsertPessoaVinculo(ctx context.Context, nome, nomeNorm, cpfHash, uf, fonte, regID, metodo string, score float64) error

	IsCheckpointDone(ctx context.Context, fonte, janela string) (bool, error)
	SaveCheckpoint(ctx context.Context, cp CheckpointRecord) error
	ListCheckpoints(ctx context.Context, limit int) ([]CheckpointRecord, error)

	SearchCatalogoLexico(ctx context.Context, tipo, query string, limit int) ([]CatalogoItem, error)
	SearchDados(ctx context.Context, categoria, query string, limit int) ([]SearchResultItem, error)

	ListParlamentaresSummary(ctx context.Context, query, casa, uf, sortBy string, limit, offset int) ([]ParlamentarSummary, error)
	GetParlamentarProfile(ctx context.Context, casa, idCasa string, ano int) (*ParlamentarProfile, error)
	GetEmpresaProfile(ctx context.Context, doc string) (*EmpresaProfile, error)
	ListContratacoesPNCP(ctx context.Context, query, uf string, limit, offset int) ([]ContratacaoPNCPItem, error)
	GetContratacaoProfile(ctx context.Context, numeroControle string) (*ContratacaoProfile, error)
	ListEmpresas(ctx context.Context, query string, limit, offset int) ([]EmpresaResumo, error)
	ListSancoes(ctx context.Context, query, tipo string, limit, offset int) ([]SancaoItem, error)
	GastosPorUF(ctx context.Context, limit int) ([]UFGasto, error)
	LicitacoesResumo(ctx context.Context) (LicitacoesResumo, error)

	CreateRevisaoMatch(ctx context.Context, in RevisaoMatchInput) (int64, error)
	ListRevisaoMatches(ctx context.Context, status string, limit int) ([]RevisaoMatch, error)
	DecideRevisaoMatch(ctx context.Context, id int64, status, nota string) error

	ResetAllData(ctx context.Context) error

	UpsertOrgaosPublicos(ctx context.Context, items []OrgaoPublicoItem) (int64, error)
	UpsertTransferencias(ctx context.Context, items []TransferenciaItem) (int64, error)
	UpsertAtosOficiais(ctx context.Context, items []AtoOficialItem) (int64, error)
	ListAtosNaoEnriquecidos(ctx context.Context, limit int) ([]AtoOficialItem, error)
	UpdateAtoEnriquecimento(ctx context.Context, id int64, tipoAto, resumo string) error
	UpsertIndicadoresSetoriais(ctx context.Context, items []IndicadorSetorialItem) (int64, error)
	UpsertAcervoLegal(ctx context.Context, items []AcervoLegalItem) (int64, error)
	IAEnrichmentForecast(ctx context.Context) ([]IAForecastItem, error)
}
