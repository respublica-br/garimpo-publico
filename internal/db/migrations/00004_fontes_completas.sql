-- +goose Up
CREATE TABLE IF NOT EXISTS orgaos_publicos (
    codigo_siorg TEXT PRIMARY KEY,
    codigo_siafi TEXT NOT NULL DEFAULT '',
    uasg         TEXT NOT NULL DEFAULT '',
    cnpj         TEXT NOT NULL DEFAULT '',
    nome         TEXT NOT NULL,
    sigla        TEXT NOT NULL DEFAULT '',
    poder        TEXT NOT NULL DEFAULT '',
    esfera       TEXT NOT NULL DEFAULT '',
    uf           TEXT NOT NULL DEFAULT '',
    coleta_id    BIGINT REFERENCES coletas(id)
);

CREATE TABLE IF NOT EXISTS transferencias (
    id                 BIGSERIAL PRIMARY KEY,
    fonte              TEXT NOT NULL,
    numero_instrumento TEXT NOT NULL,
    concedente         TEXT NOT NULL DEFAULT '',
    convenente_cnpj    TEXT NOT NULL DEFAULT '',
    convenente_nome    TEXT NOT NULL DEFAULT '',
    uf                 TEXT NOT NULL DEFAULT '',
    municipio_ibge     INTEGER,
    objeto             TEXT NOT NULL DEFAULT '',
    valor_centavos     BIGINT NOT NULL DEFAULT 0,
    situacao           TEXT NOT NULL DEFAULT '',
    data_ref           TEXT NOT NULL DEFAULT '',
    coleta_id          BIGINT REFERENCES coletas(id),
    UNIQUE (fonte, numero_instrumento)
);

CREATE INDEX IF NOT EXISTS idx_transferencias_cnpj ON transferencias (convenente_cnpj);

CREATE TABLE IF NOT EXISTS financas_publicas (
    id            BIGSERIAL PRIMARY KEY,
    fonte         TEXT NOT NULL,
    ente_ibge     INTEGER,
    exercicio     INTEGER NOT NULL DEFAULT 0,
    periodo       TEXT NOT NULL DEFAULT '',
    demonstrativo TEXT NOT NULL DEFAULT '',
    conta         TEXT NOT NULL DEFAULT '',
    valor_centavos BIGINT NOT NULL DEFAULT 0,
    valor_texto   TEXT NOT NULL DEFAULT '',
    coleta_id     BIGINT REFERENCES coletas(id),
    registro_hash TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS atos_oficiais (
    id               BIGSERIAL PRIMARY KEY,
    fonte            TEXT NOT NULL,
    secao            TEXT NOT NULL DEFAULT '',
    data_pub         TEXT NOT NULL DEFAULT '',
    territorio_ibge  INTEGER,
    orgao            TEXT NOT NULL DEFAULT '',
    titulo           TEXT NOT NULL DEFAULT '',
    texto            TEXT NOT NULL DEFAULT '',
    url_origem       TEXT NOT NULL DEFAULT '',
    cnpjs_extraidos  TEXT[] NOT NULL DEFAULT '{}',
    tipo_ato_ia      TEXT NOT NULL DEFAULT '',
    resumo_ia        TEXT NOT NULL DEFAULT '',
    enriquecido_em   TIMESTAMPTZ,
    coleta_id        BIGINT REFERENCES coletas(id),
    registro_hash    TEXT NOT NULL UNIQUE
);

CREATE INDEX IF NOT EXISTS idx_atos_oficiais_pendentes ON atos_oficiais (id) WHERE tipo_ato_ia = '';

CREATE TABLE IF NOT EXISTS licitacoes_subnacionais (
    id             BIGSERIAL PRIMARY KEY,
    fonte          TEXT NOT NULL,
    uf             TEXT NOT NULL DEFAULT '',
    municipio      TEXT NOT NULL DEFAULT '',
    numero         TEXT NOT NULL DEFAULT '',
    modalidade     TEXT NOT NULL DEFAULT '',
    objeto         TEXT NOT NULL DEFAULT '',
    fornecedor_doc TEXT NOT NULL DEFAULT '',
    valor_centavos BIGINT NOT NULL DEFAULT 0,
    data_ref       TEXT NOT NULL DEFAULT '',
    coleta_id      BIGINT REFERENCES coletas(id),
    registro_hash  TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS indicadores_setoriais (
    id             BIGSERIAL PRIMARY KEY,
    dominio        TEXT NOT NULL,
    fonte          TEXT NOT NULL,
    chave_entidade TEXT NOT NULL DEFAULT '',
    uf             TEXT NOT NULL DEFAULT '',
    municipio_ibge INTEGER,
    ano            INTEGER NOT NULL DEFAULT 0,
    indicador      TEXT NOT NULL,
    valor_num      DOUBLE PRECISION NOT NULL DEFAULT 0,
    valor_texto    TEXT NOT NULL DEFAULT '',
    metadados      JSONB NOT NULL DEFAULT '{}'::jsonb,
    coleta_id      BIGINT REFERENCES coletas(id),
    registro_hash  TEXT NOT NULL UNIQUE
);

-- +goose Down
DROP TABLE IF EXISTS indicadores_setoriais;
DROP TABLE IF EXISTS licitacoes_subnacionais;
DROP TABLE IF EXISTS atos_oficiais;
DROP TABLE IF EXISTS financas_publicas;
DROP TABLE IF EXISTS transferencias;
DROP TABLE IF EXISTS orgaos_publicos;
