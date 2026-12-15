package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/coleta"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/siorg"
	"github.com/respublica-br/garimpo-publico/internal/fontes/dou"
	"github.com/respublica-br/garimpo-publico/internal/fontes/economia"
	"github.com/respublica-br/garimpo-publico/internal/fontes/lexml"
	queridodiario "github.com/respublica-br/garimpo-publico/internal/fontes/querido-diario"
	"github.com/respublica-br/garimpo-publico/internal/fontes/saude"
	siconfi "github.com/respublica-br/garimpo-publico/internal/fontes/tesouro-siconfi"
	"github.com/respublica-br/garimpo-publico/internal/fontes/tribunais-de-contas/tcers"
	"github.com/respublica-br/garimpo-publico/internal/ollama"
)

func (r *Runner) setEnrichProgress(fonte, etapa string, processed, total int64, start time.Time) {
	var avgMs float64
	var etaSec int64
	if processed > 0 {
		elapsedMs := float64(time.Since(start).Milliseconds())
		avgMs = elapsedMs / float64(processed)
		if total > processed {
			etaSec = int64(float64(total-processed) * avgMs / 1000.0)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progress[fonte] = ProgressInfo{
		Fonte:          fonte,
		Etapa:          etapa,
		Requisicoes:    processed,
		RegistrosLidos: processed,
		TotalItens:     total,
		Processados:    processed,
		TempoMedioMs:   avgMs,
		ETASegundos:    etaSec,
		ETAHumano:      db.FormatETASeconds(etaSec),
		AtualizadoEm:   time.Now(),
	}
	r.appendLogLocked(fonte, etapa, processed, total)
}

func (r *Runner) runSIORG(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := siorg.NewClient(r.coleta)
	r.setProgress("siorg", "Consultando orgaos federais SIORG", 1, 0)
	orgaos, man, err := client.Orgaos(ctx, siorg.OrgaosParams{})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.OrgaoPublicoItem, 0, len(orgaos))
	for _, o := range orgaos {
		rows = append(rows, db.OrgaoPublicoItem{
			CodigoSIORG: o.CodigoSIORG,
			CodigoSIAFI: o.CodigoSIAFI,
			UASG:        o.CodigoUASG,
			CNPJ:        o.CNPJ,
			Nome:        o.Nome,
			Sigla:       o.Sigla,
			Poder:       o.Poder,
			Esfera:      o.Esfera,
			ColetaID:    coletaID,
		})
	}
	written, err := r.store.UpsertOrgaosPublicos(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(orgaos)),
		RegistrosGravados: written,
		URLOrigem:         man.URL,
		SHA256:            man.SHA256,
		Licenca:           man.License,
	}, err
}

func (r *Runner) runSICONFI(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := siconfi.NewClient(r.coleta)
	r.setProgress("siconfi", "Consultando entes federados SICONFI", 1, 0)
	res, err := client.Entes(ctx)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(res.Entes))
	for _, e := range res.Entes {
		ibge := int(e.CodIBGE)
		meta, _ := json.Marshal(map[string]any{"esfera": e.Esfera, "populacao": e.Populacao, "capital": e.Capital})
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "financas",
			Fonte:         "siconfi_entes",
			ChaveEntidade: strconv.FormatInt(e.CodIBGE, 10),
			UF:            e.UF,
			MunicipioIBGE: &ibge,
			Ano:           e.Exercicio,
			Indicador:     "populacao_ente",
			ValorNum:      float64(e.Populacao),
			ValorTexto:    e.Ente,
			Metadados:     meta,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	fin := db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Entes)),
		RegistrosGravados: written,
	}
	if len(res.Manifests) > 0 {
		fin.URLOrigem = res.Manifests[0].URL
		fin.SHA256 = res.Manifests[0].SHA256
	}
	return fin, err
}

func (r *Runner) runEconomiaBCB(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := economia.NewClient(r.coleta)
	series := []struct {
		nome string
		fn   func(context.Context, economia.SerieQuery) (*economia.SerieResult, error)
	}{
		{"IPCA_433", client.IPCA},
		{"SELIC_11", client.SELIC},
		{"CDI_12", client.CDI},
		{"PTAX_1", client.PTAX},
	}
	var totalRead, totalWritten int64
	var rows []db.IndicadorSetorialItem
	var lastErr error
	var okSeries int
	startDate := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Now().UTC()
	for i, s := range series {
		r.setProgress("economia-bcb", "BCB SGS "+s.nome, int64(i+1), totalRead)
		res, err := s.fn(ctx, economia.SerieQuery{DataInicial: startDate, DataFinal: endDate, CacheDays: 1})
		if err != nil {
			lastErr = err
			continue
		}
		okSeries++
		for _, pt := range res.Pontos {
			totalRead++
			rows = append(rows, db.IndicadorSetorialItem{
				Dominio:       "economia",
				Fonte:         "bcb_sgs",
				ChaveEntidade: pt.Data.Format("2006-01-02"),
				Ano:           pt.Data.Year(),
				Indicador:     s.nome,
				ValorNum:      pt.Valor,
				ValorTexto:    pt.ValorRaw,
				ColetaID:      coletaID,
			})
		}
	}
	if okSeries == 0 && lastErr != nil {
		return db.ColetaFinish{}, lastErr
	}
	if len(rows) > 0 {
		totalWritten, _ = r.store.UpsertIndicadoresSetoriais(ctx, rows)
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
	}, nil
}

func (r *Runner) runQueridoDiario(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := queridodiario.NewClient(r.coleta, queridodiario.WithBaseURL("https://api.queridodiario.org.br"))
	r.setProgress("querido-diario", "Buscando diarios municipais (licitacao/contrato)", 1, 0)
	res, err := client.Gazettes(ctx, queridodiario.GazettesQuery{
		QueryString: "licitacao contrato",
		Size:        50,
		MaxPages:    3,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.AtoOficialItem, 0, len(res.Gazettes))
	for _, g := range res.Gazettes {
		var ibgePtr *int
		if n, convErr := strconv.Atoi(g.TerritoryID); convErr == nil && n > 0 {
			ibgePtr = &n
		}
		texto := strings.Join(g.Excerpts, "\n")
		cnpjs := dou.ExtractCNPJs(texto)
		rows = append(rows, db.AtoOficialItem{
			Fonte:          "querido-diario",
			Secao:          g.Edition,
			DataPub:        g.Date,
			TerritorioIBGE: ibgePtr,
			Orgao:          g.TerritoryName + "/" + g.StateCode,
			Titulo:         "Diario Oficial " + g.TerritoryName + " (" + g.Date + ")",
			Texto:          texto,
			URLOrigem:      g.URL,
			CNPJsExtraidos: cnpjs,
			ColetaID:       coletaID,
		})
	}
	written, err := r.store.UpsertAtosOficiais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Gazettes)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runLexML(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := lexml.NewClient(r.coleta)
	r.setProgress("lexml", "Consultando normas de licitacao e transparencia no LexML", 1, 0)
	res, err := client.Search(ctx, lexml.SearchParams{
		Query:          "licitacao",
		MaximumRecords: 50,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.AcervoLegalItem, 0, len(res.Records))
	for _, rec := range res.Records {
		id := rec.URN
		if id == "" {
			id = rec.Title
		}
		rows = append(rows, db.AcervoLegalItem{
			Fonte:         "lexml",
			Tipo:          rec.TipoDocumento,
			Identificador: id,
			Titulo:        rec.Title,
			Texto:         rec.Description,
			URLOrigem:     res.SourceURL,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertAcervoLegal(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Records)),
		RegistrosGravados: written,
		URLOrigem:         res.SourceURL,
		SHA256:            res.Manifest.SHA256,
	}, err
}

func (r *Runner) runTCERS(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client, err := tcers.NewClient(r.coleta)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	r.setProgress("tcers", "Buscando datasets TCE-RS (CKAN)", 1, 0)
	res, err := client.SearchLicitacoes(ctx, 2024)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(res.Packages))
	for _, ds := range res.Packages {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "tcers_ckan",
			Fonte:         "tribunais-de-contas",
			ChaveEntidade: ds.ID,
			UF:            "RS",
			Ano:           2024,
			Indicador:     ds.Name,
			ValorTexto:    ds.Title,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Packages)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runSaudeCNES(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := saude.NewClient(r.coleta)
	r.setProgress("saude-cnes", "Consultando estabelecimentos CNES (PR)", 1, 0)
	res, err := client.Estabelecimentos(ctx, saude.EstabelecimentosParams{
		UF:       "PR",
		Limit:    50,
		MaxPages: 3,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(res.Estabelecimentos))
	for _, e := range res.Estabelecimentos {
		var munPtr *int
		if n, convErr := strconv.Atoi(e.CodigoIBGE7); convErr == nil && n > 0 {
			munPtr = &n
		}
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "saude",
			Fonte:         "cnes",
			ChaveEntidade: e.CodigoCNES,
			UF:            e.SiglaUF,
			MunicipioIBGE: munPtr,
			Indicador:     "estabelecimento_cnes",
			ValorTexto:    e.NomeFantasia,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Estabelecimentos)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runTransferegov(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	const pageSize = 500
	var totalRead, totalWritten int64
	var firstMan coleta.Manifest

	for page := 0; page < 10; page++ {
		offset := page * pageSize
		rawURL := fmt.Sprintf("https://api.transferegov.gestao.gov.br/transferenciasespeciais/plano_acao_especial?limit=%d&offset=%d", pageSize, offset)
		r.setProgress("transferegov", fmt.Sprintf("Transferegov planos especiais (offset %d)", offset), int64(page+1), totalRead)

		var items []struct {
			IDPlanoAcao       int64   `json:"id_plano_acao"`
			CodigoPlanoAcao   string  `json:"codigo_plano_acao"`
			AnoPlanoAcao      int     `json:"ano_plano_acao"`
			Situacao          string  `json:"situacao_plano_acao"`
			CNPJBeneficiario  string  `json:"cnpj_beneficiario_plano_acao"`
			NomeBeneficiario  string  `json:"nome_beneficiario_plano_acao"`
			UFBeneficiario    string  `json:"uf_beneficiario_plano_acao"`
			NomeParlamentar   string  `json:"nome_parlamentar_emenda_plano_acao"`
			AreasPoliticas    string  `json:"codigo_descricao_areas_politicas_publicas_plano_acao"`
			ValorCusteio      float64 `json:"valor_custeio_plano_acao"`
			ValorInvestimento float64 `json:"valor_investimento_plano_acao"`
		}
		man, err := r.coleta.GetJSON(ctx, rawURL, coleta.FetchOptions{CacheDays: 1}, &items)
		if err != nil {
			if page == 0 {
				return db.ColetaFinish{}, err
			}
			break
		}
		if firstMan.URL == "" {
			firstMan = man
		}
		if len(items) == 0 {
			break
		}

		rows := make([]db.TransferenciaItem, 0, len(items))
		for _, it := range items {
			totalRead++
			inst := it.CodigoPlanoAcao
			if inst == "" {
				inst = strconv.FormatInt(it.IDPlanoAcao, 10)
			}
			valCents := int64(math.Round((it.ValorCusteio + it.ValorInvestimento) * 100))
			rows = append(rows, db.TransferenciaItem{
				Fonte:             "transferegov_especiais",
				NumeroInstrumento: inst,
				Concedente:        it.NomeParlamentar,
				ConvenenteCNPJ:    it.CNPJBeneficiario,
				ConvenenteNome:    it.NomeBeneficiario,
				UF:                it.UFBeneficiario,
				Objeto:            it.AreasPoliticas,
				ValorCentavos:     valCents,
				Situacao:          it.Situacao,
				DataRef:           strconv.Itoa(it.AnoPlanoAcao),
				ColetaID:          coletaID,
			})
		}
		w, err := r.store.UpsertTransferencias(ctx, rows)
		if err != nil {
			return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalWritten}, err
		}
		totalWritten += w
		if len(items) < pageSize {
			break
		}
	}

	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         firstMan.URL,
		SHA256:            firstMan.SHA256,
	}, nil
}

func (r *Runner) runEnriquecerAtos(ctx context.Context) (db.ColetaFinish, error) {
	if r.ollama == nil || r.chatModel == "" {
		return db.ColetaFinish{}, fmt.Errorf("ollama nao configurado")
	}
	start := time.Now()
	var totalRead, totalUpdated int64
	for {
		pending, err := r.store.ListAtosNaoEnriquecidos(ctx, 50)
		if err != nil {
			return db.ColetaFinish{RegistrosLidos: totalRead, RegistrosGravados: totalUpdated}, err
		}
		if len(pending) == 0 {
			break
		}
		totalEst := totalRead + int64(len(pending))
		for _, ato := range pending {
			totalRead++
			r.setEnrichProgress("enriquecer-atos", fmt.Sprintf("Classificando ato #%d", ato.ID), totalRead, totalEst, start)
			var out struct {
				TipoAto string `json:"tipo_ato"`
				Resumo  string `json:"resumo"`
			}
			prompt := fmt.Sprintf("Titulo: %s\nOrgao: %s\nTrecho: %.1200s\nResponda em JSON: {\"tipo_ato\": \"edital|contrato|dispensa|nomeacao|portaria|outro\", \"resumo\": \"1 frase objetiva\"}", ato.Titulo, ato.Orgao, ato.Texto)
			_, genErr := r.ollama.GenerateJSON(ctx, ollama.GenerateRequest{
				Tarefa:         "enriquecer_atos",
				Model:          r.chatModel,
				System:         "Voce classifica e resume atos oficiais brasileiros sem inventar dados.",
				Prompt:         prompt,
				Temperature:    0.0,
				ReferenciaTipo: "ato_oficial",
				ReferenciaID:   strconv.FormatInt(ato.ID, 10),
			}, &out)
			if genErr != nil || strings.TrimSpace(out.TipoAto) == "" {
				out.TipoAto = "nao_classificado"
			}
			if err := r.store.UpdateAtoEnriquecimento(ctx, ato.ID, out.TipoAto, out.Resumo); err == nil {
				totalUpdated++
			}
		}
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalUpdated,
	}, nil
}

func (r *Runner) runEnriquecerTudo(ctx context.Context) (db.ColetaFinish, error) {
	steps := []string{"enriquecer-pessoas", "enriquecer-atos"}
	var errs []string
	var okCount int64
	for i, step := range steps {
		r.setProgress("enriquecer-tudo", fmt.Sprintf("Etapa %d/%d: %s", i+1, len(steps), step), int64(i+1), okCount)
		if err := r.Run(ctx, step); err != nil {
			errs = append(errs, step+": "+err.Error())
		} else {
			okCount++
		}
	}
	status := "success"
	if len(errs) > 0 && okCount > 0 {
		status = "partial"
	} else if len(errs) > 0 {
		return db.ColetaFinish{ErrosCount: int64(len(errs))}, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return db.ColetaFinish{
		Status:            status,
		RegistrosLidos:    int64(len(steps)),
		RegistrosGravados: okCount,
		ResumoErro:        strings.Join(errs, "; "),
	}, nil
}
