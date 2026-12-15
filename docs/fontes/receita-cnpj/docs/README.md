# Fonte — `receita-cnpj`

- **Módulo Go:** `github.com/respublica-br/receita-cnpj`
- **Chave:** CNPJ completo (14 dígitos) no estabelecimento; raiz (8 dígitos) ligando empresas, filiais e sócios (inclusive sócio PJ que pode vir só com raiz de 8).
- **Volume:** ~7,8 GB/mês compactado, dezenas de GB abertos, 60+ milhões de registros. Streaming obrigatório.
- **Armadilhas:** CSV sem cabeçalho, Latin-1, `;`; inclui baixadas/inaptas; código de município é próprio da RFB (exige de-para para IBGE); Simples/MEI já vem em lote aqui (foto mensal, defasa até a data do certame); sem faturamento/imposto (sigilo fiscal).
- **Referência Go existente:** `leandronunes07/cnpj-rfb` (MIT, ativo em 2026) — estudo de ETL.

### Receita Federal — CNPJ dados abertos
- Conjunto: https://dados.gov.br/dados/conjuntos-dados/cadastro-nacional-da-pessoa-juridica---cnpj; repositório https://arquivos.receitafederal.gov.br/ (Dados > Cadastros > CNPJ).
- O que tem: Empresas (razão social, natureza jurídica, capital, porte), Estabelecimentos (fantasia, situação, CNAE principal/secundários, endereço, matriz/filial), Sócios/QSA (nome, qualificação, entrada, faixa etária), Simples/MEI e domínios (CNAE, municípios, naturezas, qualificações).
- Acesso: ZIP de CSV separados por `;`, sem cabeçalho, Latin-1; tabelas grandes em 10 partes. Mensal, sem chave. Licença não declarada.
- Cruzamento: CNPJ completo de 14 dígitos no estabelecimento, raiz de 8 ligando empresa/sócios/filiais, CPF do sócio mascarado (`***123456**`, 6 dígitos do meio). Código de município é próprio da RFB/SIAFI, não IBGE — exige de-para.
- Prática: volume alto (relatos de ~7,8 GB/mês compactado, dezenas de GB abertos, 60+ milhões de registros). Inclui baixadas/inaptas. Sócio pessoa jurídica pode vir só com a raiz de 8 dígitos (relato de 2026) — tratar raiz como chave. Sem faturamento/imposto (sigilo fiscal).

### Minha Receita e BrasilAPI
- Minha Receita: `GET https://minhareceita.org/{cnpj}`, docs https://docs.minhareceita.org — consulta pontual no esquema da RFB, open-source e auto-hospedável, sem chave, acompanha a base mensal. BrasilAPI: https://brasilapi.com.br/docs, `GET https://brasilapi.com.br/api/cnpj/v1/{cnpj}` (proxy da Minha Receita) + CEP, bancos, feriados, DDD. Convenientes para enriquecimento pontual e protótipo; sem SLA. Para a plataforma, base RFB local ou Minha Receita auto-hospedada, BrasilAPI só como fallback.
