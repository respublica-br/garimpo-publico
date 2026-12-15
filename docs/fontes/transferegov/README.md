# transferegov

Pacote Go para a API pública do Transferegov (`https://api-publica.transferegov.gestao.gov.br/`): transferências especiais (emendas Pix), gestão de parcerias, transferências discricionárias e legais (convênios e contratos de repasse), fundo a fundo e termos de execução descentralizada (TED).

## Estado atual

**Implementado (v0.1).** Pacote Go `github.com/respublica-br/transferegov` construído sobre `github.com/respublica-br/coleta`, com validação local de filtros, valores monetários em centavos inteiros (`int64`), proveniência (`SourceURL`, `SourceRecord`, `coleta.Manifest`) e cobertura explícita (`Coverage`, `ErrPartialCoverage`).

- **Fase:** Fase 1 (Dinheiro federal por CNPJ)
- **Stack:** Go (`github.com/respublica-br/transferegov`)

## O que faz

- **Convênios e instrumentos (`/discricionarias` e `/parcerias`):** `Instrumentos` / `StreamInstrumentos`, `InstrumentoPorNumero`, `Propostas` / `StreamPropostas`, `Parcerias` / `StreamParcerias`, `PropostasParcerias` / `StreamPropostasParcerias`.
- **Transferências Especiais — Emendas Pix (`/especiais`):** `ProgramasEspeciais` / `StreamProgramasEspeciais`, `PlanosAcaoEspeciais` / `StreamPlanosAcaoEspeciais`, `PlanoAcaoEspecialPorID`, `EmendasEspeciais` / `StreamEmendasEspeciais`.
- **Empenhos e repasses (`/especiais` e `/discricionarias`):** `EmpenhosEspeciais` / `StreamEmpenhosEspeciais`, `RepassesEspeciais` / `StreamRepassesEspeciais`, `EmpenhosInstrumento` / `StreamEmpenhosInstrumento`, `DesembolsosInstrumento` / `StreamDesembolsosInstrumento`.
- **Fundo a Fundo e TED (`/fundoafundo` e `/ted`):** `PlanosAcaoFundoAFundo` / `StreamPlanosAcaoFundoAFundo` e `TermosExecucaoDescentralizada` / `StreamTermosExecucaoDescentralizada`, usando paginação padrão de 1.000 linhas (200 nos demais módulos).
- **Consulta genérica validada:** `QueryModule` / `StreamModule` com `ModuleRequest` e `AllowedFilters` para outros endpoints dos cinco módulos.
- **Proteções e auditoria:**
  - Validação local de filtros (`CNPJ`, `CodigoIBGE`, `UF`, `Ano`, intervalos de data e allowlist de filtros) antes de qualquer chamada HTTP (`ErrUnknownFilter`, `ErrInvalidParams`, `ErrInvalidDateRange`).
  - Bloqueio padrão contra varredura sem filtro (`AllowUnfiltered` opcional) e detecção de full-table dump (`WithMaxResults` / `ErrUnfilteredDump`).
  - Rejeição explícita do host legado PostgREST (`api.transferegov.gestao.gov.br` -> `ErrDeprecatedHost`).
  - Valores monetários exatos em `Money.Cents` (`int64`, centavos sem `float64`) aceitando números JSON, strings BR (`"1.234,56"`, `"R$ 2.500,00"`) e strings decimais.
  - Preservação de `coleta.Manifest` por página, tratamento de HTTP `204 No Content`, rejeição de HTML com `200 OK` (`coleta.ErrUnexpectedHTML`) e cobertura explícita (`Coverage.Complete`, `Coverage.Partial`, `*PartialCoverageError`).

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/transferegov"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := transferegov.NewClient(hc)
	ctx := context.Background()

	// Convênios / instrumentos por CNPJ convenente
	inst, err := client.Instrumentos(ctx, transferegov.InstrumentosParams{
		CNPJ: "00.394.494/0001-36",
		Ano:  2025,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Instrumentos: %d (complete=%v, manifests=%d)\n",
		len(inst.Instrumentos), inst.Complete, len(inst.Manifests))

	// Streaming de planos de ação de Emendas Pix por município IBGE
	cov, err := client.StreamPlanosAcaoEspeciais(ctx, transferegov.PlanosAcaoParams{
		CodigoIBGE: "3550308",
		Ano:        2025,
	}, func(pa transferegov.PlanoAcao) error {
		fmt.Printf("%s: R$ %s (%d centavos)\n",
			pa.CodigoPlanoAcao, pa.ValorTotal.String(), pa.ValorTotal.Cents)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Planos processados: %d (parcial=%v)\n", cov.Retrieved, cov.Partial)
}
```

## O que explicitamente não faz

- Usar o host antigo PostgREST (`api.transferegov.gestao.gov.br`, aposentadoria anunciada para 2026-08-31).
- Banco de dados ou cruzamento com despesas municipais (isso é do `garimpo-publico`).

## Relação com o Garimpo Público e o Ker.IA

Alimenta a fase 1 do `garimpo-publico` ligando convênios, parcerias, TED, fundo a fundo e emendas especiais (Pix) a CNPJ convenente/beneficiário e código IBGE.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
