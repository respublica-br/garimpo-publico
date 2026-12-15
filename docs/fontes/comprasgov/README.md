# comprasgov

Pacote Go para a API de Dados Abertos do Compras.gov.br (`dadosabertos.compras.gov.br`): CATMAT, CATSER, Pesquisa de Preço, atas ARP e itens, UASG/Órgão, fornecedores e PGC.

## Estado atual

**Implementado (v0.1).** Pacote Go `github.com/respublica-br/comprasgov` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `SourceRecord`, `[]coleta.Manifest`) em todos os resultados.

- **Fase:** Fases 1–3
- **Stack:** Go (`github.com/respublica-br/comprasgov`)

## O que faz (v0.1)

- **`CATMAT`** (`/modulo-material/4_consultarItemMaterial`): exige filtro por padrão e valida `totalRegistros` / contagem acumulada para detectar filtro ignorado (retorno irrestrito do universo de ~340 mil itens), com opção explícita `AllowUnfiltered`.
- **`CATSER`** (`/modulo-servico/6_consultarItemServico`): consulta paginada do catálogo de serviços por código, hierarquia ou status.
- **`PesquisaPrecos`** (`/modulo-pesquisa-preco/1_consultarMaterial` e `3_consultarServico`): preços praticados por `codigoItemCatalogo` (obrigatório para evitar `404`), com filtros de UF, UASG, município, modalidade, órgão e período.
- **`ARPs` e `ItensARP`** (`/modulo-arp/1_consultarARP` e `2_consultarARPItem`): consulta de atas de registro de preços e seus itens, validando janela de vigência de até 365 dias (`ErrInvalidARPWindow`).
- **`UASGs` e `Orgaos`** (`/modulo-uasg/1_consultarUasg` e `2_consultarOrgao`): exige `StatusUASG` / `StatusOrgao` (`*bool`, ex. `comprasgov.Bool(true)`) para evitar o `404` da API quando omitido.
- **`Fornecedores`** (`/modulo-fornecedor/1_consultarFornecedor`): consulta cadastral por CNPJ/CPF (`niFornecedor`), nome, UF, município ou status.
- **`PGC`** (`/modulo-pgc/1_consultarPgcDetalhe`): consulta itens do Plano de Contratações Anual por órgão, ano (`anoPcaProjetoCompra`), UASG e código de item.

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/comprasgov"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := comprasgov.NewClient(hc)
	ctx := context.Background()

	itens, _, err := client.CATMAT(ctx, comprasgov.CATMATParams{
		CodigoItem: 46736,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("CATMAT itens:", len(itens))

	precos, _, err := client.PesquisaPrecos(ctx, comprasgov.PesquisaPrecosParams{
		Tipo:               comprasgov.TipoMaterial,
		CodigoItemCatalogo: 46736,
		Estado:             "RS",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Preços praticados:", len(precos))
}
```

## O que explicitamente não faz

- Coletar o módulo "Contratações PNCP" (incluindo contratações e atas que o PNCP já expõe) — o dono desses endpoints é o pacote `pncp`, para não haver dupla coleta.
- Usar o antigo Painel de Preços (congelado desde 04/07/2025, Comunicado nº 30/25).
- Classificar itens CATMAT/CATSER (serviço do `garimpo-publico` sobre o catálogo baixado aqui).
- Emitir documento IN 65 (fluxo do `ker-ia`).
- Tratar cadastro de fornecedor como base oficial de sanções (sanções são CEIS/CNEP em `transparencia-cgu`).
- `contratos.comprasnet.gov.br/api` (contratos federais, aditivos, garantias, faturas, ocorrências) ainda não implementado nesta v0.1.

## Relação com o Garimpo Público e o Ker.IA

Fornece catálogo CATMAT/CATSER e séries de preços homologados ao `garimpo-publico` (base para o `ker-ia`).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
