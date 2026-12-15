# transparencia-municipal

Pacote Go para conectores parametrizáveis de portais municipais e legislativos (`SAPL`), tipos normalizados de contratos/despesas municipais e avaliação explícita de cobertura por código IBGE.

## Estado atual

**Implementação inicial (`package transparenciamunicipal`)** — cliente parametrizável para instâncias SAPL (Interlegis) sobre `github.com/respublica-br/coleta v0.1.0`, registro/diretório de instâncias municipais por código IBGE (`DiretorioMunicipal`) e modelos normalizados de `ContratoMunicipal` e `DespesaMunicipal` com relatórios explícitos de cobertura.

Conectores executivos por fornecedor (`fiorilli`, `elotech`, `ipm`, `betha`, `pntp`) permanecem **planejados** (ainda sem código neste módulo).

- **Fase:** Fase 6 (Estados e municípios um a um)
- **Stack:** Go 1.24 (`github.com/respublica-br/transparencia-municipal`, `github.com/respublica-br/coleta`)

## Uso mínimo (SAPL + cobertura IBGE)

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	transparenciamunicipal "github.com/respublica-br/transparencia-municipal"
)

func main() {
	hc, err := coleta.NewClient(
		coleta.WithCacheDir(".cache/transparencia-municipal"),
		coleta.WithRateLimit(float64(transparenciamunicipal.DefaultSAPLRecommendedRPM)/60.0, 1),
	)
	if err != nil {
		log.Fatal(err)
	}

	sapl := transparenciamunicipal.NewSAPLClient(
		hc,
		transparenciamunicipal.WithBaseURL("https://sapl.exemplo.sp.leg.br"),
		transparenciamunicipal.WithCodigoIBGE("3550308"),
	)

	res, err := sapl.ListParlamentares(context.Background(), transparenciamunicipal.ParlamentaresParams{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Coletados %d parlamentares (IBGE %s)\n", len(res.Results), res.CodigoIBGE)
}
```

## O que implementa hoje

- **`SAPLClient`** (`NewSAPLClient`, `WithBaseURL`, `WithCodigoIBGE`, `WithInstancia`, `WithPageSize`, `WithFetchOptions`):
  - `/api/parlamentares/parlamentar/` (`ListParlamentaresPage`, `ListParlamentares`, `IterParlamentares`)
  - `/api/materia/materialegislativa/` (`ListMateriasPage`, `ListMaterias`, `IterMaterias`)
  - `/api/sessao/sessaoplenaria/` (`ListSessoesPage`, `ListSessoes`, `IterSessoes`)
  - Paginação DRF via `results`/`next` (e fallback `pagination.links.next`), resolução de URLs relativas, guarda de mesma origem e detecção de ciclos (`ErrPaginationCycle`), além de `UnavailableError` (`ErrEndpointUnavailable`) para módulos ausentes (404/501).
- **Cobertura municipal explícita por código IBGE (`ValidateCodigoIBGE`, `UFDoCodigoIBGE`, `DiretorioMunicipal`)**:
  - Cadastro `codigo_ibge` → `Fornecedor` → `BaseURL` → `StatusCobertura` (`confirmada`, `parcial`, `indisponivel`, `bloqueada`, `nao_verificada`).
  - `AvaliarCobertura` destaca explicitamente lacunas (`SemRegistro`, `Bloqueados`, `Indisponiveis`) sem mascarar cobertura ausente.
- **Registros municipais normalizados (`ContratoMunicipal`, `DespesaMunicipal`)**:
  - Validação obrigatória de `codigo_ibge` (7 dígitos) e proveniência (`SourceURL`, `SourceRecord`, `FornecedorPortal`).
  - `AvaliarCoberturaContratos` e `AvaliarCoberturaDespesas` medem cobertura real por código IBGE frente a uma lista-alvo.

## O que permanece planejado

- Conectores `fiorilli`, `elotech`, `ipm`, `betha` e `pntp` (após validação técnica de limites/paginação e diretórios).

## O que explicitamente não faz

- Raspagem individual de 5.570 portais municipais.
- Incluir fornecedor sem padrão confirmado (Aspec, Thema, Publica) antes de verificar.
- Contornar 403/CAPTCHA (ex.: NucleoGov em GO exige acesso formal/LAI).
- Tratar números comerciais de fornecedores como cobertura medida.

## Relação com o Garimpo Público e o Ker.IA

Cobre lacunas dos tribunais de contas na fase 6 do `garimpo-publico`, com fila de curadoria município → tipo de portal → URL e medição explícita de cobertura por código IBGE.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
