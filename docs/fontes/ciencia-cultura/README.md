# ciencia-cultura

Pacote Go (`package cienciacultura`) para coleta auditável e parsers em streaming de dados abertos brasileiros de ciência e cultura: API REST do **SALIC / Lei Rouanet** (`api.salic.cultura.gov.br/v1`) e conjuntos CSV/ZIP de programas e bolsas da **CAPES** e do **CNPq**, construído sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (v0.1 — SALIC/Lei Rouanet & CAPES/CNPq).** Módulo Go funcional (`github.com/respublica-br/ciencia-cultura`) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), com cache auditável em disco, manifestos SHA-256 (`coleta.Manifest`), paginação automática HAL/offset na API SALIC, parsers CSV/ZIP em streaming (detecção automática de delimitador `;`/`,` e codificação UTF-8/ISO-8859-1/Windows-1252) e valores monetários em centavos exatos (`int64`, sem `float64`).

- **Fase prevista:** Fase 5
- **Stack:** Go 1.24 (`github.com/respublica-br/ciencia-cultura`, `package cienciacultura`)
- **Planejado para fases futuras:** `inpi` (tabelas CSV/ZIP + RPI semanal), `ancine` e `iphan`.

## O que faz

- **Cliente (`coleta`):**
  - `NewClient(httpClient, opts...)` com `WithBaseURL` / `WithSALICBaseURL` (override para testes offline com `httptest`/`coletatest`).
  - Proveniência completa em todos os registros (`Proveniencia` com `Fonte`, `Conjunto`, `Exercicio`, `SourceURL`, `Arquivo` e `*coleta.Manifest`).
- **SALIC / Lei Rouanet (`api.salic.cultura.gov.br/v1`):**
  - `StreamProjetos(ctx, query, fn)`, `Projetos(ctx, query)` e `Projeto(ctx, pronac)` — paginação automática via `_links.next` (HAL string ou `{href}`) com fallback por `offset`/`total`, detecção de ciclo (`ErrPaginationCycle`) e valores monetários (`ValorSolicitadoCents`, `ValorAprovadoCents`, `ValorCaptadoCents`, `ValorProjetoCents`, `ValorPropostaCents`) em `int64`.
  - `StreamIncentivadores(ctx, query, fn)` e `Incentivadores(ctx, query)` — paginação automática e `TotalDoadoCents` em `int64`.
- **CAPES & CNPq (CSV/ZIP em streaming):**
  - `StreamProgramasCAPES(ctx, query, fn)`, `ProgramasCAPES(ctx, query)` e parsers standalone `ParseProgramasCAPESCSV` / `ParseProgramasCAPESZIP`.
  - `StreamBolsas(ctx, query, fn)`, `Bolsas(ctx, query)` e parsers standalone `ParseBolsasCSV` / `ParseBolsasZIP` — preserva `coleta.Manifest`, trata CPFs mascarados (`CPFMascarado`) e normaliza valores pagos em centavos `int64` (`ValorCents`).

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	cienciacultura "github.com/respublica-br/ciencia-cultura"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/ciencia-cultura"))
	if err != nil {
		log.Fatal(err)
	}

	client := cienciacultura.NewClient(hc)

	projetos, err := client.Projetos(ctx, cienciacultura.ProjetosQuery{
		UF:         "SP",
		AnoProjeto: 2024,
		MaxPages:   1,
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, p := range projetos.Projetos {
		fmt.Printf("PRONAC %s (%s): aprovado=%d centavos captado=%d centavos\n",
			p.PRONAC, p.Nome, p.ValorAprovadoCents, p.ValorCaptadoCents)
	}

	bolsas, err := client.Bolsas(ctx, cienciacultura.BolsasQuery{
		URL: "https://dadosabertos.capes.gov.br/dataset/exemplo/bolsas_2024.csv",
		UF:  "SP",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Total bolsas: %d centavos (SHA-256: %s)\n",
		bolsas.TotalValorCents, bolsas.Manifest.SHA256)
}
```

## O que explicitamente não faz

- Coleta em massa do Lattes (não existe oficialmente).
- Prometer cruzamento por CNPJ no INPI antes de confirmar o formato do campo de titular no CSV real.

## Relação com o Garimpo Público e o Ker.IA

Enriquece o grafo empresarial e municipal na fase 5 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
