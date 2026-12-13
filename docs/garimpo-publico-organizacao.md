# Garimpo Público — organização no GitHub e mapa de repositórios

Data: 2026-12-11, atualizado na rodada extra de 2026-12-12. Organização criada em 2026-12-12: **respublica-br** (https://github.com/respublica-br), guarda-chuva para software de dados públicos + IA. Contexto: Garimpo Público é a plataforma local em Go de mineração de dados públicos (nacional, só backend/banco, sem interface própria e sem uso de negócio; visualizador é peça separada). Pacotes Go separados por fonte, publicáveis sozinhos; o Garimpo consome os pacotes da própria org. Ker.IA (licitação) e Percurso Público (web) são frentes que consomem. Arquitetura em `garimpo-publico-arquitetura.md`, catálogo em `geral/docs/fontes-dados-publicos-2026-12-11.md`, transparências subnacionais em `garimpo-publico-transparencias-e-existentes-2026-12-11.md`.

## 1. Nome da organização

**Decidido e criado em 2026-12-12: `respublica-br`** (https://github.com/respublica-br). O raciocínio abaixo fica como registro da proposta anterior (`dados-publicos-br`), superada porque a org não é só dado: é dado mais o software útil em cima (Ker.IA, anomalia, visualizador e o que vier de dado público com IA).

Justificativa:

- Descritivo e guarda-chuva: diz o assunto (dados públicos brasileiros) sem amarrar a org a um projeto só. Garimpo Público, Ker.IA, Percurso Público e cada pacote de fonte cabem debaixo dele sem o nome ficar errado quando surgir a próxima frente.
- Combina com o padrão de nomes já usado (Garimpo Público, Percurso Público) sem repetir "público" três vezes no caminho do módulo: `github.com/respublica-br/pncp` lê bem; `github.com/garimpo-publico/garimpo-publico` não.
- Curto, sem acento, fácil de digitar e de citar em `go get`.
- Não promete "dados abertos" onde a licença da fonte não é declarada — vários conjuntos federais não declaram licença, e "públicos" é o termo honesto.

Verificação feita em 2026-12-11 por busca de usuários no GitHub (conector, leitura): nenhum usuário/org com login exato `dados-publicos-br`, `garimpo-publico`, `dados-abertos-br` ou `publico-br` foi encontrado. Busca vazia não garante disponibilidade (nome pode estar reservado ou tomado sem perfil indexado); a confirmação só existe na tela de criação da org.

Alternativas, em ordem:

1. `garimpo-publico` — forte e já é o nome do projeto central, mas amarra a org nele; Ker.IA e Percurso viram "projetos do Garimpo", que é justamente a separação que foi desfeita.
2. `dados-abertos-br` — descritivo, mas "dados abertos" é termo com significado próprio (licença aberta, formato aberto) e parte das fontes não cumpre; além de colidir conceitualmente com o dados.gov.br.
3. `publico-br` — curto e guarda-chuva, mas vago demais: não diz que é dado.

Situação atual das frentes: Ker.IA está em `Uianes/Ker.IA` (conta do Uianes, coautor do hackathon) e Percurso Público em `ArthurWillers/PercursoPublico`. Nenhum dos dois precisa se mover para a org nascer. O Percurso pode ser transferido depois (o GitHub mantém redirecionamento do caminho antigo). O Ker.IA atual é protótipo do time; o rebuild, se nascer na org, nasce como repo novo com o Uianes como membro — mover o repo do Uianes sem ele decidir, não.

## 2. Critério de separação

Um pacote/repo nasce quando as quatro condições valem juntas:

1. Fonte oficial distinta, com API, arquivo ou padrão próprio.
2. Reusável fora do Garimpo: alguém poderia `go get` só aquilo para baixar aquela fonte.
3. Manutenção própria: a fonte muda, quebra e se conserta sem tocar no resto.
4. Superfície estável o bastante para versionar (tipos da fonte, não o schema canônico do Garimpo).

O que não cumpre isso fica como subpacote dentro de um repo de família (tribunais de contas, fornecedores de transparência, reguladoras, ambiente) e só vira repo próprio se ganhar usuário externo ou ritmo de versão divergente. Fragmentação boba é o risco simétrico: 32 repos de TCE e 10 de agência reguladora, cada um com CI, release e issue tracker para manter sozinho, matam o projeto por overhead.

Regra de fronteira dos pacotes de fonte: pacote de fonte sabe baixar e parsear a fonte, e devolve registro fiel à fonte com proveniência mínima (URL, coleta, hash). Ele não sabe o que é entidade canônica, não deduplica, não cruza, não decide match e não guarda banco. Isso é do app Garimpo. Quem usar o pacote sozinho recebe o dado da fonte; quem quiser o cruzamento usa o Garimpo.

## 3. Mapa de repositórios

### 3.1 Núcleo

| Repo | Contém | Não contém | Quem consome | Ordem |
|---|---|---|---|---|
| `.github` | Perfil da org, README da organização, templates de issue/PR, guia de contribuição, código de conduta, catálogo de repos | Código | Todo mundo que chega na org | 1º, junto com a org |
| `coleta` | Cliente HTTP auditável (cache por hash de URL, manifesto com fetchedAt/sha256/ETag, revalidação condicional, retry com respeito a 429/Retry-After, rate limit por fonte), checksum, tipos de proveniência e de contrato de fonte, helpers de teste com fixture gravada | Parser de fonte específica, banco, entidade canônica | Todos os pacotes de fonte e o app | 2º, antes do primeiro pacote |
| `identificadores` | Validação e normalização de CNPJ (completo e raiz), CPF (dígito verificador, máscara), código IBGE de município, número CNJ, normalização de nome para blocking | Validação de documento não se reimplementa: dependência `paemuri/brdoc` v5 (MPL-2.0, CNPJ alfanumérico, boleto, Pix, placa, título, IE por UF); este repo é tipos normalizados e regras próprias sobre ele. Entity resolution, score, match | Pacotes de fonte, app, frentes | 3º, pequeno e estável |
| `ckan` | Cliente CKAN genérico (package_search, resource_show, datastore, download com manifesto via `coleta`) | Mapeamento de conjunto de um portal específico | Transparências estaduais, TCEs com CKAN, DATASUS, CVM, ANEEL, IBAMA | Quando a primeira fonte CKAN entrar (fase 1–2) |
| `extracao-documentos` (nome de trabalho) | Cascata de extração reutilizável: texto nativo do PDF (pdfcpu) → OCR dedicado em sidecar (OCRmyPDF/Tesseract ou RapidOCR, a decidir por benchmark) → estrutura Docling → visão local só na exceção; devolve texto com método, confiança e proveniência por página/documento, hash p/ dedup | Classificar ato, detectar anomalia, decidir match, guardar banco, gerar documento. Motor com peso de licença restritiva (Surya/MinerU) não é dependência padrão: no máximo adaptador opt-in documentado | Garimpo (diário, acórdão, edital escaneado), Ker.IA (edital/proposta de terceiro), `anomalias` | Quando a primeira fonte escaneada entrar; antes disso é desenho + benchmark com edital real, não repo vazio |
| `garimpo-publico` | O app: orquestração de ingestão (River), bruto imutável, schema e migrações do Postgres, tratamento, entity resolution, cruzamento, busca, API REST, MCP, Docker Compose | Parser de fonte (vem dos pacotes), uso de negócio (anomalia, documento, alerta), tela de licitação, qualquer interface/visualizador (peça separada) | Ker.IA, Percurso Público, agentes via MCP, uso local | Esqueleto na fase 0, junto com `ibge` e `receita-cnpj` |

### 3.2 Pacotes de fonte — federal

Um repo por fonte/família, na ordem das fases da arquitetura:

| Repo | Fonte(s) | Fase |
|---|---|---|
| `ibge` | Localidades, malhas, SIDRA, de-para de município (RFB, TSE, DATASUS 6 dígitos) | 0 |
| `receita-cnpj` | CNPJ completo mensal (empresas, estabelecimentos, sócios QSA), streaming dos ZIP/CSV | 0 |
| `pncp` | PNCP: contratações, itens, atas, contratos, PCA | 1 |
| `comprasgov` | Compras.gov.br Dados Abertos: contratações, atas ARP, fornecedores, CATMAT/CATSER, Pesquisa de Preços | 1–3 |
| `transparencia-cgu` | Portal da Transparência: despesas, contratos, convênios, servidores, sanções CEIS/CNEP/CEPIM/CEAF | 1 |
| `transferegov` | Convênios, propostas, TED, emendas especiais | 1 |
| `camara` | Câmara dos Deputados: deputados, CEAP (arquivo anual), proposições, votações | 2 |
| `senado` | Senado: senadores, CEAPS, matérias, votações (normalizar JSON que espelha XML) | 2 |
| `tse` | TSE: consulta_cand, bens, contas de campanha, resultados, pacotes do CDN com streaming | 2 |
| `precos-referencia` | Subpacotes `bps-cmed` (saúde), `anp` (combustível e revendedores), `sinapi-sicro` (obras) | 3 | Subpacote `fipe` (Parallelum com cache mensal) e preços CONAB/CEASA entram aqui quando merenda/combustível pedirem; CEPEA só com flag CC BY-NC.
| `tesouro-siconfi` | SICONFI (RREO/RGF/DCA por ente), Tesouro Transparente, transferências, subpacote `capag` (notas municipais XLSX/estaduais CSV do CKAN, foto quadrimestral datada — rodada unificada 6) | 4 |
| `saude` | Subpacotes `datasus` (CNES e afins), `ans`; FNDE fica em `educacao` | 4 |
| `educacao` | Subpacotes `inep` (escola, IDEB, ENEM), `fnde` (PNAE/PNATE/FUNDEB) | 4 |
| `controle` | Subpacotes `tcu` (acórdãos, inidôneos, CADIRREG), `pgfn` (dívida ativa), `siorg` (órgãos e unidades) | 5 |
| `reguladoras` | Subpacotes `cvm`, `bacen`, `anatel`, `aneel`, `anvisa`, `anac`, `antaq`, `antt`, `anm` (mineração/CFEM/SIGMINE), `ons` (energia, CC-BY) — um repo, um subpacote por agência | 5 |
| `dou` | DOU/INLABS: atos diários em XML, extração de CNPJ/CPF do texto | 5 |
| `querido-diario` | API do Querido Diário (diários oficiais municipais por código IBGE) | 5 |
| `judiciario` | Subpacotes `datajud` (CNJ, sem partes), `stj`, `stf` | 7 |
| `ambiente` | Subpacotes `ibama`, `icmbio`, `inpe` (PRODES/DETER), `car-sicar`, `incra-sigef`, `mapbiomas`, `ana` | 7 |
| `cep` | CEP multi-provedor com fallback (ViaCEP, BrasilAPI v2, OpenCEP, ApiCEP), cache e dump local; CNEFE/IBGE como base em lote | 1–4 |
| `trabalho` | Subpacotes `rais-caged` (microdados PDET), `inss` (benefícios/CAT), `lista-suja` (MTE: Cadastro de Empregadores + CEAC, PDFs oficiais confirmados na rodada unificada 7, snapshot datado dos dois) | 4–5 |
| `transporte` | Subpacotes `senatran` (frota/habilitados/infrações agregados), `prf` (acidentes) | 5–7 |
| `ciencia-cultura` | Subpacotes `capes`, `cnpq` (painéis), `salic` (Lei Rouanet), `inpi` (dados abertos CSV/ZIP por ativo + RPI semanal; chave do titular a confirmar no CSV real — rodada unificada 6), `ancine`/`iphan` depois | 5 |
| `economia` | Subpacotes `ipeadata` (OData, com proveniência), `ncm` (Siscomex versionado), `ddd` (Anatel), `rdap` (Registro.br), `feriados` (cálculo local + tabela estadual) | 1–5 |
| `lexml` | LexML/normas.leg.br e acervo de leis/precedentes (ingestão do que a Licitei já publica em Markdown, com proveniência) | Quando o Ker.IA pedir citação ancorada |

Congresso Nacional (portal HTML/PDF) e DivulgaCandContas (API não documentada) não ganham pacote próprio no desenho: o primeiro é matéria já coberta por Câmara/Senado; o segundo é atalho instável para dado que o `tse` baixa da fonte. Se um dia fizerem falta, entram como subpacote documentado como não documentado.

### 3.3 Pacotes de fonte — subnacional (transparências)

A federação de conectores vira três repos de família, não dezenas:

| Repo | Contém | Não contém |
|---|---|---|
| `tribunais-de-contas` | Um subpacote por tribunal com massa/API (`tcepr`, `tcepe`, `tcees`, `tcepb`, `tcers`, `tcemg`, `tcesp`, `tcmsp`, `tcece`, `tceam`, `tceto` e os parciais), tipos comuns de despesa/contrato municipal, registro de cobertura e limitação por tribunal | Tribunal sem dado baixável (captcha/login): registrado como lacuna com caminho LAI, sem contorno |
| `transparencia-municipal` | Conectores por fornecedor/padrão: subpacotes `fiorilli` (endpoint JSON), `elotech` (API Swagger), `ipm` (atende.net), `betha` (identificador opaco, depende de diretório), `sapl` (legislativo municipal/estadual parametrizável) e `pntp` (diretório Radar/Atricon para descobrir e classificar portal) | Raspagem um a um de portal municipal; fornecedor sem padrão confirmado (Aspec, Thema, Publica entram só se o padrão for verificado) |
| `transparencia-estadual` | Mapeamento por UF sobre o cliente `ckan` (BA, SC, ES, MG confirmados; SE com API própria) e executivos estaduais | Despesa municipal (é dos tribunais/fornecedores) |

Critério de ordem dentro da família: tribunal com massa/API primeiro (um conector cobre o estado inteiro), fornecedor com API mirando os buracos dos tribunais, diretório PNTP para descobrir o resto. Detalhe e números em `garimpo-publico-transparencias-e-existentes-2026-12-11.md`.

### 3.4 Frentes e docs

| Repo | Papel | Observação |
|---|---|---|
| `ker-ia` | Frente de licitação (fluxo Lei 14.133, templates com variáveis, validador, assinatura) | Repo novo do rebuild; o protótipo `Uianes/Ker.IA` fica onde está como histórico do hackathon |
| `visualizador` | Peça separada de exploração/revisão sobre a API do Garimpo: painel simples, fila de revisão de matches, saúde/cobertura das coletas (templ+HTMX, arquitetura seção 4) | Não é interface do Garimpo (que não tem nenhuma) nem frente de negócio: não detecta anomalia, não gera documento, não decide match sozinho — só expõe a fila e registra o veredito humano via API, sem acesso direto ao banco. Nasce quando a API de revisão/saúde existir; até lá, revisão por CLI/relatório |
| `anomalias` | Frente de identificação de anomalia: motor de regras (R1–R14 do miner e futuras), alerta com trilha de evidência, veredito e dataset de treino/rótulos | Peça separada do Garimpo e do Ker.IA (decisão de 2026-12-12): consome consulta/exportação do Garimpo; não ingere fonte, não guarda dado de mineração próprio, não gera documento de licitação. Sinal para conferir, nunca acusação (arquitetura, riscos) |
| `docs` | Site/documentação da org: arquitetura, catálogo de fontes, guias por pacote, decisões | Nasce depois; no começo, `.github` + README de cada repo bastam. Criar quando houver o que publicar para fora |

Dado bruto e dataset grande não viram repo: bruto é volume local com backup; dataset curado pequeno de referência (de-para IBGE/RFB/TSE, tabelas de código) mora como fixture/testdata no pacote dono ou em release do repo, nunca como repo de dados solto.

## 4. O que não vira repo separado

- **Entity resolution, schema canônico, migrações, API e MCP** — são o app `garimpo-publico` (interface não: visualizador é peça separada). Separar qualquer um deles agora cria fronteira artificial e versionamento cruzado sem usuário externo.
- **Cada tribunal de contas e cada agência reguladora** — subpacote em repo de família até provar demanda externa.
- **Cada estado na transparência estadual** — mapeamento por UF dentro do repo, sobre o cliente `ckan`.
- **Classificador CATMAT/CATSER** — serviço do app sobre o catálogo que o `comprasgov` baixa; benchmark e dataset de treino são ativo de dados do app, não pacote.
- **Cliente Go do Garimpo para as frentes** — a API é HTTP local e o MCP é o contrato; SDK só se uma frente Go precisar de verdade.
- **Utilidade genérica sem fonte** (retry, rate limit, CSV streaming) — ou é stdlib/componente maduro de terceiro, ou mora em `coleta`. Nada de repo `utils`.
- **Consulta pontual sem bulk público** (inscrição estadual Sintegra/CCC — distribuição em massa do CCC é só entre SEFAZ, público é consulta por UF/CNPJ; certidões CRF/FGTS/CNDT/CND/CADIN) — não vira pacote de fonte: é consulta datada da frente que precisa (Ker.IA), manual ou fallback pago atrás de cache, com o resultado anexado. Pacote nasce de fonte ingerível, não de tela de consulta (rodada unificada 6).

## 5. Convenções

- **Caminho de módulo:** `github.com/respublica-br/<repo>`. Pacote Go com nome curto e sem hífen quando o repo tem hífen (repo `receita-cnpj`, pacote `receitacnpj` ou subpacote `cnpj`; repo `transparencia-cgu`, pacote `transparencia`). Sem prefixo `go-` no repo: o caminho do módulo já diz a linguagem.
- **Versionamento:** SemVer com tag por repo. Pacote de fonte nasce `v0.x` e só vira `v1` quando o contrato de tipos sobreviver a uma mudança real da fonte. O app fixa versão de cada pacote no `go.mod`; `replace` local só em desenvolvimento, nunca commitado.
- **Licença:** MIT para pacotes de fonte, núcleo (`coleta`, `identificadores`, `ckan`) e app — máxima reutilização, que é o ponto de publicar pacote separado. Ressalva registrada no README de cada pacote: a licença é do código, não do dado; licença do dado é a da fonte, declarada ou não, e vai no manifesto de coleta. Ker.IA decide a própria licença com o time (o protótipo é do hackathon). Evitar incorporar código GPL/AGPL (ex.: `mcp-dadosbr`) em qualquer repo da org.
- **README padrão de pacote de fonte**, nesta ordem: o que baixa e de onde (URL oficial); exemplo mínimo de uso em Go; o que o pacote não faz; pegadinhas da fonte (sentinelas, paginação, arquivo que muda de nome, 404 que não é zero, filtro ignorado); licença do dado e frequência declarada; cobertura e lacunas conhecidas. Pegadinha descoberta em produção volta para o README no mesmo PR que a corrige.
- **Testes:** fixture gravada da fonte (resposta real reduzida) em `testdata/`, teste de contrato de colunas/campos e teste de que erro da fonte nunca vira resultado vazio. CI mínimo igual em todo repo da org, definido uma vez e copiado.
- **Nome de repo:** minúsculo, hífen, português de domínio (`tribunais-de-contas`, `querido-diario`), sem sigla obscura quando o nome por extenso cabe. Sigla consagrada fica (`pncp`, `tse`, `ibge`, `dou`).

## 6. Ordem de criação

1. Org `respublica-br` (criada) + repo `.github` (perfil explicando o guarda-chuva e o mapa).
2. `coleta` e `identificadores` — a base que todo pacote usa; nascem com o cliente HTTP auditável desenhado a partir do pipeline do Percurso Público.
3. `ibge` e `receita-cnpj` com o esqueleto do `garimpo-publico` (fase 0: espinha dorsal territorial e empresarial, bruto imutável, consulta mínima).
4. `pncp`, `comprasgov`, `transparencia-cgu`, `transferegov` (fase 1, dinheiro federal por CNPJ).
5. `camara`, `senado`, `tse` (fase 2; Percurso Público passa a consumir e pode ser transferido para a org aqui).
6. `precos-referencia`, `tesouro-siconfi`, `saude`, `educacao` (fases 3–4).
7. `controle`, `reguladoras`, `dou`, `querido-diario`, `ckan` se ainda não tiver nascido (fase 5).
8. `tribunais-de-contas`, `transparencia-municipal`, `transparencia-estadual` (fase 6, um subpacote por vez, por retorno).
9. `ambiente`, `judiciario`, `lexml`, `docs` e `ker-ia` quando as frentes pedirem (fase 7 em diante). `visualizador` nasce com a API de revisão/saúde (antes disso a fila é CLI/relatório); `anomalias` nasce quando houver acervo cruzado para regra rodar sobre dado real — nenhum dos dois bloqueia o Garimpo, e o Garimpo não espera por eles.

Nenhum repo nasce vazio "para reservar nome": repo nasce com o primeiro código ou documento que o justifica.
