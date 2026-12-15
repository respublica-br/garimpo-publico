# coleta

Cliente HTTP auditável e utilidades de coleta compartilhadas por todos os pacotes de fonte da organização `respublica-br`.

## Estado atual

**Implementado (v0.1)** — pacote Go `github.com/respublica-br/coleta` com cliente HTTP auditável, cache local com manifesto SHA-256, suporte a HTTP Range (`Head`, `RangeGet`, `RangeStream`), revalidação condicional e helpers de teste em `coletatest`.

- **Fase:** Base
- **Stack:** Go (`github.com/respublica-br/coleta`, `golang.org/x/time/rate`)

## Uso mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
)

func main() {
	client, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/coleta"),
		coleta.WithRateLimit(5, 1),
		coleta.WithLicense("Dados Abertos"),
		coleta.WithFrequency("daily"),
	)
	if err != nil {
		log.Fatal(err)
	}

	var payload map[string]any
	manifest, err := client.GetJSON(
		context.Background(),
		"https://dadosabertos.camara.leg.br/api/v2/deputados",
		coleta.FetchOptions{CacheDays: 1},
		&payload,
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("coletado em %s (sha256=%s)\n", manifest.FetchedAt, manifest.SHA256)
}
```

## O que faz

- Cache local por hash de URL com manifesto (`fetchedAt`, `sha256`, `ETag`, `Last-Modified`, status HTTP, licença e frequência declaradas).
- Revalidação condicional e modos offline/resume preservando o horário efetivo da coleta.
- Retry com espera crescente respeitando `429`/`Retry-After`, `408`, `5xx` e falhas de conexão.
- Rate limit por fonte (`golang.org/x/time/rate`).
- Checksum (SHA-256) e tipos compartilhados de proveniência e contrato de fonte.
- Helpers de teste com fixture gravada da fonte (resposta real reduzida).

## O que explicitamente não faz

- Parser de fonte específica (cada fonte tem seu próprio pacote).
- Banco de dados, fila de jobs ou orquestração de ingestão (isso é do `garimpo-publico`).
- Entidade canônica, deduplicação ou cruzamento.
- Ocultar falha de rede/HTTP como resposta vazia.

## Relação com o Garimpo Público e o Ker.IA

Base usada por todos os pacotes de fonte e pelo `garimpo-publico`. O desenho parte da experiência prática do cliente HTTP auditável do `PercursoPublico` (`pipeline/http.py`).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
