package transparenciamunicipal

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Fornecedor identifies the municipal transparency portal software vendor or standard.
type Fornecedor string

const (
	// FornecedorSAPL identifies an Interlegis SAPL legislative portal instance.
	FornecedorSAPL Fornecedor = "sapl"
	// FornecedorFiorilli identifies a Fiorilli Software municipal transparency portal.
	FornecedorFiorilli Fornecedor = "fiorilli"
	// FornecedorElotech identifies an Elotech/OXY municipal transparency portal.
	FornecedorElotech Fornecedor = "elotech"
	// FornecedorIPM identifies an IPM Sistemas / Atende.Net municipal portal.
	FornecedorIPM Fornecedor = "ipm"
	// FornecedorBetha identifies a Betha Sistemas municipal portal.
	FornecedorBetha Fornecedor = "betha"
	// FornecedorPNTP identifies a Radar/Atricon PNTP metadata source.
	FornecedorPNTP Fornecedor = "pntp"
	// FornecedorProprio identifies a custom municipal portal outside standard vendors.
	FornecedorProprio Fornecedor = "proprio"
)

// StatusCobertura describes the measured collection status of a municipal portal.
type StatusCobertura string

const (
	// CoberturaConfirmada indicates a verified, accessible structured endpoint.
	CoberturaConfirmada StatusCobertura = "confirmada"
	// CoberturaParcial indicates only part of the expected datasets or years is exposed.
	CoberturaParcial StatusCobertura = "parcial"
	// CoberturaIndisponivel indicates the portal or API endpoint is offline or absent.
	CoberturaIndisponivel StatusCobertura = "indisponivel"
	// CoberturaBloqueada indicates automated access is blocked (e.g. HTTP 403 or CAPTCHA),
	// requiring formal LAI request rather than automated bypass.
	CoberturaBloqueada StatusCobertura = "bloqueada"
	// CoberturaNaoVerificada indicates an unverified mapping pending technical validation.
	CoberturaNaoVerificada StatusCobertura = "nao_verificada"
)

var ibgeUFPrefix = map[string]string{
	"11": "RO", "12": "AC", "13": "AM", "14": "RR", "15": "PA", "16": "AP", "17": "TO",
	"21": "MA", "22": "PI", "23": "CE", "24": "RN", "25": "PB", "26": "PE", "27": "AL", "28": "SE", "29": "BA",
	"31": "MG", "32": "ES", "33": "RJ", "35": "SP",
	"41": "PR", "42": "SC", "43": "RS",
	"50": "MS", "51": "MT", "52": "GO", "53": "DF",
}

// ValidateCodigoIBGE normalizes and validates a 7-digit IBGE municipality code.
func ValidateCodigoIBGE(codigo string) (string, error) {
	trimmed := strings.TrimSpace(codigo)
	if len(trimmed) != 7 {
		return "", fmt.Errorf("%w: expected 7 digits, got %q", ErrInvalidCodigoIBGE, codigo)
	}
	allZero := true
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return "", fmt.Errorf("%w: non-digit character in %q", ErrInvalidCodigoIBGE, codigo)
		}
		if trimmed[i] != '0' {
			allZero = false
		}
	}
	if allZero {
		return "", fmt.Errorf("%w: %q cannot be all zeros", ErrInvalidCodigoIBGE, codigo)
	}
	return trimmed, nil
}

// UFDoCodigoIBGE returns the Brazilian state abbreviation (UF) inferred from the
// first two digits of a valid 7-digit IBGE municipality code.
func UFDoCodigoIBGE(codigo string) (string, bool) {
	norm, err := ValidateCodigoIBGE(codigo)
	if err != nil {
		return "", false
	}
	uf, ok := ibgeUFPrefix[norm[:2]]
	return uf, ok
}

// InstanciaMunicipal maps a municipality (by IBGE code) to a transparency portal
// vendor, base URL, and verified coverage state.
type InstanciaMunicipal struct {
	CodigoIBGE        string          `json:"codigo_ibge"`
	Municipio         string          `json:"municipio"`
	UF                string          `json:"uf"`
	Casa              string          `json:"casa,omitempty"`
	Fornecedor        Fornecedor      `json:"fornecedor"`
	BaseURL           string          `json:"base_url"`
	IDEntidade        string          `json:"id_entidade,omitempty"`
	StatusCobertura   StatusCobertura `json:"status_cobertura"`
	ModulosSuportados []string        `json:"modulos_suportados,omitempty"`
	VerificadoEm      string          `json:"verificado_em,omitempty"`
	Observacao        string          `json:"observacao,omitempty"`
}

// Validate checks that the instance carries a valid IBGE code, vendor, status,
// and HTTP/HTTPS base URL (when not indisponivel).
func (i InstanciaMunicipal) Validate() error {
	if _, err := ValidateCodigoIBGE(i.CodigoIBGE); err != nil {
		return err
	}
	if !isValidFornecedor(i.Fornecedor) {
		return fmt.Errorf("%w: unsupported fornecedor %q", ErrInvalidParams, i.Fornecedor)
	}
	if !isValidStatusCobertura(i.StatusCobertura) {
		return fmt.Errorf("%w: unsupported status_cobertura %q", ErrInvalidParams, i.StatusCobertura)
	}
	if strings.TrimSpace(i.BaseURL) != "" {
		if _, err := validateHTTPBaseURL(i.BaseURL); err != nil {
			return err
		}
	} else if i.StatusCobertura == CoberturaConfirmada || i.StatusCobertura == CoberturaParcial {
		return fmt.Errorf("%w: base_url is required when status_cobertura is %q", ErrInvalidParams, i.StatusCobertura)
	}
	if uf := strings.TrimSpace(i.UF); uf != "" && len(uf) != 2 {
		return fmt.Errorf("%w: uf must be 2 letters, got %q", ErrInvalidParams, i.UF)
	}
	return nil
}

// DiretorioMunicipal is an in-memory registry mapping IBGE municipality codes
// to transparency portal instances and explicit coverage statuses.
type DiretorioMunicipal struct {
	porIBGE map[string][]InstanciaMunicipal
}

// NewDiretorioMunicipal creates an empty municipal portal directory.
func NewDiretorioMunicipal() *DiretorioMunicipal {
	return &DiretorioMunicipal{
		porIBGE: make(map[string][]InstanciaMunicipal),
	}
}

// Registrar validates and registers (or updates by IBGE code + fornecedor + casa)
// a municipal portal instance in the directory.
func (d *DiretorioMunicipal) Registrar(inst InstanciaMunicipal) error {
	if d == nil {
		return fmt.Errorf("%w: directory must not be nil", ErrInvalidConfig)
	}
	code, err := ValidateCodigoIBGE(inst.CodigoIBGE)
	if err != nil {
		return err
	}
	inst.CodigoIBGE = code
	inst.Municipio = strings.TrimSpace(inst.Municipio)
	inst.UF = strings.ToUpper(strings.TrimSpace(inst.UF))
	if inst.UF == "" {
		if inferred, ok := UFDoCodigoIBGE(code); ok {
			inst.UF = inferred
		}
	}
	inst.Casa = strings.TrimSpace(inst.Casa)
	if inst.StatusCobertura == "" {
		inst.StatusCobertura = CoberturaNaoVerificada
	}
	if trimmedURL := strings.TrimSpace(inst.BaseURL); trimmedURL != "" {
		inst.BaseURL = strings.TrimRight(trimmedURL, "/")
	}
	if err := inst.Validate(); err != nil {
		return err
	}

	entries := d.porIBGE[code]
	for idx, existing := range entries {
		if existing.Fornecedor == inst.Fornecedor && strings.EqualFold(existing.Casa, inst.Casa) {
			entries[idx] = cloneInstancia(inst)
			d.porIBGE[code] = entries
			return nil
		}
	}
	d.porIBGE[code] = append(entries, cloneInstancia(inst))
	return nil
}

// BuscarPorIBGE returns all registered portal instances for a given IBGE code.
func (d *DiretorioMunicipal) BuscarPorIBGE(codigoIBGE string) ([]InstanciaMunicipal, error) {
	if d == nil {
		return nil, fmt.Errorf("%w: directory must not be nil", ErrInvalidConfig)
	}
	code, err := ValidateCodigoIBGE(codigoIBGE)
	if err != nil {
		return nil, err
	}
	entries := d.porIBGE[code]
	out := make([]InstanciaMunicipal, len(entries))
	for i, e := range entries {
		out[i] = cloneInstancia(e)
	}
	return out, nil
}

// BuscarPorIBGEFornecedor returns the first instance matching both IBGE code and vendor.
func (d *DiretorioMunicipal) BuscarPorIBGEFornecedor(codigoIBGE string, fornecedor Fornecedor) (InstanciaMunicipal, bool, error) {
	entries, err := d.BuscarPorIBGE(codigoIBGE)
	if err != nil {
		return InstanciaMunicipal{}, false, err
	}
	for _, e := range entries {
		if e.Fornecedor == fornecedor {
			return e, true, nil
		}
	}
	return InstanciaMunicipal{}, false, nil
}

// ListarPorFornecedor returns all registered instances matching fornecedor, sorted by IBGE code.
func (d *DiretorioMunicipal) ListarPorFornecedor(fornecedor Fornecedor) []InstanciaMunicipal {
	if d == nil {
		return nil
	}
	codes := d.sortedCodes()
	var out []InstanciaMunicipal
	for _, code := range codes {
		for _, e := range d.porIBGE[code] {
			if e.Fornecedor == fornecedor {
				out = append(out, cloneInstancia(e))
			}
		}
	}
	return out
}

// ListarPorUF returns all registered instances matching state abbreviation uf, sorted by IBGE code.
func (d *DiretorioMunicipal) ListarPorUF(uf string) []InstanciaMunicipal {
	if d == nil {
		return nil
	}
	target := strings.ToUpper(strings.TrimSpace(uf))
	codes := d.sortedCodes()
	var out []InstanciaMunicipal
	for _, code := range codes {
		for _, e := range d.porIBGE[code] {
			if e.UF == target {
				out = append(out, cloneInstancia(e))
			}
		}
	}
	return out
}

// RelatorioCobertura summarizes explicit municipal coverage across a target list
// of IBGE municipality codes, keeping gaps and blocked portals explicit.
type RelatorioCobertura struct {
	TotalAlvos     int                             `json:"total_alvos"`
	Confirmados    []string                        `json:"confirmados,omitempty"`
	Parciais       []string                        `json:"parciais,omitempty"`
	Bloqueados     []string                        `json:"bloqueados,omitempty"`
	Indisponiveis  []string                        `json:"indisponiveis,omitempty"`
	NaoVerificados []string                        `json:"nao_verificados,omitempty"`
	SemRegistro    []string                        `json:"sem_registro,omitempty"`
	PorFornecedor  map[Fornecedor]int              `json:"por_fornecedor,omitempty"`
	Detalhes       map[string][]InstanciaMunicipal `json:"detalhes,omitempty"`
}

// AvaliarCobertura evaluates portal coverage across codigosIBGE without hiding gaps.
// Duplicate target codes are deduplicated while preserving sorted IBGE ordering.
func (d *DiretorioMunicipal) AvaliarCobertura(codigosIBGE []string) (RelatorioCobertura, error) {
	if d == nil {
		return RelatorioCobertura{}, fmt.Errorf("%w: directory must not be nil", ErrInvalidConfig)
	}
	unique, err := normalizeUniqueIBGECodes(codigosIBGE)
	if err != nil {
		return RelatorioCobertura{}, err
	}

	rep := RelatorioCobertura{
		TotalAlvos:    len(unique),
		PorFornecedor: make(map[Fornecedor]int),
		Detalhes:      make(map[string][]InstanciaMunicipal, len(unique)),
	}

	for _, code := range unique {
		entries := d.porIBGE[code]
		if len(entries) == 0 {
			rep.SemRegistro = append(rep.SemRegistro, code)
			continue
		}

		copied := make([]InstanciaMunicipal, len(entries))
		best := CoberturaIndisponivel
		for idx, e := range entries {
			copied[idx] = cloneInstancia(e)
			rep.PorFornecedor[e.Fornecedor]++
			best = higherCoverageStatus(best, e.StatusCobertura)
		}
		rep.Detalhes[code] = copied

		switch best {
		case CoberturaConfirmada:
			rep.Confirmados = append(rep.Confirmados, code)
		case CoberturaParcial:
			rep.Parciais = append(rep.Parciais, code)
		case CoberturaBloqueada:
			rep.Bloqueados = append(rep.Bloqueados, code)
		case CoberturaNaoVerificada:
			rep.NaoVerificados = append(rep.NaoVerificados, code)
		default:
			rep.Indisponiveis = append(rep.Indisponiveis, code)
		}
	}

	return rep, nil
}

// ContratoMunicipal represents a normalized municipal procurement contract record
// linked to an explicit 7-digit IBGE municipality code and provenance metadata.
type ContratoMunicipal struct {
	CodigoIBGE           string     `json:"codigo_ibge"`
	Municipio            string     `json:"municipio,omitempty"`
	UF                   string     `json:"uf,omitempty"`
	FornecedorPortal     Fornecedor `json:"fornecedor_portal,omitempty"`
	IDEntidade           string     `json:"id_entidade,omitempty"`
	IDContrato           string     `json:"id_contrato"`
	Numero               string     `json:"numero"`
	Ano                  int        `json:"ano"`
	Processo             string     `json:"processo,omitempty"`
	Modalidade           string     `json:"modalidade,omitempty"`
	Objeto               string     `json:"objeto"`
	NomeContratado       string     `json:"nome_contratado"`
	DocumentoContratado  string     `json:"documento_contratado,omitempty"`
	ValorInicialCentavos int64      `json:"valor_inicial_centavos,omitempty"`
	ValorAtualCentavos   int64      `json:"valor_atual_centavos,omitempty"`
	DataAssinatura       string     `json:"data_assinatura,omitempty"`
	DataInicioVigencia   string     `json:"data_inicio_vigencia,omitempty"`
	DataFimVigencia      string     `json:"data_fim_vigencia,omitempty"`
	Situacao             string     `json:"situacao,omitempty"`
	SourceURL            string     `json:"source_url,omitempty"`
	SourceRecord         string     `json:"source_record,omitempty"`
}

// Validate checks that the contract carries a valid 7-digit IBGE code and
// non-negative year/identifiers.
func (c ContratoMunicipal) Validate() error {
	if _, err := ValidateCodigoIBGE(c.CodigoIBGE); err != nil {
		return err
	}
	if strings.TrimSpace(c.IDContrato) == "" && strings.TrimSpace(c.Numero) == "" {
		return fmt.Errorf("%w: contrato requires id_contrato or numero", ErrInvalidParams)
	}
	if c.Ano < 0 {
		return fmt.Errorf("%w: ano must be >= 0, got %d", ErrInvalidParams, c.Ano)
	}
	if c.FornecedorPortal != "" && !isValidFornecedor(c.FornecedorPortal) {
		return fmt.Errorf("%w: unsupported fornecedor_portal %q", ErrInvalidParams, c.FornecedorPortal)
	}
	return nil
}

// DespesaMunicipal represents a normalized municipal expenditure record
// (empenho, liquidação, or pagamento) linked to an explicit 7-digit IBGE code.
type DespesaMunicipal struct {
	CodigoIBGE             string     `json:"codigo_ibge"`
	Municipio              string     `json:"municipio,omitempty"`
	UF                     string     `json:"uf,omitempty"`
	FornecedorPortal       Fornecedor `json:"fornecedor_portal,omitempty"`
	IDEntidade             string     `json:"id_entidade,omitempty"`
	IDDespesa              string     `json:"id_despesa,omitempty"`
	Exercicio              int        `json:"exercicio"`
	NumeroEmpenho          string     `json:"numero_empenho"`
	Fase                   string     `json:"fase,omitempty"`
	Data                   string     `json:"data,omitempty"`
	Orgao                  string     `json:"orgao,omitempty"`
	UnidadeOrcamentaria    string     `json:"unidade_orcamentaria,omitempty"`
	Funcao                 string     `json:"funcao,omitempty"`
	Subfuncao              string     `json:"subfuncao,omitempty"`
	Programa               string     `json:"programa,omitempty"`
	ElementoDespesa        string     `json:"elemento_despesa,omitempty"`
	NomeFavorecido         string     `json:"nome_favorecido,omitempty"`
	DocumentoFavorecido    string     `json:"documento_favorecido,omitempty"`
	Historico              string     `json:"historico,omitempty"`
	ValorEmpenhadoCentavos int64      `json:"valor_empenhado_centavos,omitempty"`
	ValorLiquidadoCentavos int64      `json:"valor_liquidado_centavos,omitempty"`
	ValorPagoCentavos      int64      `json:"valor_pago_centavos,omitempty"`
	SourceURL              string     `json:"source_url,omitempty"`
	SourceRecord           string     `json:"source_record,omitempty"`
}

// Validate checks that the expenditure record carries a valid 7-digit IBGE code,
// positive fiscal year (Exercicio), and an identifier.
func (d DespesaMunicipal) Validate() error {
	if _, err := ValidateCodigoIBGE(d.CodigoIBGE); err != nil {
		return err
	}
	if d.Exercicio <= 0 {
		return fmt.Errorf("%w: exercicio must be > 0, got %d", ErrInvalidParams, d.Exercicio)
	}
	if strings.TrimSpace(d.IDDespesa) == "" && strings.TrimSpace(d.NumeroEmpenho) == "" {
		return fmt.Errorf("%w: despesa requires id_despesa or numero_empenho", ErrInvalidParams)
	}
	if d.FornecedorPortal != "" && !isValidFornecedor(d.FornecedorPortal) {
		return fmt.Errorf("%w: unsupported fornecedor_portal %q", ErrInvalidParams, d.FornecedorPortal)
	}
	return nil
}

// CoberturaRegistros measures explicit record coverage across target IBGE codes.
type CoberturaRegistros struct {
	TotalAlvos         int            `json:"total_alvos"`
	TotalRegistros     int            `json:"total_registros"`
	Cobertos           []string       `json:"cobertos,omitempty"`
	Descobertos        []string       `json:"descobertos,omitempty"`
	ExtrasForaAlvo     []string       `json:"extras_fora_alvo,omitempty"`
	ContagemPorCodigo  map[string]int `json:"contagem_por_codigo"`
	RegistrosSemCodigo int            `json:"registros_sem_codigo,omitempty"`
}

// AvaliarCoberturaContratos computes explicit IBGE coverage for a slice of contracts
// against codigosAlvo.
func AvaliarCoberturaContratos(codigosAlvo []string, contratos []ContratoMunicipal) (CoberturaRegistros, error) {
	codes := make([]string, len(contratos))
	for i, c := range contratos {
		codes[i] = c.CodigoIBGE
	}
	return avaliarCoberturaRegistros(codigosAlvo, codes)
}

// AvaliarCoberturaDespesas computes explicit IBGE coverage for a slice of expenditures
// against codigosAlvo.
func AvaliarCoberturaDespesas(codigosAlvo []string, despesas []DespesaMunicipal) (CoberturaRegistros, error) {
	codes := make([]string, len(despesas))
	for i, d := range despesas {
		codes[i] = d.CodigoIBGE
	}
	return avaliarCoberturaRegistros(codigosAlvo, codes)
}

func avaliarCoberturaRegistros(codigosAlvo, codigosRegistros []string) (CoberturaRegistros, error) {
	targets, err := normalizeUniqueIBGECodes(codigosAlvo)
	if err != nil {
		return CoberturaRegistros{}, err
	}

	targetSet := make(map[string]struct{}, len(targets))
	for _, code := range targets {
		targetSet[code] = struct{}{}
	}

	res := CoberturaRegistros{
		TotalAlvos:        len(targets),
		TotalRegistros:    len(codigosRegistros),
		ContagemPorCodigo: make(map[string]int),
	}

	extraSet := make(map[string]struct{})
	for _, raw := range codigosRegistros {
		code, err := ValidateCodigoIBGE(raw)
		if err != nil {
			res.RegistrosSemCodigo++
			continue
		}
		res.ContagemPorCodigo[code]++
		if _, ok := targetSet[code]; !ok {
			extraSet[code] = struct{}{}
		}
	}

	for _, code := range targets {
		if res.ContagemPorCodigo[code] > 0 {
			res.Cobertos = append(res.Cobertos, code)
		} else {
			res.Descobertos = append(res.Descobertos, code)
		}
	}

	for code := range extraSet {
		res.ExtrasForaAlvo = append(res.ExtrasForaAlvo, code)
	}
	slices.Sort(res.ExtrasForaAlvo)
	return res, nil
}

func (d *DiretorioMunicipal) sortedCodes() []string {
	codes := make([]string, 0, len(d.porIBGE))
	for code := range d.porIBGE {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}

func cloneInstancia(inst InstanciaMunicipal) InstanciaMunicipal {
	out := inst
	if len(inst.ModulosSuportados) > 0 {
		out.ModulosSuportados = slices.Clone(inst.ModulosSuportados)
	}
	return out
}

func normalizeUniqueIBGECodes(codigos []string) ([]string, error) {
	seen := make(map[string]struct{}, len(codigos))
	out := make([]string, 0, len(codigos))
	for _, raw := range codigos {
		code, err := ValidateCodigoIBGE(raw)
		if err != nil {
			return nil, err
		}
		if _, exists := seen[code]; exists {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	slices.Sort(out)
	return out, nil
}

func higherCoverageStatus(a, b StatusCobertura) StatusCobertura {
	if coverageRank(b) > coverageRank(a) {
		return b
	}
	return a
}

func coverageRank(s StatusCobertura) int {
	switch s {
	case CoberturaConfirmada:
		return 5
	case CoberturaParcial:
		return 4
	case CoberturaNaoVerificada:
		return 3
	case CoberturaBloqueada:
		return 2
	case CoberturaIndisponivel:
		return 1
	default:
		return 0
	}
}

func isValidFornecedor(f Fornecedor) bool {
	switch f {
	case FornecedorSAPL, FornecedorFiorilli, FornecedorElotech,
		FornecedorIPM, FornecedorBetha, FornecedorPNTP, FornecedorProprio:
		return true
	default:
		return false
	}
}

func isValidStatusCobertura(s StatusCobertura) bool {
	switch s {
	case CoberturaConfirmada, CoberturaParcial, CoberturaIndisponivel,
		CoberturaBloqueada, CoberturaNaoVerificada:
		return true
	default:
		return false
	}
}

func validateHTTPBaseURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: base URL must not be empty", ErrInvalidConfig)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base URL %q: %v", ErrInvalidConfig, raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: base URL %q must include http/https scheme and host", ErrInvalidConfig, raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%w: base URL %q must not contain query or fragment", ErrInvalidConfig, raw)
	}
	return u, nil
}
