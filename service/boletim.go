package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func ListarTurmasBoletim(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	return ListarTurmasAvaliacao(ctx, usuario)
}

func ListarBoletinsTurma(ctx context.Context, usuario model.Usuario, turmaID uuid.UUID) ([]model.BoletimAluno, error) {
	permitido, err := usuarioPodeAcessarTurma(ctx, usuario, turmaID)
	if err != nil {
		return nil, err
	}
	if !permitido {
		return nil, sql.ErrNoRows
	}
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	var turma model.Turma
	if err := db.GetContext(ctx, &turma, `
		SELECT id, nome, ano_letivo
		FROM turma WHERE id = $1`, turmaID,
	); err != nil {
		return nil, fmt.Errorf("falha ao buscar turma do boletim: %w", err)
	}

	boletins := make([]model.BoletimAluno, 0)
	if err := db.SelectContext(ctx, &boletins, `
		SELECT a.id AS aluno_id, a.nome AS aluno_nome, t.id AS turma_id,
			t.nome AS turma_nome, t.ano_letivo, 'EM_ANDAMENTO' AS status_geral
		FROM matricula AS m
		JOIN aluno AS a ON a.id = m.aluno_id
		JOIN turma AS t ON t.id = m.turma_id
		WHERE t.id = $1 AND m.status <> $2
		ORDER BY a.nome`,
		turmaID, model.StatusMatriculaCancelada,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar alunos do boletim: %w", err)
	}
	indices := make(map[uuid.UUID]int, len(boletins))
	for i := range boletins {
		boletins[i].StatusGeral = model.StatusEmAndamento
		boletins[i].Disciplinas = make([]model.DisciplinaResumo, 0)
		indices[boletins[i].AlunoID] = i
	}

	type disciplinaBoletim struct {
		ID   uuid.UUID `db:"id"`
		Nome string    `db:"nome"`
	}
	disciplinas := make([]disciplinaBoletim, 0)
	if err := db.SelectContext(ctx, &disciplinas, `
		SELECT DISTINCT d.id, d.nome
		FROM avaliacao AS av
		JOIN disciplina AS d ON d.id = av.disciplina_id
		WHERE av.turma_id = $1
		ORDER BY d.nome`, turmaID,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar disciplinas do boletim: %w", err)
	}
	indicesDisciplina := make(map[uuid.UUID]map[uuid.UUID]int, len(boletins))
	for _, disciplina := range disciplinas {
		for i := range boletins {
			boletins[i].Disciplinas = append(boletins[i].Disciplinas, model.DisciplinaResumo{
				DisciplinaID: disciplina.ID,
				Nome:         disciplina.Nome,
				NotasPeriodo: make([]model.ConsolidadoPeriodo, 0),
				Status:       model.StatusEmAndamento,
			})
			if indicesDisciplina[boletins[i].AlunoID] == nil {
				indicesDisciplina[boletins[i].AlunoID] = make(map[uuid.UUID]int, len(disciplinas))
			}
			indicesDisciplina[boletins[i].AlunoID][disciplina.ID] = len(boletins[i].Disciplinas) - 1
		}
	}

	type consolidadoBoletim struct {
		ID              uuid.UUID `db:"id"`
		AlunoID         uuid.UUID `db:"aluno_id"`
		DisciplinaID    uuid.UUID `db:"disciplina_id"`
		PeriodoLetivoID uuid.UUID `db:"periodo_letivo_id"`
		PeriodoNome     string    `db:"periodo_nome"`
		MediaCalculada  int       `db:"media_calculada"`
		TotalAusencias  int       `db:"total_ausencias"`
		CalculadoEm     time.Time `db:"calculado_em"`
	}
	consolidados := make([]consolidadoBoletim, 0)
	if err := db.SelectContext(ctx, &consolidados, `
		SELECT cp.id, cp.aluno_id, cp.disciplina_id,
			cp.periodo_letivo_id, p.nome AS periodo_nome, cp.media_calculada,
			cp.total_ausencias, cp.calculado_em
		FROM consolidado_periodo AS cp
		JOIN periodo_letivo AS p ON p.id = cp.periodo_letivo_id
		JOIN disciplina AS d ON d.id = cp.disciplina_id
		WHERE p.ano_letivo = $1
			AND EXISTS (
				SELECT 1 FROM matricula AS m
				WHERE m.aluno_id = cp.aluno_id AND m.turma_id = $2
					AND m.status <> $3
			)
			AND EXISTS (
				SELECT 1 FROM avaliacao AS av
				WHERE av.turma_id = $2 AND av.disciplina_id = cp.disciplina_id
					AND av.periodo_letivo_id = cp.periodo_letivo_id
			)
		ORDER BY p.ordem, d.nome`,
		turma.AnoLetivo, turmaID, model.StatusMatriculaCancelada,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar consolidados do boletim: %w", err)
	}
	for _, consolidado := range consolidados {
		indiceAluno, ok := indices[consolidado.AlunoID]
		if !ok {
			continue
		}
		indiceDisciplina, ok := indicesDisciplina[consolidado.AlunoID][consolidado.DisciplinaID]
		if !ok {
			continue
		}
		boletins[indiceAluno].Disciplinas[indiceDisciplina].NotasPeriodo = append(
			boletins[indiceAluno].Disciplinas[indiceDisciplina].NotasPeriodo,
			model.ConsolidadoPeriodo{
				ID:              consolidado.ID,
				AlunoID:         consolidado.AlunoID,
				DisciplinaID:    consolidado.DisciplinaID,
				PeriodoLetivoID: consolidado.PeriodoLetivoID,
				PeriodoNome:     consolidado.PeriodoNome,
				MediaCalculada:  consolidado.MediaCalculada,
				TotalAusencias:  consolidado.TotalAusencias,
				CalculadoEm:     consolidado.CalculadoEm,
			},
		)
	}
	var resultados []struct {
		ID                   uuid.UUID             `db:"id"`
		AlunoID              uuid.UUID             `db:"aluno_id"`
		DisciplinaID         uuid.UUID             `db:"disciplina_id"`
		MediaRegular         sql.NullInt64         `db:"media_regular"`
		FrequenciaPercentual sql.NullInt64         `db:"frequencia_percentual"`
		NotaRecuperacao      sql.NullInt64         `db:"nota_recuperacao"`
		MediaFinal           sql.NullInt64         `db:"media_final"`
		Status               model.StatusAvaliacao `db:"status"`
		VersaoPolitica       int                   `db:"versao"`
	}
	if err := db.SelectContext(ctx, &resultados, `
		SELECT DISTINCT ON (ra.aluno_id, ra.disciplina_id)
			ra.id, ra.aluno_id, ra.disciplina_id, ra.media_regular,
			ra.frequencia_percentual, ra.nota_recuperacao, ra.media_final,
			ra.status, p.versao
		FROM resultado_academico AS ra
		JOIN politica_avaliacao AS p ON p.id = ra.politica_id
		WHERE ra.turma_id = $1 AND ra.ano_letivo = $2
		ORDER BY ra.aluno_id, ra.disciplina_id, ra.sequencia DESC`,
		turmaID, turma.AnoLetivo,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar resultados finais do boletim: %w", err)
	}
	for _, resultado := range resultados {
		indiceAluno, ok := indices[resultado.AlunoID]
		if !ok {
			continue
		}
		indiceDisciplina, ok := indicesDisciplina[resultado.AlunoID][resultado.DisciplinaID]
		if !ok {
			continue
		}
		resumo := &boletins[indiceAluno].Disciplinas[indiceDisciplina]
		resumo.MediaRegular = int64Opcional(resultado.MediaRegular)
		resumo.FrequenciaPercentual = int64Opcional(resultado.FrequenciaPercentual)
		resumo.NotaRecuperacao = int64Opcional(resultado.NotaRecuperacao)
		resumo.MediaFinal = int64Opcional(resultado.MediaFinal)
		resumo.VersaoPolitica = resultado.VersaoPolitica
		resumo.Status = resultado.Status

		var periodosResultado []struct {
			PeriodoID       uuid.UUID     `db:"periodo_letivo_id"`
			PeriodoNome     string        `db:"periodo_nome"`
			MediaRegular    sql.NullInt64 `db:"media_regular"`
			NotaRecuperacao sql.NullInt64 `db:"nota_recuperacao"`
			MediaFinal      sql.NullInt64 `db:"media_final"`
		}
		if err := db.SelectContext(ctx, &periodosResultado, `
			SELECT rp.periodo_letivo_id, p.nome AS periodo_nome,
				rp.media_regular, rp.nota_recuperacao, rp.media_final
			FROM resultado_academico_periodo AS rp
			JOIN periodo_letivo AS p ON p.id = rp.periodo_letivo_id
			WHERE rp.resultado_id = $1
			ORDER BY p.ordem`, resultado.ID,
		); err != nil {
			return nil, fmt.Errorf("falha ao carregar resultados por período: %w", err)
		}
		for _, periodo := range periodosResultado {
			encontrado := false
			for i := range resumo.NotasPeriodo {
				if resumo.NotasPeriodo[i].PeriodoLetivoID == periodo.PeriodoID {
					resumo.NotasPeriodo[i].NotaRecuperacao = int64Opcional(periodo.NotaRecuperacao)
					resumo.NotasPeriodo[i].MediaFinal = int64Opcional(periodo.MediaFinal)
					encontrado = true
					break
				}
			}
			if !encontrado {
				media := int64Opcional(periodo.MediaRegular)
				consolidado := model.ConsolidadoPeriodo{
					AlunoID:         resultado.AlunoID,
					DisciplinaID:    resultado.DisciplinaID,
					PeriodoLetivoID: periodo.PeriodoID,
					PeriodoNome:     periodo.PeriodoNome,
					NotaRecuperacao: int64Opcional(periodo.NotaRecuperacao),
					MediaFinal:      int64Opcional(periodo.MediaFinal),
				}
				if media != nil {
					consolidado.MediaCalculada = *media
				}
				resumo.NotasPeriodo = append(resumo.NotasPeriodo, consolidado)
			}
		}
	}
	var resultadosGerais []struct {
		AlunoID uuid.UUID             `db:"aluno_id"`
		Status  model.StatusAvaliacao `db:"status"`
	}
	if err := db.SelectContext(ctx, &resultadosGerais, `
		SELECT DISTINCT ON (aluno_id) aluno_id, status
		FROM resultado_geral_academico
		WHERE turma_id = $1 AND ano_letivo = $2
		ORDER BY aluno_id, sequencia DESC`,
		turmaID, turma.AnoLetivo,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar situações gerais do boletim: %w", err)
	}
	for _, resultado := range resultadosGerais {
		if indice, ok := indices[resultado.AlunoID]; ok {
			boletins[indice].StatusGeral = resultado.Status
		}
	}
	return boletins, nil
}
