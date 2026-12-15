# Especificação — `coleta`

## Papel na organização

Biblioteca Go compartilhada (`github.com/respublica-br/coleta`) que padroniza como qualquer pacote de fonte baixa arquivos e consulta APIs oficiais de forma auditável.

## Requisitos de desenho (origem: arquitetura e Percurso Público)

- **Bruto imutável e manifesto:** gravar resposta como veio + manifesto com URL, `fetchedAt`, `sha256`, `ETag`, `Last-Modified`, status HTTP, licença e frequência declaradas.
- **Erro nunca vira vazio:** timeout, `404`, `403`, HTML com status `200` ou falha de conexão são registrados como erro ou indisponibilidade explícita da fonte — nunca substituem cache válido por resposta vazia.
- **Retry educado:** respeitar `429` + `Retry-After`, `408`, `5xx` e quedas de conexão com espera crescente. Candidatos maduros: `cenkalti/backoff` ou `hashicorp/go-retryablehttp` (escolher um) + `golang.org/x/time/rate`.
- **Revalidação condicional:** política de exemplo vinda do Percurso Público — ano corrente e anterior sempre revalidados; histórico reutilizado por até 365 dias; `--offline`/`--resume` preservando o horário efetivo.
- **Download grande:** `cavaliergopher/grab` (BSD-3) apenas se necessário para arquivos grandes com resume; APIs JSON e arquivos pequenos usam `net/http`.
- **Config:** `caarlos0/env` quando houver variável de ambiente.

## O que explicitamente não faz

- Não conhece regras de negócio de nenhuma fonte específica.
- Não faz entity resolution nem acessa Postgres.
- Não contorna CAPTCHA, WAF ou login.

## Referências

- Arquitetura completa: [`garimpo-publico/docs/garimpo-publico-arquitetura.md`](https://github.com/respublica-br/garimpo-publico/blob/master/docs/garimpo-publico-arquitetura.md) (§3 e §4)
- Mapa da organização: [`.github/profile/README.md`](https://github.com/respublica-br/.github/blob/master/profile/README.md)
