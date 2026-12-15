# Fonte — `tesouro-siconfi`

- **Módulo Go:** `github.com/respublica-br/tesouro-siconfi`
- **Chaves:** código IBGE (`id_ente`), UG SIAFI.
- **Nota CAPAG:** arquivos oficiais no CKAN (`capag-municipios` XLSX, `capag-estados` CSV). Sempre gravar como foto quadrimestral datada — o próprio Tesouro avisa que não vincula posição definitiva para operação de crédito.

### Emendas parlamentares (Tesouro Transparente)
- URL: https://www.tesourotransparente.gov.br/ckan/dataset/emendas-parlamentares-individuais-e-de-bancada (aberta). CSV único de repasses de emendas individuais e de bancada desde jan/2015, atualização mensal. Autor e ente beneficiário são o eixo; nomes exatos dos campos (código do parlamentar? IBGE do município?) não confirmados — verificar nos metadados. Execução completa (empenho/pagamento/favorecido) fica no Portal da Transparência e no Transferegov.

### Tesouro Transparente / SICONFI / SIAFI
- CKAN do Tesouro (CAUC, transferências constitucionais, emendas, restos a pagar, UGs do SIAFI, dívida, SADIPEM); APIs citadas: SICONFI `https://apidatalake.tesouro.gov.br/docs/siconfi/` (base `https://apidatalake.tesouro.gov.br/ords/siconfi/tt`) e Transferências Constitucionais. Sem chave indicada. Licença ODbL aparece em filtros CKAN, confirmar por conjunto.
- Cruzamento: código IBGE do ente (`id_ente`), UG SIAFI, tipo de transferência (FPM, FPE, FUNDEB). SIAFI documento a documento não é aberto aqui; detalhe público é via Portal da Transparência.

### SICONFI — contas de todos os entes
- API citada `https://apidatalake.tesouro.gov.br/ords/siconfi/tt`, docs https://apidatalake.tesouro.gov.br/docs/siconfi/ (não abertas diretamente na pesquisa; amplamente referenciadas). RREO (bimestral), RGF (quadrimestral), DCA (anual), Matriz de Saldos Contábeis (mensal), extrato de entregas, tabela de entes, transferências constitucionais. Sem chave segundo descrições.
- Cruzamento: código IBGE do ente (`id_ente`), exercício, período, anexo, conta/rubrica. Melhor fonte nacional comparável de contas municipais/estaduais, mas agregada/contábil: sem contrato, fornecedor ou empenho individual. Serve para contexto fiscal, limites da LRF, pessoal, saúde/educação. Municípios pequenos podem ter periodicidade simplificada, atrasos e retificações.
