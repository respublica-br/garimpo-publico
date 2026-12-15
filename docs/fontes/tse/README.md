# tse

Pacote Go para pacotes de Dados Abertos do TSE (CDN): `consulta_cand`, bens, prestação de contas, resultados, eleitorado e de-para de município TSE × IBGE.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/tse`) integrado ao `github.com/respublica-br/coleta`.

- **Fase:** Fase 2 (Parlamentares e eleições)
- **Stack:** Go (`github.com/respublica-br/tse`)

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/tse"
)

func main() {
	hc, err := coleta.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	client := tse.NewClient(hc)

	err = client.StreamCandidatos(context.Background(), 2022, func(c tse.Candidato) error {
		fmt.Printf("%s (%s/%s) - %s\n", c.NomeUrna, c.Partido, c.UF, c.Resultado)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## O que faz

- Baixar/ler pacotes ZIP do CDN do TSE (`cdn.tse.jus.br/estatistica/sead/odsele/...`) em streaming (incluindo leitura por HTTP Range do diretório central quando possível).
- Buscar fotos oficiais de candidaturas (`PhotosURL`, `StreamPhotos`, `FetchPhotos`) a partir de `foto_cand{ano}_{UF}_div.zip` por HTTP Range (com fallback sem Range), validando tamanho, CRC32 e assinatura JPEG.
- Parsear CSV Latin-1 `;` aceitando aliases de coluna que variam entre anos.
- Tratar sentinelas (`#NULO`, `#NE`, `-1`, `-3`, `-4`) na borda.
- Separar receitas/despesas de campanha (nunca misturar com cota parlamentar).

## O que explicitamente não faz

- Usar a API não documentada do DivulgaCandContas como fonte principal de ingestão.
- Unir candidato a parlamentar por nome (match probabilístico fica no `garimpo-publico`).
- Tratar pacote não publicado no CDN como zero.

## Relação com o Garimpo Público e o Ker.IA

Base da fase 2 do `garimpo-publico`. Desenho derivado do coletor em produção do `ArthurWillers/PercursoPublico` (referência histórica de ingestão).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
