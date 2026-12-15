# Fonte — `tribunais-de-contas`

- **Módulo Go:** `github.com/respublica-br/tribunais-de-contas`
- **Critério de ordem:** massa/API primeiro (um conector cobre o estado inteiro).
- **Lacuna estrutural:** não existe esquema nacional único entre os 32 TCs subnacionais.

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
