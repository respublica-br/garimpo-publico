# garimpo-publico

Plataforma local em Go **autocontida em um único repositório**: todos os pacotes de fontes públicas da organização `respublica-br` foram integrados em `internal/fontes/<nome>` (ex.: `internal/fontes/coleta/coletatest`, `internal/fontes/controle/tcu`), sem dependências `github.com/respublica-br/*` no `go.mod`. A documentação de cada fonte migrada fica em `docs/fontes/<nome>/`. O `go.mod`/`go.sum` só traz dependências externas (chi, pgx, goose, cobra, brdoc, x/text, x/time). Layout: `cmd/garimpo` (CLI) + `internal/` (plataforma e fontes).

Armazena dados públicos no PostgreSQL (`PostGIS` + `pgvector` + `pg_trgm` + `unaccent`), executa enriquecimento com IA local via **Ollama**, expõe API REST e oferece um **painel web operacional simples** em `/ui`.

## O que já está implementado (Fase 0 + Painel Operacional + IA Local)

- **Banco único vitaminado (`PostgreSQL 17` + `PostGIS` + `pgvector` + `pg_trgm` + `unaccent`):**
  - Migrações SQL embutidas via `goose` (`internal/db/migrations/00001_init.sql`).
  - Tabelas para `coletas` (com duração, registros lidos/gravados, SHA-256, ETag, licença), `ia_execucoes` (tokens, latência, `tok/s`, taxa de JSON válido), `ufs`, `municipios`, `empresas`, `estabelecimentos`, `socios`, `pessoas`, `pessoa_vinculos`, `revisao_matches`, `catalogo_compras` (CATMAT/CATSER), `contratacoes_pncp`, `itens_pncp`, `sancoes` e `acervo_legal`.
- **IA local via Ollama (`internal/ollama`):**
  - Geração estruturada (`format: json`) e embeddings (`bge-m3`), gravando automaticamente tokens, latência e `tok/s` em `ia_execucoes`.
- **Entity Resolution em cascata (`internal/er`):**
  - Chave forte (CPF validado via `identificadores`) -> veto por fonte primária -> score determinístico -> Ollama apenas na zona cinza -> fila humana em `revisao_matches`.
- **Classificador CATMAT/CATSER estilo Licitei (`internal/classificador`):**
  - Cascata léxica (`pg_trgm` + `unaccent`) -> reranking via Ollama apenas nos casos ambíguos, travado aos códigos oficiais recuperados (nunca inventa código).
- **Ingestores integrados (`internal/ingest`):**
  - `ibge`, `cgu-sancoes` (CEIS/CNEP em streaming sem chave), `catmat`, `catser`, `pncp` e `receita-cnpj`.
- **Visualizador e Painel Web Local (`/ui`, `internal/web` + `internal/server`):**
  - Interface server-side embutida no próprio binário Go (absorvendo o antigo repositório `visualizador`, zero dependências JS externas):
    - `/ui`: Painel operacional com KPIs, gráficos SVG de tokens/dia e volume do banco.
    - `/ui/pessoas` e `/ui/pessoas/{casa}/{id}`: Catálogo de parlamentares com foto/iniciais, filtros, dossiê completo com evolução anual de gastos (SVG), top fornecedores clicáveis, despesas por categoria, candidaturas TSE e extrato.
    - `/ui/empresas` e `/ui/empresas/{doc}`: Dossiê cruzado por CNPJ/raiz (RFB, QSA preservando CPF mascarado, sanções CEIS/CNEP/TCU e recebimentos parlamentares).
    - `/ui/licitacoes` e `/ui/licitacoes/{controle}`: Licitações homologadas do PNCP com todos os itens separados e classificação CATMAT/CATSER.
    - `/ui/coletas`: 3 pipelines rápidos, conectores individuais, progresso ao vivo e reset seguro do banco.
    - `/ui/revisao`: Fila humana de Entity Resolution.

## Aproveitamento do ecossistema `Licitei`

- `Licitei/catmat-catser-benchmark` (CC BY 4.0) como régua de avaliação do classificador em cascata.
- `Licitei/leis` (MIT) e `Licitei/precedentes` como referência para ingestão no `acervo_legal`.
- `Licitei/dados-publicos-mcp` (MIT) como referência de mapeamento de endpoints e validação local (sem dependência de runtime Bun/TypeScript).

## Como rodar

### Opção 1: Docker Compose (Postgres + PostGIS + pgvector + Ollama + Garimpo)

```bash
cp .env.example .env
docker compose up -d --build
# Baixar modelos locais no Ollama (primeira vez):
docker compose exec ollama ollama pull qwen2.5:7b
docker compose exec ollama ollama pull bge-m3
```

Acesse o painel em `http://localhost:8080/ui`.

### Opção 2: Local (Go + Postgres + Ollama da máquina)

```bash
cp .env.example .env
go run ./cmd/garimpo migrate
go run ./cmd/garimpo ingest ibge
go run ./cmd/garimpo serve
```

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
