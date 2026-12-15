# dou

Pacote Go para ingestão em streaming dos atos diários do Diário Oficial da União (DOU) via INLABS (XML/ZIP).

## Estado atual

**Implementado (v0.1).** Pacote Go `github.com/respublica-br/dou` construído sobre `github.com/respublica-br/coleta`, com proveniência (`SourceURL`, `SourceFile`, `coleta.Manifest`) e extração determinística de CNPJs citados no texto.

- **Fase:** Fase 5 (Controle, sanção e texto oficial)
- **Stack:** Go (`github.com/respublica-br/dou`)

## O que faz (v0.1)

- **`ParseXML` / `ParseXMLAll`**: parser em streaming (`encoding/xml`) para XMLs do DOU/INLABS (UTF-8 e ISO-8859-1/Windows-1252), extraindo seção (`DO1`, `DO2`, `DO3` e edições extras `DO1E`, `DO2E`, `DO3E`), data de publicação (`PubDate` em `YYYY-MM-DD`), edição (`Edition`), página (`Page`), órgão (`Organ`), tipo de ato (`ActType`), identificação (`Identifica`), HTML bruto (`BodyHTML`) e texto limpo (`BodyText`).
- **`StreamZIP` / `ParseZIP`**: leitura em streaming de arquivos ZIP diários iterando entradas `.xml` e preenchendo `Article.SourceFile`.
- **`Client.FetchZIP` / `Client.FetchZIPURL`**: download auditável de ZIPs diários via `*coleta.Client` (cache SHA-256, revalidação condicional, backoff/rate limit), configurável com `WithBaseURL`, `WithHeaders` e `WithZIPURLBuilder` (incluindo `DefaultZIPURL` e `INLABSQueryURL`), rejeitando páginas HTML de login (`ErrUnexpectedHTML`).
- **`ExtractCNPJs` / `CleanCNPJ`**: extração determinística de CNPJs (formatados, compactos, 14 dígitos e alfanuméricos) mencionados no texto via regex, validação de fronteira e limpeza de pontuação, preservando ordem e unicidade.

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/respublica-br/coleta"
	"github.com/respublica-br/dou"
)

func main() {
	hc, err := coleta.NewClient(coleta.WithCacheDir(".cache/coleta"))
	if err != nil {
		log.Fatal(err)
	}

	client := dou.NewClient(
		hc,
		dou.WithZIPURLBuilder(dou.INLABSQueryURL),
		dou.WithHeaders(map[string]string{"Cookie": "PHPSESSID=..."}),
	)

	meta, err := client.FetchZIP(context.Background(), dou.FetchOptions{
		Date:    "2026-12-14",
		Section: dou.SectionDO3,
	}, func(art dou.Article) error {
		if len(art.CNPJs) > 0 {
			fmt.Printf("[%s p.%s] %s -> CNPJs: %v\n", art.Section, art.Page, art.Identifica, art.CNPJs)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Lidos %d atos (%s)\n", meta.ArticleCount, meta.Manifest.SHA256)
}
```

## O que explicitamente não faz

- Tratar o XML experimental como substituto da versão certificada em PDF.
- Classificar atos via Ollama (isso é do `garimpo-publico`).
- Autenticar automaticamente com credenciais INLABS (sessão/cookie deve ser injetada via `WithHeaders` ou `FetchOptions.Headers` quando aplicável).

## Relação com o Garimpo Público e o Ker.IA

Camada documental federal de descoberta e evidência na fase 5 do `garimpo-publico`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
A licença MIT vale apenas para o código deste pacote, **não para os dados**. A licença de cada dado público é a da fonte original (muitas não declaram licença) e deve ser registrada no manifesto de coleta.
