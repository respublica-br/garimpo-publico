# precos-referencia

Pacote Go de séries oficiais de preços de referência, organizado em subpacotes idiomáticos: `precosreferencia` (dinheiro em centavos e leitor CSV flexível), `anp` (combustível/GLP e revendedores), `bpscmed` (BPS e CMED/Anvisa), `sinapisicro` (SINAPI e SICRO/DNIT), e futuros `fipe` / CONAB-CEASA.

## Estado atual

**Implementado (v0.1).** Módulo Go `github.com/respublica-br/precos-referencia` construído sobre `github.com/respublica-br/coleta` com proveniência (`SourceURL`, `SourceRecord`, `coleta.Manifest`), streaming de CSVs (`,` ou `;`, UTF-8 com/sem BOM ou Latin-1/Windows-1252) e valores monetários em centavos (`int64`, preservando texto bruto quando há fração de centavo).

- **Fase:** Fase 3 (Preço e classificação)
- **Stack:** Go (`github.com/respublica-br/precos-referencia`)

## Subpacotes implementados

- **`precosreferencia`** (pacote raiz):
  - `Money`, `ParseMoney`, `ParseOptionalMoney`, `ParseFloatBR`: parsing exato de valores monetários brasileiros em centavos (`int64`), sem ponto flutuante intermediário, preservando `Raw` e `HasSubCentavos` para preços com fração de centavo (ex.: `5,899`, `0,0145`).
  - `CSVReader`, `NewCSVReader`, `HeaderMap`, `NormalizeHeader`: leitura em streaming com remoção de BOM UTF-8, conversão automática de Latin-1/Windows-1252, detecção de delimitador (`,` ou `;`) e localização de cabeçalho após linhas de preâmbulo.
- **`anp`**:
  - `StreamCSV`, `ParseCSV`, `Client.FetchCSV`, `Client.ParseCSVURL`: streaming da Série Histórica semanal de combustíveis/GLP da ANP.
  - `Client.Revendedores`: consulta à API de revendedores (`revendedoresapi.anp.gov.br/v1/combustivel` e `/v1/glp`) por CNPJ, UF ou município com `WithBaseURL` para testes.
  - **Importante:** preços da ANP são **preços pesquisados comparativos**, **NÃO** tabela-teto legal (ao contrário do PMVG/CMED).
- **`bpscmed`**:
  - `StreamCMEDCSV`, `ParseCMEDCSV`, `Client.FetchCMEDCSV`, `Client.ParseCMEDCSVURL`: tabela CMED/Anvisa (substância, CNPJ, laboratório, código GGREM, registro, EANs, PF, PMC, **PMVG — teto legal de venda ao governo**, CAP, CONFAZ 87, ICMS 0%, lista de concessão, comercialização, tarja; licença `CC-BY`).
  - `StreamBPSCSV`, `ParseBPSCSV`, `Client.FetchBPSCSV`, `Client.ParseBPSCSVURL`: bases CSV compiladas do Banco de Preços em Saúde (código BR/CATMAT, descrição, unidade, genérico, registro Anvisa, compra/inserção, fabricante, fornecedor, instituição, município/UF, modalidade, quantidade, preço unitário em centavos).
- **`sinapisicro`**:
  - `StreamSINAPICSV`, `ParseSINAPICSV`, `Client.FetchSINAPICSV`, `Client.ParseSINAPICSVURL`: séries tabulares do SINAPI (insumos e composições, origem de preço, preço mediano em centavos, UF, mês/ano de referência, regime desonerado vs não-desonerado).
  - `StreamSICROCSV`, `ParseSICROCSV`, `Client.FetchSICROCSV`, `Client.ParseSICROCSVURL`: séries tabulares do SICRO/DNIT (código, descrição, unidade, custo unitário e CHP/CHI em centavos, UF, mês/ano de referência). **Nenhum percentual de BDI é fixado no código.**

## Exemplos de uso

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/precos-referencia/anp"
	"github.com/respublica-br/precos-referencia/bpscmed"
	"github.com/respublica-br/precos-referencia/sinapisicro"
)

func main() {
	// 1) Streaming direto de arquivo local (io.Reader) da CMED:
	f, err := os.Open("TA_PRECO_MEDICAMENTO.csv")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	err = bpscmed.StreamCMEDCSV(f, "file://TA_PRECO_MEDICAMENTO.csv", func(rec bpscmed.CMEDRecord) error {
		if pmvg, ok := rec.PMVGForAliquota("18%"); ok {
			fmt.Printf("%s (%s): PMVG 18%% = %d centavos\n", rec.Produto, rec.CodigoGGREM, pmvg.Centavos)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}

	// 2) Consulta HTTP auditável com coleta.Client (ANP Revendedores e SINAPI):
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	anpClient := anp.NewClient(hc)
	revendedores, manifest, err := anpClient.Revendedores(ctx, anp.RevendedorParams{
		Tipo: anp.TipoCombustivel,
		CNPJ: "12.345.678/0001-90",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Revendedores=%d sha256=%s\n", len(revendedores), manifest.SHA256)

	sinapiClient := sinapisicro.NewClient(hc)
	_, _, err = sinapiClient.FetchSINAPICSV(ctx, "https://exemplo.gov.br/sinapi_pr.csv", sinapisicro.SINAPIDefaults{
		UF:            "PR",
		MesReferencia: 3,
		AnoReferencia: 2026,
		Desonerado:    sinapisicro.Bool(true),
	}, coleta.FetchOptions{}, func(rec sinapisicro.SINAPIRecord) error {
		fmt.Printf("%s: %d centavos (%s)\n", rec.Codigo, rec.PrecoMediano.Centavos, rec.Referencia)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

## O que explicitamente não faz

- Implementar cesta da IN 65, descartes, cálculo de CV ou documento do art. 3º (fluxo do `ker-ia`).
- Tratar ANP como tabela-teto legal (ANP é preço pesquisado comparativo; teto legal é o PMVG/CMED).
- Fixar % de BDI no código.

## Relação com o Garimpo Público e o Ker.IA

Alimenta as séries de preço da fase 3 do `garimpo-publico`, consumidas pelo `ker-ia` (pesquisa de preço) e por `anomalias` (R9, R13).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
