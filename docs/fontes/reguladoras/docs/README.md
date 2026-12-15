# Fonte — `reguladoras`

- **Módulo Go:** `github.com/respublica-br/reguladoras`
- **Subpacotes:** `cvm`, `bacen`, `anatel`, `aneel`, `anvisa`, `anac`, `antaq`, `antt`, `anm` (CFEM/SIGMINE/barragens), `ons` (CC-BY).
- **Critério de agrupamento:** a divisão de pacotes segue a **função do dado**, não a natureza do órgão. Por isso `cvm`, `bacen` e `ons` ficam aqui; `anp` fica em `precos-referencia`, `ans` em `saude` e `ddd` (Anatel) em `economia`.
- **Armadilhas:** ANTT bloqueia cliente automatizado com WAF; ANTAQ não tem CKAN confirmado ativo; ANVISA tem CSVs de centenas de MB a GB; BCB Pix é agregado (DICT é restrito a participante mTLS).

### CVM
- URL: https://dados.cvm.gov.br/dataset/?page=2 (verificada), repositório https://dados.cvm.gov.br/dados/CIA_ABERTA. Companhias abertas (cadastro, DFP, ITR, FRE, FCA, IPE), fundos (informe diário, carteira CDA), FII/FIDC/FIP, administradores, auditores. CKAN CSV/ZIP, sem chave; ODbL em filtros, confirmar por conjunto. Cruzamento: CNPJ (`CNPJ_CIA`), código CVM, ISIN. FRE traz administradores/acionistas — grafo societário de listadas complementar ao QSA.

### Banco Central
- Catálogo https://dadosabertos.bcb.gov.br/; Olinda (OData) ex. Pix https://olinda.bcb.gov.br/olinda/servico/Pix_DadosAbertos/versao/v1/odata/ e instituições em funcionamento. Pix agregado (chaves, transações por município, fraudes), instituições autorizadas/supervisionadas, IFDATA, PTAX, Focus. Sem chave indicada; ODbL em recursos verificados. Endpoint SGS clássico não confirmado em página oficial nesta pesquisa. Cruzamento: CNPJ da instituição supervisionada, IBGE no Pix por município (a confirmar no dicionário). Pix é agregado, não identifica pagador.

### Agências reguladoras (reguladas por CNPJ)
- ANATEL: prestadoras de telecomunicações em https://www.anatel.gov.br/dadosabertos/paineis_de_dados/outorga_e_licenciamento/prestadoras_servicos_telecomunicacoes.zip — CNPJ/CPF da entidade, Fistel, serviço, processo SEI; base relatada como diária. Não usar conjunto antigo de SCM do dados.gov.br (congelado em 2020 segundo relato).
- ANEEL: https://dadosabertos.aneel.gov.br/ — SIGA/empreendimentos de geração, agentes com CNPJ e percentual de participação, outorgas desde 2015, MMGD, CFURH. CKAN CSV/XML/Parquet; ODbL em listagens. Chaves: CNPJ/CPF do agente (`NumCPFCNPJ`), código CEG do empreendimento.
- ANVISA: https://dados.anvisa.gov.br/dados/ — CSV grandes de medicamentos, produtos, AFE/autorização de funcionamento de empresas, boas práticas, petições, SNGPC. CNPJ quando presente, registro do produto, número da AFE. Arquivos de centenas de MB a GB; validar colunas no CSV real.

### ANTT
- Portal CKAN https://dados.antt.gov.br/ (confirmado em busca; fetch automatizado retornou "Request Rejected" do WAF). Conjuntos por modal: autorizações de passageiros, SIFAMA (autos de infração de trânsito), penalidades ferroviárias, praças e receita de pedágio; notícias de 2026 indicam Sigicor Público (obras em concessões rodoviárias, mensal) e CNSO (30 concessões rodoviárias, 16 ferroviárias). Licença CC BY nos conjuntos filtrados.
- Cruzamento: CNPJ da concessionária/transportadora quando presente, código da concessão, rodovia + km, coordenadas da praça. Nem todo conjunto traz CNPJ; vários são agregados operacionais.

### ANAC e ANTAQ
- ANAC: Registro Aeronáutico Brasileiro (aeronaves), aeródromos públicos/privados (ICAO, coordenadas, pista), movimentação e voos, tarifas, estatísticos desde 2000. CSV/ZIP, sem chave. Chaves: matrícula da aeronave, ICAO, CNPJ/nome da empresa aérea. RAB é o item com maior potencial de cruzamento com proprietário — validar campos públicos atuais antes de prometer. Útil territorialmente (pista privada × CAR/SIGEF/UC).
- ANTAQ: Estatístico Aquaviário — movimentação por porto/TUP, carga/mercadoria (NCM), navegação, atracações, série desde 2010. Painel Qlik; CKAN citado em PDA antigo não verificado como ativo; acesso programático oficial não confirmado. Valor logístico/territorial; CNPJ do operador não confirmado como campo padrão.
