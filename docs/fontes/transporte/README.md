# transporte

Módulo Go (`github.com/respublica-br/transporte`, `package transporte`) para coleta auditável e parsing em streaming de registros oficiais de transporte e trânsito sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (`package transporte`)** — cliente auditável sobre `*coleta.Client` e parsers em streaming (CSV e ZIP) para **ANAC RAB**, **PRF acidentes rodoviários** e **SENATRAN/DNIT frota por município IBGE**.

- **Stack:** Go 1.24 (`github.com/respublica-br/transporte`, sem `replace`)

## O que faz

- Cliente HTTP auditável (`NewClient`, `WithBaseURL`, `WithANACBaseURL`, `WithPRFBaseURL`, `WithSENATRANBaseURL`, `WithDNITBaseURL`) apoiado em `*coleta.Client` (cache SHA-256, `ETag`/`Last-Modified`, retries, modo offline e proveniência `coleta.Manifest`).
- Parsers CSV e ZIP em streaming sem carregar arquivos inteiros em memória (`;` / `,` / `\t`, UTF-8 com ou sem BOM, Windows-1252 / ISO-8859-1, rejeição de HTML-com-200):
  - **ANAC RAB (`AeronaveRAB`):** matrícula, proprietário, operador, CPF/CNPJ (preservando mascarados com `CPFCNPJ*Mascarado` sem inventar dígitos), modelo, fabricante, categoria, situação, UF e datas (`StreamRAB`, `StreamRABURL`, `RAB`, `ParseRAB`, `ParseRABCSV`, `ParseRABZIP`).
  - **PRF (`AcidentePRF`):** acidentes rodoviários anuais (`datatranYYYY.zip`) e mensais (`acidentes-YYYY-MM.zip`), com UF, BR, km, município/IBGE, causa, tipo, classificação, condição meteorológica, contagens de vítimas/veículos e coordenadas (`StreamAcidentesPRF`, `StreamAcidentesPRFURL`, `AcidentesPRF`, `ParseAcidentesPRF`, `ParseAcidentesPRFCSV`, `ParseAcidentesPRFZIP`).
  - **SENATRAN / DNIT (`FrotaMunicipio`):** frota de veículos por município IBGE e UF, compatível com planilhas largas (colunas por tipo de veículo em `PorTipo` e `Total`) e tabelas normalizadas (`TipoVeiculo` + `Total`), via `StreamFrotaMunicipio`, `StreamFrotaMunicipioURL`, `FrotaMunicipio`, `ParseFrotaMunicipio`, `ParseFrotaMunicipioCSV`, `ParseFrotaMunicipioZIP`.
- Preserva `coleta.Manifest` em todos os registros emitidos pelo cliente e no retorno das funções de coleta.

## Exemplo de uso

```go
hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
if err != nil {
	log.Fatal(err)
}

client := transporte.NewClient(hc)

// ANAC RAB
manifest, err := client.StreamRAB(ctx, func(a transporte.AeronaveRAB) error {
	fmt.Printf("%s | %s | %s | %s\n", a.Matricula, a.Proprietario, a.Modelo, a.Situacao)
	return nil
})

// PRF acidentes (ZIP mensal)
acidentes, manifest, err := client.AcidentesPRF(ctx, transporte.PRFParams{
	Ano: 2024,
	Mes: 3,
	UF:  "MG",
})

// SENATRAN / DNIT frota municipal por IBGE
frota, manifest, err := client.FrotaMunicipio(ctx, transporte.FrotaParams{
	Ano:           2025,
	Mes:           1,
	MunicipioIBGE: "3550308",
})
```

Para testes offline ou espelhos locais, use `transporte.WithBaseURL(srv.URL)` ou os métodos `*URL`.

## O que explicitamente não faz

- Consulta individual por placa ou CPF no RENAVAM/SENATRAN.
- DETRANs estaduais (escopo futuro separado).

## Testes

Testes unitários 100% offline com `httptest` e `coletatest`:

```bash
GOWORK=off GOPROXY=direct go mod tidy
GOWORK=off go test -count=1 -race ./...
GOWORK=off go vet ./...
```

## Relação com o Garimpo Público e o Ker.IA

Enriquece contexto aeronáutico, municipal e rodoviário no `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
