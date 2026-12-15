# lexml

Pacote Go para consulta SRU/XML do LexML Brasil e decomposição estruturada de identificadores URN Lex (`urn:lex:...`).

## Estado atual

**Implementado.** Pacote Go `github.com/respublica-br/lexml` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `coleta.Manifest`) em todas as buscas SRU.

- **Fase:** Fase prevista para ancoragem de citações legais (Ker.IA / Garimpo Público)
- **Stack:** Go (`github.com/respublica-br/lexml`)

## O que faz

- Consulta o endpoint SRU/XML do LexML Brasil (`https://www.lexml.gov.br/busca/SRU`, configurável via `WithBaseURL`) usando `*coleta.Client` para cache com SHA-256, retries e manifestos auditáveis.
- `Client.Search(ctx, SearchParams)` executa `operation=searchRetrieve` (`query`, `startRecord`, `maximumRecords`, `recordSchema`), decodifica `searchRetrieveResponse`, campos Dublin Core (`dc:*`), metadados LexML (`urn`, `tipoDocumento`, `localidade`, `autoridade`) e diagnósticos SRU (`DiagnosticError`), retornando `*SearchResult` com `SourceURL` e `coleta.Manifest`.
- `ParseURN(urn)` (e `Record.ParseURN()`) decompõe URNs LexML (por exemplo, `urn:lex:br:federal:lei:2021-04-01;14133`) em `Country`, `State`, `Municipality`, `Jurisdiction`, `Sphere`, `Authority`, `DocumentType`, `Date`, `Number`, `Version` e `Component`.

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/lexml"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := lexml.NewClient(hc)
	res, err := client.Search(context.Background(), lexml.SearchParams{
		Query:          `titulo = "licitações"`,
		StartRecord:    1,
		MaximumRecords: 10,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Total: %d registros (SHA-256: %s)\n", res.NumberOfRecords, res.Manifest.SHA256)
	for _, rec := range res.Records {
		urn, err := rec.ParseURN()
		if err != nil {
			continue
		}
		fmt.Printf("- %s (%s %s/%s): %s\n", rec.Title, urn.DocumentType, urn.Number, urn.Date, rec.URN)
	}
}
```

## O que explicitamente não faz

- Redigir ou resumir lei com LLM.
- Bloquear citação em edital (responsabilidade do validador do `ker-ia`).
- Baixar texto integral estruturado por artigo do `normas.leg.br` ou ingerir acervos Markdown (`Licitei/leis`, `Licitei/precedentes`) — escopo futuro separado.

## Relação com o Garimpo Público e o Ker.IA

Alimenta o acervo legal indexado no `garimpo-publico`, que o `ker-ia` consulta para ancorar citações legais.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
