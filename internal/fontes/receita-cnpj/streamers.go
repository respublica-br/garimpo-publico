package receitacnpj

import (
	"context"
	"io"
)

const (
	empresasCols         = 7
	estabelecimentosCols = 30
	sociosCols           = 11
	simplesCols          = 7
	dominioCols          = 2
)

func (c *Client) streamArchiveCSV(ctx context.Context, url, snapshot string, minCols int, fn func([]string) error) error {
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	return c.streamZIPArchive(ctx, url, cleanSnapshot, func(_ string, r io.Reader) error {
		return streamPositionalCSV(r, minCols, fn)
	})
}

// StreamEmpresasShard streams Empresa records from Empresas{shard}.zip for the given YYYY-MM snapshot.
func (c *Client) StreamEmpresasShard(ctx context.Context, snapshot string, shard int, fn func(Empresa) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	url, err := c.EmpresasURL(cleanSnapshot, shard)
	if err != nil {
		return err
	}
	return c.streamArchiveCSV(ctx, url, cleanSnapshot, empresasCols, func(rec []string) error {
		capitalRaw := field(rec, 4)
		capitalCents, err := parseOptionalCents(capitalRaw)
		if err != nil {
			return err
		}
		return fn(Empresa{
			Snapshot:                  cleanSnapshot,
			CNPJBasico:                field(rec, 0),
			RazaoSocial:               field(rec, 1),
			NaturezaJuridica:          field(rec, 2),
			QualificacaoResponsavel:   field(rec, 3),
			CapitalSocialCents:        capitalCents,
			CapitalSocialRaw:          capitalRaw,
			Porte:                     field(rec, 5),
			EnteFederativoResponsavel: field(rec, 6),
		})
	})
}

// StreamEmpresas streams Empresa records across all 10 shards (0..9) for the given YYYY-MM snapshot.
func (c *Client) StreamEmpresas(ctx context.Context, snapshot string, fn func(Empresa) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	for shard := 0; shard < ShardCount; shard++ {
		if err := c.StreamEmpresasShard(ctx, snapshot, shard, fn); err != nil {
			return err
		}
	}
	return nil
}

// StreamEstabelecimentosShard streams Estabelecimento records from Estabelecimentos{shard}.zip
// for the given YYYY-MM snapshot.
func (c *Client) StreamEstabelecimentosShard(ctx context.Context, snapshot string, shard int, fn func(Estabelecimento) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	url, err := c.EstabelecimentosURL(cleanSnapshot, shard)
	if err != nil {
		return err
	}
	return c.streamArchiveCSV(ctx, url, cleanSnapshot, estabelecimentosCols, func(rec []string) error {
		basico := field(rec, 0)
		ordem := field(rec, 1)
		dv := field(rec, 2)
		return fn(Estabelecimento{
			Snapshot:                  cleanSnapshot,
			CNPJ:                      basico + ordem + dv,
			CNPJBasico:                basico,
			CNPJOrdem:                 ordem,
			CNPJDV:                    dv,
			IdentificadorMatrizFilial: field(rec, 3),
			NomeFantasia:              field(rec, 4),
			SituacaoCadastral:         field(rec, 5),
			DataSituacaoCadastral:     cleanDate(field(rec, 6)),
			MotivoSituacaoCadastral:   field(rec, 7),
			CidadeExterior:            field(rec, 8),
			Pais:                      field(rec, 9),
			DataInicioAtividade:       cleanDate(field(rec, 10)),
			CNAEFiscalPrincipal:       field(rec, 11),
			CNAEsSecundarios:          splitCNAEs(field(rec, 12)),
			TipoLogradouro:            field(rec, 13),
			Logradouro:                field(rec, 14),
			Numero:                    field(rec, 15),
			Complemento:               field(rec, 16),
			Bairro:                    field(rec, 17),
			CEP:                       field(rec, 18),
			UF:                        field(rec, 19),
			MunicipioRFB:              field(rec, 20),
			DDD1:                      field(rec, 21),
			Telefone1:                 field(rec, 22),
			DDD2:                      field(rec, 23),
			Telefone2:                 field(rec, 24),
			DDDFax:                    field(rec, 25),
			Fax:                       field(rec, 26),
			Email:                     field(rec, 27),
			SituacaoEspecial:          field(rec, 28),
			DataSituacaoEspecial:      cleanDate(field(rec, 29)),
		})
	})
}

// StreamEstabelecimentos streams Estabelecimento records across all 10 shards (0..9)
// for the given YYYY-MM snapshot.
func (c *Client) StreamEstabelecimentos(ctx context.Context, snapshot string, fn func(Estabelecimento) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	for shard := 0; shard < ShardCount; shard++ {
		if err := c.StreamEstabelecimentosShard(ctx, snapshot, shard, fn); err != nil {
			return err
		}
	}
	return nil
}

// StreamSociosShard streams Socio (QSA) records from Socios{shard}.zip for the given YYYY-MM snapshot.
// Masked CPFs (e.g. "***123456**") are preserved verbatim without unmasking.
func (c *Client) StreamSociosShard(ctx context.Context, snapshot string, shard int, fn func(Socio) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	url, err := c.SociosURL(cleanSnapshot, shard)
	if err != nil {
		return err
	}
	return c.streamArchiveCSV(ctx, url, cleanSnapshot, sociosCols, func(rec []string) error {
		return fn(Socio{
			Snapshot:                  cleanSnapshot,
			CNPJBasico:                field(rec, 0),
			IdentificadorSocio:        field(rec, 1),
			NomeSocio:                 field(rec, 2),
			CPFCNPJSocio:              field(rec, 3),
			QualificacaoSocio:         field(rec, 4),
			DataEntradaSociedade:      cleanDate(field(rec, 5)),
			Pais:                      field(rec, 6),
			RepresentanteLegalCPF:     field(rec, 7),
			NomeRepresentante:         field(rec, 8),
			QualificacaoRepresentante: field(rec, 9),
			FaixaEtaria:               field(rec, 10),
		})
	})
}

// StreamSocios streams Socio (QSA) records across all 10 shards (0..9) for the given YYYY-MM snapshot.
func (c *Client) StreamSocios(ctx context.Context, snapshot string, fn func(Socio) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	for shard := 0; shard < ShardCount; shard++ {
		if err := c.StreamSociosShard(ctx, snapshot, shard, fn); err != nil {
			return err
		}
	}
	return nil
}

// StreamSimples streams Simples Nacional / MEI records from Simples.zip for the given YYYY-MM snapshot.
func (c *Client) StreamSimples(ctx context.Context, snapshot string, fn func(Simples) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	url, err := c.SimplesURL(cleanSnapshot)
	if err != nil {
		return err
	}
	return c.streamArchiveCSV(ctx, url, cleanSnapshot, simplesCols, func(rec []string) error {
		return fn(Simples{
			Snapshot:            cleanSnapshot,
			CNPJBasico:          field(rec, 0),
			OpcaoSimples:        field(rec, 1),
			DataOpcaoSimples:    cleanDate(field(rec, 2)),
			DataExclusaoSimples: cleanDate(field(rec, 3)),
			OpcaoMEI:            field(rec, 4),
			DataOpcaoMEI:        cleanDate(field(rec, 5)),
			DataExclusaoMEI:     cleanDate(field(rec, 6)),
		})
	})
}

// StreamDominio streams code-description records from the specified RFB domain table ZIP
// for the given YYYY-MM snapshot.
func (c *Client) StreamDominio(ctx context.Context, snapshot string, kind DominioKind, fn func(Dominio) error) error {
	if c == nil || c.httpClient == nil {
		return ErrNilClient
	}
	if fn == nil {
		return ErrNilCallback
	}
	cleanSnapshot, err := ParseSnapshot(snapshot)
	if err != nil {
		return err
	}
	url, err := c.DominioURL(cleanSnapshot, kind)
	if err != nil {
		return err
	}
	return c.streamArchiveCSV(ctx, url, cleanSnapshot, dominioCols, func(rec []string) error {
		return fn(Dominio{
			Snapshot:  cleanSnapshot,
			Codigo:    field(rec, 0),
			Descricao: field(rec, 1),
		})
	})
}

// StreamCNAEs streams CNAE domain entries from Cnaes.zip.
func (c *Client) StreamCNAEs(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioCNAE, fn)
}

// StreamMunicipios streams RFB/TOM municipality entries from Municipios.zip.
func (c *Client) StreamMunicipios(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioMunicipio, fn)
}

// StreamNaturezas streams legal nature entries from Naturezas.zip.
func (c *Client) StreamNaturezas(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioNatureza, fn)
}

// StreamQualificacoes streams partner/representative qualification entries from Qualificacoes.zip.
func (c *Client) StreamQualificacoes(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioQualificacao, fn)
}

// StreamPaises streams country entries from Paises.zip.
func (c *Client) StreamPaises(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioPais, fn)
}

// StreamMotivos streams cadastral status reason entries from Motivos.zip.
func (c *Client) StreamMotivos(ctx context.Context, snapshot string, fn func(Dominio) error) error {
	return c.StreamDominio(ctx, snapshot, DominioMotivo, fn)
}
