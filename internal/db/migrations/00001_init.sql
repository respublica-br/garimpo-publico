-- +goose Up
-- +goose StatementBegin
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS fuzzystrmatch;

DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS postgis;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'postgis extension unavailable, continuing without spatial extension';
END $$;

DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS vector;
EXCEPTION WHEN OTHERS THEN
    RAISE NOTICE 'vector (pgvector) extension unavailable, continuing without vector column';
END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS coletas (
    id                 BIGSERIAL PRIMARY KEY,
    fonte              TEXT NOT NULL,
    escopo             TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL CHECK (status IN ('running', 'success', 'partial', 'error')),
    iniciada_em        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finalizada_em      TIMESTAMPTZ,
    duracao_ms         BIGINT NOT NULL DEFAULT 0,
    registros_lidos    BIGINT NOT NULL DEFAULT 0,
    registros_gravados BIGINT NOT NULL DEFAULT 0,
    erros_count        BIGINT NOT NULL DEFAULT 0,
    url_origem         TEXT NOT NULL DEFAULT '',
    sha256             TEXT NOT NULL DEFAULT '',
    etag               TEXT NOT NULL DEFAULT '',
    licenca            TEXT NOT NULL DEFAULT '',
    resumo_erro        TEXT NOT NULL DEFAULT '',
    metadados          JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_coletas_fonte_iniciada ON coletas (fonte, iniciada_em DESC);

CREATE TABLE IF NOT EXISTS ia_execucoes (
    id                BIGSERIAL PRIMARY KEY,
    tarefa            TEXT NOT NULL,
    provedor          TEXT NOT NULL DEFAULT 'ollama',
    modelo            TEXT NOT NULL,
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    total_tokens      INTEGER NOT NULL DEFAULT 0,
    duracao_ms        BIGINT NOT NULL DEFAULT 0,
    tok_per_sec       DOUBLE PRECISION NOT NULL DEFAULT 0,
    parse_ok          BOOLEAN NOT NULL DEFAULT TRUE,
    erro              TEXT NOT NULL DEFAULT '',
    referencia_tipo   TEXT NOT NULL DEFAULT '',
    referencia_id     TEXT NOT NULL DEFAULT '',
    criada_em         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ia_execucoes_criada ON ia_execucoes (criada_em DESC);
CREATE INDEX IF NOT EXISTS idx_ia_execucoes_tarefa ON ia_execucoes (tarefa, criada_em DESC);

CREATE TABLE IF NOT EXISTS ufs (
    codigo_ibge INTEGER PRIMARY KEY,
    sigla       TEXT NOT NULL UNIQUE,
    nome        TEXT NOT NULL,
    regiao      TEXT NOT NULL DEFAULT '',
    coleta_id   BIGINT REFERENCES coletas(id)
);

CREATE TABLE IF NOT EXISTS municipios (
    codigo_ibge      INTEGER PRIMARY KEY,
    codigo_rfb       TEXT NOT NULL DEFAULT '',
    codigo_tse       TEXT NOT NULL DEFAULT '',
    nome             TEXT NOT NULL,
    nome_normalizado TEXT NOT NULL,
    uf_sigla         TEXT NOT NULL,
    coleta_id        BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_municipios_nome_trgm ON municipios USING GIN (nome_normalizado gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_municipios_uf ON municipios (uf_sigla);

CREATE TABLE IF NOT EXISTS empresas (
    cnpj_raiz               TEXT PRIMARY KEY,
    razao_social            TEXT NOT NULL,
    razao_normalizada       TEXT NOT NULL,
    natureza_juridica       TEXT NOT NULL DEFAULT '',
    porte                   TEXT NOT NULL DEFAULT '',
    capital_social_centavos BIGINT NOT NULL DEFAULT 0,
    capital_social_bruto    TEXT NOT NULL DEFAULT '',
    snapshot                TEXT NOT NULL DEFAULT '',
    coleta_id               BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_empresas_razao_trgm ON empresas USING GIN (razao_normalizada gin_trgm_ops);

CREATE TABLE IF NOT EXISTS estabelecimentos (
    cnpj               TEXT PRIMARY KEY,
    cnpj_raiz          TEXT NOT NULL,
    matriz             BOOLEAN NOT NULL DEFAULT FALSE,
    nome_fantasia      TEXT NOT NULL DEFAULT '',
    situacao_cadastral TEXT NOT NULL DEFAULT '',
    cnae_principal     TEXT NOT NULL DEFAULT '',
    uf                 TEXT NOT NULL DEFAULT '',
    municipio_rfb      TEXT NOT NULL DEFAULT '',
    municipio_ibge     INTEGER,
    snapshot           TEXT NOT NULL DEFAULT '',
    coleta_id          BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_estabelecimentos_raiz ON estabelecimentos (cnpj_raiz);
CREATE INDEX IF NOT EXISTS idx_estabelecimentos_uf ON estabelecimentos (uf);

CREATE TABLE IF NOT EXISTS socios (
    id                 BIGSERIAL PRIMARY KEY,
    cnpj_raiz          TEXT NOT NULL,
    nome               TEXT NOT NULL,
    documento_mascarado TEXT NOT NULL DEFAULT '',
    qualificacao       TEXT NOT NULL DEFAULT '',
    faixa_etaria       TEXT NOT NULL DEFAULT '',
    data_entrada       TEXT NOT NULL DEFAULT '',
    snapshot           TEXT NOT NULL DEFAULT '',
    coleta_id          BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_socios_raiz ON socios (cnpj_raiz);

CREATE TABLE IF NOT EXISTS pessoas (
    id               BIGSERIAL PRIMARY KEY,
    nome_civil       TEXT NOT NULL,
    nome_normalizado TEXT NOT NULL,
    cpf_hash         TEXT UNIQUE,
    data_nascimento  TEXT NOT NULL DEFAULT '',
    uf               TEXT NOT NULL DEFAULT '',
    origem_principal TEXT NOT NULL DEFAULT '',
    criada_em        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pessoas_nome_trgm ON pessoas USING GIN (nome_normalizado gin_trgm_ops);

CREATE TABLE IF NOT EXISTS pessoa_vinculos (
    id                 BIGSERIAL PRIMARY KEY,
    pessoa_id          BIGINT NOT NULL REFERENCES pessoas(id) ON DELETE CASCADE,
    fonte              TEXT NOT NULL,
    registro_origem_id TEXT NOT NULL,
    metodo             TEXT NOT NULL,
    score              DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    evidencia          JSONB NOT NULL DEFAULT '{}'::jsonb,
    criado_em          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (fonte, registro_origem_id)
);

CREATE TABLE IF NOT EXISTS revisao_matches (
    id            BIGSERIAL PRIMARY KEY,
    entidade_tipo TEXT NOT NULL,
    origem_a      TEXT NOT NULL,
    origem_b      TEXT NOT NULL,
    dados_a       JSONB NOT NULL DEFAULT '{}'::jsonb,
    dados_b       JSONB NOT NULL DEFAULT '{}'::jsonb,
    score         DOUBLE PRECISION NOT NULL DEFAULT 0,
    sinais        JSONB NOT NULL DEFAULT '{}'::jsonb,
    sugestao_ia   JSONB NOT NULL DEFAULT '{}'::jsonb,
    status        TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    nota          TEXT NOT NULL DEFAULT '',
    criada_em     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revisada_em   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_revisao_matches_status ON revisao_matches (status, criada_em DESC);

CREATE TABLE IF NOT EXISTS catalogo_compras (
    id                    BIGSERIAL PRIMARY KEY,
    tipo                  TEXT NOT NULL CHECK (tipo IN ('CATMAT', 'CATSER')),
    codigo                TEXT NOT NULL,
    descricao             TEXT NOT NULL,
    descricao_normalizada TEXT NOT NULL,
    grupo                 TEXT NOT NULL DEFAULT '',
    classe                TEXT NOT NULL DEFAULT '',
    pdm                   TEXT NOT NULL DEFAULT '',
    ativo                 BOOLEAN NOT NULL DEFAULT TRUE,
    embedding_modelo      TEXT NOT NULL DEFAULT '',
    coleta_id             BIGINT REFERENCES coletas(id),
    UNIQUE (tipo, codigo)
);

CREATE INDEX IF NOT EXISTS idx_catalogo_desc_trgm ON catalogo_compras USING GIN (descricao_normalizada gin_trgm_ops);

CREATE TABLE IF NOT EXISTS contratacoes_pncp (
    numero_controle_pncp    TEXT PRIMARY KEY,
    cnpj_orgao              TEXT NOT NULL DEFAULT '',
    nome_orgao              TEXT NOT NULL DEFAULT '',
    uf                      TEXT NOT NULL DEFAULT '',
    municipio_ibge          INTEGER,
    modalidade              TEXT NOT NULL DEFAULT '',
    objeto                  TEXT NOT NULL DEFAULT '',
    data_publicacao         TIMESTAMPTZ,
    valor_estimado_centavos BIGINT NOT NULL DEFAULT 0,
    valor_homologado_centavos BIGINT NOT NULL DEFAULT 0,
    coleta_id               BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_pncp_orgao ON contratacoes_pncp (cnpj_orgao);
CREATE INDEX IF NOT EXISTS idx_pncp_uf ON contratacoes_pncp (uf);

CREATE TABLE IF NOT EXISTS itens_pncp (
    id                      BIGSERIAL PRIMARY KEY,
    numero_controle_pncp    TEXT NOT NULL REFERENCES contratacoes_pncp(numero_controle_pncp) ON DELETE CASCADE,
    numero_item             INTEGER NOT NULL,
    descricao               TEXT NOT NULL DEFAULT '',
    unidade                 TEXT NOT NULL DEFAULT '',
    quantidade              DOUBLE PRECISION NOT NULL DEFAULT 0,
    valor_unitario_centavos BIGINT NOT NULL DEFAULT 0,
    valor_total_centavos    BIGINT NOT NULL DEFAULT 0,
    codigo_catalogo         TEXT NOT NULL DEFAULT '',
    tipo_catalogo           TEXT NOT NULL DEFAULT '',
    classificacao_sugerida  TEXT NOT NULL DEFAULT '',
    classificacao_confianca DOUBLE PRECISION NOT NULL DEFAULT 0,
    classificacao_metodo    TEXT NOT NULL DEFAULT '',
    coleta_id               BIGINT REFERENCES coletas(id),
    UNIQUE (numero_controle_pncp, numero_item)
);

CREATE TABLE IF NOT EXISTS sancoes (
    id                BIGSERIAL PRIMARY KEY,
    cadastro          TEXT NOT NULL,
    documento         TEXT NOT NULL DEFAULT '',
    nome              TEXT NOT NULL DEFAULT '',
    orgao_sancionador TEXT NOT NULL DEFAULT '',
    tipo_sancao       TEXT NOT NULL DEFAULT '',
    data_inicio       TEXT NOT NULL DEFAULT '',
    data_fim          TEXT NOT NULL DEFAULT '',
    snapshot_data     TEXT NOT NULL DEFAULT '',
    coleta_id         BIGINT REFERENCES coletas(id)
);

CREATE INDEX IF NOT EXISTS idx_sancoes_documento ON sancoes (documento);
CREATE INDEX IF NOT EXISTS idx_sancoes_cadastro ON sancoes (cadastro);

CREATE TABLE IF NOT EXISTS acervo_legal (
    id               BIGSERIAL PRIMARY KEY,
    fonte            TEXT NOT NULL,
    tipo             TEXT NOT NULL,
    identificador    TEXT NOT NULL,
    titulo           TEXT NOT NULL DEFAULT '',
    texto            TEXT NOT NULL DEFAULT '',
    url_origem       TEXT NOT NULL DEFAULT '',
    metadados        JSONB NOT NULL DEFAULT '{}'::jsonb,
    embedding_modelo TEXT NOT NULL DEFAULT '',
    coleta_id        BIGINT REFERENCES coletas(id),
    UNIQUE (fonte, identificador)
);

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'vector') THEN
        ALTER TABLE catalogo_compras ADD COLUMN IF NOT EXISTS embedding vector(1024);
        ALTER TABLE acervo_legal ADD COLUMN IF NOT EXISTS embedding vector(1024);
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS acervo_legal;
DROP TABLE IF EXISTS sancoes;
DROP TABLE IF EXISTS itens_pncp;
DROP TABLE IF EXISTS contratacoes_pncp;
DROP TABLE IF EXISTS catalogo_compras;
DROP TABLE IF EXISTS revisao_matches;
DROP TABLE IF EXISTS pessoa_vinculos;
DROP TABLE IF EXISTS pessoas;
DROP TABLE IF EXISTS socios;
DROP TABLE IF EXISTS estabelecimentos;
DROP TABLE IF EXISTS empresas;
DROP TABLE IF EXISTS municipios;
DROP TABLE IF EXISTS ufs;
DROP TABLE IF EXISTS ia_execucoes;
DROP TABLE IF EXISTS coletas;
