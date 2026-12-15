# ibge

Pacote Go para APIs oficiais do IBGE: localidades, malhas territoriais, SIDRA (Agregados) e conversão de código IBGE de 7 para 6 dígitos (DATASUS).

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/ibge`) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), preservando proveniência (`SourceURL` e `coleta.Manifest`) em todos os resultados.

- **Fase:** Fase 0 (Fundação)
- **Stack:** Go 1.24 (`github.com/respublica-br/ibge`)

## O que faz

- **Localidades (`/api/v1/localidades`):**
  - `Regioes(ctx)` — `/regioes`
  - `UFs(ctx)` — `/estados`
  - `Municipios(ctx)` — `/municipios`
  - `MunicipiosPorUF(ctx, uf)` — `/estados/{UF}/municipios` (aceita sigla ou código da UF)
  - `Distritos(ctx)` — `/distritos`
- **SIDRA / Agregados (`/api/v3/agregados`):**
  - `SIDRA(ctx, query)` — `/{agregado}/periodos/{periodos}/variaveis/{variavel}?localidades=...`, retornando valores achatados (`SIDRAValor`) com metadados da consulta (`Agregado`, `VariavelID`, `Variavel`, `Unidade`, `Periodo`, `NivelID`, `Nivel`, `LocalidadeID`, `LocalidadeNome`, `Classificacoes`) preservados junto do valor.
- **Malhas territoriais (`/api/v3/malhas`):**
  - `Malha(ctx, query)` — `/{escopo}/{codigo}` em GeoJSON (`MalhaGeoJSON`), TopoJSON (`MalhaTopoJSON`) ou SVG (`MalhaSVG`).
- **De-para territorial:**
  - `IBGE7To6(code7)` (e `Municipio.Codigo6()`) para conversão do código IBGE de 7 dígitos para o código de 6 dígitos usado pelo DATASUS.
- **Configuração de cliente:**
  - `NewClient(httpClient, opts...)` com `WithLocalidadesBaseURL`, `WithSIDRABaseURL` e `WithMalhasBaseURL`.

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/ibge"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/ibge"))
	if err != nil {
		log.Fatal(err)
	}

	client := ibge.NewClient(hc)

	ufs, err := client.UFs(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("UFs: %d (SHA-256: %s)\n", len(ufs.UFs), ufs.Manifest.SHA256)

	sidra, err := client.SIDRA(ctx, ibge.SIDRAQuery{
		Agregado:    "4714",
		Variavel:    "9324",
		Periodos:    "2022",
		Nivel:       "N6",
		Localidades: "3550308",
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, v := range sidra.Valores {
		fmt.Printf("%s (%s): %s\n", v.LocalidadeNome, v.Periodo, v.Valor)
	}
}
```

## O que explicitamente não faz

- Armazenar em banco Postgres ou resolver entidades canônicas.
- Endereços do CNEFE (dado de endereço; fica no pacote `cep`, que consome o CNEFE com fonte IBGE).

## Relação com o Garimpo Público e o Ker.IA

Espinha dorsal territorial da fase 0 do `garimpo-publico`. O código IBGE de 7 dígitos é a segunda chave mais forte de cruzamento depois do CNPJ.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
