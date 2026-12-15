# cep

Pacote Go para validação/normalização de CEP, consulta pontual multi-provedor com fallback configurável (BrasilAPI v2 e ViaCEP) sobre cache auditável (`github.com/respublica-br/coleta`) e parser CSV em streaming para endereços georreferenciados do CNEFE/IBGE.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/cep`) integrado ao [`github.com/respublica-br/coleta`](https://github.com/respublica-br/coleta), preservando proveniência (`SourceURL` e `coleta.Manifest`) nas consultas online.

- **Fase prevista:** Fases 1–4
- **Stack:** Go 1.24 (`github.com/respublica-br/cep`)

## O que faz

- **Validação e normalização de CEP:**
  - `Normalize(raw)` — valida e normaliza para 8 dígitos ASCII (aceitando `-`, `.` e espaços).
  - `Validate(raw)`, `IsValid(raw)` e `Format(raw)` (`XXXXX-XXX`).
- **Consulta pontual com fallback e cache local (`coleta.Client`):**
  - `NewClient(httpClient, opts...)` com `WithBrasilAPIBaseURL`, `WithViaCEPBaseURL`, `WithProviders`, `WithCacheDays` e `WithFetchOptions`.
  - Ordem padrão de fallback: **BrasilAPI v2** (`/api/cep/v2/{cep}`, com coordenadas quando disponíveis) → **ViaCEP** (`/ws/{cep}/json/`, tratando `erro: true` com HTTP `200` como `ErrCEPNotFound`).
  - `Lookup(ctx, cep)` e `LookupWithOptions(ctx, cep, fetchOpts)` retornam `Address` e `coleta.Manifest`.
- **Parser CSV em streaming para o CNEFE/IBGE:**
  - `StreamCNEFE(ctx, reader, fn, opts...)` e `NewCNEFEReader(reader, opts...)` com detecção automática de delimitador (`;`, `,`, `\t`), remoção de BOM UTF-8, fallback para Windows-1252/Latin-1 e suporte a coordenadas com vírgula ou ponto decimal.
  - Extrai código IBGE (`COD_MUNICIPIO`/`IBGE`), CEP, logradouro (direto ou composto a partir de `NOM_TIPO_SEGLOGR`, `NOM_TITULO_SEGLOGR` e `NOM_SEGLOGR`), número, bairro (`DSC_LOCALIDADE`/`BAIRRO`), setor censitário e latitude/longitude.

## Exemplo mínimo em Go

```go
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/respublica-br/cep"
	"github.com/respublica-br/coleta"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/cep"))
	if err != nil {
		log.Fatal(err)
	}

	client := cep.NewClient(hc)
	addr, manifest, err := client.Lookup(ctx, "01001-000")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s - %s, %s/%s (provedor=%s, sha256=%s)\n",
		addr.FormattedCEP(), addr.Logradouro, addr.Cidade, addr.UF, addr.Provider, manifest.SHA256)

	cnefeCSV := "COD_MUNICIPIO;CEP;NOM_TIPO_SEGLOGR;NOM_SEGLOGR;DSC_LOCALIDADE;LATITUDE;LONGITUDE\n" +
		"3550308;01001000;PRAÇA;DA SÉ;SÉ;-23,5503099;-46,6342173\n"
	if err := cep.StreamCNEFE(ctx, strings.NewReader(cnefeCSV), func(a cep.Address) error {
		fmt.Printf("CNEFE: IBGE=%s CEP=%s Logradouro=%s\n", a.IBGE, a.CEP, a.Logradouro)
		return nil
	}); err != nil {
		log.Fatal(err)
	}
}
```

## O que explicitamente não faz

- Raspar o Busca CEP dos Correios.
- Incorporar o DNE pago/proprietário dos Correios.
- Tratar CNEFE (foto de 2022) como cadastro postal vivo.

## Relação com o Garimpo Público e o Ker.IA

Apoio à normalização de endereços no `garimpo-publico` e em frentes.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
