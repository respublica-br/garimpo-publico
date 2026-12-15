# Fonte — `trabalho`

- **Módulo Go:** `github.com/respublica-br/trabalho`
- **Subpacotes:**
  - `rais-caged`: microdados não identificados via FTP do PDET (frágil, requer resume/retry e layout versionado). Sem CNPJ/CPF. eSocial/FGTS/seguro-desemprego sem bulk aberto.
  - `inss`: CKAN com benefícios concedidos/mantidos/emitidos/indeferidos e CAT (município, espécie, CID-10). Sem CPF/nome.
  - `lista-suja`: dois arquivos PDF oficiais do MTE como snapshot semestral datado:
    - Cadastro de Empregadores: `https://www.gov.br/trabalho-e-emprego/pt-br/assuntos/inspecao-do-trabalho/areas-de-atuacao/documentos-pdf/cadastro_de_empregadores.pdf`
    - CEAC (Ajustamento de Conduta, Portaria 18/2024 art. 6º): `https://www.gov.br/trabalho-e-emprego/pt-br/assuntos/inspecao-do-trabalho/cadastro-de-empregadores-em-ajustamento-de-conduta-ceac-1/`
    - Campos incluem CNPJ/CPF. Não é sanção formal (STF 2020: transparência ativa sob LAI). Ausência no principal não exclui quem está no CEAC.
