# camara

Pacote Go para Dados Abertos da Câmara dos Deputados: deputados, mandatos, filiações, CEAP (arquivo anual), proposições e votações.

## Estado atual

**Implementado.** Pacote Go `github.com/respublica-br/camara` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `SourceRecord`, `coleta.Manifest`) em todos os resultados.

- **Fase:** Fase 2 (Parlamentares e eleições)
- **Stack:** Go (`github.com/respublica-br/camara`)

## O que faz

- Pagina `dadosabertos.camara.leg.br/api/v2/deputados` via `links[rel="next"]` com detecção de ciclo, duplicidade de `id` e piso de sanidade (`WithMinDeputados`, padrão 400).
- Coleta perfil detalhado (`Deputado`), histórico (`Historico`) e legislaturas (`Legislatura`, cache de 365 dias), além dos helpers puros `AffiliationsFromHistory` e `MandateFromHistory`.
- Pagina `Proposicoes` e `Votacoes` via `links[rel="next"]` com detecção de ciclo e retorno de `[]coleta.Manifest`.
- Baixa e processa em streaming o arquivo anual da CEAP (`Ano-{ano}.csv.zip`) via `StreamCEAP` / `FetchCEAP`, validando contrato de colunas e competência, gerando ID determinístico (`camara:{ano}:{sha256}:{occ}`), separando linhas sem `ideCadastro` em `CEAPSummary.Unattributed` e preservando valores monetários exatos em `int64` (centavos) + string original para frações de centavo.

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/camara"
	"github.com/respublica-br/coleta"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := camara.NewClient(hc)
	ctx := context.Background()

	deputados, _, err := client.Deputados(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Deputados:", len(deputados))

	summary, err := client.StreamCEAP(ctx, 2024, func(r camara.CEAPRecord) error {
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("CEAP 2024: %d registros atribuídos, %d não atribuídos\n",
		summary.AttributedRecords, summary.Unattributed.Records)
}
```

## O que explicitamente não faz

- Varrer CEAP deputado a deputado no histórico (usar arquivo anual).
- Usar partido anual da CEAP como filiação partidária histórica.
- Deduplicar pessoa com candidatura TSE (isso é entity resolution no `garimpo-publico`).

## Relação com o Garimpo Público e o Ker.IA

Base da fase 2 do `garimpo-publico`. Desenho derivado do coletor em produção do `ArthurWillers/PercursoPublico` (referência histórica de ingestão).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
