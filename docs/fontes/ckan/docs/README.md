# Especificação — `ckan`

## Papel na organização

Cliente Go reutilizável (`github.com/respublica-br/ckan`) para a API padrão do CKAN, construído sobre `github.com/respublica-br/coleta`.

## Endpoints alvo

- `package_search` / `package_list`
- `package_show`
- `resource_show`
- `datastore_search` (quando o portal habilita)
- Download de arquivos de recurso com manifesto via `coleta`.

## Armadilhas conhecidas

- Nem todo portal CKAN brasileiro segue exatamente o mesmo comportamento (ex.: `dados.gov.br` expõe API pública própria `GET /api/publico/conjuntos-dados`, não necessariamente CKAN clássico).
- Em TCEs como o TCE-RS, há fragmentação em milhares de conjuntos por órgão — paginação e respeito a rate limit são obrigatórios.
- Licenças e metadados de atualização variam por conjunto dentro do mesmo portal; registrar por recurso na coleta.

## Referências

- Arquitetura: [`garimpo-publico/docs/garimpo-publico-arquitetura.md`](https://github.com/respublica-br/garimpo-publico/blob/master/docs/garimpo-publico-arquitetura.md)
- Transparências subnacionais: [`garimpo-publico/docs/garimpo-publico-transparencias-e-existentes-2026-12-11.md`](https://github.com/respublica-br/garimpo-publico/blob/master/docs/garimpo-publico-transparencias-e-existentes-2026-12-11.md)
