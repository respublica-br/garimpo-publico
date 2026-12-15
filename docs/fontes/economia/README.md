# economia

Pacote Go para séries econômicas brasileiras do Banco Central (BCB SGS) e leitura em streaming de séries em CSV da CVM e do ComexStat, integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) com proveniência auditável (`coleta.Manifest`).

## Estado atual

**Implementado (v0.1).** Módulo Go funcional (`github.com/respublica-br/economia`) construído sobre `github.com/respublica-br/coleta v0.1.0`.

- **Stack:** Go 1.24 (`github.com/respublica-br/economia`)

## O que faz

- **Cliente REST BCB SGS (`api.bcb.gov.br/dados/serie/bcdata.sgs.{codigo}/dados?formato=json`):**
  - `NewClient(httpClient, opts...)` com `WithBaseURL(baseURL)`.
  - Constantes oficiais de séries SGS:
    - **IPCA:** `SerieIPCA` (`433`, variação mensal %) e `SerieIPCA12Meses` (`13522`, acumulado 12 meses %).
    - **SELIC:** `SerieSELIC` (`11`, diária % a.d.), `SerieSELICMeta` (`432`, meta Copom % a.a.), `SerieSELICAnualizada` (`1178`, base 252 % a.a.) e `SerieSELICMensal` (`4390`, acumulada no mês % a.m.).
    - **CDI:** `SerieCDI` (`12`, diária % a.d.), `SerieCDIAnualizada` (`4389`, base 252 % a.a.) e `SerieCDIMensal` (`4391`, acumulada no mês % a.m.).
    - **PTAX / USD:** `SeriePTAX` / `SeriePTAXVenda` (`1`, venda diário) e `SeriePTAXCompra` (`10813`, compra diário).
  - Métodos `Serie`, `IPCA`, `SELIC`, `CDI` e `PTAX`, com suporte a `DataInicial`, `DataFinal`, `Ultimos` e `CacheDays`, retornando `SourceURL` e `coleta.Manifest`.
- **Parser CSV em streaming (CVM e ComexStat):**
  - `NewCSVReader` e `StreamCSV` com detecção automática de delimitador (`;` ou `,`), remoção de UTF-8 BOM, decodificação transparente UTF-8 / Windows-1252 (Latin-1) e busca de colunas insensível a maiúsculas e acentos.
  - `FetchCSV` no `*Client` para download auditável via `coleta.Client` com retorno de `coleta.Manifest`.
  - `StreamCVMCotas` para Informe Diário de fundos da CVM (leiaute legado e RCVM 175).
  - `StreamCVMDemonstrativo` para séries contábeis de DFP/ITR da CVM.
  - `StreamComexStat` para séries de exportação/importação do MDIC ComexStat (NCM, municipal `SH4`/`CO_MUN` e exportações do portal).
  - `StreamSerieCSV` para séries temporais genéricas configuradas por `SerieCSVSpec`.

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/economia"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/economia"))
	if err != nil {
		log.Fatal(err)
	}

	client := economia.NewClient(hc)

	ipca, err := client.IPCA(ctx, economia.SerieQuery{
		DataInicial: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		DataFinal:   time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC),
		CacheDays:   7,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("IPCA pontos=%d SHA-256=%s\n", len(ipca.Pontos), ipca.Manifest.SHA256)
}
```

## O que explicitamente não faz

- Persistência em banco de dados ou resolução de entidades canônicas.
- Usar fontes secundárias não oficiais quando a série oficial do BCB, CVM ou MDIC está disponível.

## Relação com o Garimpo Público e o Ker.IA

Fornece séries econômicas oficiais (inflação, juros, câmbio) e leitura em streaming de dados financeiros e de comércio exterior para o `garimpo-publico` e o `ker-ia`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
