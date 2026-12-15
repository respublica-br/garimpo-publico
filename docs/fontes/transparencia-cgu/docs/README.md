# Fonte — `transparencia-cgu`

- **Módulo Go:** `github.com/respublica-br/transparencia-cgu`
- **Acesso:** downloads CSV/ZIP sem chave + API REST com chave gratuita (`chave-api-dados`).
- **Armadilhas:** relatos de WAF bloqueando User-Agent genérico mesmo com chave válida; limite de 400 req/min citado por terceiros (não confirmado oficialmente); CPF mascarado em vários cadastros; guardar sempre snapshots datados de CEIS/CNEP/CEPIM/CEAF.

### Portal da Transparência (CGU)
- URLs: https://portaldatransparencia.gov.br/download-de-dados/ceis (verificada); API base `api.portaldatransparencia.gov.br`, cadastro de chave em https://api.portaldatransparencia.gov.br/api-de-dados/cadastrar-email.
- O que tem: despesas/documentos SIAFI (empenho, liquidação, pagamento, favorecido), contratos, convênios/transferências, licitações, servidores, viagens, cartões CPGF, benefícios sociais, emendas parlamentares, sanções CEIS/CNEP/CEPIM/CEAF e acordos de leniência.
- Acesso: API REST JSON com chave gratuita (header `chave-api-dados`) + download CSV/ZIP por tema sem chave. Frequência varia por conjunto. Licença não declarada.
- Cruzamento: fonte federal mais transversal. CNPJ completo do favorecido/sancionado, CPF mascarado de pessoa física, código SIAFI de órgão, UG, código IBGE em transferências/benefícios, número do documento SIAFI, código da emenda.
- Prática: relatos de WAF bloqueando User-Agent genérico mesmo com chave válida; limite de 400 req/min citado por terceiros, não confirmado oficialmente. Guardar snapshots datados das sanções: quem sai da lista some da foto atual.

### CGU — sanções (CEIS, CNEP, CEPIM, CEAF, leniência)
- Downloads verificados: https://portaldatransparencia.gov.br/download-de-dados/ceis, /cnep, /cepim. Publicados no Portal da Transparência, sem portal CGU separado para a carga principal. Download sem chave; API com chave.
- Cruzamento: CNPJ completo de pessoa jurídica; CPF mascarado em vários cadastros (CEAF). Excelente para empresa × contratos/licitações. CEIS/CNEP incluem sanções de diferentes esferas quando registradas pelo órgão sancionador — cobertura depende do registro. Guardar snapshots datados.
