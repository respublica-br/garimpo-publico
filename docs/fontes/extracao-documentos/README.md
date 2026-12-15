# extracao-documentos

Cascata reutilizável em Go puro para detecção de formato, extração de texto (TXT, HTML, DOCX e camada nativa de PDF), delegação plugável de OCR/estrutura para sidecars externos e extração determinística de entidades administrativas brasileiras.

## Estado atual

**Implementado (v0.1).** Pacote Go funcional (`github.com/respublica-br/extracao-documentos`, `package extracaodocumentos`) em Go puro (sem CGO, sem `replace`), com proveniência por método (`MetodoExtracao`), deduplicação por SHA-256, detecção de scripts Unicode e validação de identificadores via `github.com/respublica-br/identificadores`.

- **Fase:** Base / Cascata documental (Go puro + interface `OCRBackend` para sidecars externos)
- **Stack:** Go (`github.com/respublica-br/extracao-documentos`)

## O que faz (v0.1)

- **`DetectFormat`**: detecção por magic bytes e inspeção estrutural para `pdf` (`%PDF-`), `docx` (ZIP com `word/document.xml`), `zip`, `html`, `txt` (UTF-8), `png` e `jpeg`.
- **`ExtractTXT` / `ExtractHTML` / `ExtractDOCX`**: extração de texto em Go puro usando apenas a stdlib (`html`, `archive/zip` + `encoding/xml` sobre `word/document.xml`, com limite de tamanho contra zip bombs e descarte de `instrText`/`delText`).
- **`InspectPDF`**: validação básica de PDF (`%PDF-`, versão, `%%EOF`, estimativa de contagem de páginas), detecção de imagens (`/Subtype /Image`) e extração de texto nativo em streams descomprimidos ou `FlateDecode` (`BT`/`ET`, `Tj`, `TJ`, UTF-16BE), sinalizando `HasNativeText` vs `NeedsOCR`.
- **`Extractor` / `Extract` + `OCRBackend`**: pipeline unificado que calcula SHA-256, extrai texto nativo quando disponível (`MetodoTextoNativo`, `MetodoHTML`, `MetodoTXT`, `MetodoDOCX`) ou delega PDFs escaneados e imagens (`PNG`/`JPEG`) para um `OCRBackend` plugável (ex.: sidecars **OCRmyPDF**, **RapidOCR**, **Docling** ou visão local), registrando sempre `MetodoExtracao` e confiança no `Result` (ou retornando `ErrOCRRequired` quando nenhum backend estiver configurado).
- **`DetectScripts`**: registra os scripts Unicode presentes no texto extraído (ex.: `Latin`, `Cyrillic`, `Greek`) para detecção de homógrafos e caracteres estrangeiros.
- **`ExtractEntities`**: extração determinística de:
  - **CNPJs válidos** (14 caracteres, numéricos e alfanuméricos, validados com `identificadores.ParseFullCNPJ`);
  - **CPFs válidos** (validados com `identificadores.ParseCPF`, rejeitando mascarados e sentinelas);
  - **Números CNJ válidos** (20 dígitos, validados com `identificadores.ParseCNJ`);
  - **Valores monetários** em centavos exatos (`int64`, com suporte a `R$`, negativos, escalas `mil`/`milhão`/`bilhão` e `... reais`);
  - **Datas BR** (`DD/MM/AAAA`, `DD-MM-AAAA`, `DD.MM.AAAA` e por extenso em português, normalizadas para ISO `YYYY-MM-DD` com validação de calendário).

## Exemplo mínimo

```go
package main

import (
	"context"
	"fmt"
	"log"

	extracaodocumentos "github.com/respublica-br/extracao-documentos"
)

func main() {
	payload := []byte(`
		<html><body>
			<p>Contrato 10/2026 — CNPJ 26.637.142/0001-58</p>
			<p>Valor global: R$ 150.000,00 em 14/12/2026</p>
		</body></html>
	`)

	ext := extracaodocumentos.NewExtractor(
		// Opcional: extracaodocumentos.WithOCRBackend(meuSidecarOCR),
		extracaodocumentos.WithMaxBytes(50<<20),
	)

	res, err := ext.Extract(context.Background(), payload)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Formato=%s Metodo=%s SHA256=%s\n", res.Format, res.Metodo, res.SHA256)
	fmt.Printf("Scripts=%v CNPJs=%v Valores=%+v Datas=%+v\n",
		res.Scripts, res.Entities.CNPJs, res.Entities.Valores, res.Entities.Datas)
}
```

## O que explicitamente não faz

- Classificar ato oficial, detectar anomalia, decidir match ou gerar documento de licitação.
- Guardar banco de dados.
- Embutir `otiai10/gosseract` (exige CGO + libtesseract), `gen2brain/go-fitz`/MuPDF ou `unioffice/gooxml` (AGPL).
- Usar Surya ou MinerU como dependência padrão (restrições de licença/teto comercial; no máximo adaptador opt-in via `OCRBackend`).

## Relação com o Garimpo Público e o Ker.IA

Usado por `garimpo-publico` (diários, acórdãos, editais escaneados), `ker-ia` (editais/propostas de terceiros — entrada hostil) e `anomalias`.

## Documentação

- [docs/README.md](docs/README.md)

## Licença

Código sob licença **MIT** ([LICENSE](LICENSE)).
