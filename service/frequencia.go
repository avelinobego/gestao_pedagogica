package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func ListarTurmasFrequencia(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	return ListarTurmasAvaliacao(ctx, usuario)
}

func ListarResumosChamada(ctx context.Context, usuario model.Usuario) ([]model.ResumoChamada, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	query := `
		SELECT f.turma_id, t.nome AS turma_nome, f.periodo_letivo_id,
			p.nome AS periodo_nome, f.data_aula, f.numero_aula,
			COUNT(*) AS total_alunos,
			COUNT(*) FILTER (WHERE f.situacao <> 'PRESENTE') AS total_ausencias
		FROM frequencia AS f
		JOIN turma AS t ON t.id = f.turma_id
		JOIN periodo_letivo AS p ON p.id = f.periodo_letivo_id`
	args := []any{}
	if usuario.Papel == model.PapelProfessor {
		query += " JOIN usuario_turma AS ut ON ut.turma_id = f.turma_id WHERE ut.usuario_id = $1"
		args = append(args, usuario.ID)
	} else if usuario.Papel != model.PapelAdmin {
		return nil, errors.New("perfil sem acesso à frequência")
	}
	query += `
		GROUP BY f.turma_id, t.nome, f.periodo_letivo_id, p.nome, f.data_aula, f.numero_aula
		ORDER BY f.data_aula DESC, t.nome, f.numero_aula DESC`
	resumos := make([]model.ResumoChamada, 0)
	if err := db.SelectContext(ctx, &resumos, query, args...); err != nil {
		return nil, fmt.Errorf("falha ao listar chamadas: %w", err)
	}
	return resumos, nil
}

func ListarAlunosChamada(
	ctx context.Context,
	usuario model.Usuario,
	turmaID, periodoID uuid.UUID,
	data time.Time,
	numeroAula int,
) ([]model.AlunoChamada, error) {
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
	alunos := make([]model.AlunoChamada, 0)
	if err := db.SelectContext(ctx, &alunos, `
		SELECT a.id AS aluno_id, a.nome AS aluno_nome,
			COALESCE(f.situacao, '') AS situacao,
			COALESCE(f.observacao, '') AS observacao
		FROM matricula AS m
		JOIN aluno AS a ON a.id = m.aluno_id
		LEFT JOIN frequencia AS f
			ON f.aluno_id = a.id AND f.turma_id = m.turma_id
			AND f.periodo_letivo_id = $2 AND f.data_aula = $3 AND f.numero_aula = $4
		WHERE m.turma_id = $1 AND m.status <> $5
		ORDER BY a.nome`,
		turmaID, periodoID, data, numeroAula, model.StatusMatriculaCancelada,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar alunos da chamada: %w", err)
	}
	return alunos, nil
}

func usuarioPodeAcessarTurma(ctx context.Context, usuario model.Usuario, turmaID uuid.UUID) (bool, error) {
	if usuario.Papel == model.PapelAdmin {
		return true, nil
	}
	if usuario.Papel != model.PapelProfessor {
		return false, nil
	}
	return ProfessorAcessaTurma(ctx, usuario.ID, turmaID)
}

func RegistrarChamada(
	chamada model.Frequencia,
	usuario model.Usuario,
	alunos []model.AlunoChamada,
) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if chamada.TurmaID == uuid.Nil || chamada.PeriodoLetivoID == uuid.Nil {
			return errors.New("turma e período letivo da chamada são obrigatórios")
		}
		if chamada.DataAula.IsZero() {
			return errors.New("data da aula é obrigatória")
		}
		if chamada.NumeroAula <= 0 {
			return errors.New("número da aula deve ser maior que zero")
		}
		if usuario.ID == uuid.Nil {
			return errors.New("usuário responsável pela chamada é obrigatório")
		}
		if usuario.Papel == model.PapelProfessor {
			var autorizado bool
			if err := tx.GetContext(ctx, &autorizado, `
				SELECT EXISTS (
					SELECT 1 FROM usuario_turma
					WHERE usuario_id = $1 AND turma_id = $2
				)`, usuario.ID, chamada.TurmaID,
			); err != nil {
				return fmt.Errorf("falha ao validar acesso do professor à turma: %w", err)
			}
			if !autorizado {
				return sql.ErrNoRows
			}
		} else if usuario.Papel != model.PapelAdmin {
			return errors.New("perfil sem permissão para registrar frequência")
		}
		if len(alunos) == 0 {
			return errors.New("a chamada deve conter todos os alunos matriculados")
		}
		var esperados []uuid.UUID
		if err := tx.SelectContext(ctx, &esperados, `
			SELECT aluno_id FROM matricula
			WHERE turma_id = $1 AND status <> $2`,
			chamada.TurmaID, model.StatusMatriculaCancelada,
		); err != nil {
			return fmt.Errorf("falha ao consultar alunos matriculados: %w", err)
		}
		if len(alunos) != len(esperados) {
			return errors.New("a chamada deve conter todos os alunos matriculados")
		}
		matriculados := make(map[uuid.UUID]struct{}, len(esperados))
		for _, id := range esperados {
			matriculados[id] = struct{}{}
		}
		seen := make(map[uuid.UUID]struct{}, len(alunos))
		for _, aluno := range alunos {
			if err := domain.ValidarAlunoChamada(aluno); err != nil {
				return fmt.Errorf("frequência do aluno %s inválida: %w", aluno.AlunoID, err)
			}
			if _, ok := seen[aluno.AlunoID]; ok {
				return errors.New("o mesmo aluno não pode aparecer mais de uma vez na chamada")
			}
			seen[aluno.AlunoID] = struct{}{}
			if _, ok := matriculados[aluno.AlunoID]; !ok {
				return fmt.Errorf("aluno %s não possui matrícula válida na turma", aluno.AlunoID)
			}
		}
		for _, aluno := range alunos {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO frequencia (
					turma_id, periodo_letivo_id, aluno_id, data_aula,
					numero_aula, situacao, observacao, lancado_por
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (turma_id, periodo_letivo_id, data_aula, numero_aula, aluno_id)
				DO UPDATE SET situacao = EXCLUDED.situacao,
					observacao = EXCLUDED.observacao, lancado_por = EXCLUDED.lancado_por,
					atualizado_em = CURRENT_TIMESTAMP`,
				chamada.TurmaID, chamada.PeriodoLetivoID, aluno.AlunoID,
				chamada.DataAula, chamada.NumeroAula, aluno.Situacao, aluno.Observacao, usuario.ID,
			); err != nil {
				return fmt.Errorf("falha ao registrar frequência do aluno %s: %w", aluno.AlunoID, err)
			}
		}
		for _, aluno := range alunos {
			var disciplinas []uuid.UUID
			if err := tx.SelectContext(ctx, &disciplinas, `
				SELECT DISTINCT a.disciplina_id
				FROM nota_registro AS n
				JOIN avaliacao AS a ON a.id = n.avaliacao_id
				WHERE n.aluno_id = $1 AND a.periodo_letivo_id = $2`,
				aluno.AlunoID, chamada.PeriodoLetivoID,
			); err != nil {
				return fmt.Errorf("falha ao listar disciplinas do aluno %s: %w", aluno.AlunoID, err)
			}
			for _, disciplinaID := range disciplinas {
				if err := atualizarConsolidadoPeriodoTx(
					ctx, tx, aluno.AlunoID, disciplinaID, chamada.PeriodoLetivoID,
				); err != nil {
					return err
				}
			}
			if err := recalcularResultadosProfessorPermitidosTx(
				ctx, tx, chamada.TurmaID, aluno.AlunoID, chamada.PeriodoLetivoID,
			); err != nil {
				return err
			}
		}
		return nil
	}
}

func ContabilizarAusenciasPeriodo(ctx context.Context, alunoID, periodoID uuid.UUID) (int, int, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return 0, 0, err
	}
	var resumo struct {
		Aulas     int `db:"aulas"`
		Ausencias int `db:"ausencias"`
	}
	if err := db.GetContext(ctx, &resumo, `
		SELECT COUNT(*) AS aulas,
			COUNT(*) FILTER (WHERE situacao <> 'PRESENTE') AS ausencias
		FROM frequencia
		WHERE aluno_id = $1 AND periodo_letivo_id = $2`,
		alunoID, periodoID,
	); err != nil {
		return 0, 0, fmt.Errorf("falha ao contabilizar ausências do aluno %s: %w", alunoID, err)
	}
	return resumo.Aulas, resumo.Ausencias, nil
}
