# senado

Pacote Go para Dados Abertos do Senado Federal: senadores, mandatos, filiações, matérias, votações e despesas CEAPS.

## Estado atual

**Implementado (`github.com/respublica-br/senado`).** Pacote Go construído sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), com normalização de JSON espelhado de XML (`FlexList[T]`), conversão monetária exata em centavos (`int64`, sem `float64`) e proveniência (`SourceURL` e `coleta.Manifest`) em todos os resultados.

- **Fase:** Fase 2 (Parlamentares e eleições)
- **Stack:** Go 1.24 (`github.com/respublica-br/senado`)

## O que faz

- Consome `legis.senado.leg.br/dadosabertos`:
  - `SenadoresAtuais(ctx)` — `/senador/lista/atual.json`, validando piso mínimo de senadores (padrão `70`) e ausência de duplicatas de `CodigoParlamentar`.
  - `Senador(ctx, codigo, cacheDays)` — `/senador/{codigo}.json`.
  - `Filiacoes(ctx, codigo, cacheDays)` — `/senador/{codigo}/filiacoes.json` (com `FlexList`).
  - `Mandatos(ctx, codigo, cacheDays)` — `/senador/{codigo}/mandatos.json` (com `FlexList` para `Mandato` e `Exercicio`).
  - `Materias(ctx, params)` — `/materia/pesquisa/lista.json` (com `FlexList`).
  - `VotacoesSenador(ctx, codigo, cacheDays)` — `/senador/{codigo}/votacoes.json` (com `FlexList`).
- Consome CEAPS e recursos na API administrativa (`adm.senado.gov.br/adm-dadosabertos/api/v1/senadores`):
  - `DespesasCEAPS(ctx, year)` — `/despesas_ceaps/{year}` (com `HistoricalCacheDays(year)`), validando resposta não-vazia, competência (`ano == year`, `mes` em `1..12`) e convertendo `valorReembolsado` em centavos `int64` preservando estornos negativos.
  - `StreamCEAPSCSV(ctx, csvURL, year, fn)` — parser streaming para CSV anual da CEAPS com `Accept: */*` (evitando HTTP `406`), preservando estornos negativos.
  - `RecursosUtilizados(ctx, codigo, year)` — `/{codigo}/recursos-utilizados?ano={year}`, retornando `Status: CoverageUnavailable` em HTTP `404` (nunca gasto zero).

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/senado"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/senado"))
	if err != nil {
		log.Fatal(err)
	}

	client := senado.NewClient(hc)

	atuais, err := client.SenadoresAtuais(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Senadores em exercício: %d (SHA-256: %s)\n", len(atuais.Senadores), atuais.Manifest.SHA256)

	ceaps, err := client.DespesasCEAPS(ctx, 2024)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Lançamentos CEAPS 2024: %d\n", len(ceaps.Despesas))
}
```

## O que explicitamente não faz

- Tratar `404` de endpoint individualizado como gasto zero.
- Forçar match automático de senador com candidatura TSE (Senado não publica CPF compatível nos endpoints integrados).
- Escrever diretamente em banco de dados.

## Relação com o Garimpo Público e o Ker.IA

Base da fase 2 do `garimpo-publico`. Desenho derivado do coletor em produção do `ArthurWillers/PercursoPublico` (referência histórica de ingestão).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
