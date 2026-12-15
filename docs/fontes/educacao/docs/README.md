# Fonte — `educacao`

- **Módulo Go:** `github.com/respublica-br/educacao`
- **Subpacotes:** `inep`, `fnde`.
- **Armadilhas:** Censo Escolar muda de layout entre edições; formatos por conjunto do FNDE ainda precisam de validação detalhada.

### INEP
- URL: https://www.gov.br/inep/pt-br/acesso-a-informacao/dados-abertos/microdados. Microdados de Censo Escolar, Censo da Educação Superior, ENEM, ENADE, SAEB, ENCCEJA; IDEB por escola/município/UF. ZIP/CSV anual com dicionários; IDEB também em planilhas e painel. Sem chave para microdados públicos anonimizados.
- Cruzamento: código INEP da escola, código de instituição/curso, IBGE. LGPD retirou variáveis reidentificáveis (inclusive código da escola em edições recentes do ENEM) — não prometer cruzamento aluno-escola sem conferir o dicionário da edição. Censo Escolar é pesado e muda de layout; harmonização é trabalho real.

### FNDE
- URL: https://www.gov.br/fnde/pt-br/acesso-a-informacao/dados-abertos. PNAE (alunos, escolas, repasses mensais), PNATE (transporte, per capita, prestação de contas), FUNDEB (distribuição, transferências, matrículas). Formatos por conjunto não verificados em detalhe.
- Cruzamento: CNPJ da entidade executora/prefeitura, município/UF, código da escola quando presente, programa. Forte para repasse federal × município (e escola via INEP). Não é base de compras da merenda por fornecedor.
