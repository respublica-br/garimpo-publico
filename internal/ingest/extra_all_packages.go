package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/respublica-br/garimpo-publico/internal/db"
	"github.com/respublica-br/garimpo-publico/internal/fontes/ambiente"
	cienciacultura "github.com/respublica-br/garimpo-publico/internal/fontes/ciencia-cultura"
	"github.com/respublica-br/garimpo-publico/internal/fontes/controle/pgfn"
	"github.com/respublica-br/garimpo-publico/internal/fontes/educacao"
	"github.com/respublica-br/garimpo-publico/internal/fontes/judiciario"
	"github.com/respublica-br/garimpo-publico/internal/fontes/precos-referencia/anp"
	"github.com/respublica-br/garimpo-publico/internal/fontes/reguladoras"
	"github.com/respublica-br/garimpo-publico/internal/fontes/trabalho"
	transparenciaestadual "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-estadual"
	transparenciamunicipal "github.com/respublica-br/garimpo-publico/internal/fontes/transparencia-municipal"
	"github.com/respublica-br/garimpo-publico/internal/fontes/transporte"
)

func (r *Runner) runEducacaoFNDE(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := educacao.NewClient(r.coleta)
	r.setProgress("educacao-fnde", "Consultando repasses FNDE PNAE", 1, 0)
	var rows []db.TransferenciaItem
	var totalRead int64
	man, err := client.StreamFNDERepasses(ctx, educacao.FNDEQuery{
		Programa: educacao.ProgramaPNAE,
		Ano:      2024,
	}, func(rec educacao.RepasseFNDE) error {
		totalRead++
		if totalRead > 5000 {
			return fmt.Errorf("limite inicial de amostra atingido")
		}
		var ibgePtr *int
		if n, convErr := strconv.Atoi(strings.TrimSpace(rec.CodigoIBGE)); convErr == nil && n > 0 {
			ibgePtr = &n
		}
		rows = append(rows, db.TransferenciaItem{
			Fonte:             "fnde_pnae",
			NumeroInstrumento: fmt.Sprintf("%s:%d:%s:%d", rec.Programa, rec.Ano, rec.CNPJ, totalRead),
			Concedente:        "FNDE",
			ConvenenteCNPJ:    rec.CNPJ,
			ConvenenteNome:    rec.Entidade,
			UF:                rec.UF,
			MunicipioIBGE:     ibgePtr,
			Objeto:            rec.Destinacao,
			ValorCentavos:     rec.ValorCents,
			Situacao:          rec.Parcela,
			DataRef:           rec.DataPagamento,
			ColetaID:          coletaID,
		})
		return nil
	})
	if len(rows) > 0 {
		written, _ := r.store.UpsertTransferencias(ctx, rows)
		return db.ColetaFinish{
			Status:            "success",
			RegistrosLidos:    totalRead,
			RegistrosGravados: written,
			URLOrigem:         man.URL,
			SHA256:            man.SHA256,
		}, nil
	}
	return db.ColetaFinish{}, err
}

func (r *Runner) runAmbienteIBAMA(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := ambiente.NewClient(r.coleta)
	r.setProgress("ambiente-ibama", "Consultando autos de infracao IBAMA", 1, 0)
	var batch []db.SancaoItem
	var totalRead, totalWritten int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		n, err := r.store.UpsertSancoes(ctx, batch)
		totalWritten += n
		batch = batch[:0]
		return err
	}
	man, err := client.StreamAutosInfracao(ctx, ambiente.OrgaoIBAMA, func(a ambiente.AutoInfracao) error {
		totalRead++
		batch = append(batch, db.SancaoItem{
			Cadastro:         "IBAMA_AUTOS",
			Documento:        a.CPFCNPJ,
			Nome:             a.Autuado,
			OrgaoSancionador: "IBAMA",
			TipoSancao:       a.TipoInfracao,
			DataInicio:       a.DataAuto,
			SnapshotData:     a.UF,
			ColetaID:         coletaID,
		})
		if len(batch) >= 500 {
			return flush()
		}
		return nil
	})
	_ = flush()
	if err != nil && totalWritten == 0 {
		return db.ColetaFinish{}, err
	}
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: totalWritten,
		URLOrigem:         man.URL,
		SHA256:            man.SHA256,
	}, nil
}

func (r *Runner) runTrabalhoListaSuja(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := trabalho.NewClient(r.coleta)
	r.setProgress("trabalho-lista-suja", "Consultando Cadastro de Empregadores (Lista Suja)", 1, 0)
	var rows []db.SancaoItem
	var totalRead int64
	man, err := client.StreamListaSuja(ctx, func(e trabalho.EmpregadorListaSuja) error {
		totalRead++
		rows = append(rows, db.SancaoItem{
			Cadastro:         "MTE_LISTA_SUJA",
			Documento:        e.CNPJCPF,
			Nome:             e.Empregador,
			OrgaoSancionador: "MTE",
			TipoSancao:       fmt.Sprintf("Trabalho analogo a escravidao (%d trabalhadores)", e.TrabalhadoresEnvolvidos),
			DataInicio:       e.DataInclusao,
			SnapshotData:     e.SnapshotAt,
			ColetaID:         coletaID,
		})
		return nil
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	written, err := r.store.UpsertSancoes(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    totalRead,
		RegistrosGravados: written,
		URLOrigem:         man.URL,
		SHA256:            man.SHA256,
	}, err
}

func (r *Runner) runCienciaSALIC(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := cienciacultura.NewClient(r.coleta)
	r.setProgress("ciencia-salic", "Consultando projetos culturais SALIC (Lei Rouanet)", 1, 0)
	res, err := client.Projetos(ctx, cienciacultura.ProjetosQuery{
		Limit:    100,
		MaxPages: 3,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.TransferenciaItem, 0, len(res.Projetos))
	for _, p := range res.Projetos {
		rows = append(rows, db.TransferenciaItem{
			Fonte:             "salic_rouanet",
			NumeroInstrumento: p.PRONAC,
			Concedente:        "MinC / SALIC",
			ConvenenteCNPJ:    p.CGCCPF,
			ConvenenteNome:    p.Proponente,
			UF:                p.UF,
			Objeto:            p.Nome,
			ValorCentavos:     p.ValorCaptadoCents,
			Situacao:          p.Situacao,
			DataRef:           strconv.Itoa(p.AnoProjeto),
			ColetaID:          coletaID,
		})
	}
	written, err := r.store.UpsertTransferencias(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Projetos)),
		RegistrosGravados: written,
		URLOrigem:         res.SourceURL,
	}, err
}

func (r *Runner) runReguladorasCKAN(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client, err := reguladoras.NewClient(r.coleta)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	r.setProgress("reguladoras-ckan", "Descobrindo datasets ANEEL via CKAN", 1, 0)
	res, err := client.DiscoverDatasets(ctx, reguladoras.ANEEL, reguladoras.DiscoveryParams{
		Rows: 50,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(res.Packages))
	for _, pk := range res.Packages {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "reguladoras",
			Fonte:         "aneel_ckan",
			ChaveEntidade: pk.ID,
			Indicador:     pk.Name,
			ValorTexto:    pk.Title,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Packages)),
		RegistrosGravados: written,
		URLOrigem:         res.SourceURL,
	}, err
}

func (r *Runner) runTransparenciaEstadual(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	uf := strings.TrimSpace(os.Getenv("TRANSPARENCIA_UF"))
	if uf == "" {
		uf = "SC"
	}
	client, err := transparenciaestadual.NewClientForUF(r.coleta, uf)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	r.setProgress("transparencia-estadual", "Listando datasets CKAN de "+uf, 1, 0)
	slugs, err := client.ListDatasets(ctx)
	if err != nil {
		return db.ColetaFinish{}, err
	}
	limit := len(slugs)
	if limit > 200 {
		limit = 200
	}
	rows := make([]db.IndicadorSetorialItem, 0, limit)
	for i := 0; i < limit; i++ {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "transparencia_estadual",
			Fonte:         "ckan_" + strings.ToLower(uf),
			ChaveEntidade: slugs[i],
			UF:            uf,
			Indicador:     "dataset_ckan",
			ValorTexto:    slugs[i],
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(slugs)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runTransparenciaMunicipal(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	baseURL := strings.TrimSpace(os.Getenv("SAPL_BASE_URL"))
	if baseURL == "" {
		baseURL = "https://sapl.curitiba.pr.leg.br"
	}
	client := transparenciamunicipal.NewSAPLClient(r.coleta, transparenciamunicipal.WithBaseURL(baseURL))
	r.setProgress("transparencia-municipal", "Consultando parlamentares SAPL", 1, 0)
	parls, err := client.ListParlamentares(ctx, transparenciamunicipal.ParlamentaresParams{})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(parls.Results))
	for _, p := range parls.Results {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "transparencia_municipal",
			Fonte:         "sapl",
			ChaveEntidade: strconv.FormatInt(p.ID, 10),
			Indicador:     "vereador_sapl",
			ValorTexto:    p.NomeParlamentar,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(parls.Results)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runTransporteRAB(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := transporte.NewClient(r.coleta)
	r.setProgress("transporte-rab", "Consultando ANAC RAB", 1, 0)
	var rows []db.IndicadorSetorialItem
	var totalRead int64
	man, err := client.StreamRAB(ctx, func(a transporte.AeronaveRAB) error {
		totalRead++
		if totalRead > 3000 {
			return fmt.Errorf("limite inicial de amostra atingido")
		}
		meta, _ := json.Marshal(map[string]string{"modelo": a.Modelo, "proprietario": a.Proprietario, "doc": a.CPFCNPJProprietario})
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "transporte",
			Fonte:         "anac_rab",
			ChaveEntidade: a.Matricula,
			UF:            a.UF,
			Indicador:     "aeronave_rab",
			ValorTexto:    a.Modelo + " (" + a.Situacao + ")",
			Metadados:     meta,
			ColetaID:      coletaID,
		})
		return nil
	})
	if len(rows) > 0 {
		written, _ := r.store.UpsertIndicadoresSetoriais(ctx, rows)
		return db.ColetaFinish{
			Status:            "success",
			RegistrosLidos:    totalRead,
			RegistrosGravados: written,
			URLOrigem:         man.URL,
		}, nil
	}
	return db.ColetaFinish{}, err
}

func (r *Runner) runJudiciarioDataJud(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	apiKey := strings.TrimSpace(os.Getenv("DATAJUD_API_KEY"))
	if apiKey == "" {
		return db.ColetaFinish{}, fmt.Errorf("DATAJUD_API_KEY nao configurada")
	}
	client := judiciario.NewClient(r.coleta, judiciario.WithAPIKey(apiKey))
	r.setProgress("judiciario-datajud", "Consultando DataJud STJ", 1, 0)
	res, err := client.SearchPage(ctx, judiciario.SearchParams{
		Tribunal: "stj",
		MatchAll: true,
		Size:     50,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(res.Processos))
	for _, p := range res.Processos {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "judiciario",
			Fonte:         "datajud_" + res.Tribunal,
			ChaveEntidade: p.NumeroProcesso,
			Indicador:     p.Classe.Nome,
			ValorTexto:    p.OrgaoJulgador.Nome,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(res.Processos)),
		RegistrosGravados: written,
	}, err
}

func (r *Runner) runControlePGFN(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := pgfn.NewClient(r.coleta)
	r.setProgress("controle-pgfn", "Consultando Divida Ativa PGFN", 1, 0)
	var batch []db.SancaoItem
	var totalRead, totalWritten int64
	man, err := client.StreamNaoPrevidenciario(ctx, 2024, 1, func(in pgfn.Inscricao) error {
		totalRead++
		if totalRead > 3000 {
			return fmt.Errorf("limite inicial de amostra atingido")
		}
		batch = append(batch, db.SancaoItem{
			Cadastro:         "PGFN_" + string(in.Exigibilidade),
			Documento:        in.CPFCNPJ,
			Nome:             in.NomeDevedor,
			OrgaoSancionador: "PGFN",
			TipoSancao:       in.SituacaoInscricao,
			DataInicio:       in.DataInscricao,
			SnapshotData:     "2024Q1",
			ColetaID:         coletaID,
		})
		if len(batch) >= 500 {
			n, wErr := r.store.UpsertSancoes(ctx, batch)
			totalWritten += n
			batch = batch[:0]
			return wErr
		}
		return nil
	})
	if len(batch) > 0 {
		n, _ := r.store.UpsertSancoes(ctx, batch)
		totalWritten += n
	}
	if totalWritten > 0 {
		return db.ColetaFinish{
			Status:            "success",
			RegistrosLidos:    totalRead,
			RegistrosGravados: totalWritten,
			URLOrigem:         man.URL,
		}, nil
	}
	return db.ColetaFinish{}, err
}

func (r *Runner) runPrecosANP(ctx context.Context, coletaID int64) (db.ColetaFinish, error) {
	client := anp.NewClient(r.coleta)
	r.setProgress("precos-anp", "Consultando revendedores ANP (PR)", 1, 0)
	revs, man, err := client.Revendedores(ctx, anp.RevendedorParams{
		UF:   "PR",
		Tipo: anp.TipoCombustivel,
	})
	if err != nil {
		return db.ColetaFinish{}, err
	}
	rows := make([]db.IndicadorSetorialItem, 0, len(revs))
	for _, rev := range revs {
		rows = append(rows, db.IndicadorSetorialItem{
			Dominio:       "precos_anp",
			Fonte:         "anp_revendedores",
			ChaveEntidade: rev.CNPJ,
			UF:            rev.UF,
			Indicador:     rev.Distribuidora,
			ValorTexto:    rev.RazaoSocial,
			ColetaID:      coletaID,
		})
	}
	written, err := r.store.UpsertIndicadoresSetoriais(ctx, rows)
	return db.ColetaFinish{
		Status:            "success",
		RegistrosLidos:    int64(len(revs)),
		RegistrosGravados: written,
		URLOrigem:         man.URL,
	}, err
}
