# Fonte — `ibge`

- **Módulo Go:** `github.com/respublica-br/ibge`
- **Chave:** código IBGE de 7 dígitos do município.
- **Fora deste pacote:** endereços do **CNEFE** (dado de endereço; fica no pacote `cep`, não aqui).
- **Armadilhas:** guardar sempre metadados da consulta SIDRA junto do valor; manter de-para para 6 dígitos (DATASUS) e códigos próprios (RFB, TSE). Licença não declarada nas APIs — registrar por conjunto.
- **Referência Go existente:** `leandrorondon/go-ibge-localidades` (MIT, parado desde 2022) — apenas referência.

### IBGE
- APIs citadas: `https://servicodados.ibge.gov.br/api/v1/localidades`, `https://servicodados.ibge.gov.br/api/v3/agregados` (SIDRA), `https://servicodados.ibge.gov.br/api/v3/malhas` (docs de malhas verificadas). Regiões, UFs, municípios, distritos; SIDRA com Censo, estimativas populacionais, PIB municipal, PNAD; malhas em GeoJSON/TopoJSON/SVG. Sem chave.
- Cruzamento: código IBGE de 7 dígitos do município é a espinha dorsal territorial da plataforma. Guardar de-para para códigos de 6 dígitos (saúde e outros). No SIDRA, guardar metadados da consulta (agregado, variável, período, nível) junto do valor.
