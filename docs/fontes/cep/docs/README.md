# Fonte — `cep`

- **Módulo Go:** `github.com/respublica-br/cep`
- **Provedores:** ViaCEP (busca reversa, `erro:true` com HTTP `200`, bloqueia lote), BrasilAPI v2 (com coordenadas, instabilidade pontual), OpenCEP (dump em releases — licença da base a confirmar antes de redistribuir), ApiCEP/AwesomeAPI (fallback).
- **Base em lote:** **CNEFE** (endereços georreferenciados do Censo 2022, CSV por UF/município, gratuito). A fonte oficial do CNEFE é o **IBGE**, mas o conjunto fica no pacote `cep` (não em `ibge`) por ser dado de endereço.
- **Fora do escopo:** DNE dos Correios é comercial e proprietário.
- **Referência Go:** `isaqueveras/brasilapi-go` (MIT, só CEP, parado desde 2024) — referência apenas.
