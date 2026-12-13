# garimpo-publico

Plataforma local em Go (backend + banco, sem interface própria e sem uso de negócio) que consome os pacotes de fonte da org, guarda bruto imutável, limpa, deduplica entidades, cruza dados e expõe API REST e MCP.

## Estado atual

**Planejado — sem código ainda.** Este repositório contém apenas a estrutura inicial, licença e documentação de referência.

- **Fase prevista:** Esqueleto na Fase 0 (junto com `ibge` e `receita-cnpj`)
- **Stack:** Go (`github.com/respublica-br/garimpo-publico`)

## O que vai fazer

- Orquestrar ingestão dos pacotes de fonte com **River** (fila transacional no Postgres).
- Guardar bruto imutável + manifesto de coleta (URL, `fetchedAt`, `sha256`, `ETag`, licença, frequência).
- Tratar staging, tipos certos (dinheiro em centavos inteiros), sentinelas, dedup de publicação e quarentena.
- Executar entity resolution em cascata: chave forte → blocking + scoring determinístico → Ollama só no ambíguo → fila de revisão manual.
- Servir busca (Postgres FTS + `pg_trgm` + `unaccent`), API REST (**chi**) e MCP enxuto (`modelcontextprotocol/go-sdk`).
- Gerir schema e migrações (**pgx + sqlc + goose** embutido), CLI (**cobra**) e Docker Compose (app + `postgis/postgis` + `ollama`).
- Exportar recortes estáticos, Parquet e acervo limpo para datasets das frentes.
- Servir classificação CATMAT/CATSER e acervo legal ancorado (com proveniência anexada por código).

## O que explicitamente não faz

- Interface gráfica própria (o `visualizador` é repositório separado).
- Parsers de fonte (vêm dos pacotes de fonte da org).
- Detecção de anomalia, regras R1–R14, alerta ou veredito de fraude (ficam em `anomalias` / `ker-ia`).
- Geração de documento de licitação, fluxo Lei 14.133 ou assinatura (ficam no `ker-ia`).
- Unir pessoa física por nome ou apresentar match probabilístico como identidade certa.

## Relação com o Garimpo Público e o Ker.IA

Núcleo de dados da organização `respublica-br`. Consome `coleta`, `identificadores`, `ckan` e os pacotes de fonte; é consumido por `ker-ia`, `visualizador`, `anomalias` e agentes via MCP.

## Documentação

- [docs/README.md](docs/README.md)
- [docs/garimpo-publico-arquitetura.md](docs/garimpo-publico-arquitetura.md)
- [docs/garimpo-publico-organizacao.md](docs/garimpo-publico-organizacao.md)
- [docs/garimpo-publico-transparencias-e-existentes-2026-12-11.md](docs/garimpo-publico-transparencias-e-existentes-2026-12-11.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
