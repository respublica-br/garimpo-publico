# tribunais-de-contas

Família de conectores Go para Tribunais de Contas estaduais e municipais com massa/API, um subpacote por tribunal, construída sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) e [`github.com/respublica-br/ckan`](https://github.com/respublica-br/ckan).

## Estado atual

**Implementação inicial (v0.1 — `tces` + `tcers`).** O módulo já fornece tipos explícitos de cobertura por tribunal (`tces`) e o conector CKAN/CSV/ZIP para o TCE-RS (`tcers`). Os demais tribunais viáveis permanecem mapeados no catálogo explícito de cobertura/lacunas.

- **Fase:** Fase 6 (Estados um a um)
- **Stack:** Go 1.24 (`github.com/respublica-br/tribunais-de-contas`)

## Pacotes implementados

- **`tces`** (`github.com/respublica-br/tribunais-de-contas`):
  - Registro explícito de cobertura e limitações por tribunal (`CoverageInfo`, `CoverageStatus`, `ConfidenceLevel`, `AccessMethod`, `Catalog`, `Lookup`, `ByUF`, `Summarize`), evitando qualquer falsa uniformidade nacional.
  - Conversão exata de valores monetários brasileiros em centavos (`ParseCentavos`, `ParseOptionalCentavos`) sem ponto flutuante intermediário.
- **`tcers`** (`github.com/respublica-br/tribunais-de-contas/tcers`):
  - Cliente CKAN para o portal LicitaCon do TCE-RS (`https://dados.tce.rs.gov.br`, com `WithBaseURL`, `WithFetchOptions`, `WithPageSize`, `WithAPIKey`).
  - Busca paginada e sob demanda de datasets de licitações e contratos (`SearchDatasets`, `SearchAllDatasets`, `IterDatasets`, `SearchLicitacoes`, `SearchContratos`, `PackageShow`).
  - Seleção de recursos (`FilterResources`, `FindCSVResources`, `FindLicitacaoResources`, `FindContratoResources`).
  - Parsers CSV e ZIP em streaming (`ParseLicitacoes`, `ParseContratos`, `ParseLicitacoesZIP`, `ParseContratosZIP`, `StreamLicitacoesResource`, `StreamContratosResource`, `StreamLicitacoesDataset`, `StreamContratosDataset`) com normalização UTF-8/Windows-1252, detecção de delimitador, valores em centavos (`int64`) e proveniência (`DatasetID`, `ResourceID`, `SourceURL`, `SourceRecord`, `coleta.Manifest`).

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	tces "github.com/respublica-br/tribunais-de-contas"
	"github.com/respublica-br/tribunais-de-contas/tcers"
)

func main() {
	ctx := context.Background()

	// Consultar explicitamente cobertura e limitações antes de assumir abrangência
	if info, ok := tces.Lookup("TCE-RS"); ok {
		fmt.Printf("%s: status=%s municipios=%d limitacao=%s\n",
			info.Code, info.Status, info.MunicipalityCount, info.Limitation)
	}

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/tces"),
		coleta.WithRateLimit(2, 4),
	)
	if err != nil {
		log.Fatal(err)
	}

	client, err := tcers.NewClient(hc)
	if err != nil {
		log.Fatal(err)
	}

	res, err := client.SearchContratos(ctx, 2024, coleta.FetchOptions{CacheDays: 7})
	if err != nil {
		log.Fatal(err)
	}

	if len(res.Packages) > 0 {
		manifests, err := client.StreamContratosDataset(ctx, res.Packages[0], func(c tcers.Contrato) error {
			fmt.Printf("%s/%d %s R$ %.2f (%s)\n",
				c.NumeroContrato, c.AnoContrato, c.ContratadoNome,
				float64(c.ValorContratoCents)/100.0, c.SourceRecord)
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

- Criar 32 repositórios separados.
- Contornar CAPTCHA, login ou chave discricionária (TCM-BA, TCM-PA, TCE-RO, TCM-GO etc. ficam registrados como lacuna com caminho LAI em `tces.Catalog()`).
- Inventar esquema nacional único onde não existe.

## Relação com o Garimpo Público e o Ker.IA

Cobre a maior fatia possível de despesas/contratos municipais (~3.264–3.581 municípios nos 12 tribunais com nome do recebedor, segundo levantamento documentado em [docs/README.md](docs/README.md)) para o `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
