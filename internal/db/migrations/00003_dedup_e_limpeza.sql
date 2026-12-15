-- +goose Up
ALTER TABLE sancoes ADD COLUMN IF NOT EXISTS registro_hash TEXT NOT NULL DEFAULT '';
UPDATE sancoes
SET registro_hash = md5(
    coalesce(cadastro, '') || '|' ||
    coalesce(documento, '') || '|' ||
    coalesce(nome, '') || '|' ||
    coalesce(tipo_sancao, '') || '|' ||
    coalesce(data_inicio, '') || '|' ||
    coalesce(snapshot_data, '')
)
WHERE registro_hash = '';

DELETE FROM sancoes a
USING sancoes b
WHERE a.id > b.id
  AND a.registro_hash = b.registro_hash;

CREATE UNIQUE INDEX IF NOT EXISTS idx_sancoes_registro_hash ON sancoes (registro_hash);

ALTER TABLE socios ADD COLUMN IF NOT EXISTS registro_hash TEXT NOT NULL DEFAULT '';
UPDATE socios
SET registro_hash = md5(
    coalesce(cnpj_raiz, '') || '|' ||
    coalesce(nome, '') || '|' ||
    coalesce(documento_mascarado, '') || '|' ||
    coalesce(qualificacao, '') || '|' ||
    coalesce(snapshot, '')
)
WHERE registro_hash = '';

DELETE FROM socios a
USING socios b
WHERE a.id > b.id
  AND a.registro_hash = b.registro_hash;

CREATE UNIQUE INDEX IF NOT EXISTS idx_socios_registro_hash ON socios (registro_hash);

UPDATE coletas
SET status = 'error',
    finalizada_em = COALESCE(finalizada_em, NOW()),
    resumo_erro = CASE
        WHEN resumo_erro = '' THEN 'interrompida por reinicio do servidor'
        ELSE resumo_erro
    END
WHERE status = 'running';

-- +goose Down
DROP INDEX IF EXISTS idx_socios_registro_hash;
ALTER TABLE socios DROP COLUMN IF EXISTS registro_hash;
DROP INDEX IF EXISTS idx_sancoes_registro_hash;
ALTER TABLE sancoes DROP COLUMN IF EXISTS registro_hash;
