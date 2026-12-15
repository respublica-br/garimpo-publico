# Fonte — `camara`

- **Módulo Go:** `github.com/respublica-br/camara`
- **Pegadinhas vindas do Percurso Público:**
  - `ideDocumento` não identifica linha única na CEAP (gerar ID por hash do registro + ocorrência).
  - Linha sem `ideCadastro` (lideranças) deve ser separada e contabilizada na cobertura.
  - Partido anual da CEAP pode ser o último do ano — não serve como filiação histórica.
  - Documentos são corrigidos retroativamente — reingerir o ano corrente.
  - Presença em evento não é presença em sessão.
  - Verificar campo `cpf` (completo/mascarado) na ingestão.

### Câmara dos Deputados — Dados Abertos
- URL: https://dadosabertos.camara.leg.br/ (verificada por busca; fetch direto falhou na pesquisa). API base `https://dadosabertos.camara.leg.br/api/v2`, Swagger em `https://dadosabertos.camara.leg.br/swagger/api.html`.
- O que tem: deputados (atuais e por legislatura, histórico, ocupações, profissões, discursos), despesas CEAP por deputado, proposições (autores, tramitações, temas), votações com voto nominal e orientação de bancada, frentes parlamentares, órgãos/comissões, eventos, partidos/blocos, legislaturas. Arquivos em massa dos mesmos conjuntos; CEAP anual em `https://www.camara.leg.br/cotas/Ano-{ano}.json.zip` (padrão verificado por busca, arquivo não aberto).
- Acesso: API REST JSON (envelope `{dados, links}`, paginação `pagina`/`itens`) + arquivos JSON/CSV/XML. Sem chave. Frequência e licença não declaradas (terceiros relatam atualização diária).
- Cruzamento: `id` do deputado é a chave interna estável. CEAP traz `cnpjCpfFornecedor` e `nomeFornecedor`, com filtro por fornecedor no endpoint — cruzamento direto deputado → empresa. Detalhe do deputado traz nome civil, data de nascimento, município/UF de nascimento (texto, sem código IBGE confirmado) e campo `cpf` (se completo ou mascarado, não confirmado — verificar na ingestão). Município é elo fraco aqui: só UF do mandato e naturalidade em texto.
- Prática: para CEAP histórica, baixar o arquivo anual em vez de varrer deputado a deputado. Distinguir valor do documento, glosa e líquido; documentos são corrigidos depois de publicados, reingerir o ano corrente. Presença em evento não é presença em sessão.
