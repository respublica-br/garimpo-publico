# transparencia-estadual

Conectores Go para portais de transparência de executivos estaduais mapeados explicitamente por UF (`StateCoverage`), com cliente CKAN v3 unificado e streaming CSV/ZIP de despesas e contratos em centavos (`int64`) sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) e [`github.com/respublica-br/ckan`](https://github.com/respublica-br/ckan).

## Estado atual

**Implementação inicial (`package transparenciaestadual`).** O módulo fornece:

- **Catálogo explícito de cobertura por UF (`StateCoverage`):**
  - Registra mecanismo de acesso (`CKAN`, `API`, `BULK_DOWNLOAD`, `UNMAPPED`), status (`COMPLETE`, `PARTIAL`, `UNAVAILABLE`), confiança, domínios temáticos, limitações conhecidas e caminhos LAI para todas as 27 UFs, sem presumir cobertura nacional uniforme.
  - UFs com portal CKAN configuradas no cliente unificado: **BA**, **SC**, **ES** e **MG**.
  - Portais com acesso próprio ou escopo específico permanecem documentados explicitamente com suas lacunas (ex.: **SE** com API JSON própria, **RS** com portal próprio em `transparencia.rs.gov.br`, **RJ** com CKAN focado em preços de licitação/ARP sob licença PDDL, **SP** e **PR** com portais próprios pendentes de mapeamento).
- **Cliente CKAN unificado (`Client`):**
  - Construção via `NewClient` ou `NewClientForUF` com `WithBaseURL`, `WithUF`, `WithAPIKey`, `WithFetchOptions` e `WithPageSize`.
  - Listagem e busca paginada de conjuntos (`ListDatasets`, `SearchDatasets`, `SearchAllDatasets`, `IterDatasets`, `SearchDespesas`, `SearchContratos`, `PackageShow`).
  - Seleção de recursos (`FilterResources`, `FindCSVResources`, `FindDespesaResources`, `FindContratoResources`).
- **Streaming CSV/ZIP com valores em centavos e proveniência:**
  - `StreamDespesasResource`, `StreamDespesasDataset`, `ParseDespesas`, `ParseDespesasZIP` (`Despesa`).
  - `StreamContratosResource`, `StreamContratosDataset`, `ParseContratos`, `ParseContratosZIP` (`Contrato`).
  - Conversão monetária exata para `int64` em centavos (`ParseCentavos`, `ParseOptionalCentavos`), normalização UTF-8/Windows-1252, detecção de delimitador (`;`, `,`, `|`), preservação de colunas não mapeadas em `Extras` e rastreamento completo (`UF`, `DatasetID`, `ResourceID`, `ResourceName`, `SourceURL`, `SourceRecord`, `RowNumber`, `coleta.Manifest`).

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	transparenciaestadual "github.com/respublica-br/transparencia-estadual"
)

func main() {
	ctx := context.Background()

	// Consultar explicitamente cobertura e limitações antes de assumir abrangência
	if cov, ok := transparenciaestadual.Lookup("BA"); ok {
		fmt.Printf("%s (%s): status=%s access=%s limitacao=%s\n",
			cov.UF, cov.Name, cov.Status, cov.AccessMethod, cov.Limitation)
	}

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/transparencia-estadual"),
		coleta.WithRateLimit(2, 4),
	)
	if err != nil {
		log.Fatal(err)
	}

	client, err := transparenciaestadual.NewClientForUF(hc, "BA")
	if err != nil {
		log.Fatal(err)
	}

	res, err := client.SearchDespesas(ctx, 2024, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		log.Fatal(err)
	}

	if len(res.Packages) > 0 {
		manifests, err := client.StreamDespesasDataset(ctx, res.Packages[0], func(d transparenciaestadual.Despesa) error {
			fmt.Printf("%s %s %s pago=%d centavos (%s)\n",
				d.UF, d.NumeroEmpenho, d.FavorecidoNome, d.ValorPagoCents, d.SourceRecord)
			return nil
		})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Arquivos processados: %d\n", len(manifests))
	}
}
```

## O que explicitamente não faz

- Criar um repositório por estado.
- Despesa municipal (pertence a `tribunais-de-contas` e `transparencia-municipal`).
- Fingir esquema ou cobertura nacional uniforme onde cada UF publica formatos e campos distintos.

## Relação com o Garimpo Público e o Ker.IA

Expande a cobertura estadual na fase 6 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
