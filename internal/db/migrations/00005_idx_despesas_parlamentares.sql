-- +goose Up
-- Perfil do parlamentar (GET /ui/pessoas/{casa}/{id} e /api/v1/pessoas/{casa}/{id})
-- faz 5 consultas sobre despesas_parlamentares filtrando por (casa, id_casa):
-- sem este indice, cada uma varre a tabela inteira (seq scan sobre milhoes
-- de linhas). A ordenacao (ano DESC, mes DESC, id DESC) atende o extrato
-- recente sem sort adicional.
CREATE INDEX IF NOT EXISTS idx_despesas_parl_casa_id_ano
    ON despesas_parlamentares (casa, id_casa, ano DESC, mes DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_despesas_parl_casa_id_ano;
