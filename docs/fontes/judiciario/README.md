# judiciario

Pacote Go de dados abertos do Judiciário brasileiro, com cliente para a API Pública do DataJud (CNJ) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta) e [`github.com/respublica-br/identificadores`](https://github.com/respublica-br/identificadores).

## Estado atual

**Implementado (DataJud / CNJ).** O módulo `github.com/respublica-br/judiciario` (`package judiciario`) implementa o cliente DataJud/CNJ com proveniência em `coleta.Manifest` e validação de números CNJ. Conectores adicionais para `stj` (CKAN) e `stf` (Corte Aberta) permanecem planejados para etapas futuras.

- **Fase:** Fase 7 (Território e judiciário)
- **Stack:** Go 1.24 (`github.com/respublica-br/judiciario`)

## O que faz

- **Consulta à API Pública do DataJud (`POST /api_publica_{tribunal}/_search`):**
  - `NewClient(httpClient, opts...)` com `WithBaseURL` (padrão `https://api-publica.datajud.cnj.jus.br`), `WithAPIKey` (`Authorization: APIKey ...`), `WithHTTPClient`, `WithPageSize`, `WithMaxAttempts`, `WithBaseDelay`, `WithMaxDelay`, `WithFetchOptions` e `WithClock`.
  - `SearchByCNJ(ctx, tribunal, numeroCNJ)` — valida e normaliza o número CNJ via `identificadores.ParseCNJ` e retorna `*Processo` + `coleta.Manifest` (ou `ErrProcessoNotFound` quando não há ocorrências).
  - `SearchPage(ctx, params)` — executa uma página de busca por número CNJ, `ClasseCodigo`/`ClasseNome`, `AssuntoCodigo`/`AssuntoNome`, `OrgaoJulgadorCodigo`, `Grau`, intervalos de `dataAjuizamento` / `dataHoraUltimaAtualizacao`, `MatchAll` ou `RawQuery`.
  - `Search(ctx, params)` e `IterSearch(ctx, params)` — paginação automática via `search_after` com detecção de ciclo (`ErrPaginationCycle`) e registro de manifestos em `*coleta.Client`.
- **Metadados retornados:** número do processo, tribunal, grau, nível de sigilo, datas de ajuizamento e última atualização, classe, sistema, formato, órgão julgador (com `codigoMunicipioIBGE`), assuntos e movimentações TPU (`Movimento` com `ComplementosTabelados`).

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/judiciario"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/judiciario"))
	if err != nil {
		log.Fatal(err)
	}

	client := judiciario.NewClient(
		hc,
		judiciario.WithAPIKey(os.Getenv("DATAJUD_API_KEY")),
	)

	proc, manifest, err := client.SearchByCNJ(
		context.Background(),
		"trf1",
		"1001051-87.2025.4.01.3201",
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%s — %s (%d movimentos, SHA-256: %s)\n",
		proc.NumeroProcesso, proc.Tribunal, len(proc.Movimentos), manifest.SHA256)
}
```

## O que explicitamente não faz

- Extrair ou inferir nomes de partes ou advogados do DataJud (a API pública não expõe esses dados).
- Uso comercial vedado pelos termos do DataJud.
- Conectores `stj` (CKAN) e `stf` (Corte Aberta) — ainda não implementados neste módulo.

## Relação com o Garimpo Público e o Ker.IA

Fase 7 do `garimpo-publico`: processo como esqueleto cruzável por número CNJ quando outra fonte o cita.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
