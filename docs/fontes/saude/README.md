# saude

Módulo Go (`github.com/respublica-br/saude`, `package saude`) para fontes públicas de saúde sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (v0.1 — DATASUS/CNES):** cliente REST para a API OpenDataSUS (`apidadosabertos.saude.gov.br`) e parser CSV em streaming para bases tabulares do DATASUS/CNES, com preservação de código IBGE de 6/7 dígitos e proveniência via `coleta.Manifest`.

- **Stack:** Go 1.24 (`github.com/respublica-br/saude`)
- **Planejado para etapas futuras:** subpacote/conectores específicos da ANS (operadoras de planos de saúde, beneficiários, NIP e lista de autuadas).

## O que faz

- **Cliente OpenDataSUS / CNES (`Client`):**
  - `NewClient(httpClient, opts...)` com `WithBaseURL(...)` (para testes offline com `httptest`/`coletatest`) e `WithPageSize(...)`.
  - `Estabelecimentos`, `EstabelecimentosPorMunicipio` e `EstabelecimentosPorUF` em `/cnes/estabelecimentos` com paginação automática (`limit`/`offset`).
  - `EstabelecimentoPorCNES` em `/cnes/estabelecimentos/{codigo_cnes}`.
  - `FetchEstabelecimentosCSV` integrando download cacheado/auditável via `coleta.Client` ao parser CSV em streaming.
- **Parser CSV em streaming (`CSVReader`, `StreamEstabelecimentosCSV`):**
  - Leitura linha a linha em memória constante, com detecção automática de delimitador (`;` ou `,`) e `WithDelimiter(...)`.
  - Remoção de BOM UTF-8 e decodificação automática de Latin-1 / Windows-1252 para UTF-8.
  - Mapeamento de colunas de dumps clássicos do DATASUS (`CO_CNES`, `CO_MUNICIPIO_GESTOR`/`CODUFMUN`, `CO_UF`, `NU_CNPJ_MANTENEDORA`, `NO_FANTASIA`) e CSVs do OpenDataSUS (`codigo_cnes`, `codigo_municipio`, `codigo_uf`, `numero_cnpj`).
- **IBGE 6/7 dígitos e proveniência:**
  - `NormalizeIBGE` e `IBGE7To6` preservam `CodigoIBGE6` e `CodigoIBGE7` sem inventar dígito verificador quando a fonte informa apenas 6 dígitos.
  - `NormalizeUF` aceita sigla (`"SP"`) ou código IBGE (`"35"`), e `NormalizeCNES` normaliza códigos CNES para 7 dígitos.
  - `coleta.Manifest`, `SourceURL` e `SourceRecord` preservados em resultados da API e em cada registro emitido pelo parser CSV.

## Uso rápido

```go
hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/saude"))
if err != nil {
	log.Fatal(err)
}

client := saude.NewClient(hc)

// Consulta paginada por município (aceita IBGE 6 ou 7 dígitos; envia 6 dígitos ao OpenDataSUS)
res, err := client.EstabelecimentosPorMunicipio(ctx, "3550308", coleta.FetchOptions{
	CacheDays: 7,
})

// Parser CSV em streaming com proveniência coleta.Manifest
err = saude.StreamEstabelecimentosCSV(ctx, csvReader, &manifest, func(est saude.Estabelecimento) error {
	fmt.Println(est.CodigoCNES, est.CodigoIBGE6, est.CodigoIBGE7, est.NomeFantasia)
	return nil
})
```

## Testes

Todos os testes rodam 100% offline usando `httptest` e `coleta/coletatest`:

```bash
GOWORK=off go test -count=1 -race ./...
GOWORK=off go vet ./...
```

## O que explicitamente não faz

- Cruzar microdados anonimizados por paciente.
- Incluir FNDE (mora em `educacao`).
- BPS/CMED (moram em `precos-referencia`).

## Relação com o Garimpo Público e o Ker.IA

Compõe o perfil municipal nacional da fase 4 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
