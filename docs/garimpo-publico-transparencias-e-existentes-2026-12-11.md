# Garimpo Público — transparências subnacionais e o que já existe

Data: 2026-12-11. Pesquisa em três frentes: (A) transparências municipais e estaduais, (B) pacotes/clientes Go para APIs públicas brasileiras, (C) orgs e plataformas parecidas com o Garimpo Público. Só fontes e repos reais abertos e confirmados; o que não foi confirmado está marcado como **não verificado**. Números de fornecedores são alegações comerciais das próprias empresas, salvo indicação contrária — "clientes/entidades" não são municípios distintos.

Contexto: Garimpo Público é a plataforma local em Go, nacional, só backend/banco, sem interface própria (visualizador simples é peça separada) e sem uso de negócio embutido. Org criada em 2026-12-12: respublica-br (https://github.com/respublica-br). Decisão de 2026-12-11: criar uma org no GitHub para dados públicos, com pacotes Go separados por fonte (um pacote por API/fonte, publicável sozinho), e o Garimpo consumindo os pacotes da própria org — modelo parecido com a org Licitei. Este documento responde: como incluir transparências municipais e estaduais com o máximo de suporte possível, e se já existe algo assim.

## Resposta curta

1. **Transparências subnacionais:** não existe fonte nacional única de despesas/contratos municipais, mas a cobertura alcançável é muito maior do que "raspar 5.570 portais". Doze tribunais de contas publicam pagamentos municipais com nome do recebedor (cerca de 3.581 municípios, ~64% do país, segundo pesquisa de novembro/2026 citada abaixo). Por cima disso, conectores por fornecedor de gestão municipal (Fiorilli tem endpoint JSON documentado; Elotech tem API com Swagger; IPM e Betha têm padrão de URL reutilizável) cobrem os buracos. O PNTP/Radar da Atricon, com 10.879 portais avaliados em 2026, é o diretório nacional para descobrir e classificar cada portal.
2. **Já existe algo assim?** Em pedaços, sim; inteiro, não. Em Go, o vazio é quase total: não há pacote publicável para PNCP, Câmara, Senado, TSE, Transparência/CGU, Compras.gov, CATMAT/CATSER, SIDRA, SICONFI, Querido Diário etc. O ecossistema vivo está em Python e orientado a MCP/agente (Mcp-Brasil, 70 fontes). O grafo nacional pessoa-empresa-candidatura já existe, mas restrito a associados (CruzaGrafos/Abraji). A ingestão local multi-fonte já existe, mas como MCP de licitações sem entidade canônica (Licitei/dados-publicos-mcp). Ninguém junta: local e instalável + nacional + pacotes separados por fonte + entidade deduplicada + interface genérica sem uso de negócio.

---

## 1. Transparências municipais e estaduais — o mapa

### 1.1 Tribunais de contas: a maior cobertura por esforço

Fonte-mapa: pesquisa "Quem publica onde gasta", do Orçamento Brasileiro, realizada de 19 a 21/11/2026, que verificou para cada tribunal se é possível baixar de uma vez, sem cadastro, o que cada prefeitura pagou e a quem: https://orcamentobrasileiro.com.br/quem-publica/ . Resultado declarado: 12 tribunais publicam pagamentos de todas as prefeituras com nome do recebedor; 4 publicam em parte; 10 não publicam; 1 não se aplica. A própria página alerta que PB e MG foram conferidas baixando e somando; nos demais, os dados foram abertos e os campos vistos, mas o gasto ainda não foi somado.

Correção ao catálogo de fontes anterior: **o TCE-PR tem download público em massa confirmado** em página oficial (PIT, gerado semanalmente das remessas do SIM-AM): licitações, contratos e despesas municipais do PR — https://pit.tce.pr.gov.br/Dados/DadosConsulta/Consulta

Massa/API confirmados em fonte oficial ou forte:

| Tribunal | Forma | Cobertura confirmada | Fonte |
|---|---|---|---|
| TCE-PR | Download em massa por município/ano, semanal | Licitações, contratos, despesas municipais (399 municípios) | https://pit.tce.pr.gov.br/Dados/DadosConsulta/Consulta |
| TCE-PE | ZIP completo (BAK/XML) + API XML/JSON/HTML | Execução orçamentária, licitações, contratos, folha; SAGRES desde 2011 | https://www.tce.pe.gov.br/internet/index.php/dados-abertos |
| TCE-ES | ZIP por ano em CKAN estadual | Despesas e empenhos municipais 2013–2026, receitas, pessoal, contratações | https://dados.es.gov.br/dataset/despesas-municipios |
| TCE-RN | API de dados abertos CSV/JSON/HTML | Remessas SIAI; despesa só com CNPJ, sem nome do recebedor | https://apidadosabertos.tce.rn.gov.br/ |
| TCM-SP | Download de bases (IRIS) | Dotações e empenhos da capital; licitações/contratos no IRIS | https://iris.tcm.sp.gov.br/despesas.html |
| TCE-PB | Arquivos do SAGRES nos servidores do TCE | Orçamentário, financeiro, licitatório, pessoal; 223 prefeituras, 2003–2026 segundo a pesquisa | exemplo: https://transparencia.salgadinho.pb.gov.br/dadosabertos.php |
| TCE-RS | CKAN (LicitaCon) | Licitações e contratos do estado e municípios gaúchos (497) | https://dados.tce.rs.gov.br/ |
| TCE-MG | Dados abertos (SICOM) | 853 municípios; download só pelo navegador segundo a pesquisa | https://dadosabertos.tce.mg.gov.br/ |
| TCE-SP | Arquivo por ano | 644 prefeituras (capital é TCM-SP) | pesquisa Orçamento Brasileiro |
| TCE-SC | Painel Farol (e-Sfinge) | 295 municípios; download em massa/API **não verificado** | https://www.tcesc.tc.br/informacoes-sobre-o-desempenho-da-gestao-dos-municipios-catarinenses-estao-disponiveis-no-farol |
| TCE-CE | API / portal de licitações municipais | 184 municípios, 2008–2026 segundo a pesquisa | https://municipios-licitacoes.tce.ce.gov.br/ |
| TCE-AM | API mês a mês por prefeitura | 62 municípios segundo a pesquisa | pesquisa Orçamento Brasileiro |
| TCE-TO | Planilha por município/ano; Sicap/LCO | 139 municípios, 2013–2026 segundo a pesquisa | https://www.tceto.tc.br/comunicados/gestores-a-nova-versao-do-sicap-lco-esta-disponivel-para-testes/ |
| TCE-AC | Painel | 22 municípios, 2022–2026 segundo a pesquisa | pesquisa Orçamento Brasileiro |

Publicam em parte (segundo a pesquisa): TCE-RJ (só CNPJ do recebedor, sem nome; capital à parte), TCE-MA (desde 2023, só CPF/CNPJ), TCE-PI (só total anual por nome, sem CNPJ), TCE-RN (só CNPJ).

Não publicam pagamentos municipais baixáveis (segundo a pesquisa): TCM-BA (consulta com captcha), TCE-SE (só painéis), TCM-GO (API com chave discricionária do tribunal), TCE-MT (painel sem recebedor; bruto com ofício e senha), TCE-RR (PDFs), TCM-PA (captcha), TCE-RO (login), TCE-MS (sem gastos das prefeituras), TCE-AL (sistema antigo fora do ar), TCE-AP (PDF por município/mês). DF não se aplica a prefeituras.

Soma dos 12 tribunais com nome do recebedor: cerca de **3.581 municípios (~64% dos 5.570)**; excluindo os painéis SC/AC, cerca de 3.264. É soma derivada dos números da pesquisa citada, não contagem oficial única.

Detalhes úteis: o pacote R `tceper` (CRAN, 29/10/2026) mapeia a API do TCE-PE já testada por terceiros — https://cran.hi.no/web/packages/tceper/tceper.pdf . TCE-GO e TCE-BA têm dados abertos, mas dos próprios tribunais/executivo estadual; municípios goianos são do TCM-GO e baianos do TCM-BA.

### 1.2 Fornecedores de gestão municipal: um conector, centenas de municípios

O mercado é regionalizado. Onde o tribunal já entrega massa, o conector de fornecedor é redundância; onde o tribunal não entrega (GO, BA, PA, MT, RO), o fornecedor regional é a única via estruturada.

**Fiorilli Software — a descoberta mais forte.** Existe endpoint JSON padronizado de dados abertos: a documentação do portal de Potim/SP ("Portal Transparência Fiorilli") diz que cada endereço devolve em JSON despesas, receitas, licitações e contratos, transferências e pessoal, sem cadastro, com parâmetros de exercício, listagem, código da entidade e período: https://transparencia.potim.sp.gov.br/transparencia/versaoJson/DadosAbertos/ . O mesmo caminho se repete em Iracema/RR e Macapá/AP (atribuição à Fiorilli nesses dois **não verificada**). Escala alegada: mais de 2.755 clientes em 27 estados (representante, sem separar entidade de município); medição independente da UFMS encontrou Fiorilli em 46% dos municípios de MS em 2025. Limites e paginação do endpoint: **não verificados** — é o primeiro teste técnico a fazer.

**Elotech/OXY — API documentada.** Padrão de URL `<municipio>.oxy.elotech.com.br/portaltransparencia/<id-entidade>/...` confirmado em vários municípios. A Câmara de Quinta do Sol/PR anuncia API de dados abertos com Swagger, incluindo servidores: https://quintadosol.oxy.elotech.com.br/portaltransparencia-api/swagger-ui/index.html . Escala: números oficiais conflitantes; o recente e específico fala em mais de 700 entidades em cerca de 200 municípios de 9 estados (2025). Confirmar o Swagger e a repetição em prefeituras antes de escalar.

**IPM Sistemas / Atende.Net.** Padrão `<municipio>.atende.net/transparencia/` confirmado (Osório/RS, Canoinhas/SC); exportação CSV/XLS após consulta confirmada em documento de Canoinhas. API pública: **não verificada**. Escala alegada: mais de 950 a mais de mil clientes em cinco estados (SC, RS, PR, SP, MG). Subdomínio tende a ser previsível pelo nome do município — um dos padrões mais reutilizáveis, mas muito sobreposto a tribunais fortes.

**Betha Sistemas.** Padrão `transparencia.betha.cloud/#/<identificador-opaco>` confirmado em Assaí/PR, Mata/RS, Divinópolis/MG, Rio das Flores/RJ. Um conector serve para todos, mas **não dá para descobrir a entidade pelo nome do município** — precisa de diretório de URLs (PNTP). Escala alegada: mais de 800 municípios em 23 estados; 725 entidades avaliadas no PNTP 2025. API/exportação em massa: **não verificada**.

**Aspec Informática.** Mais de 325 prefeituras e 320 câmaras alegadas, dominante no CE (também AP, MA, PA, RN). Portal frequentemente embutido no domínio municipal, sem padrão de URL/API confirmado. Provavelmente redundante se o TCE-CE entregar bem.

**Thema Informática.** Mais de 50 clientes alegados em 18 estados, perfil de municípios grandes (Blumenau/SC, Mauá/SP, São Leopoldo/RS). Sem padrão de URL/API confirmado. Baixo retorno como conector genérico; alto valor pontual.

**Publica Tecnologia.** Concentrada em SC, com exemplos em PE/RN. Módulo Portal da Transparência confirmado em contratos; padrão de URL/API **não verificado** (o exemplo de API JSON em Jaru/RO pode ser de outra empresa de nome semelhante).

**Regionais e padrões menores reais:** NucleoGov em GO (`acessoainformacao.<municipio>.go.gov.br`, maioria dos municípios goianos segundo projeto aberto; retorna 403 para cliente automatizado — tratar como acesso formal/LAI, não contorno); Megasoft, Centi, Ortrel também em GO (escala **não verificada**); Quality Web com 15% dos portais de MS em 2025 (UFMS); padrão `lai.acessoinformacao.com.br` com API JSON/XML paginada por entidade (exemplos na BA, escala **não verificada**); Top Solutions RN e Acesso Único com APIs JSON por município (escala **não verificada**). "Governa" como fornecedor relevante: **não verificado** — não criar conector.

### 1.3 PNTP/Radar Atricon: o diretório nacional

Ciclo 2026 (quinto): 10.879 portais avaliados, índice médio nacional de 69,6%, 2.882 portais certificados (Diamante, Ouro, Prata), resultados em 10/11/2026: https://atricon.org.br/blog/criado-pelos-tribunais-de-contas-adotado-pelo-brasil/ . Radar: https://radardatransparencia.atricon.org.br

O Radar serve como portal de entrada para os portais avaliados, com critérios atendidos/não atendidos (receita, despesa, folha, diárias, licitações, contratos). Verificado abrindo o Radar em 2026-12-11 (https://radardatransparencia.atricon.org.br/ e /painel-6/): ciclos **2022–2026**, **cada gráfico tem botão de download CSV**, filtros ficam na URL (link compartilhável) e o painel 6 mostra a entidade **critério a critério, com link de cada evidência**, comparando autoavaliação/validação/revisão. Ou seja: é fonte de *metadado de transparência* (índice, selo, critério, evidência), não de dado transacional; ingestão inicial via CSV por gráfico/painel. **Continua não verificado:** API, base única baixável, dicionário de campos e padrão de URL por entidade (a lista de entidades carrega via JS e não veio no fetch — não afirmar que não existe; validar no navegador antes de desenhar conector). Fonte secundária afirma usar "base aberta do ciclo 2025", o que sugere base baixável. Hipótese estratégica a validar: se o PNTP expuser URL por entidade, ele é o mapa nacional de descoberta — classifica fornecedor por domínio/HTML, resolve o identificador opaco da Betha e alimenta todos os conectores. Se não houver base oficial, pedir via LAI à Atricon/TCU.

### 1.4 Querido Diário, SAPL e executivos estaduais

**Querido Diário (OKBR):** 522 municípios cobertos confirmados no relatório de atividades 2025 da OKBR (cerca de 64 milhões de pessoas); cobertura oficial mais recente aberta: **469 municípios, ~⅓ da população (OKBR, jun/2026)** — os dois números coexistem em fontes oficiais de datas distintas, registrar com data, nunca como número único. API REST pública sem chave e sem restrições de uso declaradas, filtro por código IBGE, teto de cortesia 60 req/min; PDF-imagem/fragmentado fora da base. Fonte documental parcial: atos, nomeações, editais e extratos — não substitui despesa estruturada; ausência no Querido Diário nunca prova ausência de publicação. Licença fechada (rodada unificada 3): código MIT; textos dos diários = informação pública reutilizável sob a LAI pelos Termos v2.2 (sem caráter oficial, TXT com erro possível, original como checagem); material da OKBR = CC-BY 4.0 salvo licença específica. Projeto subfinanciado: espelhar localmente o que for consumido.

**SAPL/Interlegis:** mais de 1.700 casas legislativas (lista do projeto SAPyL com 1.714 casas, juntando lista de 2023 e lista do Interlegis de novembro/2026; Senado fala genericamente em mais de mil). API REST de leitura **confirmada no código-fonte oficial** (Django REST Framework, viewsets para todos os models, Swagger previsto): matérias, tramitações, normas, parlamentares, sessões. Ressalvas: nem toda instalação expõe a API, versões variam, há relato de limite de 35 requisições/minuto por site. Diretório oficial atual de instalações: **não localizado**; a lista do SAPyL é a semente prática. Um conector parametrizável cobre o legislativo municipal sem equivalente nacional oficial.

**Executivos estaduais:** BA, SC, ES e MG confirmados com CKAN e conjuntos de despesa/contrato/folha baixáveis; SE com API JSON própria documentada. Um único pacote Go cliente CKAN atende vários estados, restando por estado o mapeamento de conjuntos e esquema — o mesmo vale para TCEs com CKAN. Gasto estadual localizado por município só PB e MG entregam de verdade, segundo a pesquisa do Orçamento Brasileiro. Tabela completa por UF: **não concluída** nesta pesquisa.

### 1.5 Estratégia de suporte máximo: federação de conectores

Ordem de ataque por retorno:

1. **Diretório e fingerprint antes de raspagem.** Validar se o PNTP/Radar expõe URL por entidade e/ou base baixável 2025/2026. Com 10.879 portais avaliados, ele é o mapa de descoberta: classifica fornecedor, resolve a Betha, alimenta o resto. Sem base oficial, LAI à Atricon/TCU + diretório próprio a partir de sites municipais e contratos no PNCP.
2. **Tribunais com massa/API primeiro.** Um conector por tribunal cobre um estado inteiro com despesa por credor, o dado mais valioso e mais difícil portal a portal. Prioridade: TCE-PR (massa semanal, 399 municípios), TCE-PE (API + ZIP, licitação, contrato, folha), TCE-ES (CKAN), TCE-PB (série longa), TCE-RS, TCE-MG, TCE-SP/TCM-SP; depois TCE-CE e TCE-AM por API, TCE-TO por planilha, e os parciais RJ/MA/RN/PI aceitando a limitação. Cobertura potencial: ~3.264 a 3.581 municípios.
3. **Fornecedores com API/padrão, mirando os buracos dos tribunais.** Fiorilli JSON primeiro (maior base alegada, endpoint sem cadastro; testar limites em dois municípios antes de escalar). Elotech se o Swagger confirmar (valor maior em MS, onde o TCE-MS não entrega). IPM pelo padrão `atende.net`. Betha só com diretório PNTP na mão. NucleoGov/Megasoft/Centi para GO via acesso formal/LAI. Aspec redundante se o TCE-CE entregar; Publica e Thema pontuais.
4. **SAPL como conector legislativo separado.** Semente: lista de 1.714 casas do SAPyL; API REST confirmada no código oficial; ritmo baixo.
5. **Querido Diário como camada documental** (469 municípios na cobertura oficial de jun/2026; 522 no relatório 2025 — sempre com data), cruzada por código IBGE, com rate-limit próprio ≤60/min e espelho local.
6. **Executivos estaduais via cliente CKAN genérico** + APIs estaduais (SE). Custo marginal por estado vira mapeamento de esquema.

As coberturas se sobrepõem fortemente (um município paranaense pode estar no TCE-PR, na Elotech e no PNTP). A cobertura nacional real só sai do cruzamento por código IBGE depois do diretório.

**Conector municipal é pacote por tipo de portal, com curadoria — não scraper genérico** (relato real: Breno da Silva Pereira & Carina F. Dorneles, UFSC, "Uma Metodologia para Coleta e Mapeamento de Dados de Licitações Públicas dos Portais da Transparência dos Municípios de Santa Catarina", https://sol.sbc.org.br/index.php/erbd/article/download/35404/35193/): nos 295 municípios de SC, portais sem padronização e com captcha; automação achou 293 URLs (2 manuais) e, após curadoria manual, **8 tipos de portal**; múltiplos links "transparência" por portal exigiram desambiguação manual. Desenho: cadastro município → tipo de portal → URL, fila de curadoria para ambíguos/captcha, e cobertura medida por tipo suportado, não por município prometido.

**Inviável ou baixo retorno inicial:** captcha/login sem API (TCM-BA, TCM-PA, TCE-RO — via correta é LAI, não contorno); API com chave discricionária (TCM-GO — pedir formalmente); painéis Qlik/Power BI sem download (TCE-MT, TCE-SE, talvez Farol TCE-SC); PDFs por município/mês (TCE-AP, TCE-RR); portais isolados sem padrão de fornecedor em escala nacional (só via diretório + fingerprint, ou exceção manual para capitais); contornar 403/captcha silenciosamente (não recomendado técnica nem institucionalmente); tratar número de marketing como cobertura — cobertura de conector só se publica depois de medição própria sobre o diretório.

---

## 2. Já existe algo assim?

### 2.1 Pacotes Go para APIs públicas brasileiras: vazio quase total

Busca no GitHub e pkg.go.dev em 11/12/2026. Não existe em Go nada parecido com "org com um pacote publicável por fonte". Para PNCP, Câmara, Senado, TSE, Portal da Transparência/CGU, Compras.gov, CATMAT/CATSER, SIDRA, SGS/BCB, ANP, DATASUS (API), INEP (API), Querido Diário, SICONFI e DOU: **nenhum pacote Go publicável** — só código embutido em aplicações ou nada.

O que existe em Go:

| Projeto/pacote | O que faz | Linguagem | Licença | Vivo? | Reusar? |
|---|---|---|---|---|---|
| anderson-ntlabs/mcp-brasil | MCP com clientes internos por fonte (Transparência, IBGE, CNPJ, BCB, PNCP), 16 tools | Go | MIT | 1 star, sem testes, manutenção não visível | Referência de desenho em miniatura; escrever o próprio |
| igorpdev/databr | Agregador pago por consulta, ~122 endpoints prometidos, clientes internos | Go | sem licença | 0 stars, 111 testes | Não reusável (fechado/pago); prova que cobrir tudo em Go é viável |
| isaqueveras/brasilapi-go | Cliente BrasilAPI, só CEP | Go | MIT | parado desde 2024 | Não cobre; escrever |
| Philipelima/brasilapi-go | Cliente BrasilAPI por domínio (banks, cep, cnpj, cptec) | Go | sem licença | parado desde 2023 | Não reusável legalmente sem contato |
| leandrorondon/go-ibge-localidades | Cliente IBGE Localidades, 4 endpoints de lista, com testes | Go | MIT | parado desde 2022 | Referência/fork; na prática escrever |
| DanielFillol/DataJUD_API_CALLER | Chamador de consultas DataJud (aplicação) | Go | Apache-2.0 | parado desde 2023 | Referência; escrever |
| leandronunes07/cnpj-rfb | ETL + REST + dashboard da base CNPJ | Go | MIT | ativo em 2026 | Estudar/fork para ingestão CNPJ |
| fonini/go-pix | PIX copia-e-cola/QR, com testes | Go | MIT | vivo, 90 stars | Reusar se precisar (fora do escopo de dado público) |
| phenpessoa/br | Validação CPF/CNPJ | Go | MIT | vivo | Reusar |
| dadosjusbr (org) | 36 coletores/parsers, um por órgão de justiça; infra em Go | Python/Go | MIT (maioria) | viva, 84 repos | Modelo de org um-repo-por-fonte; escopo é só remuneração do Judiciário |
| voxgig-sdk/brasil-sdk | SDKs gerados de OpenAPI, incluindo Go | TypeScript/gerado | MIT | novo, 0 stars | Qualidade **não verificada** |

Ressalva: busca no GitHub tem limite de indexação; repos sem descrição/tópico podem escapar. Buscou-se por nome, domínio da API em código e tópicos, o que mitiga sem eliminar.

### 2.2 Orgs e plataformas guarda-chuva

| Projeto | O que faz | Linguagem | Licença | Vivo? | Reusar? |
|---|---|---|---|---|---|
| Licitei/dados-publicos-mcp | Local-first: baixa fontes BR, indexa em DuckDB local, expõe MCP/SQL. Fontes: Receita, TSE, Câmara, Senado, PNCP, Compras, CGU, TCU, IBGE, SICONFI, Transferegov, SIAPE, Ibama, PGFN, BNDES, CVM, Querido Diário, TCEs | TypeScript/Bun | MIT | vivo | Desenho, lista de fontes, cuidados de fonte; não é dependência Go |
| Mcp-Brasil/mcp-brasil | MCP monolítico: 70 fontes, 533 tools, datasets locais DuckDB | Python | MIT | vivo, ~1.893 stars | Referência de cobertura; é passthrough para agente, não biblioteca nem banco de entidades |
| DeHor-Labs (org) | MCPs por domínio (fiscal, jurídico, agro) | Python | MIT | viva | Referência; domínio, não fonte |
| CruzaGrafos (Abraji + Brasil.IO) | Grafo nacional: 89,7 mi de objetos, 36,3 mi de relações — empresas/sócios Receita, candidaturas TSE 2014–2024, dívida PGFN, sanções CGU, ANAC, Ibama/ICMBio, camadas geo | Python (histórico) | software livre declarado; repo/licença exata **não confirmados** | vivo, fase socioambiental 2025 | Desenho de grafo; acesso restrito a associados, sem contrato/órgão como centro |
| Brasil.IO | Coleta, limpeza e publicação de datasets (empresas/sócios, eleições, sanções, Ibama) | Python/Django | GPL-3.0 | vivo | Regras de limpeza e lições de fonte; atenção à GPL se copiar código |
| Base dos Dados | Datalake de bases tratadas no BigQuery, SQL | Python/SQL | varia por tabela | viva | Metadados, nomenclatura, governança; é nuvem, não local |
| OKBR / Querido Diário | Diários oficiais municipais, API pública | Python/Django/Scrapy | código MIT; diários sob LAI; material OKBR CC-BY 4.0 | vivo | Fonte documental; Serenata e Perfil Político dormentes desde ~2022 |
| Transparência Brasil | Projetos temáticos (DadosJusBr, emendas, medicamentos); Achados e Pedidos e Excelências encerrados | varia | varia | viva | Método, não plataforma |
| Fiquem Sabendo | Agência de LAI; cruza e publica bases pontuais | **não verificada** | CC BY 4.0 nas republicações | viva | Método de obtenção via LAI |
| Agência Pública / InfoAmazonia | Jornalismo investigativo com cruzamento sob demanda; território/socioambiental | **não verificada** | — | vivas | Perguntas investigativas e camadas geo |
| Orçamento Brasileiro | Contratos PNCP em Parquet/DuckDB no navegador; pesquisa "Quem publica onde gasta" | — | MIT | vivo | Mapa dos tribunais; base pronta pontual |
| OpenAleph + FollowTheMoney | Plataforma investigativa de documentos/entidades; modelo de dados FtM | Python | MIT (FtM, OpenAleph); módulo de busca AGPL | Aleph original encerrado dez/2025; OpenAleph é o fork aberto | Desenho de entidade/fragmento/proveniência; pesado demais como componente; exportador FtM opcional |
| OpenSanctions / OpenCorporates | Entidades de sanção/PEP e empresas globais | Python | não comercial grátis; comercial pago | vivos | Desenho de entidade/dedupe; licença limita reuso |

Projetos históricos ou não verificados como ativos: Serenata de Amor/Rosie/Jarbas (dormente, código sem atualização substantiva há ~6 anos segundo a OKBR), Perfil Político (parado desde 2022), Excelências (fora do ar desde 2017), Para onde foi meu dinheiro, Cuidando do Meu Bairro, Gastos Abertos, Volt Data Lab e Dado Capital (estado atual **não verificado**), Meu Congresso Nacional (**não verificado** como projeto distinto). Ranking dos Políticos e Congresso em Foco são produtos editoriais vivos, não infraestrutura neutra.

### 2.3 Quem chega mais perto, e onde para

- **Licitei/dados-publicos-mcp** — mais perto na distribuição: local, multi-fonte, SQL. Para porque é MCP de legislação/compras/due diligence, sem interface genérica e sem entidade canônica verificada (tabelas preservam campos nativos da fonte).
- **CruzaGrafos** — mais perto no conteúdo relacional: pessoa, empresa, sócio, candidatura, sanção, dívida, fiscalização e território em grafo nacional. Para porque é hospedado, restrito a associados da Abraji, jornalístico, sem pacotes instaláveis e sem contrato/órgão como centro verificado; histórico societário limitado à situação atual; homônimos geram falso positivo reconhecido.
- **Brasil.IO** — perto na libertação de bases. Para porque entrega datasets separados; o cruzamento mora em projeto parceiro.
- **Base dos Dados** — perto na padronização analítica. Para porque é datalake em nuvem orientado a tabela/SQL.
- **Mcp-Brasil** — perto na cobertura de fontes para agentes. Para porque é monolito Python de passthrough para LLM, não biblioteca tipada nem banco de entidades.
- **OpenAleph/FollowTheMoney** — perto no desenho investigativo internacional. Para porque é pesado, documental, sem conectores brasileiros.

### 2.4 Conclusão: reusar × construir, e o vazio

**Reusar:** desenho e conhecimento de fonte do Licitei (MIT); regras de limpeza do Brasil.IO (cuidado com GPL); metadados/governança da Base dos Dados; modelo de objetos/relações do CruzaGrafos; fragmentos de entidade e proveniência do FollowTheMoney (modelo próprio enxuto + exportador FtM opcional, não FtM como banco interno); lista de 1.714 casas SAPL do SAPyL; mapa de tribunais do Orçamento Brasileiro; pacotes Go pontuais vivos (`phenpessoa/br` para validação, estudo do ETL CNPJ). Código Go de cliente de API pública brasileira praticamente não há o que reusar.

**Construir:** os pacotes Go por fonte (vazio total no núcleo: PNCP, Câmara, Senado, TSE, Transparência, Compras, CATMAT/CATSER, IBGE/SIDRA, SICONFI, Querido Diário, TCEs, fornecedores municipais, SAPL, cliente CKAN genérico), a camada de entidade canônica deduplicada com proveniência e tempo, e o visualizador simples de exploração como peça separada consumindo a API.

**O vazio defensável é a combinação:** local e instalável sem conta nem nuvem; nacional por desenho; pacotes separados por fonte em org própria, cada um com coleta, schema, testes, licença e proveniência; entidade canônica para pessoa, empresa, órgão, contrato, licitação, candidatura, mandato, sanção e território; relações com proveniência; backend genérico sem nota, alerta ou documento embutido e sem interface própria; visualizador separado de ficha/vizinhança/caminho/exportação sobre a API; consumidores externos depois (Ker.IA, Percurso Público).

**Risco de duplicar esforço:** alto se o Garimpo começar como "mais um baixador de PNCP, Receita, TSE e sanções" — isso já existe no Licitei, em parte no Brasil.IO, na Base dos Dados, no CruzaGrafos e no Mcp-Brasil. O risco cai se a primeira entrega provar o que os outros não entregam juntos: instalar local, ativar poucos pacotes, resolver a mesma empresa e a mesma pessoa entre fontes, mostrar órgão, contrato, sanção, candidatura e sócios na mesma ficha com proveniência, e adicionar fonte nova sem mexer no núcleo.

## 3. Lacunas para a próxima rodada

1. Radar PNTP: CSV por gráfico/painel confirmado (2026-12-11); falta validar no navegador API/base única/campos/URL por entidade (lista carrega via JS).
2. Testar o endpoint Fiorilli em Potim e outro município (paginação, limites, completude); abrir o Swagger Elotech e confirmar repetição em prefeitura.
3. Confirmar API/exportação de Betha, IPM, Aspec, Publica e Thema; resolver o padrão de Jaru/RO.
4. Confirmar oficialmente TCE-AM, TCE-CE, TCE-AC, TCE-TO, TCE-MA, TCE-PI, TCE-AL, TCE-SE, TCE-AP, TCE-RR, TCDF, TCM-RJ, TCM-GO e TCE-RJ, com cobertura separada de despesa, licitação, contrato e folha.
5. Completar tabela de executivos estaduais por UF (CKAN/API, despesa, contrato, folha).
6. Amostrar instalações SAPL: quantas expõem API pública e em quais versões; assembleias usuárias atuais.
7. Querido Diário: limites/cobertura/licença fechados (60 req/min cortesia; 469 municípios jun/2026; código MIT, diários sob LAI, material OKBR CC-BY 4.0 — rodada unificada 3).
