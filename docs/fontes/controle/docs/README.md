# Fonte — `controle`

- **Módulo Go:** `github.com/respublica-br/controle`
- **Subpacotes:** `tcu`, `pgfn`, `siorg`.
- **Nota:** listas do TCU têm parte web sem API pública estável confirmada; validar antes de prometer carga em massa.

### PGFN — Dívida Ativa da União
- Host citado dadosabertos.pgfn.gov.br. Base trimestral de créditos inscritos em dívida ativa e FGTS (inclusive garantidos, suspensos, parcelados) + lista de devedores irregulares. CNPJ completo; CPF conforme máscara a confirmar. Inscrição não significa débito exigível — separar irregulares da base completa.

### SIORG
- URL citada: https://estruturaorganizacional.dados.gov.br — estrutura organizacional do Executivo Federal, órgãos e unidades. Endpoint não verificado em detalhe. Valor: tabela de-para entre órgão SIAFI, UASG, CNPJ do órgão e hierarquia ministerial. Validar chaves antes de usar como dimensão mestra.

### TCU
- Jurisprudência: https://sites.tcu.gov.br/dados-abertos/jurisprudencia/ — cinco bases (Acórdãos, Jurisprudência Selecionada, Publicações, Súmulas, Respostas a Consultas, incluindo Informativo de Licitações e Contratos), CSV por ano com dicionário; arquivos anuais de acórdãos na casa de centenas de MB. Listas: licitantes inidôneos, inabilitados para cargo em comissão, contas julgadas irregulares (CADIRREG), contas irregulares para fins eleitorais, consulta consolidada de pessoa jurídica — principalmente consulta/cert idão web, API pública estável para todas não verificada.
- Cruzamento: número do processo TCU, número/ano/colegiado do acórdão; nas listas, CPF/CNPJ consultável. Acórdão é texto/decisão, não base estruturada de contratos: cruzar com PNCP/Compras/Transparência por órgão, CNPJ, objeto e processo citado. CADIRREG, inidôneos e inabilitados são coisas distintas.
