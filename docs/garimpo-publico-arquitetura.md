# Garimpo Público — arquitetura e separação do Ker.IA

Data: 2026-12-11. Decisões registradas neste documento: nome Garimpo Público; plataforma local de mineração de dados públicos, sempre nacional; software de dados separado, Ker.IA só consome; linguagem Go; framework/componente pronto e maduro sempre que existir; Docker pensado desde o desenho; só backend/banco, sem interface própria (visualizador simples é peça separada; nenhum uso de negócio dentro do Garimpo — uso é das frentes que consomem). Organização no GitHub: respublica-br (criada em 2026-12-12).

Fontes deste documento: catálogo `geral/docs/fontes-dados-publicos-2026-12-11.md` (~55 fontes), ideia [`ker-ia/docs/ker-ia-v2-ideia.md`](https://github.com/respublica-br/ker-ia/blob/master/docs/ker-ia-v2-ideia.md) (rodada 6), validação inicial de mineração (documentada em [`anomalias/docs/`](https://github.com/respublica-br/anomalias/tree/master/docs/)) e o repo do Percurso Público (ArthurWillers/PercursoPublico, lido em 2026-12-11) como referência prática de ingestão Câmara/Senado/TSE.

## 1. O que é

O Garimpo Público é a camada de dados: ingere fontes oficiais do Brasil inteiro, guarda o bruto intocado, limpa, deduplica entidades, cruza tudo num banco próprio e expõe consulta (API REST e MCP) para as frentes. Ele não é tela de licitação nem site público; é o software que sabe baixar, guardar, resolver entidade e responder pergunta sobre dado público com proveniência.

Frentes que consomem:

- **Ker.IA** — fluxo de licitação do lado de quem compra: planejamento, documentos, validação, assinatura. Consome preço, classificação, sanção e lei do Garimpo; não guarda dado próprio de mineração. Detecção de anomalia, alerta e treino são usos — ficam nas frentes (Ker.IA ou outra), não no Garimpo.
- **Percurso Público** — frente web de parlamentares, gastos e candidaturas. Hoje é pipeline Python + JSON estático; na arquitetura nova, consome o Garimpo e publica recorte estático ou API de leitura.
- **Agentes e uso pessoal** — MCP de consulta para perguntar em linguagem natural sobre o acervo local, com catálogo de ferramentas enxuto.

Princípios que não mudam: dado oficial primeiro; regra determinística antes de modelo; Ollama (modelo local) só na exceção ambígua; todo número e todo match carregam fonte, data de coleta e evidência; match probabilístico nunca é apresentado como identidade certa; bruto imutável e canônico reconstruível.

## 2. Separação Garimpo Público × Ker.IA

A ideia do Ker.IA v2 nasceu com cinco camadas num sistema só (dados, classificação, documentos, fluxo, interface). Com o Garimpo, as camadas 1 e 2 e a parte de mineração/detecção/treino saem do Ker.IA. O Ker.IA fica com documentos, fluxo e interface de licitação.

| Responsabilidade | Garimpo Público | Ker.IA |
|---|---|---|
| Ingestão de fontes (PNCP, Compras.gov, Câmara, Senado, TSE, Receita CNPJ, IBGE, Transparência, TCEs etc.) | Sim: conectores, agendamento, retry, cache auditável, snapshots | Não |
| Bruto imutável, checksums, manifesto de coleta | Sim | Não |
| Limpeza, normalização, saneamento de rótulo | Sim | Não |
| Deduplicação e entity resolution (pessoa, empresa, órgão, município) | Sim: regra, score, fila de revisão, Ollama no ambíguo | Não; só consome entidade resolvida |
| Cruzamento entre fontes (grafo empresa × órgão × contrato × sanção × parlamentar) | Sim | Não |
| Busca (full-text, por CNPJ, por município, por objeto) | Sim | Tela de busca do item consome a busca do Garimpo |
| Detecção de anomalia (regras R1–R14 do miner e futuras) | Não: o Garimpo só junta, limpa, cruza e expõe o dado | Uso: motor de regras, alerta e veredito ficam na frente que consome (Ker.IA ou outra) |
| Dados de treino (classificação, preço, anomalia, vereditos) | Expõe o acervo limpo e cruzado para exportação | Uso: montar dataset, treinar e rotular é da frente consumidora |
| Classificação CATMAT/CATSER (cascata léxico → modelo pequeno) | Sim: serviço de classificação sobre o catálogo e o histórico | Chama o serviço e mostra top-3 com confiança para o humano escolher |
| Pesquisa de preços | Dado e séries de preço, medianas, fontes (Pesquisa de Preços, atas, contratos similares, BPS/CMED, ANP, SINAPI/SICRO) | Motor da IN 65 como fluxo: cesta, descartes fundamentados, CV média/mediana, documento do art. 3º |
| Leis e precedentes (acervo, busca, trecho ancorado) | Sim: acervo local indexado, recuperação com proveniência | Cita o trecho no documento; bloqueia citação sem registro na base |
| Templates oficiais com variáveis (AGU/SIASG), DFD/ETP/TR/edital | Não (só guarda dado que preenche campo) | Sim: template versionado, variáveis, IA só redige trecho |
| Fluxo Lei 14.133 (checklist condicional, prazos, PCA, ME/EPP, PNAE, pós-assinatura, trilha) | Não; fornece calendário/dado quando for dado público | Sim |
| Validador pré-publicação (consistência do edital, habilitação, citação) | Fornece sanção, preço de referência e acervo legal (sinal de anomalia é calculado na frente) | Sim: a checagem e o bloqueio são do fluxo |
| Assinatura PAdES/ICP-Brasil | Não | Sim |
| API/MCP de consulta ao acervo | Sim | Consome; pode expor MCP próprio do fluxo depois |
| Interface | Nenhuma própria: visualizador simples é peça separada (consome API/MCP); revisão manual de matches e saúde das coletas são tela dessa peça, não do Garimpo | Interface de licitação para o servidor do município |

Regra de fronteira: se a pergunta é "o que o dado público diz?", é Garimpo. Se a pergunta é "o que este processo de compra deve fazer agora?", é Ker.IA. Preço é o caso misto clássico: a série e a mediana são do Garimpo; a cesta fundamentada da IN 65 é documento do Ker.IA.

### Onde fica cada peça da Licitei

| Peça | Fica onde | Justificativa |
|---|---|---|
| `Licitei/dados-publicos-mcp` (MIT, TypeScript/Bun, DuckDB local) | Referência e atalho de validação do Garimpo; não é dependência do núcleo | Ele já prova o desenho local-first e indexa PNCP, TCE-RS, CATMAT/CATSER, leis e sanções. Mas o Garimpo é Go, nacional e com banco próprio (Postgres): o núcleo não pode depender de um sidecar TypeScript com DuckDB como fonte de verdade. Uso certo: rodar na máquina para validar fonte/query e como mapa de endpoints e pegadinhas; reimplementar os conectores em Go no Garimpo. Se um dia faltar uma fonte que ele tem pronta, plugar como conector externo temporário, com o bruto entrando pela mesma porta dos outros |
| `Licitei/leis` (MIT) e `Licitei/precedentes` | Acervo do Garimpo | Lei e precedente são dado público de referência, não fluxo de licitação. O Garimpo ingere/indexa e serve trecho ancorado com proveniência; o Ker.IA cita. Os 706 registros de erro no texto oficial (697 únicos) viram sinal de qualidade do acervo |
| `Licitei/signature-kit` (MIT, PAdES/ICP-Brasil) | Ker.IA | Assinar documento é ato do processo de compra, com certificado e responsabilidade do servidor. Nada disso é mineração. Alternativa pyHanko continua válida no lado do Ker.IA |
| `Licitei/catmat-catser-benchmark` (CC BY 4.0) | Garimpo (protocolo de avaliação do classificador) | Benchmark mede o serviço de classificação, que mora no Garimpo. O Ker.IA só mostra o resultado |
| `Licitei/catmat-classification` e `catser-classification` (sem licença declarada) | Garimpo, como matéria-prima de treino com ressalva | Dataset de treino é ativo de dados. Sem licença declarada: não redistribuir nem incorporar sem autorização da Licitei; usar para estudo/treino local e gerar o dataset próprio a partir do PNCP minerado, que é o caminho sustentável |
| `Licinexus/licinexus-mcp`, `cYoren/licitacoes-mcp`, `mcp-dadosbr` e afins | Referência de endpoint para o Garimpo; nenhum é dependência | MCP de terceiro é camada de acesso, não fonte primária. O ganho é o mapa de endpoints; a ingestão vai direto à API oficial. `mcp-dadosbr` é AGPL-3.0: não incorporar em serviço de rede |
| `SHJordan/api-pncp-php` (Unlicense, arquivado), `gabrielgz0/pypncp` | Fora do desenho novo | Eram clientes para o Ker.IA PHP falar com o PNCP. Com o Garimpo em Go ingerindo PNCP, cliente PHP/Python de PNCP perde a função; pypncp segue útil só como referência de pipeline de preços homologados |
| `LeviLucena/checkdocs` (licença não confirmada) | Padrão de desenho do validador do Ker.IA, não dependência | Validação de edital é fluxo. Sem arquivo LICENSE, não incorporar código |
| `tcepi/bidCorpus` (Apache-2.0 nos metadados) | Garimpo (dado rotulado) servindo ao validador do Ker.IA | Edital rotulado é dataset; quem treina/avalia detector e validador consome do acervo |

### O que na ideia atual do Ker.IA precisa ser reescrito

Trechos afetados em [`ker-ia/docs/ker-ia-v2-ideia.md`](https://github.com/respublica-br/ker-ia/blob/master/docs/ker-ia-v2-ideia.md):

1. **Cabeçalho e princípio central** — a visão "um só sistema: mineração + anomalia + treino + geração" vira "Ker.IA consome o Garimpo Público". O princípio dado-primeiro continua, muda o dono do dado.
2. **Arquitetura — 5 camadas** — camadas 1 (dados) e 2 (classificação) saem e viram referência ao Garimpo; o desenho do Ker.IA passa a ser documentos + fluxo + interface sobre API/MCP do Garimpo.
3. **Camada 1 inteira** (dados-publicos-mcp como peça principal, api-pncp-php, licinexus, licitacoes-mcp, API Compras.gov, triagem de fornecedor, Querido Diário/TCE-RS, BPS/CMED, PCA/atas como fonte) — migra para o Garimpo; no Ker.IA fica só o contrato de consumo (o que ele pede e o que recebe com proveniência). As ressalvas de fonte (Painel de Preços congelado, slug do BPS, ANP comparativo, SINAPI/SICRO) continuam válidas, agora como requisito do Garimpo.
4. **Camada 2 (classificação)** — cascata, benchmark, datasets e saneamento de rótulo migram; no Ker.IA fica a experiência de escolher entre top-3.
5. **Camada 3, itens 1–2** (busca do item e pesquisa de preço) — a busca/classificação e as séries são do Garimpo; o motor IN 65 e o documento do art. 3º ficam. Item 3 (modelos AGU/SIASG, ETP, redação local) e itens 4–6 (declarações, validação, assinatura) ficam no Ker.IA, trocando "acervo de leis" por consulta ao Garimpo.
6. **Camada 4, detector** (Alice/Rosie/VigIA, regras, treino do detector, backup/healthcheck do ativo local) — motor, regras sobre o acervo, alerta e log de vereditos são uso da frente consumidora (Ker.IA ou outra), **não** migram para dentro do Garimpo: ele só junta, limpa, cruza e expõe (corrige redação anterior deste item, que contradizia a tabela da seção 2). Checklist, prazos, ME/EPP, PNAE, pós-assinatura e trilha do processo ficam no Ker.IA. Backup/healthcheck existe nos dois: o Garimpo protege o acervo, o Ker.IA protege documentos, trilha e vereditos.
7. **Camada 5 (interface/stack)** — o híbrido PHP + sidecar Bun + worker Python perde o sentido como desenho padrão: dados e classificação já não moram no Ker.IA. A stack do Ker.IA vira decisão própria dele (pode seguir PHP, que o time conhece, consumindo API), sem sidecar de dados.
8. **Fases** — fase 0 (fundação de dados) e fase 1 (classificação) viram fases do Garimpo (seção 6 deste documento); as fases do Ker.IA começam em documentos com fonte, assumindo preço/classificação vindos do Garimpo. Fase 5 (agente) passa a conversar com o MCP do Garimpo.
9. **Divisão de responsabilidades** — dados e arquitetura pertencem ao Garimpo; o domínio de licitação permanece no Ker.IA.
10. **Licenças e links** — continuam válidos; só muda a prateleira de cada peça, conforme a tabela acima.

Incorporação: feita na rodada unificada 1 (2026-12-11) — cabeçalho/princípio, diagrama, camadas 1–2 como contrato de consumo + requisitos, camada 3 itens 1–2, detector como uso da frente, stack sem sidecar de dados, fases 0–1 como fases do Garimpo, divisão do time e prateleira de licenças. Conteúdo lapidado das rodadas 1–6 preservado; mudou o dono.

## 3. Arquitetura do Garimpo Público

### Camadas

```mermaid
flowchart TD
    F["Fontes oficiais (APIs, arquivos, CKAN, diários)"] -->|"Conectores Go (River), retry, rate limit, ETag"| C1["1. Bruto imutável: arquivo original + manifesto (URL, fetchedAt, sha256, ETag, licença, status HTTP)"]
    C1 -->|"Parsers em streaming, contrato de colunas validado"| C2["2. Tratamento: staging, tipos (centavos inteiros), sentinelas, dedup, quarentena"]
    C2 -->|"Entity resolution: regra -> score -> Ollama no ambíguo -> revisão"| C3["3. Canônico: Postgres com proveniência por linha e vigência"]
    C3 --> C4A["4a. Consulta: API REST (chi) + MCP enxuto"]
    C3 --> C4B["4b. Visualizador (repositório separado, via API)"]
    C3 --> C4C["4c. Exportação: recortes estáticos, datasets, Parquet (DuckDB)"]
```

Detecção de anomalia, alerta, treino e veredito **não** são camada do Garimpo: são uso das frentes sobre a consulta/exportação acima.

Regras das camadas:

- **Bruto nunca é editado.** Correção de fonte é nova coleta; o canônico é reconstruível do bruto. Snapshot datado de cada fonte, porque sanção e cadastro mudam e quem sai da lista some da foto atual.
- **Erro nunca vira vazio.** Timeout, 404 de item com pai em 200, filtro ignorado devolvendo o universo inteiro: tudo isso é falha ou parcial registrado, nunca "sem dados" (lições do miner PNCP e do Percurso Público). Fonte obrigatória que falha interrompe a publicação daquela coleta; a versão válida anterior continua servindo.
- **Contrato por fonte.** Cada conector declara colunas/campos esperados e falha alto se o contrato mudar, em vez de ingerir lixo. Sentinelas (`#NULO`, `#NE`, `-1`, `-3`, `-4` no TSE) são tratados na borda.
- **Watermark por conteúdo, não só por data.** Dado oficial muda retroativamente: chave do registro + hash do conteúdo, com reprocessamento de janelas recentes.
- **Dinheiro em centavos inteiros**, com o texto original preservado quando a fonte publica fração de centavo não conversível (prática do Percurso Público na CEAP histórica). Valor ausente não é zero; arquivo vazio não é gasto zero.
- **Proveniência anexada por código**, nunca escrita por modelo: fonte, URL, coleta, registro de origem e regra/match que ligou cada linha.

### Modelo de entidades núcleo

Entidades canônicas (Postgres, schema próprio; nomes em português de domínio):

- **Pessoa** — identidade resolvida com cautela: nome civil, nomes/aliases, data de nascimento quando pública, CPF só quando a fonte publica validado (nunca inventar nem completar máscara), e os vínculos com registros de origem. Pessoa é o elo fraco: match probabilístico com score, evidência e estado (confirmado por chave, provável, em revisão, rejeitado).
- **Empresa** — CNPJ completo (14) e raiz (8) ligando matriz, filiais e sócios; razão social, fantasia, CNAEs, natureza, porte, situação, endereço, QSA. CNPJ é a chave mestra do grafo.
- **Órgão/Unidade** — órgão e unidade gestora com de-para de códigos (SIAFI, UG, UASG, CNPJ do órgão, SIORG) e vigência, porque órgão muda de ministério e de código. Município/UF do órgão quando houver.
- **Município** — código IBGE de 7 dígitos como espinha dorsal; de-para para RFB (código próprio), TSE (código próprio) e DATASUS (IBGE de 6). UF, região, malha quando entrar a camada territorial.
- **Parlamentar e mandato** — pessoa + casa (Câmara, Senado, assembleia, câmara municipal depois), id da casa (`camara:{id}`, `senado:{codigo}` no padrão do Percurso), legislatura, exercício/afastamento, filiações partidárias com vigência e conflitos explícitos.
- **Candidatura** — pessoa + eleição + cargo + município/UF, `SQ_CANDIDATO` dentro do pleito, resultado, bens, receitas por origem e despesas de campanha separadas do mandato (nunca somar campanha com cota).
- **Despesa** — fato financeiro com competência, valor em centavos, categoria original da fonte (sem converter categoria entre casas/fontes), documento, fornecedor resolvido (empresa ou pessoa) e origem (CEAP, CEAPS, SIAFI, convênio). Glosa, bruto e restituição preservados como campos auxiliares.
- **Contratação e item** — número de controle PNCP, órgão, modalidade, objeto, itens com CATMAT/CATSER, estimado × homologado, SRP ou compra direta registrado junto do achado, atas e adesões com vigência.
- **Contrato/convênio** — instrumento, contratado/convenente por CNPJ, valor, vigência, aditivos, empenhos quando houver.
- **Sanção** — CEIS/CNEP/CEPIM/CEAF, inidôneos TCU, dívida ativa PGFN, autos ambientais: tipo, órgão sancionador, vigência, snapshot datado.
- **Documento/ato textual** — DOU, Querido Diário, acórdão: texto, data, fonte, entidades extraídas (CNPJ por regex primeiro, Ollama classifica ato) e link para o original. Texto é descoberta e evidência, não cadastro estruturado.
- **Revisão de match** — par ambíguo, sinais, score, evidência e veredito humano de identidade (é entity resolution, não alerta de anomalia: alerta/veredito de anomalia é entidade da frente consumidora, fora do Garimpo).
- **Coleta** — manifesto por execução: fonte, URL, horários, hashes, contagens, falhas, cobertura e lacunas explícitas. É o que permite dizer "coletado" sem prometer "completo".

Fatos ligam entidades; entidade sem fato continua existindo (empresa baixada, município sem contrato na fonte). Nada de apagar histórico porque a foto atual mudou.

### Chaves de cruzamento

Do catálogo de fontes, sem mudança: CNPJ completo e raiz de 8 são o elo mais forte; código IBGE de 7 dígitos é o segundo; pessoa física é probabilística (nome normalizado + nascimento + UF + CPF mascarado quando houver + faixa etária); parlamentar tem id estável dentro de cada casa e ponte probabilística com candidatura; órgão exige de-para com vigência; contrato cruza por número de controle PNCP, instrumento Transferegov e documento SIAFI; processo por número CNJ quando outra fonte o cita; território por sobreposição de polígono (CAR × SIGEF × embargos × PRODES/DETER × MapBiomas).

Correção importante vinda do Percurso Público: nem toda pessoa é só probabilística. O `consulta_cand` do TSE e o detalhe oficial da Câmara publicam CPF que o Percurso valida pelos dígitos e usa como única chave de junção pessoa (ID derivado por SHA-256 com namespace, CPF não publicado). O Senado não oferece CPF compatível nos endpoints integrados, então senador não se liga automaticamente à candidatura — é daí que vêm duplicatas tipo "5 Lulas": registros sem chave comum ficam separados de propósito. O Garimpo mantém a regra (nome nunca é chave de junção; CPF ausente/mascarado/inválido/conflitante impede união automática) e adiciona a camada probabilística auditável por cima, com fila de revisão, em vez de fingir que nome parecido é a mesma pessoa.

### Entity resolution

Desenho em cascata, igual ao resto do sistema:

1. **Chave forte** — CNPJ, IBGE, id da casa, SQ_CANDIDATO no pleito, CPF validado quando a fonte publica. União automática, registrada.
2. **Blocking + scoring determinístico** — candidatos por bloco (nome normalizado, UF, nascimento, raiz de CNPJ, endereço/telefone quando público) e score por sinais fixos compostos por código. Acima do limiar alto, une com evidência; abaixo do limiar baixo, separa.
3. **Ollama só no ambíguo** — o modelo local julga o par com os campos lado a lado e devolve decisão estruturada validada por código; formato válido não é acerto, então a decisão do modelo entra como um sinal, não como verdade.
4. **Revisão manual** — fila exposta pela API e trabalhada no visualizador separado (ou CLI/relatório até ele existir) para o que sobrar; veredito humano vira rótulo e ajusta limiar. Homônimo permanece separado até prova em contrário.

**Veto de fonte primária sobre consenso de modelo** (Akita, "Ensinando a questionar notícias | Frank Investigator", https://akitaonrails.com/2026/03/27/ensinando-a-questionar-noticias-frank-investigator/): se uma fonte primária (Receita, IBGE, TSE, casa legislativa) contradiz o merge proposto, a confiança é capada e o par vai para revisão, mesmo com o Ollama confiante — consenso de modelo não supera fonte primária. Réplicas da mesma origem (republicação do mesmo ato, mesmo dado espelhado) contam como uma evidência só: independência vale mais que volume. Sem evidência no input, o campo é "não verificável", nunca inferido. O consenso de LLMs grandes do post não é importado (conflita com Ollama-primeiro); só o princípio, na cascata regra → local → exceção.

Não há biblioteca Go madura de entity resolution para plugar (ver seção 5): blocking e scoring são código próprio, pequeno e testável, com padrão de desenho inspirado em Splink/dedupe sem depender deles.

### Onde o Ollama entra (e onde não entra)

Entra: match ambíguo de pessoa/empresa; classificação CATMAT/CATSER nos casos difíceis depois do léxico; classificar ato em diário oficial e extrair entidade de texto quando regex não basta; resumir/redigir trecho para as frentes, sempre sobre dado recuperado.

Não entra: baixar dado, decidir número, inventar código/preço/lei, unir entidade sem evidência, publicar ou assinar qualquer coisa. Modelo local tem teto explícito de contexto e memória, medição de tok/s e latência na máquina-alvo antes de escolher modelo, e saída estruturada com cascata de parse + validação por código (JSON de modelo local vem inválido em parte dos casos). Agente/LLM sem credencial de produção e sem tools de escrita sobre documento de terceiro: edital, proposta e PDF de fornecedor são entrada hostil.

### Como as frentes consomem

- **API REST** (chi sobre net/http): consulta por entidade (`/empresas/{cnpj}`, `/pessoas/{id}`, `/municipios/{ibge}`, `/parlamentares/{casa}/{id}`), busca, séries de preço por CATMAT/CATSER com fontes, sanções por CNPJ, alertas e cobertura das coletas. Toda resposta carrega proveniência e data da coleta. API local, sem exposição pública por padrão; autenticação simples por token quando uma frente precisar.
- **MCP enxuto**: poucas ferramentas de leitura (buscar entidade, detalhar, preço de referência, sanções, alertas, cobertura), cada resultado com registro de evidência e limitações. Catálogo grande de tools custa token e contexto; o MCP do Garimpo nasce pequeno de propósito.
- **Exportação**: recorte estático versionado para o Percurso Público publicar (JSON com schema e manifesto, como ele já faz), datasets de treino versionados e Parquet para análise. Exportar é função do Garimpo; publicar é da frente.

### Referência prática: o pipeline do Percurso Público

O repo ArthurWillers/PercursoPublico (Nuxt estático + pipeline Python em `pipeline/`) já resolve, em produção, o download de parlamentares e TSE. O que reaproveitar como desenho (não como código, porque o Garimpo é Go):

- **Câmara**: cadastro por API v2 (`dadosabertos.camara.leg.br/api/v2/deputados?itens=100`, paginação por `links.next`, com detecção de ciclo e de duplicado e piso de sanidade de 400 deputados); CEAP pelo arquivo anual `camara.leg.br/cotas/Ano-{ano}.csv.zip` (CSV `;`, utf-8-sig), não varrendo deputado a deputado; histórico e detalhe por deputado para filiação/mandato/CPF. Pegadinhas registradas: `ideDocumento` não identifica linha única (ID por hash do registro + ocorrência), linha sem `ideCadastro` (lideranças) fica fora de perfil/ranking com total excluído publicado na cobertura, partido anual da CEAP pode ser o último do ano e não serve como filiação histórica, fração de centavo em campo auxiliar preservada como texto.
- **Senado**: lista atual e detalhe/filiações/mandatos em `legis.senado.leg.br/dadosabertos` (JSON espelhando XML: item único vira objeto, vários viram array — normalizar sempre); CEAPS pela API administrativa `adm.senado.gov.br/adm-dadosabertos/api/v1/senadores/despesas_ceaps/{ano}`; recursos fora da cota por endpoint individualizado pelo CódigoParlamentar, onde 404 significa indisponível para aquele cadastro, nunca zero. Sem CPF compatível: senador não se une à candidatura automaticamente.
- **TSE**: pacotes do CDN (`cdn.tse.jus.br/estatistica/sead/odsele/consulta_cand/consulta_cand_{ano}.zip` e `prestacao_contas/...`, com nomes de pacote que mudam por ano e lista de candidatos a tentar); CSV Latin-1 com `;`, nomes de coluna que variam entre anos (o coletor aceita aliases), sentinelas tratados; leitura por streaming com HTTP Range do diretório central do ZIP para não baixar 500 MB–1,3 GB para RAM/disco; receitas e despesas de campanha separadas do mandato; cruzamento campanha × cota só por CPF/CNPJ validado. Pacote não publicado no CDN vira indisponibilidade explícita na cobertura, não zero.
- **Cliente HTTP auditável** (`pipeline/http.py`): cache por hash da URL com manifesto (fetchedAt, sha256, ETag/Last-Modified), revalidação condicional, até 6 tentativas com espera crescente em 408/429/5xx e falha de conexão, 404 registrado como fato da fonte, erro nunca substituindo cache nem virando resposta vazia. Política de revisão: ano corrente e anterior revalidados sempre; histórico reutilizado por até 365 dias; `--offline`/`--resume` preservam o horário efetivo e declaram cache no manifesto.
- **Publicação segura**: gera em pasta temporária, valida contratos JSON (`schemas/*.v1.schema.json`) e invariantes, reconcilia agregado com detalhe e só então substitui a versão anterior; se qualquer etapa falha, a versão válida continua no ar. Valores em centavos inteiros, manifesto com fontes/horários/checksums e cobertura com lacunas explícitas.

O que o Garimpo faz diferente: em vez de JSON estático como fonte de verdade, Postgres canônico com bruto imutável em volume; em vez de junção só por CPF validado (correta, mas conservadora), camada probabilística auditável com revisão para o que não tem chave; em vez de pipeline Python por frente, conectores Go agendados e compartilhados por Ker.IA e Percurso; em vez de cache em releases do GitHub, manifesto e snapshots no próprio banco/volume com backup testado. O Percurso continua sendo a prova de quais endpoints funcionam e de quais pegadinhas existem — cada conector novo do Garimpo nasce lendo o coletor correspondente dele, quando houver.

## 4. Stack Go recomendada

Pesquisa de componentes feita em 2026-12-11 abrindo os repos/páginas oficiais. Stars são aproximadas dessa data. Critério adotado: componente pronto e maduro sempre que existir; descartar imaturo/abandonado dizendo por quê.

| Necessidade | Escolha | Licença e maturidade | Por quê / descartados |
|---|---|---|---|
| HTTP/API | **chi** — https://github.com/go-chi/chi | MIT, ~23 mil stars, desde 2015, ativo | Roteador leve, sem dependências, 100% `net/http`: handler continua `http.Handler`, sem lock-in. Stdlib `net/http` com ServeMux novo (Go 1.22+) é plano B válido se a API ficar pequena. Echo (MIT, ~33 mil) é framework completo demais e a v5 é recente; Fiber (MIT, ~40 mil) roda sobre fasthttp e quebra compatibilidade com o ecossistema `net/http` — performance bruta não é o gargalo de API local |
| Postgres | **pgx** — https://github.com/jackc/pgx + **sqlc** — https://github.com/sqlc-dev/sqlc | Ambos MIT; pgx ~15 mil stars, sqlc ~18 mil | pgx é o driver de referência: pool, COPY, jsonb, batch. sqlc gera Go tipado a partir de SQL escrito à mão — o SQL é o ativo num sistema de cruzamento. GORM (MIT, ~40 mil) descartado: reflexão e SQL opaco lutam contra ingestão/dedupe. Ent descartado: pesado e invertido para ETL analítico (não verificado direto nesta rodada) |
| Migrações | **goose** — https://github.com/pressly/goose | MIT, ~12 mil stars, imagem Docker oficial | CLI e biblioteca, SQL up/down num arquivo, embed no binário: o serviço migra na subida, sem passo manual no Docker. golang-migrate (MIT, ~19 mil) perde pelo estado "dirty" manual; Atlas (Apache-2.0) é declarativo e pesado demais para o começo, com recursos comerciais |
| Filas/jobs/agendamento | **River** — https://github.com/riverqueue/river | MPL-2.0, ~6 mil stars, pré-1.0 (fixar versão) | Fila transacional no próprio Postgres: retry, job único, periódico/cron, sem infra extra. Enfileirar na mesma transação do dado elimina inconsistência de ingestão. Asynq (MIT) exige Redis; gocron (MIT) é só agendador em memória, sem durabilidade |
| CLI | **cobra** — https://github.com/spf13/cobra | Apache-2.0, ~45 mil stars | Muitos subcomandos previstos (ingerir, migrar, servir, dedupe, exportar). Stdlib `flag` só se a CLI fosse mínima, e não é |
| Parsing grande | **stdlib em streaming**: `encoding/csv`, `encoding/json` (Decoder), `encoding/xml` (Decoder) | Parte do Go (licença da stdlib não verificada por abertura direta) | Registro a registro, nunca `ReadAll` em arquivo grande; checkpoint por `InputOffset` quando fizer sentido. `jszwec/csvutil` (MIT, ~1 mil) opcional para mapear struct. `goccy/go-json` (MIT) só com profiling provando gargalo. `segmentio/encoding` descartado: o próprio README trata como experimento |
| Parquet (bruto colunar/exportação) | **parquet-go** — https://github.com/parquet-go/parquet-go | Apache-2.0, ~800 stars, pré-v1 (fixar versão) | API Go de baixo consumo para guardar bruto particionado e exportar. `apache/arrow-go` (Apache-2.0) descartado por enquanto: modelo colunar com Retain/Release manual é peso sem requisito de interoperabilidade Arrow |
| Análise local OLAP | **duckdb-go** — https://github.com/duckdb/duckdb-go, isolado | MIT, cliente oficial (o antigo marcboeker/go-duckdb migrou para a org do DuckDB) | Ótimo para Parquet e consulta analítica local, mas exige CGO e toolchain C: fica em binário/serviço de análise separado, nunca no caminho crítico de ingestão/API, que segue Go puro |
| Cliente Ollama | **pacote oficial** `github.com/ollama/ollama/api` — https://pkg.go.dev/github.com/ollama/ollama/api | Licença do repo não verificada por abertura direta (página falhou); documentação oficial do pacote aberta | Espelha a REST API e é o cliente que o próprio CLI usa. Envolver em interface interna pequena (timeout, retry, registro de tempo/custo). Alternativas da comunidade descartadas: nenhuma vantagem verificada |
| Busca | **Postgres FTS + pg_trgm + unaccent** | Extensões oficiais do Postgres | Nome aproximado, objeto e documento com índice junto do dado, transação e backup únicos, busca sem acento em português. Meilisearch (Community MIT, ~60 mil stars, cliente Go oficial MIT) é a evolução se busca instantânea/facetada virar requisito — custa serviço extra e sincronização de índice. Bleve (Apache-2.0, ~11 mil) é plano B embutido. Typesense descartado: servidor GPL-3.0 em memória, sem vantagem clara aqui |
| Entity resolution | **Código próprio** (blocking + scoring + clustering) sobre Postgres; utilitários: `agnivade/levenshtein` (MIT) e extensões `pg_trgm`/`fuzzystrmatch` | Não há biblioteca Go madura pronta equivalente a Splink/dedupe — conclusão honesta da pesquisa | É o coração do produto; importar utilitário pequeno e escrever o desenho. Splink (MIT, Python) como referência de desenho probabilístico Fellegi-Sunter; dedupe (MIT, Python) como referência de rotulagem ativa. Soundex/Metaphone em português são sinal fraco, nunca chave |
| MCP server | **modelcontextprotocol/go-sdk** — https://github.com/modelcontextprotocol/go-sdk | Oficial; Apache-2.0 nas contribuições novas, código existente MIT | Oficialidade e acompanhamento da spec pesam mais que stars em projeto novo. `mark3labs/mcp-go` (MIT, ~9 mil stars) tem mais adoção e fica como referência, não padrão |
| Visualizador separado (peça fora do Garimpo) | **templ + HTMX** — https://github.com/a-h/templ (MIT, ~11 mil) e https://github.com/bigskysoftware/htmx (0BSD, ~50 mil) | Ambos maduros e ativos | Painel de exploração/revisão é lista, detalhe, aprovar/rejeitar, filtro e paginação: HTML server-side tipado + fragmentos HTMX, sem toolchain JS. É binário/repo próprio consumindo a API do Garimpo — não entra no binário `garimpo`. `axadrn/shadcn-templ` (MIT, ~1,8 mil, jovem) só como fonte opcional de componentes para copiar, não dependência cega. SPA separada descartada por enquanto: duplica estado e exige build/CORS mesmo local. A API precisa expor fila de revisão e saúde das coletas para essa peça funcionar sem acesso direto ao banco |
| Geoespacial (depois) | **PostGIS no banco** + `paulmach/orb` (MIT) ou `twpayne/go-geom` (BSD-2), um dos dois | PostGIS GPL-2.0 como extensão; libs Go maduras desde 2014/2016 | Interseção CAR × embargo × PRODES em escala nacional pede índice GiST e predicado no SQL, não geometria em Go. Go entra em parse, conversão e apresentação |
| Observabilidade | **log/slog** (stdlib) + tabela de execuções no Postgres; `/metrics` com prometheus/client_golang (Apache-2.0) opcional | Stdlib + lib madura desde 2013 | Máquina local de um usuário: log JSON estruturado e tabela de jobs respondem quase tudo. OpenTelemetry (Apache-2.0, maduro) descartado por enquanto: SDK + collector para pergunta que slog resolve |
| Ingestão utilidades | `golang.org/x/time/rate` (limiter por fonte), `cenkalti/backoff` (MIT, ~4 mil) ou `hashicorp/go-retryablehttp` (MPL-2.0) — um dos dois —, `caarlos0/env` (MIT) para config, SHA-256 da stdlib para checksum | Pacotes oficiais/maduros | Retry precisa respeitar 429/Retry-After por fonte, que é regra da ingestão, não da lib. Viper (MIT, ~31 mil) descartado: resolve arquivo/KV/watch que o Garimpo não tem. `cavaliergopher/grab` (BSD-3) só para download grande imutável com resume; API JSON e arquivo pequeno vão de net/http + retry + checksum próprio |

| Validação de documentos BR | **paemuri/brdoc** v5 — https://github.com/paemuri/brdoc | MPL-2.0 desde a v5.0.0; ativo, 32 tags | CPF, CNPJ numérico e alfanumérico, CEP/UF, telefone/DDD, placa Mercosul, título, CNH, PIS, RENAVAM, IE por UF, CNJ, chave NF-e, boleto (barras/linha digitável), Pix chave e BR Code. MPL é copyleft por arquivo: usar sem modificar é tranquilo. NCM/IBGE não são validação, são tabela de referência do Garimpo. Alternativas Go menores/paradas descartadas; `klawdyo/validation-br` (JS) só como referência de casos de teste |
| PDF/documento e OCR (cascata) | **pdfcpu** (Go puro, Apache-2.0) p/ validar/manipular e checar texto nativo primeiro; scan vai p/ OCR dedicado em sidecar — candidatos **OCRmyPDF + Tesseract `por`** (MPL-2.0/Apache-2.0) e **RapidOCR** (https://github.com/RapidAI/RapidOCR, modelos PP-OCR em ONNX sem arrastar PaddlePaddle; código e modelos Apache-2.0 segundo a doc oficial de licenças, dicionário/fonte do registry fora dessa declaração); estrutura/tabela é do **Docling** (MIT, Python) sidecar; visão local via Ollama só na exceção (página mal lida, tabela complexa, carimbo) | Licença é o filtro do degrau VLM: Surya hoje é código Apache-2.0 mas pesos sob Open Rail-M modificado com teto de US$ 5M (https://github.com/datalab-to/surya) e MinerU é licença própria baseada em Apache-2.0 com teto e atribuição em serviço online (https://github.com/opendatalab/MinerU/blob/master/LICENSE.md) — opt-in documentado, nunca dependência padrão de pacote público; olmOCR é Apache-2.0 mas exige GPU NVIDIA de 12 GB+ de VRAM e não alega português no README (https://github.com/allenai/olmocr) | OCR é processo lateral chamado pelo app, não biblioteca embutida: o binding Go do Tesseract (`otiai10/gosseract`, MIT) exige cgo + libtesseract/libleptonica do sistema e quebra o binário Go puro; alternativa WASM está morta pelo próprio autor. Worker isolado, versão pinada, arquivo hostil. `gen2brain/go-fitz`/MuPDF e `unioffice/gooxml` AGPL: fora do binário. EasyOCR parado, descartado. **Benchmark próprio antes de escolher o degrau dedicado**: não há benchmark público reproduzível (CER/WER + velocidade com hardware) de OCR em português sobre edital/documento administrativo — o estudo brasileiro achado é exploratório com 9 documentos, sem número comparável (https://recima21.com.br/recima21/pt_BR/article/view/9627); número de fabricante (ex. PP-OCRv5 mobile 1,75 s/imagem em Xeon de servidor, https://www.paddleocr.ai/main/en/version3.x/algorithm/PP-OCRv5/PP-OCRv5.html) não transplanta para a máquina-alvo. Benchmark mede velocidade/página e acerto em número/valor/CNPJ em edital real escaneado: OCR que erra dígito em valor é pior que nenhum, e "não achei" só vale com método registrado por documento |
| Vetor/embeddings | **pgvector** no Postgres + **bge-m3** via Ollama (MIT, 1024 dims, 8192 tokens, multilíngue) | pgvector licença PostgreSQL; bge-m3 MIT | Vetor junto do dado, HNSW/`halfvec`; registrar modelo+versão junto do vetor. sqlite-vec/Tantivy/Quickwit descartados (stack é Postgres). fastembed só se embedding sem Ollama virar requisito |
| Geo opcional | **uber/h3-go** v4 (Apache-2.0, Go puro sem CGO); **Martin** (Rust, Apache-2.0) se tile virar requisito | Ativos | H3 para agregação espacial; Martin só para visualização. Nominatim (GPL, pesado)/Pelias/Photon fora do núcleo: endereço resolve com CEP + CNEFE local em SQL/PostGIS (desenho provado pelo `geocodebr`/Ipea, MIT, R — referência, não dependência). Valhalla/OSRM descartados: roteamento não é problema do Garimpo |
| Infra que não entra | NATS, Temporal, ClickHouse, MinIO, dbt, Great Expectations, Airbyte/Soda, Dagster/Prefect | — | River+Postgres cobre fila; objeto local é filesystem+Parquet; MinIO AGPL e arquivamento a confirmar; Soda/Airbyte ELv2; Great Expectations só como taxonomia de checks de qualidade próprios em SQL/Go. Nenhum conector BR relevante nesses ecossistemas foi verificado |

Resumo da stack: um binário Go (cobra + chi + pgx/sqlc + goose embutido + River) e um Postgres. DuckDB isolado para análise, Meilisearch adiado até a busca provar que precisa, visualizador templ+HTMX depois, como peça separada consumindo a API.

## 5. Docker

Compose local, serviços mínimos, portas só em localhost/rede interna:

| Serviço | Imagem | Papel e cuidado |
|---|---|---|
| `garimpo` | Build próprio (Go puro, binário estático) | API, MCP, workers River e CLI no mesmo binário; migrações goose embutidas rodam na subida |
| `db` | `postgis/postgis:18-3.7` — https://hub.docker.com/r/postgis/postgis | Postgres já com PostGIS desde o início, mesmo com geo entrando depois, para não trocar imagem/volume no futuro. Fixar tag, nunca `latest`; atenção ao volume `/var/lib/postgresql` do Postgres 18+ e à arquitetura declarada amd64. Extensões: postgis, pg_trgm, unaccent, fuzzystrmatch |
| `ollama` | `ollama/ollama` — https://hub.docker.com/r/ollama/ollama | IA local na porta 11434, volume de modelos, GPU quando houver (`--gpus=all` NVIDIA ou tag ROCm). Licença do Ollama e de cada modelo: confirmar antes de qualquer distribuição (não verificada nesta rodada). Nunca expor além de localhost |
| `analise` (depois, opcional) | Build próprio com CGO | Binário DuckDB isolado para Parquet/OLAP, lendo o volume de bruto/exportação |
| `busca` (só se provar necessidade) | `getmeili/meilisearch`, Community Edition | Entra apenas se FTS+pg_trgm não entregar a busca do painel; fixar tag e ficar na edição Community |

Volumes nomeados e separados: `db` (Postgres), `bruto` (arquivos como vieram + manifestos, o maior volume), `modelos` (Ollama) e `exportacao` (recortes e datasets). Bruto e banco têm backup externo versionado com restore testado; volume Docker sozinho não é backup. Config por variável de ambiente (caarlos0/env), segredo fora do compose versionado, healthcheck por serviço e o app esperando o banco de verdade, não com sleep.

O visualizador separado não entra no compose do Garimpo: é serviço próprio (quando existir) que consome a API local; o compose do Garimpo segue só app + Postgres (+ Ollama/busca).

## 6. Fases de construção

Cada fase entrega valor sozinha e mantém cobertura nacional desde o início. A ordem segue o catálogo de fontes.

| Fase | Entrega | Fontes/peças |
|---|---|---|
| **0 — Fundação** | Esqueleto Go + Docker + Postgres, manifesto de coleta, bruto imutável, CLI de ingestão e consulta mínima. Espinha dorsal territorial e empresarial de pé | IBGE localidades/malhas; Receita CNPJ completa com de-para município RFB→IBGE |
| **1 — Dinheiro federal por CNPJ** | Grafo empresa × órgão × contrato × sanção consultável por API; primeira detecção simples (sancionado contratado, concentração) | Portal da Transparência (despesas, contratos, sanções), Transferegov, Compras.gov/PNCP com itens |
| **2 — Parlamentares e eleições** | Percurso Público consumindo o Garimpo; deduplicação de pessoa com fila de revisão; os "5 Lulas" viram caso de teste | Câmara (CEAP anual + API), Senado (CEAPS + cadastros), TSE (consulta_cand, receitas, despesas) reaproveitando o desenho do pipeline do Percurso |
| **3 — Preço e classificação para o Ker.IA** | Série de preço por CATMAT/CATSER com fontes e medianas; classificador em cascata com benchmark; Ker.IA já consome preço e código | Pesquisa de Preços (API Dados Abertos), atas PNCP, BPS/CMED, ANP, SINAPI/SICRO; benchmark e datasets da Licitei com as ressalvas de licença |
| **4 — Perfil municipal nacional** | Município comparável no país inteiro; contexto para anomalia (porte, repasse, escola, saúde) | SICONFI, FNDE, INEP, DATASUS/CNES, SIDRA, Tesouro |
| **5 — Controle, sanção e texto oficial** | Sanção ampliada e descoberta por diário oficial com alerta | TCU, PGFN, reguladoras, CVM, BCB; DOU/INLABS e Querido Diário com extração local |
| **6 — Estados um a um** | Cobertura de contrato municipal/estadual crescendo por retorno, com confiança explícita por estado | Conectores TCE com CKAN/API/massa primeiro (modelo TCE-RS), assembleias via SAPL parametrizável |
| **7 — Território e judiciário** | Cruzamento espacial; processo como esqueleto; API de revisão/saúde pronta p/ o visualizador separado | CAR, SIGEF, IBAMA/ICMBio, PRODES/DETER, MapBiomas, OSM; DataJud/STJ/STF; visualizador templ+HTMX é peça separada (seção 5), não fase do Garimpo |

Métricas por fase, não demonstração: cobertura declarada por fonte, taxa de match confirmado/provável/em revisão, acurácia do classificador em held-out congelado, tempo de ingestão e tamanho do bruto. (Falso positivo do detector é métrica da frente que o roda, não do Garimpo.) Eval satura e poucos pontos são ruído: repetir medição e registrar hardware/serving junto da nota.

## 7. Riscos e limites honestos

- **Contrato/despesa municipal nacional em esquema único não existe.** São 32 tribunais de contas subnacionais sem esquema comum. O Garimpo resolve por federação de conectores com nível de confiança explícito por cobertura, nunca fingindo cobertura total.
- **Pessoa física sem chave forte é limitação estrutural.** CPF mascarado em sócio, servidor, sancionado e candidato; DataJud sem partes; proprietário do CAR sem base pública em massa. Match de pessoa é probabilístico e auditável, com fila de revisão. Quem promete CPF completo em massa geralmente vende dado raspado ou de convênio.
- **Fonte instável e API não documentada quebram.** Host do INCRA reportado fora do ar em nov/2026, ANTT com WAF contra cliente automatizado, Transferegov com host antigo aposentando em 2026-08-31, DivulgaCandContas e dados.gov.br sem API documentada estável. Conector isolado, contrato validado, falha alta e cobertura declarada são o desenho, não remendo.
- **Licença não declarada não é licença aberta.** Várias fontes federais não declaram licença; registrar como não declarada por conjunto na ingestão. Datasets da Licitei sem licença: não redistribuir. OSM é ODbL (atribuição e share-alike em base derivada); MapBiomas CC BY 4.0; DNE/CEP é pago e proprietário, fora do desenho.
- **Volume e disco.** Receita CNPJ são dezenas de GB abertos e atualização mensal; TSE por eleição chega a centenas de MB/GB por pacote; CAR estadual, vários GB. Bruto imutável pede volume dimensionado, retenção de snapshots pensada e backup externo versionado com restore testado — o acervo e os vereditos são o patrimônio, o modelo é alugado.
- **Preço pago não é preço correto.** Série histórica reproduz sobrepreço se for tratada como verdade. Mediana de homologados, origem e período documentados, amostra de controle e sinal sempre com limitação registrada.
- **Detector com falso positivo alto é o normal (risco da frente consumidora, registrado aqui porque o desenho do dado o mitiga).** Alice teve 76,4% de falso positivo numa amostra de 2021. O Garimpo mitiga expondo proveniência, cobertura e limitações por registro; regra "2+ sinais", alerta com trilha e humano decidindo são da frente: anomalia é sinal para conferir, nunca acusação.
- **Modelo local custa tempo e infra.** Custo zero em dinheiro não é custo zero: tok/s, VRAM, contexto que não cabe e JSON inválido são restrições de desenho. Medir na máquina-alvo antes de escolher modelo; cascata regra → local → grande só na exceção.
- **Pré-1.0 e CGO são custos assumidos com contenção.** River ainda é pré-1.0 (fixar versão); DuckDB em Go exige CGO e fica isolado em binário de análise, fora do caminho crítico.
- **Sem interface própria não é sem revisão.** Sem o visualizador separado, a fila de matches ambíguos vira gargalo silencioso: a API de revisão/saúde é requisito do Garimpo desde cedo, e até o visualizador existir a revisão é por CLI/relatório com o mesmo registro de veredito.

## 8. Resumo de uma página

Garimpo Público é o software de dados: baixa o Brasil inteiro das fontes oficiais, guarda o bruto, resolve entidade com regra primeiro e Ollama na exceção, cruza por CNPJ e IBGE, serve API/MCP (visualizador simples é peça separada que consome essa API) — sem nenhum uso de negócio dentro dele; uso (anomalia, documento, alerta) é das frentes. Ker.IA é a frente de licitação que consome isso para gerar documento com fonte, validar e assinar. Percurso Público é a frente web que consome o mesmo acervo. Go, Postgres, Docker, componente maduro sempre que existir, só backend/banco sem interface própria, sem uso embutido.
