# pncp

Pacote Go para a API pública do PNCP (Portal Nacional de Contratações Públicas): contratações, itens, resultados, atas, contratos, arquivos e PCA.

## Estado atual

**Implementado (v0.1).** Pacote Go `github.com/respublica-br/pncp` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `SourceRecord`, `coleta.Manifest`) em todos os resultados.

- **Fase:** Fase 1 (Dinheiro federal por CNPJ)
- **Stack:** Go (`github.com/respublica-br/pncp`)

## O que faz

- Consulta contratações por data de publicação (`ContratacoesPorPublicacao`, `GET /api/consulta/v1/contratacoes/publicacao`), por atualização (`ContratacoesPorAtualizacao`, `GET /api/consulta/v1/contratacoes/atualizacao`) e por chave individual (`Contratacao`, `GET /api/consulta/v1/orgaos/{cnpj}/compras/{ano}/{sequencial}`).
- Pagina itens (`Itens`, `GET /api/pncp/v1/orgaos/{cnpj}/compras/{ano}/{sequencial}/itens`) explicitamente com `tamanhoPagina=500` (evitando o corte silencioso de 10 itens), valida a contagem contra `/itens/quantidade`, retenta `403`/`404` intermitentes e sinaliza cobertura parcial explícita (`Partial: true` + `PartialCoverageError` / `ErrPartialCoverage` / `ErrItemCountMismatch`) sem nunca retornar `"sem itens"` silencioso.
- Consulta resultados por item (`Resultados`), arquivos/documentos (`Arquivos`), atas de registro de preços (`Atas`), contratos (`Contratos`) e Planos de Contratações Anuais (`PCA`, `/pca/` e `/pca/usuario`).
- Trata HTTP `204 No Content` como lista vazia legítima (`NoContent: true`, sem erro) e preserva `coleta.Manifest` em todos os resultados.
- Rejeita payloads HTML com status `200` (`coleta.ErrUnexpectedHTML`).

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/pncp"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := pncp.NewClient(hc)
	ctx := context.Background()

	res, err := client.ContratacoesPorPublicacao(ctx, pncp.ContratacoesParams{
		DataInicial:                 "2025-01-01",
		DataFinal:                   "2025-01-07",
		CodigoModalidadeContratacao: 6, // Pregão Eletrônico
		UF:                          "DF",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Contratações: %d (manifests: %d)\n", len(res.Contratacoes), len(res.Manifests))

	if len(res.Contratacoes) > 0 {
		ref, err := res.Contratacoes[0].Ref()
		if err != nil {
			log.Fatal(err)
		}
		itens, err := client.Itens(ctx, ref, pncp.ItensParams{})
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Itens: %d (parcial=%v)\n", len(itens.Itens), itens.Partial)
	}
}
```

## O que explicitamente não faz

- Busca textual (`/api/search/`) — prevista para versão futura; hit textual nunca substitui baixar e conferir o documento.
- Deduplicar republicações entre portais (ex.: `[Portal de Compras Públicas]`) — isso é do `garimpo-publico`.
- Detectar anomalias (R1–R14) — isso é do `anomalias`/`ker-ia`.
- Enviar/publicar licitações no PNCP.

## Relação com o Garimpo Público e o Ker.IA

Principal fonte de licitações da fase 1 do `garimpo-publico`, consumida indiretamente pelo `ker-ia` e pelo `anomalias`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
