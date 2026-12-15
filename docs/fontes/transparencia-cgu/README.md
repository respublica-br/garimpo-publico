# transparencia-cgu

Pacote Go para o Portal da Transparência da CGU: downloads em massa de sanções (CEIS, CNEP, CEPIM, CEAF, acordos de leniência) e API REST autenticada (sanções, contratos, convênios, emendas parlamentares, despesas SIAFI e servidores).

## Estado atual

**Implementado (v0.1).** Pacote Go `github.com/respublica-br/transparencia-cgu` (`package transparenciacgu`) construído sobre `github.com/respublica-br/coleta` com cache auditável, manifestos SHA-256 (`coleta.Manifest`), `User-Agent` identificado (mitigação de bloqueios WAF) e valores monetários parseados em centavos (`int64`) sem ponto flutuante.

- **Fase:** Fase 1 (Dinheiro federal por CNPJ)
- **Stack:** Go (`github.com/respublica-br/transparencia-cgu`)

## O que faz

### 1. Download em massa de sanções (sem API key, CSV/ZIP em streaming)
- `StreamCEIS`, `StreamCNEP`, `StreamCEPIM`, `StreamCEAF` e `StreamAcordosLeniencia`: baixam e decodificam ZIPs/CSVs (`;` + Windows-1252 ou UTF-8 com/sem BOM) em streaming linha a linha.
- Preservam `SnapshotDate` (`YYYY-MM-DD`, via `SnapshotOptions.Date`, prefixo do arquivo no ZIP, `Last-Modified` ou relógio do cliente), `SourceURL`, `SourceFile`, `Raw` (mapa bruto de colunas) e `coleta.Manifest`.
- Mantêm CPF mascarado exatamente como publicado (ex.: CEAF) e extraem `ValorMulta` em centavos (`Money.Cents`) no CNEP.

### 2. API REST (`api.portaldatransparencia.gov.br/api-de-dados`)
- Exige `WithAPIKey(...)` (retorna `ErrMissingAPIKey` antes de qualquer requisição quando ausente) e envia os headers `chave-api-dados` e `User-Agent`.
- Paginação automática (`pagina=1,2,...`, com suporte a `MaxPages` e tratamento de `204 No Content` / lista vazia):
  - **Sanções:** `CEIS`, `CNEP`, `CEPIM`, `CEAF`.
  - **Contratos:** `Contratos`, `ContratosPorCPFCNPJ`, `ContratoPorID`.
  - **Convênios:** `Convenios`, `ConveniosPorNumero`, `ConvenioPorID`.
  - **Emendas Parlamentares:** `Emendas`.
  - **Despesas SIAFI:** `DespesasPorFavorecido`, `DespesasDocumentos`, `DespesaDocumentoPorCodigo`.
  - **Servidores:** `Servidores`, `ServidoresRemuneracao`.
- Valores monetários em centavos (`Money.Cents` + `Money.Raw` + `Money.Valid`) a partir de strings BR (`"1.234,56"`) ou números JSON.
- Trata HTTP `401`/`403`/`429`/`404` via `*coleta.HTTPError` (com helpers `IsUnauthorized`, `IsForbidden`, `IsRateLimited`, `IsNotFound`) e rejeita payloads HTML com status `200` (`coleta.ErrUnexpectedHTML`).

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/respublica-br/coleta"
	transparenciacgu "github.com/respublica-br/transparencia-cgu"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	// 1. Download em massa de sanções (sem API key)
	bulkClient := transparenciacgu.New(
		hc,
		transparenciacgu.WithUserAgent("meu-projeto/1.0 (+contato@exemplo.org)"),
	)
	ctx := context.Background()

	meta, err := bulkClient.StreamCEIS(ctx, transparenciacgu.SnapshotOptions{}, func(rec transparenciacgu.CEISRecord) error {
		_ = rec.SnapshotDate // "YYYY-MM-DD"
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("CEIS snapshot %s: %d registros (sha256=%s)\n", meta.SnapshotDate, meta.RowCount, meta.Manifest.SHA256)

	// 2. API REST autenticada
	apiClient := transparenciacgu.New(
		hc,
		transparenciacgu.WithAPIKey(os.Getenv("CGU_API_KEY")),
		transparenciacgu.WithUserAgent("meu-projeto/1.0 (+contato@exemplo.org)"),
	)

	contratos, err := apiClient.ContratosPorCPFCNPJ(ctx, transparenciacgu.ContratosCPFCNPJParams{
		CPFCNPJ:  "12.345.678/0001-90",
		MaxPages: 2,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Contratos encontrados: %d\n", len(contratos.Items))
}
```

## O que explicitamente não faz

- Cruzar sanção com contrato/fornecedor (responsabilidade do `garimpo-publico`).
- Emitir alerta ou veredito de impedimento (responsabilidade de `anomalias`/`ker-ia`).

## Relação com o Garimpo Público e o Ker.IA

Fonte federal mais transversal da fase 1 do `garimpo-publico`, ligando CNPJ a despesas, contratos e sanções.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
