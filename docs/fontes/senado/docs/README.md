# Fonte — `senado`

- **Módulo Go:** `github.com/respublica-br/senado`
- **Pegadinhas:** JSON espelha árvore XML (normalizar objeto vs. array sempre); CSV da CEAPS retorna `406` se baixar com `Accept: application/json`; `valorReembolsado` tem negativos (estornos); `404` individual significa indisponível, nunca zero; sem CPF compatível.

### Senado Federal — Dados Abertos
- URL: https://legis.senado.leg.br/dadosabertos (verificada por busca). API administrativa: `https://adm.senado.gov.br/adm-dadosabertos`.
- O que tem: senadores e mandatos (titular/suplente, afastamentos), comissões, matérias/processos (autoria, relatoria, tramitação), votações de plenário e comissão com voto nominal, sessões, discursos, legislação promulgada (URN Lex), orçamento do Congresso. Na administrativa: despesas CEAPS, auxílio-moradia, escritórios, servidores e remunerações, contratos e licitações do Senado.
- Acesso: API REST, XML por padrão e JSON com sufixo `.json` ou `Accept: application/json`. CEAPS também como arquivo anual CSV e via API administrativa (relatado `/api/v1/senadores/despesas_ceaps/{ano}`). Sem chave. Frequência/licença não declaradas.
- Cruzamento: `CodigoParlamentar` é a chave interna. CEAPS traz fornecedor com `cnpjCpf` — senador → empresa. CPF do senador não confirmado; match com candidatura tende a ser nome completo + UF + partido + data de nascimento. Município fraco (UF + naturalidade em texto). Norma por URN Lex.
- Prática: JSON espelha a árvore XML (item único vira objeto, vários viram array — normalizar sempre). Seguir redirects 301/302 para arquivos estáticos. CSV da CEAPS relatado com erro 406 se baixar com `Accept: application/json`. `valorReembolsado` inclui lançamentos negativos (estornos).
