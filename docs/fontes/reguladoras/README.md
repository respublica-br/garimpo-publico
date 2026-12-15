# reguladoras

Módulo Go (`github.com/respublica-br/reguladoras`, `package reguladoras`) com catálogo explícito de agências reguladoras federais, cliente unificado com descoberta via CKAN sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) e [`github.com/respublica-br/ckan`](https://github.com/respublica-br/ckan), e parsers CSV/ZIP em streaming para outorgas, sanções e tarifas preservando agência, CNPJ, ato e proveniência.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/reguladoras`) integrado ao `coleta` e `ckan`, com cache SHA-256, revalidação condicional (`ETag`/`Last-Modified`), rate limit, retry e registro completo de proveniência (`Provenance` e `coleta.Manifest`).

- **Fase:** Fase 5 (Controle, sanção e texto oficial)
- **Stack:** Go 1.24 (`github.com/respublica-br/reguladoras`)

## O que faz

- **Catálogo explícito de agências reguladoras (`catalog.go`):**
  - Cobre as 9 agências reguladoras federais mapeadas: `ANEEL`, `ANATEL`, `ANS`, `ANVISA`, `ANP`, `ANTT`, `ANTAQ`, `ANAC` e `ANA`.
  - Funções `Catalog()`, `LookupAgency(code)`, `ParseAgencyCode(raw)` e `CKANAgencies()` com metadados explícitos de portal, suporte CKAN (`SupportsCKAN`), método de acesso (`AccessCKAN`, `AccessBulkDownload`, `AccessPanelOnly`), proteção por WAF (`WAFProtected` na ANTT), licença declarada, módulo correlato (`saude`, `precos-referencia`) e limitações operacionais.
- **Cliente unificado e descoberta via CKAN (`client.go`):**
  - `NewClient(coletaClient, opts...)` com `WithBaseURL`, `WithAgencyBaseURL`, `WithAPIKey`, `WithFetchOptions` e `WithPageSize`.
  - Descoberta via CKAN v3 (`DiscoverDatasets`, `IterDatasets`, `PackageShow`, `CKANClient`) com classificação heurística de recursos (`InferRecordKind` para `KindOutorga`, `KindSancao` e `KindTarifa`) e seleção de arquivos tabulares (`FilterResources`, `FindCSVResources`).
  - Download e streaming integrado de recursos CKAN ou URLs diretas (`OpenResource`, `DownloadResource`, `StreamOutorgasResource`, `StreamSancoesResource`, `StreamTarifasResource`, `StreamOutorgasURL`, `StreamSancoesURL`, `StreamTarifasURL`).
- **Parsers CSV/ZIP em streaming (`csv.go`):**
  - `ParseOutorgas`, `ParseSancoes`, `ParseTarifas` (`io.Reader`) e `ParseOutorgasZIP`, `ParseSancoesZIP`, `ParseTarifasZIP` (`io.ReaderAt`).
  - Normalização de stream linha a linha (remoção de BOM UTF-8, NUL bytes e conversão automática de Windows-1252/Latin-1 para UTF-8), detecção automática de delimitador (`;`, `,`, `\t`, `|`) e mapeamento de aliases de cabeçalho.
  - Preservação de agência (`Agency`), `CNPJ` (normalizado em 14 dígitos), `CNPJRaw`, `CPFCNPJ`, `Ato` (incluindo composição de `TipoAto` + `NumeroAto`), `DataAto`, `Processo`, valores exatos em centavos (`ValorMultaCents`, `ValorTarifaCents` via `ParseCentavos`) e `Provenance` (`DatasetID`, `ResourceID`, `SourceURL`, `SourceRecord`, `RowNumber`, `FetchedAt`, `Manifest`).

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/reguladoras"
)

func main() {
	ctx := context.Background()

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/reguladoras"),
		coleta.WithRateLimit(2, 4),
	)
	if err != nil {
		log.Fatal(err)
	}

	client, err := reguladoras.NewClient(hc)
	if err != nil {
		log.Fatal(err)
	}

	// Descoberta via CKAN (ex.: ANEEL)
	disc, err := client.DiscoverDatasets(ctx, reguladoras.ANEEL, reguladoras.DiscoveryParams{
		Kind: reguladoras.KindOutorga,
		Rows: 10,
	})
	if err != nil {
		log.Fatal(err)
	}

	if len(disc.Resources) > 0 {
		manifest, err := client.StreamOutorgasResource(ctx, reguladoras.ANEEL, disc.Resources[0].Resource, func(o reguladoras.Outorga) error {
			fmt.Printf("[%s] %s (%s) — %s (%s)\n",
				o.Agency, o.CNPJ, o.RazaoSocial, o.Ato, o.Provenance.SourceRecord)
			return nil
		}, coleta.FetchOptions{CacheDays: 7})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("SHA-256:", manifest.SHA256)
	}
}
```

## O que explicitamente não faz

- Contornar o WAF da ANTT ou automação de painéis Qlik sem API oficial (ex.: ANTAQ).
- Duplicar conectores específicos já alocados por função de dado em outros repositórios (séries de preços da `anp` em `precos-referencia`, dados assistenciais da `ans` em `saude`, telefonia `ddd` em `economia`).
- Persistência em banco ou resolução canônica de grafos societários.

## Relação com o Garimpo Público e o Ker.IA

Enriquece o grafo empresarial por CNPJ com outorgas, sanções e tarifas regulatórias na fase 5 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
