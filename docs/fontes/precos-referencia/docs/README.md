# Fonte — `precos-referencia`

- **Módulo Go:** `github.com/respublica-br/precos-referencia`
- **Critério de agrupamento:** a divisão de pacotes segue a **função do dado**, não a natureza do órgão — por isso `anp` fica em `precos-referencia`, não em `reguladoras`.

## Subpacotes

- **`bps-cmed`**:
  - BPS (Banco de Preços em Saúde): slug CKAN não confirmado após várias tentativas — rota confirmada para v1 são as bases anuais compiladas no `gov.br/saude`.
  - CMED/Anvisa: download CSV/PDF (Anvisa declara não haver API), licença CC-BY. Traz PF, PMC e **PMVG** (teto legal de venda ao governo).
- **`anp`**:
  - Série Histórica semanal (CSV, 459 localidades; sem API REST oficial confirmada). É referência **comparativa**, não teto legal. Município pequeno fora das 459 exige fallback município → UF → região registrado.
  - API de revendedores: `https://revendedoresapi.anp.gov.br/swagger/index.html` (consulta por CNPJ).
- **`sinapi-sicro`**:
  - SINAPI (Caixa+IBGE, Decreto 7.983/2013; relatórios mensais XLSX/PDF por UF) e SICRO/BDI (DNIT, tabela datada por porte/regime/SELIC). Referência de desenho: `VC202504/sinapi-mcp` (MIT).
- **Futuros (quando demandados):**
  - `fipe` via Parallelum (500 req/dia sem token, 1.000 com token; cache mensal; preço vem como string formatada).
  - CONAB/CEASA (download XLS/CSV a confirmar).
  - CEPEA/ESALQ: apenas com flag explícita por ser **CC BY-NC 4.0**.
