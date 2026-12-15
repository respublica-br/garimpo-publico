# controle

Módulo Go (`github.com/respublica-br/controle`) para órgãos de controle e cadastro organizacional público em três subpacotes separados: `tcu` (jurisprudência e listas de sanções/irregularidades), `pgfn` (Dívida Ativa da União, Previdenciária e FGTS) e `siorg` (estrutura organizacional e de-para SIAFI/UASG/CNPJ/SIORG).

## Estado atual

**Implementado (v0.1).** Módulo Go `github.com/respublica-br/controle` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `SourceRecord`, `coleta.Manifest`) em todos os resultados.

- **Fase:** Fase 5 (Controle, sanção e texto oficial)
- **Stack:** Go (`github.com/respublica-br/controle`)

## Subpacotes

- **`tcu`** (`github.com/respublica-br/controle/tcu`):
  - Streaming dos CSVs anuais de jurisprudência: `StreamAcordaos`, `StreamJurisprudenciaSelecionada`, `StreamSumulas` e `StreamRespostasConsultas` (além de `ParseAcordaos`, `ParseJurisprudenciaSelecionada`, `ParseSumulas` e `ParseRespostasConsultas` para leitura direta de `io.Reader`).
  - Streaming e consulta dos **três cadastros estritamente separados** de sanções/irregularidades, preservando snapshot datado (`SnapshotAt`) e `coleta.Manifest`:
    - `StreamLicitantesInidoneos` / `LicitantesInidoneos` / `ParseLicitantesInidoneos` (`LicitanteInidoneo`, Art. 46 da Lei 8.443/1992).
    - `StreamInabilitados` / `Inabilitados` / `ParseInabilitados` (`Inabilitado`, Art. 60 da Lei 8.443/1992).
    - `StreamContasIrregulares` / `ContasIrregulares` / `ParseContasIrregulares` (`ContaIrregular`, CADIRREG).
- **`pgfn`** (`github.com/respublica-br/controle/pgfn`):
  - Streaming dos pacotes trimestrais (ZIP ou CSV) em `StreamDividaAtiva`, `StreamNaoPrevidenciario`, `StreamPrevidenciario`, `StreamFGTS`, `StreamURL`, além de `ParseCSV` (`io.Reader`) e `ParseZIP` (`io.ReaderAt`).
  - Conversão exata de valores consolidados em centavos (`ValorConsolidadoCents int64`) preservando o texto bruto (`ValorConsolidadoTexto`).
  - Classificação explícita da situação de exigibilidade (`Exigibilidade`: `EXIGIVEL`, `GARANTIDO`, `SUSPENSO`, `PARCELADO`, `EXTINTO`, `DESCONHECIDA`) sem reduzir inscrições garantidas, suspensas ou parceladas a "devedor exigível".
- **`siorg`** (`github.com/respublica-br/controle/siorg`):
  - Cliente REST para `estruturaorganizacional.dados.gov.br/doc/...`: `Unidade`, `EstruturaCompleta`, `EstruturaResumida`, `Orgaos`, `DePara`, `Esferas`, `Poderes`, `TiposUnidade` e `NaturezasJuridicas`, além de `ParseUnidade`, `ParseEstrutura` e `ParseOrgaos` para `io.Reader`.
  - Extração estruturada de `DeParaOrgao` com chaves `SIORG`, `SIAFI`, `UASG`, `UG`, `CNPJ` e datas de vigência.

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/controle/pgfn"
	"github.com/respublica-br/controle/siorg"
	"github.com/respublica-br/controle/tcu"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	// TCU — cadastros separados (Inidôneos, Inabilitados, CADIRREG) e Acórdãos
	tcuClient := tcu.NewClient(hc)
	inidoneos, _, err := tcuClient.LicitantesInidoneos(ctx, tcu.LicitantesInidoneosParams{UF: "SP"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Inidôneos TCU (SP):", len(inidoneos))

	// PGFN — preservando exigibilidade sem tratar toda inscrição como exigível
	pgfnClient := pgfn.NewClient(hc)
	var exigiveis, suspensos int
	_, err = pgfnClient.StreamNaoPrevidenciario(ctx, 2024, 2, func(insc pgfn.Inscricao) error {
		switch insc.Exigibilidade {
		case pgfn.ExigibilidadeExigivel:
			exigiveis++
		case pgfn.ExigibilidadeSuspenso:
			suspensos++
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("PGFN exigíveis=%d suspensos=%d\n", exigiveis, suspensos)

	// SIORG — de-para SIAFI/UASG/CNPJ/SIORG com vigência
	siorgClient := siorg.NewClient(hc)
	dePara, _, err := siorgClient.DePara(ctx, siorg.EstruturaParams{CodigoPoder: "1"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Unidades no de-para SIORG:", len(dePara))
}
```

## O que explicitamente não faz

- Misturar CADIRREG (`ContasIrregulares`), inidôneos (`LicitantesInidoneos`) e inabilitados (`Inabilitados`) em um único cadastro ou tipo genérico.
- Tratar inscrição em dívida ativa PGFN como sinônimo de débito exigível (`ExigibilidadeGarantido`, `ExigibilidadeSuspenso`, `ExigibilidadeParcelado`, `ExigibilidadeExtinto` e `ExigibilidadeDesconhecida` permanecem explicitamente separados de `ExigibilidadeExigivel`).

## Relação com o Garimpo Público e o Ker.IA

Amplia sanções, controle e de-para de órgãos na fase 5 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
