package pgfn

import (
	"strings"
	"unicode"
)

// Base identifies one of PGFN's three open-data Dívida Ativa registries.
type Base string

const (
	// BaseNaoPrevidenciario represents Dívida Ativa da União (Não Previdenciária / SIDA).
	BaseNaoPrevidenciario Base = "NAO_PREVIDENCIARIO"

	// BasePrevidenciario represents Dívida Ativa Previdenciária.
	BasePrevidenciario Base = "PREVIDENCIARIO"

	// BaseFGTS represents Dívida Ativa do FGTS.
	BaseFGTS Base = "FGTS"
)

// Exigibilidade represents the legal enforceability status of a PGFN enrollment,
// explicitly separating collectable ("exigível") entries from guaranteed,
// suspended, installment-plan ("parcelado"), or extinguished entries.
type Exigibilidade string

const (
	// ExigibilidadeExigivel indicates an active, enforceable/collectable enrollment.
	ExigibilidadeExigivel Exigibilidade = "EXIGIVEL"

	// ExigibilidadeGarantido indicates an enrollment backed by a guarantee (e.g. penhora, fiança, seguro).
	ExigibilidadeGarantido Exigibilidade = "GARANTIDO"

	// ExigibilidadeSuspenso indicates an enrollment with suspended enforceability (e.g. judicial order).
	ExigibilidadeSuspenso Exigibilidade = "SUSPENSO"

	// ExigibilidadeParcelado indicates an enrollment under an active installment/transaction plan.
	ExigibilidadeParcelado Exigibilidade = "PARCELADO"

	// ExigibilidadeExtinto indicates a settled, canceled, or extinguished enrollment.
	ExigibilidadeExtinto Exigibilidade = "EXTINTO"

	// ExigibilidadeDesconhecida indicates an unrecognized or absent enforceability status.
	// Callers must never treat unknown statuses as ExigibilidadeExigivel.
	ExigibilidadeDesconhecida Exigibilidade = "DESCONHECIDA"
)

// Inscricao represents a single PGFN Dívida Ativa enrollment row.
type Inscricao struct {
	CPFCNPJ               string        `json:"cpfCnpj"`
	NomeDevedor           string        `json:"nomeDevedor"`
	TipoPessoa            string        `json:"tipoPessoa,omitempty"`
	TipoDevedor           string        `json:"tipoDevedor,omitempty"`
	UF                    string        `json:"uf,omitempty"`
	UnidadeResponsavel    string        `json:"unidadeResponsavel,omitempty"`
	NumeroInscricao       string        `json:"numeroInscricao"`
	TipoSituacaoInscricao string        `json:"tipoSituacaoInscricao,omitempty"`
	SituacaoInscricao     string        `json:"situacaoInscricao,omitempty"`
	Exigibilidade         Exigibilidade `json:"exigibilidade"`
	ReceitaPrincipal      string        `json:"receitaPrincipal,omitempty"`
	DataInscricao         string        `json:"dataInscricao,omitempty"`
	IndicadorAjuizado     bool          `json:"indicadorAjuizado"`
	IndicadorAjuizadoRaw  string        `json:"indicadorAjuizadoRaw,omitempty"`
	ValorConsolidadoCents int64         `json:"valorConsolidadoCents"`
	ValorConsolidadoTexto string        `json:"valorConsolidadoTexto,omitempty"`
	Base                  Base          `json:"base,omitempty"`
	Ano                   int           `json:"ano,omitempty"`
	Trimestre             int           `json:"trimestre,omitempty"`
	SourceURL             string        `json:"sourceUrl,omitempty"`
	SourceRecord          string        `json:"sourceRecord,omitempty"`
}

// IsExigivel reports whether the enrollment is explicitly classified as ExigibilidadeExigivel.
func (i Inscricao) IsExigivel() bool {
	return i.Exigibilidade == ExigibilidadeExigivel
}

// ClassificarExigibilidade classifies PGFN's TipoSituacaoInscricao and SituacaoInscricao
// into an explicit Exigibilidade status without defaulting unrecognized values to EXIGIVEL.
func ClassificarExigibilidade(tipoSituacao, situacao string) Exigibilidade {
	combined := normalizeUpperASCII(tipoSituacao + " " + situacao)
	if combined == "" {
		return ExigibilidadeDesconhecida
	}

	if containsAny(combined, "SUSPENS", "DECISAO JUDICIAL", "LIMINAR", "DEPOSITO JUDICIAL") {
		return ExigibilidadeSuspenso
	}
	if containsAny(combined, "GARANTID", "GARANTIA", "PENHORA", "FIANCA", "SEGURO GARANTIA") {
		return ExigibilidadeGarantido
	}
	if containsAny(combined, "PARCELAD", "PARCELAMENTO", "TRANSACAO", "REFIS", "PAES", "PERT", "NEGOCIAD") {
		return ExigibilidadeParcelado
	}
	if containsAny(combined, "EXTINT", "BAIXAD", "CANCELAD", "QUITAD", "LIQUIDAD") {
		return ExigibilidadeExtinto
	}
	if containsAny(combined, "EM COBRANCA", "COBRANCA", "IRREGULAR", "EXIGIVEL", "ATIVA AJUIZADA", "ATIVA NAO AJUIZADA") {
		return ExigibilidadeExigivel
	}

	return ExigibilidadeDesconhecida
}

func containsAny(haystack string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}

func normalizeUpperASCII(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		r = foldAccent(unicode.ToUpper(r))
		if unicode.IsSpace(r) {
			if !lastSpace && sb.Len() > 0 {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		lastSpace = false
		sb.WriteRune(r)
	}
	return strings.TrimSpace(sb.String())
}

func foldAccent(r rune) rune {
	switch r {
	case 'Á', 'À', 'Â', 'Ã', 'Ä':
		return 'A'
	case 'É', 'È', 'Ê', 'Ë':
		return 'E'
	case 'Í', 'Ì', 'Î', 'Ï':
		return 'I'
	case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
		return 'O'
	case 'Ú', 'Ù', 'Û', 'Ü':
		return 'U'
	case 'Ç':
		return 'C'
	case 'Ñ':
		return 'N'
	default:
		return r
	}
}
