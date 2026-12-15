-- +goose Up
CREATE TABLE IF NOT EXISTS coleta_checkpoints (
    fonte              TEXT NOT NULL,
    janela             TEXT NOT NULL,
    status             TEXT NOT NULL CHECK (status IN ('done', 'error', 'partial')),
    registros_lidos    BIGINT NOT NULL DEFAULT 0,
    registros_gravados BIGINT NOT NULL DEFAULT 0,
    erro               TEXT NOT NULL DEFAULT '',
    atualizado_em      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (fonte, janela)
);

CREATE TABLE IF NOT EXISTS parlamentares (
    casa             TEXT NOT NULL,
    id_casa          TEXT NOT NULL,
    nome             TEXT NOT NULL,
    nome_normalizado TEXT NOT NULL,
    partido          TEXT NOT NULL DEFAULT '',
    uf               TEXT NOT NULL DEFAULT '',
    cpf_hash         TEXT NOT NULL DEFAULT '',
    url_foto         TEXT NOT NULL DEFAULT '',
    coleta_id        BIGINT REFERENCES coletas(id),
    PRIMARY KEY (casa, id_casa)
);

CREATE INDEX IF NOT EXISTS idx_parlamentares_nome_trgm ON parlamentares USING GIN (nome_normalizado gin_trgm_ops);

CREATE TABLE IF NOT EXISTS despesas_parlamentares (
    id              BIGSERIAL PRIMARY KEY,
    casa            TEXT NOT NULL,
    id_casa         TEXT NOT NULL,
    ano             INTEGER NOT NULL,
    mes             INTEGER NOT NULL DEFAULT 0,
    fornecedor_nome TEXT NOT NULL DEFAULT '',
    fornecedor_doc  TEXT NOT NULL DEFAULT '',
    categoria       TEXT NOT NULL DEFAULT '',
    valor_centavos  BIGINT NOT NULL DEFAULT 0,
    valor_bruto     TEXT NOT NULL DEFAULT '',
    documento_hash  TEXT NOT NULL,
    coleta_id       BIGINT REFERENCES coletas(id),
    UNIQUE (casa, ano, documento_hash)
);

CREATE INDEX IF NOT EXISTS idx_despesas_parl_doc ON despesas_parlamentares (fornecedor_doc);

CREATE TABLE IF NOT EXISTS candidaturas_tse (
    ano          INTEGER NOT NULL,
    sq_candidato TEXT NOT NULL,
    uf           TEXT NOT NULL DEFAULT '',
    cargo        TEXT NOT NULL DEFAULT '',
    nome         TEXT NOT NULL,
    nome_urna    TEXT NOT NULL DEFAULT '',
    partido      TEXT NOT NULL DEFAULT '',
    cpf_hash     TEXT NOT NULL DEFAULT '',
    situacao     TEXT NOT NULL DEFAULT '',
    coleta_id    BIGINT REFERENCES coletas(id),
    PRIMARY KEY (ano, sq_candidato)
);

CREATE INDEX IF NOT EXISTS idx_candidaturas_tse_nome ON candidaturas_tse USING GIN (nome gin_trgm_ops);

CREATE TABLE IF NOT EXISTS precos_referencia (
    id              BIGSERIAL PRIMARY KEY,
    fonte           TEXT NOT NULL,
    codigo_item     TEXT NOT NULL DEFAULT '',
    descricao       TEXT NOT NULL DEFAULT '',
    unidade         TEXT NOT NULL DEFAULT '',
    uf              TEXT NOT NULL DEFAULT '',
    municipio       TEXT NOT NULL DEFAULT '',
    valor_centavos  BIGINT NOT NULL DEFAULT 0,
    referencia_data TEXT NOT NULL DEFAULT '',
    teto_legal      BOOLEAN NOT NULL DEFAULT FALSE,
    coleta_id       BIGINT REFERENCES coletas(id)
);

-- +goose Down
DROP TABLE IF EXISTS precos_referencia;
DROP TABLE IF EXISTS candidaturas_tse;
DROP TABLE IF EXISTS despesas_parlamentares;
DROP TABLE IF EXISTS parlamentares;
DROP TABLE IF EXISTS coleta_checkpoints;
