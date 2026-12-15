# educacao

Pacote Go (`package educacao`) para coleta em streaming e normalização de dados abertos de educação do **INEP** (Censo Escolar — escolas e matrículas por município IBGE) e do **FNDE** (repasses **PNAE**, **PNATE** e **PDDE**), construído sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (v0.1 — INEP Censo Escolar & FNDE PNAE/PNATE/PDDE).** Módulo Go funcional (`github.com/respublica-br/educacao`) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), com cache auditável em disco, manifestos SHA-256 (`coleta.Manifest`), parsers CSV/ZIP em streaming (`;` com detecção automática UTF-8/ISO-8859-1/Windows-1252) e valores monetários do FNDE em centavos exatos (`int64`, sem `float64`).

- **Fase prevista:** Fase 4 (Perfil municipal nacional)
- **Stack:** Go 1.24 (`github.com/respublica-br/educacao`, `package educacao`)
- **Planejado para fases futuras:** IDEB, ENEM e conjuntos adicionais do FUNDEB.

## O que faz

- **Configuração de cliente (`coleta`):**
  - `NewClient(httpClient, opts...)` com `WithBaseURL` (override unificado para testes com `httptest`/`coletatest`), `WithINEPBaseURL` e `WithFNDEBaseURL`.
  - Cache auditável e proveniência completa (`Proveniencia` com `Fonte`, `Conjunto`, `Exercicio`, `SourceURL`, `Arquivo` e `*coleta.Manifest`).
- **INEP — Censo Escolar:**
  - `StreamCensoEscolar(ctx, query, fn)` e `CensoEscolar(ctx, query)` — streaming de ZIP/CSV com filtros por `CodigoIBGE`, `UF` e `ApenasAtivas`.
  - `CensoEscolarPorMunicipio(ctx, query)` — agregação em streaming de escolas, dependências administrativas, localização (urbana/rural), matrículas por etapa (`Infantil`, `Fundamental`, `Medio`, `Profissional`, `EJA`, `Especial`), docentes e turmas por município IBGE.
  - Parsers standalone `ParseCensoEscolarCSV`, `ParseCensoEscolarZIP` e `AggregateCensoPorMunicipio`.
- **FNDE — Repasses (PNAE, PNATE, PDDE):**
  - `StreamFNDERepasses(ctx, query, fn)` e `FNDERepasses(ctx, query)` — streaming de CSV/ZIP com filtros por `CodigoIBGE`, `UF` e `CNPJ`, preservando valores em centavos exatos (`ValorCents`, `ValorCusteioCents`, `ValorCapitalCents` em `int64`) e `ValorRaw`.
  - `FNDERepassesPorMunicipio(ctx, query)` — agregação municipal de repasses, centavos totais e CNPJs de entidades executoras/unidades executoras.
  - Parsers standalone `ParseFNDERepassesCSV`, `ParseFNDERepassesZIP` e `AggregateFNDERepassesPorMunicipio`.

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/educacao"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/educacao"))
	if err != nil {
		log.Fatal(err)
	}

	client := educacao.NewClient(hc)

	censo, err := client.CensoEscolarPorMunicipio(ctx, educacao.CensoQuery{
		Ano:        2024,
		CodigoIBGE: "3550308",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, m := range censo.Municipios {
		fmt.Printf("%s (%s): %d escolas, %d matrículas\n",
			m.Municipio, m.CodigoIBGE, m.TotalEscolas, m.Matriculas.Total)
	}

	pnae, err := client.FNDERepassesPorMunicipio(ctx, educacao.FNDEQuery{
		Programa:   educacao.ProgramaPNAE,
		Ano:        2024,
		CodigoIBGE: "3550308",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("PNAE total: %d centavos (SHA-256: %s)\n",
		pnae.TotalValorCents, pnae.Manifest.SHA256)
}
```

## O que explicitamente não faz

- Prometer cruzamento aluno–escola onde a LGPD removeu o código da escola (ex.: edições recentes do ENEM).
- Tratar repasse FNDE como base de compras da merenda por fornecedor.
- Fluxo de chamada pública PNAE (isso é do `ker-ia`).

## Relação com o Garimpo Público e o Ker.IA

Compõe o perfil municipal nacional da fase 4 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
