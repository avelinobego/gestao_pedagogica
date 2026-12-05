package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const selectAvaliacao = `
	SELECT a.id, a.turma_id, t.nome AS turma_nome,
		a.disciplina_id, d.nome AS disciplina_nome, a.periodo_letivo_id,
		p.nome AS periodo_nome, a.titulo, a.descricao, a.tipo, a.peso,
		a.nota_maxima, a.data_aplicacao, a.criado_em
	FROM avaliacao AS a
	JOIN turma AS t ON t.id = a.turma_id
	JOIN disciplina AS d ON d.id = a.disciplina_id
	JOIN periodo_letivo AS p ON p.id = a.periodo_letivo_id`

func ListarPeriodosLetivos(ctx context.Context) ([]model.PeriodoLetivo, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	periodos := make([]model.PeriodoLetivo, 0)
	if err := db.SelectContext(ctx, &periodos, `
		SELECT id, nome, ordem, ano_letivo, data_inicio, data_fim
		FROM periodo_letivo ORDER BY ano_letivo DESC, ordem`); err != nil {
		return nil, fmt.Errorf("falha ao listar períodos letivos: %w", err)
	}
	return periodos, nil
}

func CriarPeriodoLetivo(periodo *model.PeriodoLetivo) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if periodo == nil {
			return errors.New("período letivo não pode ser nil")
		}
		if err := domain.ValidarPeriodoLetivo(*periodo); err != nil {
			return fmt.Errorf("período letivo inválido: %w", err)
		}
		if err := tx.QueryRowxContext(ctx, `
			INSERT INTO periodo_letivo (id, nome, ordem, ano_letivo, data_inicio, data_fim)
			VALUES (
				COALESCE(NULLIF($1, '00000000-0000-0000-0000-000000000000'::uuid), uuid_generate_v4()),
				$2, $3, $4, $5, $6
			)
			RETURNING id`,
			periodo.ID, periodo.Nome, periodo.Ordem, periodo.AnoLetivo, periodo.DataInicio, periodo.DataFim,
		).Scan(&periodo.ID); err != nil {
			return fmt.Errorf("falha ao criar período letivo: %w", err)
		}
		return nil
	}
}

func ListarTurmasAvaliacao(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	if usuario.Papel == model.PapelAdmin {
		return ListarTodasTurmasAcademicas(ctx)
	}
	if usuario.Papel != model.PapelProfessor {
		return nil, errors.New("perfil sem acesso às turmas de avaliação")
	}
	return ListarTurmasDoProfessor(ctx, usuario.ID)
}

func ListarDisciplinasAvaliacao(ctx context.Context, usuario model.Usuario) ([]model.Disciplina, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	query := selectDisciplina
	args := []any{}
	if usuario.Papel == model.PapelProfessor {
		query += `
			WHERE EXISTS (
				SELECT 1
				FROM usuario_turma AS ut
				JOIN turma AS t ON t.id = ut.turma_id
				WHERE ut.usuario_id = $1 AND t.instituicao_id = d.instituicao_id
			)`
		args = append(args, usuario.ID)
	} else if usuario.Papel != model.PapelAdmin {
		return nil, errors.New("perfil sem acesso às disciplinas de avaliação")
	}
	query += " ORDER BY i.nome, d.nome"
	disciplinas := make([]model.Disciplina, 0)
	if err := db.SelectContext(ctx, &disciplinas, query, args...); err != nil {
		return nil, fmt.Errorf("falha ao listar disciplinas de avaliação: %w", err)
	}
	return disciplinas, nil
}

func ListarAvaliacoes(ctx context.Context, usuario model.Usuario) ([]model.Avaliacao, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	query := selectAvaliacao
	args := []any{}
	if usuario.Papel == model.PapelProfessor {
		query += " JOIN usuario_turma AS ut ON ut.turma_id = a.turma_id WHERE ut.usuario_id = $1"
		args = append(args, usuario.ID)
	} else if usuario.Papel != model.PapelAdmin {
		return nil, errors.New("perfil sem acesso às avaliações")
	}
	query += " ORDER BY a.data_aplicacao DESC, a.titulo"
	avaliacoes := make([]model.Avaliacao, 0)
	if err := db.SelectContext(ctx, &avaliacoes, query, args...); err != nil {
		return nil, fmt.Errorf("falha ao listar avaliações: %w", err)
	}
	return avaliacoes, nil
}

func BuscarAvaliacao(ctx context.Context, usuario model.Usuario, id uuid.UUID) (model.Avaliacao, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return model.Avaliacao{}, err
	}
	query := selectAvaliacao + " WHERE a.id = $1"
	args := []any{id}
	if usuario.Papel == model.PapelProfessor {
		query = selectAvaliacao + `
			JOIN usuario_turma AS ut ON ut.turma_id = a.turma_id
			WHERE a.id = $1 AND ut.usuario_id = $2`
		args = append(args, usuario.ID)
	} else if usuario.Papel != model.PapelAdmin {
		return model.Avaliacao{}, sql.ErrNoRows
	}
	var avaliacao model.Avaliacao
	if err := db.GetContext(ctx, &avaliacao, query, args...); err != nil {
		return model.Avaliacao{}, fmt.Errorf("falha ao buscar avaliação %s: %w", id, err)
	}
	return avaliacao, nil
}

func ListarAlunosAvaliacao(ctx context.Context, usuario model.Usuario, avaliacaoID uuid.UUID) ([]model.AlunoAvaliacao, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	avaliacao, err := BuscarAvaliacao(ctx, usuario, avaliacaoID)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryxContext(ctx, `
		SELECT a.id AS aluno_id, a.nome AS aluno_nome, n.valor, COALESCE(n.observacao, '') AS observacao
		FROM matricula AS m
		JOIN aluno AS a ON a.id = m.aluno_id
		LEFT JOIN nota_registro AS n
			ON n.aluno_id = a.id AND n.avaliacao_id = $1
		WHERE m.turma_id = $2 AND m.status <> $3
		ORDER BY a.nome`,
		avaliacaoID, avaliacao.TurmaID, model.StatusMatriculaCancelada,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao listar alunos da avaliação %s: %w", avaliacaoID, err)
	}
	defer rows.Close()
	alunos := make([]model.AlunoAvaliacao, 0)
	for rows.Next() {
		var row struct {
			AlunoID    uuid.UUID     `db:"aluno_id"`
			AlunoNome  string        `db:"aluno_nome"`
			Valor      sql.NullInt64 `db:"valor"`
			Observacao string        `db:"observacao"`
		}
		if err := rows.StructScan(&row); err != nil {
			return nil, fmt.Errorf("falha ao ler aluno da avaliação: %w", err)
		}
		aluno := model.AlunoAvaliacao{
			AlunoID:    row.AlunoID,
			AlunoNome:  row.AlunoNome,
			Observacao: row.Observacao,
		}
		if row.Valor.Valid {
			valor := int(row.Valor.Int64)
			aluno.Valor = &valor
		}
		alunos = append(alunos, aluno)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("falha ao percorrer alunos da avaliação: %w", err)
	}
	return alunos, nil
}

func CriarAvaliacao(avaliacao *model.Avaliacao, usuario model.Usuario) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if avaliacao == nil {
			return errors.New("avaliação não pode ser nil")
		}
		if err := domain.ValidarAvaliacao(*avaliacao); err != nil {
			return fmt.Errorf("avaliação inválida: %w", err)
		}
		if usuario.Papel != model.PapelAdmin && usuario.Papel != model.PapelProfessor {
			return errors.New("perfil sem permissão para criar avaliações")
		}
		if usuario.Papel == model.PapelProfessor {
			var autorizado bool
			if err := tx.GetContext(ctx, &autorizado, `
				SELECT EXISTS (
					SELECT 1 FROM usuario_turma
					WHERE usuario_id = $1 AND turma_id = $2
				)`, usuario.ID, avaliacao.TurmaID,
			); err != nil {
				return fmt.Errorf("falha ao validar acesso do professor à turma: %w", err)
			}
			if !autorizado {
				return sql.ErrNoRows
			}
		}
		if err := tx.QueryRowxContext(ctx, `
			INSERT INTO avaliacao (
				id, turma_id, disciplina_id, periodo_letivo_id, titulo, descricao,
				tipo, peso, nota_maxima, data_aplicacao
			) VALUES (
				COALESCE(NULLIF($1, '00000000-0000-0000-0000-000000000000'::uuid), uuid_generate_v4()),
				$2, $3, $4, $5, $6, $7, $8, $9, $10
			)
			RETURNING id, criado_em`,
			avaliacao.ID, avaliacao.TurmaID, avaliacao.DisciplinaID,
			avaliacao.PeriodoLetivoID, avaliacao.Titulo, avaliacao.Descricao,
			avaliacao.Tipo, avaliacao.Peso, avaliacao.NotaMaxima, avaliacao.DataAplicacao,
		).Scan(&avaliacao.ID, &avaliacao.CriadoEm); err != nil {
			return fmt.Errorf("falha ao criar avaliação: %w", err)
		}
		return nil
	}
}

func RegistrarNotasAvaliacao(
	avaliacaoID uuid.UUID,
	usuario model.Usuario,
	notas []model.AlunoAvaliacao,
) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if avaliacaoID == uuid.Nil {
			return errors.New("identificador de avaliação inválido")
		}
		var avaliacao model.Avaliacao
		if err := tx.GetContext(ctx, &avaliacao, `
			SELECT id, turma_id, disciplina_id, periodo_letivo_id, titulo,
				descricao, tipo, peso, nota_maxima, data_aplicacao, criado_em
			FROM avaliacao WHERE id = $1 FOR UPDATE`, avaliacaoID,
		); err != nil {
			return fmt.Errorf("falha ao buscar avaliação %s para lançamento: %w", avaliacaoID, err)
		}
		if usuario.Papel == model.PapelProfessor {
			var autorizado bool
			if err := tx.GetContext(ctx, &autorizado, `
				SELECT EXISTS (
					SELECT 1 FROM usuario_turma
					WHERE usuario_id = $1 AND turma_id = $2
				)`, usuario.ID, avaliacao.TurmaID,
			); err != nil {
				return fmt.Errorf("falha ao validar acesso do professor à turma: %w", err)
			}
			if !autorizado {
				return sql.ErrNoRows
			}
		} else if usuario.Papel != model.PapelAdmin {
			return errors.New("perfil sem permissão para lançar notas")
		}
		if usuario.ID == uuid.Nil {
			return errors.New("usuário responsável pelo lançamento é obrigatório")
		}
		if len(notas) == 0 {
			return errors.New("informe ao menos uma nota para registrar")
		}
		seen := make(map[uuid.UUID]struct{}, len(notas))
		for _, nota := range notas {
			if nota.AlunoID == uuid.Nil {
				return errors.New("identificador de aluno inválido")
			}
			if _, ok := seen[nota.AlunoID]; ok {
				return errors.New("o mesmo aluno não pode receber mais de uma nota no envio")
			}
			seen[nota.AlunoID] = struct{}{}
			if nota.Valor == nil {
				return fmt.Errorf("nota do aluno %s é obrigatória", nota.AlunoID)
			}
			if err := domain.ValidarNota(avaliacao, *nota.Valor); err != nil {
				return fmt.Errorf("nota do aluno %s inválida: %w", nota.AlunoID, err)
			}
			if utf8.RuneCountInString(nota.Observacao) > 2000 {
				return fmt.Errorf("observação do aluno %s deve ter até 2.000 caracteres", nota.AlunoID)
			}
			var matriculado bool
			if err := tx.GetContext(ctx, &matriculado, `
				SELECT EXISTS (
					SELECT 1 FROM matricula
					WHERE aluno_id = $1 AND turma_id = $2 AND status <> $3
				)`, nota.AlunoID, avaliacao.TurmaID, model.StatusMatriculaCancelada,
			); err != nil {
				return fmt.Errorf("falha ao validar matrícula do aluno %s: %w", nota.AlunoID, err)
			}
			if !matriculado {
				return fmt.Errorf("aluno %s não possui matrícula válida na turma da avaliação", nota.AlunoID)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO nota_registro (
					avaliacao_id, aluno_id, valor, observacao, lancado_por
				) VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (avaliacao_id, aluno_id)
				DO UPDATE SET valor = EXCLUDED.valor, observacao = EXCLUDED.observacao,
					lancado_por = EXCLUDED.lancado_por, atualizado_em = CURRENT_TIMESTAMP`,
				avaliacaoID, nota.AlunoID, *nota.Valor, nota.Observacao, usuario.ID,
			); err != nil {
				return fmt.Errorf("falha ao registrar nota do aluno %s: %w", nota.AlunoID, err)
			}
			if err := atualizarConsolidadoPeriodoTx(
				ctx, tx, nota.AlunoID, avaliacao.DisciplinaID, avaliacao.PeriodoLetivoID,
			); err != nil {
				return err
			}
			var anoLetivo int
			if err := tx.GetContext(ctx, &anoLetivo, `
				SELECT ano_letivo FROM periodo_letivo WHERE id = $1`,
				avaliacao.PeriodoLetivoID,
			); err != nil {
				return fmt.Errorf("falha ao buscar ano letivo para recálculo: %w", err)
			}
			if err := atualizarResultadoAcademicoTx(
				ctx, tx, avaliacao.TurmaID, nota.AlunoID, avaliacao.DisciplinaID, anoLetivo,
			); err != nil {
				return err
			}
		}
		return nil
	}
}

func atualizarConsolidadoPeriodoTx(
	ctx context.Context,
	tx *sqlx.Tx,
	alunoID, disciplinaID, periodoID uuid.UUID,
) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO consolidado_periodo (
			aluno_id, disciplina_id, periodo_letivo_id, media_calculada, total_ausencias
		)
		SELECT media.aluno_id, media.disciplina_id, media.periodo_letivo_id,
			media.media_calculada, COALESCE(faltas.total_ausencias, 0)
		FROM (
			SELECT n.aluno_id, a.disciplina_id, a.periodo_letivo_id,
				ROUND(SUM(n.valor::NUMERIC * a.peso) / SUM(a.peso))::INTEGER AS media_calculada
			FROM nota_registro AS n
			JOIN avaliacao AS a ON a.id = n.avaliacao_id
			WHERE n.aluno_id = $1 AND a.disciplina_id = $2 AND a.periodo_letivo_id = $3
			GROUP BY n.aluno_id, a.disciplina_id, a.periodo_letivo_id
		) AS media
		LEFT JOIN (
			SELECT aluno_id, periodo_letivo_id,
				COUNT(*) FILTER (WHERE situacao <> 'PRESENTE') AS total_ausencias
			FROM frequencia
			WHERE aluno_id = $1 AND periodo_letivo_id = $3
			GROUP BY aluno_id, periodo_letivo_id
		) AS faltas
			ON faltas.aluno_id = media.aluno_id
			AND faltas.periodo_letivo_id = media.periodo_letivo_id
		ON CONFLICT (aluno_id, disciplina_id, periodo_letivo_id)
		DO UPDATE SET media_calculada = EXCLUDED.media_calculada,
			total_ausencias = EXCLUDED.total_ausencias, calculado_em = CURRENT_TIMESTAMP`,
		alunoID, disciplinaID, periodoID)
	if err != nil {
		return fmt.Errorf("falha ao atualizar consolidado do aluno %s: %w", alunoID, err)
	}
	return nil
}
