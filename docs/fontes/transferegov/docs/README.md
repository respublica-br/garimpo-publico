# Fonte — `transferegov`

- **Módulo Go:** `github.com/respublica-br/transferegov`
- **Armadilhas:** paginação relatada de 200 linhas (1.000 em fundo a fundo/TED); parâmetro desconhecido é ignorado e retorna a tabela inteira com HTTP `200`; evitar host antigo PostgREST.

### Transferegov
- URL: https://api-publica.transferegov.gestao.gov.br/ (verificada). Cinco módulos de API: Transferências Especiais (emendas Pix), Gestão de Parcerias, Transferências Discricionárias e Legais (convênios, contratos de repasse), Fundo a Fundo, TED. Sem chave. Host antigo PostgREST com aposentadoria anunciada para 2026-08-31 — evitar em projeto novo.
- Cruzamento: CNPJ do proponente/convenente, código IBGE, órgão concedente, número do instrumento/proposta, parlamentar autor nas especiais.
- Prática: paginação relatada de 200 linhas (1000 em fundo a fundo/TED). Parâmetro desconhecido é ignorado e retorna a tabela inteira com 200 — validar filtros localmente.
