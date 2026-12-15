# querido-diario

Pacote Go para a API pública do [Querido Diário](https://queridodiario.ok.org.br) (Open Knowledge Brasil), consultando diários oficiais municipais por código IBGE sobre [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta).

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/querido-diario`, `package queridodiario`) integrado ao `*coleta.Client`, com cache local SHA-256, revalidação condicional (`ETag` / `Last-Modified`), *rate limiting*, paginação automática e preservação de manifestos/proveniência em todas as respostas.

- **Fase:** Fase 5 (Controle, sanção e texto oficial)
- **Stack:** Go 1.24 (`github.com/respublica-br/querido-diario`)

## O que faz

- **Diários Oficiais (`/gazettes`):**
  - `Gazettes(ctx, query)` — busca com filtros (`TerritoryIDs`, `PublishedSince`, `PublishedUntil`, `ScrapedSince`, `ScrapedUntil`, `QueryString`, `ExcerptSize`, `NumberOfExcerpts`, `PreTags`, `PostTags`, `SortBy`, `Offset`, `Size`, `MaxPages`) e paginação automática por `offset`/`size`.
  - `GazettesPage(ctx, query)` — busca uma única página em `Offset` com tamanho `Size`.
  - `IterGazettes(ctx, query)` — iterador preguiçoso (`iter.Seq2[Gazette, error]`) sobre as páginas.
- **Download de textos e arquivos originais:**
  - `DownloadGazetteText(ctx, gazette, opts...)` — baixa o TXT extraído (`txt_url` / `file_raw_txt`) via `*coleta.Client`.
  - `DownloadGazetteFile(ctx, gazette, opts...)` — baixa o arquivo original publicado (`url`, geralmente PDF) via `*coleta.Client`.
  - `DownloadURL(ctx, rawURL, opts...)` — baixa qualquer URL HTTP(S) do diário com cache e manifesto auditável.
- **Municípios (`/cities`):**
  - `Cities(ctx, query...)` — lista municípios indexados, com filtros opcionais `CityName` e `Levels`.
  - `City(ctx, territoryID, opts...)` — consulta metadados e nível de cobertura de um município pelo código IBGE (`/cities/{territory_id}`).
- **Temas e trechos temáticos (`/themes`, `/themed_excerpts`):**
  - `Themes(ctx, opts...)` — lista as categorias temáticas disponíveis.
  - `ThemedExcerpts(ctx, query)` / `ThemedExcerptsPage(ctx, query)` / `IterThemedExcerpts(ctx, query)` — busca trechos classificados por `Theme`, `Subthemes`, `Entities`, territórios e período, com paginação automática.
- **Empresas (`/companies/entities`, `/companies/{cnpj}`):**
  - `CompanyEntities(ctx, query)` e `Company(ctx, cnpj, opts...)` — consulta dados corporativos quando o módulo está habilitado na instância da API (retorna `ErrEndpointUnavailable` em HTTP `404`/`501`).
- **Configuração de cliente:**
  - `NewClient(httpClient, opts...)` com `WithBaseURL` (padrão `https://api.queridodiario.ok.org.br`), `WithPageSize` e `WithFetchOptions`.

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	queridodiario "github.com/respublica-br/querido-diario"
)

func main() {
	ctx := context.Background()

	// Cortesia recomendada pela OKBR: <= 60 req/min (1 req/s) e cache local.
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/querido-diario"),
		coleta.WithRateLimit(1, 5),
	)
	if err != nil {
		log.Fatal(err)
	}

	client := queridodiario.NewClient(hc)

	// Consulta diários de São Paulo (IBGE 3550308) por termo e período.
	res, err := client.Gazettes(ctx, queridodiario.GazettesQuery{
		TerritoryIDs:   []string{"3550308"},
		PublishedSince: "2025-01-01",
		PublishedUntil: "2025-01-31",
		QueryString:    "dispensa de licitação",
		ExcerptSize:    300,
		Size:           20,
		MaxPages:       2,
		CacheDays:      7,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Encontrados %d diários (baixados %d)\n", res.TotalGazettes, len(res.Gazettes))
	for _, g := range res.Gazettes {
		fmt.Printf("- %s (%s): original=%s\n", g.Date, g.TerritoryName, g.URL)
	}

	// Baixa o texto extraído do primeiro diário encontrado (quando disponível).
	if len(res.Gazettes) > 0 && res.Gazettes[0].TextURL() != "" {
		txt, err := client.DownloadGazetteText(ctx, res.Gazettes[0])
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("TXT (%d bytes, SHA-256: %s)\n", len(txt.Body), txt.Manifest.SHA256)
	}
}
```

## O que explicitamente não faz

- Tratar o TXT extraído como fonte primária oficial (sempre confirmar no original em `Gazette.URL`).
- Tratar ausência no Querido Diário como prova de ausência de publicação (cobertura parcial e PDF-imagem/diários fragmentados fora da base).
- Persistir em banco de dados ou executar deduplicação/resolução de entidades.

## Relação com o Garimpo Público e o Ker.IA

Camada documental municipal de descoberta na fase 5 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. Os textos dos diários republicados seguem os Termos de Uso do Querido Diário como informação pública reutilizável sob a LAI (sem caráter oficial), e o material produzido pela OKBR é **CC-BY 4.0**; registre a origem e o link do documento original no manifesto de coleta.
