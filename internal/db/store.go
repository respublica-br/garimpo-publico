package db

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore implements Store backed by PostgreSQL via pgxpool.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore wraps an existing pgxpool.Pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

func (s *PGStore) Health(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PGStore) Stats(ctx context.Context) (DBStats, error) {
	var st DBStats
	err := s.pool.QueryRow(ctx, `
		SELECT
			pg_database_size(current_database()),
			(SELECT count(*) FROM ufs),
			(SELECT count(*) FROM municipios),
			(SELECT count(*) FROM empresas),
			(SELECT count(*) FROM estabelecimentos),
			(SELECT count(*) FROM socios),
			(SELECT count(*) FROM pessoas),
			(SELECT count(*) FROM catalogo_compras),
			(SELECT count(*) FROM contratacoes_pncp),
			(SELECT count(*) FROM itens_pncp),
			(SELECT count(*) FROM sancoes),
			(SELECT count(*) FROM parlamentares),
			(SELECT count(*) FROM despesas_parlamentares),
			(SELECT count(*) FROM candidaturas_tse),
			(SELECT count(*) FROM orgaos_publicos),
			(SELECT count(*) FROM transferencias),
			(SELECT count(*) FROM financas_publicas),
			(SELECT count(*) FROM atos_oficiais),
			(SELECT count(*) FROM licitacoes_subnacionais),
			(SELECT count(*) FROM indicadores_setoriais),
			(SELECT count(*) FROM acervo_legal),
			(SELECT count(*) FROM precos_referencia),
			(SELECT count(*) FROM coleta_checkpoints WHERE status = 'done'),
			(SELECT count(*) FROM revisao_matches WHERE status = 'pending'),
			(SELECT count(*) FROM coletas)
	`).Scan(
		&st.DatabaseBytes,
		&st.UFs,
		&st.Municipios,
		&st.Empresas,
		&st.Estabelecimentos,
		&st.Socios,
		&st.Pessoas,
		&st.CatalogoCompras,
		&st.ContratacoesPNCP,
		&st.ItensPNCP,
		&st.Sancoes,
		&st.Parlamentares,
		&st.DespesasParlamentares,
		&st.CandidaturasTSE,
		&st.OrgaosPublicos,
		&st.Transferencias,
		&st.FinancasPublicas,
		&st.AtosOficiais,
		&st.LicitacoesSubnacionais,
		&st.IndicadoresSetoriais,
		&st.AcervoLegal,
		&st.PrecosReferencia,
		&st.CheckpointsConcluidos,
		&st.RevisoesPendentes,
		&st.ColetasTotal,
	)
	return st, err
}

func (s *PGStore) CreateColeta(ctx context.Context, fonte, escopo string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO coletas (fonte, escopo, status) VALUES ($1, $2, 'running') RETURNING id`,
		fonte, escopo,
	).Scan(&id)
	return id, err
}

func (s *PGStore) FinishColeta(ctx context.Context, id int64, fin ColetaFinish) error {
	meta := fin.Metadados
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE coletas
		SET status = $2,
		    finalizada_em = NOW(),
		    duracao_ms = $3,
		    registros_lidos = $4,
		    registros_gravados = $5,
		    erros_count = $6,
		    url_origem = $7,
		    sha256 = $8,
		    etag = $9,
		    licenca = $10,
		    resumo_erro = $11,
		    metadados = $12
		WHERE id = $1`,
		id, fin.Status, fin.DuracaoMs, fin.RegistrosLidos, fin.RegistrosGravados,
		fin.ErrosCount, fin.URLOrigem, fin.SHA256, fin.ETag, fin.Licenca, fin.ResumoErro, meta,
	)
	return err
}

func (s *PGStore) ListColetas(ctx context.Context, limit int) ([]ColetaRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, fonte, escopo, status, iniciada_em, finalizada_em, duracao_ms,
		       registros_lidos, registros_gravados, erros_count, url_origem, sha256,
		       etag, licenca, resumo_erro, metadados
		FROM coletas
		ORDER BY iniciada_em DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ColetaRecord
	for rows.Next() {
		var r ColetaRecord
		if err := rows.Scan(
			&r.ID, &r.Fonte, &r.Escopo, &r.Status, &r.IniciadaEm, &r.FinalizadaEm,
			&r.DuracaoMs, &r.RegistrosLidos, &r.RegistrosGravados, &r.ErrosCount,
			&r.URLOrigem, &r.SHA256, &r.ETag, &r.Licenca, &r.ResumoErro, &r.Metadados,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) RecordIAExecucao(ctx context.Context, in IAExecucaoInput) error {
	if in.Provedor == "" {
		in.Provedor = "ollama"
	}
	if in.TotalTokens == 0 {
		in.TotalTokens = in.PromptTokens + in.CompletionTokens
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO ia_execucoes (
			tarefa, provedor, modelo, prompt_tokens, completion_tokens, total_tokens,
			duracao_ms, tok_per_sec, parse_ok, erro, referencia_tipo, referencia_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		in.Tarefa, in.Provedor, in.Modelo, in.PromptTokens, in.CompletionTokens,
		in.TotalTokens, in.DuracaoMs, in.TokPerSec, in.ParseOK, in.Erro,
		in.ReferenciaTipo, in.ReferenciaID,
	)
	return err
}

func (s *PGStore) IAMetrics(ctx context.Context, days int) (IAMetrics, error) {
	if days <= 0 || days > 90 {
		days = 14
	}
	res := IAMetrics{Days: days}

	err := s.pool.QueryRow(ctx, `
		SELECT
			count(*),
			COALESCE(sum(total_tokens), 0),
			COALESCE(sum(prompt_tokens), 0),
			COALESCE(sum(completion_tokens), 0),
			COALESCE(avg(NULLIF(tok_per_sec, 0)), 0),
			COALESCE(avg(CASE WHEN parse_ok THEN 1.0 ELSE 0.0 END), 1.0)
		FROM ia_execucoes
		WHERE criada_em >= NOW() - make_interval(days => $1)`, days).
		Scan(&res.TotalChamadas, &res.TotalTokens, &res.PromptTokens, &res.CompletionTokens, &res.AvgTokPerSec, &res.ParseOKRate)
	if err != nil {
		return res, err
	}

	dayRows, err := s.pool.Query(ctx, `
		SELECT
			to_char(date_trunc('day', criada_em), 'YYYY-MM-DD') AS dia,
			count(*),
			COALESCE(sum(prompt_tokens), 0),
			COALESCE(sum(completion_tokens), 0),
			COALESCE(sum(total_tokens), 0),
			COALESCE(avg(duracao_ms), 0)
		FROM ia_execucoes
		WHERE criada_em >= NOW() - make_interval(days => $1)
		GROUP BY 1
		ORDER BY 1 ASC`, days)
	if err != nil {
		return res, err
	}
	defer dayRows.Close()
	for dayRows.Next() {
		var d IADailyStat
		if err := dayRows.Scan(&d.Dia, &d.Chamadas, &d.PromptTokens, &d.CompletionTokens, &d.TotalTokens, &d.AvgDuracaoMs); err != nil {
			return res, err
		}
		res.PorDia = append(res.PorDia, d)
	}
	if err := dayRows.Err(); err != nil {
		return res, err
	}

	taskRows, err := s.pool.Query(ctx, `
		SELECT
			tarefa,
			count(*),
			COALESCE(sum(total_tokens), 0),
			COALESCE(avg(duracao_ms), 0),
			COALESCE(avg(NULLIF(tok_per_sec, 0)), 0),
			COALESCE(avg(CASE WHEN parse_ok THEN 1.0 ELSE 0.0 END), 1.0)
		FROM ia_execucoes
		WHERE criada_em >= NOW() - make_interval(days => $1)
		GROUP BY tarefa
		ORDER BY sum(total_tokens) DESC`, days)
	if err != nil {
		return res, err
	}
	defer taskRows.Close()
	for taskRows.Next() {
		var t IATaskStat
		if err := taskRows.Scan(&t.Tarefa, &t.Chamadas, &t.TotalTokens, &t.AvgDuracaoMs, &t.AvgTokPerSec, &t.ParseOKRate); err != nil {
			return res, err
		}
		res.PorTarefa = append(res.PorTarefa, t)
	}
	return res, taskRows.Err()
}

func (s *PGStore) UpsertUFs(ctx context.Context, items []UFItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO ufs (codigo_ibge, sigla, nome, regiao, coleta_id)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (codigo_ibge) DO UPDATE SET
				sigla = EXCLUDED.sigla,
				nome = EXCLUDED.nome,
				regiao = EXCLUDED.regiao,
				coleta_id = EXCLUDED.coleta_id`,
			it.CodigoIBGE, it.Sigla, it.Nome, it.Regiao, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertMunicipios(ctx context.Context, items []MunicipioItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO municipios (codigo_ibge, codigo_rfb, codigo_tse, nome, nome_normalizado, uf_sigla, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (codigo_ibge) DO UPDATE SET
				nome = EXCLUDED.nome,
				nome_normalizado = EXCLUDED.nome_normalizado,
				uf_sigla = EXCLUDED.uf_sigla,
				coleta_id = EXCLUDED.coleta_id`,
			it.CodigoIBGE, it.CodigoRFB, it.CodigoTSE, it.Nome, it.NomeNormalizado, it.UFSigla, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertCatalogoItems(ctx context.Context, items []CatalogoItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO catalogo_compras (tipo, codigo, descricao, descricao_normalizada, grupo, classe, pdm, ativo, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (tipo, codigo) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				descricao_normalizada = EXCLUDED.descricao_normalizada,
				grupo = EXCLUDED.grupo,
				classe = EXCLUDED.classe,
				pdm = EXCLUDED.pdm,
				ativo = EXCLUDED.ativo,
				coleta_id = EXCLUDED.coleta_id`,
			it.Tipo, it.Codigo, it.Descricao, it.DescricaoNormalizada, it.Grupo, it.Classe, it.PDM, it.Ativo, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertEmpresas(ctx context.Context, items []EmpresaItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO empresas (cnpj_raiz, razao_social, razao_normalizada, natureza_juridica, porte, capital_social_centavos, capital_social_bruto, snapshot, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (cnpj_raiz) DO UPDATE SET
				razao_social = EXCLUDED.razao_social,
				razao_normalizada = EXCLUDED.razao_normalizada,
				natureza_juridica = EXCLUDED.natureza_juridica,
				porte = EXCLUDED.porte,
				capital_social_centavos = EXCLUDED.capital_social_centavos,
				capital_social_bruto = EXCLUDED.capital_social_bruto,
				snapshot = EXCLUDED.snapshot,
				coleta_id = EXCLUDED.coleta_id`,
			it.CNPJRaiz, it.RazaoSocial, it.RazaoNormalizada, it.NaturezaJuridica, it.Porte,
			it.CapitalSocialCentavos, it.CapitalSocialBruto, it.Snapshot, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertEstabelecimentos(ctx context.Context, items []EstabelecimentoItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO estabelecimentos (cnpj, cnpj_raiz, matriz, nome_fantasia, situacao_cadastral, cnae_principal, uf, municipio_rfb, snapshot, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (cnpj) DO UPDATE SET
				nome_fantasia = EXCLUDED.nome_fantasia,
				situacao_cadastral = EXCLUDED.situacao_cadastral,
				cnae_principal = EXCLUDED.cnae_principal,
				uf = EXCLUDED.uf,
				snapshot = EXCLUDED.snapshot,
				coleta_id = EXCLUDED.coleta_id`,
			it.CNPJ, it.CNPJRaiz, it.Matriz, it.NomeFantasia, it.SituacaoCadastral,
			it.CNAEPrincipal, it.UF, it.MunicipioRFB, it.Snapshot, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) InsertSocios(ctx context.Context, items []SocioItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		h := md5Hex(it.CNPJRaiz, it.Nome, it.DocumentoMascarado, it.Qualificacao, it.Snapshot)
		batch.Queue(`
			INSERT INTO socios (cnpj_raiz, nome, documento_mascarado, qualificacao, faixa_etaria, data_entrada, snapshot, coleta_id, registro_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (registro_hash) DO NOTHING`,
			it.CNPJRaiz, it.Nome, it.DocumentoMascarado, it.Qualificacao, it.FaixaEtaria,
			it.DataEntrada, it.Snapshot, nullableID(it.ColetaID), h,
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertParlamentares(ctx context.Context, items []ParlamentarItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO parlamentares (casa, id_casa, nome, nome_normalizado, partido, uf, cpf_hash, url_foto, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (casa, id_casa) DO UPDATE SET
				nome = EXCLUDED.nome,
				nome_normalizado = EXCLUDED.nome_normalizado,
				partido = EXCLUDED.partido,
				uf = EXCLUDED.uf,
				cpf_hash = COALESCE(NULLIF(EXCLUDED.cpf_hash, ''), parlamentares.cpf_hash),
				url_foto = COALESCE(NULLIF(EXCLUDED.url_foto, ''), parlamentares.url_foto),
				coleta_id = EXCLUDED.coleta_id`,
			it.Casa, it.IDCasa, it.Nome, it.NomeNormalizado, it.Partido, it.UF, it.CPFHash, it.URLFoto, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) ListParlamentares(ctx context.Context, limit int) ([]ParlamentarItem, error) {
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	rows, err := s.pool.Query(ctx, `
		SELECT casa, id_casa, nome, nome_normalizado, partido, uf, cpf_hash, url_foto
		FROM parlamentares
		ORDER BY casa, id_casa
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ParlamentarItem
	for rows.Next() {
		var p ParlamentarItem
		if err := rows.Scan(&p.Casa, &p.IDCasa, &p.Nome, &p.NomeNormalizado, &p.Partido, &p.UF, &p.CPFHash, &p.URLFoto); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) ListCandidaturasPorNomeUF(ctx context.Context, nomeNormalizado, uf string, limit int) ([]CandidaturaTSEItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := s.pool.Query(ctx, `
		SELECT ano, sq_candidato, uf, cargo, nome, nome_urna, partido, cpf_hash, situacao
		FROM candidaturas_tse
		WHERE ($2 = '' OR uf = $2)
		  AND (unaccent(lower(nome)) = $1
		       OR unaccent(lower(nome_urna)) = $1
		       OR similarity(unaccent(lower(nome)), $1) >= 0.45)
		ORDER BY similarity(unaccent(lower(nome)), $1) DESC, ano DESC
		LIMIT $3`, nomeNormalizado, strings.ToUpper(strings.TrimSpace(uf)), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CandidaturaTSEItem
	for rows.Next() {
		var c CandidaturaTSEItem
		if err := rows.Scan(&c.Ano, &c.SQCandidato, &c.UF, &c.Cargo, &c.Nome, &c.NomeUrna, &c.Partido, &c.CPFHash, &c.Situacao); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) UpsertPessoaVinculo(ctx context.Context, nome, nomeNorm, cpfHash, uf, fonte, regID, metodo string, score float64) error {
	var pessoaID int64
	if cpfHash != "" {
		err := s.pool.QueryRow(ctx, `
			INSERT INTO pessoas (nome_civil, nome_normalizado, cpf_hash, uf, origem_principal)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (cpf_hash) DO UPDATE SET nome_civil = EXCLUDED.nome_civil
			RETURNING id`, nome, nomeNorm, cpfHash, uf, fonte).Scan(&pessoaID)
		if err != nil {
			return err
		}
	} else {
		err := s.pool.QueryRow(ctx, `
			INSERT INTO pessoas (nome_civil, nome_normalizado, uf, origem_principal)
			VALUES ($1, $2, $3, $4)
			RETURNING id`, nome, nomeNorm, uf, fonte).Scan(&pessoaID)
		if err != nil {
			return err
		}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO pessoa_vinculos (pessoa_id, fonte, registro_origem_id, metodo, score)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (fonte, registro_origem_id) DO UPDATE SET
			pessoa_id = EXCLUDED.pessoa_id,
			metodo = EXCLUDED.metodo,
			score = EXCLUDED.score`,
		pessoaID, fonte, regID, metodo, score)
	return err
}

// reDocumentoComposto casa o ID composto da Camara ("camara:ANO:<sha256>:N"):
// casa e ano ja sao colunas proprias e participam do indice unico, entao
// persistir o prefixo duplica ~14 bytes por linha na tabela e no indice.
var reDocumentoComposto = regexp.MustCompile(`^[a-z]+:[0-9]+:([0-9a-f]{64})(:[0-9]+)?$`)

// normalizeDocumentoHash reduz o ID composto ao sha256 hexadecimal puro,
// mantendo a unicidade de (casa, ano, documento_hash) — verificado sem
// colisoes na base existente (migration 00006 faz o mesmo nas linhas antigas).
func normalizeDocumentoHash(s string) string {
	if m := reDocumentoComposto.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

func (s *PGStore) UpsertDespesasParlamentares(ctx context.Context, items []DespesaParlamentarItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO despesas_parlamentares (casa, id_casa, ano, mes, fornecedor_nome, fornecedor_doc, categoria, valor_centavos, valor_bruto, documento_hash, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (casa, ano, documento_hash) DO NOTHING`,
			it.Casa, it.IDCasa, it.Ano, it.Mes, it.FornecedorNome, it.FornecedorDoc,
			it.Categoria, it.ValorCentavos, it.ValorBruto, normalizeDocumentoHash(it.DocumentoHash), nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertCandidaturasTSE(ctx context.Context, items []CandidaturaTSEItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO candidaturas_tse (ano, sq_candidato, uf, cargo, nome, nome_urna, partido, cpf_hash, situacao, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (ano, sq_candidato) DO UPDATE SET
				situacao = EXCLUDED.situacao,
				partido = EXCLUDED.partido,
				coleta_id = EXCLUDED.coleta_id`,
			it.Ano, it.SQCandidato, it.UF, it.Cargo, it.Nome, it.NomeUrna, it.Partido, it.CPFHash, it.Situacao, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) IsCheckpointDone(ctx context.Context, fonte, janela string) (bool, error) {
	var st string
	err := s.pool.QueryRow(ctx, `SELECT status FROM coleta_checkpoints WHERE fonte = $1 AND janela = $2`, fonte, janela).Scan(&st)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return st == "done", nil
}

func (s *PGStore) SaveCheckpoint(ctx context.Context, cp CheckpointRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO coleta_checkpoints (fonte, janela, status, registros_lidos, registros_gravados, erro, atualizado_em)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (fonte, janela) DO UPDATE SET
			status = EXCLUDED.status,
			registros_lidos = EXCLUDED.registros_lidos,
			registros_gravados = EXCLUDED.registros_gravados,
			erro = EXCLUDED.erro,
			atualizado_em = NOW()`,
		cp.Fonte, cp.Janela, cp.Status, cp.RegistrosLidos, cp.RegistrosGravados, cp.Erro,
	)
	return err
}

func (s *PGStore) ListCheckpoints(ctx context.Context, limit int) ([]CheckpointRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT fonte, janela, status, registros_lidos, registros_gravados, erro, atualizado_em
		FROM coleta_checkpoints
		ORDER BY atualizado_em DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CheckpointRecord
	for rows.Next() {
		var c CheckpointRecord
		if err := rows.Scan(&c.Fonte, &c.Janela, &c.Status, &c.RegistrosLidos, &c.RegistrosGravados, &c.Erro, &c.AtualizadoEm); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) UpsertContratacoesPNCP(ctx context.Context, items []ContratacaoPNCPItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO contratacoes_pncp (numero_controle_pncp, cnpj_orgao, nome_orgao, uf, municipio_ibge, modalidade, objeto, data_publicacao, valor_estimado_centavos, valor_homologado_centavos, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (numero_controle_pncp) DO UPDATE SET
				nome_orgao = EXCLUDED.nome_orgao,
				objeto = EXCLUDED.objeto,
				valor_estimado_centavos = EXCLUDED.valor_estimado_centavos,
				valor_homologado_centavos = EXCLUDED.valor_homologado_centavos,
				coleta_id = EXCLUDED.coleta_id`,
			it.NumeroControlePNCP, it.CNPJOrgao, it.NomeOrgao, it.UF, it.MunicipioIBGE,
			it.Modalidade, it.Objeto, it.DataPublicacao, it.ValorEstimadoCentavos,
			it.ValorHomologadoCentavos, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertItensPNCP(ctx context.Context, items []ItemPNCPInput) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO itens_pncp (numero_controle_pncp, numero_item, descricao, unidade, quantidade, valor_unitario_centavos, valor_total_centavos, codigo_catalogo, tipo_catalogo, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (numero_controle_pncp, numero_item) DO UPDATE SET
				descricao = EXCLUDED.descricao,
				unidade = EXCLUDED.unidade,
				quantidade = EXCLUDED.quantidade,
				valor_unitario_centavos = EXCLUDED.valor_unitario_centavos,
				valor_total_centavos = EXCLUDED.valor_total_centavos,
				codigo_catalogo = COALESCE(NULLIF(EXCLUDED.codigo_catalogo, ''), itens_pncp.codigo_catalogo),
				tipo_catalogo = COALESCE(NULLIF(EXCLUDED.tipo_catalogo, ''), itens_pncp.tipo_catalogo),
				coleta_id = EXCLUDED.coleta_id`,
			it.NumeroControlePNCP, it.NumeroItem, it.Descricao, it.Unidade, it.Quantidade,
			it.ValorUnitarioCentavos, it.ValorTotalCentavos, it.CodigoCatalogo, it.TipoCatalogo, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) ListItensPNCPNaoClassificados(ctx context.Context, limit int) ([]ItemPNCPPendente, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, descricao
		FROM itens_pncp
		WHERE classificacao_sugerida = '' AND descricao <> ''
		ORDER BY id ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ItemPNCPPendente
	for rows.Next() {
		var it ItemPNCPPendente
		if err := rows.Scan(&it.ID, &it.Descricao); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateItemPNCPClassificacao(ctx context.Context, id int64, codigo string, confianca float64, metodo string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE itens_pncp
		SET classificacao_sugerida = $2,
		    classificacao_confianca = $3,
		    classificacao_metodo = $4
		WHERE id = $1`, id, codigo, confianca, metodo)
	return err
}

func (s *PGStore) UpsertSancoes(ctx context.Context, items []SancaoItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		h := md5Hex(it.Cadastro, it.Documento, it.Nome, it.TipoSancao, it.DataInicio, it.SnapshotData)
		batch.Queue(`
			INSERT INTO sancoes (cadastro, documento, nome, orgao_sancionador, tipo_sancao, data_inicio, data_fim, snapshot_data, coleta_id, registro_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (registro_hash) DO NOTHING`,
			it.Cadastro, it.Documento, it.Nome, it.OrgaoSancionador, it.TipoSancao,
			it.DataInicio, it.DataFim, it.SnapshotData, nullableID(it.ColetaID), h,
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) SearchCatalogoLexico(ctx context.Context, tipo, query string, limit int) ([]CatalogoItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	tipo = strings.ToUpper(strings.TrimSpace(tipo))
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT tipo, codigo, descricao, grupo, classe, pdm, ativo,
		       similarity(descricao_normalizada, unaccent($2)) AS score
		FROM catalogo_compras
		WHERE ($1 = '' OR tipo = $1)
		  AND (descricao_normalizada ILIKE '%' || unaccent($2) || '%'
		       OR similarity(descricao_normalizada, unaccent($2)) > 0.12)
		ORDER BY score DESC, codigo ASC
		LIMIT $3`, tipo, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CatalogoItem
	for rows.Next() {
		var it CatalogoItem
		if err := rows.Scan(&it.Tipo, &it.Codigo, &it.Descricao, &it.Grupo, &it.Classe, &it.PDM, &it.Ativo, &it.Score); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *PGStore) SearchDados(ctx context.Context, categoria, query string, limit int) ([]SearchResultItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	cat := strings.ToLower(strings.TrimSpace(categoria))
	var sqlText string
	switch cat {
	case "municipios":
		sqlText = `
			SELECT 'municipios', codigo_ibge::text, nome, uf_sigla, COALESCE(NULLIF(codigo_rfb,''), 'IBGE ' || codigo_ibge::text)
			FROM municipios
			WHERE nome_normalizado ILIKE '%' || unaccent(lower($1)) || '%' OR codigo_ibge::text = $1
			ORDER BY nome ASC LIMIT $2`
	case "empresas":
		sqlText = `
			SELECT 'empresas', cnpj_raiz, razao_social, porte, 'R$ ' || to_char(capital_social_centavos / 100.0, 'FM999G999G990D00')
			FROM empresas
			WHERE razao_normalizada ILIKE '%' || unaccent(lower($1)) || '%' OR cnpj_raiz LIKE $1 || '%'
			ORDER BY razao_social ASC LIMIT $2`
	case "catalogo":
		sqlText = `
			SELECT 'catalogo', tipo || ':' || codigo, descricao, COALESCE(grupo, ''), COALESCE(pdm, '')
			FROM catalogo_compras
			WHERE descricao_normalizada ILIKE '%' || unaccent(lower($1)) || '%' OR codigo = $1
			ORDER BY similarity(descricao_normalizada, unaccent(lower($1))) DESC LIMIT $2`
	case "sancoes":
		sqlText = `
			SELECT 'sancoes', cadastro || ':' || documento, nome, tipo_sancao, orgao_sancionador
			FROM sancoes
			WHERE nome ILIKE '%' || $1 || '%' OR documento LIKE '%' || $1 || '%'
			ORDER BY id DESC LIMIT $2`
	case "parlamentares":
		sqlText = `
			SELECT 'parlamentares', casa || ':' || id_casa, nome, partido || ' / ' || uf, COALESCE(NULLIF(cpf_hash,''), 'sem CPF')
			FROM parlamentares
			WHERE nome_normalizado ILIKE '%' || unaccent(lower($1)) || '%' OR uf ILIKE $1
			ORDER BY nome ASC LIMIT $2`
	case "candidaturas":
		sqlText = `
			SELECT 'candidaturas', ano::text || ':' || sq_candidato, nome, cargo || ' (' || partido || '/' || uf || ')', situacao
			FROM candidaturas_tse
			WHERE nome ILIKE '%' || $1 || '%' OR nome_urna ILIKE '%' || $1 || '%'
			ORDER BY ano DESC, nome ASC LIMIT $2`
	default: // pncp
		sqlText = `
			SELECT 'pncp', numero_controle_pncp, objeto, nome_orgao || ' (' || uf || ')', 'Estimado R$ ' || to_char(valor_estimado_centavos / 100.0, 'FM999G999G990D00')
			FROM contratacoes_pncp
			WHERE objeto ILIKE '%' || $1 || '%' OR cnpj_orgao LIKE $1 || '%' OR nome_orgao ILIKE '%' || $1 || '%'
			ORDER BY data_publicacao DESC NULLS LAST LIMIT $2`
	}

	rows, err := s.pool.Query(ctx, sqlText, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SearchResultItem
	for rows.Next() {
		var r SearchResultItem
		if err := rows.Scan(&r.Categoria, &r.Chave, &r.Titulo, &r.Subtitulo, &r.Detalhe); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) ListParlamentaresSummary(ctx context.Context, query, casa, uf, sortBy string, limit, offset int) ([]ParlamentarSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	if offset < 0 {
		offset = 0
	}
	orderClause := "total_gasto DESC, p.nome ASC"
	if sortBy == "nome" {
		orderClause = "p.nome ASC"
	}
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT
			p.casa,
			p.id_casa,
			p.nome,
			p.partido,
			p.uf,
			p.url_foto,
			COALESCE(d.total_gasto, 0) AS total_gasto,
			COALESCE(d.qtd, 0) AS qtd
		FROM parlamentares p
		LEFT JOIN (
			SELECT casa, id_casa, SUM(valor_centavos) AS total_gasto, COUNT(*) AS qtd
			FROM despesas_parlamentares
			GROUP BY casa, id_casa
		) d ON d.casa = p.casa AND d.id_casa = p.id_casa
		WHERE ($1 = '' OR p.nome_normalizado ILIKE '%%' || unaccent(lower($1)) || '%%' OR p.partido ILIKE $1)
		  AND ($2 = '' OR p.casa = $2)
		  AND ($3 = '' OR p.uf = $3)
		ORDER BY %s
		LIMIT $4 OFFSET $5`, orderClause),
		strings.TrimSpace(query), strings.ToLower(strings.TrimSpace(casa)), strings.ToUpper(strings.TrimSpace(uf)), limit, offset,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ParlamentarSummary
	for rows.Next() {
		var it ParlamentarSummary
		if err := rows.Scan(&it.Casa, &it.IDCasa, &it.Nome, &it.Partido, &it.UF, &it.URLFoto, &it.TotalGastoCentavos, &it.QtdDespesas); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *PGStore) GetParlamentarProfile(ctx context.Context, casa, idCasa string, ano int) (*ParlamentarProfile, error) {
	prof := &ParlamentarProfile{AnoFiltro: ano}
	var nomeNorm string
	err := s.pool.QueryRow(ctx, `
		SELECT p.casa, p.id_casa, p.nome, p.nome_normalizado, p.partido, p.uf, p.url_foto,
		       COALESCE((SELECT SUM(valor_centavos) FROM despesas_parlamentares WHERE casa = p.casa AND id_casa = p.id_casa), 0),
		       COALESCE((SELECT COUNT(*) FROM despesas_parlamentares WHERE casa = p.casa AND id_casa = p.id_casa), 0)
		FROM parlamentares p
		WHERE p.casa = $1 AND p.id_casa = $2`, casa, idCasa).
		Scan(&prof.Parlamentar.Casa, &prof.Parlamentar.IDCasa, &prof.Parlamentar.Nome, &nomeNorm,
			&prof.Parlamentar.Partido, &prof.Parlamentar.UF, &prof.Parlamentar.URLFoto,
			&prof.Parlamentar.TotalGastoCentavos, &prof.Parlamentar.QtdDespesas)
	if err != nil {
		return nil, err
	}

	// As cinco consultas restantes sao independentes entre si (so dependem
	// da linha principal acima): roda em paralelo no pool de conexoes.
	// Cada goroutine escreve apenas no seu proprio campo de prof.
	var wg sync.WaitGroup
	wg.Add(5)

	go func() { // Gastos por ano
		defer wg.Done()
		yRows, qerr := s.pool.Query(ctx, `
			SELECT ano, COALESCE(SUM(valor_centavos), 0), COUNT(*)
			FROM despesas_parlamentares
			WHERE casa = $1 AND id_casa = $2
			GROUP BY ano
			ORDER BY ano ASC`, casa, idCasa)
		if qerr == nil {
			defer yRows.Close()
			for yRows.Next() {
				var y YearlyExpense
				if yRows.Scan(&y.Ano, &y.ValorCentavos, &y.Qtd) == nil {
					prof.GastosPorAno = append(prof.GastosPorAno, y)
				}
			}
		}
	}()

	go func() { // Gastos por categoria
		defer wg.Done()
		cRows, qerr := s.pool.Query(ctx, `
			SELECT categoria, COALESCE(SUM(valor_centavos), 0), COUNT(*)
			FROM despesas_parlamentares
			WHERE casa = $1 AND id_casa = $2 AND ($3 = 0 OR ano = $3)
			GROUP BY categoria
			ORDER BY 2 DESC
			LIMIT 15`, casa, idCasa, ano)
		if qerr == nil {
			defer cRows.Close()
			for cRows.Next() {
				var c CategoryExpense
				if cRows.Scan(&c.Categoria, &c.ValorCentavos, &c.Qtd) == nil {
					prof.GastosPorCategoria = append(prof.GastosPorCategoria, c)
				}
			}
		}
	}()

	go func() { // Top fornecedores
		defer wg.Done()
		fRows, qerr := s.pool.Query(ctx, `
			SELECT fornecedor_nome, fornecedor_doc, COALESCE(SUM(valor_centavos), 0), COUNT(*)
			FROM despesas_parlamentares
			WHERE casa = $1 AND id_casa = $2 AND ($3 = 0 OR ano = $3)
			GROUP BY fornecedor_nome, fornecedor_doc
			ORDER BY 3 DESC
			LIMIT 15`, casa, idCasa, ano)
		if qerr == nil {
			defer fRows.Close()
			for fRows.Next() {
				var f SupplierExpense
				if fRows.Scan(&f.FornecedorNome, &f.FornecedorDoc, &f.ValorCentavos, &f.Qtd) == nil {
					prof.TopFornecedores = append(prof.TopFornecedores, f)
				}
			}
		}
	}()

	go func() { // Candidaturas relacionadas no TSE
		defer wg.Done()
		if cands, cErr := s.ListCandidaturasPorNomeUF(ctx, nomeNorm, prof.Parlamentar.UF, 10); cErr == nil {
			prof.Candidaturas = cands
		}
	}()

	go func() { // Extrato recente (ate 100 lancamentos)
		defer wg.Done()
		dRows, qerr := s.pool.Query(ctx, `
			SELECT casa, id_casa, ano, mes, fornecedor_nome, fornecedor_doc, categoria, valor_centavos, valor_bruto, documento_hash
			FROM despesas_parlamentares
			WHERE casa = $1 AND id_casa = $2 AND ($3 = 0 OR ano = $3)
			ORDER BY ano DESC, mes DESC, id DESC
			LIMIT 100`, casa, idCasa, ano)
		if qerr == nil {
			defer dRows.Close()
			for dRows.Next() {
				var d DespesaParlamentarItem
				if dRows.Scan(&d.Casa, &d.IDCasa, &d.Ano, &d.Mes, &d.FornecedorNome, &d.FornecedorDoc, &d.Categoria, &d.ValorCentavos, &d.ValorBruto, &d.DocumentoHash) == nil {
					prof.Despesas = append(prof.Despesas, d)
				}
			}
		}
	}()

	wg.Wait()
	return prof, nil
}

func (s *PGStore) GetEmpresaProfile(ctx context.Context, doc string) (*EmpresaProfile, error) {
	digits := digitsOnly(doc)
	raiz := digits
	if len(raiz) > 8 {
		raiz = raiz[:8]
	}
	prof := &EmpresaProfile{
		Documento: digits,
		CNPJRaiz:  raiz,
	}
	if raiz == "" {
		return prof, nil
	}

	// Todas as consultas abaixo so dependem de raiz/digits: rodam em
	// paralelo no pool. Cada goroutine escreve apenas no seu proprio
	// campo de prof (Empresa usa variavel local do goroutine).
	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		var emp EmpresaItem
		if err := s.pool.QueryRow(ctx, `
			SELECT cnpj_raiz, razao_social, razao_normalizada, natureza_juridica, porte, capital_social_centavos, capital_social_bruto, snapshot
			FROM empresas
			WHERE cnpj_raiz = $1`, raiz).
			Scan(&emp.CNPJRaiz, &emp.RazaoSocial, &emp.RazaoNormalizada, &emp.NaturezaJuridica, &emp.Porte, &emp.CapitalSocialCentavos, &emp.CapitalSocialBruto, &emp.Snapshot); err == nil {
			prof.Empresa = &emp
		}
	}()

	go func() {
		defer wg.Done()
		eRows, qerr := s.pool.Query(ctx, `
			SELECT cnpj, cnpj_raiz, matriz, nome_fantasia, situacao_cadastral, cnae_principal, uf, municipio_rfb, snapshot
			FROM estabelecimentos
			WHERE cnpj_raiz = $1
			ORDER BY matriz DESC, cnpj ASC
			LIMIT 30`, raiz)
		if qerr == nil {
			defer eRows.Close()
			for eRows.Next() {
				var e EstabelecimentoItem
				if eRows.Scan(&e.CNPJ, &e.CNPJRaiz, &e.Matriz, &e.NomeFantasia, &e.SituacaoCadastral, &e.CNAEPrincipal, &e.UF, &e.MunicipioRFB, &e.Snapshot) == nil {
					prof.Estabelecimentos = append(prof.Estabelecimentos, e)
				}
			}
		}
	}()

	go func() {
		defer wg.Done()
		socRows, qerr := s.pool.Query(ctx, `
			SELECT cnpj_raiz, nome, documento_mascarado, qualificacao, faixa_etaria, data_entrada, snapshot
			FROM socios
			WHERE cnpj_raiz = $1
			LIMIT 50`, raiz)
		if qerr == nil {
			defer socRows.Close()
			for socRows.Next() {
				var sc SocioItem
				if socRows.Scan(&sc.CNPJRaiz, &sc.Nome, &sc.DocumentoMascarado, &sc.Qualificacao, &sc.FaixaEtaria, &sc.DataEntrada, &sc.Snapshot) == nil {
					prof.Socios = append(prof.Socios, sc)
				}
			}
		}
	}()

	go func() {
		defer wg.Done()
		sRows, qerr := s.pool.Query(ctx, `
			SELECT cadastro, documento, nome, orgao_sancionador, tipo_sancao, data_inicio, data_fim, snapshot_data
			FROM sancoes
			WHERE documento = $1 OR documento LIKE $2 || '%'
			ORDER BY id DESC
			LIMIT 50`, digits, raiz)
		if qerr == nil {
			defer sRows.Close()
			for sRows.Next() {
				var sn SancaoItem
				if sRows.Scan(&sn.Cadastro, &sn.Documento, &sn.Nome, &sn.OrgaoSancionador, &sn.TipoSancao, &sn.DataInicio, &sn.DataFim, &sn.SnapshotData) == nil {
					prof.Sancoes = append(prof.Sancoes, sn)
				}
			}
		}
	}()

	go func() {
		defer wg.Done()
		rRows, qerr := s.pool.Query(ctx, `
			SELECT casa, id_casa, ano, mes, fornecedor_nome, fornecedor_doc, categoria, valor_centavos, valor_bruto, documento_hash
			FROM despesas_parlamentares
			WHERE regexp_replace(fornecedor_doc, '[^0-9]', '', 'g') LIKE $1 || '%'
			ORDER BY ano DESC, mes DESC
			LIMIT 100`, raiz)
		if qerr == nil {
			defer rRows.Close()
			for rRows.Next() {
				var d DespesaParlamentarItem
				if rRows.Scan(&d.Casa, &d.IDCasa, &d.Ano, &d.Mes, &d.FornecedorNome, &d.FornecedorDoc, &d.Categoria, &d.ValorCentavos, &d.ValorBruto, &d.DocumentoHash) == nil {
					prof.RecebimentosParl = append(prof.RecebimentosParl, d)
					prof.TotalRecebidoCentavos += d.ValorCentavos
				}
			}
		}
	}()

	wg.Wait()
	return prof, nil
}

func (s *PGStore) ListContratacoesPNCP(ctx context.Context, query, uf string, limit, offset int) ([]ContratacaoPNCPItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx, `
		SELECT numero_controle_pncp, cnpj_orgao, nome_orgao, uf, municipio_ibge, modalidade, objeto, data_publicacao, valor_estimado_centavos, valor_homologado_centavos
		FROM contratacoes_pncp
		WHERE ($1 = '' OR objeto ILIKE '%' || $1 || '%' OR nome_orgao ILIKE '%' || $1 || '%' OR cnpj_orgao LIKE $1 || '%')
		  AND ($2 = '' OR uf = $2)
		ORDER BY data_publicacao DESC NULLS LAST, valor_homologado_centavos DESC
		LIMIT $3 OFFSET $4`, strings.TrimSpace(query), strings.ToUpper(strings.TrimSpace(uf)), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ContratacaoPNCPItem
	for rows.Next() {
		var c ContratacaoPNCPItem
		if err := rows.Scan(&c.NumeroControlePNCP, &c.CNPJOrgao, &c.NomeOrgao, &c.UF, &c.MunicipioIBGE, &c.Modalidade, &c.Objeto, &c.DataPublicacao, &c.ValorEstimadoCentavos, &c.ValorHomologadoCentavos); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) GetContratacaoProfile(ctx context.Context, numeroControle string) (*ContratacaoProfile, error) {
	prof := &ContratacaoProfile{}
	err := s.pool.QueryRow(ctx, `
		SELECT numero_controle_pncp, cnpj_orgao, nome_orgao, uf, municipio_ibge, modalidade, objeto, data_publicacao, valor_estimado_centavos, valor_homologado_centavos
		FROM contratacoes_pncp
		WHERE numero_controle_pncp = $1`, numeroControle).
		Scan(&prof.Contratacao.NumeroControlePNCP, &prof.Contratacao.CNPJOrgao, &prof.Contratacao.NomeOrgao,
			&prof.Contratacao.UF, &prof.Contratacao.MunicipioIBGE, &prof.Contratacao.Modalidade,
			&prof.Contratacao.Objeto, &prof.Contratacao.DataPublicacao,
			&prof.Contratacao.ValorEstimadoCentavos, &prof.Contratacao.ValorHomologadoCentavos)
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, numero_item, descricao, unidade, quantidade, valor_unitario_centavos, valor_total_centavos,
		       codigo_catalogo, tipo_catalogo, classificacao_sugerida, classificacao_confianca, classificacao_metodo
		FROM itens_pncp
		WHERE numero_controle_pncp = $1
		ORDER BY numero_item ASC`, numeroControle)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var it ItemPNCPView
			if rows.Scan(&it.ID, &it.NumeroItem, &it.Descricao, &it.Unidade, &it.Quantidade,
				&it.ValorUnitarioCentavos, &it.ValorTotalCentavos, &it.CodigoCatalogo, &it.TipoCatalogo,
				&it.ClassificacaoSugerida, &it.ClassificacaoConfianca, &it.ClassificacaoMetodo) == nil {
				prof.Itens = append(prof.Itens, it)
			}
		}
	}
	return prof, nil
}

// ListEmpresas lists company roots without requiring a query: empty query
// returns the largest companies by capital, a query ranks by name similarity.
func (s *PGStore) ListEmpresas(ctx context.Context, query string, limit, offset int) ([]EmpresaResumo, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx, `
		SELECT e.cnpj_raiz, e.razao_social, e.natureza_juridica, e.porte, e.capital_social_centavos,
		       (SELECT count(*) FROM estabelecimentos st WHERE st.cnpj_raiz = e.cnpj_raiz) AS qtd
		FROM empresas e
		WHERE ($1 = ''
		       OR e.razao_normalizada ILIKE '%' || unaccent(lower($1)) || '%'
		       OR e.cnpj_raiz LIKE $1 || '%')
		ORDER BY
			CASE WHEN $1 = '' THEN 0 ELSE similarity(e.razao_normalizada, unaccent(lower($1))) END DESC,
			e.capital_social_centavos DESC,
			e.razao_social ASC
		LIMIT $2 OFFSET $3`,
		strings.TrimSpace(query), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []EmpresaResumo
	for rows.Next() {
		var e EmpresaResumo
		if err := rows.Scan(&e.CNPJRaiz, &e.RazaoSocial, &e.NaturezaJuridica, &e.Porte, &e.CapitalSocialCentavos, &e.QtdEstabelecimentos); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListSancoes lists sanctions without requiring a query, newest first,
// optionally filtered by free text and by sanction type.
func (s *PGStore) ListSancoes(ctx context.Context, query, tipo string, limit, offset int) ([]SancaoItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx, `
		SELECT cadastro, documento, nome, orgao_sancionador, tipo_sancao, data_inicio, data_fim, snapshot_data
		FROM sancoes
		WHERE ($1 = '' OR nome ILIKE '%' || $1 || '%' OR documento LIKE '%' || $1 || '%')
		  AND ($2 = '' OR tipo_sancao ILIKE '%' || $2 || '%')
		ORDER BY data_inicio DESC NULLS LAST, id DESC
		LIMIT $3 OFFSET $4`,
		strings.TrimSpace(query), strings.TrimSpace(tipo), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SancaoItem
	for rows.Next() {
		var sn SancaoItem
		if err := rows.Scan(&sn.Cadastro, &sn.Documento, &sn.Nome, &sn.OrgaoSancionador, &sn.TipoSancao, &sn.DataInicio, &sn.DataFim, &sn.SnapshotData); err != nil {
			return nil, err
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

// GastosPorUF aggregates parliamentary spending per state (largest first).
func (s *PGStore) GastosPorUF(ctx context.Context, limit int) ([]UFGasto, error) {
	if limit <= 0 || limit > 27 {
		limit = 10
	}
	rows, err := s.pool.Query(ctx, `
		SELECT p.uf, COALESCE(SUM(d.valor_centavos), 0), COUNT(*), COUNT(DISTINCT p.id_casa)
		FROM despesas_parlamentares d
		JOIN parlamentares p ON p.casa = d.casa AND p.id_casa = d.id_casa
		WHERE p.uf <> ''
		GROUP BY p.uf
		ORDER BY 2 DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []UFGasto
	for rows.Next() {
		var u UFGasto
		if err := rows.Scan(&u.UF, &u.TotalCentavos, &u.QtdDespesas, &u.Parlamentares); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// LicitacoesResumo returns totals for the PNCP contract base.
func (s *PGStore) LicitacoesResumo(ctx context.Context) (LicitacoesResumo, error) {
	var r LicitacoesResumo
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(valor_homologado_centavos), 0), COUNT(DISTINCT cnpj_orgao)
		FROM contratacoes_pncp`).Scan(&r.Total, &r.SomaHomologadaCentavos, &r.Orgaos)
	return r, err
}

func digitsOnly(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (s *PGStore) CreateRevisaoMatch(ctx context.Context, in RevisaoMatchInput) (int64, error) {
	dadosA := defaultJSON(in.DadosA)
	dadosB := defaultJSON(in.DadosB)
	sinais := defaultJSON(in.Sinais)
	sug := defaultJSON(in.SugestaoIA)
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO revisao_matches (entidade_tipo, origem_a, origem_b, dados_a, dados_b, score, sinais, sugestao_ia)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		in.EntidadeTipo, in.OrigemA, in.OrigemB, dadosA, dadosB, in.Score, sinais, sug,
	).Scan(&id)
	return id, err
}

func (s *PGStore) ListRevisaoMatches(ctx context.Context, status string, limit int) ([]RevisaoMatch, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if status == "" {
		status = "pending"
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, entidade_tipo, origem_a, origem_b, dados_a, dados_b, score, sinais, sugestao_ia, status, nota, criada_em, revisada_em
		FROM revisao_matches
		WHERE ($1 = 'all' OR status = $1)
		ORDER BY criada_em DESC, id DESC
		LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RevisaoMatch
	for rows.Next() {
		var m RevisaoMatch
		if err := rows.Scan(&m.ID, &m.EntidadeTipo, &m.OrigemA, &m.OrigemB, &m.DadosA, &m.DadosB, &m.Score, &m.Sinais, &m.SugestaoIA, &m.Status, &m.Nota, &m.CriadaEm, &m.RevisadaEm); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) DecideRevisaoMatch(ctx context.Context, id int64, status, nota string) error {
	if status != "approved" && status != "rejected" {
		return fmt.Errorf("invalid decision status: %s", status)
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE revisao_matches
		SET status = $2, nota = $3, revisada_em = NOW()
		WHERE id = $1`, id, status, nota)
	return err
}

// ResetAllData truncates all ingested data, telemetry, checkpoints and logs while keeping schema migrations.
func (s *PGStore) ResetAllData(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		TRUNCATE TABLE
			indicadores_setoriais,
			licitacoes_subnacionais,
			atos_oficiais,
			financas_publicas,
			transferencias,
			orgaos_publicos,
			acervo_legal,
			precos_referencia,
			candidaturas_tse,
			despesas_parlamentares,
			parlamentares,
			sancoes,
			itens_pncp,
			contratacoes_pncp,
			catalogo_compras,
			revisao_matches,
			pessoa_vinculos,
			pessoas,
			socios,
			estabelecimentos,
			empresas,
			municipios,
			ufs,
			ia_execucoes,
			coleta_checkpoints,
			coletas
		RESTART IDENTITY CASCADE`)
	if err != nil {
		return err
	}
	_, _ = s.pool.Exec(ctx, `VACUUM FULL`)
	return nil
}

func (s *PGStore) UpsertOrgaosPublicos(ctx context.Context, items []OrgaoPublicoItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO orgaos_publicos (codigo_siorg, codigo_siafi, uasg, cnpj, nome, sigla, poder, esfera, uf, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (codigo_siorg) DO UPDATE SET
				nome = EXCLUDED.nome,
				sigla = EXCLUDED.sigla,
				cnpj = COALESCE(NULLIF(EXCLUDED.cnpj, ''), orgaos_publicos.cnpj),
				coleta_id = EXCLUDED.coleta_id`,
			it.CodigoSIORG, it.CodigoSIAFI, it.UASG, it.CNPJ, it.Nome, it.Sigla, it.Poder, it.Esfera, it.UF, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertTransferencias(ctx context.Context, items []TransferenciaItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO transferencias (fonte, numero_instrumento, concedente, convenente_cnpj, convenente_nome, uf, municipio_ibge, objeto, valor_centavos, situacao, data_ref, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (fonte, numero_instrumento) DO UPDATE SET
				situacao = EXCLUDED.situacao,
				valor_centavos = EXCLUDED.valor_centavos,
				coleta_id = EXCLUDED.coleta_id`,
			it.Fonte, it.NumeroInstrumento, it.Concedente, it.ConvenenteCNPJ, it.ConvenenteNome,
			it.UF, it.MunicipioIBGE, it.Objeto, it.ValorCentavos, it.Situacao, it.DataRef, nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertAtosOficiais(ctx context.Context, items []AtoOficialItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		h := md5Hex(it.Fonte, it.DataPub, it.Secao, it.Titulo, it.URLOrigem)
		cnpjs := it.CNPJsExtraidos
		if cnpjs == nil {
			cnpjs = []string{}
		}
		batch.Queue(`
			INSERT INTO atos_oficiais (fonte, secao, data_pub, territorio_ibge, orgao, titulo, texto, url_origem, cnpjs_extraidos, coleta_id, registro_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (registro_hash) DO NOTHING`,
			it.Fonte, it.Secao, it.DataPub, it.TerritorioIBGE, it.Orgao, it.Titulo, it.Texto, it.URLOrigem, cnpjs, nullableID(it.ColetaID), h,
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) ListAtosNaoEnriquecidos(ctx context.Context, limit int) ([]AtoOficialItem, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, fonte, secao, data_pub, territorio_ibge, orgao, titulo, texto, url_origem, cnpjs_extraidos
		FROM atos_oficiais
		WHERE tipo_ato_ia = '' AND (titulo <> '' OR texto <> '')
		ORDER BY id ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []AtoOficialItem
	for rows.Next() {
		var a AtoOficialItem
		if err := rows.Scan(&a.ID, &a.Fonte, &a.Secao, &a.DataPub, &a.TerritorioIBGE, &a.Orgao, &a.Titulo, &a.Texto, &a.URLOrigem, &a.CNPJsExtraidos); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateAtoEnriquecimento(ctx context.Context, id int64, tipoAto, resumo string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE atos_oficiais
		SET tipo_ato_ia = $2, resumo_ia = $3, enriquecido_em = NOW()
		WHERE id = $1`, id, tipoAto, resumo)
	return err
}

func (s *PGStore) UpsertIndicadoresSetoriais(ctx context.Context, items []IndicadorSetorialItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		h := md5Hex(it.Dominio, it.Fonte, it.ChaveEntidade, fmt.Sprintf("%d", it.Ano), it.Indicador, it.ValorTexto)
		batch.Queue(`
			INSERT INTO indicadores_setoriais (dominio, fonte, chave_entidade, uf, municipio_ibge, ano, indicador, valor_num, valor_texto, metadados, coleta_id, registro_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (registro_hash) DO NOTHING`,
			it.Dominio, it.Fonte, it.ChaveEntidade, it.UF, it.MunicipioIBGE, it.Ano,
			it.Indicador, it.ValorNum, it.ValorTexto, defaultJSON(it.Metadados), nullableID(it.ColetaID), h,
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) UpsertAcervoLegal(ctx context.Context, items []AcervoLegalItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		batch.Queue(`
			INSERT INTO acervo_legal (fonte, tipo, identificador, titulo, texto, url_origem, metadados, coleta_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (fonte, identificador) DO UPDATE SET
				titulo = EXCLUDED.titulo,
				texto = EXCLUDED.texto,
				url_origem = EXCLUDED.url_origem,
				coleta_id = EXCLUDED.coleta_id`,
			it.Fonte, it.Tipo, it.Identificador, it.Titulo, it.Texto, it.URLOrigem, defaultJSON(it.Metadados), nullableID(it.ColetaID),
		)
	}
	return execBatch(ctx, s.pool, batch)
}

func (s *PGStore) IAEnrichmentForecast(ctx context.Context) ([]IAForecastItem, error) {
	avgByTask := map[string]float64{}
	rows, err := s.pool.Query(ctx, `
		SELECT tarefa, COALESCE(avg(NULLIF(duracao_ms, 0)), 0)
		FROM ia_execucoes
		GROUP BY tarefa`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t string
			var avg float64
			if rows.Scan(&t, &avg) == nil && avg > 0 {
				avgByTask[t] = avg
			}
		}
	}

	var pendItens, procItens, pendAtos, procAtos, totalParl, procPessoas int64
	_ = s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM itens_pncp WHERE classificacao_sugerida = ''),
			(SELECT count(*) FROM itens_pncp WHERE classificacao_sugerida <> ''),
			(SELECT count(*) FROM atos_oficiais WHERE tipo_ato_ia = ''),
			(SELECT count(*) FROM atos_oficiais WHERE tipo_ato_ia <> ''),
			(SELECT count(*) FROM parlamentares),
			(SELECT count(*) FROM pessoas)
	`).Scan(&pendItens, &procItens, &pendAtos, &procAtos, &totalParl, &procPessoas)

	pendPessoas := totalParl - procPessoas
	if pendPessoas < 0 {
		pendPessoas = 0
	}

	build := func(tarefa, desc string, pend, proc int64, fallbackMs float64) IAForecastItem {
		avg := avgByTask[tarefa]
		if avg <= 0 {
			avg = fallbackMs
		}
		etaSec := int64(float64(pend) * avg / 1000.0)
		return IAForecastItem{
			Tarefa:       tarefa,
			Descricao:    desc,
			Pendentes:    pend,
			Processados:  proc,
			TempoMedioMs: avg,
			ETASegundos:  etaSec,
			ETAHumano:    FormatETASeconds(etaSec),
		}
	}

	return []IAForecastItem{
		build("classificar_catalogo", "Classificacao CATMAT/CATSER de itens PNCP", pendItens, procItens, 1200),
		build("enriquecer_atos", "Classificacao e resumo de atos oficiais (DOU/Diarios)", pendAtos, procAtos, 1800),
		build("er_pessoa", "Cruzamento parlamentares x TSE (Entity Resolution)", pendPessoas, procPessoas, 1500),
	}, nil
}

// FormatETASeconds formats remaining seconds in a readable Portuguese duration string.
func FormatETASeconds(sec int64) string {
	if sec <= 0 {
		return "0s"
	}
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	min := sec / 60
	remSec := sec % 60
	if min < 60 {
		return fmt.Sprintf("%dm %ds", min, remSec)
	}
	hr := min / 60
	remMin := min % 60
	return fmt.Sprintf("%dh %dm", hr, remMin)
}

func execBatch(ctx context.Context, pool *pgxpool.Pool, batch *pgx.Batch) (int64, error) {
	br := pool.SendBatch(ctx, batch)
	defer br.Close()

	var total int64
	for i := 0; i < batch.Len(); i++ {
		ct, err := br.Exec()
		if err != nil {
			return total, err
		}
		total += ct.RowsAffected()
	}
	return total, nil
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func defaultJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

func md5Hex(parts ...string) string {
	sum := md5.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}
