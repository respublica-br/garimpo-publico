# tesouro-siconfi

Pacote Go (`package siconfi`) para a API REST de Dados Abertos do SICONFI (`apidatalake.tesouro.gov.br/ords/siconfi/tt`) construído sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (v0.1 — API REST SICONFI).** Pacote Go funcional (`github.com/respublica-br/tesouro-siconfi`) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), com cache auditável, manifestos SHA-256 (`coleta.Manifest`), paginação automática via `offset`/`hasMore` e preservação numérica exata (`Valor` em centavos `int64` ou string decimal original para percentuais/subcentavos).

- **Stack:** Go 1.24 (`github.com/respublica-br/tesouro-siconfi`, `package siconfi`)
- **Planejado para fases futuras:** conjuntos CKAN do Tesouro Transparente (transferências constitucionais, emendas, CAUC, UGs SIAFI) e subpacote `capag`.

## O que faz

- **Configuração de cliente:**
  - `NewClient(httpClient, opts...)` com `WithBaseURL` (útil para testes com `httptest`/`coletatest`) e `WithMaxPages`.
- **Cadastro e entregas:**
  - `Entes(ctx)` / `EntesWithQuery(ctx, query)` — `GET /entes` (todos os entes federativos com `cod_ibge`, esfera, UF, população e CNPJ).
  - `ExtratoEntregas(ctx, query)` — `GET /extrato_entregas` (histórico de envios e homologações por `id_ente` e `an_referencia`).
- **Demonstrativos fiscais e contábeis:**
  - `RREO(ctx, query)` — `GET /rreo` (Relatório Resumido da Execução Orçamentária, bimestres `1..6`).
  - `RGF(ctx, query)` — `GET /rgf` (Relatório de Gestão Fiscal, periodicidade `Q`/`S` e poder `E`/`L`/`J`/`M`/`D`).
  - `DCA(ctx, query)` — `GET /dca` (Declaração de Contas Anuais).
- **Matriz de Saldos Contábeis (MSC):**
  - `MSC(ctx, query)` — `GET /msc_patrimonial` (`MSCPatrimonial`, classes `1..4`), `GET /msc_orcamentaria` (`MSCOrcamentaria`, classes `5..6`) e `GET /msc_controle` (`MSCControle`, classes `7..8`).
- **Precisão numérica (`Valor`):**
  - Valores monetários exatos até duas casas decimais são convertidos para `int64` em centavos (`Valor.Cents`, `Valor.ExactCents == true`) sem uso de `float64`.
  - Valores decimais com mais de duas casas (como percentuais de LRF no RREO/RGF) ou acima da faixa `int64` preservam a string original em `Valor.Raw` (`Valor.ExactCents == false`, `Valor.Valid == true`).

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	siconfi "github.com/respublica-br/tesouro-siconfi"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/siconfi"),
		coleta.WithRateLimit(1, 1), // política recomendada pela STN: 1 req/s
	)
	if err != nil {
		log.Fatal(err)
	}

	client := siconfi.NewClient(hc)

	rreo, err := client.RREO(ctx, siconfi.RREOQuery{
		AnoExercicio: 2024,
		Periodo:      6,
		Anexo:        "RREO-Anexo 01",
		IDEnte:       "3550308",
	})
	if err != nil {
		log.Fatal(err)
	}

	for _, item := range rreo.Items {
		if cents, ok := item.Valor.Int64Cents(); ok {
			fmt.Printf("%s (%s): %d centavos\n", item.Conta, item.Coluna, cents)
		} else if item.Valor.Valid {
			fmt.Printf("%s (%s): %s\n", item.Conta, item.Coluna, item.Valor.Raw)
		}
	}

	msc, err := client.MSC(ctx, siconfi.MSCQuery{
		Natureza:      siconfi.MSCPatrimonial,
		IDEnte:        "3550308",
		AnoReferencia: 2024,
		MesReferencia: 12,
		ClasseConta:   1,
		IDTV:          "ending_balance",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Linhas MSC patrimonial: %d (%d páginas)\n", len(msc.Items), len(msc.Manifests))
}
```

## O que explicitamente não faz

- Substituir despesa por credor (SICONFI é contábil/agregado).
- Tratar nota CAPAG como definitiva sem data e sem o aviso oficial do Tesouro.

## Relação com o Garimpo Público e o Ker.IA

Fornece contexto fiscal municipal comparável no país inteiro para a fase 4 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
