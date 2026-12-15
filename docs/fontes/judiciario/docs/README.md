# Fonte — `judiciario`

- **Módulo Go:** `github.com/respublica-br/judiciario`
- **Subpacotes:** `datajud`, `stj`, `stf`.
- **Armadilhas:** chave pública do DataJud pode mudar a qualquer momento; DataJud não traz partes; remessa varia em atraso por tribunal; STF não consta como índice público no DataJud.

### DataJud (CNJ)
- Docs: https://datajud-wiki.cnj.jus.br/api-publica/. API REST estilo Elasticsearch: `POST https://api-publica.datajud.cnj.jus.br/api_publica_<sigla_do_tribunal>/_search`, um índice por tribunal (superiores, Federal, Estadual, Trabalho, Eleitoral, Militar). Chave pública única publicada na wiki (`Authorization: APIKey <chave>`), sem cadastro; o CNJ pode trocá-la a qualquer momento. Termo de uso com restrições, inclusive vedação de exploração comercial segundo a regulamentação citada.
- O que tem: metadados de processos públicos — número CNJ, tribunal, grau, órgão julgador, classe, assuntos, ajuizamento, movimentações codificadas (TPU). Remessa diária prevista em norma, com defasagem prática de dias por tribunal.
- Cruzamento: número único CNJ de 20 dígitos, código do órgão julgador, códigos TPU. Não traz nome das partes nem advogados como regra, nem conteúdo de decisões. STF não consta como índice público confirmado. Sem outra fonte ligando parte ao número CNJ, cruzamento com pessoa/empresa é fraco. Carga nacional: por tribunal, classe, órgão e período, com `search_after`.

### STF — Corte Aberta e STJ — Dados Abertos
- STF: https://portal.stf.jus.br/hotsites/corteaberta/ — painéis e bases XLSX/CSV de acervo, decisões, repercussão geral. Estatística/transparência, não API processual; cobre o STF que falta no DataJud. Chaves: classe/número do processo, tema de repercussão geral.
- STJ: https://dadosabertos.web.stj.jus.br/dataset/?res_format=CSV — CKAN com acervo em tramitação (diário), precedentes, íntegras/espelhos de acórdãos, penalidades a fornecedores, diárias, folha. Licença varia por conjunto (há CC BY e sem licença). Chaves: processo STJ, número CNJ quando presente, CNPJ em penalidades.
