# Fonte — `pncp`

- **Módulo Go:** `github.com/respublica-br/pncp`
- **Acesso:** API pública sem chave (`pncp.gov.br/api/consulta/v1/...`, `api/pncp/v1/...`, `api/search/`).
- **Chave:** `numeroControlePNCP`, CNPJ do órgão e CNPJ/CPF do fornecedor.
- **Licença do dado:** não declarada.

## Fronteira com `comprasgov`

Este pacote (`pncp`) é o **único dono dos endpoints do PNCP**, incluindo contratações e atas que o Compras.gov.br também espelha no módulo "Contratações PNCP". O pacote `comprasgov` não coleta esse módulo, evitando dupla coleta.

## Armadilhas reais já documentadas

1. **Paginação silenciosa:** o endpoint de itens devolve apenas **10 itens por padrão**; itens em posições altas somem sem aviso. Sempre paginar explicitamente (`tamanhoPagina=500` quando suportado) e validar contagem contra o total esperado.
2. **403 / 404 intermitente em itens:** `/itens` pode retornar `403` via curl ou `404` com a contratação-pai em `200`. Retentar e marcar como parcial, nunca `"sem itens"`.
3. **204 (vazio):** modalidades sem registro ou atas/resultados não publicados retornam HTTP `204`.
4. **Timeout não é vazio:** janelas de data menores evitam timeout.
5. **HTML com status 200 / 429:** validar content-type e JSON antes de aceitar sucesso.
6. **Publicação duplicada:** a mesma compra aparece duas vezes (ex.: com prefixo `[Portal de Compras Públicas]` e sem). Deduplicação é responsabilidade do `garimpo-publico`.
7. **Hit de busca textual não é prova:** a busca casa por proximidade/outros termos; sempre baixar e conferir o documento.
8. **Situação no PNCP ≠ estado atual do processo:** homologação no portal de origem pode demorar ou nunca refletir no PNCP.
9. **SRP ≠ compra:** `valorUnitarioEstimado` é estimativa; em registro de preços pode nunca haver compra/ata/contrato.
10. **Qualidade na entrada:** descrições e unidades sem padronização (estudo Transparência Brasil, dez/2024).
11. **Janela curta perde eventos:** coletas de apenas um mês omitem processos e resultados de outros períodos — coleta útil exige janela longa e reprocessamento recente.
12. **Painel de Preços congelado:** o antigo Painel de Preços está congelado desde jul/2025; preços vivos vêm do módulo Pesquisa de Preço da API de Dados Abertos (no pacote `comprasgov`).

## Referências

- Referência de comportamento: `AnxietyLab/pncp-cli` (licença não verificada — não copiar código).
