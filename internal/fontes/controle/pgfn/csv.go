package pgfn

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var win1252Extras = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

type utf8NormalizeReader struct {
	br     *bufio.Reader
	buf    []byte
	pos    int
	first  bool
	eofErr error
}

func newUTF8NormalizeReader(r io.Reader) *utf8NormalizeReader {
	return &utf8NormalizeReader{
		br:    bufio.NewReaderSize(r, 64*1024),
		first: true,
	}
}

func (u *utf8NormalizeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if u.pos < len(u.buf) {
			n := copy(p, u.buf[u.pos:])
			u.pos += n
			return n, nil
		}
		if u.eofErr != nil {
			return 0, u.eofErr
		}
		line, err := u.br.ReadBytes('\n')
		if len(line) > 0 {
			if u.first {
				u.first = false
				line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
			}
			u.buf = normalizeLineUTF8(line)
			u.pos = 0
		}
		if err != nil {
			u.eofErr = err
			if len(line) == 0 {
				return 0, err
			}
		}
	}
}

func normalizeLineUTF8(line []byte) []byte {
	hasNul := bytes.IndexByte(line, 0) >= 0
	if utf8.Valid(line) && !hasNul {
		return line
	}
	var out bytes.Buffer
	out.Grow(len(line) + 16)
	if utf8.Valid(line) {
		for _, b := range line {
			if b != 0 {
				out.WriteByte(b)
			}
		}
		return out.Bytes()
	}
	for _, b := range line {
		if b == 0 {
			continue
		}
		if b < 0x80 {
			out.WriteByte(b)
			continue
		}
		if b >= 0x80 && b <= 0x9F {
			out.WriteRune(win1252Extras[b-0x80])
			continue
		}
		out.WriteRune(rune(b))
	}
	return out.Bytes()
}

type csvRow struct {
	fields []string
	index  map[string]int
}

func (r csvRow) get(aliases ...string) string {
	for _, alias := range aliases {
		key := normalizeColumnKey(alias)
		idx, ok := r.index[key]
		if !ok || idx >= len(r.fields) {
			continue
		}
		if val := strings.TrimSpace(r.fields[idx]); val != "" {
			return val
		}
	}
	return ""
}

type csvRowReader struct {
	cr    *csv.Reader
	index map[string]int
}

func newCSVRowReader(r io.Reader) (*csvRowReader, error) {
	nr := newUTF8NormalizeReader(r)
	br := bufio.NewReaderSize(nr, 64*1024)

	headerLine, err := readNonEmptyLine(br)
	if err == io.EOF && len(headerLine) == 0 {
		return &csvRowReader{index: map[string]int{}}, nil
	}
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("pgfn: read CSV header: %w", err)
	}

	sep := detectDelimiter(headerLine)
	cr := csv.NewReader(io.MultiReader(bytes.NewReader(headerLine), br))
	cr.Comma = sep
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true

	rec, err := cr.Read()
	if err == io.EOF {
		return &csvRowReader{cr: cr, index: map[string]int{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("pgfn: parse CSV header: %w", err)
	}

	index := make(map[string]int, len(rec))
	for i, col := range rec {
		norm := normalizeColumnKey(col)
		if norm != "" {
			if _, exists := index[norm]; !exists {
				index[norm] = i
			}
		}
	}
	return &csvRowReader{cr: cr, index: index}, nil
}

func (r *csvRowReader) next() (csvRow, bool, error) {
	if r.cr == nil {
		return csvRow{}, false, nil
	}
	for {
		rec, err := r.cr.Read()
		if err == io.EOF {
			return csvRow{}, false, nil
		}
		if err != nil {
			return csvRow{}, false, fmt.Errorf("pgfn: read CSV row: %w", err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		return csvRow{fields: rec, index: r.index}, true, nil
	}
}

func readNonEmptyLine(br *bufio.Reader) ([]byte, error) {
	for {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			return line, err
		}
		if err != nil {
			return line, err
		}
	}
}

func detectDelimiter(header []byte) rune {
	candidates := []rune{';', ',', '|'}
	counts := make(map[rune]int, len(candidates))
	inQuotes := false
	for _, b := range header {
		switch b {
		case '"':
			inQuotes = !inQuotes
		case ';', ',', '|':
			if !inQuotes {
				counts[rune(b)]++
			}
		}
	}
	best := ';'
	bestCount := 0
	for _, cand := range candidates {
		if counts[cand] > bestCount {
			best = cand
			bestCount = counts[cand]
		}
	}
	return best
}

func normalizeColumnKey(col string) string {
	col = strings.TrimPrefix(col, "\ufeff")
	col = strings.TrimSpace(col)
	if col == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(col))
	for _, r := range col {
		r = foldAccent(unicode.ToUpper(r))
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// ParseValorCents parses a PGFN consolidated value string into exact integer
// cents without floating-point conversion. It accepts both Brazilian formatting
// (e.g. "1.234,56" or "1234,56") and dot-decimal formatting (e.g. "1234.56").
func ParseValorCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("pgfn: empty monetary value")
	}

	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToUpper(s), "R$") {
		s = strings.TrimSpace(s[2:])
	}
	if s == "" {
		return 0, fmt.Errorf("pgfn: invalid monetary value %q", raw)
	}

	var intPartStr, fracPartStr string
	commaIdx := strings.IndexByte(s, ',')
	if commaIdx >= 0 {
		intPartStr = s[:commaIdx]
		fracPartStr = s[commaIdx+1:]
		if strings.IndexByte(fracPartStr, ',') >= 0 || strings.IndexByte(fracPartStr, '.') >= 0 {
			return 0, fmt.Errorf("pgfn: invalid monetary value %q", raw)
		}
	} else {
		dotCount := strings.Count(s, ".")
		switch dotCount {
		case 0:
			intPartStr = s
		case 1:
			dotIdx := strings.IndexByte(s, '.')
			intPartStr = s[:dotIdx]
			fracPartStr = s[dotIdx+1:]
		default:
			intPartStr = s
		}
	}

	var intPart int64
	var hasDigits bool
	for i := 0; i < len(intPartStr); i++ {
		ch := intPartStr[i]
		if ch == '.' {
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("pgfn: invalid monetary value %q", raw)
		}
		hasDigits = true
		d := int64(ch - '0')
		if intPart > (math.MaxInt64-d)/10 {
			return 0, fmt.Errorf("pgfn: monetary value overflow %q", raw)
		}
		intPart = intPart*10 + d
	}

	var fracPart int64
	if fracPartStr != "" {
		for i := 0; i < len(fracPartStr); i++ {
			ch := fracPartStr[i]
			if ch < '0' || ch > '9' {
				return 0, fmt.Errorf("pgfn: invalid monetary value %q", raw)
			}
			hasDigits = true
			d := int64(ch - '0')
			switch i {
			case 0:
				fracPart += d * 10
			case 1:
				fracPart += d
			default:
				if d != 0 {
					return 0, fmt.Errorf("pgfn: monetary value exceeds 2 decimal places %q", raw)
				}
			}
		}
	}

	if !hasDigits {
		return 0, fmt.Errorf("pgfn: invalid monetary value %q", raw)
	}
	if intPart > math.MaxInt64/100 {
		return 0, fmt.Errorf("pgfn: monetary value overflow %q", raw)
	}
	cents := intPart * 100
	if cents > math.MaxInt64-fracPart {
		return 0, fmt.Errorf("pgfn: monetary value overflow %q", raw)
	}
	cents += fracPart
	if neg {
		return -cents, nil
	}
	return cents, nil
}

// ParseCSV streams PGFN Dívida Ativa records directly from a CSV io.Reader.
func ParseCSV(r io.Reader, base Base, fn func(Inscricao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseCSV(r, base, 0, 0, "", fn)
}

// ParseZIP streams PGFN Dívida Ativa records from all CSV/TXT entries in a ZIP archive.
func ParseZIP(r io.ReaderAt, size int64, base Base, fn func(Inscricao) error) error {
	if fn == nil {
		return ErrNilCallback
	}
	return parseZIP(r, size, base, 0, 0, "", fn)
}

func parseZIP(r io.ReaderAt, size int64, base Base, year, quarter int, sourceURL string, fn func(Inscricao) error) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsupportedZIP, err)
	}

	var entries []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		lower := strings.ToLower(f.Name)
		if !strings.HasSuffix(lower, ".csv") && !strings.HasSuffix(lower, ".txt") {
			continue
		}
		if strings.Contains(lower, "leia") || strings.Contains(lower, "readme") || strings.Contains(lower, "dicionario") {
			continue
		}
		entries = append(entries, f)
	}
	if len(entries) == 0 {
		return ErrNoMatchingCSV
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	for _, f := range entries {
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("pgfn: open zip entry %q: %w", f.Name, err)
		}
		callErr := parseCSV(rc, base, year, quarter, sourceURL, fn)
		closeErr := rc.Close()
		if callErr != nil {
			return callErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func parseCSV(r io.Reader, base Base, year, quarter int, sourceURL string, fn func(Inscricao) error) error {
	reader, err := newCSVRowReader(r)
	if err != nil {
		return err
	}
	rowIdx := 0
	for {
		row, ok, err := reader.next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		rowIdx++

		valorTexto := row.get("VALOR_CONSOLIDADO", "VL_CONSOLIDADO", "VALOR")
		var valorCents int64
		if valorTexto != "" {
			parsed, err := ParseValorCents(valorTexto)
			if err != nil {
				return fmt.Errorf("pgfn: row %d: %w", rowIdx, err)
			}
			valorCents = parsed
		}

		tipoSit := row.get("TIPO_SITUACAO_INSCRICAO", "TP_SITUACAO_INSCRICAO")
		sit := row.get("SITUACAO_INSCRICAO", "DS_SITUACAO_INSCRICAO", "SITUACAO")
		ajuizadoRaw := row.get("INDICADOR_AJUIZADO", "IN_AJUIZADO", "AJUIZADO")
		numInsc := row.get("NUMERO_INSCRICAO", "NR_INSCRICAO", "INSCRICAO")
		cpfCnpj := row.get("CPF_CNPJ", "CPFCNPJ", "CNPJ_CPF", "CPF", "CNPJ", "NI_DEVEDOR")

		item := Inscricao{
			CPFCNPJ:               cpfCnpj,
			NomeDevedor:           row.get("NOME_DEVEDOR", "NM_DEVEDOR", "DEVEDOR", "NOME"),
			TipoPessoa:            row.get("TIPO_PESSOA", "TP_PESSOA"),
			TipoDevedor:           row.get("TIPO_DEVEDOR", "TP_DEVEDOR"),
			UF:                    row.get("UF_UNIDADE_RESPONSAVEL", "UF_DEVEDOR", "UF", "SG_UF"),
			UnidadeResponsavel:    row.get("UNIDADE_RESPONSAVEL", "UNIDADE", "ORGAO_ORIGEM"),
			NumeroInscricao:       numInsc,
			TipoSituacaoInscricao: tipoSit,
			SituacaoInscricao:     sit,
			Exigibilidade:         ClassificarExigibilidade(tipoSit, sit),
			ReceitaPrincipal:      row.get("RECEITA_PRINCIPAL", "DS_RECEITA_PRINCIPAL", "RECEITA"),
			DataInscricao:         row.get("DATA_INSCRICAO", "DT_INSCRICAO"),
			IndicadorAjuizado:     parseAjuizado(ajuizadoRaw),
			IndicadorAjuizadoRaw:  ajuizadoRaw,
			ValorConsolidadoCents: valorCents,
			ValorConsolidadoTexto: valorTexto,
			Base:                  base,
			Ano:                   year,
			Trimestre:             quarter,
			SourceURL:             sourceURL,
			SourceRecord:          firstNonEmpty(numInsc, cpfCnpj, fmt.Sprintf("row:%d", rowIdx)),
		}
		if err := fn(item); err != nil {
			return err
		}
	}
}

func parseAjuizado(raw string) bool {
	switch normalizeColumnKey(raw) {
	case "SIM", "S", "TRUE", "1", "AJUIZADO", "AJUIZADA":
		return true
	default:
		return false
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
