# Fonte — `saude`

- **Módulo Go:** `github.com/respublica-br/saude`
- **Subpacotes:** `datasus`, `ans`. A divisão de pacotes segue a **função do dado**, não a natureza do órgão: `ans` fica em `saude` (não em `reguladoras`).
- **ANS (Agência Nacional de Saúde Suplementar):** operadoras de planos de saúde (conjunto verificado no dados.gov.br, CC BY, atualização diária), beneficiários, NIP, demonstrações contábeis, ressarcimento ao SUS. Chaves: CNPJ da operadora, registro ANS. Lista de autuadas sem registro, com CNPJ.
- **Armadilhas:** DATASUS usa código IBGE de **6 dígitos**; microdados clássicos estão em DBC/DBF via FTP; licença do portal OpenDataSUS declara CC BY-ND 3.0 para conteúdo do site — conferir por conjunto.

### DATASUS / OpenDataSUS
- Portal: https://dadosabertos.saude.gov.br/dataset (152 conjuntos na página verificada); CNES estabelecimentos: https://dadosabertos.saude.gov.br/dataset/cnes_estabelecimentos_cadastrados. CNES (estabelecimentos, profissionais/equipes, leitos, equipamentos), SIA (produção ambulatorial), SINAN, vacinação, SRAG; SIH e SIM são microdados clássicos DATASUS. CKAN CSV/JSON/Parquet em parte; microdados clássicos em DBC/DBF por UF/ano/mês via FTP/TabWin.
- Cruzamento: código CNES do estabelecimento, IBGE frequentemente em 6 dígitos, CNPJ da mantenedora quando presente no CNES, procedimento SIGTAP, CID. Microdados anonimizados: cruzar por estabelecimento/município/procedimento/período, não por paciente. Alternativas verificadas: PySUS (Python) e microdatasus (R) para baixar/processar DBC. Licença do portal CC BY-ND 3.0 para conteúdo do site; conferir por conjunto.
