-- +goose Up
-- 1) Enxuga despesas_parlamentares.documento_hash: linhas da Camara gravavam
--    o ID composto "camara:ANO:<sha256>:N" (78 chars) numa coluna que ja tem
--    casa e ano separados, e esse texto entra no indice unico
--    (casa, ano, documento_hash) — o maior do banco. Reduzir ao sha256 puro
--    (64 chars) foi verificado sem colisoes em (casa, ano, sha256).
UPDATE despesas_parlamentares
SET documento_hash = substring(documento_hash FROM '[0-9a-f]{64}')
WHERE documento_hash ~ '^[a-z]+:[0-9]+:[0-9a-f]{64}:[0-9]+$';

-- 2) O indice em fornecedor_doc (texto formatado) nao serve a consulta do
--    perfil de empresa, que filtra por regexp_replace(fornecedor_doc,...)
--    — ela lia centenas de milhoes de tuplas por busca. Indice de expressao
--    sobre os digitos resolve a consulta com leitura proporcional ao resultado.
DROP INDEX IF EXISTS idx_despesas_parl_doc;
CREATE INDEX idx_despesas_parl_doc_digitos
    ON despesas_parlamentares ((regexp_replace(fornecedor_doc, '[^0-9]', '', 'g')));

-- 3) ListCandidaturasPorNomeUF sempre filtra por UF (perfil de parlamentar),
--    mas nao havia indice em candidaturas_tse.uf: seq scan sobre a tabela
--    inteira a cada visualizacao. Indice btree pequeno resolve o corte grosso;
--    similarity/unaccent continuam na parcela reduzida.
CREATE INDEX IF NOT EXISTS idx_candidaturas_uf ON candidaturas_tse (uf);

-- Nota operacional: apos esta migration, rodar REINDEX INDEX CONCURRENTLY
-- despesas_parlamentares_casa_ano_documento_hash_key e
-- VACUUM ANALYZE despesas_parlamentares para o espaco liberado pelo UPDATE
-- voltar a ser reutilizavel / o indice encolher fisicamente.
-- +goose Down
DROP INDEX IF EXISTS idx_candidaturas_uf;
DROP INDEX IF EXISTS idx_despesas_parl_doc_digitos;
CREATE INDEX idx_despesas_parl_doc ON despesas_parlamentares (fornecedor_doc);
-- O encurtamento de documento_hash e irreversivel por desenho (a unicidade
-- de (casa, ano, sha256) e equivalente); o Down nao restaura o prefixo.
