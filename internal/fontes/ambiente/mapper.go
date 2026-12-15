package ambiente

import (
	"fmt"
	"strings"
)

type fieldValue struct {
	raw          string
	isJSONNumber bool
}

type fieldSource interface {
	get(aliases ...string) string
	getMoney(aliases ...string) (val fieldValue, ok bool)
}

var (
	autoOrgaoAliases = []string{
		"ORGAO", "SIGLA ORGAO", "ORGAO AUTUADOR", "INSTITUTO", "AGENCIA",
	}
	autoNumeroAliases = []string{
		"NUM AUTO INFRACAO", "NUMERO AUTO", "NUMERO AUTO INFRACAO", "CD AUTO INFRACAO",
		"SEQ AUTO INFRACAO", "NUM AI", "AUTO INFRACAO", "NR AUTO INFRACAO",
		"NUMERO DO AUTO", "N AUTO", "NUMERO",
	}
	autoSerieAliases = []string{
		"SER AUTO INFRACAO", "SERIE", "SERIE AUTO", "SERIE AI",
	}
	autoProcessoAliases = []string{
		"NUM PROCESSO", "NUMERO PROCESSO", "PROCESSO", "NR PROCESSO", "N PROCESSO",
	}
	autoAutuadoAliases = []string{
		"NOME INFRATOR", "NOM PESSOA", "RAZAO SOCIAL", "AUTUADO", "NOME AUTUADO",
		"INFRATOR", "NOME RAZAO SOCIAL", "INTERESSADO", "NOME",
	}
	autoCPFCNPJAliases = []string{
		"CPF CNPJ INFRATOR", "CPF CNPJ", "CNPJ CPF", "NUM CPF CNPJ", "CPF OU CNPJ",
		"DOCUMENTO", "NR CPF CNPJ", "CPF", "CNPJ", "NUM PESSOA",
	}
	municipioIBGEAliases = []string{
		"COD MUNICIPIO", "CD MUNICIPIO", "COD IBGE", "CODIGO IBGE",
		"COD MUNICIPIO IBGE", "CODIGO MUNICIPIO", "CODIGO MUNICIPIO IBGE",
		"MUNICIPIO IBGE", "IBGE", "CD MUN", "COD MUN", "CO MUNICIPIO",
	}
	municipioAliases = []string{
		"MUNICIPIO", "NOM MUNICIPIO", "NOME MUNICIPIO", "NM MUNICIPIO",
		"DES MUNICIPIO", "CIDADE",
	}
	ufAliases = []string{
		"UF", "SIGLA UF", "SG UF", "ESTADO",
	}
	valorMultaAliases = []string{
		"VAL AUTO INFRACAO", "VALOR MULTA", "VL MULTA", "VAL MULTA",
		"VALOR DO AUTO", "VALOR AUTO", "VALOR", "VL AUTO", "VALOR MULTA R",
	}
	dataAutoAliases = []string{
		"DAT HORA AUTO INFRACAO", "DATA AUTO", "DAT AUTO INFRACAO",
		"DT AUTO INFRACAO", "DT AUTO", "DATA INFRACAO", "DATA AUTUACAO",
		"DATA LAVRATURA", "DATA",
	}
	enquadramentoAliases = []string{
		"DES ENQUADRAMENTO", "ENQUADRAMENTO", "ARTIGO", "FUNDAMENTO LEGAL",
		"BASE LEGAL", "DISPOSITIVO LEGAL",
	}
	tipoInfracaoAliases = []string{
		"TIPO INFRACAO", "TP INFRACAO", "CATEGORIA INFRACAO", "TEMA",
		"DES TIPO INFRACAO", "TIPO",
	}
	autoDescricaoAliases = []string{
		"DES INFRACAO", "DESCRICAO INFRACAO", "DESCRICAO", "DES AUTO INFRACAO",
		"OBJETO", "RESUMO",
	}
	autoSituacaoAliases = []string{
		"STATUS DEBITO", "SITUACAO DEBITO", "DES STATUS FORMULARIO",
		"SITUACAO", "STATUS",
	}
	unidadeAliases = []string{
		"UNIDADE", "UNIDADE IBAMA", "UNIDADE ICMBIO", "DES UNIDADE",
		"SUPERINTENDENCIA",
	}
	autoLatitudeAliases = []string{
		"NUM LATITUDE AUTO", "LATITUDE", "LAT", "NU LATITUDE", "Y",
	}
	autoLongitudeAliases = []string{
		"NUM LONGITUDE AUTO", "LONGITUDE", "LON", "LONG", "NU LONGITUDE", "X",
	}

	embargoTermoAliases = []string{
		"NUM TAD", "NUMERO TAD", "SEQ TAD", "NUM TERMO EMBARGO",
		"NUMERO TERMO EMBARGO", "NUMERO TERMO", "TERMO EMBARGO", "NUM TERMO",
		"NR TERMO", "ID EMBARGO", "CODIGO EMBARGO", "TERMO",
	}
	embargoAutuadoAliases = []string{
		"NOME EMBARGADO", "NOME INFRATOR", "NOM PESSOA", "RAZAO SOCIAL",
		"AUTUADO", "NOME AUTUADO", "EMBARGADO", "INFRATOR", "NOME",
	}
	embargoCPFCNPJAliases = []string{
		"CPF CNPJ EMBARGADO", "CPF CNPJ INFRATOR", "CPF CNPJ", "CNPJ CPF",
		"NUM CPF CNPJ", "CPF OU CNPJ", "DOCUMENTO", "NR CPF CNPJ", "CPF", "CNPJ",
	}
	embargoAreaAliases = []string{
		"QTD AREA DESMATADA", "AREA EMBARGADA", "AREA HA", "AREA EMBARGADA HA",
		"QTD AREA", "AREA TOTAL", "HECTARES", "AREA",
	}
	embargoDataAliases = []string{
		"DAT EMBARGO", "DATA EMBARGO", "DT EMBARGO", "DAT TERMO", "DATA TERMO",
		"DAT HORA EMBARGO", "DATA",
	}
	embargoSituacaoAliases = []string{
		"SIT DESMATAMENTO", "SITUACAO", "STATUS", "SITUACAO TERMO",
		"SITUACAO EMBARGO", "STATUS EMBARGO",
	}
	embargoCodigoUCAliases = []string{
		"COD UC", "CODIGO UC", "CD UC", "CNUC", "COD CNUC",
	}
	embargoNomeUCAliases = []string{
		"NOME UC", "NOM UC", "UNIDADE CONSERVACAO", "NM UC", "UC",
	}
	embargoBiomaAliases = []string{
		"BIOMA", "DES BIOMA", "NM BIOMA",
	}
	embargoDescricaoAliases = []string{
		"DES TAD", "DES INFRACAO", "DESCRICAO", "DES LOCALIZACAO",
		"NOME IMOVEL", "IMOVEL", "OBSERVACAO",
	}
	embargoLatitudeAliases = []string{
		"NUM LATITUDE TAD", "NUM LATITUDE AUTO", "LATITUDE", "LAT", "NU LATITUDE", "Y",
	}
	embargoLongitudeAliases = []string{
		"NUM LONGITUDE TAD", "NUM LONGITUDE AUTO", "LONGITUDE", "LON", "LONG", "NU LONGITUDE", "X",
	}
	embargoGeometriaAliases = []string{
		"GEOMETRIA", "WKT", "GEOM WKT", "GEOM", "THE GEOM", "GEOMETRY",
	}
)

func resolveOrgao(rowOrgao string, defaultOrgao Orgao) Orgao {
	if rowOrgao != "" {
		if parsed, err := ParseOrgao(rowOrgao); err == nil {
			return parsed
		}
		return Orgao(strings.ToUpper(rowOrgao))
	}
	return defaultOrgao
}

func mapToAutoInfracao(src fieldSource, defaultOrgao Orgao, sourceURL string, rowIdx int) (AutoInfracao, error) {
	orgao := resolveOrgao(src.get(autoOrgaoAliases...), defaultOrgao)
	numAuto := src.get(autoNumeroAliases...)
	doc, masked := normalizeCPFCNPJ(src.get(autoCPFCNPJAliases...))
	dataISO, dataRaw := normalizeDate(src.get(dataAutoAliases...))

	var valorCents int64
	var valorRaw string
	var valorValid bool
	if mv, ok := src.getMoney(valorMultaAliases...); ok {
		var err error
		valorCents, valorRaw, valorValid, err = parseMoneyField(mv.raw, mv.isJSONNumber)
		if err != nil {
			return AutoInfracao{}, err
		}
	}

	prefix := strings.ToLower(string(orgao))
	if prefix == "" {
		prefix = "ambiente"
	}

	return AutoInfracao{
		Orgao:            orgao,
		NumeroAuto:       numAuto,
		Serie:            src.get(autoSerieAliases...),
		NumeroProcesso:   src.get(autoProcessoAliases...),
		Autuado:          src.get(autoAutuadoAliases...),
		CPFCNPJ:          doc,
		CPFCNPJMascarado: masked,
		MunicipioIBGE:    normalizeMunicipioIBGE(src.get(municipioIBGEAliases...)),
		Municipio:        src.get(municipioAliases...),
		UF:               normalizeUF(src.get(ufAliases...)),
		ValorMultaCents:  valorCents,
		ValorMultaRaw:    valorRaw,
		ValorMultaValido: valorValid,
		DataAuto:         dataISO,
		DataAutoRaw:      dataRaw,
		Enquadramento:    src.get(enquadramentoAliases...),
		TipoInfracao:     src.get(tipoInfracaoAliases...),
		Descricao:        src.get(autoDescricaoAliases...),
		Situacao:         src.get(autoSituacaoAliases...),
		Unidade:          src.get(unidadeAliases...),
		Latitude:         src.get(autoLatitudeAliases...),
		Longitude:        src.get(autoLongitudeAliases...),
		SourceURL:        sourceURL,
		SourceRecord:     firstNonEmpty(numAuto, doc, fmt.Sprintf("%s:auto:%d", prefix, rowIdx)),
	}, nil
}

func mapToAreaEmbargada(src fieldSource, defaultOrgao Orgao, sourceURL string, rowIdx int, geom string, ptLat, ptLon string) (AreaEmbargada, error) {
	orgao := resolveOrgao(src.get(autoOrgaoAliases...), defaultOrgao)
	numTermo := src.get(embargoTermoAliases...)
	numAuto := src.get(autoNumeroAliases...)
	doc, masked := normalizeCPFCNPJ(src.get(embargoCPFCNPJAliases...))
	dataEmbISO, dataEmbRaw := normalizeDate(src.get(embargoDataAliases...))
	dataAutoISO, dataAutoRaw := normalizeDate(src.get(dataAutoAliases...))

	var valorCents int64
	var valorRaw string
	var valorValid bool
	if mv, ok := src.getMoney(valorMultaAliases...); ok {
		var err error
		valorCents, valorRaw, valorValid, err = parseMoneyField(mv.raw, mv.isJSONNumber)
		if err != nil {
			return AreaEmbargada{}, err
		}
	}

	prefix := strings.ToLower(string(orgao))
	if prefix == "" {
		prefix = "ambiente"
	}

	return AreaEmbargada{
		Orgao:            orgao,
		NumeroTermo:      numTermo,
		NumeroAuto:       numAuto,
		NumeroProcesso:   src.get(autoProcessoAliases...),
		Autuado:          src.get(embargoAutuadoAliases...),
		CPFCNPJ:          doc,
		CPFCNPJMascarado: masked,
		MunicipioIBGE:    normalizeMunicipioIBGE(src.get(municipioIBGEAliases...)),
		Municipio:        src.get(municipioAliases...),
		UF:               normalizeUF(src.get(ufAliases...)),
		AreaEmbargadaHa:  src.get(embargoAreaAliases...),
		DataEmbargo:      dataEmbISO,
		DataEmbargoRaw:   dataEmbRaw,
		DataAuto:         dataAutoISO,
		DataAutoRaw:      dataAutoRaw,
		ValorMultaCents:  valorCents,
		ValorMultaRaw:    valorRaw,
		ValorMultaValido: valorValid,
		Situacao:         src.get(embargoSituacaoAliases...),
		Unidade:          src.get(unidadeAliases...),
		CodigoUC:         src.get(embargoCodigoUCAliases...),
		NomeUC:           src.get(embargoNomeUCAliases...),
		Bioma:            src.get(embargoBiomaAliases...),
		Descricao:        src.get(embargoDescricaoAliases...),
		Latitude:         firstNonEmpty(src.get(embargoLatitudeAliases...), ptLat),
		Longitude:        firstNonEmpty(src.get(embargoLongitudeAliases...), ptLon),
		Geometria:        firstNonEmpty(src.get(embargoGeometriaAliases...), geom),
		SourceURL:        sourceURL,
		SourceRecord:     firstNonEmpty(numTermo, numAuto, doc, fmt.Sprintf("%s:embargo:%d", prefix, rowIdx)),
	}, nil
}
