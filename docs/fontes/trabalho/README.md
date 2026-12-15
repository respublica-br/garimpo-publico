# trabalho

Módulo Go (`github.com/respublica-br/trabalho`, `package trabalho`) construído sobre `github.com/respublica-br/coleta` para coleta auditável e parsing em streaming de dados públicos do trabalho:

- **Cadastro de Empregadores ("Lista Suja" do trabalho análogo à escravidão) e CEAC** (Portaria Interministerial nº 18/2024), preservando snapshot datado (`SnapshotAt`), `Cadastro` (`CadastroPrincipal` e `CadastroCEAC` estritamente separados), `CNPJCPF`, `Empregador`, `UF`, `Municipio`, `TrabalhadoresEnvolvidos` e proveniência (`coleta.Manifest`, `SourceURL`, `SourceRecord`).
- **Séries tabulares do Novo CAGED**: admissões, desligamentos e saldo por competência (`YYYY-MM`), município IBGE (`MunicipioIBGE`), UF e CNAE (`CNAE`).

## Estado atual

**Implementado (v0.1).** Módulo Go `github.com/respublica-br/trabalho` (`package trabalho`) sobre `github.com/respublica-br/coleta v0.1.0`, com parser em streaming para CSV/TSV (UTF-8, BOM e Windows-1252/Latin-1), ZIP e JSON, além de cliente HTTP auditável com cache SHA-256 e `WithBaseURL` para testes offline.

- **Fase:** Fases 4–5
- **Stack:** Go (`github.com/respublica-br/trabalho`)

## Principais funções e tipos

- **Cliente e opções (`client.go`):**
  - `NewClient(httpClient *coleta.Client, opts ...Option) *Client`
  - `WithBaseURL`, `WithListaSujaBaseURL`, `WithCEACBaseURL`, `WithCAGEDBaseURL`
- **Cadastro de Empregadores ("Lista Suja") e CEAC (`lista_suja.go`):**
  - `StreamListaSuja`, `ListaSuja`, `StreamCEAC`, `CEAC`, `StreamListaSujaURL`
  - `ParseListaSuja`, `ParseListaSujaWithOptions`, `ParseListaSujaZIP`
  - Mantém `CadastroPrincipal` e `CadastroCEAC` explicitamente separados (`EmpregadorListaSuja.Cadastro`).
- **Séries tabulares do Novo CAGED (`caged.go`):**
  - `StreamNovoCAGED`, `NovoCAGED`, `StreamNovoCAGEDURL`
  - `ParseNovoCAGED`, `ParseNovoCAGEDWithOptions`, `ParseNovoCAGEDZIP`
  - Preserva `Competencia`, `Ano`, `Mes`, `UF`, `MunicipioIBGE`, `CNAE`, `Admissoes`, `Desligamentos` e `Saldo`.

## Exemplo de uso

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/trabalho"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}
	client := trabalho.NewClient(hc)
	ctx := context.Background()

	empregadores, _, err := client.ListaSuja(ctx, trabalho.ListaSujaParams{UF: "PA"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Empregadores na Lista Suja (PA):", len(empregadores))

	series, _, err := client.NovoCAGED(ctx, trabalho.NovoCAGEDParams{
		Ano:  2024,
		Mes:  1,
		CNAE: "4711302",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Séries Novo CAGED:", len(series))
}
```

## O que explicitamente não faz

- Identificar trabalhador individual (Novo CAGED tabular não traz CPF/nome).
- Tratar ausência na lista vigente como histórico limpo (permanência de 2 anos; quem firma TAC vai para o `CadastroCEAC`).
- Fazer extração direta de PDF bruto (`%PDF-` retorna `ErrUnsupportedFormat`, exigindo extração tabular prévia para CSV/JSON/ZIP).

## Relação com o Garimpo Público e o Ker.IA

Enriquece contexto municipal/setorial e triagem de fornecedores no `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
