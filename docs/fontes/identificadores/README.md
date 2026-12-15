# identificadores

Tipos normalizados e utilidades para identificadores brasileiros (CNPJ, CPF, código IBGE de município, número CNJ) e normalização de nomes para blocking.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/identificadores`) com tipos fortes, erros sentinelas e validação delegada a `git.sr.ht/~paemuri/brdoc/v5` (MPL-2.0).

- **Fase:** Base (logo após `coleta`)
- **Stack:** Go (`github.com/respublica-br/identificadores`)

## Exemplo de uso

```go
package main

import (
	"fmt"
	"log"

	"github.com/respublica-br/identificadores"
)

func main() {
	cnpj, err := identificadores.ParseCNPJ("12.abc.345/01de-35")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cnpj, cnpj.Root(), cnpj.IsAlphanumeric()) // 12ABC34501DE35 12ABC345 true

	cpf, err := identificadores.ParseCPF("123.456.789-09")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cpf.Masked(), cpf.NamespacedKey("tse"))

	mun, err := identificadores.ParseIBGE("3550308")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(mun, mun.UF(), mun.Code6()) // 3550308 SP 355030

	cnj, err := identificadores.ParseCNJ("1001051-87.2025.4.01.3201")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(cnj, cnj.Year(), cnj.Court()) // 10010518720254013201 2025 01

	fmt.Println(identificadores.NormalizeName("João da Silva-Neto, Jr.")) // JOAO DA SILVA NETO JR
}
```

## O que faz

- **CNPJ (`ParseCNPJ`, `ParseFullCNPJ`, `ParseCNPJRoot`):** normaliza para maiúsculas sem pontuação e suporta CNPJ completo de 14 caracteres (numérico e alfanumérico conforme IN RFB 2.119/2022 via `brdoc.IsCNPJ`) e raiz de 8 caracteres (`CNPJRoot`), com helpers `Formatted()`, `Root()`, `Order()`, `CheckDigits()`, `IsMatriz()`, `IsAlphanumeric()`, `IsRoot()` e `IsFull()`.
- **CPF (`ParseCPF`, `ClassifyCPF`):** valida e normaliza CPFs de 11 dígitos via `brdoc.IsCPF`; classifica e rejeita explicitamente entrada vazia (`ErrEmpty`), mascarada (`ErrMaskedCPF`, ex.: `***123456**`, `XXX.123.456-XX`), sentinela (`ErrSentinelCPF`, ex.: `-4`, `-1`, `-3`, `#NULO#`, `#NE#`) e inválida (`ErrInvalidCPF`), sem nunca inventar ou completar máscara. Oferece `Masked()` (`***.XXX.XXX-**`) e `NamespacedKey(namespace)` (SHA-256 determinístico).
- **IBGE (`ParseIBGE`):** valida código municipal de 7 dígitos (UF válida, sequência `!= 0000`, dígito verificador módulo 10 e as 9 exceções históricas oficiais do IBGE), rejeitando códigos DATASUS de 6 dígitos na entrada e expondo `UFCode()`, `UF()` e `Code6()`.
- **CNJ (`ParseCNJ`):** valida número único de 20 dígitos (Res. CNJ 65/2008 via `brdoc.IsCNJ`) e expõe `Formatted()`, `Sequential()`, `CheckDigits()`, `Year()`, `Segment()`, `Court()` e `Origin()`.
- **Nomes (`NormalizeName`):** remove acentos/diacríticos (NFC e NFD), converte para maiúsculas ASCII, substitui pontuação por espaço e colapsa espaços extras para uso em blocking determinístico e busca.

## O que explicitamente não faz

- Reimplementar validação de CPF, CNPJ, boleto, Pix, placa, título ou IE (vem de `git.sr.ht/~paemuri/brdoc/v5`).
- Entity resolution, score probabilístico, merge ou fila de revisão (isso é do `garimpo-publico`).
- Armazenar tabelas de referência NCM/IBGE (são dados dos pacotes de fonte).
- Inventar ou completar CPF mascarado.

## Relação com o Garimpo Público e o Ker.IA

Consumido pelos pacotes de fonte, pelo `garimpo-publico` e por frentes em Go.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
