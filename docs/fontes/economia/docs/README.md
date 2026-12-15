# Fonte — `economia`

- **Módulo Go:** `github.com/respublica-br/economia`
- **Subpacotes:** `ipeadata`, `ncm`, `ddd`, `rdap`, `feriados`.
- **Critério de agrupamento:** a divisão de pacotes segue a **função do dado**, não a natureza do órgão — por isso `ddd` (Anatel) fica em `economia`, não em `reguladoras`.
- **Armadilhas:** Siscomex só publica a tabela NCM vigente (sem histórico em lote — versionar a cada coleta); Ipeadata é compilador (ingerir só o que IBGE/BCB não cobrem); GTIN→NCM aberto não existe (Cosmos é proprietário).
