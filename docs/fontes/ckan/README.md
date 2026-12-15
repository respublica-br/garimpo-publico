# ckan

Cliente CKAN v3 genérico em Go sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) (`package_search`, `package_show`, `package_list`, `resource_show`, `organization_list`, `organization_show`, `datastore_search`, download e leitura de recursos com manifesto).

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/ckan`) integrado ao `coleta`, preservando proveniência (`SourceURL` e `coleta.Manifest`), cache local SHA-256, revalidação condicional (`ETag`/`Last-Modified`), rate limit e retry.

- **Fase:** Fase 1–2
- **Stack:** Go 1.24 (`github.com/respublica-br/ckan`)

## O que faz

- **Construção e normalização de URL:**
  - `New(coletaClient, baseURL, opts...)` — aceita URL raiz do portal, `/api/3` ou `/api/3/action`, normalizando automaticamente para `/api/3/action`.
  - Opções: `WithAPIKey(token)` (envia `Authorization` na API e apenas em downloads da mesma origem), `WithFetchOptions(opts)` e `WithPageSize(n)`.
- **Tratamento de envelope CKAN:**
  - Decodifica `Envelope[T]` (`help`, `success`, `result`, `error`) e retorna `*APIError` tipado quando `success == false` (incluindo respostas HTTP 4xx com envelope CKAN, preservando `*coleta.HTTPError` via `Unwrap()` e `IsNotFound(err)`).
- **Conjuntos e metadados:**
  - `PackageSearch(ctx, params)` — suporta `q`, `fq`, `rows`, `start`, `sort`, `include_private`, `facet.field` e `facet.limit`.
  - `SearchAllPackages(ctx, params)` e `IterPackages(ctx, params)` — paginação automática completa ou sob demanda (`iter.Seq2[Package, error]`).
  - `PackageShow(ctx, idOrName)` — retorna `*Package` com `Resources`, `Organization`, `Tags` e `Extras`.
  - `PackageList(ctx)` — lista identificadores de conjuntos.
- **Recursos e arquivos:**
  - `ResourceShow(ctx, id)` — retorna metadados de um recurso (`*Resource`).
  - `DownloadResource(ctx, res)` — baixa o recurso via `coleta.Client.Get` (cache, checksum, manifesto, retry).
  - `OpenResource(ctx, res)` — delega ao `DownloadResource` e retorna `(io.ReadCloser, coleta.Manifest, error)`.
- **Organizações:**
  - `OrganizationList(ctx)` — consulta `organization_list?all_fields=true` (com fallback para portais que retornam apenas slugs).
  - `OrganizationShow(ctx, idOrName)` — retorna detalhes de uma organização (`*Organization`).
- **DataStore:**
  - `DatastoreSearch(ctx, params)` — suporta `resource_id`, `q`, `filters`, `limit`, `offset`, `fields`, `sort` e `distinct`, retornando `Fields`, `Records` (`[]map[string]any`), `Total` e paginação (`HasNext`, `NextParams`).
  - `DatastoreSearchAll(ctx, params)` e `IterDatastoreRecords(ctx, params)` — paginação automática completa ou streaming (`iter.Seq2[map[string]any, error]`).

## Exemplo de uso

```go
package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"log"

	"github.com/respublica-br/ckan"
	"github.com/respublica-br/coleta"
)

func main() {
	ctx := context.Background()

	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/ckan"),
		coleta.WithRateLimit(2, 4),
	)
	if err != nil {
		log.Fatal(err)
	}

	client, err := ckan.New(hc, "https://dadosabertos.tce.rs.gov.br")
	if err != nil {
		log.Fatal(err)
	}

	search, err := client.PackageSearch(ctx, ckan.PackageSearchParams{
		Q:    "receitas",
		FQ:   "res_format:CSV",
		Rows: 10,
		Sort: "metadata_modified desc",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Encontrados: %d conjuntos\n", search.Count)

	if len(search.Results) > 0 && len(search.Results[0].Resources) > 0 {
		res := search.Results[0].Resources[0]
		rc, manifest, err := client.OpenResource(ctx, res, coleta.FetchOptions{
			CacheDays: 7,
			License:   search.Results[0].LicenseID,
		})
		if err != nil {
			log.Fatal(err)
		}
		defer rc.Close()

		rows, err := csv.NewReader(rc).ReadAll()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Linhas lidas: %d (SHA-256: %s)\n", len(rows), manifest.SHA256)
	}

	// Consulta paginada no DataStore quando datastore_active == true
	for rec, err := range client.IterDatastoreRecords(ctx, ckan.DatastoreSearchParams{
		ResourceID: "resource-id",
		Filters:    map[string]any{"exercicio": 2025},
		Limit:      100,
	}) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(rec)
	}
}
```

## O que explicitamente não faz

- Mapeamento de conjuntos ou schemas de um portal específico (fica em `transparencia-estadual`, `tribunais-de-contas`, `saude`, `reguladoras`, `ambiente` etc.).
- Ingestão, banco ou normalização canônica.

## Relação com o Garimpo Público e o Ker.IA

Consumido pelos pacotes que acessam portais CKAN: transparências estaduais (BA, SC, ES, MG), TCEs com CKAN (ex.: TCE-RS, TCE-ES), DATASUS, CVM, ANEEL, IBAMA, ONS, STJ, INSS, CAPES, SENATRAN.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original e deve ser registrada no manifesto de coleta.
