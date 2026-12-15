# Especificação — `extracao-documentos`

> **Nome de trabalho.** A escolha definitiva entre OCRmyPDF + Tesseract `por` e RapidOCR depende de benchmark próprio sobre editais reais escaneados em português.

## Por que existe em cascata

1. **Texto nativo (`pdfcpu`, Apache-2.0, Go puro):** validar PDF, checar camada de texto, imagens e anexos embutidos. Se o PDF tem texto nativo e nenhuma imagem, o OCR é dispensado e a ausência de um termo é conclusiva para aquele documento.
2. **OCR dedicado (sidecar isolado):**
   - Candidato A: **OCRmyPDF** (MPL-2.0) + **Tesseract `por`** (Apache-2.0).
   - Candidato B: **RapidOCR** (modelos PP-OCR em ONNX sem PaddlePaddle; código e modelos Apache-2.0 segundo doc oficial).
3. **Estrutura e tabelas:** **Docling** (MIT, Python) em sidecar.
4. **Visão local (Ollama):** só na exceção (página mal lida, tabela complexa, carimbo).

## Cuidados de segurança e licença

- **Arquivo de terceiro é entrada hostil:** edital, proposta e PDF de fornecedor rodam em worker isolado, versão pinada, sem tools de escrita.
- **Surya / MinerU / olmOCR:** Surya tem pesos Open Rail-M com teto de US$ 5M; MinerU tem licença própria com teto e atribuição em serviço online; olmOCR exige GPU NVIDIA 12 GB+ e não declara suporte a português. Nenhum é dependência padrão.
- **Fora do binário:** `gen2brain/go-fitz`/MuPDF, `unioffice/gooxml` (AGPL), `otiai10/gosseract` (CGO). EasyOCR descartado (parado).
- **Benchmark próprio obrigatório:** medir velocidade/página e acerto em números, valores e CNPJ em edital real escaneado. OCR que erra dígito em valor é pior que nenhum OCR.

## Lições de deduplicação e extração

- Deduplicar documentos por **SHA-256**, nunca por nome/título (arquivos diferentes podem ser byte a byte idênticos).
- `"não achei"` só vale com o método de extração registrado por documento.
- Registrar faixas Unicode/scripts encontrados no texto (ex.: cirílico U+0400–U+04FF).

## Referências

- Arquitetura: [`garimpo-publico/docs/garimpo-publico-arquitetura.md`](https://github.com/respublica-br/garimpo-publico/blob/master/docs/garimpo-publico-arquitetura.md) (§4)
