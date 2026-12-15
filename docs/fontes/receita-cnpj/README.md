# receita-cnpj

Pacote Go para descoberta de snapshots mensais, download e parsing em streaming da base completa de CNPJ da Receita Federal (empresas, estabelecimentos, sócios QSA, Simples/MEI e tabelas de domínio), além de consulta pontual opcional via Minha Receita.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/receita-cnpj`) integrado ao `github.com/respublica-br/coleta` e `github.com/respublica-br/identificadores`.

- **Fase:** Fase 0 (Fundação)
- **Stack:** Go (`github.com/respublica-br/receita-cnpj`)

## Exemplo de uso

### Streaming da base mensal oficial da RFB

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	receitacnpj "github.com/respublica-br/receita-cnpj"
)

func main() {
	ctx := context.Background()
	hc, err := coleta.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	client := receitacnpj.NewClient(hc)

	snapshot, err := client.LatestSnapshot(ctx)
	if err != nil {
		log.Fatal(err)
	}

	err = client.StreamEmpresas(ctx, snapshot, func(e receitacnpj.Empresa) error {
		fmt.Printf("[%s] %s - %s (capital: %d centavos)\n",
			e.Snapshot, e.CNPJBasico, e.RazaoSocial, e.CapitalSocialCents)
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}

	// Consulta os manifestos de proveniência registrados no coleta.Client.
	for url, m := range client.Sources() {
		fmt.Printf("fonte=%s status=%d sha256=%s\n", url, m.HTTPStatus, m.SHA256)
	}
}
```

### Consulta pontual via Minha Receita (não usar para ingestão em massa)

```go
res, manifest, err := client.LookupCNPJ(ctx, "00.000.000/0001-91")
if err != nil {
	log.Fatal(err)
}
fmt.Printf("%s (%s) - sha256=%s\n", res.RazaoSocial, res.DescricaoSituacaoCadastral, manifest.SHA256)
```

## O que faz

- Descobrir snapshots mensais (`YYYY-MM`) publicados no repositório oficial da Receita Federal (`DiscoverSnapshots`, `LatestSnapshot`), com `WithBaseURL` para espelhos e testes.
- Baixar/ler os ZIPs mensais oficiais via `coleta` em streaming (leitura por HTTP Range do diretório central e descompressão em janela fixa sem carregar ZIPs multi-GB em RAM, com fallback automático para `coleta.Client.Get`).
- Parsear CSVs posicionais em streaming (Windows-1252/Latin-1, separador `;`, sem cabeçalho, remoção de bytes NUL) para:
  - **Empresas** (`Empresas0.zip`..`Empresas9.zip` via `StreamEmpresas` / `StreamEmpresasShard`) com capital social exato em centavos (`int64`) e texto bruto;
  - **Estabelecimentos** (`Estabelecimentos0.zip`..`Estabelecimentos9.zip` via `StreamEstabelecimentos` / `StreamEstabelecimentosShard`) com CNPJ de 14 dígitos, código de município RFB/TOM e CNAEs principal e secundários;
  - **Sócios / QSA** (`Socios0.zip`..`Socios9.zip` via `StreamSocios` / `StreamSociosShard`) preservando integralmente o CPF mascarado (`***123456**`) sem tentar completar;
  - **Simples / MEI** (`Simples.zip` via `StreamSimples`);
  - **Tabelas de domínio** (`Cnaes.zip`, `Municipios.zip`, `Naturezas.zip`, `Qualificacoes.zip`, `Paises.zip`, `Motivos.zip` via `StreamDominio` e helpers `StreamCNAEs`, `StreamMunicipios`, `StreamNaturezas`, `StreamQualificacoes`, `StreamPaises`, `StreamMotivos`).
- Consulta pontual opcional em `minhareceita.org/{cnpj}` (`LookupCNPJ`, configurável com `WithMinhaReceitaBaseURL`) via `coleta`.
- Preservar proveniência (`coleta.Manifest` + `Snapshot` mensal datado) e retornar erros tipados.

## O que explicitamente não faz

- Banco de dados, índices ou API REST (isso é do `garimpo-publico`).
- Completar CPF mascarado de sócio (`***123456**`).
- Consultar IE/Sintegra/CCC ou emitir certidões.
- Usar BrasilAPI ou Minha Receita como fonte primária de ingestão em massa (`LookupCNPJ` é estritamente para consultas pontuais).

## Relação com o Garimpo Público e o Ker.IA

Espinha dorsal empresarial da fase 0 do `garimpo-publico`. CNPJ completo (14) e raiz (8) são a chave mestra do grafo.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
