# Especificação — `identificadores`

## Papel na organização

Biblioteca Go pequena e estável (`github.com/respublica-br/identificadores`) com tipos normalizados e regras próprias sobre identificadores brasileiros.

## Dependência prevista

- **`paemuri/brdoc` v5** (MPL-2.0, copyleft por arquivo — usar sem modificar): validação de CPF, CNPJ numérico e alfanumérico, CEP/UF, telefone/DDD, placa Mercosul, título, CNH, PIS, RENAVAM, IE por UF, CNJ, chave NF-e, boleto e Pix.

## Chaves e armadilhas conhecidas

- **CNPJ:** completo (14) e raiz (8) ligando matriz, filiais e sócios PJ (relato de 2026: sócio PJ pode vir só com a raiz de 8).
- **CPF:** frequentemente vem mascarado (`***123456**`) ou como sentinela (`-4` no TSE). CPF ausente, mascarado, inválido ou conflitante **impede união automática**. Nunca inventar nem completar máscara.
- **Código IBGE:** 7 dígitos é a espinha dorsal territorial; atenção a sistemas que usam código próprio (RFB, TSE) ou 6 dígitos (DATASUS). Os de-para vivem no pacote `ibge` e nos pacotes de fonte, não aqui.
- **Nome:** nunca é chave de junção sozinho; normalização serve apenas para blocking/busca.
- **CNJ:** número único de 20 dígitos.

## Referências

- Arquitetura completa: [`garimpo-publico/docs/garimpo-publico-arquitetura.md`](https://github.com/respublica-br/garimpo-publico/blob/master/docs/garimpo-publico-arquitetura.md) (§3 e §4)
