package camara

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
)

const legislaturaCacheDays = 365

// Deputado represents a deputy summary record from GET /deputados.
type Deputado struct {
	ID            int    `json:"id"`
	URI           string `json:"uri"`
	Nome          string `json:"nome"`
	SiglaPartido  string `json:"siglaPartido"`
	URIPartido    string `json:"uriPartido"`
	SiglaUF       string `json:"siglaUf"`
	IDLegislatura int    `json:"idLegislatura"`
	URLFoto       string `json:"urlFoto"`
	Email         string `json:"email"`
	SourceURL     string `json:"sourceUrl,omitempty"`
	SourceRecord  string `json:"sourceRecord,omitempty"`
}

// Gabinete represents a deputy's office contact details.
type Gabinete struct {
	Nome     string `json:"nome"`
	Predio   string `json:"predio"`
	Sala     string `json:"sala"`
	Andar    string `json:"andar"`
	Telefone string `json:"telefone"`
	Email    string `json:"email"`
}

// UltimoStatus represents the latest parliamentary status of a deputy.
type UltimoStatus struct {
	ID                int       `json:"id"`
	URI               string    `json:"uri"`
	Nome              string    `json:"nome"`
	SiglaPartido      string    `json:"siglaPartido"`
	URIPartido        string    `json:"uriPartido"`
	SiglaUF           string    `json:"siglaUf"`
	IDLegislatura     int       `json:"idLegislatura"`
	URLFoto           string    `json:"urlFoto"`
	Email             string    `json:"email"`
	Data              string    `json:"data"`
	NomeEleitoral     string    `json:"nomeEleitoral"`
	Situacao          string    `json:"situacao"`
	CondicaoEleitoral string    `json:"condicaoEleitoral"`
	DescricaoStatus   string    `json:"descricaoStatus"`
	Gabinete          *Gabinete `json:"gabinete,omitempty"`
}

// DeputadoDetalhe represents the full deputy profile from GET /deputados/{id}.
type DeputadoDetalhe struct {
	ID                  int          `json:"id"`
	URI                 string       `json:"uri"`
	NomeCivil           string       `json:"nomeCivil"`
	CPF                 string       `json:"cpf"`
	Sexo                string       `json:"sexo"`
	URLWebsite          string       `json:"urlWebsite"`
	RedeSocial          []string     `json:"redeSocial"`
	DataNascimento      string       `json:"dataNascimento"`
	DataFalecimento     string       `json:"dataFalecimento"`
	UFNascimento        string       `json:"ufNascimento"`
	MunicipioNascimento string       `json:"municipioNascimento"`
	Escolaridade        string       `json:"escolaridade"`
	UltimoStatus        UltimoStatus `json:"ultimoStatus"`
	SourceURL           string       `json:"sourceUrl,omitempty"`
	SourceRecord        string       `json:"sourceRecord,omitempty"`
}

// HistoricoItem represents a status change event from GET /deputados/{id}/historico.
type HistoricoItem struct {
	ID                int    `json:"id"`
	URI               string `json:"uri"`
	Nome              string `json:"nome"`
	NomeEleitoral     string `json:"nomeEleitoral"`
	SiglaPartido      string `json:"siglaPartido"`
	URIPartido        string `json:"uriPartido"`
	SiglaUF           string `json:"siglaUf"`
	IDLegislatura     int    `json:"idLegislatura"`
	URLFoto           string `json:"urlFoto"`
	Email             string `json:"email"`
	DataHora          string `json:"dataHora"`
	Situacao          string `json:"situacao"`
	CondicaoEleitoral string `json:"condicaoEleitoral"`
	DescricaoStatus   string `json:"descricaoStatus"`
	SourceURL         string `json:"sourceUrl,omitempty"`
	SourceRecord      string `json:"sourceRecord,omitempty"`
}

// Legislatura represents a legislative term from GET /legislaturas/{id}.
type Legislatura struct {
	ID           int    `json:"id"`
	URI          string `json:"uri"`
	DataInicio   string `json:"dataInicio"`
	DataFim      string `json:"dataFim"`
	SourceURL    string `json:"sourceUrl,omitempty"`
	SourceRecord string `json:"sourceRecord,omitempty"`
}

// Affiliation represents a party affiliation interval derived from deputy history.
type Affiliation struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Party string `json:"party"`
}

// Mandate represents a parliamentary mandate interval derived from deputy history.
type Mandate struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Partial bool   `json:"partial"`
}

// Deputados fetches and paginates GET /deputados?itens=100 via links[rel="next"],
// enforcing URL cycle detection, duplicate ID detection, and the configured
// minimum registry floor.
func (c *Client) Deputados(ctx context.Context) ([]Deputado, []coleta.Manifest, error) {
	startURL := fmt.Sprintf("%s/deputados?itens=%d", c.baseURL, defaultPageItems)
	seen := make(map[int]bool)
	var out []Deputado

	manifests, err := paginate(ctx, c.httpClient, startURL, coleta.FetchOptions{CacheDays: 0}, func(pageURL string, items []Deputado) error {
		for _, item := range items {
			if seen[item.ID] {
				return fmt.Errorf("%w: %d", ErrDuplicateDeputado, item.ID)
			}
			seen[item.ID] = true
			item.SourceURL = pageURL
			item.SourceRecord = strconv.Itoa(item.ID)
			out = append(out, item)
		}
		return nil
	})
	if err != nil {
		return nil, manifests, err
	}
	if len(out) < c.minDeputados {
		return nil, manifests, fmt.Errorf("%w: got %d, want >= %d", ErrIncompleteRegistry, len(out), c.minDeputados)
	}
	return out, manifests, nil
}

// Deputado fetches the detailed profile for a single deputy from GET /deputados/{id}.
func (c *Client) Deputado(ctx context.Context, id, cacheDays int) (*DeputadoDetalhe, coleta.Manifest, error) {
	rawURL := fmt.Sprintf("%s/deputados/%d", c.baseURL, id)
	var env itemEnvelope[DeputadoDetalhe]
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, manifest, err
	}
	env.Dados.SourceURL = rawURL
	env.Dados.SourceRecord = strconv.Itoa(env.Dados.ID)
	return &env.Dados, manifest, nil
}

// Historico fetches the status change history for a deputy from GET /deputados/{id}/historico.
func (c *Client) Historico(ctx context.Context, id, cacheDays int) ([]HistoricoItem, coleta.Manifest, error) {
	rawURL := fmt.Sprintf("%s/deputados/%d/historico", c.baseURL, id)
	var env listEnvelope[HistoricoItem]
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: cacheDays}, &env)
	if err != nil {
		return nil, manifest, err
	}
	for i := range env.Dados {
		env.Dados[i].SourceURL = rawURL
		env.Dados[i].SourceRecord = strconv.Itoa(i + 1)
	}
	return env.Dados, manifest, nil
}

// Legislatura fetches a legislature term from GET /legislaturas/{id} with a 365-day cache.
func (c *Client) Legislatura(ctx context.Context, id int) (*Legislatura, coleta.Manifest, error) {
	rawURL := fmt.Sprintf("%s/legislaturas/%d", c.baseURL, id)
	var env itemEnvelope[Legislatura]
	manifest, err := c.httpClient.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: legislaturaCacheDays}, &env)
	if err != nil {
		return nil, manifest, err
	}
	env.Dados.SourceURL = rawURL
	env.Dados.SourceRecord = strconv.Itoa(env.Dados.ID)
	return &env.Dados, manifest, nil
}

// AffiliationsFromHistory derives party affiliation intervals from deputy history
// events bounded by legislature dates and today (YYYY-MM-DD). Multiple distinct
// parties on the same day produce a single-day UnknownParty interval.
func AffiliationsFromHistory(history []HistoricoItem, legislatures map[int]Legislatura, today string) []Affiliation {
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}

	var events []HistoricoItem
	for _, row := range history {
		if row.SiglaPartido == "" || len(row.DataHora) < 10 {
			continue
		}
		leg, ok := legislatures[row.IDLegislatura]
		if !ok {
			continue
		}
		day := row.DataHora[:10]
		maxEnd := leg.DataFim
		if today < maxEnd {
			maxEnd = today
		}
		if leg.DataInicio <= day && day <= maxEnd {
			events = append(events, row)
		}
	}

	sort.SliceStable(events, func(i, j int) bool {
		if events[i].DataHora != events[j].DataHora {
			return events[i].DataHora < events[j].DataHora
		}
		return events[i].IDLegislatura < events[j].IDLegislatura
	})

	byDay := make(map[string][]HistoricoItem)
	var days []string
	for _, row := range events {
		day := row.DataHora[:10]
		if _, exists := byDay[day]; !exists {
			days = append(days, day)
		}
		byDay[day] = append(byDay[day], row)
	}
	sort.Strings(days)

	var affiliations []Affiliation
	for _, day := range days {
		rows := byDay[day]
		partySet := make(map[string]struct{}, len(rows))
		for _, r := range rows {
			partySet[r.SiglaPartido] = struct{}{}
		}
		lastParty := rows[len(rows)-1].SiglaPartido
		end := legislatures[rows[len(rows)-1].IDLegislatura].DataFim
		conflicting := len(partySet) > 1

		if len(affiliations) > 0 {
			last := &affiliations[len(affiliations)-1]
			if last.Party == lastParty && last.End >= day && !conflicting {
				continue
			}
			prevEnd := shiftISODate(day, -1)
			if prevEnd < last.End {
				last.End = prevEnd
			}
			if last.End < last.Start {
				affiliations = affiliations[:len(affiliations)-1]
			}
		}

		if conflicting {
			affiliations = append(affiliations, Affiliation{
				Start: day,
				End:   day,
				Party: UnknownParty,
			})
			day = shiftISODate(day, 1)
		}

		affiliations = append(affiliations, Affiliation{
			Start: day,
			End:   end,
			Party: lastParty,
		})
	}

	return affiliations
}

// MandateFromHistory derives the most recent parliamentary mandate interval
// from deputy history events and legislature boundaries up to today (YYYY-MM-DD).
func MandateFromHistory(history []HistoricoItem, legislatures map[int]Legislatura, today string) *Mandate {
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}

	var latest *HistoricoItem
	for i := range history {
		row := &history[i]
		if row.Situacao != "Exercício" || len(row.DataHora) < 10 {
			continue
		}
		if _, ok := legislatures[row.IDLegislatura]; !ok {
			continue
		}
		if row.DataHora[:10] > today {
			continue
		}
		if latest == nil || row.DataHora > latest.DataHora ||
			(row.DataHora == latest.DataHora && row.IDLegislatura > latest.IDLegislatura) {
			latest = row
		}
	}
	if latest == nil {
		return nil
	}

	legID := latest.IDLegislatura
	leg := legislatures[legID]

	minExercise := ""
	maxExercise := ""
	for _, row := range history {
		if row.IDLegislatura != legID || row.Situacao != "Exercício" || len(row.DataHora) < 10 {
			continue
		}
		day := row.DataHora[:10]
		if day > today {
			continue
		}
		if minExercise == "" || day < minExercise {
			minExercise = day
		}
		if maxExercise == "" || day > maxExercise {
			maxExercise = day
		}
	}
	if minExercise == "" {
		return nil
	}

	minExit := ""
	for _, row := range history {
		if row.IDLegislatura != legID || len(row.DataHora) < 10 {
			continue
		}
		day := row.DataHora[:10]
		if day < maxExercise || day > today {
			continue
		}
		if strings.Contains(row.DescricaoStatus, "Afastamento definitivo") {
			if minExit == "" || day < minExit {
				minExit = day
			}
		}
	}

	end := leg.DataFim
	if minExit != "" {
		end = minExit
	}
	return &Mandate{
		Start:   minExercise,
		End:     end,
		Partial: true,
	}
}

func shiftISODate(iso string, days int) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}
