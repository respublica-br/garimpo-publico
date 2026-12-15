# Fonte — `tse`

- **Módulo Go:** `github.com/respublica-br/tse`
- **Licença do dado:** CC BY segundo filtros do portal.
- **Armadilhas:** nomes de arquivo/pacote e colunas variam por ano; arquivos grandes (500 MB–1,3 GB); CPF pode vir como `-4` (não divulgável) em eleições recentes; lista nominal de filiados não confirmada como arquivo aberto (só perfil agregado).

### TSE — Portal de Dados Abertos
- URL: https://dadosabertos.tse.jus.br/ (aberta na pesquisa). Exemplos: https://dadosabertos.tse.jus.br/dataset/candidatos-2026 e https://dadosabertos.tse.jus.br/dataset/prestacao-de-contas-eleitorais-2026.
- O que tem, por ano de eleição: candidatos (registro, bens, coligações/federações, vagas, cassações, redes sociais, propostas, certidões, histórico), prestação de contas de candidatos e órgãos partidários (receitas, doadores originários, despesas, CNPJ de campanha, extratos), contas partidárias anuais, resultados (votação por município/zona/seção, boletim de urna, comparecimento), eleitorado (perfil, local de votação, seção), partidos (delegados, órgãos, perfil de filiação), pesquisas, mesários, e conjunto de códigos oficiais de municípios TSE × IBGE.
- Acesso: download CSV/ZIP (um ZIP por ano, CSV por UF + consolidados), Latin-1, separador `;`. Sem chave. Frequência varia por conjunto e é declarada na página (candidatos 2026: 4x ao dia). Licença CC BY segundo filtros do portal.
- Cruzamento: `SQ_CANDIDATO` + eleição + turno liga candidatos, bens, votação e contas dentro do pleito. Prestação de contas traz `NR_CPF_CNPJ_DOADOR`, `NR_CPF_CNPJ_DOADOR_ORIGINARIO`, `NR_CPF_CNPJ_FORNECEDOR` e CNPJ de campanha — candidatura → empresa direto, e daí para contratos e CEAP/CEAPS pelo mesmo CNPJ. CPF/título do candidato existem no leiaute mas relatos indicam CPF como `-4` (não divulgável) nos arquivos recentes: match candidato → parlamentar é probabilístico (nome + nascimento + UF + cargo). A ponte município é o conjunto de códigos TSE × IBGE.
- Prática: arquivos grandes, ingerir com banco. Atenção a sentinelas (`#NULO`, `#NE`, `-1`, `-3`, `-4`) e mudanças entre anos. Lista nominal de filiados não confirmada como arquivo aberto (perfil é agregado; nominal é consulta no FILIA).

### DivulgaCandContas
- URL: http://divulgacandcontas.tse.jus.br/ (aberta). API REST JSON subjacente, base relatada `https://divulgacandcontas.tse.jus.br/divulga/rest/v1`, sem documentação oficial confirmada. Candidaturas atualizadas a cada 60 minutos (declarado). Bom para status de registro quase em tempo real durante o pleito; bulk é no portal de dados abertos. CPF mascarado, não serve de chave de pessoa.
