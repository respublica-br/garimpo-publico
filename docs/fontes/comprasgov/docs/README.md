# Fonte — `comprasgov`

- **Módulo Go:** `github.com/respublica-br/comprasgov`
- **Chaves:** CNPJ/CPF (`niFornecedor`), UASG, código do órgão, `numeroControlePNCP`, CATMAT/CATSER, número da ata.
- **Armadilhas conhecidas:**
  - Antigo Painel de Preços congelado desde julho/2025 — usar módulo Pesquisa de Preço da API de Dados Abertos.
  - ARP exige janela de vigência de até 365 dias.
  - `/modulo-uasg/*` retorna `404` sem `statusUasg`/`statusOrgao`.
  - Busca CATMAT por descrição é match exato ou pode ignorar filtro e devolver o universo inteiro (~340 mil) — validar tamanho do retorno.
  - Rota de pesquisa de preço já mudou de contrato sem versionar; falta de parâmetro pode devolver `404` em vez de `400`.
  - **Atenção LGPD em Comprasnet Contratos:** `infcomplementar` de fatura pode conter nome + matrícula SIAPE em texto livre.

## Fronteira com `pncp`

O dono dos endpoints do PNCP é o pacote **`pncp`**, incluindo contratações e atas que o Compras.gov.br também expõe no módulo **"Contratações PNCP"**. Este pacote (`comprasgov`) **não coleta** esse módulo — coleta apenas o que é próprio do Compras.gov.br, evitando dupla coleta.

### Compras.gov.br — Dados Abertos
- Manual oficial verificado; hosts `dadosabertos.compras.gov.br` e `contratos.comprasnet.gov.br/api`. Módulos coletados aqui: Material/CATMAT, Serviço/CATSER, Pesquisa de Preço, PGC, UASG/Órgão, Legado, ARP (atas, itens, empenhos/saldo, adesões) e fornecedores. (O módulo Contratações PNCP fica fora deste pacote — pertence a `pncp`.) API REST JSON paginada, sem chave.
- Cruzamento: CNPJ/CPF do fornecedor (`niFornecedor`), código UASG, código do órgão, número de controle PNCP, CATMAT/CATSER, número da ata.
- Prática: ARP exige janela de vigência de até 365 dias. `/modulo-uasg/*` retorna 404 sem `statusUasg`/`statusOrgao`. Busca CATMAT por descrição é match exato. Sanção oficial é CEIS/CNEP, não o cadastro de fornecedor.
