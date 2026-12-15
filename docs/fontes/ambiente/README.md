# ambiente

Módulo Go (`github.com/respublica-br/ambiente`) para coleta e parsing em streaming de fontes ambientais e fundiárias sobre `github.com/respublica-br/coleta`.

## Estado atual

**Implementado (`package ambiente`) para IBAMA e ICMBio** — cliente auditável sobre `coleta.Client` e parsers em streaming (CSV, JSON/GeoJSON/CKAN e ZIP) para **autos de infração** e **áreas embargadas**.

- **Implementado:** `ambiente` (IBAMA e ICMBio: autos de infração e áreas embargadas)
- **Planejado (subpacotes futuros):** `inpe`, `car-sicar`, `incra-sigef`, `mapbiomas` e `ana`
- **Stack:** Go 1.24 (`github.com/respublica-br/ambiente`, sem `replace`)

## O que faz

- Cliente HTTP auditável (`NewClient`, `WithBaseURL`, `WithIBAMABaseURL`, `WithICMBioBaseURL`) apoiado em `*coleta.Client` (cache SHA-256, ETag/Last-Modified, retries e proveniência `coleta.Manifest`).
- Parsers em streaming linha a linha / elemento a elemento sem carregar arquivos inteiros em memória:
  - CSV (`;` / `,` / `\t`, UTF-8 com/sem BOM e Windows-1252 / ISO-8859-1)
  - JSON (arrays, wrappers CKAN `result.records`, objetos únicos, NDJSON e `FeatureCollection` GeoJSON)
  - ZIP contendo arquivos `.csv`, `.txt`, `.json` ou `.geojson`
- Preservação explícita de dados de cruzamento e proveniência:
  - `CPFCNPJ` + `CPFCNPJMascarado` (preserva CPFs mascarados sem inventar dígitos)
  - `MunicipioIBGE` (código IBGE normalizado), `Municipio` e `UF`
  - `ValorMultaCents` em centavos exatos (`int64`, sem `float64`) + `ValorMultaRaw` e `ValorMultaValido`
  - `DataAuto` / `DataEmbargo` normalizados (`YYYY-MM-DD`) + campos `*Raw`
  - `Geometria` (WKT ou GeoJSON), `Latitude`, `Longitude`, `CodigoUC`, `NomeUC`
  - `Manifest` (`coleta.Manifest`) em cada registro e retornado pelas chamadas do cliente

## Exemplo de uso

```go
hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
if err != nil {
	log.Fatal(err)
}

client := ambiente.NewClient(hc)

manifest, err := client.StreamAutosInfracao(ctx, ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
	fmt.Printf("%s | %s | IBGE=%s | multa=%d centavos\n", a.NumeroAuto, a.CPFCNPJ, a.MunicipioIBGE, a.ValorMultaCents)
	return nil
})
```

Para testes offline ou espelhos locais, use `ambiente.WithBaseURL(srv.URL)` ou `StreamAutosInfracaoURL` / `StreamAreasEmbargadasURL`.

## O que explicitamente não faz

- Interseção espacial em Go (feita via PostGIS no `garimpo-publico`).
- Contornar CAPTCHA do CAR/SICAR.
- Prometer proprietário/CPF/CNPJ em massa no CAR ou SIGEF (não são públicos em massa).

## Testes

Testes unitários 100% offline com `httptest` e `coletatest`:

```bash
GOWORK=off GOPROXY=direct go mod tidy
GOWORK=off go test -count=1 -race ./...
GOWORK=off go vet ./...
```

## Relação com o Garimpo Público e o Ker.IA

Fase 7 do `garimpo-publico` (cruzamento espacial no PostGIS).

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
